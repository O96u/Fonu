package nativegateway

import (
 "bufio"
 "context"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)

func TestNativeRangeAndSSE(t *testing.T) {
 release:=make(chan struct{})
 defer close(release)
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.URL.Path=="/events" {
   w.Header().Set("Content-Type","text/event-stream")
   _,_=io.WriteString(w,"data: first\n\n")
   w.(http.Flusher).Flush()
   select{case <-r.Context().Done():case <-release:}
   return
  }
  http.ServeContent(w,r,"test.txt",time.Time{},strings.NewReader("0123456789"))
 }))
 defer upstream.Close()
 r:=routeRule();r.Upstream=upstream.URL;r.Security=proxy.SecurityConfig{}
 s,report:=Compile([]proxy.Rule{r},CompileOptions{})
 if !report.Ready{t.Fatalf("%+v",report)}
 defer s.retire()
 front:=httptest.NewServer(s.Handler(ListenerKey{"tcp4",18080}))
 defer front.Close()
 client:=&http.Client{Timeout:3*time.Second}
 defer client.CloseIdleConnections()
 req,_:=http.NewRequest("GET",front.URL+"/file",nil);req.Host="example.test";req.Header.Set("Range","bytes=2-5")
 resp,err:=client.Do(req);if err!=nil{t.Fatal(err)}
 b,err:=io.ReadAll(resp.Body);resp.Body.Close()
 if err!=nil||resp.StatusCode!=206||string(b)!="2345"||resp.Header.Get("Content-Range")!="bytes 2-5/10"{t.Fatalf("range: %d %q %v %v",resp.StatusCode,b,resp.Header,err)}
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 req,_=http.NewRequestWithContext(ctx,"GET",front.URL+"/events",nil);req.Host="example.test"
 resp,err=client.Do(req);if err!=nil{t.Fatal(err)}
 defer resp.Body.Close()
 line,err:=bufio.NewReader(resp.Body).ReadString('\n')
 if err!=nil||line!="data: first\n"||resp.StatusCode!=200{t.Fatalf("SSE: %d %q %v",resp.StatusCode,line,err)}
 cancel()
}

func TestSnapshotSharedTransportAndRetirement(t *testing.T) {
 var connections atomic.Int64
 closed:=make(chan struct{},8)
 upstream:=httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=io.WriteString(w,"ok")}))
 upstream.Config.ConnState=func(_ net.Conn,state http.ConnState){switch state{case http.StateNew:connections.Add(1);case http.StateClosed:select{case closed<-struct{}{}:default:}}}
 upstream.Start();defer upstream.Close()
 r:=routeRule();r.Upstream=upstream.URL;r.Security=proxy.SecurityConfig{}
 second:=r;second.ID=2;second.Domain="second.test"
 verified:=r;verified.ID=3;verified.Domain="verified.test";verified.Security.ProxySSLVerifyConfigured=true;verified.Security.ProxySSLVerifyOff=false
 s,report:=Compile([]proxy.Rule{r,second,verified},CompileOptions{})
 if !report.Ready{t.Fatalf("%+v",report)}
 defer s.retire()
 if len(s.transports)!=2||s.transports[true]==s.transports[false]||!s.transports[true].TLSClientConfig.InsecureSkipVerify||s.transports[false].TLSClientConfig.InsecureSkipVerify{t.Fatal("TLS policies not isolated")}
 for _,host:=range []string{"example.test","second.test"}{
  req:=httptest.NewRequest("GET","http://"+host+"/",nil)
  w:=httptest.NewRecorder();s.Handler(ListenerKey{"tcp4",18080}).ServeHTTP(w,req)
  if w.Code!=200||w.Body.String()!="ok"{t.Fatalf("%s: %d %s",host,w.Code,w.Body.String())}
 }
 if connections.Load()!=1{t.Fatalf("expected reused connection, got %d",connections.Load())}
 s.retire()
 select{case <-closed:case <-time.After(3*time.Second):t.Fatal("retired idle connection not closed")}
}
