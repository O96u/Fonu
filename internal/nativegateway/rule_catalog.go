package nativegateway

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
 "regexp"
 "sync"
	"strconv"
	"strings"

	crs "github.com/corazawaf/coraza-coreruleset/crs/v4"
	"github.com/fonu/fonu/internal/proxy"
)

type RuleFile struct {
	Name string `json:"name"`
	Group int `json:"group"`
	Size int64 `json:"size"`
	Locked bool `json:"locked"`
	Active bool `json:"active"`
 RuleIDs []int `json:"rule_ids,omitempty"`
 Rules []RuleInfo `json:"rules,omitempty"`
}

// RuleCatalog reads the exact version-pinned embedded filesystem.
// Setup, evaluation, and inactive response files cannot be disabled.
var catalogOnce sync.Once
var cachedCatalog []RuleFile
var catalogErr error
func RuleCatalog() ([]RuleFile,error) {
 catalogOnce.Do(func(){cachedCatalog,catalogErr=readRuleCatalog()})
 out:=append([]RuleFile(nil),cachedCatalog...)
 for i:=range out{out[i].RuleIDs=append([]int(nil),out[i].RuleIDs...);out[i].Rules=append([]RuleInfo(nil),out[i].Rules...);for j:=range out[i].Rules{out[i].Rules[j].Targets=append([]string(nil),out[i].Rules[j].Targets...)}}
 return out,catalogErr
}
var ruleIDAction=regexp.MustCompile(`(?:^|[",[:space:]])id:[[:space:]]*([0-9]+)(?:[,[:space:]"]|$)`)
func readRuleCatalog() ([]RuleFile,error) {
	entries,err:=fs.ReadDir(crs.FS,"@owasp_crs")
	if err!=nil{return nil,err}
	out:=make([]RuleFile,0,len(entries))
	for _,e:=range entries {
		name:=e.Name()
		if e.IsDir()||!strings.HasSuffix(name,".conf"){continue}
		parts:=strings.SplitN(name,"-",3)
		group:=0
		if len(parts)>1{group,_=strconv.Atoi(parts[1])}
		active:=strings.HasPrefix(name,"REQUEST-")
		info,err:=e.Info();if err!=nil{return nil,err}
  data,err:=fs.ReadFile(crs.FS,"@owasp_crs/"+name);if err!=nil{return nil,err}
  rules:=parseRuleMetadata(string(data),group)
  ruleIDs:=make([]int,0,len(rules));for _,rule:=range rules{ruleIDs=append(ruleIDs,rule.ID)}

		out=append(out,RuleFile{Name:name,Group:group,Size:info.Size(),Locked:!active||group<911||group>944,Active:active,RuleIDs:ruleIDs,Rules:rules})
	}
	sort.Slice(out,func(i,j int)bool{return out[i].Name<out[j].Name})
	if len(out)==0{return nil,fmt.Errorf("内置 CRS 规则清单为空")}
	return out,nil
}

// ReadRuleFile returns only exact, catalogued embedded CRS files, never arbitrary paths.
func ReadRuleFile(name string) ([]byte, error) {
	catalog, err := RuleCatalog()
	if err != nil { return nil, err }
	for _, file := range catalog {
		if file.Name == name {
			return fs.ReadFile(crs.FS, "@owasp_crs/"+file.Name)
		}
	}
	return nil, fs.ErrNotExist
}

// Validate against the pinned official catalog, not only the legacy numeric range.
func validateCatalogExceptions(exceptions []proxy.WAFException)error{return validateProfileExceptions(exceptions,proxy.DefaultWAFProfile())}
func ValidateProfileExceptions(exceptions []proxy.WAFException,profile proxy.WAFProfile)error{return validateProfileExceptions(exceptions,profile)}
func validateProfileExceptions(exceptions []proxy.WAFException,profile proxy.WAFProfile)error{
 if err:=proxy.ValidateWAFExceptions(exceptions);err!=nil{return err};if len(exceptions)==0{return nil}
 catalog,err:=RuleCatalog();if err!=nil{return err}
 disabled:=map[string]bool{};for _,name:=range profile.DisabledFiles{disabled[name]=true}
 allowed:=map[int]RuleInfo{}
 for _,f:=range catalog{if !f.Locked&&!disabled[f.Name]{for _,r:=range f.Rules{if !r.Control{allowed[r.ID]=r}}}}
 for _,e:=range exceptions{
  info,ok:=allowed[e.RuleID];if !ok{return fmt.Errorf("CRS %s：规则 %d 不存在、已停用或属于流程控制规则",CRSVersion,e.RuleID)}
  if e.Variable!=""&&len(info.Targets)>0{
   found:=false;for _,target:=range info.Targets{if target==e.Variable{found=true;break}}
   if !found{return fmt.Errorf("CRS 规则 %d 未声明检测变量 %s，请核对规则详情",e.RuleID,e.Variable)}
  }
 }
 return nil
}

