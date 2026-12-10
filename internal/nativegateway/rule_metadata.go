package nativegateway
import("regexp";"sort";"strconv";"strings")
type RuleInfo struct {
 ID int `json:"id"`
 Phase int `json:"phase,omitempty"`
 Paranoia int `json:"paranoia,omitempty"`
 Message string `json:"message,omitempty"`
 Severity string `json:"severity,omitempty"`
 Control bool `json:"control,omitempty"`
 ScoreOnlyCompatible bool `json:"score_only_compatible,omitempty"`
 Targets []string `json:"targets,omitempty"`
}
var rulePhaseAction=regexp.MustCompile(`(?:^|[",[:space:]])phase:([1-5])(?:[,[:space:]"]|$)`)
var rulePLTag=regexp.MustCompile(`tag:'paranoia-level/([1-4])'`)
var ruleSeverityAction=regexp.MustCompile(`severity:'?([A-Za-z]+|[0-7])`)
// Extract positive variable names from the rule's declared target list.
// Unknown/dynamic selectors remain unclassified rather than guessed.
var ruleTargetList=regexp.MustCompile(`^SecRule[[:space:]]+(?:"([^"]+)"|([^[:space:]]+))`)
var ruleTargetName=regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
func ruleTargets(directive string)[]string{
 m:=ruleTargetList.FindStringSubmatch(directive);if len(m)!=3{return nil}
 raw:=m[1];if raw==""{raw=m[2]}
 seen:=map[string]bool{};var out []string
 for _,part:=range strings.Split(raw,"|"){
  part=strings.TrimSpace(part);if strings.HasPrefix(part,"!"){continue}
  part=strings.TrimPrefix(part,"&");name,_,_:=strings.Cut(part,":")
  if ruleTargetName.MatchString(name)&&!seen[name]{seen[name]=true;out=append(out,name)}
 }
 sort.Strings(out);return out
}
func parseRuleMetadata(text string,group int)[]RuleInfo{
 byID:=map[int]RuleInfo{}
 var logical strings.Builder
 flush:=func(){
  directive:=logical.String();logical.Reset()
  for _,m:=range ruleIDAction.FindAllStringSubmatch(directive,-1){
   id,_:=strconv.Atoi(m[1]);if id/1000!=group{continue}
   rule:=RuleInfo{ID:id,Targets:ruleTargets(directive)}
   if v:=rulePhaseAction.FindStringSubmatch(directive);len(v)==2{rule.Phase,_=strconv.Atoi(v[1])}
   if v:=rulePLTag.FindStringSubmatch(directive);len(v)==2{rule.Paranoia,_=strconv.Atoi(v[1])}
   if v:=staticRuleMessage.FindStringSubmatch(directive);len(v)==2&&!strings.Contains(v[1],"%{"){rule.Message=v[1]}
   if v:=ruleSeverityAction.FindStringSubmatch(directive);len(v)==2{rule.Severity=v[1]}
   // Only mark explicit flow-control rules; dynamic msg templates remain unknown.
   rule.Control=rule.Message==""&&strings.Contains(directive,"skipAfter:")
   // Refuse score overrides if a later CRS changes the original rule's action shape.
   rule.ScoreOnlyCompatible=rule.Paranoia==1&&!rule.Control&&!strings.Contains(directive,"chain,")&&!strings.Contains(directive,"chain\"")&&strings.Count(directive,"setvar:'tx.inbound_anomaly_score_pl1=+%{tx.critical_anomaly_score}'")==1&&strings.Count(directive,"setvar:'tx.inbound_anomaly_score_")==1
   byID[id]=rule
  }
 }
 for _,line:=range strings.Split(text,"\n"){
  line=strings.TrimSpace(line);if line==""||strings.HasPrefix(line,"#"){continue}
  more:=strings.HasSuffix(line,"\\")
  logical.WriteString(strings.TrimSuffix(line,"\\"));logical.WriteByte(' ')
  if !more{flush()}
 }
 if logical.Len()>0{flush()}
 out:=make([]RuleInfo,0,len(byID));for _,v:=range byID{out=append(out,v)};sort.Slice(out,func(i,j int)bool{return out[i].ID<out[j].ID});return out
}
func catalogRuleInfo(id int)(RuleInfo,bool){
 catalogOnce.Do(func(){cachedCatalog,catalogErr=readRuleCatalog()})
 for _,file:=range cachedCatalog{if file.Group!=id/1000{continue};i:=sort.Search(len(file.Rules),func(i int)bool{return file.Rules[i].ID>=id});if i<len(file.Rules)&&file.Rules[i].ID==id{return file.Rules[i],true}}
 return RuleInfo{},false
}
