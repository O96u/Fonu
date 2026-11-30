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
 Path string `json:"path"`
 RuleID int `json:"rule_id"`
}
var wafPathPattern=regexp.MustCompile(`^/[A-Za-z0-9_./-]{0,255}$`)
func ValidateWAFMode(mode string,inherit bool)error{
 switch mode{case "off","detect","block":return nil;case "", "inherit":if inherit{return nil}}
 return fmt.Errorf("无效的 WAF 防护模式")
}
func ValidateWAFExceptions(exceptions []WAFException)error{
 if len(exceptions)>16{return fmt.Errorf("每个服务最多配置 16 条 WAF 规则例外")}
 seen:=map[WAFException]bool{}
 for _,e:=range exceptions{
  if !wafPathPattern.MatchString(e.Path)||strings.Contains(e.Path,"//")||path.Clean(e.Path)!=strings.TrimSuffix(e.Path,"/")&&e.Path!="/"{
   return fmt.Errorf("WAF 例外必须是无查询参数、无编码的精确路径")
  }
  if e.RuleID<911000||e.RuleID>944999{return fmt.Errorf("仅允许排除 CRS 911000–944999 检测规则")}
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
