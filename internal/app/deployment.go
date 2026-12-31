//go:build !fnstore

package app

import (
	"context"
	"fmt"

	"github.com/fonu/fonu/internal/certificate"
)

func migrateDeployment(store *certificate.Store) error {
	if err := store.MigrateExportSecrets(context.Background()); err != nil {
		return fmt.Errorf("migrate certificate deployment credentials: %w", err)
	}
	if err := store.MigrateSSHHosts(context.Background()); err != nil {
		return fmt.Errorf("migrate SSH hosts: %w", err)
	}
	return nil
}
