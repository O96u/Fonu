package api

import (
	"net"
	"net/http"
	"strings"
)

const desktopPrefix = "/app/fonu"

// The listener, never a client-controlled header, selects gateway handling.
func viaDesktop(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.UnixAddr)
	return ok && addr.Net == "unix"
}

func cookieName(r *http.Request, name string) string {
	if viaDesktop(r) {
		return name + "_desktop"
	}
	return name
}

func cookiePath(r *http.Request, path string) string {
	if viaDesktop(r) {
		return desktopPrefix + path
	}
	return path
}

func desktopHTTPS(r *http.Request) bool {
	return viaDesktop(r) && r.Header.Get("X-Forwarded-Proto") == "https"
}

// DesktopGateway shares the normal authentication, access policy, rate limits
// and API handlers. NAS identity never substitutes for a Fonu session.
func DesktopGateway(next http.Handler) http.Handler {
	mounted := http.StripPrefix(desktopPrefix, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !viaDesktop(r) {
			next.ServeHTTP(w, r)
			return
		}
		if strings.TrimSpace(r.Header.Get("X-Trim-Userid")) == "" {
			http.Error(w, "请先登录飞牛桌面，再重新打开 Fonu。", http.StatusForbidden)
			return
		}
		if r.URL.Path == desktopPrefix {
			http.Redirect(w, r, desktopPrefix+"/", http.StatusTemporaryRedirect)
			return
		}
		if !strings.HasPrefix(r.URL.Path, desktopPrefix+"/") {
			http.NotFound(w, r)
			return
		}

		// Use the last hop appended by the local gateway. A missing or
		// malformed peer must never become loopback under LAN-only policy.
		r.RemoteAddr = "unknown"
		chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		peer := strings.TrimSpace(chain[len(chain)-1])
		if len(r.Header.Values("X-Forwarded-For")) == 0 {
			peer = r.Header.Get("X-Real-IP")
		}
		if ip, err := adminIP(peer); err == nil {
			r.RemoteAddr = net.JoinHostPort(ip.String(), "0")
		}
		mounted.ServeHTTP(w, r)
	})
}
