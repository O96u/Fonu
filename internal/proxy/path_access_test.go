package proxy

import (
	"context"
	"github.com/fonu/fonu/internal/db"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathAccessConfiguration(t *testing.T) {
	legacy, err := ParseSecurityJSON("{}")
	if err != nil || legacy.PathAccess != nil || !legacy.PathAccess.Allows("/") {
		t.Fatal("legacy path behavior changed")
	}
	cfg := &PathAccessConfig{Enabled: true, Rules: []PathAccessRule{{Path: "/music/", Match: "prefix"}, {Path: "/manifest.json", Match: "exact"}}, RootRedirect: true}
	merged, err := MergeSecurity(legacy, SecurityInput{PathAccess: cfg})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Rules[0].Path = "/other"
	raw, err := merged.ToJSON()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := ParseSecurityJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := MergeSecurity(restored, SecurityInput{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path    string
		allowed bool
	}{
		{"/music/", true}, {"/music/api", true}, {"/music123/", false}, {"/music", false}, {"/manifest.json", true}, {"/manifest.json/a", false}, {"/", false},
	} {
		if updated.PathAccess.Allows(tc.path) != tc.allowed {
			t.Errorf("%s: incorrect match", tc.path)
		}
	}
	if updated.PathAccess.Redirect("/", "GET") != "/music/" || updated.PathAccess.Redirect("/music", "HEAD") != "/music/" || updated.PathAccess.Redirect("/", "POST") != "" {
		t.Fatal("invalid redirect policy")
	}
	disabled, err := MergeSecurity(updated, SecurityInput{PathAccess: &PathAccessConfig{}})
	if err != nil || !disabled.PathAccess.Allows("/") {
		t.Fatal("disable failed")
	}
	for _, bad := range []PathAccessConfig{
		{Enabled: true},
		{Enabled: true, Rules: []PathAccessRule{{Path: "/", Match: "prefix"}}},
		{Enabled: true, Rules: []PathAccessRule{{Path: "/music/../", Match: "prefix"}}},
		{Enabled: true, Rules: []PathAccessRule{{Path: "/music/%2f", Match: "prefix"}}},
		{Enabled: true, Rules: []PathAccessRule{{Path: "/music/", Match: "regex"}}},
		{Enabled: true, Rules: []PathAccessRule{{Path: "/music/", Match: "prefix"}, {Path: "/music/", Match: "prefix"}}},
		{Enabled: true, Rules: []PathAccessRule{{Path: "/", Match: "exact"}}, RootRedirect: true},
	} {
		if _, err := MergeSecurity(legacy, SecurityInput{PathAccess: &bad}); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestRequestAccessPathCanonical(t *testing.T) {
	for _, tc := range []struct {
		path  string
		valid bool
	}{
		{"/music/api?q=1", true}, {"/music/%E9%9F%B3%E4%B9%90", true}, {"/music/a%20b", true},
		{"/music/../admin", false}, {"/music/%2e%2e/admin", false}, {"/music/%252e%252e/admin", false},
		{"/music%2fapi", false}, {"/music//api", false}, {"/music/a%5cb", false}, {"/music/a;b", false},
		{"/music/a%3fb", false}, {"/music/a%00b", false}, {"/music/%61", false},
		{"/music/%EF%BC%8E%EF%BC%8E/admin", false}, {"/music/a%EF%BC%8Fb", false}, {"/music/..%CD%8F/admin", false}, {"/music/abc.", false}, {"/music/.../admin", false}, {"/music/a+b", false}, {"http://example.test/music/", false}, {"//other/music", false},
	} {
		u, err := url.Parse(tc.path)
		if err != nil {
			t.Fatal(err)
		}
		if RequestAccessPath(u) != tc.valid {
			t.Errorf("%q valid=%v want %v", tc.path, !tc.valid, tc.valid)
		}
	}
}

func TestPathAccessDowngradeGuard(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	store := NewStore(conn)
	cfg := &PathAccessConfig{Enabled: true, Rules: []PathAccessRule{{Path: "/music/", Match: "prefix"}}}
	r, err := store.Create(ctx, CreateInput{Upstream: "http://127.0.0.1:5666", Hosts: []string{"music.example.test"}, ListenPort: 8019, ListenIPv4: true, Enabled: true, Security: SecurityInput{PathAccess: cfg}})
	if err != nil {
		t.Fatal(err)
	}
	check := func(id int64, want string) {
		t.Helper()
		var raw string
		if err := conn.QueryRow("SELECT legacy_config_mode FROM proxy_rules WHERE id=?", id).Scan(&raw); err != nil || raw != want {
			t.Fatalf("old binary sees %q want %q: %v", raw, want, err)
		}
	}
	check(r.ID, "custom")
	if r.LegacyConfigMode != "auto" || r.Security.PathAccess == nil || !r.Security.PathAccess.Enabled {
		t.Fatalf("new native rule: %+v", r)
	}
	name := "music"
	r, err = store.Update(ctx, r.ID, UpdateInput{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	check(r.ID, "custom")
	if r.EntryID == nil {
		t.Fatal("expected entry")
	}
	_, mapping, err := store.CloneEntry(ctx, *r.EntryID, EntryCloneInput{Name: "copy", ListenPort: 8020, ListenIPv4: true})
	if err != nil {
		t.Fatal(err)
	}
	cloned := mapping[r.ID]
	check(cloned, "custom")
	copied, err := store.Get(ctx, cloned)
	if err != nil || copied.Security.PathAccess == nil || !copied.Security.PathAccess.Enabled {
		t.Fatalf("copy: %+v %v", copied, err)
	}
	_, err = store.Update(ctx, r.ID, UpdateInput{Security: &SecurityInput{PathAccess: &PathAccessConfig{}}})
	if err != nil {
		t.Fatal(err)
	}
	check(r.ID, "auto")
	// Simulate older code losing the JSON field; the legacy custom marker
	// still rejects activation instead of silently exposing all paths.
	if _, err = conn.Exec("UPDATE proxy_rules SET security_json='{}' WHERE id=?", cloned); err != nil {
		t.Fatal(err)
	}
	copied, err = store.Get(ctx, cloned)
	if err != nil || copied.LegacyConfigMode != "custom" {
		t.Fatalf("lost config must remain blocked: %+v %v", copied, err)
	}
	if _, err = store.Update(ctx, cloned, UpdateInput{Security: &SecurityInput{PathAccess: cfg}}); err == nil {
		t.Fatal("legacy guard cleared by a scope update")
	}
}

func FuzzPathAccessCanonical(f *testing.F) {
	for _, seed := range []string{"/music/", "/music/api", "/music123/", "/music/../api", "/music/%2fapi", "/music/%252e%252e/api", "/music/%EF%BC%8E%EF%BC%8E/api", "/music/%E9%9F%B3%E4%B9%90", "/music/a%20b", "/", "http://example.test/music/"} {
		f.Add(seed)
	}
	cfg := PathAccessConfig{Enabled: true, Rules: []PathAccessRule{{Path: "/music/", Match: "prefix"}}}
	f.Fuzz(func(t *testing.T, raw string) {
		u, err := url.ParseRequestURI(raw)
		if err != nil || !RequestAccessPath(u) || !cfg.Allows(u.Path) {
			return
		}
		// An accepted pathname must be its canonical serialized path and must
		// stay within the same segment after a round trip through the URL parser.
		escaped := u.EscapedPath()
		if !strings.HasPrefix(escaped, "/music/") || !strings.HasPrefix(u.Path, "/music/") {
			t.Fatalf("escaped scope: %q %q", u.Path, escaped)
		}
		parsed, err := url.ParseRequestURI(escaped)
		if err != nil || !RequestAccessPath(parsed) || parsed.Path != u.Path || !cfg.Allows(parsed.Path) {
			t.Fatalf("non-idempotent path: %q", escaped)
		}
	})
}
