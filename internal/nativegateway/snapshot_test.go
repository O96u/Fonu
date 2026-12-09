package nativegateway

import (
 "github.com/fonu/fonu/internal/logstore"
 "net/http"
 "net/http/httptest"
 "testing"
 "github.com/fonu/fonu/internal/proxy"
)
func routeRule()proxy.Rule{
 return proxy.Rule{ID:1,Name:"Test",Enabled:true,ListenIPv4:true,ListenPort:18080,Upstream:"http://127.0.0.1:19000",Domain:"example.test",Security:proxy.SecurityConfig{IPWhitelistMode:true,IPWhitelist:[]string{"192.0.2.0/24"},BlockSensitivePaths:true}}
}
func TestCompilePolicy(t *testing.T){
 r:=routeRule()
 snap,report:=Compile([]proxy.Rule{r},CompileOptions{GlobalBlacklist:[]string{"192.0.2.8"},Trusted:[]string{"127.0.0.1"},TrustedHeader:"X-Forwarded-For",Transport:memoryTransport{}})
 if !report.Ready||snap==nil||report.Routes!=1{t.Fatalf("%+v",report)}
 h:=snap.Handler(ListenerKey{"tcp4",18080})
 for _,tc:=range []struct{peer,xff,host,path string;status int}{
 {"192.0.2.3:1000","","example.test","/",200},
 {"192.0.2.8:1000","","example.test","/",403},
 {"198.51.100.1:1000","192.0.2.3","example.test","/",403},
 {"127.0.0.1:1000","192.0.2.3","example.test","/",200},
 {"127.0.0.1:1000","192.0.2.3, 198.51.100.1","example.test","/",403},
 {"192.0.2.3:1000","","example.test","/.git/config",403},
 {"192.0.2.3:1000","","other.test","/",404},
 }{
  req:=httptest.NewRequest("GET","http://"+tc.host+tc.path,nil);req.RemoteAddr=tc.peer;req.Header.Set("X-Forwarded-For",tc.xff)
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=tc.status{t.Errorf("%+v status %d",tc,w.Code)}
 }
}
func TestCompileRejectsUnsupportedAndTLS(t *testing.T){
 r:=routeRule();r.LegacyConfigMode="custom"
 if snap,report:=Compile([]proxy.Rule{r},CompileOptions{});snap!=nil||report.Ready||len(report.Issues)==0{t.Fatalf("%+v",report)}
 r.LegacyConfigMode="auto";r.HTTPSEnabled=true
 if snap,report:=Compile([]proxy.Rule{r},CompileOptions{});snap!=nil||report.Ready{t.Fatal("missing certificate accepted")}
}

func TestExistingRegionPolicyPreserved(t *testing.T) {
 r := routeRule()
 r.Security = proxy.SecurityConfig{ChinaOnly: true, IPWhitelist: []string{"198.51.100.2"}}
 opts := CompileOptions{China: []string{"192.0.2.0/24"}, GlobalBlacklist: []string{"192.0.2.9"}, GlobalWhitelist: []string{"198.51.100.3"}, Transport: memoryTransport{}}
 s, report := Compile([]proxy.Rule{r}, opts)
 if !report.Ready || s == nil { t.Fatalf("%+v", report) }
 h := s.Handler(ListenerKey{"tcp4", 18080})
 for _, tc := range []struct{ip string; status int}{
  {"192.0.2.1",200}, {"192.0.2.9",403}, {"198.51.100.1",403},
  {"198.51.100.2",200}, {"198.51.100.3",200}, {"10.0.0.1",200},
 }{
  req := httptest.NewRequest("GET", "http://example.test/", nil)
  req.RemoteAddr = tc.ip+":1234"
  w := httptest.NewRecorder()
  h.ServeHTTP(w,req)
  if w.Code != tc.status { t.Errorf("%s got %d want %d",tc.ip,w.Code,tc.status) }
 }
}

func TestRegionControlIndependentOfWAFMode(t *testing.T){
 for _,mode:=range []string{"off","detect","block"}{
  t.Run(mode,func(t *testing.T){
   r:=routeRule();r.Security=proxy.SecurityConfig{ChinaOnly:true,WAFMode:mode}
   calls:=0
   s,report:=Compile([]proxy.Rule{r},CompileOptions{China:[]string{"192.0.2.0/24"},GlobalBlacklist:[]string{"192.0.2.9"},Transport:memoryTransport{},OnDecision:func(_ proxy.Rule,_ *http.Request,_ Decision){calls++}})
   if !report.Ready{t.Fatalf("%+v",report)}
   defer s.Discard()
   h:=s.Handler(ListenerKey{"tcp4",18080})
   for _,tc:=range []struct{ip string;status int}{{"198.51.100.1",403},{"192.0.2.9",403},{"192.0.2.10",200},{"10.0.0.10",200}}{
    req:=httptest.NewRequest("GET","http://"+r.Domain+"/",nil)
    req.RemoteAddr=tc.ip+":1234";req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
    before:=calls;w:=httptest.NewRecorder();h.ServeHTTP(w,req)
    if w.Code!=tc.status{t.Fatalf("%s: %s returned %d wanted %d",mode,tc.ip,w.Code,tc.status)}
    if tc.status==403&&calls!=before{t.Fatal("region/deny policy must precede WAF")}
   }
  })
 }
}

func TestServiceFrequencyPolicyFromCompiledRoute(t *testing.T){
 a:=routeRule();a.Security=proxy.SecurityConfig{FrequentAccessThreshold:300}
 b:=a;b.ID=2;b.Domain="other.test";b.Security.FrequentAccessThreshold=-1
 c:=a;c.ID=3;c.Domain="inherit.test";c.Security.FrequentAccessThreshold=0
 var entries []logstore.AccessEntry
 snap,report:=Compile([]proxy.Rule{a,b,c},CompileOptions{WAFDefaultMode:"off",Transport:memoryTransport{},OnAccess:func(e logstore.AccessEntry){entries=append(entries,e)}})
 if !report.Ready||snap==nil{t.Fatalf("%+v",report)}
 defer snap.Discard()
 h:=snap.Handler(ListenerKey{"tcp4",18080})
 for _,host:=range []string{a.Domain,b.Domain,c.Domain}{
  req:=httptest.NewRequest("GET","http://"+host+"/index.html",nil)
  req.RemoteAddr="192.0.2.1:1000";req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
  w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=200{t.Fatalf("%s: %d",host,w.Code)}
 }
 if len(entries)!=3||entries[0].NotifyServiceID!=a.ID||entries[0].NotifyFrequentThreshold!=300||entries[1].NotifyServiceID!=b.ID||entries[1].NotifyFrequentThreshold!=-1||entries[2].NotifyFrequentThreshold!=0{t.Fatalf("unexpected route notification metadata: %+v",entries)}
}
