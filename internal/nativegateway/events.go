package nativegateway

import(
 "net"
 "net/http"
 "strconv"

 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/waflog"
)

// RuleEventSink records one real event per inspected request, after the
// trusted-client policy has sanitized RemoteAddr. No raw URL/query/body.
func RuleEventSink(store *waflog.Store)func(proxy.Rule,*http.Request,Decision){
 return func(rule proxy.Rule,r *http.Request,d Decision){
  if store==nil{return}
  if d.Partial{store.ObservePartial(d.Status!=0)}
  if len(d.RuleIDs)==0{return}
  ip,_,err:=net.SplitHostPort(r.RemoteAddr);if err!=nil{return}
  host:=r.Host
  if h,_,err:=net.SplitHostPort(host);err==nil{host=h}
  port:=rule.ListenPort
  if addr,ok:=r.Context().Value(http.LocalAddrContextKey).(net.Addr);ok{
   if _,p,err:=net.SplitHostPort(addr.String());err==nil{if n,e:=strconv.Atoi(p);e==nil{port=n}}
  }
  action:="detect";if d.Status!=0{action="block"}else if d.Whitelisted{action="whitelist"}
  store.Record(waflog.Event{ServiceID:rule.ID,Service:rule.Name,Domain:host,Port:port,ClientIP:ip,Method:r.Method,RuleIDs:d.RuleIDs,Category:d.Category,Action:action,Score:-1,Paranoia:d.Paranoia,DurationMS:d.DurationMS,Partial:d.Partial})
 }
}
