//go:build !fnstore

package certificate
import("context";"path/filepath";"testing";"time";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/secret")
func TestRenewalMetadataAndUnreadableDeploymentIsolation(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 box,_:=secret.NewBox("fixture");s:=NewStore(conn,box)
 if _,err=s.Upsert(ctx,"example.test",false,"","letsencrypt","old","key",time.Now().Add(time.Hour),"ok","");err!=nil{t.Fatal(err)}
 if err=s.SetExport(ctx,"example.test",ExportConfig{SSH:SSHExportConfig{Enabled:true,Password:"fixture"}});err!=nil{t.Fatal(err)}
 wrong,_:=secret.NewBox("wrong");s=NewStore(conn,wrong)
 rows,err:=s.List(ctx);if err!=nil||len(rows)!=1||rows[0].ExportCredentialError==""||rows[0].Export.SSH.Password!=""||rows[0].DaysLeft!=1{t.Fatalf("isolation: %+v %v",rows,err)}
 if _,err=s.GetByDomain(ctx,"example.test");err==nil{t.Fatal("strict editing silently accepted wrong key")}
 rec,err:=s.UpsertRenewed(ctx,"example.test",false,"","letsencrypt","new","new-key",time.Now().Add(90*24*time.Hour));if err!=nil||!rec.Renewal.Pending()||rec.ExportCredentialError==""||rec.CertPath!="new"{t.Fatalf("renewal: %+v %v",rec,err)}
 var raw string;if err=conn.QueryRow("SELECT export_json FROM certificates WHERE domain='example.test'").Scan(&raw);err!=nil||raw==""{t.Fatal("original export data lost")}
}
