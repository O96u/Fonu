package nativegateway
import("fmt";"strings";"github.com/fonu/fonu/internal/proxy")
// Fixed in-process adapters only. Future official plugins must be pinned and registered.
type profilePlugin func(proxy.WAFProfile)(string,error)
var profilePlugins=[]profilePlugin{httpPolicyPlugin}
func profilePluginDirectives(p proxy.WAFProfile)(string,error){
 var out strings.Builder
 for _,plugin:=range profilePlugins{directives,err:=plugin(p);if err!=nil{return "",err};out.WriteString(directives)}
 return out.String(),nil
}
func httpPolicyPlugin(p proxy.WAFProfile)(string,error){
 if err:=p.HTTPPolicy.Validate();err!=nil{return "",err}
 policy:=p.EffectiveHTTPPolicy()
 var actions []string
 appendList:=func(name string,values []string){if len(values)>0{actions=append(actions,fmt.Sprintf("setvar:'tx.plugin_%s_19998=|%s|'",name,strings.Join(values,"| |")))}}
 appendList("allowed_methods",policy.Methods)
 appendList("allowed_request_content_type",policy.ContentTypes)
 if len(policy.Headers)>0{headers,err:=restrictedHeadersWithout(policy.Headers);if err!=nil{return "",err};actions=append(actions,fmt.Sprintf("setvar:'tx.restricted_headers_basic=%s'",headers))}
 if len(actions)==0{return "",nil}
 return fmt.Sprintf("SecAction \"id:19998,phase:1,pass,nolog,%s\"\n",strings.Join(actions,",")),nil
}
