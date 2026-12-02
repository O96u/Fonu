package analytics

import (
	"context"
	"time"

	"github.com/fonu/fonu/internal/iplocate"
	"github.com/fonu/fonu/internal/publicip"
)

// ServerNode is where this Fonu instance sits, from its public IP.
type ServerNode struct {
	Country  string `json:"country,omitempty"`
	Province string `json:"province,omitempty"`
	City     string `json:"city,omitempty"`
	Label    string `json:"label,omitempty"`
}

type publicIPLookup interface {
 DetectPublicIP(context.Context)(string,string,error)
}
type regionLookup interface {
 ParseRegion(ip string) iplocate.Region
}
// ServerGeoCache resolves regions using the shared public IP probe and the
// installed XDB. No separate IP cache or fallback to DNS history is needed.
type ServerGeoCache struct {
 ips publicIPLookup
 regions regionLookup
}
func NewServerGeo(ips publicIPLookup,regions regionLookup)*ServerGeoCache{
 return &ServerGeoCache{ips:ips,regions:regions}
}
func(c *ServerGeoCache)Warm(){
 if c==nil{return}
 go func(){ctx,cancel:=context.WithTimeout(context.Background(),2*time.Second);defer cancel();c.Resolve(ctx)}()
}
func(c *ServerGeoCache)Resolve(ctx context.Context)ServerNode{
 if c==nil||c.ips==nil{return ServerNode{}}
 pctx,cancel:=context.WithTimeout(ctx,1500*time.Millisecond);defer cancel()
 v4,v6,_:=c.ips.DetectPublicIP(pctx)
 return c.regionForIP(pickPublicIP(v4,v6))
}
func(c *ServerGeoCache)regionForIP(ip string)ServerNode{
	if ip == "" || c.regions == nil {
		return ServerNode{}
	}
	region := c.regions.ParseRegion(ip)
	if region.Country == "" && region.Province == "" && region.Label == "" {
		return ServerNode{}
	}
	return ServerNode{
		Country:  region.Country,
		Province: region.Province,
		City:     region.City,
		Label:    region.Label,
	}
}

func pickPublicIP(v4, v6 string) string {
	if publicip.IsPublicIPv4(v4) {
		return v4
	}
	if publicip.IsPublicIPv6(v6) {
		return v6
	}
	return ""
}
