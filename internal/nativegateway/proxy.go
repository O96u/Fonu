package nativegateway

import (
 "context"
 "crypto/subtle"
 "crypto/tls"
 "errors"
 "fmt"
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

func newProxy(target *url.URL,engine *Engine,onDecision func(*http.Request,Decision),transport http.RoundTripper,upstreamHost,skipTLSVerify bool) http.Handler {
 if transport==nil{transport=newUpstreamTransport(skipTLSVerify)}
 proxy:=&httputil.ReverseProxy{
  Transport:transport,
  BufferPool: &proxyBuffers,
  ModifyResponse:func(resp *http.Response)error{if resp.Request!=nil{if m:=metricsFor(resp.Request);m!=nil&&resp.StatusCode>=500{m.upstream5xx.Add(1)};if state,ok:=resp.Request.Context().Value(responseInspectionKey{}).(*responseInspection);ok{return state.inspect(resp)}};return nil},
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
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if engine!=nil{
   publish:=func(decision Decision,err error){
    if requestWhitelistMode(r)!=""&&engine.mode==Detect{
     decision.Whitelisted=true
     evaluation:=func(id int)bool{return id>=949000&&id<950000||id>=959000&&id<960000}
     ids:=decision.RuleIDs[:0];for _,id:=range decision.RuleIDs{if !evaluation(id){ids=append(ids,id)}};decision.RuleIDs=ids
     matches:=decision.Matches[:0];for _,match:=range decision.Matches{if !evaluation(match.RuleID){matches=append(matches,match)}};decision.Matches=matches
    }
    if m:=metricsFor(r);m!=nil{m.wafRequests.Add(1);if decision.Partial{m.wafPartial.Add(1)};if errors.Is(err,errWAFCapacity){m.wafOverload.Add(1)};if decision.Status>=400{m.wafBlocked.Add(1)};m.wafMicros.Add(uint64(decision.DurationMS*1000))}
    if err==nil&&onDecision!=nil{onDecision(r,decision)}
   }
   var state *responseInspection
   if engine.profile.ResponseInspection&&engine.mode!=Off{state=&responseInspection{}}
   decision,err:=engine.inspect(r,state)
   if err!=nil{
    publish(decision,err)
    var tooLarge *http.MaxBytesError
    if errors.As(err,&tooLarge){http.Error(w,"request body too large",http.StatusRequestEntityTooLarge);return}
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

func loopbackHost(host string)bool{ip:=net.ParseIP(host);return ip!=nil&&ip.IsLoopback()}
func validatePreview(addr,upstream,token string)(*url.URL,error){
 host,port,err:=net.SplitHostPort(addr)
 if err!=nil||!loopbackHost(host)||port==""||port=="0"{return nil,fmt.Errorf("preview listener must use a literal loopback IP and nonzero port")}
 target,err:=url.Parse(upstream)
 if err!=nil||target==nil||(target.Scheme!="http"&&target.Scheme!="https")||!loopbackHost(target.Hostname())||target.Port()==""||target.User!=nil||target.Fragment!=""||target.RawQuery!=""{return nil,fmt.Errorf("preview upstream must be an explicit HTTP(S) loopback target with a port")}
 // Prevent loops even if different loopback addresses are supplied.
 if target.Port()==port{return nil,fmt.Errorf("preview upstream and listener must use different ports")}
 if len(token)<32{return nil,fmt.Errorf("preview requires a token of at least 32 characters")}
 return target,nil
}
func protectedPreview(next http.Handler,addr,token string)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if !strings.EqualFold(r.Host,addr)||subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Fonu-Preview-Token")),[]byte(token))!=1{
   http.Error(w,"preview access denied",http.StatusForbidden);return
  }
  r.Header.Del("X-Fonu-Preview-Token")
  next.ServeHTTP(w,r)
 })
}
type memoryTransport struct{}
func(memoryTransport)RoundTrip(r *http.Request)(*http.Response,error){
 return &http.Response{StatusCode:200,Status:"200 OK",Header:make(http.Header),Body:io.NopCloser(strings.NewReader("ok")),ContentLength:2,Request:r},nil
}
