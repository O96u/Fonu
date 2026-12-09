package nativegateway

import (
 "container/list"
 "context"
 "errors"
 "sync"
 "time"
)

// Service counters survive snapshot reloads and are shared by the whitelist
// detection companion. Global limits remain process-wide.
const (
 wafServiceQueueLimit = 64
 wafGlobalQueueLimit = 128
 wafQueueTimeout = 500 * time.Millisecond
)

type wafAdmission struct {
 requests, responses chan struct{}
 waiting int // protected by wafAdmissionMu
}

func newWAFAdmission() *wafAdmission {
 return &wafAdmission{requests:make(chan struct{},8), responses:make(chan struct{},2)}
}

// Kept for the admission and hot-reload tests. Production reservations use
// the atomic multi-resource acquisition below.
func tryWAFSlot(slots chan struct{}) (func(), bool) {
 select {
 case slots<-struct{}{}:
  var once sync.Once
  return func(){once.Do(func(){<-slots})},true
 default:
  return func(){},false
 }
}

type wafCapacityError struct { kind, resource string }
func(e *wafCapacityError) Error() string {return "WAF "+e.kind+": "+e.resource}
func(e *wafCapacityError) Unwrap() error {return errWAFCapacity}

var (
 wafAdmissionMu sync.Mutex
 wafWaiters list.List
)

type wafLease struct {
 e *Engine
 a *wafAdmission
 response bool
 reserve int64
 requestHeld bool
 released bool
}

type wafWaiter struct {
 ctx context.Context
 e *Engine
 a *wafAdmission
 response bool
 reserve int64
 element *list.Element
 ready chan struct{}
 lease *wafLease
 reason string
}

// The mutex is held only for bounded accounting and queue traversal; no
// transaction creation, body reads, network I/O or logging under this lock.
// All production acquisitions use this function, so checking then committing
// the channels and byte budgets is atomic across the resource dimensions.
func tryWAFResourcesLocked(e *Engine,a *wafAdmission,response bool,reserve int64)(*wafLease,string) {
 if a!=nil&&len(a.requests)>=cap(a.requests){return nil,"service"}
 if response&&a!=nil&&len(a.responses)>=cap(a.responses){return nil,"response"}
 if len(e.slots)>=cap(e.slots){return nil,"engine"}
 if len(wafSlots)>=cap(wafSlots){return nil,"global"}
 if response&&len(wafResponseSlots)>=cap(wafResponseSlots){return nil,"response"}
 if reserve>maxWAFBodyBudget-wafBodyBudget.Load(){return nil,"memory"}
 if response&&reserve>maxWAFResponseBudget-wafResponseBudget.Load(){return nil,"response_memory"}
 if a!=nil{a.requests<-struct{}{};if response{a.responses<-struct{}{}}}
 e.slots<-struct{}{}
 wafSlots<-struct{}{}
 if response{wafResponseSlots<-struct{}{};wafResponseBudget.Add(reserve)}
 wafBodyBudget.Add(reserve)
 return &wafLease{e:e,a:a,response:response,reserve:reserve,requestHeld:a!=nil},""
}

func removeWAFWaiterLocked(w *wafWaiter) {
 if w.element==nil{return}
 wafWaiters.Remove(w.element)
 w.element=nil
 w.a.waiting--
}

// First eligible waiter wins, in insertion order. An unavailable response
// slot or service budget cannot block unrelated eligible requests behind it.
func dispatchWAFWaitersLocked() {
 for el:=wafWaiters.Front();el!=nil;{
  next:=el.Next()
  w:=el.Value.(*wafWaiter)
  if w.ctx.Err()==nil{
   lease,reason:=tryWAFResourcesLocked(w.e,w.a,w.response,w.reserve)
   if reason!=""{w.reason=reason}
   if lease!=nil{
    w.lease=lease
    removeWAFWaiterLocked(w)
    close(w.ready)
   }
  }
  el=next
 }
}

func acquireWAFResources(ctx context.Context,e *Engine,a *wafAdmission,response bool,reserve int64,m *gatewayMetrics)(*wafLease,error) {
 if err:=ctx.Err();err!=nil{return nil,err}
 wafAdmissionMu.Lock()
 if err:=ctx.Err();err!=nil{wafAdmissionMu.Unlock();return nil,err}
 dispatchWAFWaitersLocked()
 lease,reason:=tryWAFResourcesLocked(e,a,response,reserve)
 if lease!=nil{wafAdmissionMu.Unlock();return lease,nil}
 // Direct Engine.Inspect (including self-test) has no production service
 // queue. It still shares all process-wide transaction and memory limits.
 if a==nil{wafAdmissionMu.Unlock();return nil,&wafCapacityError{"capacity",reason}}
 if wafWaiters.Len()>=wafGlobalQueueLimit||a.waiting>=wafServiceQueueLimit{
  wafAdmissionMu.Unlock()
  return nil,&wafCapacityError{"queue_full",reason}
 }
 waitCtx,cancel:=context.WithTimeout(ctx,wafQueueTimeout)
 defer cancel()
 started:=time.Now()
 w:=&wafWaiter{ctx:waitCtx,e:e,a:a,response:response,reserve:reserve,ready:make(chan struct{}),reason:reason}
 w.element=wafWaiters.PushBack(w)
 a.waiting++
 if m!=nil{m.wafQueued.Add(1);m.wafWaiting.Add(1)}
 wafAdmissionMu.Unlock()
 select{case <-w.ready:case <-waitCtx.Done():}
 wafAdmissionMu.Lock()
 removeWAFWaiterLocked(w)
 lease=w.lease
 reason=w.reason
 waitErr:=waitCtx.Err()
 if waitErr!=nil&&lease!=nil{
  lease.releaseLocked()
  lease=nil
 }
 dispatchWAFWaitersLocked()
 wafAdmissionMu.Unlock()
 waited:=time.Since(started).Microseconds()
 if trace,_:=ctx.Value(wafTraceKey{}).(*wafTrace);trace!=nil{trace.queueMicros=waited}
 if m!=nil{
  m.wafWaiting.Add(-1)
  m.wafQueueMicros.Add(uint64(waited))
  if lease!=nil{m.wafQueueAdmitted.Add(1)}
  if ctx.Err()!=nil{m.wafQueueCanceled.Add(1)}
 }
 if lease!=nil{return lease,nil}
 if err:=ctx.Err();err!=nil{return nil,err}
 if errors.Is(waitErr,context.DeadlineExceeded){return nil,&wafCapacityError{"queue_timeout",reason}}
 return nil,&wafCapacityError{"capacity",reason}
}

// Release the actively inspecting service slot after phase 2. Retained
// response transactions continue to own the global/engine/response budget.
func(l *wafLease) releaseRequestLocked() {
 if l.requestHeld{<-l.a.requests;l.requestHeld=false}
}
func(l *wafLease) releaseRequest() {
 wafAdmissionMu.Lock()
 if l.requestHeld{l.releaseRequestLocked();dispatchWAFWaitersLocked()}
 wafAdmissionMu.Unlock()
}
func(l *wafLease) releaseLocked() {
 if l.released{return}
 l.released=true
 l.releaseRequestLocked()
 wafBodyBudget.Add(-l.reserve)
 if l.response{
  wafResponseBudget.Add(-l.reserve)
  <-wafResponseSlots
  if l.a!=nil{<-l.a.responses}
 }
 <-wafSlots
 <-l.e.slots
}
func(l *wafLease) release() {
 wafAdmissionMu.Lock()
 if !l.released{l.releaseLocked();dispatchWAFWaitersLocked()}
 wafAdmissionMu.Unlock()
}
