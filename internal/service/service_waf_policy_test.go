package service

import (
	"database/sql"
	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/settings"
	"path/filepath"
	"testing"
)

func TestServiceWAFIsolation(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	c, e := db.Open(filepath.Join(dir, "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if e = db.Migrate(ctx, c, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	store := proxy.NewStore(c)
	svc := newTestProxyService(t, config.Config{DataDir: dir}, c, store, certificate.NewStore(c), settings.NewStore(c))
	for i, host := range []string{"one.test", "two.test"} {
		_, e = svc.Create(ctx, proxy.CreateInput{Hosts: []string{host}, Upstream: "http://127.0.0.1:3000", ListenIPv4: true, ListenPort: 18108 + i, Enabled: true})
		if e != nil {
			t.Fatal(e)
		}
	}
	ok := func(*sql.Tx) error { return nil }
	n := 7
	x := proxy.WAFException{Exact: true, Path: "/api/send", Method: "POST", Variable: "ARGS", Field: "json.payload.referrer", RuleID: 931100}
	patch := ServiceWAFPatch{Mode: "detect", Threshold: &n, Add: []proxy.WAFException{x}}
	plan, e := svc.PreviewServiceWAF(ctx, 1, patch)
	if e != nil || !plan.CreatesProfile {
		t.Fatal(plan, e)
	}
	original, _ := svc.Get(ctx, 1)
	if len(original.Security.WAFExceptions) > 0 {
		t.Fatal("preview mutated service")
	}
	if _, e = svc.ApplyServiceWAF(ctx, 1, patch, plan.Revision, ok); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.ApplyServiceWAF(ctx, 1, patch, plan.Revision, ok); e == nil {
		t.Fatal("stale revision accepted")
	}
	r, _ := svc.Get(ctx, 1)
	other, _ := svc.Get(ctx, 2)
	profiles, e := svc.WAFProfiles(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p, _ := profiles.Config.Resolve(r.Security.WAFProfileID)
	d, _ := profiles.Config.Resolve(other.Security.WAFProfileID)
	if p.InboundThreshold != 7 || d.InboundThreshold != 5 || len(other.Security.WAFExceptions) != 0 || len(r.Security.WAFExceptions) != 1 || r.Security.WAFMode != "detect" {
		t.Fatal("isolation failed")
	}
	if _, e = svc.PreviewServiceWAF(ctx, 1, ServiceWAFPatch{Disable: []string{"not-real"}}); e == nil {
		t.Fatal("unknown file accepted")
	}
	if _, e = svc.PreviewServiceWAF(ctx, 1, ServiceWAFPatch{Mode: "off"}); e == nil {
		t.Fatal("off accepted")
	}
	if _, e = svc.UpdateWAFPolicies(ctx, []int64{2}, nil, &p.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.PreviewServiceWAF(ctx, 1, ServiceWAFPatch{Level: &n}); e == nil || e.Error() != "规则组已被其他服务引用，禁止修改" {
		t.Fatal(e)
	}
	remove := ServiceWAFPatch{Remove: []proxy.WAFException{x}}
	plan, e = svc.PreviewServiceWAF(ctx, 1, remove)
	if e != nil || plan.CreatesProfile {
		t.Fatal(e)
	}
	if _, e = svc.ApplyServiceWAF(ctx, 1, remove, plan.Revision, ok); e != nil {
		t.Fatal(e)
	}
	r, _ = svc.Get(ctx, 1)
	if len(r.Security.WAFExceptions) != 0 {
		t.Fatal("exception not removed")
	}

	changes, err := svc.WAFChanges(ctx, 1, 0)
	if err != nil || len(changes) != 2 {
		t.Fatal(err, len(changes))
	}
	undo := func(change int64, allowed bool) {
		t.Helper()
		patch := ServiceWAFPatch{RollbackID: change}
		plan, e := svc.PreviewServiceWAF(ctx, 1, patch)
		if !allowed {
			if e == nil {
				t.Fatal("unexpected rollback")
			}
			return
		}
		if e != nil {
			t.Fatal(e)
		}
		if _, e = svc.ApplyServiceWAF(ctx, 1, patch, plan.Revision, ok); e != nil {
			t.Fatal(e)
		}
	}
	undo(changes[1].ID, false)
	undo(changes[0].ID, true)
	undo(changes[1].ID, false)
	if _, e = svc.UpdateWAFPolicies(ctx, []int64{2}, nil, new(string)); e != nil {
		t.Fatal(e)
	}
	undo(changes[1].ID, true)
	r, _ = svc.Get(ctx, 1)
	if r.Security.WAFProfileID != "" || len(r.Security.WAFExceptions) > 0 || r.Security.WAFMode != original.Security.WAFMode {
		t.Fatal("restore mismatch")
	}
	profiles, e = svc.WAFProfiles(ctx)
	if e != nil || len(profiles.Config.Profiles) != 1 {
		t.Fatal("left orphaned profile", e)
	}
}
