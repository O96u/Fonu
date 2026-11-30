package proxy

import (
 "encoding/json"
 "fmt"
 "strings"
 _ "embed"
)

type RegionMatch struct { Province string `json:"province"`; City string `json:"city,omitempty"`; District string `json:"district,omitempty"`; ISP string `json:"isp,omitempty"` }
type RegionPolicy struct { Mode string `json:"mode"`; Regions []RegionMatch `json:"regions,omitempty"` }

var mainlandProvinces=map[string]bool{"北京":true,"天津":true,"河北":true,"山西":true,"内蒙古":true,"辽宁":true,"吉林":true,"黑龙江":true,"上海":true,"江苏":true,"浙江":true,"安徽":true,"福建":true,"江西":true,"山东":true,"河南":true,"湖北":true,"湖南":true,"广东":true,"广西":true,"海南":true,"重庆":true,"四川":true,"贵州":true,"云南":true,"西藏":true,"陕西":true,"甘肃":true,"青海":true,"宁夏":true,"新疆":true}
func ValidateRegionPolicy(p RegionPolicy,inherit bool)error{
 switch p.Mode{
 case "", "off","china": if len(p.Regions)!=0{return fmt.Errorf("当前地域模式不应包含地区")};return nil
 case "inherit":if inherit&&len(p.Regions)==0{return nil};return fmt.Errorf("无效的地域继承策略")
 case "allow","deny":
 default:return fmt.Errorf("无效的地域访问模式")
 }
 if len(p.Regions)==0||len(p.Regions)>64{return fmt.Errorf("请选择 1–64 个地区")}
 seen:=map[RegionMatch]bool{}
 for _,r:=range p.Regions{
  if !mainlandProvinces[r.Province]||!validRegionCity(r.Province,r.City)||!validDistrict(r.Province,r.City,r.District)||(r.ISP!=""&&r.ISP!="电信"&&r.ISP!="联通"&&r.ISP!="移动")||seen[r]{return fmt.Errorf("行政区配置无效或重复")}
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
//go:embed mainland_districts.json
var mainlandDistrictJSON []byte
var mainlandDistricts=func()map[string]map[string][]string{var result map[string]map[string][]string;if err:=json.Unmarshal(mainlandDistrictJSON,&result);err!=nil{panic(err)};return result}()
func districtList(province,city string)[]string{
 for name,rows:=range mainlandDistricts[province]{if normalizedCity(name)==normalizedCity(city){return rows}}
 return nil
}
func districtCore(s string)string{
 s=strings.TrimSpace(s)
 for _,suffix:=range []string{"区","县","市","旗"}{if strings.HasSuffix(s,suffix){return strings.TrimSuffix(s,suffix)}}
 return s
}
// An abbreviated district is accepted only if it has one unambiguous match
// within the same city. Never infer a district from a city or a province.
func canonicalDistrict(province,city,district string)string{
 district=strings.TrimSpace(district);if district==""{return ""}
 list:=districtList(province,city)
 for _,name:=range list{if name==district{return name}}
 match:="";for _,name:=range list{if districtCore(name)==district{if match!=""{return ""};match=name}}
 return match
}
func validDistrict(province,city,district string)bool{return district==""||canonicalDistrict(province,city,district)!=""}
func ParseGlobalRegionPolicy(raw string)(RegionPolicy,error){
 if strings.TrimSpace(raw)==""{return RegionPolicy{Mode:"off"},nil}
 var p RegionPolicy
 if err:=json.Unmarshal([]byte(raw),&p);err!=nil{return p,fmt.Errorf("地域策略格式无效: %w",err)}
 return p,ValidateRegionPolicy(p,false)
}
// EffectiveRegionPolicy converts the historical boolean into an XDB rule.
// Existing finer restrictions remain in effect; the obsolete CIDR is never consulted.
func EffectiveRegionPolicy(service *RegionPolicy,global RegionPolicy,oldChinaOnly bool)RegionPolicy{
 p:=ResolveRegionPolicy(service,global)
 if oldChinaOnly&&(p.Mode==""||p.Mode=="off"){return RegionPolicy{Mode:"china"}}
 return p
}
func ResolveRegionPolicy(service *RegionPolicy,global RegionPolicy)RegionPolicy{
 if service==nil||service.Mode==""||service.Mode=="inherit"{return global}
 return *service
}
func normalizedCity(s string)string{return strings.TrimSuffix(strings.TrimSpace(s),"市")}
func(p RegionPolicy) Permits(province,city string,districts ...string)bool{
 district:="";if len(districts)>0{district=districts[0]}
 isp:="";if len(districts)>1{isp=districts[1]}
 if !mainlandProvinces[province]{return false}
 matched:=false
 for _,r:=range p.Regions{
  if r.Province!=province{continue}
  
  // Municipality districts are attached to the province-level city.
  if r.City!=""{
   if city==""||!validRegionCity(province,city){if p.Mode=="deny"{return false};continue}
   if normalizedCity(r.City)!=normalizedCity(city){continue}
  }
  if r.District!=""{
   actual:=canonicalDistrict(province,r.City,district)
   if actual==""{if p.Mode=="deny"{return false};continue}
   if actual!=canonicalDistrict(r.Province,r.City,r.District){continue}
  }
  if r.ISP!=""{
   known,match:=matchRegionISP(isp,r.ISP)
   if !known&&p.Mode=="deny"{return false}
   if !match{continue}
  }
  matched=true
 }
 if p.Mode=="allow"{return matched}
 if p.Mode=="deny"{return !matched}
 return true
}

// Mainland membership excludes Hong Kong, Macao, Taiwan and unknown provinces.
func IsMainlandProvince(province string)bool{return mainlandProvinces[province]}

func (p RegionPolicy) NeedsDistrict()bool{
 for _,r:=range p.Regions{if r.District!=""{return true}}
 return false
}

func matchRegionISP(raw,want string)(known,matched bool){
 for _,part:=range strings.FieldsFunc(raw,func(r rune)bool{return r=='/'||r=='、'||r==','||r=='，'||r==';'}){
  part=strings.TrimSpace(part)
  switch part{
  case "电信","中国电信":part="电信"
  case "联通","中国联通":part="联通"
  case "移动","中国移动","铁通","中移铁通":part="移动"
  default:continue
  }
  known=true;if part==want{matched=true}
 }
 return
}
