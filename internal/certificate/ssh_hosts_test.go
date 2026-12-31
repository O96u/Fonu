//go:build !fnstore

package certificate
import(
 "context"
 "fmt"
 "encoding/json"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/secret"
)
func TestMigrateSSHHostsPreservesEncryptedLegacyAndReferences(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 box,_:=secret.NewBox("host-migration-fixture");s:=NewStore(conn,box)
 for _,name:=range []string{"one.test","two.test","empty.test"}{if _,err=s.Upsert(ctx,name,false,"","imported","cert","key",time.Now().Add(time.Hour),"ok","");err!=nil{t.Fatal(err)}}
 for _,name:=range []string{"one.test","two.test"}{
  if err=s.SetExport(ctx,name,ExportConfig{SSH:SSHExportConfig{Enabled:name=="one.test",Host:"host.test",Username:"admin",Password:"password-"+name,RemoteDir:"/srv/certs"}});err!=nil{t.Fatal(err)}
 }
 var original string;if err=conn.QueryRow("SELECT json_extract(export_json,'$.ssh_secrets_encrypted') FROM certificates WHERE domain='one.test'").Scan(&original);err!=nil{t.Fatal(err)}
 if err=s.MigrateSSHHosts(ctx);err!=nil{t.Fatal(err)}
 if err=s.MigrateSSHHosts(ctx);err!=nil{t.Fatal(err)}
 hosts,err:=s.ListSSHHosts(ctx);if err!=nil||len(hosts)!=2{t.Fatalf("hosts %d %v",len(hosts),err)}
 ids:=map[int64]bool{}
 for _,name:=range []string{"one.test","two.test"}{
  row,err:=s.GetForRenewal(ctx,name);if err!=nil{t.Fatal(err)}
  id:=row.Export.SSH.HostID;if id<=0||ids[id]{t.Fatal("incorrect merge")};ids[id]=true
  if err=s.DeleteSSHHost(ctx,id);err==nil{t.Fatal("referenced host removed")}
  resolved,err:=s.ResolveSSH(ctx,row.Export.SSH);if err!=nil||resolved.Password!="password-"+name||resolved.RemoteDir!="/srv/certs"{t.Fatal("credential or target lost")}
  if name=="one.test"{var encrypted string;if err=conn.QueryRow("SELECT json_extract(config_json,'$.ssh_secrets_encrypted') FROM cert_ssh_hosts WHERE id=?",id).Scan(&encrypted);err!=nil||encrypted!=original{t.Fatal("ciphertext changed")}}
  var raw string;if err=conn.QueryRow("SELECT export_json FROM certificates WHERE domain=?",name).Scan(&raw);err!=nil||strings.Contains(raw,"ssh_secrets_encrypted"){t.Fatal("duplicate secrets")}
 }
 encoded,_:=json.Marshal(hosts);if strings.Contains(string(encoded),"password-one.test")||strings.Contains(string(encoded),"password-two.test"){t.Fatal("host list leaked secrets")}
 wrong,_:=secret.NewBox("wrong");bad:=NewStore(conn,wrong)
 hosts,err=bad.ListSSHHosts(ctx);if err!=nil||!hosts[0].CredentialError||!hosts[1].CredentialError{t.Fatal("invalid credentials hidden",err)}
 report,err:=secret.Inspect(ctx,conn,box);if err!=nil||report.Valid!=2{t.Fatalf("credential report: %+v %v",report,err)}
}
func TestImportRejectsStorageConflict(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=NewStore(conn)
 if _,err=s.Upsert(ctx,"example.test",true,`["example.test","*.example.test","other.test"]`,"letsencrypt","cert","key",time.Now().Add(time.Hour),"ok","");err!=nil{t.Fatal(err)}
 for _,tc:=range []struct{primary string;names []string}{{"example.test",[]string{"example.test"}},{"other.test",[]string{"other.test"}},{"wildcard.example.test",[]string{"wildcard.example.test"}}}{if err=s.CheckStorageConflict(ctx,tc.primary,tc.names,false);err==nil{t.Fatal("conflict accepted",tc)}}
}

func TestSSHHostVerifiedSaveDoesNotPersistRejectedLogin(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 box,_:=secret.NewBox("verified-host-fixture");s:=NewStore(conn,box)
 host:=SSHHost{Name:"fixture",SSH:SSHExportConfig{Host:"example.test",Port:22,Username:"admin",AuthType:SSHAuthPassword,Password:"fixture",HostKeyFingerprint:"SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}}
 reject:=func(SSHExportConfig)error{return fmt.Errorf("authentication failed")}
 if _,err=s.SaveSSHHostVerified(ctx,host,reject);err==nil{t.Fatal("failed login accepted")}
 rows,err:=s.ListSSHHosts(ctx);if err!=nil||len(rows)!=0{t.Fatalf("failed login persisted: %v %v",len(rows),err)}
 id,err:=s.SaveSSHHost(ctx,host);if err!=nil{t.Fatal(err)};host.ID=id;host.Name="changed"
 if _,err=s.SaveSSHHostVerified(ctx,host,reject);err==nil{t.Fatal("failed edit accepted")}
 rows,err=s.ListSSHHosts(ctx);if err!=nil||len(rows)!=1||rows[0].Name!="fixture"{t.Fatal("failed edit overwrote existing host")}
 if _,err=s.SaveSSHHostVerified(ctx,host,func(cfg SSHExportConfig)error{if cfg.Password!="fixture"{return fmt.Errorf("credential lost")};return nil});err!=nil{t.Fatal(err)}
 rows,err=s.ListSSHHosts(ctx);if err!=nil||len(rows)!=1||rows[0].Name!="changed"||!rows[0].TestOK||rows[0].TestedAt==""||rows[0].SSH.Password!=""{t.Fatal("verified status or redaction incorrect")}
}