func ValidateWAFProfiles(s proxy.WAFProfiles) error {
	if err:=s.Validate();err!=nil{return err}
	catalog,err:=RuleCatalog();if err!=nil{return err}
	allowed:=map[string]bool{}
	for _,f:=range catalog{if !f.Locked{allowed[f.Name]=true}}
	for _,p:=range s.Profiles{
		seen:=map[string]bool{}
		for _,name:=range p.DisabledFiles{
			if !allowed[name]||seen[name]{return fmt.Errorf("规则文件不可禁用、不存在或重复：%s",name)}
			seen[name]=true
		}
		if len(seen)>=len(allowed){return fmt.Errorf("至少保留一个请求检测规则文件")}
  for _,id:=range p.DetectOnlyRules{info,ok:=catalogRuleInfo(id);if !ok||info.Control||info.Paranoia!=1{return fmt.Errorf("CRS %s：仅检测规则 %d 不兼容",CRSVersion,id)};for _,f:=range catalog{if f.Group==id/1000&&seen[f.Name]{return fmt.Errorf("仅检测规则 %d 所属文件已停用",id)}}}
		if _,err:=customProfileDirectives(p,catalog,true);err!=nil{return err}
	}
	return nil
}

func ParseWAFProfiles(raw string)(proxy.WAFProfiles,error){
	s:=proxy.DefaultWAFProfiles()
	if raw!=""{
		s=proxy.WAFProfiles{}
		if err:=json.Unmarshal([]byte(raw),&s);err!=nil{return s,fmt.Errorf("规则组配置格式无效")}
	}
	s.NormalizeHTTPPolicies()
 return s,ValidateWAFProfiles(s)
}

// CheckWAFProfiles compiles unassigned profiles before saving them.
func CheckWAFProfiles(s proxy.WAFProfiles) error{
	if err:=ValidateWAFProfiles(s);err!=nil{return err}
	for _,p:=range s.Profiles{
		if _,err:=newProfileEngine(Detect,nil,nil,p);err!=nil{return fmt.Errorf("规则组 %s 编译失败：%w",p.Name,err)}
		all:=p;all.CustomRules=append([]proxy.CustomWAFRule(nil),p.CustomRules...);hasDisabled:=false
		for i:=range all.CustomRules{if !all.CustomRules[i].Enabled{hasDisabled=true;all.CustomRules[i].Enabled=true}}
		if hasDisabled{if _,err:=newProfileEngine(Detect,nil,nil,all);err!=nil{return fmt.Errorf("规则组 %s 停用的自定义规则编译失败：%w",p.Name,err)}}
	}
	return nil
}

func profileDirectives(p proxy.WAFProfile)(string,error){
	catalog,err:=RuleCatalog();if err!=nil{return "",err}
	if err=ValidateWAFProfiles(proxy.WAFProfiles{DefaultID:p.ID,Profiles:[]proxy.WAFProfile{p}});err!=nil{return "",err}
	disabled:=map[string]bool{}
	for _,name:=range p.DisabledFiles{disabled[name]=true}
	var b strings.Builder
	if p.Paranoia!=1||p.DetectionLevel()!=1||p.InboundThreshold!=5{
		fmt.Fprintf(&b,"SecAction \"id:19999,phase:1,pass,nolog,setvar:'tx.blocking_paranoia_level=%d',setvar:'tx.detection_paranoia_level=%d',setvar:'tx.inbound_anomaly_score_threshold=%d'\"\n",p.Paranoia,p.DetectionLevel(),p.InboundThreshold)
	}
 plugin,err:=profilePluginDirectives(p);if err!=nil{return "",err};b.WriteString(plugin)

	// CRS post-configuration references detection IDs (e.g. target updates).
	// Load the complete bundle first, then remove disabled rule ranges so
	// those references can compile. Keep the mandatory control files intact.
	b.WriteString("Include @owasp_crs/*.conf\n")
	for _,f:=range catalog{
		if disabled[f.Name]{fmt.Fprintf(&b,"SecRuleRemoveById %d-%d\n",f.Group*1000,f.Group*1000+999)}
	}
	// Coraza 3.8.1 appends non-disruptive actions to the same rule match.
 // Offset exactly the original PL1 increment; retain the raw detection total separately.
 // Never alter evaluation rules, parser rules, or arbitrary custom rules.
 for _,id:=range p.DetectOnlyRules{
  fmt.Fprintf(&b,"SecRuleUpdateActionById %d \"setvar:'tx.inbound_anomaly_score_pl1=-%%{tx.critical_anomaly_score}',setvar:'tx.fonu_observed_score=+%%{tx.critical_anomaly_score}'\"\n",id)
 }
 custom,err:=customProfileDirectives(p,catalog,false);if err!=nil{return "",err}
	b.WriteString(custom)
	return b.String(),nil
}

var restrictedHeaderName=regexp.MustCompile(`^/[a-z0-9-]+/$`)
var restrictedHeaderDefault=regexp.MustCompile(`setvar:'tx\.restricted_headers_basic=([^'%]+)'`)
func restrictedHeadersWithout(removed []string)(string,error){
 data,err:=fs.ReadFile(crs.FS,"@owasp_crs/REQUEST-901-INITIALIZATION.conf");if err!=nil{return "",err}
 m:=restrictedHeaderDefault.FindStringSubmatch(string(data));if len(m)!=2{return "",fmt.Errorf("CRS restricted headers default unavailable")}
 var out []string
 for _,header:=range strings.Fields(m[1]){
  skip:=false;for _,v:=range removed{if header=="/"+v+"/"{skip=true;break}};if skip{continue}
  if !restrictedHeaderName.MatchString(header){return "",fmt.Errorf("unexpected CRS header policy format")}
  out=append(out,header)
 }
 if len(out)==0{return "",fmt.Errorf("CRS restricted headers default empty")}
 return strings.Join(out," "),nil
}
