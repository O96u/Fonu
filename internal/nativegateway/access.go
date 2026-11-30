package nativegateway

import (
 "bufio"
 "bytes"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/netip"
 "strings"
 "time"
 "unicode"
 "sync/atomic"
 "sync"

 "github.com/fonu/fonu/internal/logstore"
 "gopkg.in/natefinch/lumberjack.v2"
)

// AccessLog writes the existing access.log schema. Existing ingest, history,
// notifications and traffic aggregation consume it without a second producer.
type AccessLog struct{
 writer io.WriteCloser
 mu sync.Mutex
 closed bool
 failed atomic.Uint64
 completed atomic.Uint64
 queue chan string
 done chan struct{}
 observer atomic.Pointer[func()]
}
func NewAccessLog(path string)*AccessLog{
 return &AccessLog{writer:&lumberjack.Logger{Filename:path,MaxSize:20,Compress:true}}
}
// NewBufferedAccessLog batches production writes while keeping the historical
// file schema readable until every log consumer has migrated to SQLite.
func NewBufferedAccessLog(path string)*AccessLog{
 a:=NewAccessLog(path)
 a.queue=make(chan string,1024)
 a.done=make(chan struct{})
 go a.run()
 return a
}
func(a *AccessLog)SetFlushObserver(observer func()){
 if observer==nil{a.observer.Store(nil);return}
 a.observer.Store(&observer)
}
func(a *AccessLog)Close()error{
 a.mu.Lock()
 if a.closed{a.mu.Unlock();return nil}
 a.closed=true
 if a.queue!=nil{close(a.queue)}
 a.mu.Unlock()
 if a.done!=nil{<-a.done}
 return a.writer.Close()
}
func(a *AccessLog)run(){
 defer close(a.done)
 ticker:=time.NewTicker(200*time.Millisecond);defer ticker.Stop()
 var buf bytes.Buffer
 count:=uint64(0)
 flush:=func(){
  if count==0{return}
  n,err:=a.writer.Write(buf.Bytes())
  if err!=nil||n!=buf.Len(){a.failed.Add(count)}else{
   a.completed.Add(count)
   if observer:=a.observer.Load();observer!=nil{(*observer)()}
  }
  buf.Reset();count=0
 }
 for{
  select{
  case line,ok:=<-a.queue:
   if !ok{flush();return}
   buf.WriteString(line);count++
   if count>=100||buf.Len()>=256*1024{flush()}
  case <-ticker.C:flush()
  }
 }
}
func(a *AccessLog)Failures()uint64{return a.failed.Load()}
func(a *AccessLog)Completed()uint64{return a.completed.Load()}
func(a *AccessLog)Write(e logstore.AccessEntry){
 a.mu.Lock();defer a.mu.Unlock();if a.closed{a.failed.Add(1);return}
 suffix:="";if logstore.ValidPolicyReason(e.PolicyReason){suffix=" policy="+e.PolicyReason}
 line:=fmt.Sprintf("%s %s %d %s %s %d %.6f %s %s %d %d%s \"%s\"\n",
 e.Time,token(e.Domain),e.ServerPort,token(e.Method),token(e.Path),e.Status,e.ResponseTime,token(e.ClientIP),token(e.Upstream),e.RequestLength,e.BytesSent,suffix,agent(e.UserAgent))
 if a.queue!=nil{a.queue<-line;return}
 if n,err:=io.WriteString(a.writer,line);err!=nil||n!=len(line){a.failed.Add(1);return}
 a.completed.Add(1)
}
func token(s string)string{
 s=strings.Map(func(r rune)rune{if unicode.IsSpace(r)||unicode.IsControl(r)||r=='"'{return '_'};return r},s)
 if len(s)>4096{s=s[:4096]};if s==""{return "-"};return s
}
func agent(s string)string{
 s=strings.Map(func(r rune)rune{if unicode.IsControl(r)||r=='"'{return '_'};return r},s)
 if len(s)>512{s=s[:512]};return s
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
func accessHandler(next http.Handler,host string,port int,upstream string,client func(*http.Request)netip.Addr,sink func(logstore.AccessEntry),observer ByteObserver)http.Handler{
 if sink==nil&&observer==nil{return next}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  start:=time.Now()
  ip:=client(r).String()
  var observe func(int64,int64)
  if observer!=nil{observe=func(up,down int64){observer(host,port,ip,up,down)};observe(0,0)}
  rw:=&accessResponse{ResponseWriter:w,observe:observe}
  var body *countedBody
  if r.Body!=nil&&r.Body!=http.NoBody{body=&countedBody{ReadCloser:r.Body,observe:observe};r.Body=body}
  defer func(){
   // Do not log query strings, auth headers, cookies or bodies.
   status:=rw.status;if status==0{status=499}
   if sink==nil{return}
   up:=rw.wsUp.Load();if body!=nil{up+=body.n.Load()}
   sink(logstore.AccessEntry{Time:time.Now().Format(time.RFC3339),Domain:host,ServerPort:port,Method:r.Method,Path:r.URL.EscapedPath(),Status:status,ResponseTime:time.Since(start).Seconds(),ClientIP:ip,Upstream:upstream,RequestLength:up,BytesSent:rw.n.Load(),UserAgent:r.UserAgent(),PolicyReason:rw.policyReason})
  }()
  next.ServeHTTP(rw,r)
 })
}
