// Package nativegateway contains the native Go data plane.
package nativegateway

import (
 "bytes"
 "context"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "strconv"
 "runtime/debug"
 "strings"
 "sync"
 "sync/atomic"
 "time"

 corazaconf "github.com/corazawaf/coraza-coreruleset/coraza/v3"
 crs "github.com/corazawaf/coraza-coreruleset/crs/v4"
 "github.com/jcchavezs/mergefs"
 "github.com/corazawaf/coraza/v3"
 "github.com/corazawaf/coraza/v3/types"
 "github.com/fonu/fonu/internal/proxy"
 "github.com/fonu/fonu/internal/waflog"
)

var CorazaVersion = embeddedDependencyVersion("github.com/corazawaf/coraza/v3")
func embeddedDependencyVersion(module string)string{
 if info,ok:=debug.ReadBuildInfo();ok{for _,dep:=range info.Deps{if dep.Path==module{if dep.Replace!=nil{return strings.TrimPrefix(dep.Replace.Version,"v")};return strings.TrimPrefix(dep.Version,"v")}}};return "unknown"
}
// Report the version actually embedded by the official CRS module.
var CRSVersion = strings.TrimPrefix(crs.Version, "v")
const BodyLimit = 128 * 1024
// Bound aggregate CRS transactions, even with several configured rule sets.
const maxWAFTransactions=32
var wafSlots=make(chan struct{},maxWAFTransactions)
// Retained response transactions cannot consume all request-only slots.
var wafResponseSlots=make(chan struct{},8)
var wafResponseBudget atomic.Int64
const maxWAFResponseBudget int64=64*1024*1024
func reserveWAFResponse(n int64)bool{for{used:=wafResponseBudget.Load();if n>maxWAFResponseBudget-used{return false};if wafResponseBudget.CompareAndSwap(used,used+n){return true}}}
// Conservative admission budget for concurrent request inspection buffers.
// This is not a process-wide heap limit or a limit on streamed uploads.
const maxWAFBodyBudget int64 = 128 * 1024 * 1024
var wafBodyBudget atomic.Int64
func reserveWAFBody(n int64) bool {
 for { used:=wafBodyBudget.Load(); if n>maxWAFBodyBudget-used{return false}; if wafBodyBudget.CompareAndSwap(used,used+n){return true} }
}
var errWAFCapacity=errors.New("WAF capacity exceeded")

type Mode string
const (
 Off Mode = "off"
 Detect Mode = "detect"
 Block Mode = "block"
)
func (m Mode) Valid() bool { return m==Off||m==Detect||m==Block }

