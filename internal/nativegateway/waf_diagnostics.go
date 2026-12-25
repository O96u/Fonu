package nativegateway

import (
 "crypto/rand"
 "github.com/fonu/fonu/web/src/wafschema"
 "encoding/hex"
 "net/http"
 "regexp"
 "strconv"
 "strings"

 "github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
 "github.com/corazawaf/coraza/v3/types"
 "github.com/fonu/fonu/internal/waflog"
)

// Coraza v3.9.0 exposes the transaction collections via its plugin interface.
// Read the aggregate produced by CRS; do not infer scores from rule severities.
func transactionInt(tx types.Transaction,key string)(int,bool){
 state,ok:=tx.(interface{Variables() plugintypes.TransactionVariables})
 if !ok{return 0,false}
 values:=state.Variables().TX().Get(key)
 if len(values)!=1{return 0,false}
 n,err:=strconv.Atoi(values[0]);return n,err==nil&&n>=0
}

var staticRuleMessage=regexp.MustCompile(`msg:'([^']{1,200})'`)


func collectDiagnostics(tx types.Transaction,d *Decision){
 if score,ok:=transactionInt(tx,"blocking_inbound_anomaly_score");ok{d.Score=score}
 if score,ok:=transactionInt(tx,"detection_inbound_anomaly_score");ok{
  if observed,valid:=transactionInt(tx,"fonu_observed_score");valid{score+=observed}
  d.DetectionScore=&score
 }
 var scores [4]int;complete:=true
 for i:=range scores{n,ok:=transactionInt(tx,"inbound_anomaly_score_pl"+strconv.Itoa(i+1));if !ok{complete=false;break};scores[i]=n};if complete{d.LevelScores=&scores}
 if threshold,ok:=transactionInt(tx,"inbound_anomaly_score_threshold");ok&&threshold>0{d.Threshold=threshold}
 if d.Score>=0&&d.Threshold>0{v:=d.Score>=d.Threshold;d.ThresholdReached=&v}
 seen:=map[int]bool{}
 for _,m:=range tx.MatchedRules(){
  if m==nil||m.Rule()==nil{continue}
  id:=m.Rule().ID()
  if seen[id]||len(d.Matches)>=16||id>=900000&&id<902000||strings.TrimSpace(m.Message())==""{continue}
  seen[id]=true
  name:="CRS 规则"
  if id==949110||id==949111{name="入站异常评分达到阈值"}else if id>=100000&&id<=199999{name="自定义规则"}else if info,ok:=catalogRuleInfo(id);ok&&info.Message!=""{name=info.Message}else if raw:=staticRuleMessage.FindStringSubmatch(m.Rule().Raw());len(raw)==2{
   // The unexpanded static rule template is safe; do not persist expanded macros.
   name=raw[1]
   if strings.Contains(name,"%{"){name="CRS 规则（动态说明已省略）"}
  }
  detail:=waflog.Match{RuleID:id,Name:name}
  for _,match:=range m.MatchedDatas(){
   if match==nil||len(detail.Targets)>=4{continue}
   target:=waflog.Target{Variable:match.Variable().Name(),Field:safeTargetField(match.Variable().Name(),match.Key())}
   // Store.Record scopes each opaque tag to the service and variable.
   // Never include queries, matched values or unredacted paths in logs.
   if target.Variable=="REQUEST_FILENAME"{
    if state,ok:=tx.(interface{Variables() plugintypes.TransactionVariables});ok{
     path,_,_:=strings.Cut(state.Variables().RequestURIRaw().Get(),"?")
     target.Tag=waflog.HiddenTag(path)
    }
   }else if target.Field=="[已隐藏]"{target.Tag=waflog.HiddenTag(match.Key())}
   duplicate:=false;for _,old:=range detail.Targets{if old==target{duplicate=true;break}}
   if !duplicate{detail.Targets=append(detail.Targets,target)}
  }
  d.Matches=append(d.Matches,detail)
 }
 if d.Status!=0{v:=true;d.WouldBlock=&v}
 if d.WouldBlock==nil&&d.Mode==Block&&d.Status==0&&!d.Partial{v:=false;d.WouldBlock=&v}
}

// Only known structural route segments / field names are retained. Arbitrary
// path segments and keys can themselves contain tokens, usernames or secrets.
// Cookie and parameter names can themselves carry secrets. Keep known
// structural names only; arbitrary names remain hidden and are entered
// manually from the trusted application when configuring a field exclusion.
func safeTargetField(variable,key string)string{
 if variable=="REQUEST_COOKIES"||variable=="REQUEST_COOKIES_NAMES"{
  if wafschema.Known("cookieFields",key){return key}
 }
 if (variable=="ARGS"||variable=="ARGS_POST"||variable=="ARGS_GET"||variable=="ARGS_NAMES")&&wafschema.JSONField(key){return key}
 field:=safeField(key)
 // Preserve the original spelling of allowlisted argument/Cookie names.
 if field!="[已隐藏]"&&(variable=="REQUEST_COOKIES"||variable=="REQUEST_COOKIES_NAMES"||variable=="ARGS"||variable=="ARGS_GET"||variable=="ARGS_POST"||variable=="ARGS_NAMES"){return key}
 return field
}
func safeField(s string)string{
 if s==""{return ""};if len(s)<=48&&wafschema.Known("safeFields",strings.ToLower(s)){return strings.ToLower(s)};return "[已隐藏]"
}
func diagnosticPath(r *http.Request)string{
 if r==nil||r.URL==nil{return ""}
 parts:=strings.Split(r.URL.EscapedPath(),"/")
 if len(parts)>16{parts=parts[:16];parts=append(parts,"[已隐藏]")}
 for i,p:=range parts{
  if p!=""&&!wafschema.Known("safeSegments",p){parts[i]="[已隐藏]"}
 }
 path:=strings.Join(parts,"/");if len(path)>256{return "/[已隐藏]"};return path
}
func newCorrelationID()string{var b [16]byte;if _,err:=rand.Read(b[:]);err!=nil{return ""};return hex.EncodeToString(b[:])}
