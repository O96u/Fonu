package service
import (
	"net/netip"
	"github.com/fonu/fonu/internal/nativegateway"
)
func(s *ProxyService)WAFBans()[]nativegateway.WAFBan{
	if s.live==nil{return []nativegateway.WAFBan{}}
	return s.live.WAFBans()
}
func(s *ProxyService)ReleaseWAFBan(id int64,ip netip.Addr){
	s.applyMu.Lock();defer s.applyMu.Unlock()
	if s.live!=nil{s.live.ReleaseWAFBan(id,ip)}
}
