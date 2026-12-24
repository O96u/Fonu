package nativegateway

import (
	"bufio"
	"crypto/tls"
	"errors"
	"fmt"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/proxy"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestPathAccessDoesNotForwardBlockedRequests(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	var lastPath, lastQuery, lastOverride, lastRange string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		lastPath = r.URL.Path
		lastQuery = r.URL.RawQuery
		lastOverride = r.Header.Get("X-Original-URL")
		lastRange = r.Header.Get("Range")
		w.WriteHeader(206)
	}))
	defer upstream.Close()
	rule := routeRule()
	rule.Upstream = upstream.URL
	rule.Security = proxy.SecurityConfig{WAFMode: "off", IPWhitelist: []string{"192.0.2.1"}, IPWhitelistWAF: "off", PathAccess: &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}, {Path: "/cover", Match: "exact"}}, RootRedirect: true}}
	var logged []logstore.AccessEntry
	s, report := Compile([]proxy.Rule{rule}, CompileOptions{GlobalWhitelist: []string{"192.0.2.1"}, GlobalWhitelistWAF: "off", OnAccess: func(e logstore.AccessEntry) { logged = append(logged, e) }})
	if !report.Ready {
		t.Fatalf("%+v", report)
	}
	defer s.Discard()
	h := s.Handler(ListenerKey{"tcp4", 18080})
	for _, tc := range []struct {
		method, path string
		status       int
		location     string
	}{
		{"GET", "/music/api?q=a%2Fb", 206, ""}, {"GET", "/cover", 206, ""},
		{"GET", "/music/%E9%9F%B3%E4%B9%90", 206, ""},
		{"GET", "/api", 403, ""}, {"GET", "/music123/", 403, ""}, {"GET", "/cover/x", 403, ""},
		{"GET", "/music/../api", 403, ""}, {"GET", "/music/%2e%2e/api", 403, ""}, {"GET", "/music/%252e%252e/api", 403, ""},
		{"GET", "/music%2fapi", 403, ""}, {"GET", "/music//api", 403, ""}, {"GET", "/music/a%5cb", 403, ""}, {"GET", "/music/a;b", 403, ""},
		{"GET", "/music/%61", 403, ""}, {"GET", "/music/a%00b", 403, ""},
		{"GET", "/", 307, "/music/"}, {"HEAD", "/music", 307, "/music/"}, {"POST", "/", 403, ""},
	} {
		mu.Lock()
		before := calls
		mu.Unlock()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Host = "example.test"
		req.RemoteAddr = "192.0.2.1:1234"
		req.Header.Set("X-Original-URL", "/api/")
		req.Header.Set("Range", "bytes=0-99")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status || w.Header().Get("Location") != tc.location {
			t.Errorf("%s %s: %d %q", tc.method, tc.path, w.Code, w.Header().Get("Location"))
		}
		mu.Lock()
		if tc.status == 206 {
			if calls != before+1 || lastPath != req.URL.Path || lastQuery != req.URL.RawQuery || lastOverride != "" || lastRange != "bytes=0-99" {
				t.Errorf("upstream mismatch for %s: calls=%d path=%s query=%s override=%s range=%s", tc.path, calls, lastPath, lastQuery, lastOverride, lastRange)
			}
		} else if calls != before {
			t.Errorf("unexpected upstream request for %s", tc.path)
		}
		mu.Unlock()
		if tc.status == 403 && (len(logged) == 0 || logged[len(logged)-1].PolicyReason != "path_access") {
			t.Errorf("missing path rejection log for %s", tc.path)
		}
	}
}

