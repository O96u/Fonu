package nativegateway

import (
 "context"
 "crypto/tls"
 "errors"
 "io"
 "net"
 "net/http"
 "net/http/httputil"
 "net/url"
 "strings"
 "sync"
 "time"
)

// NewProxy constructs a reusable HTTP reverse proxy. The caller is responsible
// for routing, access controls and providing a validated upstream.
func NewProxy(target *url.URL, engine *Engine, onDecision func(*http.Request,Decision), transport http.RoundTripper) http.Handler {
 return newProxy(target,engine,onDecision,transport,true,false)
}

const wafRequestReadTimeout=30*time.Second
func newProxy(target *url.URL,engine *Engine,onDecision func(*http.Request,Decision),transport http.RoundTripper,upstreamHost,skipTLSVerify bool,admissions ...*wafAdmission) http.Handler {
 var admission *wafAdmission
 if engine!=nil{
  if len(admissions)>0{admission=admissions[0]}
  if admission==nil{admission=newWAFAdmission()}
 }
 if transport==nil{transport=newUpstreamTransport(skipTLSVerify)}
 proxy:=&httputil.ReverseProxy{
  Transport:transport,
  BufferPool: &proxyBuffers,
  ModifyResponse:func(resp *http.Response)error{
   if resp.Request==nil{return nil}
   if m:=metricsFor(resp.Request);m!=nil&&resp.StatusCode>=500{m.upstream5xx.Add(1)}
   if state,ok:=resp.Request.Context().Value(responseInspectionKey{}).(*responseInspection);ok{
    if err:=state.inspect(resp);err!=nil{
     var blocked *responseBlocked
     if !errors.As(err,&blocked){markGatewayFailure(resp.Request,"waf_response_inspection_error","");if m:=metricsFor(resp.Request);m!=nil{m.wafInspectionErrors.Add(1)}}
     return err
    }
   }
   if resp.StatusCode==503{markGatewayFailure(resp.Request,"upstream_503","")}
   return nil
  },
  Rewrite:func(pr *httputil.ProxyRequest){
   pr.SetURL(target)
   if state,ok:=pr.In.Context().Value(responseInspectionKey{}).(*responseInspection);ok{ctx,cancel:=context.WithCancel(pr.Out.Context());state.cancelUpstream=cancel;pr.Out=pr.Out.WithContext(ctx)}
   if !upstreamHost{pr.Out.Host=pr.In.Host}
   pr.SetXForwarded()
   for _,h:=range []string{"X-Real-IP","True-Client-IP","CF-Connecting-IP","X-Fonu-Preview-Token","X-Real-Proto","X-Forwarded-Port"}{pr.Out.Header.Del(h)}
   if ip,_,err:=net.SplitHostPort(pr.In.RemoteAddr);err==nil{pr.Out.Header.Set("X-Real-IP",ip)}
   scheme:="http";port:="80";if pr.In.TLS!=nil{scheme="https";port="443"}
   if addr,ok:=pr.In.Context().Value(http.LocalAddrContextKey).(net.Addr);ok{if _,p,e:=net.SplitHostPort(addr.String());e==nil{port=p}}
   pr.Out.Header.Set("X-Real-Proto",scheme);pr.Out.Header.Set("X-Forwarded-Port",port)
  },
  ErrorHandler:func(w http.ResponseWriter,r *http.Request,err error){
   if errors.Is(err,errPathAccessDenied){rejectPath(w,r);return}
   var blocked *responseBlocked
   if errors.As(err,&blocked){writeGatewayError(w,r,blocked.status,"response blocked by WAF");return}
   var tooLarge *http.MaxBytesError
   if errors.As(err,&tooLarge){http.Error(w,"request body too large",http.StatusRequestEntityTooLarge);return}
   if r.Context().Err()!=nil{return}
   var timeout net.Error
   if errors.As(err,&timeout)&&timeout.Timeout(){writeGatewayError(w,r,http.StatusGatewayTimeout,"upstream timed out");return}
   writeGatewayError(w,r,http.StatusBadGateway,"upstream unavailable")
  },
 }
 // Services without WAF use the reverse proxy directly.
 if engine==nil{return proxy}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if engine!=nil{
   publish:=func(decision Decision,err error){
    if trace,_:=r.Context().Value(wafTraceKey{}).(*wafTrace);trace!=nil{trace.inspectionMicros=int64(decision.DurationMS*1000)}
    if requestWhitelistMode(r)!=""&&engine.mode==Detect{
     decision.Whitelisted=true
     evaluation:=func(id int)bool{return id>=949000&&id<950000||id>=959000&&id<960000}
     ids:=decision.RuleIDs[:0];for _,id:=range decision.RuleIDs{if !evaluation(id){ids=append(ids,id)}};decision.RuleIDs=ids
     matches:=decision.Matches[:0];for _,match:=range decision.Matches{if !evaluation(match.RuleID){matches=append(matches,match)}};decision.Matches=matches
    }
    if m:=metricsFor(r);m!=nil{m.wafRequests.Add(1);if decision.Partial{m.wafPartial.Add(1)};if errors.Is(err,errWAFCapacity){m.recordWAFCapacity(err)}else if err!=nil&&!errors.Is(err,context.Canceled)&&!errors.Is(err,context.DeadlineExceeded){m.wafInspectionErrors.Add(1)};if decision.Status>=400{m.wafBlocked.Add(1)};m.wafMicros.Add(uint64(decision.DurationMS*1000))}
    if err==nil&&onDecision!=nil{onDecision(r,decision)}
   }
   var state *responseInspection
   if engine.profile.ResponseInspection&&engine.mode!=Off{state=&responseInspection{}}
   // Queue before allocating a transaction or reading the request body.
   decision,err:=inspectWithDeadline(w,r,engine,state,wafRequestReadTimeout,admission)
   if err!=nil{
    publish(decision,err)
    if r.Context().Err()!=nil{return}
    if errors.Is(err,errWAFCapacity){
     w.Header().Set("Retry-After","1")
     message:="request inspection unavailable"
     var capacity *wafCapacityError
     if errors.As(err,&capacity){
      markGatewayFailure(r,"waf_"+capacity.kind,capacity.resource)
      if capacity.resource=="response"||capacity.resource=="response_memory"{message="response inspection unavailable"}
     }else{markGatewayFailure(r,"waf_capacity","")}
     writeGatewayError(w,r,http.StatusServiceUnavailable,message);return
    }
    var tooLarge *http.MaxBytesError
    if errors.As(err,&tooLarge){http.Error(w,"request body too large",http.StatusRequestEntityTooLarge);return}
    var timeout net.Error
    if errors.As(err,&timeout)&&timeout.Timeout(){markGatewayFailure(r,"waf_inspection_timeout","");writeGatewayError(w,r,http.StatusRequestTimeout,"request inspection timed out");return}
    markGatewayFailure(r,"waf_inspection_error","")
    writeGatewayError(w,r,http.StatusServiceUnavailable,"request inspection unavailable");return
   }
   if state!=nil&&state.tx!=nil{
    state.decision=decision;state.publish=func(d Decision){publish(d,nil)}
    defer state.finish()
     defer func(){if state.cancelUpstream!=nil{state.cancelUpstream()}}()
    proxy.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),responseInspectionKey{},state)));return
   }
   publish(decision,nil)
   if decision.Status!=0{writeGatewayError(w,r,decision.Status,http.StatusText(decision.Status));return}
  }
  proxy.ServeHTTP(w,r)
 })
}

