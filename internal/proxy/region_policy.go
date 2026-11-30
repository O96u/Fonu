package proxy

import (
 "encoding/json"
 "fmt"
 "strings"
 _ "embed"
)

type RegionMatch struct { Province string `json:"province"`; City string `json:"city,omitempty"` }
type RegionPolicy struct { Mode string `json:"mode"`; Regions []RegionMatch `json:"regions,omitempty"` }

var mainlandProvinces=map[string]bool{"北京":true,"天津":true,"河北":true,"山西":true,"内蒙古":true,"辽宁":true,"吉林":true,"黑龙江":true,"上海":true,"江苏":true,"浙江":true,"安徽":true,"福建":true,"江西":true,"山东":true,"河南":true,"湖北":true,"湖南":true,"广东":true,"广西":true,"海南":true,"重庆":true,"四川":true,"贵州":true,"云南":true,"西藏":true,"陕西":true,"甘肃":true,"青海":true,"宁夏":true,"新疆":true}
func ValidateRegionPolicy(p RegionPolicy,inherit bool)error{
 switch p.Mode{
 case "", "off","china": if len(p.Regions)!=0{return fmt.Errorf("当前地域模式不应包含地区")};return nil
 case "inherit":if inherit&&len(p.Regions)==0{return nil};return fmt.Errorf("无效的地域继承策略")
 case "allow","deny":
 default:return fmt.Errorf("无效的地域访问模式")
 }
 if len(p.Regions)==0||len(p.Regions)>64{return fmt.Errorf("请选择 1–64 个省市地区")}
 seen:=map[RegionMatch]bool{}
 for _,r:=range p.Regions{
  if !mainlandProvinces[r.Province]||!validRegionCity(r.Province,r.City)||seen[r]{return fmt.Errorf("省市配置无效或重复")}
  seen[r]=true
 }
 return nil
}
//go:embed mainland_cities.json
var mainlandCityJSON []byte
var mainlandCities=func()map[string][]string{var result map[string][]string;if err:=json.Unmarshal(mainlandCityJSON,&result);err!=nil{panic(err)};return result}()
func validRegionCity(province,city string)bool{
 if city==""{return true}
 for _,known:=range mainlandCities[province]{if normalizedCity(known)==normalizedCity(city){return true}}
 return false
}
func ParseGlobalRegionPolicy(raw string)(RegionPolicy,error){
 if strings.TrimSpace(raw)==""{return RegionPolicy{Mode:"off"},nil}
 var p RegionPolicy
 if err:=json.Unmarshal([]byte(raw),&p);err!=nil{return p,fmt.Errorf("地域策略格式无效: %w",err)}
 return p,ValidateRegionPolicy(p,false)
}
func ResolveRegionPolicy(service *RegionPolicy,global RegionPolicy)RegionPolicy{
 if service==nil||service.Mode==""||service.Mode=="inherit"{return global}
 return *service
}
func normalizedCity(s string)string{return strings.TrimSuffix(strings.TrimSpace(s),"市")}
func(p RegionPolicy) Permits(province,city string)bool{
 if !mainlandProvinces[province]{return false}
 matched:=false
 for _,r:=range p.Regions{
  if r.Province!=province{continue}
  if r.City==""{matched=true;continue}
  // Unknown city must not bypass city-level exclusion.
  if city==""||!validRegionCity(province,city){if p.Mode=="deny"{return false};continue}
  if normalizedCity(r.City)==normalizedCity(city){matched=true}
 }
 if p.Mode=="allow"{return matched}
 if p.Mode=="deny"{return !matched}
 return true
}
