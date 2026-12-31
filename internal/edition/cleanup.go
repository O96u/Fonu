package edition

import (
	"context"
	"database/sql"
)

// PrepareDatabase runs before key rotation or restore credential scanning.
// Older backups can predate either migration. Clear references first because
// the host delete guard rejects deletion while certificates still use a host.
func PrepareDatabase(ctx context.Context, conn *sql.DB) error {
	if !ManualOnly {
		return nil
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, step := range []struct{ check, clean string }{
		{"SELECT count(*) FROM pragma_table_info('certificates') WHERE name='export_json'",
			"UPDATE certificates SET export_json='' WHERE export_json<>''"},
		{"SELECT count(*) FROM sqlite_master WHERE type='table' AND name='cert_ssh_hosts'",
			"DELETE FROM cert_ssh_hosts"},
		{"SELECT count(*) FROM sqlite_master WHERE type='table' AND name='cert_deployment_targets'",
			"DELETE FROM cert_deployment_targets"},
	} {
		var exists int
		if err := tx.QueryRowContext(ctx, step.check).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			if _, err := tx.ExecContext(ctx, step.clean); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
