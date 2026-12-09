package nativegateway

import (
 "context"
 "errors"
 "fmt"
 "net/http"
 "net/http/httptest"
 "net/url"
 "sync"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)

func admissionTestEngine() *Engine {
 return &Engine{mode:Block,slots:make(chan struct{},16),bodyLimit:BodyLimit,profile:proxy.DefaultWAFProfile()}
}

func waitForWAFQueued(t *testing.T,a *wafAdmission,n int){
 t.Helper()
 deadline:=time.Now().Add(time.Second)
 for {
  wafAdmissionMu.Lock();waiting:=a.waiting;wafAdmissionMu.Unlock()
  if waiting==n{return}
  if time.Now().After(deadline){t.Fatalf("waiting=%d want=%d",waiting,n)}
  time.Sleep(time.Millisecond)
 }
}

func TestWAFAdmissionWaitAndCancel(t *testing.T){
 e,a:=admissionTestEngine(),newWAFAdmission()
 var leases []*wafLease
 for i:=0;i<cap(a.requests);i++{
  l,err:=acquireWAFResources(context.Background(),e,a,false,0,nil)
  if err!=nil{t.Fatal(err)}
  leases=append(leases,l)
 }
 defer func(){for _,l:=range leases{l.release()}}()
 m:=&gatewayMetrics{}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 result:=make(chan error,1)
 go func(){l,err:=acquireWAFResources(ctx,e,a,false,0,m);if l!=nil{l.release()};result<-err}()
 waitForWAFQueued(t,a,1)
 cancel()
 if err:=<-result;!errors.Is(err,context.Canceled){t.Fatalf("cancel: %v",err)}
 waitForWAFQueued(t,a,0)
 go func(){l,err:=acquireWAFResources(context.Background(),e,a,false,0,m);if l!=nil{l.release()};result<-err}()
 waitForWAFQueued(t,a,1)
 leases[0].release()
 if err:=<-result;err!=nil{t.Fatal(err)}
 if m.wafQueueAdmitted.Load()!=1||m.wafQueueCanceled.Load()!=1||m.wafWaiting.Load()!=0{t.Fatalf("metrics: %+v",m.status())}
}

func TestWAFAdmissionResponseIsolation(t *testing.T){
 e,a,b:=admissionTestEngine(),newWAFAdmission(),newWAFAdmission()
 var leases []*wafLease
 for i:=0;i<cap(a.responses);i++{
  l,err:=acquireWAFResources(context.Background(),e,a,true,512,nil)
  if err!=nil{t.Fatal(err)}
  l.releaseRequest()
  leases=append(leases,l)
 }
 defer func(){for _,l:=range leases{l.release()}}()
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 result:=make(chan error,1)
 go func(){l,err:=acquireWAFResources(ctx,e,a,true,512,nil);if l!=nil{l.release()};result<-err}()
 waitForWAFQueued(t,a,1)
 l,err:=acquireWAFResources(context.Background(),e,b,false,0,nil)
 if err!=nil{t.Fatal(err)}
 l.release()
 leases[0].release()
 if err:=<-result;err!=nil{t.Fatal(err)}
}

func TestWAFAdmissionQueueTimeoutAndFull(t *testing.T){
 e,a:=admissionTestEngine(),newWAFAdmission()
 var leases []*wafLease
 for i:=0;i<cap(a.requests);i++{
  l,err:=acquireWAFResources(context.Background(),e,a,false,0,nil);if err!=nil{t.Fatal(err)}
  leases=append(leases,l)
 }
 defer func(){for _,l:=range leases{l.release()}}()
 // Simulate an already-full per-service waiting queue under the same lock.
 wafAdmissionMu.Lock();a.waiting=wafServiceQueueLimit;wafAdmissionMu.Unlock()
 _,err:=acquireWAFResources(context.Background(),e,a,false,0,nil)
 wafAdmissionMu.Lock();a.waiting=0;wafAdmissionMu.Unlock()
 var capacity *wafCapacityError
 if !errors.As(err,&capacity)||capacity.kind!="queue_full"{t.Fatalf("full: %v",err)}
 _,err=acquireWAFResources(context.Background(),e,a,false,0,nil)
 if !errors.As(err,&capacity)||capacity.kind!="queue_timeout"||capacity.resource!="service"{t.Fatalf("timeout: %v",err)}
 waitForWAFQueued(t,a,0)
}

