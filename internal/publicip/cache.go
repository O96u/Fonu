package publicip

import (
 "context"
 "sync"
 "time"
)

// Snapshot contains only the results of the most recent probe, not DNS records.
// An absent family is never substituted with an old address for DNS updates.
type Snapshot struct {
 IPv4, IPv6 string
 CheckedAt time.Time
 Err error
}
type Cache struct {
 mu sync.Mutex
 key string
 generation uint64
 flight chan struct{}
 value Snapshot
}
func(c *Cache) Invalidate(){
 c.mu.Lock();defer c.mu.Unlock()
 c.generation++;c.flight=nil;c.value=Snapshot{};c.key=""
}
// Get shares an independent, bounded probe between callers. Short caller
// deadlines do not cancel a probe needed by other consumers.
func(c *Cache) Get(ctx context.Context,key string,force bool,probe func(context.Context)(string,string,error),observe func(context.Context,string,string)error) Snapshot{
 c.mu.Lock()
 if c.key!=key{c.generation++;c.key=key;c.flight=nil;c.value=Snapshot{}}
 if !force&&c.flight==nil&&!c.value.CheckedAt.IsZero()&&time.Since(c.value.CheckedAt)<time.Minute{v:=c.value;c.mu.Unlock();return v}
 flight:=c.flight
 if flight==nil{
  flight=make(chan struct{});c.flight=flight;generation:=c.generation
  go func(done chan struct{}){
   pctx,cancel:=context.WithTimeout(context.Background(),6*time.Second)
   v4,v6,err:=probe(pctx);cancel()
   if !IsPublicIPv4(v4){v4=""};if !IsPublicIPv6(v6){v6=""}
   c.mu.Lock()
   defer c.mu.Unlock();defer close(done)
   if c.generation!=generation||c.flight!=done{return}
   if observe!=nil&&(v4!=""||v6!=""){
    octx,stop:=context.WithTimeout(context.Background(),5*time.Second)
    _=observe(octx,v4,v6);stop()
   }
   c.value=Snapshot{IPv4:v4,IPv6:v6,CheckedAt:time.Now(),Err:err};c.flight=nil
  }(flight)
 }
 generation:=c.generation;c.mu.Unlock()
 select{case <-flight:case <-ctx.Done():return Snapshot{Err:ctx.Err()}}
 c.mu.Lock();defer c.mu.Unlock()
 if generation!=c.generation{return Snapshot{Err:context.Canceled}}
 return c.value
}
