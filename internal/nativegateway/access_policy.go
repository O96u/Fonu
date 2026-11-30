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
 lookup func(string)(string,string,string)
}
func (p ipAccessPolicy) permits(ip netip.Addr) bool {
 if !ip.IsValid() || p.globalDeny.contains(ip) || p.deny.contains(ip) { return false }
 // Exemptions bypass geography only, never a service's explicit allowlist mode.
 exempt:=p.private.contains(ip)||p.globalAllow.contains(ip)||p.allow.contains(ip)
 if !exempt {
  fine:=p.region.Mode=="allow"||p.region.Mode=="deny"
  if p.regionOnly||p.region.Mode=="china"||fine {
   if !p.china.contains(ip){return false}
  }
  if fine {
   if p.lookup==nil{return false}
   country,province,city:=p.lookup(ip.String())
   if country!="中国"||province==""{return false}
   if !p.region.Permits(province,city){return false}
  }
 }
 return !p.allowlistOnly || p.allow.contains(ip)
}
