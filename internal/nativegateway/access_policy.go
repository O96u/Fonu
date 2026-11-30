package nativegateway

import (
 "net/netip"
 "github.com/fonu/fonu/internal/proxy"
)

// IP policy is independent of WAF. Global and service deny lists always win.
type ipAccessPolicy struct {
 globalDeny, deny, globalAllow, allow, private, china prefixes
 regionOnly, allowlistOnly bool
 region proxy.RegionPolicy
 lookup func(string)(string,string,string,string)
 compiled prefixes
 compiledRegion bool
}
func (p ipAccessPolicy) permits(ip netip.Addr) bool { return p.rejection(ip)=="" }
func (p ipAccessPolicy) rejection(ip netip.Addr) string {
 if !ip.IsValid() {return "invalid_ip"}
 if p.globalDeny.contains(ip)||p.deny.contains(ip){return "ip_blacklist"}
 // Exemptions bypass geography only, never a service's explicit allowlist mode.
 exempt:=p.private.contains(ip)||p.globalAllow.contains(ip)||p.allow.contains(ip)
 if !exempt {
  fine:=p.region.Mode=="allow"||p.region.Mode=="deny"
  if p.regionOnly||p.region.Mode=="china_legacy"||(!p.compiledRegion&&(p.region.Mode=="china"||fine)) {
   if !p.china.contains(ip){return "china_only"}
  }
  if p.compiledRegion&&(p.region.Mode=="china"||fine) {
   if !p.compiled.contains(ip){return "region_policy"}
  }else if fine {
   if p.lookup==nil{return "region_unknown"}
   country,province,city,district:=p.lookup(ip.String())
   if country!="中国"||province==""{return "region_unknown"}
   if !p.region.Permits(province,city,district){return "region_policy"}
  }
 }
 if p.allowlistOnly&&!p.allow.contains(ip){return "ip_whitelist"}
 return ""
}
