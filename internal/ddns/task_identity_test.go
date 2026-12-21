package ddns

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/secret"
	"github.com/fonu/fonu/internal/settings"
)

func TestTaskIdentityUpgradeAndConflict(t *testing.T) {
	ctx := context.Background()
	// Recreate the latest old schema, seed real legacy rows, then upgrade twice.
	all := filepath.Join("..", "..", "migrations")
	old := t.TempDir()
	entries, err := os.ReadDir(all)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") || strings.HasPrefix(entry.Name(), "3024_") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(all, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(old, entry.Name()), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	conn, err := db.Open(filepath.Join(t.TempDir(), "old.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Migrate(ctx, conn, old); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`INSERT INTO ddns_configs (id, provider, root_domain, record_name, record_names, remark, api_token_enc) VALUES (1, 'alidns', 'example.com', 'nas.example.com', '["nas.example.com","other"]', '原任务', 'ciphertext')`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := db.Migrate(ctx, conn, all); err != nil {
			t.Fatal(err)
		}
	}
	store := NewStore(conn)
	legacy, err := store.GetByID(ctx, 1)
	if err != nil || legacy.Remark != "原任务" || !legacy.HasToken || len(legacy.DomainLines()) != 2 {
		t.Fatalf("legacy=%+v err=%v", legacy, err)
	}
	if enc, err := store.GetTokenByID(ctx, 1); err != nil || enc != "ciphertext" {
		t.Fatalf("credential was modified: %v", err)
	}
	in := SaveInput{Provider: "esa", Domains: []string{"NAS.EXAMPLE.COM."}, Remark: "ESA", Enabled: true, IPv4Enabled: true}
	edge, err := store.Create(ctx, in, "esa-ciphertext")
	if err != nil {
		t.Fatalf("independent origin task was rejected: %v", err)
	}
	in.Provider = "edgeone"
	if _, err := store.Create(ctx, in, "edgeone-ciphertext"); err != nil {
		t.Fatalf("independent provider was rejected: %v", err)
	}
	in.Provider = "alidns"
	in.Domains = []string{"new.example.com", "OTHER.example.com."}
	if _, err := store.Create(ctx, in, "other"); err == nil || !strings.Contains(err.Error(), "原任务") {
		t.Fatalf("overlap with non-first legacy record was not detected: %v", err)
	}
	in.Provider = "esa"
	in.Domains = []string{"new.example.com", "nas.example.com"}
	if _, err := store.Create(ctx, in, "other"); err == nil {
		t.Fatal("same provider overlap accepted")
	}
	in.PreserveRemark = true
	in.Remark = ""
	if updated, err := store.Update(ctx, edge.ID, in, "", false); err != nil || updated.Remark != "ESA" {
		t.Fatalf("partial update lost name or rejected itself: %+v %v", updated, err)
	}
	if err := store.checkExistingTaskConflict(ctx, edge); err != nil {
		t.Fatalf("valid task rejected before sync: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO ddns_configs (provider,root_domain,record_name,record_names) VALUES ('esa','example.com','legacy.example.com','["legacy.example.com","nas.example.com"]')`); err != nil {
		t.Fatal(err)
	}
	if err := store.checkExistingTaskConflict(ctx, edge); err == nil {
		t.Fatal("existing overlapping tasks were allowed to write remotely")
	}
	if _, err := store.Update(ctx, 1, SaveInput{Provider: "esa", Domains: []string{"new.example.com"}}, "other", true); err == nil {
		t.Fatal("conflicting update succeeded")
	}
	got, err := store.GetByID(ctx, 1)
	if err != nil || got.Provider != "alidns" || got.Remark != "原任务" {
		t.Fatalf("conflicting update modified original: %+v %v", got, err)
	}
}

func TestACMECredentialsExcludeOriginTasks(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	box, err := secret.NewBox("origin-acme-fixture")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(NewStore(conn), settings.NewStore(conn), box, slog.Default(), nil)
	in := SaveInput{Provider: "esa", Domains: []string{"nas.example.com"}, APIToken: "id", APISecret: "key", Enabled: true, IPv4Enabled: true}
	edge, err := svc.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateACMECredential(ctx, in); err == nil {
		t.Fatal("edge credential accepted for DNS-01")
	}
	in.Provider = "alidns"
	dns, err := svc.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := svc.ListForACME(ctx); err != nil || len(rows) != 1 || rows[0].ID != dns.ID {
		t.Fatalf("ACME list: %+v %v", rows, err)
	}
	if _, _, _, err := svc.CredentialsForConfigID(ctx, edge.ID); err == nil {
		t.Fatal("explicit origin credential accepted")
	}
	if cfg, _, _, err := svc.CredentialsForCertDomains(ctx, []string{"nas.example.com"}); err != nil || cfg.ID != dns.ID {
		t.Fatalf("auto-selected %+v %v", cfg, err)
	}
	if cfg, err := svc.ConfigForDNSZone(ctx, "example.com"); err != nil || cfg.ID != dns.ID {
		t.Fatalf("root selection %+v %v", cfg, err)
	}
	if cfg, err := svc.ConfigForAnyDomain(ctx, "nas.example.com"); err != nil || cfg.ID != dns.ID {
		t.Fatalf("domain selection %+v %v", cfg, err)
	}
}
