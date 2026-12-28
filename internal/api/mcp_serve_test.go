package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/settings"
)

// Real HTTPS frontend, HTTP loopback backend. The injected IP stands in for
// the remote tailnet node. No real tailnet permissions or listeners are changed.
func TestMCPServeLoopback(t *testing.T) {
	c, e := db.Open(filepath.Join(t.TempDir(), "serve.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if e = db.Migrate(t.Context(), c, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	st := settings.NewStore(c)
	if e = st.Set(t.Context(), mcpKey, fmt.Sprintf(`{"Digest":"%x","Logs":false,"WAFServiceID":0}`, sha256.Sum256([]byte("test-client")))); e != nil {
		t.Fatal(e)
	}
	api := newMCP(Deps{Settings: st}, nil)
	backend := httptest.NewServer(restrictAdminAccess(st, protectRequests(api)))
	defer backend.Close()
	target, _ := url.Parse(backend.URL)
	forward := &httputil.ReverseProxy{Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(target)
		p.Out.Host = p.In.Host
		p.Out.Header.Set("X-Forwarded-For", "100.101.102.103")
		if p.In.URL.Query().Get("omitProto") == "" {
			p.Out.Header.Set("X-Forwarded-Proto", "https")
		}
	}}
	front := httptest.NewTLSServer(forward)
	defer front.Close()
	const trusted = `{"lan_only":true,"trusted_proxies":["127.0.0.1"],"allowed":["100.101.102.103/32"]}`
	for _, tc := range []struct {
		name, cfg, token string
		status           int
	}{
		{"untrusted", `{"lan_only":true,"allowed":["100.101.102.103/32"]}`, "test-client", 403},
		{"not_allowed", `{"lan_only":true,"trusted_proxies":["127.0.0.1"]}`, "test-client", 403},
		{"bad_token", trusted, "bad", 401},
		{"serve", trusted, "test-client", 200},
		{"without_proto", trusted, "test-client", 200},
		{"direct_external_host", `{"lan_only":true}`, "test-client", 403},
		{"serve_again", trusted, "test-client", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := st.Set(t.Context(), settings.KeyAdminAccess, tc.cfg); err != nil {
				t.Fatal(err)
			}
			endpoint := front.URL + "/mcp"
			if tc.name == "without_proto" {
				endpoint += "?omitProto=1"
			}
			if tc.name == "direct_external_host" {
				endpoint = backend.URL + "/mcp"
			}
			req, _ := http.NewRequest("POST", endpoint, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
			req.Host = "nas.example.ts.net:8443"
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tc.token)
			res, err := front.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			b, _ := io.ReadAll(res.Body)
			if res.StatusCode != tc.status || tc.status == 200 && !strings.Contains(string(b), "get_system_status") {
				t.Fatalf("status %d: %s", res.StatusCode, b)
			}
		})
	}
	// Use the existing legacy credential and a separate expiring grant.
	create := httptest.NewRecorder()
	api.settings(create, httptest.NewRequest("POST", "/api/settings/mcp", strings.NewReader(fmt.Sprintf(`{"action":"create","name":"temporary","expires_at":%d}`, time.Now().Unix()+3600))))
	if create.Code != 200 {
		t.Fatal(create.Body.String())
	}
	grants, e := api.tokens(t.Context())
	if e != nil || len(grants.Tokens) != 2 || grants.Tokens[0].ID != "legacy" {
		t.Fatal("migration lost old grant", e)
	}
	if _, e = grants.authenticate("test-client"); e != nil {
		t.Fatal(e)
	}
	var result struct{ Token string }
	if e = json.Unmarshal(create.Body.Bytes(), &result); e != nil {
		t.Fatal(e)
	}
	g, e := grants.authenticate(result.Token)
	if e != nil || !grants.valid(g) {
		t.Fatal("new grant not active")
	}
	grants.Tokens[1].ExpiresAt = time.Now().Unix() - 1
	raw, _ := json.Marshal(grants)
	if e = st.Set(t.Context(), mcpKey, string(raw)); e != nil {
		t.Fatal(e)
	}
	restarted := newMCP(Deps{Settings: st}, nil)
	for tok, want := range map[string]int{"test-client": 405, result.Token: 401} {
		r := httptest.NewRequest("GET", "/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		restarted.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("expiry status %d, want %d", w.Code, want)
		}
	}
}
