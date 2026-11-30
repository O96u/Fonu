package nativegateway

import (
 "net/netip"
 "testing"

 "github.com/fonu/fonu/internal/proxy"
)

func TestCompiledRegionDoesNotLookup(t *testing.T){
 p:=ipAccessPolicy{
  region:proxy.RegionPolicy{Mode:"allow"},compiledRegion:true,
  compiled:prefixes{netip.MustParsePrefix("203.0.113.0/24"):{}},
  lookup:func(string)(string,string,string,string){panic("request must not lookup XDB")},
 }
 if !p.permits(netip.MustParseAddr("203.0.113.1"))||p.permits(netip.MustParseAddr("198.51.100.1"))||p.permits(netip.MustParseAddr("2001:db8::1")){t.Fatal("compiled geography mismatch")}
 p.compiled=nil
 if p.permits(netip.MustParseAddr("203.0.113.1")){t.Fatal("missing data must deny")}
}