type Decision struct {
 Status int `json:"status"`
 Reason string `json:"reason,omitempty"`
 AutoBanned bool `json:"auto_banned,omitempty"`
 ResponseState string `json:"response_state,omitempty"`
 OutboundScore *int `json:"outbound_score,omitempty"`
 OutboundThreshold *int `json:"outbound_threshold,omitempty"`
 InterruptRuleID int `json:"interrupt_rule_id,omitempty"`
 ProfileID string `json:"profile_id,omitempty"`
 ProfileName string `json:"profile_name,omitempty"`
 PolicyRevision string `json:"policy_revision,omitempty"`
 Score int `json:"score"`
 Threshold int `json:"inbound_threshold"`
 ThresholdReached *bool `json:"threshold_reached,omitempty"`
 WouldBlock *bool `json:"would_block,omitempty"`
 Mode Mode `json:"effective_mode"`
 Matches []waflog.Match `json:"matches,omitempty"`
 RequestID string `json:"request_id,omitempty"`
 Whitelisted bool `json:"whitelisted,omitempty"`
 RuleIDs []int `json:"rule_ids"`
 Category string `json:"category"`
 Partial bool `json:"partial"`
 Paranoia int `json:"paranoia"`
 DetectionParanoia int `json:"detection_paranoia,omitempty"`
 DetectionScore *int `json:"detection_score,omitempty"`
 LevelScores *[4]int `json:"level_scores,omitempty"`
 DurationMS float64 `json:"duration_ms"`
}
type Engine struct {
 mode Mode
 waf coraza.WAF
 slots chan struct{}
 largePaths map[string]bool
 bodyLimit int
 profile proxy.WAFProfile
}
func NewEngine(mode Mode)(*Engine,error){return newEngine(mode,nil)}
func newEngine(mode Mode,exceptions []proxy.WAFException)(*Engine,error){return newConfiguredEngine(mode,exceptions,nil)}
func newConfiguredEngine(mode Mode,exceptions []proxy.WAFException,paths []string)(*Engine,error){return newProfileEngine(mode,exceptions,paths,proxy.DefaultWAFProfile())}
func newProfileEngine(mode Mode,exceptions []proxy.WAFException,paths []string,profile proxy.WAFProfile)(*Engine,error){
 if err:=proxy.ValidateWAFLargeBodyPaths(paths);err!=nil{return nil,err}
 if err:=validateProfileExceptions(exceptions,profile);err!=nil{return nil,err}
 if !mode.Valid(){return nil,fmt.Errorf("invalid WAF mode")}
 profileRules,err:=profileDirectives(profile);if err!=nil{return nil,err}
 limit:=profile.BodyLimitKiB*1024
 e:=&Engine{mode:mode,slots:make(chan struct{},16),largePaths:map[string]bool{},bodyLimit:limit,profile:profile}
 for _,p:=range paths{e.largePaths[p]=true}
 if mode==Off{return e,nil}
 ruleEngine:="DetectionOnly"
 if mode==Block{ruleEngine="On"}
 // Independently pinned official CRS and engine-matched recommended config.
 // No raw audit logs or temporary body files. Response buffering is opt-in.
 responseDirectives:="SecResponseBodyAccess Off"
 if profile.ResponseInspection {responseDirectives="SecResponseBodyAccess On\nSecResponseBodyLimit 262145\nSecResponseBodyLimitAction ProcessPartial"}
 directives:=fmt.Sprintf(`Include @coraza.conf-recommended
SecRuleEngine %s
SecAuditEngine Off
SecDebugLogLevel 0
SecRequestBodyAccess On
SecRequestBodyLimit %d
SecRequestBodyInMemoryLimit %d
SecRequestBodyLimitAction ProcessPartial
%s
Include @crs-setup.conf.example
%s
%s
`,ruleEngine,limit,limit,responseDirectives,exceptionDirectives(exceptions),profileRules)
 w,err:=coraza.NewWAF(coraza.NewWAFConfig().WithRootFS(mergefs.Merge(crs.FS, corazaconf.FS)).WithDirectives(directives).WithErrorCallback(func(types.MatchedRule){}))
 if err!=nil{return nil,fmt.Errorf("compile embedded CRS: %w",err)}
 e.waf=w
 return e,nil
}

type replayBody struct { io.Reader; original io.Closer }
func(b *replayBody)Close()error{return b.original.Close()}