func TestPathAccessHTTPSRedirectAndLegacy(t *testing.T) {
	cert := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer cert.Close()
	r := routeRule()
	r.HTTPSEnabled = true
	r.HTTPRedirect = true
	r.Security = proxy.SecurityConfig{PathAccess: &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}}}}
	s, report := Compile([]proxy.Rule{r}, CompileOptions{Certificate: func(string) (*tls.Certificate, error) { return &cert.TLS.Certificates[0], nil }, Transport: memoryTransport{}})
	if !report.Ready {
		t.Fatalf("%+v", report)
	}
	defer s.Discard()
	h := s.RedirectHandler(ListenerKey{"tcp4", 18080})
	for _, tc := range []struct {
		path   string
		status int
	}{{"/", 403}, {"/api", 403}, {"/music/", 301}} {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Host = "example.test"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%s: %d", tc.path, w.Code)
		}
	}
	r.HTTPSEnabled = false
	r.HTTPRedirect = false
	r.Security = proxy.SecurityConfig{}
	legacy, report := Compile([]proxy.Rule{r}, CompileOptions{Transport: memoryTransport{}})
	if !report.Ready {
		t.Fatalf("%+v", report)
	}
	defer legacy.Discard()
	req := httptest.NewRequest("GET", "/api", nil)
	req.Host = "example.test"
	w := httptest.NewRecorder()
	legacy.Handler(ListenerKey{"tcp4", 18080}).ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("legacy: %d", w.Code)
	}
}

func TestPathAccessIndependentOfWAFAndWhitelist(t *testing.T) {
	for _, mode := range []string{"off", "detect", "block"} {
		t.Run(mode, func(t *testing.T) {
			r := routeRule()
			r.Security = proxy.SecurityConfig{WAFMode: mode, IPWhitelist: []string{"192.0.2.1"}, IPWhitelistWAF: "off", PathAccess: &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}}}}
			decisions := 0
			s, report := Compile([]proxy.Rule{r}, CompileOptions{GlobalWhitelist: []string{"192.0.2.1"}, GlobalWhitelistWAF: "off", Transport: memoryTransport{}, OnDecision: func(proxy.Rule, *http.Request, Decision) { decisions++ }})
			if !report.Ready {
				t.Fatalf("%+v", report)
			}
			defer s.Discard()
			for _, ip := range []string{"192.0.2.1:1234", "192.0.2.2:1234"} {
				req := httptest.NewRequest("GET", "/api", nil)
				req.Host = "example.test"
				req.RemoteAddr = ip
				w := httptest.NewRecorder()
				s.Handler(ListenerKey{"tcp4", 18080}).ServeHTTP(w, req)
				if w.Code != 403 || decisions != 0 {
					t.Fatalf("mode %s peer %s status %d decisions %d", mode, ip, w.Code, decisions)
				}
			}
		})
	}
}

