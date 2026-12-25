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
  if !keepRuleEvent(r,d){return}
  if d.Partial{store.ObservePartial(d.Status!=0)}
  if len(d.RuleIDs)==0&&!(d.Partial&&d.WouldBlock!=nil&&*d.WouldBlock){return}
  if len(d.RuleIDs)==0{d.Category="protocol"}
  ip,_,err:=net.SplitHostPort(r.RemoteAddr);if err!=nil{return}
  host:=r.Host
  if h,_,err:=net.SplitHostPort(host);err==nil{host=h}
  port:=rule.ListenPort
  if addr,ok:=r.Context().Value(http.LocalAddrContextKey).(net.Addr);ok{
   if _,p,err:=net.SplitHostPort(addr.String());err==nil{if n,e:=strconv.Atoi(p);e==nil{port=n}}
  }
  action:="detect";if d.Status!=0{action="block"}else if d.Whitelisted{action="whitelist"}
  store.Record(waflog.Event{ServiceID:rule.ID,Service:rule.Name,Domain:host,Port:port,ClientIP:ip,Method:r.Method,RuleIDs:d.RuleIDs,Category:d.Category,Action:action,Score:d.Score,Threshold:d.Threshold,ThresholdReached:d.ThresholdReached,WouldBlock:d.WouldBlock,EffectiveMode:string(d.Mode),CRSVersion:CRSVersion,CorazaVersion:CorazaVersion,ProfileID:d.ProfileID,ProfileName:d.ProfileName,PolicyRevision:d.PolicyRevision,Reason:d.Reason,InterruptRuleID:d.InterruptRuleID,ResponseState:d.ResponseState,OutboundScore:d.OutboundScore,OutboundThreshold:d.OutboundThreshold,Matches:d.Matches,Path:diagnosticPath(r),RequestID:d.RequestID,Paranoia:d.Paranoia,DetectionParanoia:d.DetectionParanoia,DetectionScore:d.DetectionScore,LevelScores:d.LevelScores,DurationMS:d.DurationMS,Partial:d.Partial})
 }
}

func keepRuleEvent(r *http.Request, d Decision) bool {
 trace, _ := r.Context().Value(wafTraceKey{}).(*wafTrace)
 return trace == nil || !trace.local || d.Status != 0 || d.Partial
}
