package backup
import("context";"os";"path/filepath";"testing";"time";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/secret")
func TestLocalBackupLifecycle(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)}
 if _,err:=conn.Exec("CREATE TABLE testdata(id INTEGER); INSERT INTO testdata VALUES(7)");err!=nil{t.Fatal(err)};defer conn.Close()
 s:=New(dir);row,err:=s.CreateLocal(ctx);if err!=nil{t.Fatal(err)}
 if !localName.MatchString(row.Name)||row.Kind!="manual"{t.Fatalf("invalid backup metadata: %+v",row)}
 f,err:=s.OpenLocal(row.Name);if err!=nil{t.Fatal(err)};f.Close()
 if _,err:=s.OpenLocal("../fonu.db");err==nil{t.Fatal("traversal accepted")}
 if err:=s.AutoBackup(ctx,1);err!=nil{t.Fatal(err)}
 rows,err:=s.ListLocal();if err!=nil||len(rows)!=2{t.Fatalf("rows=%v err=%v",rows,err)}
 if err:=s.AutoBackup(ctx,1);err!=nil{t.Fatal(err)}
 for _,r:=range rows{if r.Kind=="auto"{p:=filepath.Join(dir,"backups","local",r.Name);old:=time.Now().Add(-25*time.Hour);if err:=os.Chtimes(p,old,old);err!=nil{t.Fatal(err)}}}
 if err:=s.AutoBackup(ctx,1);err!=nil{t.Fatal(err)}
 rows,err=s.ListLocal();if err!=nil||len(rows)!=2{t.Fatalf("retention rows=%v err=%v",rows,err)}
 if err:=s.RestoreLocal(ctx,row.Name);err!=nil{t.Fatal(err)}
 if err:=s.DeleteLocal(row.Name);err!=nil{t.Fatal(err)}
 if _,err:=s.OpenLocal(row.Name);err==nil{t.Fatal("deleted backup remained")}
}


func TestExportSnapshotUsesDataVolumeAndCleansUp(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if _,err=conn.Exec("CREATE TABLE example(id INTEGER); INSERT INTO example VALUES(1)");err!=nil{t.Fatal(err)}
 // Simulate an unavailable system temporary directory without affecting the data volume.
 t.Setenv("TMPDIR",filepath.Join(dir,"missing-system-tmp"))
 svc:=New(dir)
 row,err:=svc.CreateLocal(ctx);if err!=nil{t.Fatal(err)}
 if row.Size<=0{t.Fatal("empty backup")}
 files,err:=os.ReadDir(filepath.Join(dir,"backups"));if err!=nil{t.Fatal(err)}
 for _,file:=range files{if file.Name()!="local"{t.Fatalf("temporary backup artifact left: %s",file.Name())}}
}


func TestDegradedAutomaticBackupPreservesPreviousHealthyArchive(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir()
 key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 if err:=secret.SaveStoredKey(dir,key);err!=nil{t.Fatal(err)}
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 box,_:=secret.NewBox(key);good,_:=box.Encrypt("fixture")
 if _,err=conn.Exec("CREATE TABLE settings(key TEXT PRIMARY KEY,value TEXT)");err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO settings VALUES('frp_auth_token',?),('notify_telegram_token',?)",good,good);err!=nil{t.Fatal(err)}
 svc:=New(dir,"",key)
 if err=svc.AutoBackup(ctx,1);err!=nil{t.Fatal(err)}
 rows,err:=svc.ListLocal();if err!=nil||len(rows)!=1{t.Fatalf("initial rows: %v %v",rows,err)}
 healthy:=rows[0].Name
 if _,err=conn.Exec("UPDATE settings SET value='broken' WHERE key='frp_auth_token'");err!=nil{t.Fatal(err)}
 age:=func(){
  t.Helper()
  rows,err:=svc.ListLocal();if err!=nil{t.Fatal(err)}
  old:=time.Now().Add(-25*time.Hour)
  for _,row:=range rows{if err=os.Chtimes(filepath.Join(dir,"backups","local",row.Name),old,old);err!=nil{t.Fatal(err)}}
 }
 for i:=0;i<2;i++{
  age()
  if err=svc.AutoBackup(ctx,1);err!=nil{t.Fatal(err)}
  rows,err=svc.ListLocal();if err!=nil||len(rows)!=2{t.Fatalf("degraded retention: %v %v",rows,err)}
  found:=false;degraded:=0
  for _,row:=range rows{if row.Name==healthy{found=true};if len(row.CredentialWarnings)>0{degraded++}}
  if !found||degraded!=1{t.Fatal("healthy backup evicted or degraded backup unbounded")}
 }
 if _,err=conn.Exec("UPDATE settings SET value=? WHERE key='frp_auth_token'",good);err!=nil{t.Fatal(err)}
 age()
 if err=svc.AutoBackup(ctx,1);err!=nil{t.Fatal(err)}
 rows,err=svc.ListLocal();if err!=nil||len(rows)!=1||len(rows[0].CredentialWarnings)>0{t.Fatalf("healthy retention: %v %v",rows,err)}
}
