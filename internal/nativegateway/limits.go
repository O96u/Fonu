package nativegateway

import (
 "net/netip"
 "sync"
 "time"

 "github.com/fonu/fonu/internal/proxy"
)

// A bounded per-service IP table. Never evict active requests or a live
// rate bucket to admit a new IP: under cardinality pressure fail closed.
const maxLimitIPs = 8192
const limitIdle = 10*time.Minute

type ipLimit struct{tokens float64; active int; seen time.Time}
type requestLimits struct{
 mu sync.Mutex
 ips map[netip.Addr]*ipLimit
 rate float64
 capacity float64
 concurrent int
 lastSweep time.Time
 now func()time.Time
 maxIPs int
}
func newRequestLimits(sec proxy.SecurityConfig)*requestLimits{
 if !sec.RateLimitEnabled()&&!sec.ConnLimitEnabled(){return nil}
 l:=&requestLimits{ips:map[netip.Addr]*ipLimit{},now:time.Now,maxIPs:maxLimitIPs}
 if sec.RateLimitEnabled(){l.rate=float64(sec.RateLimit.Rate);l.capacity=float64(sec.RateLimit.Burst)+1}
 if sec.ConnLimitEnabled(){l.concurrent=sec.ConnLimit.Max}
 return l
}
func(l *requestLimits)acquire(ip netip.Addr)(func(),bool){
 if l==nil{return func(){},true}
 l.mu.Lock();defer l.mu.Unlock()
 now:=l.now();ip=ip.Unmap()
 if now.Sub(l.lastSweep)>=time.Minute{
  for k,v:=range l.ips{if v.active==0&&now.Sub(v.seen)>=limitIdle{delete(l.ips,k)}}
  l.lastSweep=now
 }
 state:=l.ips[ip]
 if state==nil{
  if len(l.ips)>=l.maxIPs{return nil,false}
  state=&ipLimit{tokens:l.capacity,seen:now};l.ips[ip]=state
 }
 if l.rate>0{
  elapsed:=now.Sub(state.seen).Seconds()
  if elapsed>0{state.tokens=min(l.capacity,state.tokens+elapsed*l.rate)}
 }
 state.seen=now
 if l.concurrent>0&&state.active>=l.concurrent{return nil,false}
 if l.rate>0&&state.tokens<1{return nil,false}
 if l.rate>0{state.tokens--}
 state.active++
 var once sync.Once
 return func(){once.Do(func(){l.mu.Lock();defer l.mu.Unlock();state.active--})},true
}

// Policy fields are immutable. Only identical, enabled policies reuse state;
// a changed rate/burst/concurrency limit starts a new policy generation.
func(l *requestLimits)samePolicy(other *requestLimits)bool{
 return l!=nil&&other!=nil&&l.rate==other.rate&&l.capacity==other.capacity&&l.concurrent==other.concurrent
}
