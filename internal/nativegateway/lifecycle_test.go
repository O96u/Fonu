package nativegateway

import (
 "net"
 "errors"
 "os"
 "syscall"
 "io"
 "net/http"
 "net/http/httptest"
 "net/netip"
 "strings"
 "strconv"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)
func TestLimitsPerIPAndCapacity(t *testing.T){
 l:=newRequestLimits(proxy.SecurityConfig{RateLimit:&proxy.RateLimitConfig{Enabled:true,Rate:2,Burst:1},ConnLimit:&proxy.ConnLimitConfig{Enabled:true,Max:1}})
 now:=time.Now();l.now=func()time.Time{return now};l.maxIPs=2
 a:=netip.MustParseAddr("192.0.2.1");b:=netip.MustParseAddr("192.0.2.2");c:=netip.MustParseAddr("192.0.2.3")
 release,ok:=l.acquire(a);if !ok{t.Fatal("first denied")}
 if _,ok=l.acquire(a);ok{t.Fatal("concurrency limit bypass")}
 other,ok:=l.acquire(b);if !ok{t.Fatal("other IP denied")}
 if _,ok=l.acquire(c);ok{t.Fatal("table cap bypass")}
 release();release()
 again,ok:=l.acquire(a);if !ok{t.Fatal("second denied")};again()
 if _,ok=l.acquire(a);ok{t.Fatal("rate exceeded")}
 now=now.Add(time.Second)
 again,ok=l.acquire(a);if !ok{t.Fatal("refill failed")};again()
 now=now.Add(11*time.Minute)
 if _,ok=l.acquire(c);!ok{t.Fatal("idle eviction failed")}
 other()
}
func TestKnownBodyLimitAndRatePolicy(t *testing.T){
 r:=routeRule();r.Security.MaxBodyMB=1;r.Security.RateLimit=&proxy.RateLimitConfig{Enabled:true,Rate:1,Burst:1}
 s,report:=Compile([]proxy.Rule{r},CompileOptions{Transport:memoryTransport{}})
 if !report.Ready{t.Fatalf("%+v",report)}
 h:=s.Handler(ListenerKey{"tcp4",18080})
 req:=httptest.NewRequest("POST","http://example.test/",strings.NewReader(strings.Repeat("a",1024*1024+1)));req.RemoteAddr="192.0.2.1:1000"
 w:=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=413{t.Fatalf("body=%d",w.Code)}
 for _,want:=range []int{200,429}{
  req=httptest.NewRequest("GET","http://example.test/",nil);req.RemoteAddr="192.0.2.1:1000"
  w=httptest.NewRecorder();h.ServeHTTP(w,req);if w.Code!=want{t.Fatalf("rate=%d want=%d",w.Code,want)}
 }
}
func TestListenerRollback(t *testing.T){
 held,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer held.Close()
 free,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)}
 port:=free.Addr().(*net.TCPAddr).Port;free.Close()
 r:=routeRule();r.ListenPort=port;r.Security=proxy.SecurityConfig{}
 makeSnapshot:=func(rules ...proxy.Rule)*Snapshot{
  s,report:=Compile(rules,CompileOptions{Transport:memoryTransport{}})
  if !report.Ready{t.Fatalf("%+v",report)};return s
 }
 m:=NewLoopbackManager(func(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Header.Get("X-Test")!="test"{http.Error(w,"forbidden",403);return};next.ServeHTTP(w,r)})})
 defer m.Close()
 first:=makeSnapshot(r);if err=m.Apply(first);err!=nil{t.Fatal(err)}
 r2:=r;r2.ID=2;r2.Domain="new.test";r2.ListenPort=held.Addr().(*net.TCPAddr).Port
 if err=m.Apply(makeSnapshot(r,r2));err==nil{t.Fatal("occupied port accepted")}
 if m.active.Load()!=first{t.Fatal("failed update changed snapshot")}
 r.Domain="new.test";updated:=makeSnapshot(r)
 if err=m.Apply(updated);err!=nil{t.Fatal(err)}
 if m.active.Load()!=updated{t.Fatal("update failed")}
 client:=&http.Client{Timeout:2*time.Second}
 addr:="http://"+net.JoinHostPort("127.0.0.1",strconv.Itoa(port))
 for _,tc:=range []struct{host string;status int}{{"example.test",404},{"new.test",200}}{
  req,_:=http.NewRequest("GET",addr,nil);req.Host=tc.host;req.Header.Set("X-Test","test")
  resp,err:=client.Do(req);if err!=nil{t.Fatal(err)};resp.Body.Close();if resp.StatusCode!=tc.status{t.Fatalf("%s: %d",tc.host,resp.StatusCode)}
 }
}

