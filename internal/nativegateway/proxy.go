package nativegateway

import (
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
  Rewrite:func(pr *httputil.ProxyRequest){
   pr.SetURL(target)
   if !upstreamHost{pr.Out.Host=pr.In.Host}
   pr.SetXForwarded()
   for _,h:=range []string{"X-Real-IP","True-Client-IP","CF-Connecting-IP","X-Fonu-Preview-Token","X-Real-Proto","X-Forwarded-Port"}{pr.Out.Header.Del(h)}
   if ip,_,err:=net.SplitHostPort(pr.In.RemoteAddr);err==nil{pr.Out.Header.Set("X-Real-IP",ip)}
   scheme:="http";port:="80";if pr.In.TLS!=nil{scheme="https";port="443"}
   if addr,ok:=pr.In.Context().Value(http.LocalAddrContextKey).(net.Addr);ok{if _,p,e:=net.SplitHostPort(addr.String());e==nil{port=p}}
   pr.Out.Header.Set("X-Real-Proto",scheme);pr.Out.Header.Set("X-Forwarded-Port",port)
  },
  ErrorHandler:func(w http.ResponseWriter,_ *http.Request,err error){
   var tooLarge *http.MaxBytesError
   if errors.As(err,&tooLarge){http.Error(w,"request body too large",http.StatusRequestEntityTooLarge);return}
   http.Error(w,"upstream unavailable",http.StatusBadGateway)
  },
 }
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if engine!=nil{
   decision,err:=engine.Inspect(r)
   if err!=nil{
    var tooLarge *http.MaxBytesError
    if errors.As(err,&tooLarge){http.Error(w,"request body too large",http.StatusRequestEntityTooLarge);return}
    http.Error(w,"request inspection unavailable",http.StatusServiceUnavailable);return
   }
   if onDecision!=nil{onDecision(r,decision)}
   if decision.Status!=0{http.Error(w,http.StatusText(decision.Status),decision.Status);return}
  }
  proxy.ServeHTTP(w,r)
 })
}

// A snapshot shares pools only between routes with the same TLS verification
// policy. The transport still separates connections by upstream authority.
func newUpstreamTransport(skipTLSVerify bool) *http.Transport {
 return &http.Transport{
  DialContext: (&net.Dialer{Timeout: 10*time.Second, KeepAlive: 30*time.Second}).DialContext,
  ForceAttemptHTTP2: true, MaxIdleConns: 100, MaxIdleConnsPerHost: 16,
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
