package analytics

import (
 "context"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"

 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/ingest"
 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/proxy"
)

func TestNativeAccessFeedsDashboard(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 path:=filepath.Join(dir,"access.log")
 in:=ingest.NewService(ingest.NewStore(conn),path,nil,nil,nil,nil,nil)
 in.EnableDirectAccess()
 writer:=nativegateway.NewDirectAccessLog(in.WriteAccessBatch)
 defer writer.Close()
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(200)}))
 defer upstream.Close()
 rule:=proxy.Rule{ID:1,Name:"web",Enabled:true,ListenIPv4:true,ListenPort:18080,Upstream:upstream.URL,Domain:"example.test"}
 snap,report:=nativegateway.Compile([]proxy.Rule{rule},nativegateway.CompileOptions{OnAccess:writer.Write,GlobalBlacklist:[]string{"198.51.100.2"}})
 if !report.Ready{t.Fatalf("%+v",report)}
 defer snap.Discard()
 h:=snap.Handler(nativegateway.ListenerKey{Network:"tcp4",Port:18080})
 for _,tc:=range []struct{host,ip string;status int}{{"example.test","192.0.2.1",200},{"example.test","198.51.100.2",403},{"unknown.test","192.0.2.1",404}}{
  req:=httptest.NewRequest("GET","http://"+tc.host+"/check?token=hidden",nil);req.RemoteAddr=tc.ip+":1234"
  w:=httptest.NewRecorder();h.ServeHTTP(w,req)
  if w.Code!=tc.status{t.Fatalf("status %d want %d",w.Code,tc.status)}
 }
 if err=writer.Close();err!=nil{t.Fatal(err)}
 if writer.Completed()!=3||writer.Failures()!=0{t.Fatalf("access persisted=%d failed=%d",writer.Completed(),writer.Failures())}
 n,err:=in.CountAccessEvents(ctx);if err!=nil||n!=3{t.Fatalf("raw %d %v",n,err)}
 if _,err=os.Stat(path);!os.IsNotExist(err){t.Fatalf("legacy file unexpectedly written: %v",err)}
 overview,err:=New(conn,nil,in).OverviewFor(ctx,"7d",true);if err!=nil{t.Fatal(err)}
 if overview.KPI.TotalRequests!=3||overview.KPI.UniqueIPs!=2||overview.Funnel.Blocked403!=1{t.Fatalf("kpi=%+v funnel=%+v",overview.KPI,overview.Funnel)}
}
