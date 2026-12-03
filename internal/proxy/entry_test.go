package proxy

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/fonu/fonu/internal/db"
)

func TestCreateEntryRejectsDuplicateListenPort(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}

	store := NewStore(conn)
	ctx := context.Background()
	if _, err := store.CreateEntry(ctx, EntryCreateInput{
		Name:         "a",
		ListenPort:   8007,
		ListenIPv4:   true,
		HTTPSEnabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateEntry(ctx, EntryCreateInput{
		Name:         "b",
		ListenPort:   8007,
		ListenIPv4:   true,
		HTTPSEnabled: true,
	})
	if err == nil {
		t.Fatal("expected duplicate port error")
	}
}

func TestUpdateEntrySyncsRuleAndHostListenPort(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}

	store := NewStore(conn)
	ctx := context.Background()
	entry, err := store.CreateEntry(ctx, EntryCreateInput{
		ListenPort:   4243,
		ListenIPv4:   true,
		HTTPSEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	entryID := entry.ID
	rule, err := store.Create(ctx, CreateInput{
		EntryID:      &entryID,
		Upstream:     "http://127.0.0.1:5173",
		Hosts:        []string{"a.example.com"},
		Enabled:      true,
		ListenPort:   4243,
		ListenIPv4:   true,
		HTTPSEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	newPort := 4433
	if _, err := store.UpdateEntry(ctx, entry.ID, EntryUpdateInput{ListenPort: &newPort}); err != nil {
		t.Fatal(err)
	}

	updated, err := store.Get(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ListenPort != newPort {
		t.Fatalf("rule listen_port = %d, want %d", updated.ListenPort, newPort)
	}
	if len(updated.Hosts) != 1 {
		t.Fatalf("hosts len = %d", len(updated.Hosts))
	}
	if updated.Hosts[0].ListenPort == nil || *updated.Hosts[0].ListenPort != newPort {
		got := 0
		if updated.Hosts[0].ListenPort != nil {
			got = *updated.Hosts[0].ListenPort
		}
		t.Fatalf("host listen_port = %d, want %d", got, newPort)
	}
}

func TestUpdateEntryRepairsStaleHostListenPort(t *testing.T) {
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.Migrate(context.Background(), conn, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}

	store := NewStore(conn)
	ctx := context.Background()
	entry, err := store.CreateEntry(ctx, EntryCreateInput{
		ListenPort:   4435,
		ListenIPv4:   true,
		HTTPSEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	entryID := entry.ID
	rule, err := store.Create(ctx, CreateInput{
		EntryID:      &entryID,
		Upstream:     "http://127.0.0.1:5173",
		Hosts:        []string{"stale.example.com"},
		Enabled:      true,
		ListenPort:   4435,
		ListenIPv4:   true,
		HTTPSEnabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE proxy_hosts SET listen_port = 4243 WHERE rule_id = ?`, rule.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE proxy_rules SET listen_port = 4435 WHERE id = ?`, rule.ID); err != nil {
		t.Fatal(err)
	}

	newPort := 8018
	if _, err := store.UpdateEntry(ctx, entry.ID, EntryUpdateInput{ListenPort: &newPort}); err != nil {
		t.Fatal(err)
	}

	updated, err := store.Get(ctx, rule.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ListenPort != newPort {
		t.Fatalf("rule listen_port = %d, want %d", updated.ListenPort, newPort)
	}
	if len(updated.Hosts) != 1 || updated.Hosts[0].ListenPort == nil || *updated.Hosts[0].ListenPort != newPort {
		t.Fatalf("host listen_port not repaired: %+v", updated.Hosts)
	}
}

func TestEditRuleListenerKeepsOtherRulesIndependent(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	ctx := context.Background()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil { t.Fatal(err) }
	store := NewStore(conn)
	in := CreateInput{Upstream: "http://127.0.0.1:8080", Hosts: []string{"one.example.com"}, ListenPort: 8009, ListenIPv4: true, HTTPSEnabled: true, Enabled: true}
	one, err := store.Create(ctx, in)
	if err != nil { t.Fatal(err) }
	in.Hosts = []string{"two.example.com"}
	two, err := store.Create(ctx, in)
	if err != nil { t.Fatal(err) }
	if one.EntryID == nil || two.EntryID == nil || *one.EntryID != *two.EntryID { t.Fatal("expected compatible listeners to be reused") }
	http := false
	if _, err := store.Update(ctx, one.ID, UpdateInput{HTTPSEnabled: &http}); err == nil { t.Fatal("expected conflict on shared listener") }
	port := 8010
	moved, err := store.Update(ctx, one.ID, UpdateInput{ListenPort: &port})
	if err != nil { t.Fatal(err) }
	if moved.EntryID == nil || *moved.EntryID == *two.EntryID || moved.ListenPort != port { t.Fatalf("rule not moved: %+v", moved) }
	still, err := store.Get(ctx, two.ID)
	if err != nil || still.ListenPort != 8009 || !still.HTTPSEnabled { t.Fatalf("other rule changed: %+v %v", still, err) }
	moved, err = store.Update(ctx, one.ID, UpdateInput{HTTPSEnabled: &http})
	if err != nil || moved.HTTPSEnabled { t.Fatalf("sole rule should support protocol edit: %+v %v", moved, err) }
}

func TestDeleteEntryProtectsMultipleRules(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "fonu.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	if err := db.Migrate(ctx, conn, filepath.Join("..", "..", "migrations")); err != nil { t.Fatal(err) }
	store := NewStore(conn)
	entry, err := store.CreateEntry(ctx, EntryCreateInput{ListenPort: 8443, ListenIPv4: true})
	if err != nil { t.Fatal(err) }
	in := CreateInput{EntryID: &entry.ID, Upstream: "http://127.0.0.1:8080", Hosts: []string{"one.example.com"}, ListenPort: 8443, ListenIPv4: true, Enabled: true}
	one, err := store.Create(ctx, in)
	if err != nil { t.Fatal(err) }
	in.Hosts = []string{"two.example.com"}
	in.Enabled = false
	two, err := store.Create(ctx, in)
	if err != nil { t.Fatal(err) }
	if err := store.DeleteEntry(ctx, entry.ID); err == nil { t.Fatal("multi-rule entry deletion accepted") }
	for _, id := range []int64{one.ID, two.ID} {
		if _, err := store.Get(ctx, id); err != nil { t.Fatalf("rule %d lost: %v", id, err) }
	}
	if err := store.Delete(ctx, two.ID); err != nil { t.Fatal(err) }
	if err := store.DeleteEntry(ctx, entry.ID); err != nil { t.Fatal(err) }
	if _, err := store.Get(ctx, one.ID); err == nil { t.Fatal("sole rule was not deleted") }
	if _, err := store.GetEntry(ctx, entry.ID); err == nil { t.Fatal("entry was not deleted") }
	empty, err := store.CreateEntry(ctx, EntryCreateInput{ListenPort: 8444, ListenIPv4: true})
	if err != nil { t.Fatal(err) }
	if err := store.DeleteEntry(ctx, empty.ID); err != nil { t.Fatal(err) }
}


func TestNewRulesVerifyUpstreamTLSAndLegacyRulesRemainCompatible(t *testing.T) {
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"tls-default.db"));if err!=nil{t.Fatal(err)}
 defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=NewStore(conn)
 for _,tc:=range []struct{host string;off *bool;want bool}{
  {"secure.example.test",nil,false},
  {"explicit.example.test",func()*bool{v:=true;return &v}(),true},
 }{
  r,err:=store.Create(ctx,CreateInput{Upstream:"https://127.0.0.1:8443",Hosts:[]string{tc.host},Enabled:true,ListenPort:18080,ListenIPv4:true,Security:SecurityInput{ProxySSLVerifyOff:tc.off}})
  if err!=nil{t.Fatal(err)}
  stored,err:=store.Get(ctx,r.ID);if err!=nil{t.Fatal(err)}
  if !stored.Security.ProxySSLVerifyConfigured||stored.Security.ProxySSLVerifyOff!=tc.want||RuleForAPI(stored).Security.ProxySSLVerifyOff!=tc.want{t.Fatalf("unexpected TLS policy: %+v",stored.Security)}
 }
 legacy:=Rule{Upstream:"https://127.0.0.1:8443",Security:SecurityConfig{}}
 if !RuleForAPI(legacy).Security.ProxySSLVerifyOff{t.Fatal("legacy HTTPS rule behavior changed")}
 merged,err:=MergeSecurity(legacy.Security,SecurityInput{});if err!=nil||merged.ProxySSLVerifyConfigured{t.Fatalf("legacy policy changed: %+v %v",merged,err)}
}
