package nativegateway

import (
 "bytes"
 "context"
 "fmt"
 "io"
 "mime"
 "net/http"
 "strconv"
 "strings"
 "time"

 "github.com/corazawaf/coraza/v3/types"
 "github.com/fonu/fonu/internal/waflog"
)

// Inspect bounded, finite textual responses only. Never buffer downloads,
// compressed streams, upgrades, range responses, SSE or unknown-length bodies.
const maxResponseInspectionBytes int64 = 256 * 1024
type responseInspectionKey struct{}
type responseBlocked struct{status int}
func(e *responseBlocked)Error()string{return "response blocked by WAF"}
type responseInspection struct {
 tx types.Transaction
 release func()
 cancelUpstream func()
 decision Decision
 publish func(Decision)
}
func(s *responseInspection)finish(){
 if s.tx==nil{return}
 s.tx=nil
 if s.decision.ResponseState=="pending"{s.decision.ResponseState="unavailable"}
 if s.release!=nil{s.release()}
 if s.publish!=nil{s.publish(s.decision)}
}
const responseBodyInspectionTimeout=5*time.Second
// The upstream body is still owned by ReverseProxy. Closing it cancels a
// stalled network read, without putting a deadline on non-inspected streams.
func readInspectionBody(body io.ReadCloser,timeout time.Duration,cancel ...func())([]byte,error){
 fired:=make(chan struct{})
 timer:=time.AfterFunc(timeout,func(){defer close(fired);if len(cancel)>0&&cancel[0]!=nil{cancel[0]()}else{_ = body.Close()}})
 data,err:=io.ReadAll(io.LimitReader(body,maxResponseInspectionBytes+1))
 if !timer.Stop(){<-fired;return nil,context.DeadlineExceeded}
 return data,err
}
func responseBodyEligible(resp *http.Response)bool{
 if resp.Body==nil||resp.Body==http.NoBody||resp.ContentLength<0||resp.ContentLength>maxResponseInspectionBytes||resp.StatusCode==101||resp.StatusCode==206{return false}
 if resp.Request!=nil&&(resp.Request.Method==http.MethodHead||resp.Request.Header.Get("Range")!=""){return false}
 if resp.Header.Get("Content-Encoding")!=""||resp.Uncompressed||resp.Header.Get("Content-Disposition")!=""{return false}
 media,_,err:=mime.ParseMediaType(resp.Header.Get("Content-Type"));if err!=nil{return false}
 switch media{case "text/plain","text/html","text/xml":return true};return false
}
func(s *responseInspection)inspect(resp *http.Response)(err error){
 if s.tx==nil{return nil}
 start:=time.Now()
 defer func(){s.decision.DurationMS+=float64(time.Since(start).Microseconds())/1000;s.finish()}()
 tx:=s.tx;d:=&s.decision
 d.ResponseState="headers_only"
 for k,vs:=range resp.Header{for _,v:=range vs{tx.AddResponseHeader(k,v)}}
 if resp.ContentLength>=0&&resp.Header.Get("Content-Length")==""{tx.AddResponseHeader("Content-Length",strconv.FormatInt(resp.ContentLength,10))}
 it:=tx.ProcessResponseHeaders(resp.StatusCode,resp.Proto)
 if it==nil {
  if responseBodyEligible(resp)&&tx.IsResponseBodyProcessable(){
   original:=resp.Body
   data,e:=readInspectionBody(original,responseBodyInspectionTimeout,s.cancelUpstream)
   if e!=nil{d.ResponseState="failed";return e}
   if int64(len(data))!=resp.ContentLength||int64(len(data))>maxResponseInspectionBytes{d.ResponseState="failed";return fmt.Errorf("invalid upstream response length")}
   resp.Body=&replayBody{Reader:bytes.NewReader(data),original:original}
   if len(data)>0{var n int;it,n,err=tx.WriteResponseBody(data);if err!=nil{d.ResponseState="failed";return err};if n!=len(data)&&it==nil{d.ResponseState="failed";return fmt.Errorf("incomplete response inspection")}}
   d.ResponseState="complete"
  }
  if it==nil{it,err=tx.ProcessResponseBody();if err!=nil{d.ResponseState="failed";return err}}
 }
 ids:=map[int]bool{};for _,id:=range d.RuleIDs{ids[id]=true}
 add:=func(id int){if id>0&&!ids[id]&&len(d.RuleIDs)<32{ids[id]=true;d.RuleIDs=append(d.RuleIDs,id)}}
 for _,m:=range tx.MatchedRules(){if m!=nil&&m.Rule()!=nil&&strings.TrimSpace(m.Message())!=""{id:=m.Rule().ID();if id>=950000&&id<980000{add(id)}}}
 if score,ok:=transactionInt(tx,"blocking_outbound_anomaly_score");ok{d.OutboundScore=&score}
 if threshold,ok:=transactionInt(tx,"outbound_anomaly_score_threshold");ok&&threshold>0{d.OutboundThreshold=&threshold}
 if d.Mode==Detect&&d.InterruptRuleID==0{
  if x,ok:=tx.(interface{DetectionOnlyInterruption() *types.Interruption});ok{if predicted:=x.DetectionOnlyInterruption();predicted!=nil{add(predicted.RuleID);d.InterruptRuleID=predicted.RuleID;d.Reason="response_rule";if predicted.RuleID>=959000&&predicted.RuleID<960000{d.Reason="outbound_threshold"};v:=true;d.WouldBlock=&v}}
 }
 if it!=nil&&d.Mode==Block{
  add(it.RuleID);d.InterruptRuleID=it.RuleID;d.Reason="response_rule";if it.RuleID>=959000&&it.RuleID<960000{d.Reason="outbound_threshold"}
  d.Status=it.Status;if d.Status<400||d.Status>599{d.Status=http.StatusForbidden}
  v:=true;d.WouldBlock=&v
 }
 d.Category=waflog.CategoryForRules(d.RuleIDs)
 // Keep inbound scores and decisions collected before the response phases.
 // Only refresh the bounded, redacted rule detail list.
 details:=*d;details.Matches=nil;collectDiagnostics(tx,&details);d.Matches=details.Matches
 if d.Status!=0{return &responseBlocked{status:d.Status}}
 return nil
}
