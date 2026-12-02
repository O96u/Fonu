package analytics
import("context";"errors";"testing";"github.com/fonu/fonu/internal/iplocate")
type stubIPs struct{v4,v6 string;err error}
func(s stubIPs)DetectPublicIP(context.Context)(string,string,error){return s.v4,s.v6,s.err}
type stubRegions struct{region iplocate.Region}
func(s stubRegions)ParseRegion(string)iplocate.Region{return s.region}
func TestServerGeoUsesSharedProbe(t *testing.T){
 regions:=stubRegions{iplocate.Region{Country:"中国",Province:"四川",City:"成都"}}
 c:=NewServerGeo(stubIPs{v4:"1.2.3.4"},regions)
 if node:=c.Resolve(context.Background());node.City!="成都"{t.Fatalf("got %+v",node)}
 c.ips=stubIPs{err:errors.New("probe failed")}
 if node:=c.Resolve(context.Background());node!=(ServerNode{}){t.Fatalf("stale region %+v",node)}
 c.ips=stubIPs{v6:"2606:4700::1111",err:errors.New("IPv4 unavailable")}
 if node:=c.Resolve(context.Background());node.City!="成都"{t.Fatalf("partial probe %+v",node)}
}
