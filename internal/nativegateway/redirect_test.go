package nativegateway
import(
 "crypto/tls"
 "net"
 "net/http"
 "net/http/httptest"
 "strconv"
 "testing"
 "time"
 "github.com/fonu/fonu/internal/proxy"
)
func TestSamePortRedirectAndTLS(t *testing.T){
 certServer:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){}));defer certServer.Close()
 free,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)}
 port:=free.Addr().(*net.TCPAddr).Port;free.Close()
 r:=routeRule();r.ListenPort=port;r.HTTPSEnabled=true;r.HTTPRedirect=true;r.Security=proxy.SecurityConfig{}
 s,report:=Compile([]proxy.Rule{r},CompileOptions{Certificate:func(string)(*tls.Certificate,error){return &certServer.TLS.Certificates[0],nil},Transport:memoryTransport{}})
 if !report.Ready{t.Fatalf("%+v",report)}
 m:=NewLoopbackManager(func(h http.Handler)http.Handler{return h});defer m.Close()
 if err=m.Apply(s);err!=nil{t.Fatal(err)}
 addr:=net.JoinHostPort("127.0.0.1",strconv.Itoa(port))
 client:=&http.Client{Timeout:3*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
 for _,tc:=range []struct{host string;status int}{{"example.test",301},{"unknown.test",404}}{
  req,_:=http.NewRequest("GET","http://"+addr+"/a?q=1",nil);req.Host=tc.host
  resp,err:=client.Do(req);if err!=nil{t.Fatal(err)};resp.Body.Close()
  if resp.StatusCode!=tc.status{t.Fatalf("%s: %d",tc.host,resp.StatusCode)}
  if tc.status==301&&resp.Header.Get("Location")!="https://example.test:"+strconv.Itoa(port)+"/a?q=1"{t.Fatal(resp.Header)}
 }
 transport:=&http.Transport{ForceAttemptHTTP2:true,TLSClientConfig:&tls.Config{InsecureSkipVerify:true,ServerName:"example.test"}}
 defer transport.CloseIdleConnections()
 client.Transport=transport
 req,_:=http.NewRequest("GET","https://"+addr+"/",nil);req.Host="example.test"
 resp,err:=client.Do(req);if err!=nil{t.Fatal(err)};resp.Body.Close();if resp.StatusCode!=200||resp.ProtoMajor!=2{t.Fatalf("status=%d protocol=%s",resp.StatusCode,resp.Proto)}
}
