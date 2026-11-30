package nativegateway
import("testing";"net/netip";"github.com/fonu/fonu/internal/proxy")
func TestRegionAccessPolicy(t *testing.T){
 parse:=func(s ...string)prefixes{p,err:=parsePrefixes(s);if err!=nil{t.Fatal(err)};return p}
 p:=ipAccessPolicy{china:parse("203.0.113.0/24","2001:db8::/32"),private:parse("192.168.0.0/16"),globalAllow:parse("198.51.100.1/32"),globalDeny:parse("192.168.1.2/32"),region:proxy.RegionPolicy{Mode:"allow",Regions:[]proxy.RegionMatch{{Province:"浙江",City:"杭州"}}},lookup:func(ip string)(string,string,string,string){switch ip{case "203.0.113.1","2001:db8::1":return "中国","浙江","杭州市","西湖区";case "203.0.113.2":return "中国","浙江","宁波","";default:return "","","",""}}}
 for _,tc:=range []struct{ip string;allow bool}{{"203.0.113.1",true},{"2001:db8::1",true},{"203.0.113.2",false},{"203.0.113.3",false},{"198.51.100.2",false},{"198.51.100.1",true},{"192.168.1.1",true},{"192.168.1.2",false}}{if got:=p.permits(netip.MustParseAddr(tc.ip));got!=tc.allow{t.Fatalf("%s got %v",tc.ip,got)}}
 p.region=proxy.RegionPolicy{Mode:"off"};if !p.permits(netip.MustParseAddr("198.51.100.2")){t.Fatal("off must preserve legacy behavior")}
 p.regionOnly=true;if p.permits(netip.MustParseAddr("198.51.100.2")){t.Fatal("legacy mainland restriction lost")}
}
