//go:build !fnstore

package backup

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 certstore "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/secret"
)

func TestSSHHostBackupRestoreKeepsReferencesAndEncryptedCredentials(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir();key:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 if err:=secret.SaveStoredKey(dir,key);err!=nil{t.Fatal(err)}
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 box,_:=secret.NewBox(key);store:=certstore.NewStore(conn,box)
 id,err:=store.SaveSSHHost(ctx,certstore.SSHHost{Name:"fixture",SSH:certstore.SSHExportConfig{Host:"host.test",Username:"admin",Password:"fixture-host-secret",HostKeyFingerprint:"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}});if err!=nil{t.Fatal(err)}
 if _,err=store.Upsert(ctx,"example.test",false,"","imported","cert","key",time.Now().Add(time.Hour),"ok","");err!=nil{t.Fatal(err)}
 if err=store.SetExport(ctx,"example.test",certstore.ExportConfig{SSH:certstore.SSHExportConfig{Enabled:true,HostID:id,RemoteDir:"/srv/certs"}});err!=nil{t.Fatal(err)}
 if err=store.SaveDeploymentTarget(ctx,"example.test","ssh","target","fixture-generation",true,"");err!=nil{t.Fatal(err)}
 svc:=New(dir,"",key);row,err:=svc.CreateLocal(ctx);if err!=nil{t.Fatal(err)}
 target:=t.TempDir();report,err:=New(target).RestoreWithReport(ctx,filepath.Join(dir,"backups","local",row.Name));if err!=nil||len(report)>0{t.Fatalf("restore: %v %v",report,err)}
 if err=ApplyPending(target);err!=nil{t.Fatal(err)}
 restored,err:=db.Open(filepath.Join(target,"fonu.db"));if err!=nil{t.Fatal(err)};defer restored.Close()
 rs:=certstore.NewStore(restored,box);rec,err:=rs.GetForRenewal(ctx,"example.test");if err!=nil{t.Fatal(err)}
 cfg,err:=rs.ResolveSSH(ctx,rec.Export.SSH);if err!=nil||cfg.Password!="fixture-host-secret"||cfg.RemoteDir!="/srv/certs"{t.Fatal("SSH association or credential missing")}
 if ok,err:=rs.DeploymentDone(ctx,"example.test","ssh","target","fixture-generation");err!=nil||!ok{t.Fatal("deployment checkpoint missing",err)}
}
