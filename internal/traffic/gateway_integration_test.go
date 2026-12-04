package traffic_test

import (
 "bufio"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "sync"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/ingest"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/traffic"
)

type completionFeed struct{ handler ingest.LineHandler }
func(f *completionFeed)OnLine(h ingest.LineHandler){f.handler=h}

func compileTrafficGateway(t *testing.T, upstream string)(*traffic.Collector,proxy.Rule,*nativegateway.Snapshot,<-chan logstore.AccessEntry){
 t.Helper()
 c:=traffic.NewCollector(nil,"",nil)
 c.SetNativeLive()
 feed:=&completionFeed{}
 c.AttachIngest(feed)
 r:=proxy.Rule{ID:1,Name:"Traffic",Enabled:true,ListenIPv4:true,ListenPort:18080,Domain:"example.test",Upstream:upstream}
 completed:=make(chan logstore.AccessEntry,4)
 s,report:=nativegateway.Compile([]proxy.Rule{r},nativegateway.CompileOptions{
  OnBytes:c.ObserveNativeBytes,
  OnAccess:func(e logstore.AccessEntry){
   feed.handler(ingest.ParsedLine{Entry:e})
   completed<-e
  },
 })
 if !report.Ready||s==nil{t.Fatalf("compile: %+v",report)}
 t.Cleanup(s.Discard)
 return c,r,s,completed
}

func waitTraffic(t *testing.T,c *traffic.Collector,r proxy.Rule,up,down int64){
 t.Helper()
 deadline:=time.Now().Add(2*time.Second)
 for {
  total:=c.SnapshotAll([]proxy.Rule{r}).Total
  if total.UploadTotal==up&&total.DownloadTotal==down{return}
  if total.UploadTotal>up||total.DownloadTotal>down||time.Now().After(deadline){t.Fatalf("traffic want %d/%d, got %+v",up,down,total)}
  time.Sleep(5*time.Millisecond)
 }
}

func waitCompletion(t *testing.T,completed <-chan logstore.AccessEntry,up,down int64){
 t.Helper()
 select{
 case e:=<-completed:
  if e.RequestLength!=up||e.BytesSent!=down{t.Fatalf("completion bytes: %+v",e)}
 case <-time.After(3*time.Second):t.Fatal("access completion missing")
 }
}

func TestNativeGatewaySSECountsBeforeRequestEnds(t *testing.T){
 gate:=make(chan struct{})
 var once sync.Once
 release:=func(){once.Do(func(){close(gate)})}
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","text/event-stream")
  _,_=io.WriteString(w,"data: first\n\n")
  w.(http.Flusher).Flush()
  select{case <-gate:case <-r.Context().Done():return}
  _,_=io.WriteString(w,"data: second\n\n")
 }))
 defer upstream.Close()
 defer release()
 c,r,s,completed:=compileTrafficGateway(t,upstream.URL)
 frontend:=httptest.NewServer(s.Handler(nativegateway.ListenerKey{Network:"tcp4",Port:18080}))
 defer frontend.Close()
 defer release()
 req,err:=http.NewRequest("GET",frontend.URL+"/stream",nil);if err!=nil{t.Fatal(err)}
 req.Host="example.test"
 client:=&http.Client{Timeout:5*time.Second}
 resp,err:=client.Do(req);if err!=nil{t.Fatal(err)}
 defer resp.Body.Close()
 first:=make([]byte,len("data: first\n\n"))
 if _,err=io.ReadFull(resp.Body,first);err!=nil||string(first)!="data: first\n\n"{t.Fatalf("first chunk %q %v",first,err)}
 waitTraffic(t,c,r,0,int64(len(first)))
 select{case <-completed:t.Fatal("request unexpectedly completed");default:}
 release()
 rest,err:=io.ReadAll(resp.Body);if err!=nil||string(rest)!="data: second\n\n"{t.Fatalf("second chunk %q %v",rest,err)}
 want:=int64(len(first)+len(rest))
 waitCompletion(t,completed,0,want)
 waitTraffic(t,c,r,0,want)
}

func TestNativeGatewayUpgradeCountsWhileSocketOpen(t *testing.T){
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  conn,b,err:=http.NewResponseController(w).Hijack();if err!=nil{return}
  defer conn.Close()
  _=conn.SetDeadline(time.Now().Add(5*time.Second))
  _,_=b.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
  if b.Flush()!=nil{return}
  data:=make([]byte,5)
  if _,err=io.ReadFull(b,data);err!=nil{return}
  if _,err=conn.Write(data);err!=nil{return}
  _,_=io.Copy(io.Discard,conn)
 }))
 defer upstream.Close()
 c,r,s,completed:=compileTrafficGateway(t,upstream.URL)
 frontend:=httptest.NewServer(s.Handler(nativegateway.ListenerKey{Network:"tcp4",Port:18080}))
 defer frontend.Close()
 socket,err:=net.DialTimeout("tcp4",frontend.Listener.Addr().String(),time.Second);if err!=nil{t.Fatal(err)}
 defer socket.Close()
 _=socket.SetDeadline(time.Now().Add(5*time.Second))
 _,err=io.WriteString(socket,"GET / HTTP/1.1\r\nHost: example.test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n");if err!=nil{t.Fatal(err)}
 reader:=bufio.NewReader(socket)
 resp,err:=http.ReadResponse(reader,&http.Request{Method:"GET"})
 if err!=nil||resp.StatusCode!=101{t.Fatalf("upgrade: %v %v",resp,err)}
 if _,err=io.WriteString(socket,"hello");err!=nil{t.Fatal(err)}
 data:=make([]byte,5)
 if _,err=io.ReadFull(reader,data);err!=nil||string(data)!="hello"{t.Fatalf("echo: %q %v",data,err)}
 waitTraffic(t,c,r,5,5)
 select{case <-completed:t.Fatal("socket unexpectedly completed");default:}
 _=socket.Close()
 waitCompletion(t,completed,5,5)
 waitTraffic(t,c,r,5,5)
}