func(e *Engine) Inspect(r *http.Request)(Decision,error){return e.inspect(r,nil)}
func(e *Engine) inspect(r *http.Request,response *responseInspection)(d Decision,err error){
 start:=time.Now()
 defer func(){d.DurationMS=float64(time.Since(start).Microseconds())/1000}()
 if e.mode==Off{return d,nil}
 d.Paranoia=e.profile.Paranoia;d.DetectionParanoia=e.profile.DetectionLevel()
 d.Score=-1;d.Threshold=e.profile.InboundThreshold;d.Mode=e.mode;d.ProfileID=e.profile.ID;d.ProfileName=e.profile.Name
 partialAllowed:=e.profile.Overflow=="partial"||(e.largePaths[r.URL.EscapedPath()]&&(r.Method=="POST"||r.Method=="PUT"||r.Method=="PATCH"))
 if e.mode==Block&&!partialAllowed&&r.ContentLength>int64(e.bodyLimit){d.Status=http.StatusRequestEntityTooLarge;d.Reason="body_limit";d.Partial=true;v:=true;d.WouldBlock=&v;return d,nil}
 retained:=false
 select{case e.slots<-struct{}{}:defer func(){if !retained{<-e.slots}}();default:return d,errWAFCapacity}
 select{case wafSlots<-struct{}{}:defer func(){if !retained{<-wafSlots}}();default:return d,errWAFCapacity}
 reserve:=int64(0)
 if r.Body!=nil&&r.Body!=http.NoBody {reserve=int64(e.bodyLimit)*2+2}
 if response!=nil {
  reserve+=2*(maxResponseInspectionBytes+1)
  select{case wafResponseSlots<-struct{}{}:default:return d,errWAFCapacity}
  defer func(){if !retained{<-wafResponseSlots}}()
  if !reserveWAFResponse(reserve){return d,errWAFCapacity}
  defer func(){if !retained{wafResponseBudget.Add(-reserve)}}()
 }
 if !reserveWAFBody(reserve){return d,errWAFCapacity}
 defer func(){if !retained{wafBodyBudget.Add(-reserve)}}()
 tx:=e.waf.NewTransaction()
 defer func(){if !retained{tx.ProcessLogging();_ = tx.Close()}}()
 peer,port,_:=net.SplitHostPort(r.RemoteAddr)
 clientPort,_:=strconv.Atoi(port)
 local,localPort:="",0
 if addr,ok:=r.Context().Value(http.LocalAddrContextKey).(net.Addr);ok{
  var p string
  local,p,_=net.SplitHostPort(addr.String());localPort,_=strconv.Atoi(p)
 }
 tx.ProcessConnection(peer,clientPort,local,localPort)
 tx.ProcessURI(r.URL.RequestURI(),r.Method,r.Proto)
 tx.SetServerName(r.Host)
 tx.AddRequestHeader("Host",r.Host)
 for k,vs:=range r.Header{for _,v:=range vs{tx.AddRequestHeader(k,v)}}
 for _,v:=range r.TransferEncoding{tx.AddRequestHeader("Transfer-Encoding",v)}
 if r.ContentLength>=0&&r.Body!=nil&&r.Body!=http.NoBody&&r.Header.Get("Content-Length")==""{
  tx.AddRequestHeader("Content-Length",strconv.FormatInt(r.ContentLength,10))
 }
 it:=tx.ProcessRequestHeaders()
 if it==nil{
  if r.Body!=nil&&r.Body!=http.NoBody&&tx.IsRequestBodyAccessible(){
   // Explicit bounded inspection. An opted-in upload path still runs all
   // request-header and prefix rules; the uninspected tail is replayed.
   original:=r.Body
   prefix,readErr:=io.ReadAll(io.LimitReader(original,int64(e.bodyLimit)+1))
   if readErr!=nil{return d,readErr}
   r.Body=&replayBody{Reader:io.MultiReader(bytes.NewReader(prefix),original),original:original}
   d.Partial=len(prefix)>e.bodyLimit
   if d.Partial&&e.mode==Block&&!partialAllowed{d.Status=http.StatusRequestEntityTooLarge;d.Reason="body_limit";v:=true;d.WouldBlock=&v;return d,nil}
   // Pass the sentinel byte to Coraza so its native ProcessPartial path
   // sets INBOUND_DATA_ERROR and handles truncated multipart correctly.
   if len(prefix)>0{
    var n int
    it,n,err=tx.WriteRequestBody(prefix)
    if err!=nil{return d,err}
    if n!=len(prefix)&&!(d.Partial&&n==e.bodyLimit)&&it==nil{return d,fmt.Errorf("incomplete WAF body inspection")}
   }
  }
  if it==nil{it,err=tx.ProcessRequestBody();if err!=nil{return d,err}}
 }
 // Only retain bounded diagnostic metadata. Never retain matched values.
 ids:=map[int]bool{}
 add:=func(id int){if id>0&&!ids[id]&&len(d.RuleIDs)<32{ids[id]=true;d.RuleIDs=append(d.RuleIDs,id)}}
 for _,m:=range tx.MatchedRules(){
  if m==nil||m.Rule()==nil{continue}
  id:=m.Rule().ID()
  // Ignore internal CRS initialization and non-logging control rules.
  if (id>=900000&&id<902000)||strings.TrimSpace(m.Message())==""{continue}
  add(id)
 }
 if e.mode==Detect {
  if x,ok:=tx.(interface{DetectionOnlyInterruption() *types.Interruption});ok{
   predicted:=x.DetectionOnlyInterruption();if predicted!=nil{add(predicted.RuleID);d.InterruptRuleID=predicted.RuleID;d.Reason=interruptionReason(predicted.RuleID);v:=true;d.WouldBlock=&v}else if !d.Partial{v:=false;d.WouldBlock=&v}
  }
 }
 if it!=nil{
  add(it.RuleID)
  if e.mode==Block{
   d.InterruptRuleID=it.RuleID;d.Reason=interruptionReason(it.RuleID)
   d.Status=it.Status
   if d.Status<400||d.Status>599{d.Status=http.StatusForbidden}
  }
 }
 d.Category=waflog.CategoryForRules(d.RuleIDs)
 collectDiagnostics(tx,&d)
 // Direct parser interruptions occur before CRS evaluation. Do not report
 // the initialization zero as an evaluated score.
 if d.InterruptRuleID>=200000&&d.InterruptRuleID<200010{
  d.Score=-1;d.DetectionScore=nil;d.ThresholdReached=nil;d.LevelScores=nil
 }
 if d.Partial&&!partialAllowed{v:=true;d.WouldBlock=&v;if d.Reason==""{d.Reason="body_limit"}}
 if response!=nil&&d.Status==0{
  response.tx=tx;response.release=func(){defer func(){wafBodyBudget.Add(-reserve);wafResponseBudget.Add(-reserve);<-wafResponseSlots;<-wafSlots;<-e.slots}();defer tx.Close();tx.ProcessLogging()};retained=true
  d.ResponseState="pending"
 }
 return d,nil
}