// Exercise real net/http parsing rather than only handler-level URL fixtures.
func TestPathAccessRawHTTPAndProtocol(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		for name := range r.Header {
			key := strings.ReplaceAll(strings.ToLower(name), "_", "-")
			if strings.HasPrefix(key, "x-original") || strings.HasPrefix(key, "x-rewrite") || key == "x-http-method-override" {
				t.Errorf("override header forwarded: %s", name)
			}
		}
		w.WriteHeader(204)
	}))
	defer upstream.Close()
	rule := routeRule()
	rule.Upstream = upstream.URL
	rule.Security = proxy.SecurityConfig{WAFMode: "off", PathAccess: &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}}}}
	s, report := Compile([]proxy.Rule{rule}, CompileOptions{})
	if !report.Ready {
		t.Fatalf("%+v", report)
	}
	defer s.Discard()
	gw := httptest.NewUnstartedServer(s.Handler(ListenerKey{"tcp4", 18080}))
	gw.Config.DisableGeneralOptionsHandler = true
	gw.Start()
	defer gw.Close()
	for _, tc := range []struct {
		method, target, headers string
		allowed                 bool
	}{
		{"GET", "/music/", "", true},
		{"GET", "/music/api?key=1", "X_Original_URL: /api\r\nX-Rewrite-URL: /api\r\nX-HTTP-Method-Override: CONNECT\r\n", true},
		{"GET", "/api/", "", false}, {"GET", "/music123/", "", false}, {"GET", "/music/../api", "", false},
		{"GET", "/music/%2e%2E/api", "", false}, {"GET", "/music/%252e%252e/api", "", false}, {"GET", "/music//api", "", false},
		{"GET", "/music/%EF%BC%8E%EF%BC%8E/api", "", false}, {"GET", "/music/%EF%BC%8Fapi", "", false},
		{"GET", "/music/a%2fb", "", false}, {"GET", "/music/..%20/api", "", false}, {"GET", "/music/..%CD%8F/api", "", false},
		{"GET", "/music/a%5Cb", "", false}, {"GET", "/music/a;path=/api", "", false}, {"GET", "/music/#/api", "", false},
		{"GET", "http://example.test/music/", "", false}, {"OPTIONS", "*", "", false},
		{"GET", "/music/", "Connection: Upgrade\r\nUpgrade: h2c\r\nHTTP2-Settings: AA\r\n", false},
		{"GET", "/music/", "Connection: Upgrade\r\nUpgrade: arbitrary\r\n", false},
		{"GET", "/music/", "Connection: Upgrade\r\nUpgrade: websocket, h2c\r\n", false},
		{"CONNECT", "/music/", "", false}, {"TRACE", "/music/", "", false}, {"COPY", "/music/", "Destination: /api/\r\n", false},
	} {
		before := calls.Load()
		conn, err := net.DialTimeout("tcp", strings.TrimPrefix(gw.URL, "http://"), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		connection := "Connection: close\r\n"
		if strings.Contains(tc.headers, "Connection:") {
			connection = ""
		}
		_, err = fmt.Fprintf(conn, "%s %s HTTP/1.1\r\nHost: example.test\r\n%s%sContent-Length: 0\r\n\r\n", tc.method, tc.target, connection, tc.headers)
		if err != nil {
			conn.Close()
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: tc.method})
		if err != nil {
			conn.Close()
			t.Fatalf("%s %s: %v", tc.method, tc.target, err)
		}
		resp.Body.Close()
		conn.Close()
		if tc.allowed {
			if resp.StatusCode != 204 || calls.Load() != before+1 {
				t.Errorf("%s %s: expected forwarding, status %d calls %d", tc.method, tc.target, resp.StatusCode, calls.Load()-before)
			}
		} else if (resp.StatusCode != 400 && resp.StatusCode != 403) || calls.Load() != before {
			t.Errorf("%s %s: unsafe forwarding or status %d calls %d", tc.method, tc.target, resp.StatusCode, calls.Load()-before)
		}
	}
}

func TestPathAccessOutboundGuard(t *testing.T) {
	cfg := &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}}}
	guard := pathAccessTransport{next: memoryTransport{}, cfg: cfg, scheme: "http", host: "upstream.test"}
	original := httptest.NewRequest("GET", "/music/api", nil)
	for _, tc := range []struct {
		target   string
		approved bool
		allowed  bool
	}{
		{"http://upstream.test/music/api", true, true},
		{"http://upstream.test/music/api", false, false},
		{"http://upstream.test/music/other", true, false},
		{"http://upstream.test/api", true, false},
		{"http://different.test/music/api", true, false},
		{"http://upstream.test/music/%61pi", true, false},
	} {
		r := httptest.NewRequest("GET", tc.target, nil)
		if tc.approved {
			r = r.WithContext(withApprovedPath(original).Context())
		}
		resp, err := guard.RoundTrip(r)
		if tc.allowed {
			if err != nil {
				t.Error(err)
			} else {
				resp.Body.Close()
			}
		} else if !errors.Is(err, errPathAccessDenied) {
			t.Errorf("unexpected result %s %v", tc.target, err)
		}
	}
}

