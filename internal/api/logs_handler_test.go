package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/auth"
	"github.com/fonu/fonu/internal/backup"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/discovery"
	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/settings"
)

func TestLogsAccessRoute(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	authSvc := auth.New(conn)
	if err := authSvc.Setup(context.Background(), "admin", "password123"); err != nil {
		t.Fatalf("setup: %v", err)
	}
	sessionID, err := authSvc.Login(context.Background(), "admin", "password123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	handler := NewRouter(Deps{
		Config:    config.Config{DataDir: dir, LegacyProxyPIDFile: filepath.Join(dir, "nginx.pid")},
		Auth:      authSvc,
		Proxy:     service.NewProxyService(config.Config{DataDir: dir, LegacyProxyPIDFile: filepath.Join(dir, "nginx.pid")}, conn, proxy.NewStore(conn), certificate.NewStore(conn), settings.NewStore(conn)),
		Backup:    backup.New(dir),
		Discovery: discovery.New(),
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	})

	for _,path:=range []string{"/api/logs/summary","/api/logs/history?source=access"}{
		unauthorized:=httptest.NewRecorder()
		handler.ServeHTTP(unauthorized,httptest.NewRequest(http.MethodGet,path,nil))
		if unauthorized.Code!=http.StatusUnauthorized {t.Fatalf("unprotected history route %s: %d",path,unauthorized.Code)}
		authorized:=httptest.NewRecorder()
		q:=httptest.NewRequest(http.MethodGet,path,nil)
		q.AddCookie(&http.Cookie{Name:"fonu_session",Value:sessionID})
		handler.ServeHTTP(authorized,q)
		if authorized.Code!=http.StatusOK{t.Fatalf("history route %s: %d %s",path,authorized.Code,authorized.Body.String())}
	}
	req := httptest.NewRequest(http.MethodGet, "/api/logs/access?limit=100", nil)
	req.AddCookie(&http.Cookie{Name: "fonu_session", Value: sessionID})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	var body []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
}
