package api

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func desktopRequest(method, path string) *http.Request {
	r := httptest.NewRequest(method, "http://socket"+path, nil)
	r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.UnixAddr{Net: "unix", Name: "app.sock"}))
	r.Header.Set("X-Trim-Userid", "1000")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-For", "10.0.0.2, 192.168.1.20")
	return r
}

func TestDesktopMountAndAccess(t *testing.T) {
	policy := adminAccessPolicy{config: adminAccessConfig{LANOnly: true}}
	h := DesktopGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !policy.allows(r) {
			w.WriteHeader(403)
			return
		}
		w.Header().Set("Route", r.URL.RequestURI())
		w.WriteHeader(204)
	}))
	for _, tc := range []struct {
		path, uid, chain string
		want int
	}{
		{"/app/fonu", "1000", "192.168.1.1", 307},
		{"/app/fonu/api/version?q=1", "1000", "192.168.1.1", 204},
		{"/app/fonu/api/version?q=1", "", "192.168.1.1", 403},
		{"/app/fonu/api/version?q=1", "1000", "127.0.0.1, 203.0.113.10", 403},
		{"/app/fonu/api/version?q=1", "1000", "", 403},
		{"/app/fonu-other/api/version", "1000", "192.168.1.1", 404},
	} {
		r := desktopRequest("GET", tc.path)
		r.Header.Set("X-Trim-Userid", tc.uid)
		r.Header.Set("X-Forwarded-For", tc.chain)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || (tc.want == 204 && w.Header().Get("Route") != "/api/version?q=1") {
			t.Fatalf("%+v: got %d %s", tc, w.Code, w.Header().Get("Route"))
		}
	}
	r := httptest.NewRequest("GET", "/app/fonu/api/version", nil)
	r.RemoteAddr = "192.168.1.1:1234"
	r.Header.Set("X-Trim-Userid", "1000")
	r.Header.Set("X-Forwarded-For", "127.0.0.1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 { t.Fatal("TCP accepted spoofed gateway headers") }
}

func TestDesktopProofAndCookieIsolation(t *testing.T) {
	h := DesktopGateway(protectRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" { setSessionCookie(w, r, "fixture") }
		w.WriteHeader(204)
	})))
	r := desktopRequest("GET", "/app/fonu/api/auth/status")
	r.Header.Set("X-Fonu-Bootstrap", "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	cookies := w.Result().Cookies()
	proof := w.Header().Get(pageHeader)
	if proof == "" || len(cookies) != 1 || cookies[0].Path != "/app/fonu/api/" || cookies[0].Name == pageCookie || !cookies[0].Secure {
		t.Fatal("missing scoped desktop proof")
	}
	for _, valid := range []bool{false, true} {
		r = desktopRequest("POST", "/app/fonu/api/auth/login")
		r.Header.Set("Origin", "https://nas.example:5667")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Sec-Fetch-Mode", "same-origin")
		r.AddCookie(cookies[0])
		if valid { r.Header.Set(pageHeader, proof) }
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if !valid {
			if w.Code != 403 || w.Header().Get("X-Fonu-Refresh") != "1" { t.Fatal("missing proof accepted") }
			continue
		}
		session := w.Result().Cookies()
		if w.Code != 204 || len(session) != 1 || session[0].Name != "fonu_session_desktop" || session[0].Path != "/app/fonu/" || !session[0].Secure {
			t.Fatal("rewritten host login or session scope failed")
		}
		w = httptest.NewRecorder()
		clearSessionCookie(w, r)
		deleted := w.Result().Cookies()[0]
		if deleted.Path != session[0].Path || deleted.Name != session[0].Name || deleted.MaxAge >= 0 { t.Fatal("wrong logout scope") }
	}
}
