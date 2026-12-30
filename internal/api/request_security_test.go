package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAuthRequestProtectionLimitsBodyAndAttempts(t *testing.T) {
	calls := 0
	h := protectRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, err := io.ReadAll(r.Body)
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	for i := 0; i < authMaxAttempts; i++ {
		r := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(strings.Repeat("a", authRequestBodyLimit+1)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("oversized body: %d", w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/auth/setup", nil))
	if w.Code != http.StatusTooManyRequests || calls != authMaxAttempts {
		t.Fatalf("rate limit: status=%d calls=%d", w.Code, calls)
	}
}

func TestAuthRequestProtectionBoundsGlobalConcurrency(t *testing.T) {
	entered := make(chan struct{}, authConcurrentLimit)
	release := make(chan struct{})
	done := make(chan struct{}, authConcurrentLimit)
	h := protectRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth/login" {
			entered <- struct{}{}
			<-release
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer func() {
		close(release)
		for i := 0; i < authConcurrentLimit; i++ {
			<-done
		}
	}()
	for i := 0; i < authConcurrentLimit; i++ {
		go func() {
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/auth/login", nil))
			done <- struct{}{}
		}()
	}
	for i := 0; i < authConcurrentLimit; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("authentication requests did not enter")
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	r.RemoteAddr = "192.0.2.2:1234"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("concurrency limit: %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("unrelated request: %d", w.Code)
	}
}

func TestWebViewPageProof(t *testing.T) {
	h := protectRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	bootstrap := func(site string) *http.Response {
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:6893/api/auth/status", nil)
		r.Header.Set("X-Fonu-Bootstrap", "1")
		r.Header.Set("Sec-Fetch-Site", site)
		r.Header.Set("Sec-Fetch-Mode", "same-origin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
	res := bootstrap("same-origin")
	proof := res.Header.Get(pageHeader)
	if proof == "" || res.Header.Get("Cache-Control") != "no-store" || len(res.Cookies()) != 1 {
		t.Fatal("missing uncached proof or cookie")
	}
	cookie := res.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/api/" {
		t.Fatal("unexpected cookie scope")
	}
	if cross := bootstrap("cross-site"); cross.Header.Get(pageHeader) != "" || len(cross.Cookies()) != 0 {
		t.Fatal("issued cross-site proof")
	}
	const external = "https://nas.example:5667"
	for _, tc := range []struct {
		name, origin, site, mode, token string
		cookie                          *http.Cookie
		want                            int
	}{
		{"direct", "http://127.0.0.1:6893", "same-origin", "cors", "", nil, 204},
		{"rewritten host", external, "same-origin", "same-origin", proof, cookie, 204},
		{"opaque origin", "null", "", "", proof, cookie, 204},
		{"unproven null", "null", "", "", "", nil, 403},
		{"raw cookie", external, "", "", cookie.Value, cookie, 403},
		{"missing proof", external, "same-origin", "same-origin", "", cookie, 403},
		{"wrong browser", external, "", "", proof, bootstrap("same-origin").Cookies()[0], 403},
		{"missing cookie", external, "", "", proof, nil, 403},
		{"cross-site", external, "cross-site", "same-origin", proof, cookie, 403},
		{"sibling site", external, "same-site", "cors", proof, cookie, 403},
		{"cross-origin fetch", external, "", "cors", proof, cookie, 403},
		{"malformed", "https://bad.example/path", "", "", proof, cookie, 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, path := range []string{"/api/auth/login", "/api/auth/setup", "/api/settings"} {
				r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:6893"+path, nil)
				r.Header.Set("Origin", tc.origin)
				r.Header.Set("Sec-Fetch-Site", tc.site)
				r.Header.Set("Sec-Fetch-Mode", tc.mode)
				if tc.token != "" {
					r.Header.Set(pageHeader, tc.token)
				}
				if tc.cookie != nil {
					r.AddCookie(tc.cookie)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != tc.want || w.Header().Get("Access-Control-Allow-Origin") != "" {
					t.Fatalf("%s: got %d, want %d", path, w.Code, tc.want)
				}
			}
		})
	}
}
