package service
import(
 "bytes"
 "context"
 "path/filepath"
 "testing"
 "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/proxy"
)
func TestCustomIconStoredAndRemovedWithRule(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 svc:=newTestProxyService(t,config.Config{DataDir:dir},conn,proxy.NewStore(conn),certificate.NewStore(conn),nil)
 rule,err:=svc.Create(ctx,proxy.CreateInput{Upstream:"http://127.0.0.1:3000",Hosts:[]string{"icon.example.com"},ListenPort:8080,ListenIPv4:true,Enabled:false});if err!=nil{t.Fatal(err)}
 data:=[]byte("fixture")
 if _,err=svc.SaveCustomFavicon(ctx,rule.ID,data);err!=nil{t.Fatal(err)}
 got,err:=svc.CustomFavicon(ctx,rule.ID);if err!=nil||!bytes.Equal(got,data){t.Fatalf("icon persistence %v",err)}
 if _,err=svc.SaveCustomFavicon(ctx,rule.ID,nil);err!=nil{t.Fatal(err)}
 got,err=svc.CustomFavicon(ctx,rule.ID);if err!=nil||len(got)!=0{t.Fatal("reset failed")}
 if _,err=svc.SaveCustomFavicon(ctx,rule.ID,data);err!=nil{t.Fatal(err)}
 if err=svc.Delete(ctx,rule.ID);err!=nil{t.Fatal(err)}
 got,err=svc.CustomFavicon(ctx,rule.ID);if err!=nil||len(got)!=0{t.Fatal("orphan icon")}
}
