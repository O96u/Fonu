package proxy
import("fmt";"regexp";"sort")
type WAFHTTPPolicy struct {
 Methods []string `json:"methods,omitempty"`
 ContentTypes []string `json:"content_types,omitempty"`
 Headers []string `json:"headers,omitempty"`
}
var wafHTTPMethod=regexp.MustCompile(`^[A-Z][A-Z0-9-]{0,31}$`)
var wafHTTPMedia=regexp.MustCompile(`^[a-z0-9][a-z0-9.+_-]{0,63}/[a-z0-9][a-z0-9.+_-]{0,63}$`)
func(p *WAFHTTPPolicy)Validate()error{
 if p==nil{return nil}
 if len(p.Methods)>44||len(p.ContentTypes)>34||len(p.Headers)>3{return fmt.Errorf("HTTP 策略条目数量超限")}
 for _,v:=range p.Methods{if !wafHTTPMethod.MatchString(v){return fmt.Errorf("HTTP 方法无效：%s",v)}}
 for _,v:=range p.ContentTypes{if !wafHTTPMedia.MatchString(v){return fmt.Errorf("HTTP 内容类型无效：%s",v)}}
 for _,v:=range p.Headers{switch v{case "lock-token","content-range","if":default:return fmt.Errorf("该受限请求头不能在此放宽：%s",v)}}
 return nil
}
func mergePolicyValues(a,b []string)[]string{
 set:=map[string]bool{};for _,v:=range a{set[v]=true};for _,v:=range b{set[v]=true}
 if len(set)==0{return nil};out:=make([]string,0,len(set));for v:=range set{out=append(out,v)};sort.Strings(out);return out
}
func(p WAFProfile)EffectiveHTTPPolicy()WAFHTTPPolicy{
 var out WAFHTTPPolicy
 if p.WebDAV{out=WAFHTTPPolicy{Methods:[]string{"PUT","DELETE","PATCH","PROPFIND","PROPPATCH","MKCOL","MOVE","COPY","LOCK","UNLOCK","REPORT","SEARCH"},ContentTypes:[]string{"application/octet-stream","text/plain"},Headers:[]string{"lock-token","content-range","if"}}}
 var extra WAFHTTPPolicy;if p.HTTPPolicy!=nil{extra=*p.HTTPPolicy}
 out.Methods=mergePolicyValues(out.Methods,extra.Methods);out.ContentTypes=mergePolicyValues(out.ContentTypes,extra.ContentTypes);out.Headers=mergePolicyValues(out.Headers,extra.Headers)
 return out
}

// NormalizeHTTPPolicies preserves every legacy WebDAV allowance while new
// configuration uses one structured HTTP policy.
func(s *WAFProfiles) NormalizeHTTPPolicies(){
 for i:=range s.Profiles{
  p:=&s.Profiles[i];effective:=p.EffectiveHTTPPolicy();p.WebDAV=false;p.HTTPPolicy=nil
  if len(effective.Methods)+len(effective.ContentTypes)+len(effective.Headers)>0{p.HTTPPolicy=&effective}
 }
}
