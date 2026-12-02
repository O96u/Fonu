package nativegateway

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"sort"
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
}

// RuleCatalog reads the exact version-pinned embedded filesystem.
// Setup, evaluation, and inactive response files cannot be disabled.
func RuleCatalog() ([]RuleFile,error) {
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
		out=append(out,RuleFile{Name:name,Group:group,Size:info.Size(),Locked:!active||group<911||group>944,Active:active})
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
	if p.Paranoia!=1||p.InboundThreshold!=5{
		fmt.Fprintf(&b,"SecAction \"id:19999,phase:1,pass,nolog,setvar:'tx.blocking_paranoia_level=%d',setvar:'tx.detection_paranoia_level=%d',setvar:'tx.inbound_anomaly_score_threshold=%d'\"\n",p.Paranoia,p.Paranoia,p.InboundThreshold)
	}
	// CRS 4.31 requires pipe-delimited HTTP methods; preserve the existing
	// compatibility policy without accepting partial method names.
	if p.WebDAV{
		b.WriteString("SecAction \"id:19998,phase:1,pass,nolog,setvar:'tx.allowed_methods=|GET| |HEAD| |POST| |OPTIONS| |PUT| |DELETE| |PATCH| |PROPFIND| |PROPPATCH| |MKCOL| |MOVE| |COPY| |LOCK| |UNLOCK| |REPORT| |SEARCH|',setvar:'tx.allowed_request_content_type=|application/x-www-form-urlencoded| |multipart/form-data| |text/xml| |application/xml| |application/soap+xml| |application/json| |application/octet-stream| |text/plain|',setvar:'tx.restricted_headers_basic=/content-encoding/ /proxy/ /x-http-method-override/ /x-http-method/ /x-method-override/ /x-middleware-subrequest/ /expect/'\"\n")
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
