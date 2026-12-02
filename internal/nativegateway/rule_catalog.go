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
}

// RuleCatalog reads the exact version-pinned embedded filesystem.
// Setup, evaluation, and inactive response files cannot be disabled.
var catalogOnce sync.Once
var cachedCatalog []RuleFile
var catalogErr error
func RuleCatalog() ([]RuleFile,error) {
 catalogOnce.Do(func(){cachedCatalog,catalogErr=readRuleCatalog()})
 out:=append([]RuleFile(nil),cachedCatalog...)
 for i:=range out{out[i].RuleIDs=append([]int(nil),out[i].RuleIDs...)}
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
  ids:=map[int]bool{}
  for _,line:=range strings.Split(string(data),"\n"){
   if strings.HasPrefix(strings.TrimSpace(line),"#"){continue}
   for _,m:=range ruleIDAction.FindAllStringSubmatch(line,-1){id,_:=strconv.Atoi(m[1]);if id/1000==group{ids[id]=true}}
  }
  var ruleIDs []int;for id:=range ids{ruleIDs=append(ruleIDs,id)};sort.Ints(ruleIDs)
		out=append(out,RuleFile{Name:name,Group:group,Size:info.Size(),Locked:!active||group<911||group>944,Active:active,RuleIDs:ruleIDs})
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
func validateCatalogExceptions(exceptions []proxy.WAFException) error {
 if err:=proxy.ValidateWAFExceptions(exceptions);err!=nil{return err};if len(exceptions)==0{return nil}
 catalog,err:=RuleCatalog();if err!=nil{return err};allowed:=map[int]bool{}
 for _,f:=range catalog{if !f.Locked{for _,id:=range f.RuleIDs{allowed[id]=true}}}
 for _,e:=range exceptions{if !allowed[e.RuleID]{return fmt.Errorf("CRS %s 中不存在可排除规则 %d",CRSVersion,e.RuleID)}}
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
 // Use the CRS 4.31 plugin list contract for additions. Restricted headers
 // need removals, not additions: derive the list from the embedded default
 // and remove only the three previously supported compatibility headers.
 if p.WebDAV{
  headers,err:=compatibilityRestrictedHeaders();if err!=nil{return "",err}
  fmt.Fprintf(&b,"SecAction \"id:19998,phase:1,pass,nolog,setvar:'tx.plugin_allowed_methods_19998=|PUT| |DELETE| |PATCH| |PROPFIND| |PROPPATCH| |MKCOL| |MOVE| |COPY| |LOCK| |UNLOCK| |REPORT| |SEARCH|',setvar:'tx.plugin_allowed_request_content_type_19998=|application/octet-stream| |text/plain|',setvar:'tx.restricted_headers_basic=%s'\"\n",headers)
 }
	// CRS post-configuration references detection IDs (e.g. target updates).
	// Load the complete bundle first, then remove disabled rule ranges so
	// those references can compile. Keep the mandatory control files intact.
	b.WriteString("Include @owasp_crs/*.conf\n")
	for _,f:=range catalog{
		if disabled[f.Name]{fmt.Fprintf(&b,"SecRuleRemoveById %d-%d\n",f.Group*1000,f.Group*1000+999)}
	}
	custom,err:=customProfileDirectives(p,catalog,false);if err!=nil{return "",err}
	b.WriteString(custom)
	return b.String(),nil
}

var restrictedHeaderName=regexp.MustCompile(`^/[a-z0-9-]+/$`)
var restrictedHeaderDefault=regexp.MustCompile(`setvar:'tx\.restricted_headers_basic=([^'%]+)'`)
func compatibilityRestrictedHeaders()(string,error){
 data,err:=fs.ReadFile(crs.FS,"@owasp_crs/REQUEST-901-INITIALIZATION.conf");if err!=nil{return "",err}
 m:=restrictedHeaderDefault.FindStringSubmatch(string(data));if len(m)!=2{return "",fmt.Errorf("CRS restricted headers default unavailable")}
 var out []string
 for _,header:=range strings.Fields(m[1]){
  switch header{case "/lock-token/","/content-range/","/if/":continue}
  if !restrictedHeaderName.MatchString(header){return "",fmt.Errorf("unexpected CRS header policy format")}
  out=append(out,header)
 }
 if len(out)==0{return "",fmt.Errorf("CRS restricted headers default empty")}
 return strings.Join(out," "),nil
}
