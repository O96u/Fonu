package nativegateway

import (
	"net"
	"net/http"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/proxy"
)
const maxTrackedWAFIPs = 1024
type WAFBan struct {
	ServiceID int64 `json:"service_id"`
	IP string `json:"ip"`
	Until time.Time `json:"until"`
}
type wafBanEntry struct {
	Start time.Time
	Count int
	Until time.Time
}
type wafBanState struct {
	mu sync.Mutex
 policyKey string
	hits int
	window,duration time.Duration
	entries map[netip.Addr]wafBanEntry
 whitelist whitelistPolicy
}
func newWAFBanState(p proxy.WAFProfile)*wafBanState{
	return &wafBanState{hits:p.BanHits,window:time.Duration(p.BanWindowSeconds)*time.Second,duration:time.Duration(p.BanDurationSeconds)*time.Second,entries:map[netip.Addr]wafBanEntry{}}
}
func(b *wafBanState)samePolicy(p proxy.WAFProfile)bool{
	return b.hits==p.BanHits&&b.window==time.Duration(p.BanWindowSeconds)*time.Second&&b.duration==time.Duration(p.BanDurationSeconds)*time.Second
}
func banIP(r *http.Request)netip.Addr{
	peer,_,err:=net.SplitHostPort(r.RemoteAddr);if err!=nil{return netip.Addr{}}
	ip,err:=netip.ParseAddr(peer);if err!=nil||ip.Zone()!=""{return netip.Addr{}}
	ip=ip.Unmap()
	if !ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast()||netip.MustParsePrefix("100.64.0.0/10").Contains(ip){return netip.Addr{}}
	return ip
}
func(b *wafBanState)prune(now time.Time){
	for ip,e:=range b.entries{
		if !e.Until.After(now)&&(!e.Until.IsZero()||!e.Start.Add(b.window).After(now)){delete(b.entries,ip)}
	}
}
func(b *wafBanState)record(r *http.Request,now time.Time)bool{
	ip:=banIP(r);if !ip.IsValid(){return false}
	b.mu.Lock();defer b.mu.Unlock()
 // Old in-flight transactions must not recreate a newly exempted ban.
 if b.whitelist.exemptsBan(ip){return false}
	e,ok:=b.entries[ip]
	if e.Until.After(now){return false}
	if !ok&&len(b.entries)>=maxTrackedWAFIPs{b.prune(now);if len(b.entries)>=maxTrackedWAFIPs{return false}}
	if !e.Start.Add(b.window).After(now)||!e.Until.IsZero(){e=wafBanEntry{Start:now}}
	e.Count++
	if e.Count>=b.hits{e.Until=now.Add(b.duration)}
	b.entries[ip]=e
 return e.Until.After(now)
}
func(b *wafBanState)blocked(ip netip.Addr,now time.Time)bool{
	if !ip.IsValid(){return false}
	b.mu.Lock();defer b.mu.Unlock()
	return b.entries[ip].Until.After(now)
}
func(b *wafBanState)wrap(next http.Handler)http.Handler{
	return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if requestWhitelistMode(r)!=""{b.release(banIP(r));next.ServeHTTP(w,r);return}
		if b.blocked(banIP(r),time.Now()){writeGatewayError(w,r,http.StatusForbidden,"temporarily blocked");return}
		next.ServeHTTP(w,r)
	})
}
func(b *wafBanState)release(ip netip.Addr){
	b.mu.Lock();defer b.mu.Unlock();delete(b.entries,ip.Unmap())
}
func(b *wafBanState)list(id int64,now time.Time)[]WAFBan{
	b.mu.Lock();defer b.mu.Unlock();b.prune(now)
	out:=[]WAFBan{}
	for ip,e:=range b.entries{if e.Until.After(now){out=append(out,WAFBan{ServiceID:id,IP:ip.String(),Until:e.Until})}}
	return out
}
func(m *ListenerManager)WAFBans()[]WAFBan{
	out:=[]WAFBan{}
	if active:=m.active.Load();active!=nil{
		now:=time.Now()
		for id,b:=range active.bans{for _,ban:=range b.list(id,now){ip,_:=netip.ParseAddr(ban.IP);if !active.whitelistPolicies[id].exemptsBan(ip){out=append(out,ban)}}}
	}
	sort.Slice(out,func(i,j int)bool{if out[i].ServiceID!=out[j].ServiceID{return out[i].ServiceID<out[j].ServiceID};return out[i].IP<out[j].IP})
	return out
}
func(m *ListenerManager)ReleaseWAFBan(id int64,ip netip.Addr){
	if active:=m.active.Load();active!=nil{if b:=active.bans[id];b!=nil{b.release(ip)}}
}

func(b *wafBanState)clearWhitelist(p whitelistPolicy){
 b.mu.Lock();defer b.mu.Unlock()
 b.whitelist=p
 for ip:=range b.entries{if p.exemptsBan(ip){delete(b.entries,ip)}}
}

// Count attack-signature CRS interruptions only, never protocol policy or outbound leakage.
func shouldCountWAFBan(d Decision,detectOnly ...int)bool{
 if d.Whitelisted||d.Status!=http.StatusForbidden||(d.Reason!="inbound_threshold"&&d.Reason!="rule_interruption"){return false}
 for _,id:=range d.RuleIDs{ignored:=false;for _,v:=range detectOnly{if v==id{ignored=true;break}};if ignored{continue};switch id/1000{case 913,921,922,930,931,932,933,934,941,942,943,944:return true}}
 return false
}
