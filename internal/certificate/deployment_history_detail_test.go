package certificate
import("context";"path/filepath";"testing";"time";"github.com/fonu/fonu/internal/db")
func TestDeploymentHistoryDetailAndAtomicMetadata(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=NewStore(conn)
 if _,err=s.Upsert(ctx,"example.test",false,"","letsencrypt","cert","key",time.Now().Add(time.Hour),"ok","");err!=nil{t.Fatal(err)}
 if err=s.AddDeploymentEvent(ctx,"example.test","ssh","sync",false,"permission denied");err!=nil{t.Fatal(err)}
 events,err:=s.DeploymentHistory(ctx,"example.test");if err!=nil||len(events)!=1||events[0].OK||events[0].Detail!="permission denied"{t.Fatalf("events: %+v %v",events,err)}
 id:=int64(5)
 if err=s.UpdateMetaWithDNS(ctx,"example.test","new",ExportConfig{},&id);err!=nil{t.Fatal(err)}
 rec,err:=s.GetForRenewal(ctx,"example.test");if err!=nil||rec.Name!="new"||rec.DNSConfigID!=5{t.Fatalf("record: %+v %v",rec,err)}
 if _,err=conn.Exec("CREATE TRIGGER reject_metadata BEFORE UPDATE ON certificates WHEN NEW.name='reject' BEGIN SELECT RAISE(ABORT,'test failure'); END");err!=nil{t.Fatal(err)}
 id=6
 if err=s.UpdateMetaWithDNS(ctx,"example.test","reject",ExportConfig{},&id);err==nil{t.Fatal("expected rollback")}
 rec,err=s.GetForRenewal(ctx,"example.test");if err!=nil||rec.Name!="new"||rec.DNSConfigID!=5{t.Fatalf("partial save: %+v %v",rec,err)}
}
