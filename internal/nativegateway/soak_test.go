package nativegateway

import (
 "context"
 "fmt"
 "io"
 "net/http"
 "net/http/httptest"
 "net/url"
 "os"
 "runtime"
 "strconv"
 "strings"
 "sync"
 "sync/atomic"
 "testing"
 "time"
)

// Opt-in real HTTP test. Normal unit tests remain fast.
func TestConcurrentGatewaySoak(t *testing.T){
 seconds,err:=strconv.Atoi(os.Getenv("FONU_GATEWAY_SOAK_SECONDS"))
 if err!=nil||seconds<=0{t.Skip("set FONU_GATEWAY_SOAK_SECONDS")}
 if seconds>1800{t.Fatal("soak capped at 1800 seconds")}
 upstream:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method=="POST"{body,e:=io.ReadAll(r.Body);if e!=nil{http.Error(w,"read failed",400);return};_,_=w.Write(body);return}
  w.Header().Set("Content-Type","application/octet-stream")
  http.ServeContent(w,r,"fixture.txt",time.Time{},strings.NewReader("abcdefghijklmnopqrstuvwxyz"))
 }))
 defer upstream.Close()
 target,err:=url.Parse(upstream.URL);if err!=nil{t.Fatal(err)}
 engine,err:=NewEngine(Block);if err!=nil{t.Fatal(err)}
 metrics:=&gatewayMetrics{}
 transport:=newUpstreamTransport(false);defer transport.CloseIdleConnections()
 gateway:=httptest.NewServer(metrics.wrap(NewProxy(target,engine,nil,transport)))
 defer gateway.Close()
 client:=gateway.Client();client.Timeout=5*time.Second
 defer client.CloseIdleConnections()
 request:=func(n int)error{
  method,body,want,status:="GET","","abcdefghijklmnopqrstuvwxyz",200
  if n%3==1{method,body,want="POST","name=hello","name=hello"}
  if n%3==2{want,status="abcde",206}
  req,e:=http.NewRequest(method,gateway.URL+"/fixture",strings.NewReader(body));if e!=nil{return e}
  req.Header.Set("User-Agent","Fonu-soak")
  req.Header.Set("Accept","*/*")
  if method=="POST"{req.Header.Set("Content-Type","application/x-www-form-urlencoded")}
  if status==206{req.Header.Set("Range","bytes=0-4")}
  resp,e:=client.Do(req);if e!=nil{return e}
  got,e:=io.ReadAll(resp.Body);resp.Body.Close()
  if e!=nil{return e};if resp.StatusCode!=status||string(got)!=want{return fmt.Errorf("status=%d expected=%d bytes=%d",resp.StatusCode,status,len(got))}
  return nil
 }
 // Warm up WAF caches and the HTTP connection pool.
 for i:=0;i<12;i++{if err=request(i);err!=nil{t.Fatal(err)}}
 runtime.GC()
 var before,after runtime.MemStats;runtime.ReadMemStats(&before)
 baseline:=runtime.NumGoroutine()
 ctx,cancel:=context.WithTimeout(context.Background(),time.Duration(seconds)*time.Second);defer cancel()
 var wg sync.WaitGroup
 var count atomic.Uint64
 failures:=make(chan error,4)
 for worker:=0;worker<4;worker++{
  wg.Add(1)
  go func(id int){defer wg.Done();n:=id;for ctx.Err()==nil{
   if e:=request(n);e!=nil{failures<-e;cancel();return}
   count.Add(1);n++
   select{case <-ctx.Done():return;case <-time.After(20*time.Millisecond):}
  }}(worker)
 }
 wg.Wait();close(failures)
 for e:=range failures{t.Error(e)}
 client.CloseIdleConnections();transport.CloseIdleConnections()
 runtime.GC();runtime.ReadMemStats(&after)
 result:=metrics.status()
 t.Logf("gateway soak: requests=%d metrics=%+v heap_before=%d heap_after=%d goroutines_before=%d after=%d",count.Load(),result,before.HeapAlloc,after.HeapAlloc,baseline,runtime.NumGoroutine())
 if count.Load()<uint64(seconds)||result.Active!=0||result.Requests!=result.Completed||result.WAFOverload!=0||len(wafSlots)!=0||len(wafResponseSlots)!=0{t.Fatal("gateway resource or accounting failure")}
 if after.HeapAlloc>before.HeapAlloc+32*1024*1024||runtime.NumGoroutine()>baseline+12{t.Fatal("unexpected persistent resource growth")}
}