func TestPathAccessRevokesExistingUnrestrictedUpgrade(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			w.WriteHeader(204)
			return
		}
		c, b, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = b.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n")
		_ = b.Flush()
		_, _ = io.Copy(c, c)
	}))
	defer upstream.Close()
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	r := routeRule()
	r.ListenPort = port
	r.Upstream = upstream.URL
	r.Security = proxy.SecurityConfig{}
	m := NewLoopbackManager(func(h http.Handler) http.Handler { return h })
	defer m.Close()
	apply := func() {
		t.Helper()
		snap, report := m.Compile([]proxy.Rule{r}, CompileOptions{})
		if !report.Ready {
			t.Fatalf("%+v", report)
		}
		if err := m.Apply(snap); err != nil {
			t.Fatal(err)
		}
	}
	dial := func(path string) (net.Conn, *bufio.Reader) {
		t.Helper()
		c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		_, _ = fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: example.test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n", path)
		br := bufio.NewReader(c)
		resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
		if err != nil || resp.StatusCode != 101 {
			c.Close()
			t.Fatalf("upgrade %s: %v %v", path, resp, err)
		}
		return c, br
	}
	apply()
	old, oldReader := dial("/api")
	defer old.Close()
	r.Security.PathAccess = &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}}}
	apply()
	if _, err = oldReader.ReadByte(); err == nil {
		t.Fatal("previous unrestricted upgraded connection remained open")
	} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("old connection was not revoked")
	}
	c, br := dial("/music/socket")
	defer c.Close()
	_, _ = io.WriteString(c, "hello")
	data := make([]byte, 5)
	if _, err = io.ReadFull(br, data); err != nil || string(data) != "hello" {
		t.Fatalf("allowed websocket: %q %v", data, err)
	}
	req, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(port)+"/api", nil)
	req.Host = "example.test"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("post-publication status %d", resp.StatusCode)
	}
}

func TestPathAccessHTTP2AndInvalidCandidate(t *testing.T) {
	cert := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer cert.Close()
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	r := routeRule()
	r.ListenPort = port
	r.HTTPSEnabled = true
	r.HTTPRedirect = true
	r.Security = proxy.SecurityConfig{PathAccess: &proxy.PathAccessConfig{Enabled: true, Rules: []proxy.PathAccessRule{{Path: "/music/", Match: "prefix"}}}}
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { calls.Add(1); w.WriteHeader(204) }))
	defer upstream.Close()
	r.Upstream = upstream.URL
	opts := CompileOptions{Certificate: func(string) (*tls.Certificate, error) { return &cert.TLS.Certificates[0], nil }}
	m := NewLoopbackManager(func(h http.Handler) http.Handler { return h })
	defer m.Close()
	s, report := m.Compile([]proxy.Rule{r}, opts)
	if !report.Ready {
		t.Fatalf("%+v", report)
	}
	if err = m.Apply(s); err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: "example.test"}}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 3 * time.Second}
	check := func(path string, want int) {
		t.Helper()
		before := calls.Load()
		req, _ := http.NewRequest("GET", "https://127.0.0.1:"+strconv.Itoa(port)+path, nil)
		req.Host = "example.test"
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.ProtoMajor != 2 || resp.StatusCode != want {
			t.Fatalf("%s proto %s status %d", path, resp.Proto, resp.StatusCode)
		}
		if want == 403 && calls.Load() != before {
			t.Fatal("blocked HTTP/2 request reached upstream")
		}
	}
	check("/music/", 204)
	check("/api/", 403)
	check("/music/%2e%2e/api", 403)
	// Attempt to publish empty enabled scope. Old restricted snapshot must
	// stay active, not fall back to unrestricted proxying.
	r.Security.PathAccess.Rules = nil
	if candidate, report := m.Compile([]proxy.Rule{r}, opts); candidate != nil || report.Ready {
		t.Fatal("invalid enabled path scope accepted")
	}
	check("/api/", 403)
	check("/music/", 204)
}
