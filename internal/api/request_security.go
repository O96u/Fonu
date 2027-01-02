package api

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	authRequestBodyLimit = 16 << 10
	authConcurrentLimit  = 4
	authWindowDuration   = time.Minute
	authMaxTrackedIPs    = 4096
	authMaxAttempts      = 10
)

type loginWindow struct {
	count int
	until time.Time
}

const (
	pageCookie = "fonu_page"
	pageHeader = "X-Fonu-Page"
)

// Do not expose the HttpOnly cookie or accept an arbitrary echoed value.
var pageKey = []byte(rand.Text())

func pageProof(cookie string) string {
	mac := hmac.New(sha256.New, pageKey)
	mac.Write([]byte(cookie))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// The fnOS WebView may expose a different origin from the Host received
// by the backend. Prove the caller read our uncached same-origin bootstrap
// response instead of trusting a user agent or a forwarded host.
func pageContext(r *http.Request) bool {
	site, mode := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Sec-Fetch-Mode")
	return (site == "" || site == "same-origin") && (mode == "" || mode == "same-origin")
}

func issuePageProof(w http.ResponseWriter, r *http.Request) {
	if !pageContext(r) || r.Header.Get("X-Fonu-Bootstrap") != "1" {
		return
	}
	c, err := r.Cookie(cookieName(r, pageCookie))
	if err != nil || len(c.Value) < 26 || len(c.Value) > 64 {
		c = &http.Cookie{Name: cookieName(r, pageCookie), Value: rand.Text(), Path: cookiePath(r, "/api/"),
			HttpOnly: true, SameSite: http.SameSiteStrictMode,
			Secure: r.TLS != nil || desktopHTTPS(r) || os.Getenv("FONU_SECURE_COOKIE") == "true"}
		http.SetCookie(w, c)
	}
	w.Header().Set(pageHeader, pageProof(c.Value))
}

func validPageProof(r *http.Request) bool {
	if !pageContext(r) || len(r.Header.Values(pageHeader)) != 1 {
		return false
	}
	c, err := r.Cookie(cookieName(r, pageCookie))
	return err == nil && len(c.Value) >= 26 && len(c.Value) <= 64 &&
		subtle.ConstantTimeCompare([]byte(pageProof(c.Value)), []byte(r.Header.Get(pageHeader))) == 1
}

func allowedWriteOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 {
		return false
	}
	if origins[0] == "null" {
		return validPageProof(r)
	}
	u, err := url.Parse(origins[0])
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return false
	}
	return strings.EqualFold(u.Host, r.Host) || validPageProof(r)
}

func protectRequests(next http.Handler) http.Handler {
	var mu sync.Mutex
	attempts := make(map[string]loginWindow)
	var nextSweep time.Time
	authSlots := make(chan struct{}, authConcurrentLimit)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == http.MethodGet && r.URL.Path == "/api/auth/status" {
				issuePageProof(w, r)
			}
			if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
				if !allowedWriteOrigin(r) || (viaDesktop(r) && !validPageProof(r)) {
					if pageContext(r) {
						w.Header().Set("X-Fonu-Refresh", "1")
					}
					writeError(r, w, http.StatusForbidden, "不允许跨来源请求")
					return
				}
				if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
					writeError(r, w, http.StatusForbidden, "不允许跨站请求")
					return
				}
				if r.URL.Path != "/api/backup/restore" {
					r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
					if r.Body != nil && r.Body != http.NoBody {
						controller := http.NewResponseController(w)
						if controller.SetReadDeadline(time.Now().Add(60*time.Second)) == nil {
							defer controller.SetReadDeadline(time.Time{})
						}
					}
				}
			}
			if r.Method == http.MethodPost && (r.URL.Path == "/api/auth/login" || r.URL.Path == "/api/auth/setup") {
				now := time.Now()
				ip := clientIP(r)
				mu.Lock()
				if !now.Before(nextSweep) {
					for k, v := range attempts {
						if !now.Before(v.until) {
							delete(attempts, k)
						}
					}
					nextSweep = now.Add(authWindowDuration)
				}
				window, exists := attempts[ip]
				if exists && !now.Before(window.until) {
					delete(attempts, ip)
					window, exists = loginWindow{}, false
				}
				if window.count >= authMaxAttempts || (!exists && len(attempts) >= authMaxTrackedIPs) {
					mu.Unlock()
					w.Header().Set("Retry-After", "60")
					writeError(r, w, http.StatusTooManyRequests, "请求过于频繁，请稍后重试")
					return
				}
				if !exists {
					window.until = now.Add(authWindowDuration)
				}
				window.count++
				attempts[ip] = window
				mu.Unlock()

				// Bound concurrent password hashing across all source addresses.
				// Do not queue work or block unrelated management requests.
				select {
				case authSlots <- struct{}{}:
					defer func() { <-authSlots }()
				default:
					w.Header().Set("Retry-After", "1")
					writeError(r, w, http.StatusTooManyRequests, "登录请求过多，请稍后重试")
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, authRequestBodyLimit)
				// Bound slow login bodies without disrupting SSE or backup uploads.
				controller := http.NewResponseController(w)
				if err := controller.SetReadDeadline(now.Add(15 * time.Second)); err == nil {
					defer controller.SetReadDeadline(time.Time{})
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
