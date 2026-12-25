package proxy

import (
 "fmt"
 "path"
 "regexp"
 "strings"
)

// Only individual detection rules can be excluded, never CRS setup,
// anomaly evaluation, blocking or engine controls.
type WAFException struct {
 Exact bool `json:"exact,omitempty"` // Field drafts cannot silently become legacy broad exceptions.
 Path string `json:"path"`
 Method string `json:"method,omitempty"` // Empty preserves legacy all-method scope.
 RuleID int `json:"rule_id"`
 Variable string `json:"variable,omitempty"` // Empty preserves whole-rule exclusion.
 Field string `json:"field,omitempty"`
}
var wafTargetField=regexp.MustCompile(`^[A-Za-z0-9_.$-]{1,64}$`)
var wafPathPattern=regexp.MustCompile(`^/[A-Za-z0-9_./-]{0,255}$`)
func ValidateWAFMode(mode string,inherit bool)error{
 switch mode{case "off","detect","block":return nil;case "", "inherit":if inherit{return nil}}
 return fmt.Errorf("无效的 WAF 防护模式")
}
func ValidateWAFExceptions(exceptions []WAFException)error{
 if len(exceptions)>16{return fmt.Errorf("每个服务最多配置 16 条 WAF 规则例外")}
 seen:=map[WAFException]bool{}
 for _,e:=range exceptions{
  literal:=e.Path
  // A terminal /** is reserved for score-only media routes. Older
  // releases reject this syntax instead of widening it to an exclusion.
  if prefix,ok:=strings.CutSuffix(e.Path,"/**");ok{
   if e.RuleID!=930130||e.Method!="GET"||e.Variable!="REQUEST_FILENAME"||e.Field!=""||e.Exact||!strings.Contains(prefix,"/api/")||strings.Count(prefix,"/")<3||strings.HasSuffix(prefix,"/")||strings.Contains(prefix,"/.")||!CanonicalAccessPath(prefix)||len(e.Path)>256{
    return fmt.Errorf("路径仅检测限 GET 930130 REQUEST_FILENAME，需至少三级且包含 /api/ 的业务路径，末尾为 /**")
   }
   literal=prefix
  }
  if !wafPathPattern.MatchString(literal)||strings.Contains(literal,"//")||path.Clean(literal)!=strings.TrimSuffix(literal,"/")&&literal!="/"{
   return fmt.Errorf("WAF 例外必须是无查询参数、无编码的精确路径")
  }
  if e.Exact&&(e.Method==""||e.Variable==""||e.Field==""){return fmt.Errorf("精确例外必须指定请求方法、变量和字段")}
  switch e.Method{case "","GET","HEAD","POST","PUT","PATCH","DELETE","OPTIONS","PROPFIND","PROPPATCH","MKCOL","COPY","MOVE","LOCK","UNLOCK":default:return fmt.Errorf("WAF 例外请求方法无效")}
  if e.RuleID<911000||e.RuleID>944999{return fmt.Errorf("仅允许排除 CRS 911000–944999 检测规则")}
  switch e.Variable{
  case "":if e.Field!=""{return fmt.Errorf("字段级例外必须指定变量")}
  case "ARGS","ARGS_GET","ARGS_POST","REQUEST_COOKIES","REQUEST_HEADERS":if e.Field!=""&&!wafTargetField.MatchString(e.Field){return fmt.Errorf("字段名必须为 1–64 个安全字符，禁止正则和通配符")}
  case "ARGS_NAMES","REQUEST_COOKIES_NAMES","REQUEST_HEADERS_NAMES","REQUEST_BODY","REQUEST_URI","REQUEST_FILENAME","REQUEST_METHOD":if e.Field!=""{return fmt.Errorf("该变量不支持字段级例外")}
  default:return fmt.Errorf("不支持该例外变量")
  }
  if seen[e]{return fmt.Errorf("WAF 规则例外重复")};seen[e]=true
 }
 return nil
}
func EffectiveWAFMode(mode,global string)string{
 if mode==""||mode=="inherit"{if global==""{return "off"};return global}
 return mode
}

 // ValidateWAFLargeBodyPaths limits exceptions to literal upload paths.
func ValidateWAFLargeBodyPaths(paths []string)error{
 if len(paths)>16{return fmt.Errorf("每服务最多 16 条大文件上传路径")}
 seen:=map[string]bool{}
 for _,p:=range paths{
  if p=="/"||!wafPathPattern.MatchString(p)||strings.Contains(p,"//")||path.Clean(p)!=strings.TrimSuffix(p,"/")||seen[p]{return fmt.Errorf("大文件上传路径必须是唯一、非根目录的精确路径")}
  seen[p]=true
 }
 return nil
}
