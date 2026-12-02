package publicip
import("context";"sync/atomic";"testing";"time")
func TestSharedProbeCache(t *testing.T){
 var c Cache;var calls,observed atomic.Int32
 observedDone:=make(chan struct{},1)
 release:=make(chan struct{})
 probe:=func(ctx context.Context)(string,string,error){calls.Add(1);select{case <-release:return "8.8.8.8","",nil;case <-ctx.Done():return "","",ctx.Err()}}
 observe:=func(context.Context,string,string)error{observed.Add(1);observedDone<-struct{}{};return nil}
 ctx,cancel:=context.WithTimeout(context.Background(),10*time.Millisecond);defer cancel()
 if v:=c.Get(ctx,"a",false,probe,observe);!v.CheckedAt.IsZero(){t.Fatal("unfinished probe marked complete")}
 close(release)
 v:=c.Get(context.Background(),"a",false,probe,observe)
 select{case <-observedDone:case <-time.After(time.Second):t.Fatal("observation not delivered")}
 if v.IPv4!="8.8.8.8"||calls.Load()!=1||observed.Load()!=1{t.Fatalf("shared probe %+v calls=%d observations=%d",v,calls.Load(),observed.Load())}
 c.Get(context.Background(),"a",false,probe,observe)
 if calls.Load()!=1{t.Fatal("cached probe repeated")}
 v=c.Get(context.Background(),"b",false,func(context.Context)(string,string,error){return "","2606:4700::1111",nil},nil)
 if v.IPv4!=""||v.IPv6==""{t.Fatalf("stale family reused %+v",v)}
}

func TestProbeDoesNotWaitForObservationAndInvalidationCancels(t *testing.T){
 var c Cache
 started:=make(chan struct{});cancelled:=make(chan struct{})
 probe:=func(context.Context)(string,string,error){return "8.8.8.8","",nil}
 observe:=func(ctx context.Context,_,_ string)error{close(started);<-ctx.Done();close(cancelled);return ctx.Err()}
 ctx,stop:=context.WithTimeout(context.Background(),time.Second);defer stop()
 if v:=c.Get(ctx,"a",false,probe,observe);v.IPv4!="8.8.8.8"{t.Fatalf("blocked probe %+v",v)}
 select{case <-started:case <-ctx.Done():t.Fatal("observer never started")}
 if v:=c.Get(ctx,"a",false,probe,observe);v.IPv4!="8.8.8.8"{t.Fatal("blocked cached result")}
 c.Invalidate()
 select{case <-cancelled:case <-ctx.Done():t.Fatal("observer not cancelled")}
 if v:=c.Get(ctx,"b",false,func(context.Context)(string,string,error){return "","2606:4700::1111",nil},nil);v.IPv4!=""||v.IPv6==""{t.Fatalf("stale result %+v",v)}
}

func TestObservationQueuePreservesDistinctProbes(t *testing.T){
 var c Cache
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 started:=make(chan struct{});release:=make(chan struct{});defer close(release)
 observed:=make(chan [2]string,4)
 observe:=func(ctx context.Context,a,b string)error{
  if a=="8.8.8.8"{close(started);select{case <-release:case <-ctx.Done():return ctx.Err()}}
  observed<-[2]string{a,b};return nil
 }
 probe:=func(a,b string)func(context.Context)(string,string,error){return func(context.Context)(string,string,error){return a,b,nil}}
 c.Get(ctx,"a",true,probe("8.8.8.8",""),observe)
 select{case <-started:case <-ctx.Done():t.Fatal("observer did not start")}
 c.Get(ctx,"a",true,probe("1.1.1.1",""),observe)
 c.Get(ctx,"a",true,probe("","2606:4700::1111"),observe)
 c.Get(ctx,"a",true,probe("9.9.9.9",""),observe)
 c.mu.Lock()
 if len(c.pending)!=3{c.mu.Unlock();t.Fatal("distinct observations were coalesced")}
 if c.pending[0].v4!="1.1.1.1"||c.pending[1].v4!=""||c.pending[1].v6!="2606:4700::1111"||c.pending[2].v4!="9.9.9.9"{c.mu.Unlock();t.Fatal("observations merged or reordered")}
 c.mu.Unlock()
 // Do not wait for the blocked observer while probes complete.
}
