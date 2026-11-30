package nativegateway

import "net/netip"

// ipAccessPolicy holds the compiled network policy for a single service.
// It is evaluated independently of WAF, including when WAF is disabled.
type ipAccessPolicy struct {
	globalDeny, deny, globalAllow, allow, private, china prefixes
	regionOnly, allowlistOnly bool
}

func (p ipAccessPolicy) permits(ip netip.Addr) bool {
	// Deny lists always take precedence over any allow or region exception.
	if !ip.IsValid() || p.globalDeny.contains(ip) || p.deny.contains(ip) {
		return false
	}
	// Preserve existing China-only behavior, including fail-closed when
	// the region dataset is unavailable and the client is not private.
	if p.regionOnly && !p.private.contains(ip) {
		if len(p.china) == 0 || (!p.china.contains(ip) && !p.globalAllow.contains(ip) && !p.allow.contains(ip)) {
			return false
		}
	}
	return !p.allowlistOnly || p.allow.contains(ip)
}