func TestWAFConcurrentStaticResources(t *testing.T){
 for _,mode:=range []Mode{Detect,Block}{
  t.Run(string(mode),func(t *testing.T){
   e,err:=NewEngine(mode);if err!=nil{t.Fatal(err)}
   target,_:=url.Parse("http://upstream.test")
   m:=&gatewayMetrics{}
   h:=m.wrap(NewProxy(target,e,nil,memoryTransport{}))
   // Warm the rule engine before measuring concurrent normal traffic.
   warm:=httptest.NewRequest("GET","http://example.test/static/index.css",nil)
   warm.Header.Set("User-Agent","Fonu-regression");warm.Header.Set("Accept","text/css,*/*;q=0.1")
   ww:=httptest.NewRecorder();h.ServeHTTP(ww,warm);if ww.Code!=200{t.Fatalf("warmup: %d %s",ww.Code,ww.Body.String())}
   for _,n:=range []int{20,50,100,200}{
    start:=make(chan struct{})
    var wg sync.WaitGroup
    errs:=make(chan error,n)
    for i:=0;i<n;i++{wg.Add(1);go func(){
     defer wg.Done();<-start
     r:=httptest.NewRequest("GET","http://example.test/static/index.css",nil)
     r.Header.Set("User-Agent","Fonu-regression");r.Header.Set("Accept","text/css,*/*;q=0.1")
     w:=httptest.NewRecorder();h.ServeHTTP(w,r)
     if w.Code!=http.StatusOK&&(n<=50||w.Code!=503||w.Header().Get("Retry-After")!="1"){errs<-fmt.Errorf("status %d: %s",w.Code,w.Body.String())}
    }()}
    close(start);wg.Wait();close(errs)
    for err:=range errs{t.Error(err)}
    if n<=50&&m.wafOverload.Load()!=0{t.Fatalf("normal burst overload: %+v",m.status())}
   }
   if len(e.slots)!=0||len(wafSlots)!=0||len(wafResponseSlots)!=0||m.wafWaiting.Load()!=0{t.Fatalf("capacity leak: %+v",m.status())}
  })
 }
}

func BenchmarkWAFConcurrentAdmission(b *testing.B){
 e,err:=NewEngine(Block);if err!=nil{b.Fatal(err)}
 target,_:=url.Parse("http://upstream.test")
 h:=NewProxy(target,e,nil,memoryTransport{})
 b.ReportAllocs();b.ResetTimer()
 b.RunParallel(func(pb *testing.PB){
  for pb.Next(){
   r:=httptest.NewRequest("GET","http://example.test/static/index.css",nil)
   r.Header.Set("User-Agent","Fonu-benchmark");r.Header.Set("Accept","text/css,*/*;q=0.1")
   w:=httptest.NewRecorder();h.ServeHTTP(w,r)
   if w.Code!=http.StatusOK{b.Errorf("status %d",w.Code)}
  }
 })
}

func TestWAFQueuedAttackStillBlocked(t *testing.T){
 e,err:=NewEngine(Block);if err!=nil{t.Fatal(err)}
 a:=newWAFAdmission()
 var leases []*wafLease
 for i:=0;i<cap(a.requests);i++{l,err:=acquireWAFResources(context.Background(),e,a,false,0,nil);if err!=nil{t.Fatal(err)};leases=append(leases,l)}
 defer func(){for _,l:=range leases{l.release()}}()
 target,_:=url.Parse("http://upstream.test")
 h:=newProxy(target,e,nil,memoryTransport{},true,false,a)
 result:=make(chan int,1)
 go func(){r:=httptest.NewRequest("GET","http://example.test/?q=1%27%20OR%201%3D1--",nil);r.Header.Set("User-Agent","Fonu-test");r.Header.Set("Accept","*/*");w:=httptest.NewRecorder();h.ServeHTTP(w,r);result<-w.Code}()
 waitForWAFQueued(t,a,1)
 leases[0].release()
 if status:=<-result;status!=403{t.Fatalf("queued attack status %d",status)}
}