func inspectWithDeadline(w http.ResponseWriter,r *http.Request,engine *Engine,state *responseInspection,timeout time.Duration,admission ...*wafAdmission)(Decision,error){
 if engine.mode!=Off&&r.Body!=nil&&r.Body!=http.NoBody{
  controller:=http.NewResponseController(w)
  if controller.SetReadDeadline(time.Now().Add(timeout))==nil{defer controller.SetReadDeadline(time.Time{})}
 }
 return engine.inspect(r,state,admission...)
}

// Reuse fixed-size copy buffers. ReverseProxy still streams response bodies
// and never buffers an entire upload/download.
type upstreamBufferPool struct{pool sync.Pool}
func(p *upstreamBufferPool)Get()[]byte{if b:=p.pool.Get();b!=nil{return b.([]byte)};return make([]byte,32*1024)}
func(p *upstreamBufferPool)Put(b []byte){if cap(b)==32*1024{p.pool.Put(b[:32*1024])}}
var proxyBuffers upstreamBufferPool

// A snapshot shares pools only between routes with the same TLS verification
// policy. The transport still separates connections by upstream authority.
func newUpstreamTransport(skipTLSVerify bool) *http.Transport {
 return &http.Transport{
  DialContext: (&net.Dialer{Timeout: 10*time.Second, KeepAlive: 30*time.Second}).DialContext,
  ForceAttemptHTTP2: true, MaxIdleConns: 128, MaxIdleConnsPerHost: 32,
  IdleConnTimeout: 90*time.Second, TLSHandshakeTimeout: 10*time.Second,
  ResponseHeaderTimeout: 60*time.Second, ExpectContinueTimeout: time.Second,
  TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: skipTLSVerify},
 }
}

type memoryTransport struct{}
func(memoryTransport)RoundTrip(r *http.Request)(*http.Response,error){
 return &http.Response{StatusCode:200,Status:"200 OK",Header:make(http.Header),Body:io.NopCloser(strings.NewReader("ok")),ContentLength:2,Request:r},nil
}
