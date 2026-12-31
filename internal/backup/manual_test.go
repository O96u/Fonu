//go:build fnstore

package backup

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fonu/fonu/internal/db"
)

func TestFnStoreRestoreRemovesDeploymentOnly(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err = db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(`
		INSERT INTO cert_ssh_hosts(id,name,config_json) VALUES(1,'fixture','{"ssh_secrets_encrypted":"unreadable"}');
		INSERT INTO certificates(domain,acme_ca,export_json) VALUES('example.test','imported','{"ssh":{"host_id":1}}');
	`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err = prepareDeploymentRestore(ctx, dir); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	var raw string
	if err = conn.QueryRow("SELECT export_json,(SELECT COUNT(*) FROM cert_ssh_hosts) FROM certificates WHERE domain='example.test'").Scan(&raw, &count); err != nil || raw != "" || count != 0 {
		t.Fatal("restore did not isolate deployment data", err)
	}
}
