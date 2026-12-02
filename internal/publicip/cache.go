package publicip

import (
 "context"
 "log/slog"
 "sync"
 "time"
)

// Snapshot is the latest probe, never a merge with stale DNS addresses.
type Snapshot struct {
 IPv4, IPv6 string
 CheckedAt time.Time
 Err error
}
type probeFlight struct { done chan struct{}; value Snapshot; cancel context.CancelFunc }
type observation struct {
 generation uint64
 v4,v6 string
 fn func(context.Context,string,string)error
}
const observationQueueLimit=64

type Cache struct {
 mu sync.Mutex
 key string
 generation uint64
 flight *probeFlight
 value Snapshot
 pending []observation
 observing bool
 cancelObservation context.CancelFunc
}
func(c *Cache) resetLocked(){
 c.generation++
 if c.flight!=nil{c.flight.cancel()}
 c.flight=nil
 c.value=Snapshot{}
 c.pending=nil
 if c.cancelObservation!=nil{c.cancelObservation()}
}
func(c *Cache) Invalidate(){
 c.mu.Lock();defer c.mu.Unlock()
 c.resetLocked();c.key=""
}
// Keep distinct observations in order; do not combine addresses from separate
// probes. Bound the queue and retain the newest observation on overload.
func(c *Cache) queueObservationLocked(job observation){
 if n:=len(c.pending);n>0{
  last:=c.pending[n-1]
  if last.generation==job.generation&&last.v4==job.v4&&last.v6==job.v6{return}
 }
 if len(c.pending)>=observationQueueLimit{
  copy(c.pending,c.pending[1:]);c.pending=c.pending[:len(c.pending)-1]
  slog.Warn("public IP observation queue full; oldest pending observation dropped")
 }
 c.pending=append(c.pending,job)
 if c.observing{return}
 c.observing=true
 go c.observeLoop()
}
func(c *Cache) observeLoop(){
 for{
  c.mu.Lock()
  if len(c.pending)==0{c.observing=false;c.mu.Unlock();return}
  job:=c.pending[0]
  c.pending[0]=observation{}
  c.pending=c.pending[1:]
  if job.generation!=c.generation{c.mu.Unlock();continue}
  ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second)
  c.cancelObservation=cancel
  c.mu.Unlock()
  // One bounded retry preserves FIFO order after transient SQLite contention.
  if err:=job.fn(ctx,job.v4,job.v6);err!=nil&&ctx.Err()==nil{
   timer:=time.NewTimer(100*time.Millisecond)
   select{case <-ctx.Done():timer.Stop();case <-timer.C:_=job.fn(ctx,job.v4,job.v6)}
  }
  cancel()
  c.mu.Lock();c.cancelObservation=nil;c.mu.Unlock()
 }
}
// Get shares an independent bounded probe. Notification latency does not
// delay callers, and invalidated probes cannot publish a stale snapshot.
func(c *Cache) Get(ctx context.Context,key string,force bool,probe func(context.Context)(string,string,error),observe func(context.Context,string,string)error) Snapshot{
 if err:=ctx.Err();err!=nil{return Snapshot{Err:err}}
 c.mu.Lock()
 if c.key!=key{c.resetLocked();c.key=key}
 if !force&&c.flight==nil&&!c.value.CheckedAt.IsZero()&&time.Since(c.value.CheckedAt)<time.Minute{v:=c.value;c.mu.Unlock();return v}
 flight:=c.flight
 generation:=c.generation
 if flight==nil{
  pctx,cancel:=context.WithTimeout(context.Background(),6*time.Second)
  flight=&probeFlight{done:make(chan struct{}),cancel:cancel};c.flight=flight
  go func(f *probeFlight){
   v4,v6,err:=probe(pctx);cancel()
   if !IsPublicIPv4(v4){v4=""};if !IsPublicIPv6(v6){v6=""}
   c.mu.Lock();defer c.mu.Unlock();defer close(f.done)
   if c.generation!=generation||c.flight!=f{return}
   f.value=Snapshot{IPv4:v4,IPv6:v6,CheckedAt:time.Now(),Err:err}
   c.value=f.value;c.flight=nil
   if observe!=nil&&(v4!=""||v6!=""){c.queueObservationLocked(observation{generation:generation,v4:v4,v6:v6,fn:observe})}
  }(flight)
 }
 c.mu.Unlock()
 select{case <-flight.done:case <-ctx.Done():return Snapshot{Err:ctx.Err()}}
 c.mu.Lock();defer c.mu.Unlock()
 if generation!=c.generation{return Snapshot{Err:context.Canceled}}
 return flight.value
}
