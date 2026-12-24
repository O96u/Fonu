package nativegateway

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/fonu/fonu/internal/proxy"
)

var errPathAccessDenied = errors.New("path access denied")

type approvedPathKey struct{}
type approvedPath struct{ path, escaped, method string }

// Check the exact origin-form request target as parsed by net/http. Do not
// accept an absolute-form, an ambiguous escape, an HTTP tunnel, or a method
// that can operate on an additional destination outside the selected path.
func validPathRequest(r *http.Request) bool {
	if r == nil || !proxy.RequestAccessPath(r.URL) || !safePathProtocol(r) {
		return false
	}
	raw, _, _ := strings.Cut(r.RequestURI, "?")
	return raw == r.URL.EscapedPath()
}
func safePathProtocol(r *http.Request) bool {
	switch strings.ToUpper(r.Method) {
	case "CONNECT", "TRACE", "TRACK", "COPY", "MOVE":
		return false
	}
	if len(r.Trailer) > 0 || len(r.Header.Values("Trailer")) > 0 {
		return false
	}
	upgrades := r.Header.Values("Upgrade")
	if len(upgrades) == 0 {
		return true
	}
	if len(upgrades) != 1 || !strings.EqualFold(strings.TrimSpace(upgrades[0]), "websocket") || r.Method != "GET" || r.ProtoMajor != 1 || r.ProtoMinor != 1 {
		return false
	}
	for _, value := range r.Header.Values("Connection") {
		for _, token := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(token), "upgrade") {
				return true
			}
		}
	}
	return false
}

// Prevent common routing and method override conventions, including underscore
// spellings sometimes normalized by downstream HTTP servers.
func stripPathOverrideHeaders(h http.Header, forwarded bool) {
	for name := range h {
		normalized := strings.ReplaceAll(strings.ToLower(name), "_", "-")
		if forwarded && name == http.CanonicalHeaderKey(normalized) {
			switch normalized {
			case "x-forwarded-for", "x-forwarded-host", "x-forwarded-proto", "x-forwarded-port", "x-real-ip", "x-real-proto":
				continue
			}
		}
		for _, prefix := range []string{"x-original", "x-rewrite", "x-forwarded", "forwarded", "x-envoy-", "x-http-method", "x-method", "x-real-", "x-override-", "x-path-info", "x-script-name", "x-routing-", "x-route-", "x-http-path", "x-http-uri", "x-http-url", "x-request-uri", "x-request-url", "x-proxy-url", "x-reproxy-url", "x-accel-redirect", "x-sendfile", "x-url", "x-uri", "x-unencoded-url", "x-http-destination", "destination", "rewrite-uri", "front-end-https", "http2-settings"} {
			if strings.HasPrefix(normalized, prefix) {
				delete(h, name)
				break
			}
		}
	}
}

// Check again after the reverse proxy has built the outbound request, before
// it is handed to the network transport. Every WAF/whitelist branch uses this
// wrapper, and no request is forwarded without the approved path context.
type pathAccessTransport struct {
	next         http.RoundTripper
	cfg          *proxy.PathAccessConfig
	scheme, host string
}

func (t pathAccessTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	approved, ok := r.Context().Value(approvedPathKey{}).(approvedPath)
	u := r.URL
	if !ok || t.cfg == nil || !t.cfg.Enabled || t.next == nil || u == nil || u.Scheme != t.scheme || u.Host != t.host || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawFragment != "" ||
		r.Method != approved.method || u.Path != approved.path || u.EscapedPath() != approved.escaped || !t.cfg.Allows(u.Path) ||
		!proxy.RequestAccessPath(&url.URL{Path: u.Path, RawPath: u.RawPath}) || !safePathProtocol(r) {
		return nil, errPathAccessDenied
	}
	stripPathOverrideHeaders(r.Header, true)
	return t.next.RoundTrip(r)
}
func withApprovedPath(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), approvedPathKey{}, approvedPath{r.URL.Path, r.URL.EscapedPath(), r.Method}))
}

// Path policy changes are revocations, not graceful draining. When an active
// host is newly restricted, changed or removed, close its listener's existing
// connections after publication (including hijacked connections). The old
// listener can also be affected by a rule moving to another port.
func pathScopeRevoked(previous, candidate *Snapshot, key ListenerKey) bool {
	if previous == nil || candidate == nil || previous.listeners[key] == nil {
		return false
	}
	next := candidate.listeners[key]
	for host, old := range previous.listeners[key].routes {
		var current route
		var exists bool
		if next != nil {
			current, exists = next.routes[host]
		}
		oldLimited := old.pathAccess != nil && old.pathAccess.Enabled
		newLimited := exists && current.pathAccess != nil && current.pathAccess.Enabled
		if newLimited {
			if !oldLimited || old.pathAccess.RootRedirect != current.pathAccess.RootRedirect || !slices.Equal(old.pathAccess.Rules, current.pathAccess.Rules) {
				return true
			}
		} else if oldLimited && !exists {
			return true
		}
		if !exists && old.ruleID > 0 {
			for _, l := range candidate.listeners {
				for _, r := range l.routes {
					if r.ruleID == old.ruleID && r.pathAccess != nil && r.pathAccess.Enabled {
						return true
					}
				}
			}
		}
	}
	return false
}
