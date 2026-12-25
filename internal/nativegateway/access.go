package nativegateway

import (
 "bufio"
 "bytes"
 "context"
 "io"
 "net"
 "net/http"
 "net/netip"
 "time"
 "sync/atomic"
 "sync"

 "github.com/fonu/fonu/internal/logstore"
 "gopkg.in/natefinch/lumberjack.v2"
)

// AccessLog delivers bounded batches of native access events to the configured sink.
type AccessLog struct{
 writer io.WriteCloser
 mu sync.Mutex
 closed bool
 failed atomic.Uint64
 completed atomic.Uint64
 queue chan logstore.AccessEntry
 done chan struct{}
 sink func([]logstore.AccessEntry)error
}
func NewAccessLog(path string)*AccessLog{
 return &AccessLog{writer:&lumberjack.Logger{Filename:path,MaxSize:20,Compress:true}}
}
// NewBufferedAccessLog is the file-backed writer for standalone callers.
func NewBufferedAccessLog(path string)*AccessLog{
 a:=NewAccessLog(path)
 a.queue=make(chan logstore.AccessEntry,1024)
 a.done=make(chan struct{})
 go a.run()
 return a
}
// NewDirectAccessLog delivers structured native events to a transactional sink.
// No access.log is opened by this production path.
func NewDirectAccessLog(sink func([]logstore.AccessEntry)error)*AccessLog{
 a:=&AccessLog{queue:make(chan logstore.AccessEntry,1024),done:make(chan struct{}),sink:sink}
 go a.run()
 return a
}
func(a *AccessLog)Close()error{
 a.mu.Lock()
 if a.closed{a.mu.Unlock();return nil}
 a.closed=true
 if a.queue!=nil{close(a.queue)}
 a.mu.Unlock()
 if a.done!=nil{<-a.done}
 if a.writer!=nil{return a.writer.Close()}
 return nil
}
func(a *AccessLog)run(){
 defer close(a.done)
 ticker:=time.NewTicker(200*time.Millisecond);defer ticker.Stop()
 batch:=make([]logstore.AccessEntry,0,100)
 size:=0
 flush:=func(){
  if len(batch)==0{return}
  var err error
  if a.sink!=nil{
   err=a.sink(batch)
  }else{
   var buf bytes.Buffer
   for _,entry:=range batch{buf.WriteString(logstore.FormatAccess(entry));buf.WriteByte('\n')}
   var n int
   n,err=a.writer.Write(buf.Bytes())
   if err==nil&&n!=buf.Len(){err=io.ErrShortWrite}
  }
  if err!=nil{a.failed.Add(uint64(len(batch)))}else{
   a.completed.Add(uint64(len(batch)))
  }
  clear(batch);batch=batch[:0];size=0
 }
 for{
  select{
  case entry,ok:=<-a.queue:
   if !ok{flush();return}
   batch=append(batch,entry);size+=len(entry.Domain)+len(entry.Path)+len(entry.Method)+len(entry.ClientIP)+len(entry.Upstream)+len(entry.UserAgent)+128
   if len(batch)>=100||size>=256*1024{flush()}
  case <-ticker.C:flush()
  }
 }
}
func(a *AccessLog)Failures()uint64{return a.failed.Load()}
func(a *AccessLog)Completed()uint64{return a.completed.Load()}
func(a *AccessLog)Write(e logstore.AccessEntry){
 a.mu.Lock();defer a.mu.Unlock();if a.closed{a.failed.Add(1);return}
 e=logstore.NormalizeNativeAccess(e)
 if a.queue!=nil{a.queue<-e;return}
 line:=logstore.FormatAccess(e)+"\n"
 if n,err:=io.WriteString(a.writer,line);err!=nil||n!=len(line){a.failed.Add(1);return}
 a.completed.Add(1)
}
// ByteObserver receives application bytes as they pass through the request.
type ByteObserver func(host string,port int,ip string,up,down int64)
type countedBody struct{io.ReadCloser;n atomic.Int64;observe func(int64,int64)}
func(b *countedBody)Read(p []byte)(int,error){n,e:=b.ReadCloser.Read(p);b.n.Add(int64(n));if n>0&&b.observe!=nil{b.observe(int64(n),0)};return n,e}
type accessResponse struct{http.ResponseWriter;status int;policyReason string;n atomic.Int64;wsUp atomic.Int64;observe func(int64,int64)}
type countedSocket struct{net.Conn;response *accessResponse}
func(c *countedSocket)Read(p []byte)(int,error){n,e:=c.Conn.Read(p);if n>0{c.response.wsUp.Add(int64(n));if c.response.observe!=nil{c.response.observe(int64(n),0)}};return n,e}
func(c *countedSocket)Write(p []byte)(int,error){n,e:=c.Conn.Write(p);if n>0{c.response.n.Add(int64(n));if c.response.observe!=nil{c.response.observe(0,int64(n))}};return n,e}
func(w *accessResponse)Unwrap()http.ResponseWriter{return w.ResponseWriter}
func(w *accessResponse)WriteHeader(code int){
 if w.status!=0{return}
 if code>=200||code==101{w.status=code}
 w.ResponseWriter.WriteHeader(code)
}
func(w *accessResponse)Write(p []byte)(int,error){
 if w.status==0{w.WriteHeader(200)}
 n,e:=w.ResponseWriter.Write(p);w.n.Add(int64(n));if n>0&&w.observe!=nil{w.observe(0,int64(n))};return n,e
}
func(w *accessResponse)FlushError()error{
 if w.status==0{w.WriteHeader(200)}
 return http.NewResponseController(w.ResponseWriter).Flush()
}
func(w *accessResponse)Flush(){_ = w.FlushError()}
func(w *accessResponse)Hijack()(net.Conn,*bufio.ReadWriter,error){
 c,b,e:=http.NewResponseController(w.ResponseWriter).Hijack()
 if e!=nil{return c,b,e}
 if w.status==0{w.status=101}
 return &countedSocket{Conn:c,response:w},b,nil
}
type wafTraceKey struct{}
type wafTrace struct{local,retain bool;requestID string;inspected,hit,thresholdHit,wouldBlock,scoreKnown bool;serviceID int64;failure,resource string;queueMicros,inspectionMicros int64}
func markGatewayFailure(r *http.Request,failure,resource string){
 if r==nil{return}
 if trace,_:=r.Context().Value(wafTraceKey{}).(*wafTrace);trace!=nil{trace.failure=failure;trace.resource=resource}
}
func captureWAFTrace(r *http.Request,serviceID int64,d *Decision){
 trace,_:=r.Context().Value(wafTraceKey{}).(*wafTrace);if trace==nil{return}
 trace.retain=trace.retain||d.Partial||d.Status!=0;trace.inspected=true;trace.serviceID=serviceID
 trace.hit=len(d.RuleIDs)>0||(d.Partial&&d.WouldBlock!=nil&&*d.WouldBlock)
 trace.wouldBlock=d.WouldBlock!=nil&&*d.WouldBlock&&!d.Whitelisted
 trace.scoreKnown=d.ThresholdReached!=nil;trace.thresholdHit=trace.scoreKnown&&*d.ThresholdReached
 if trace.hit{if trace.requestID==""{trace.requestID=newCorrelationID()};d.RequestID=trace.requestID}
}
func accessHandler(next http.Handler,host string,port int,upstream string,client func(*http.Request)netip.Addr,sink func(logstore.AccessEntry),observer ByteObserver)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  start:=time.Now()
  trace:=&wafTrace{}
  r=r.WithContext(context.WithValue(r.Context(),wafTraceKey{},trace))
  ip:=client(r).String()
  local:=trace.local
  var observe func(int64,int64)
  if !local&&observer!=nil{observe=func(up,down int64){observer(host,port,ip,up,down)};observe(0,0)}
  rw:=&accessResponse{ResponseWriter:w,observe:observe}
  var body *countedBody
  if r.Body!=nil&&r.Body!=http.NoBody{body=&countedBody{ReadCloser:r.Body,observe:observe};r.Body=body}
  defer func(){
   // Do not log query strings, auth headers, cookies or bodies.
   status:=rw.status;if status==0{status=499}
   if sink==nil{return}
   if local&&!trace.retain&&status<400&&trace.failure==""&&trace.queueMicros==0&&rw.policyReason==""{return}
   up:=rw.wsUp.Load();if body!=nil{up+=body.n.Load()}
   var gateway *logstore.GatewayDiagnostic
   if trace.failure!=""||trace.queueMicros>0{
    if trace.requestID==""{trace.requestID=newCorrelationID()}
    gateway=&logstore.GatewayDiagnostic{Failure:trace.failure,Resource:trace.resource,QueueMicros:trace.queueMicros,InspectionMicros:trace.inspectionMicros,RequestID:trace.requestID}
   }
   sink(logstore.AccessEntry{Gateway:gateway,Time:time.Now().Format(time.RFC3339),Domain:host,ServerPort:port,Method:r.Method,Path:r.URL.EscapedPath(),Status:status,ResponseTime:time.Since(start).Seconds(),ClientIP:ip,Upstream:upstream,RequestLength:up,BytesSent:rw.n.Load(),UserAgent:r.UserAgent(),PolicyReason:rw.policyReason,RequestID:trace.requestID,WAFInspected:trace.inspected,WAFHit:trace.hit,WAFThresholdHit:trace.thresholdHit,WAFWouldBlock:trace.wouldBlock,WAFScoreKnown:trace.scoreKnown,WAFServiceID:trace.serviceID})
  }()
  next.ServeHTTP(rw,r)
 })
}


// Classify only for telemetry. An unresolved trusted proxy (missing,
// malformed or all-trusted chain) must remain visible in logs.
func logClient(trusted prefixes, header string) func(*http.Request) netip.Addr {
 return func(r *http.Request) netip.Addr {
  ip := resolvedIP(r, trusted, header).Unmap()
  if trace, _ := r.Context().Value(wafTraceKey{}).(*wafTrace); trace != nil {
   trace.local = (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) && !trusted.contains(ip)
  }
  return ip
 }
}
