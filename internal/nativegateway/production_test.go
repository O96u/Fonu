package nativegateway

import (
 "bufio"
 "context"
 "errors"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "net/netip"
 "net/url"
 "strconv"
 "strings"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/logstore"
)

type failedTransport struct{err error}
func(t failedTransport)RoundTrip(*http.Request)(*http.Response,error){return nil,t.err}
type upstreamTimeout struct{}
func(upstreamTimeout)Error()string{return "private upstream timeout"}
func(upstreamTimeout)Timeout()bool{return true}
func(upstreamTimeout)Temporary()bool{return true}
type statusTransport int
func(t statusTransport)RoundTrip(r *http.Request)(*http.Response,error){
 return &http.Response{StatusCode:int(t),Header:http.Header{"Content-Type":[]string{"text/plain"}},Body:io.NopCloser(strings.NewReader("upstream original")),ContentLength:17,Request:r},nil
}
func TestGatewayErrorResponseAndMetrics(t *testing.T){
 m:=&gatewayMetrics{}
 for _,tc:=range []struct{status int;accept,method string}{
  {403,"text/html","GET"},{429,"application/json","GET"},{502,"text/html","HEAD"},{503,"text/html","GET"},{504,"text/plain","GET"},
 }{
  req:=httptest.NewRequest(tc.method,"http://private.example/secret?token=private",nil);req.Header.Set("Accept",tc.accept)
  w:=httptest.NewRecorder()
  m.wrap(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){writeGatewayError(w,r,tc.status,"gateway error")})).ServeHTTP(w,req)
  if w.Code!=tc.status||w.Header().Get("Cache-Control")!="no-store"||w.Header().Get("X-Content-Type-Options")!="nosniff"{t.Fatalf("error response: %d %v",w.Code,w.Header())}
  if tc.method=="HEAD"{if w.Body.Len()!=0{t.Fatal("HEAD body")};continue}
  if strings.Contains(w.Body.String(),"private"){t.Fatal("request detail leaked")}
  if tc.accept=="text/html"&&!strings.Contains(w.Body.String(),"Fonu Gateway"){t.Fatal("HTML page missing")}
  if tc.accept!="text/html"&&w.Body.String()!="gateway error\n"{t.Fatal("text response changed")}
 }
 s:=m.status()
 if s.Requests!=5||s.Completed!=5||s.Active!=0||s.Forbidden!=1||s.RateLimited!=1||s.BadGateway!=1||s.Unavailable!=1||s.GatewayTimeout!=1{t.Fatalf("%+v",s)}
}
func TestUpstreamTimeoutClassificationAndPassThrough(t *testing.T){
 target,_:=url.Parse("http://private.test")
 for _,tc:=range []struct{transport http.RoundTripper;want int}{
  {failedTransport{errors.New("private upstream details")},502},{failedTransport{upstreamTimeout{}},504},{statusTransport(503),503},
 }{
  m:=&gatewayMetrics{}
  h:=m.wrap(NewProxy(target,nil,nil,tc.transport))
  req:=httptest.NewRequest("GET","http://example.test/",nil);req.Header.Set("Accept","text/html")
  w:=httptest.NewRecorder();h.ServeHTTP(w,req)
  if w.Code!=tc.want{t.Fatalf("got %d want %d",w.Code,tc.want)}
  if strings.Contains(w.Body.String(),"private"){t.Fatal("upstream error leaked")}
  s:=m.status()
  if tc.want==503{if w.Body.String()!="upstream original"||s.Upstream5xx!=1||s.Unavailable!=0{t.Fatalf("upstream replaced or miscounted: %q %+v",w.Body.String(),s)}}
  if tc.want==504&&s.GatewayTimeout!=1{t.Fatal("timeout metric missing")}
  if tc.want==502&&s.BadGateway!=1{t.Fatal("bad gateway metric missing")}
 }
}
func freePort(t *testing.T)int{
 t.Helper()
 ln,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer ln.Close()
 return ln.Addr().(*net.TCPAddr).Port
}
func TestPublicationReusesLimitsAndWAF(t *testing.T){
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 r:=routeRule();r.ListenPort=freePort(t)
 r.Security=proxy.SecurityConfig{RateLimit:&proxy.RateLimitConfig{Enabled:true,Rate:1,Burst:1},ConnLimit:&proxy.ConnLimitConfig{Enabled:true,Max:1},WAFMode:"detect"}
 compile:=func(rule proxy.Rule)*Snapshot{
  t.Helper();s,report:=m.Compile([]proxy.Rule{rule},CompileOptions{Transport:memoryTransport{},WAFDefaultMode:"off"})
  if !report.Ready{t.Fatalf("%+v",report)};return s
 }
 first:=compile(r);if err:=m.Apply(first);err!=nil{t.Fatal(err)}
 old:=first.limits[r.ID];now:=time.Now();old.now=func()time.Time{return now}
 ip:=netip.MustParseAddr("192.0.2.1")
 release,ok:=old.acquire(ip);if !ok{t.Fatal("initial request denied")}
 r.Name="renamed"
 next:=compile(r)
 if next.limits[r.ID]!=old{t.Fatal("rate state lost")}
 if first.admissions[r.ID]==nil||next.admissions[r.ID]!=first.admissions[r.ID]{t.Fatal("WAF admission state lost")}
 var releases []func()
 for i:=0;i<cap(first.admissions[r.ID].responses);i++{
  release,ok:=tryWAFSlot(first.admissions[r.ID].responses);if !ok{t.Fatal("unexpected rejection")}
  releases=append(releases,release)
 }
 if _,ok:=tryWAFSlot(next.admissions[r.ID].responses);ok{t.Fatal("reload reset WAF capacity")}
 for _,release:=range releases{release()}
 for key,e:=range first.engines{if next.engines[key]!=e{t.Fatal("WAF recompiled")}}
 commit,abort,err:=m.Prepare(next);if err!=nil{t.Fatal(err)};abort();commit()
 if m.active.Load()!=first{t.Fatal("abort changed live snapshot")}
 next=compile(r);if err=m.Apply(next);err!=nil{t.Fatal(err)}
 if _,ok=next.limits[r.ID].acquire(ip);ok{t.Fatal("concurrent request bypassed after reload")}
 release()
 release,ok=next.limits[r.ID].acquire(ip);if !ok{t.Fatal("remaining token lost")};release()
 if _,ok=next.limits[r.ID].acquire(ip);ok{t.Fatal("rate bucket reset on reload")}
 r.Security.RateLimit=&proxy.RateLimitConfig{Enabled:true,Rate:2,Burst:1}
 changed:=compile(r);defer changed.Discard()
 if changed.limits[r.ID]==old{t.Fatal("changed policy reused")}
}
func TestWAFGlobalCapacityFailsClosed(t *testing.T){
 for i:=0;i<maxWAFTransactions;i++{wafSlots<-struct{}{}}
 defer func(){for i:=0;i<maxWAFTransactions;i++{<-wafSlots}}()
 engine:=&Engine{mode:Block,slots:make(chan struct{},16),bodyLimit:BodyLimit,profile:proxy.DefaultWAFProfile()}
 target,_:=url.Parse("http://example.test")
 m:=&gatewayMetrics{}
 var entry logstore.AccessEntry
 h:=m.wrap(accessHandler(NewProxy(target,engine,nil,memoryTransport{}),"example.test",80,"upstream.test",func(*http.Request)netip.Addr{return netip.MustParseAddr("192.0.2.1")},func(e logstore.AccessEntry){entry=e},nil))
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","http://example.test/",nil))
 if w.Header().Get("Retry-After")!="1"||entry.Gateway==nil||entry.Gateway.Failure!="waf_queue_timeout"||entry.Gateway.Resource!="global"||entry.WAFInspected{t.Fatalf("diagnostic: %+v",entry.Gateway)}
 if w.Code!=503||len(engine.slots)!=0{t.Fatalf("WAF overload: %d slots=%d",w.Code,len(engine.slots))}
 if s:=m.status();s.WAFOverload!=1||s.WAFRequests!=1||s.Unavailable!=1{t.Fatalf("%+v",s)}
}
func TestSSEContinuesAcrossPublication(t *testing.T){
 finish:=make(chan struct{})
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","text/event-stream");_,_=io.WriteString(w,"data: first\n\n");w.(http.Flusher).Flush()
  select{case <-finish:_,_=io.WriteString(w,"data: last\n\n");w.(http.Flusher).Flush();case <-r.Context().Done():}
 }))
 defer upstream.Close()
 replacement:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=io.WriteString(w,"new")}));defer replacement.Close()
 r:=routeRule();r.ListenPort=freePort(t);r.Upstream=upstream.URL;r.Security=proxy.SecurityConfig{}
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 publish:=func(){t.Helper();s,report:=m.Compile([]proxy.Rule{r},CompileOptions{});if !report.Ready{t.Fatalf("%+v",report)};if err:=m.Apply(s);err!=nil{t.Fatal(err)}}
 publish()
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 client:=&http.Client{Timeout:5*time.Second};defer client.CloseIdleConnections()
 front:="http://"+net.JoinHostPort("127.0.0.1",strconv.Itoa(r.ListenPort))
 request:=func()*http.Response{t.Helper();req,_:=http.NewRequestWithContext(ctx,"GET",front,nil);req.Host="example.test";resp,err:=client.Do(req);if err!=nil{t.Fatal(err)};return resp}
 old:=request();defer old.Body.Close();reader:=bufio.NewReader(old.Body)
 if line,err:=reader.ReadString('\n');err!=nil||line!="data: first\n"{t.Fatalf("%q %v",line,err)}
 r.Upstream=replacement.URL;publish()
 fresh:=request();body,err:=io.ReadAll(fresh.Body);fresh.Body.Close()
 if err!=nil||string(body)!="new"{t.Fatalf("new request %q %v",body,err)}
 close(finish)
 tail,err:=io.ReadAll(reader);if err!=nil||!strings.Contains(string(tail),"data: last"){t.Fatalf("old stream interrupted: %q %v",tail,err)}
 if m.Status().Revision!=2||m.Status().Metrics.Requests!=2{t.Fatalf("%+v",m.Status())}
}
func BenchmarkNativeGateway(b *testing.B){
 for _,mode:=range []string{"off","detect","block"}{
  b.Run(mode,func(b *testing.B){
   r:=routeRule();r.Security=proxy.SecurityConfig{}
   s,report:=Compile([]proxy.Rule{r},CompileOptions{WAFDefaultMode:mode,Transport:memoryTransport{}})
   if !report.Ready{b.Fatalf("%+v",report)};defer s.Discard()
   h:=s.Handler(ListenerKey{"tcp4",18080});b.ReportAllocs();b.ResetTimer()
   for i:=0;i<b.N;i++{
    req:=httptest.NewRequest("GET","http://example.test/index.html",nil);req.Header.Set("User-Agent","Fonu-test");req.Header.Set("Accept","*/*")
    w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=200{b.Fatalf("unexpected %d",w.Code)}
   }
  })
 }
}

func TestUpstream503Diagnostic(t *testing.T){
 target,_:=url.Parse("http://upstream.test")
 var entry logstore.AccessEntry
 h:=accessHandler(NewProxy(target,nil,nil,statusTransport(503)),"example.test",80,"upstream.test",func(*http.Request)netip.Addr{return netip.MustParseAddr("192.0.2.1")},func(e logstore.AccessEntry){entry=e},nil)
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","http://example.test/",nil))
 if w.Code!=503||entry.Gateway==nil||entry.Gateway.Failure!="upstream_503"||entry.WAFInspected{t.Fatalf("upstream diagnostic: %+v status=%d",entry.Gateway,w.Code)}
}
