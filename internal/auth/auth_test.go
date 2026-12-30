package auth

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/fonu/fonu/internal/db"
)

func TestEnsureDefaultAdminCreatesOnce(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := New(conn)
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	if err := svc.EnsureDefaultAdmin(context.Background(), logger); err != nil {
		t.Fatalf("bootstrap without env: %v", err)
	}
	initialized, err := svc.IsInitialized(context.Background())
	if err != nil || initialized {
		t.Fatalf("expected uninitialized admin without env, got initialized=%v err=%v", initialized, err)
	}

	t.Setenv("FONU_ADMIN_USERNAME", "admin")
	t.Setenv("FONU_ADMIN_PASSWORD", "password123")
	if err := svc.EnsureDefaultAdmin(context.Background(), logger); err != nil {
		t.Fatalf("first bootstrap: %v", err)
	}
	initialized, err = svc.IsInitialized(context.Background())
	if err != nil || !initialized {
		t.Fatalf("expected initialized admin, got initialized=%v err=%v", initialized, err)
	}

	if err := svc.EnsureDefaultAdmin(context.Background(), logger); err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	if _, err := svc.Login(context.Background(), "admin", "wrong-password"); err != ErrUnauthorized {
		t.Fatalf("expected unauthorized for wrong password, got %v", err)
	}
	if _, err := svc.Login(context.Background(), "admin", "password123"); err != nil {
		t.Fatalf("login with wizard password: %v", err)
	}
}

func TestApplyInstallAdminReplacesExisting(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := New(conn)
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := svc.Setup(context.Background(), "admin", "oldpassword"); err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	boot := filepath.Join(dir, "admin.bootstrap")
	if err := os.WriteFile(boot, []byte(`{"username":"ou","password":"newpass12"}`), 0o600); err != nil {
		t.Fatalf("write bootstrap: %v", err)
	}
	allowPublic, err := svc.ApplyInstallAdmin(context.Background(), boot, logger)
	if allowPublic {
		t.Fatal("legacy bootstrap enabled public access")
	}
	if err != nil {
		t.Fatalf("apply install admin: %v", err)
	}
	if _, err := os.Stat(boot); !os.IsNotExist(err) {
		t.Fatal("expected bootstrap file to be removed")
	}
	if _, err := svc.Login(context.Background(), "ou", "newpass12"); err != nil {
		t.Fatalf("login with install credentials: %v", err)
	}
	if _, err := svc.Login(context.Background(), "admin", "oldpassword"); err != ErrUnauthorized {
		t.Fatalf("old credentials should fail, got %v", err)
	}
}

func TestInstallAdminPublicOptIn(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := New(conn)
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	boot := filepath.Join(dir, "admin.bootstrap")
	if err := os.WriteFile(boot, []byte(`{"username":"ou","password":"newpass12","allow_public":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if allow, err := svc.ApplyInstallAdmin(context.Background(), boot, logger); err != nil || !allow {
		t.Fatalf("public opt-in: allow=%v err=%v", allow, err)
	}
	if allow, err := svc.ApplyInstallAdmin(context.Background(), boot, logger); err != nil || allow {
		t.Fatalf("unexpected repeated opt-in: allow=%v err=%v", allow, err)
	}
}

func TestChangeUsername(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	svc := New(conn)
	if err := svc.Setup(context.Background(), "admin", "password123"); err != nil {
		t.Fatalf("setup: %v", err)
	}
	session, err := svc.Login(context.Background(), "admin", "password123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	adminID, err := svc.AdminIDForSession(context.Background(), session)
	if err != nil {
		t.Fatalf("admin id: %v", err)
	}

	if err := svc.ChangeUsername(context.Background(), adminID, "wrong", "newadmin"); err == nil {
		t.Fatal("expected wrong password to fail")
	}
	if err := svc.ChangeUsername(context.Background(), adminID, "password123", "newadmin"); err != nil {
		t.Fatalf("change username: %v", err)
	}
	if _, err := svc.Login(context.Background(), "newadmin", "password123"); err != nil {
		t.Fatalf("login with new username: %v", err)
	}
	if _, err := svc.Login(context.Background(), "admin", "password123"); err != ErrUnauthorized {
		t.Fatal("old username should not work")
	}
}

func TestConcurrentSetupAndPasswordRevocation(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil { t.Fatal(err) }
	svc := New(conn)
	results := make(chan error, 2)
	for _, user := range []string{"admin1", "admin2"} {
		go func(user string) { results <- svc.Setup(ctx, user, "password123") }(user)
	}
	success := 0
	for i := 0; i < 2; i++ { if <-results == nil { success++ } }
	if success != 1 { t.Fatalf("expected one successful setup, got %d", success) }
	var user string
	if err := conn.QueryRow("SELECT username FROM admins").Scan(&user); err != nil { t.Fatal(err) }
	token, err := svc.Login(ctx, user, "password123")
	if err != nil { t.Fatal(err) }
	id, err := svc.AdminIDForSession(ctx, token)
	if err != nil { t.Fatal(err) }
	if err := svc.ChangePassword(ctx, id, "password123", "newpassword123"); err != nil { t.Fatal(err) }
	if err := svc.ValidateSession(ctx, token); err != ErrUnauthorized { t.Fatalf("old session still valid: %v", err) }
	if _, err := svc.Login(ctx, user, "newpassword123"); err != nil { t.Fatal(err) }
}

func TestSessionDigestAndCleanup(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil { t.Fatal(err) }
	svc := New(conn)
	if err := svc.Setup(ctx, "admin", "password123"); err != nil { t.Fatal(err) }
	token, err := svc.Login(ctx, "admin", "password123")
	if err != nil { t.Fatal(err) }
	var stored string
	if err := conn.QueryRow("SELECT id FROM sessions").Scan(&stored); err != nil { t.Fatal(err) }
	if stored == token || stored != sessionDigest(token) { t.Fatal("session token not digested") }
	if err := svc.ValidateSession(ctx, stored); err != ErrUnauthorized { t.Fatal("database digest accepted as bearer token") }
	if err := svc.ValidateSession(ctx, token); err != nil { t.Fatal(err) }
	if _, err := conn.Exec("UPDATE sessions SET expires_at = '2000-01-01T00:00:00Z'"); err != nil { t.Fatal(err) }
	if _, err := svc.AdminIDForSession(ctx, token); err != ErrUnauthorized { t.Fatal("expired session accepted") }
	svc.CleanupSessions(ctx)
	var count int
	if err := conn.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&count); err != nil || count != 0 { t.Fatalf("cleanup: count=%d err=%v", count, err) }
}
