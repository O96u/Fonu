package nativegateway
import(
 "io"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "os"
 "strings"
 "testing"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/proxy"
)
func TestNativeAccessLogPipeline(t *testing.T){
 path:=filepath.Join(t.TempDir(),"access.log")
 log:=NewAccessLog(path);defer log.Close()
 r:=routeRule()
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,req *http.Request){
  body,_:=io.ReadAll(req.Body);if string(body)!="hello"{t.Errorf("body %q",body)}
  _,_=w.Write([]byte("world"))
 }))
 defer upstream.Close();r.Upstream=upstream.URL
 s,report:=Compile([]proxy.Rule{r},CompileOptions{OnAccess:log.Write})
 if !report.Ready{t.Fatalf("%+v",report)}
 req:=httptest.NewRequest("POST","http://example.test/api?secret=hidden",strings.NewReader("hello"));req.RemoteAddr="192.0.2.3:1000"
 w:=httptest.NewRecorder();s.Handler(ListenerKey{"tcp4",18080}).ServeHTTP(w,req)
 req=httptest.NewRequest("GET","http://example.test/blocked",nil);req.RemoteAddr="198.51.100.1:1000"
 w=httptest.NewRecorder();s.Handler(ListenerKey{"tcp4",18080}).ServeHTTP(w,req)
 raw,err:=os.ReadFile(path);if err!=nil{t.Fatal(err)}
 lines:=strings.Split(strings.TrimSpace(string(raw)),"\n");if len(lines)!=2{t.Fatalf("%q",raw)}
 a,ok:=logstore.ParseAccess(lines[0]);if !ok||a.Status!=200||a.ClientIP!="192.0.2.3"||a.ServerPort!=18080||a.Path!="/api"||a.RequestLength!=5||a.BytesSent!=5{t.Fatalf("%+v %v",a,ok)}
 b,ok:=logstore.ParseAccess(lines[1]);if !ok||b.Status!=403{t.Fatalf("%+v %v",b,ok)}
 if strings.Contains(string(raw),"hidden"){t.Fatal("query leaked")}
}