type consumeBodyTransport struct{}
func(consumeBodyTransport)RoundTrip(r *http.Request)(*http.Response,error){
 if _,err:=io.Copy(io.Discard,r.Body);err!=nil{return nil,err}
 return memoryTransport{}.RoundTrip(r)
}
func TestUnknownLengthStreamingBodyLimit(t *testing.T){
 r:=routeRule();r.Security.MaxBodyMB=1
 s,report:=Compile([]proxy.Rule{r},CompileOptions{Transport:consumeBodyTransport{}})
 if !report.Ready{t.Fatalf("%+v",report)}
 for _,tc:=range []struct{n,status int}{{1024*1024,200},{1024*1024+1,413}}{
  req:=httptest.NewRequest("POST","http://example.test/",strings.NewReader(strings.Repeat("a",tc.n)))
  req.ContentLength=-1;req.TransferEncoding=[]string{"chunked"};req.RemoteAddr="192.0.2.1:1000"
  w:=httptest.NewRecorder();s.Handler(ListenerKey{"tcp4",18080}).ServeHTTP(w,req)
  if w.Code!=tc.status{t.Fatalf("%d: got %d expected %d",tc.n,w.Code,tc.status)}
 }
}

func TestPreparedPublicationAbortKeepsOldSnapshot(t *testing.T){
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 old:=&Snapshot{listeners:map[ListenerKey]*listener{}}
 if err:=m.Apply(old);err!=nil{t.Fatal(err)}
 next:=&Snapshot{listeners:map[ListenerKey]*listener{}}
 publish,abort,err:=m.Prepare(next);if err!=nil{t.Fatal(err)}
 if m.active.Load()!=old{t.Fatal("candidate prematurely activated")}
 abort();publish()
 if m.active.Load()!=old||m.Status().Revision!=1{t.Fatal("aborted publication changed live state")}
 publish,abort,err=m.Prepare(next);if err!=nil{t.Fatal(err)}
 publish();abort()
 if m.active.Load()!=next||m.Status().Revision!=2{t.Fatal("commit did not activate")}
}
func TestNativeManagerReservesAdminPort(t *testing.T){
 m:=NewDevelopmentManager(6893);defer m.Close()
 candidate:=&Snapshot{listeners:map[ListenerKey]*listener{{Network:"tcp4",Port:6893}:{routes:map[string]route{}}}}
 if err:=m.Apply(candidate);err==nil{t.Fatal("admin port accepted")}
 if m.active.Load()!=nil{t.Fatal("failed publication activated")}
}

func TestListenerBindFailureExplanationAndRollback(t *testing.T){
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 old:=&Snapshot{listeners:map[ListenerKey]*listener{}}
 if err:=m.Apply(old);err!=nil{t.Fatal(err)}
 m.bind=func(k ListenerKey)(net.Listener,error){return nil,&net.OpError{Op:"listen",Net:k.Network,Err:os.NewSyscallError("bind",syscall.EACCES)}}
 key:=ListenerKey{Network:"tcp4",Port:443}
 candidate:=&Snapshot{listeners:map[ListenerKey]*listener{key:{routes:map[string]route{}}}}
 err:=m.Apply(candidate)
 if err==nil||!errors.Is(err,os.ErrPermission)||!strings.Contains(err.Error(),"443")||!strings.Contains(err.Error(),"低端口绑定权限"){t.Fatalf("unexpected permission error: %v",err)}
 if m.active.Load()!=old||m.Status().Revision!=1{t.Fatal("permission failure changed active snapshot")}
 if err:=listenerBindError(ListenerKey{Network:"tcp6",Port:443},syscall.EADDRINUSE);!strings.Contains(err.Error(),"占用")||!errors.Is(err,syscall.EADDRINUSE){t.Fatalf("wrong conflict explanation: %v",err)}
 if err:=listenerBindError(ListenerKey{Network:"tcp4",Port:9443},syscall.EACCES);strings.Contains(err.Error(),"低端口")||!errors.Is(err,os.ErrPermission){t.Fatalf("wrong high port explanation: %v",err)}
 if err:=listenerBindError(ListenerKey{Network:"tcp6",Port:9443},syscall.EAFNOSUPPORT);!strings.Contains(err.Error(),"地址族"){t.Fatalf("wrong family explanation: %v",err)}
}
