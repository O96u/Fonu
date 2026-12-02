package publicip
import("context";"sync/atomic";"testing";"time")
func TestSharedProbeCache(t *testing.T){
 var c Cache;var calls,observed atomic.Int32
 release:=make(chan struct{})
 probe:=func(ctx context.Context)(string,string,error){calls.Add(1);select{case <-release:return "8.8.8.8","",nil;case <-ctx.Done():return "","",ctx.Err()}}
 observe:=func(context.Context,string,string)error{observed.Add(1);return nil}
 ctx,cancel:=context.WithTimeout(context.Background(),10*time.Millisecond);defer cancel()
 if v:=c.Get(ctx,"a",false,probe,observe);!v.CheckedAt.IsZero(){t.Fatal("unfinished probe marked complete")}
 close(release)
 v:=c.Get(context.Background(),"a",false,probe,observe)
 if v.IPv4!="8.8.8.8"||calls.Load()!=1||observed.Load()!=1{t.Fatalf("shared probe %+v calls=%d observations=%d",v,calls.Load(),observed.Load())}
 c.Get(context.Background(),"a",false,probe,observe)
 if calls.Load()!=1{t.Fatal("cached probe repeated")}
 v=c.Get(context.Background(),"b",false,func(context.Context)(string,string,error){return "","2606:4700::1111",nil},nil)
 if v.IPv4!=""||v.IPv6==""{t.Fatalf("stale family reused %+v",v)}
}