// The caches compile only on explicit use. No CRS allocation for ordinary v3
// startup with the preview disabled.
type Engines struct{detectOnce,blockOnce sync.Once;detect,block *Engine;detectErr,blockErr error}
func(e *Engines)Get(mode Mode)(*Engine,error){
 switch mode{
 case Off:return NewEngine(Off)
 case Detect:e.detectOnce.Do(func(){e.detect,e.detectErr=NewEngine(Detect)});return e.detect,e.detectErr
 case Block:e.blockOnce.Do(func(){e.block,e.blockErr=NewEngine(Block)});return e.block,e.blockErr
 default:return nil,fmt.Errorf("invalid WAF mode")
 }
}

// Used by the listener to ensure cancellation reaches long-lived requests.
func withBaseContext(ctx context.Context)func(net.Listener)context.Context{return func(net.Listener)context.Context{return ctx}}

// Use the raw URI, not decoded REQUEST_FILENAME, to avoid extending an exact
// exception to encoded or normalized variants. The validated path contains
// no quotes, escapes, query syntax or regex operators except literal dots.
func exceptionDirectives(exceptions []proxy.WAFException)string{
 var b strings.Builder
 for i,e:=range exceptions{
  literal:=strings.ReplaceAll(e.Path,".","[.]")
  action:=fmt.Sprintf("ruleRemoveById=%d",e.RuleID)
  if e.Variable!=""{action=fmt.Sprintf("ruleRemoveTargetById=%d;%s",e.RuleID,e.Variable);if e.Field!=""{action+=":"+e.Field}}
  fmt.Fprintf(&b,"SecRule REQUEST_URI_RAW \"@rx ^%s(?:[?]|$)\" \"id:%d,phase:1,pass,nolog,t:none,ctl:%s\"\n",literal,10000+i,action)
 }
 return b.String()
}

func interruptionReason(id int) string {
 switch {
 case id>=949000&&id<950000:return "inbound_threshold"
 case id>=200000&&id<201000:return "request_parser"
 case id>=100000&&id<200000:return "custom_rule"
 default:return "rule_interruption"
 }
}
