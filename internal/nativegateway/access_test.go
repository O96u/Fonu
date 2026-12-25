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

func TestLocalAccessTelemetry(t *testing.T) {
 trusted, err := parsePrefixes([]string{"10.0.0.1"})
 if err != nil { t.Fatal(err) }
 for _, tc := range []struct{
  peer, forwarded string
  status int
  local bool
 }{
  {"192.168.8.1:80","",200,true},
  {"[::ffff:192.168.0.2]:80","",206,true},
  {"[fd00::1]:80","",200,true},
  {"[::1]:80","",403,true},
  {"127.0.0.1:80","",503,true},
  {"10.0.0.1:80","",200,false},
  {"10.0.0.1:80","invalid",200,false},
  {"10.0.0.1:80","192.168.0.3",200,true},
  {"10.0.0.1:80","203.0.113.5",200,false},
  {"203.0.113.5:80","192.168.0.3",200,false},
  {"100.64.0.1:80","",200,false},
 } {
  r := httptest.NewRequest("GET","http://example.test/",nil)
  r.RemoteAddr = tc.peer
  if tc.forwarded != "" { r.Header.Set("X-Forwarded-For",tc.forwarded) }
  var logged, observed, ran bool
  next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request){
   ran = true
   d := Decision{RuleIDs:[]int{930130}}
   if tc.status == 403 { d.Status = 403 }
   captureWAFTrace(req,1,&d)
   if keepRuleEvent(req,d) != (!tc.local || d.Status != 0) { t.Errorf("event %+v",tc) }
   if !keepRuleEvent(req,Decision{Partial:true}) { t.Error("lost partial inspection") }
   w.WriteHeader(tc.status)
   _,_ = w.Write([]byte("result"))
  })
  h := accessHandler(next,"example.test",80,"",logClient(trusted,"X-Forwarded-For"),
   func(logstore.AccessEntry){logged=true},func(string,int,string,int64,int64){observed=true})
  h.ServeHTTP(httptest.NewRecorder(),r)
  if !ran || logged != (!tc.local || tc.status >= 400) || observed == tc.local {
   t.Errorf("%+v ran=%v logged=%v observed=%v",tc,ran,logged,observed)
  }
 }
}
