package settings_test

import (
	"net/url"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/settings"
)

func TestMCPAuditWindow(t *testing.T) {
	ctx := t.Context()
	conn, err := db.Open(filepath.Join(t.TempDir(), "audit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	store := settings.NewStore(conn)
	now := time.Now().Unix()
	for i := 0; i < 27; i++ {
		c := settings.MCPCall{Client: "a", At: now, IP: strconv.Itoa(i), Tool: "list_services"}
		if i == 0 {
			c.Client = "b"
			c.At -= 86400 * 2
		}
		if err = store.RecordMCP(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	q := url.Values{"client": {"a"}, "from": {strconv.FormatInt(now-60, 10)}}
	first, err := store.MCPAudit(ctx, q)
	if err != nil || len(first.Calls) != 25 || !first.More || first.Clients["a"].Count != 26 || first.Clients["a"].IP != "26" || first.Today != 26 {
		t.Fatal(first, err)
	}
	page, err := store.MCPAudit(ctx, url.Values{"client": {"a"}, "limit": {"10"}, "offset": {"20"}})
	if err != nil || page.Total != 26 || len(page.Calls) != 6 || page.More || page.Calls[0].ID != first.Calls[20].ID {
		t.Fatal(page, err)
	}
	q.Set("before", strconv.FormatInt(first.Calls[24].ID, 10))
	last, err := store.MCPAudit(ctx, q)
	if err != nil || len(last.Calls) != 1 || last.More || last.Calls[0].ID != 2 {
		t.Fatal(last, err)
	}
	if _, err = conn.Exec("UPDATE sqlite_sequence SET seq=50000 WHERE name='mcp_audit'"); err != nil {
		t.Fatal(err)
	}
	if err = store.RecordMCP(ctx, settings.MCPCall{Client: "a", At: now}); err != nil {
		t.Fatal(err)
	}
	summary, err := store.MCPAudit(ctx, url.Values{"summary": {"1"}})
	if err != nil || len(summary.Clients) != 1 || summary.Clients["a"].Count != 27 || len(summary.Calls) != 0 {
		t.Fatal(summary, err)
	}
}
