package edition

import (
	"context"
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestFnStoreCleanupIsAtomicAndEditionSpecific(t *testing.T) {
	ctx := context.Background()
	conn, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err = PrepareDatabase(ctx, conn); err != nil {
		t.Fatal("legacy schema", err)
	}
	_, err = conn.Exec(`
		CREATE TABLE certificates(export_json TEXT);
		INSERT INTO certificates VALUES('fixture');
		CREATE TABLE cert_ssh_hosts(id INTEGER);
		INSERT INTO cert_ssh_hosts VALUES(1);
		CREATE TRIGGER stop BEFORE DELETE ON cert_ssh_hosts BEGIN SELECT RAISE(ABORT,'blocked'); END;
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err = PrepareDatabase(ctx, conn); (err != nil) != ManualOnly {
		t.Fatal("unexpected cleanup result", err)
	}
	var value string
	if err = conn.QueryRow("SELECT export_json FROM certificates").Scan(&value); err != nil || value != "fixture" {
		t.Fatal("partial cleanup", err)
	}
}
