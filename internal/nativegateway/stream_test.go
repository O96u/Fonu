package nativegateway
import(
 "bufio"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "strconv"
 "strings"
 "sync/atomic"
 "testing"
 "time"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/proxy"
)
func TestNativeUpgradeTransferAndClose(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  c,b,err:=http.NewResponseController(w).Hijack();if err!=nil{return};defer c.Close()
  _,_=b.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n");_ = b.Flush()
  _,_=io.Copy(c,c)
 }))
 defer upstream.Close()
 free,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)}
 port:=free.Addr().(*net.TCPAddr).Port;free.Close()
 r:=routeRule();r.ListenPort=port;r.Upstream=upstream.URL;r.Security=proxy.SecurityConfig{}
 var up,down atomic.Int64
 entries:=make(chan logstore.AccessEntry,1)
 candidate,report:=Compile([]proxy.Rule{r},CompileOptions{OnAccess:func(e logstore.AccessEntry){entries<-e},OnBytes:func(_ string,_ int,_ string,u,d int64){up.Add(u);down.Add(d)}})
 if !report.Ready{t.Fatalf("%+v",report)}
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 if err=m.Apply(candidate);err!=nil{t.Fatal(err)}
 c,err:=net.DialTimeout("tcp4",net.JoinHostPort("127.0.0.1",strconv.Itoa(port)),time.Second);if err!=nil{t.Fatal(err)};defer c.Close()
 _=c.SetDeadline(time.Now().Add(4*time.Second))
 _,_=io.WriteString(c,"GET / HTTP/1.1\r\nHost: example.test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
 br:=bufio.NewReader(c)
 resp,err:=http.ReadResponse(br,&http.Request{Method:"GET"});if err!=nil||resp.StatusCode!=101{t.Fatalf("upgrade: %v %v",resp,err)}
 _,_=io.WriteString(c,"hello")
 data:=make([]byte,5);if _,err=io.ReadFull(br,data);err!=nil||string(data)!="hello"{t.Fatalf("echo: %q %v",data,err)}
 deadline:=time.Now().Add(time.Second)
 for (up.Load()<5||down.Load()<5)&&time.Now().Before(deadline){time.Sleep(time.Millisecond)}
 if up.Load()!=5||down.Load()!=5{t.Fatalf("live bytes %d %d",up.Load(),down.Load())}
 if m.Status().Connections!=1{t.Fatal("upgraded socket missing")}
 empty:=&Snapshot{listeners:map[ListenerKey]*listener{}}
 if err=m.Apply(empty);err!=nil{t.Fatal(err)}
 if _,err=br.ReadByte();err==nil{t.Fatal("removed listener left upgraded socket open")}
 select{case e:=<-entries:if e.Status!=101||e.RequestLength!=5||e.BytesSent!=5{t.Fatalf("%+v",e)};case <-time.After(3*time.Second):t.Fatal("access record missing")}
}
func TestStreamingDAVWithoutWAF(t *testing.T){
 body:=strings.Repeat("x",2*1024*1024)
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="PUT"{t.Errorf("method %s",r.Method)}
  n,err:=io.Copy(io.Discard,r.Body);if err!=nil||n!=int64(len(body)){t.Errorf("upstream body %d %v",n,err)}
  w.WriteHeader(201)
 }))
 defer upstream.Close();r:=routeRule();r.Upstream=upstream.URL;r.Security=proxy.SecurityConfig{}
 var up int64
 s,report:=Compile([]proxy.Rule{r},CompileOptions{OnBytes:func(_ string,_ int,_ string,u,d int64){up+=u}})
 if !report.Ready{t.Fatalf("%+v",report)}
 req:=httptest.NewRequest("PUT","http://example.test/dav/file",strings.NewReader(body));w:=httptest.NewRecorder()
 s.Handler(ListenerKey{"tcp4",18080}).ServeHTTP(w,req)
 if w.Code!=201||up!=int64(len(body)){t.Fatalf("%d %d",w.Code,up)}
}
