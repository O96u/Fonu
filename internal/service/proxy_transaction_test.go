package service

import (
	"context"
 "net"
	"path/filepath"
	"testing"

	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/proxy"
)

func TestProxyMutationRollsBackMissingCertificate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir,"fonu.db"))
	if err != nil { t.Fatal(err) }
	defer conn.Close()
	if err := db.Migrate(ctx,conn,filepath.Join("..","..","migrations")); err != nil { t.Fatal(err) }
	cfg := config.Config{DataDir:dir,LegacyProxyPIDFile:filepath.Join(dir,"nginx.pid")}
	store := proxy.NewStore(conn)
	svc:=newTestProxyService(t,cfg,conn,store,certificate.NewStore(conn),nil)
	rule, err := svc.Create(ctx,proxy.CreateInput{Upstream:"http://127.0.0.1:3000",Hosts:[]string{"app.example.com"},ListenPort:8080,ListenIPv4:true,Enabled:true})
	if err != nil { t.Fatal(err) }
	if rule.EntryID == nil { t.Fatal("missing entry") }
	on := true
	if _, err := svc.UpdateEntry(ctx,*rule.EntryID,proxy.EntryUpdateInput{HTTPSEnabled:&on}); err == nil { t.Fatal("expected certificate validation error") }
	entry, err := store.GetEntry(ctx,*rule.EntryID)
	if err != nil || entry.HTTPSEnabled { t.Fatalf("entry not rolled back: %v",err) }
	got, err := store.Get(ctx,rule.ID)
	if err != nil || got.HTTPSEnabled || !got.Enabled { t.Fatalf("rule not rolled back: %v",err) }
}

func TestNativePublicationOccupiedPortRollsBack(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 cfg:=config.Config{DataDir:dir}
 store:=proxy.NewStore(conn)
 svc:=newTestProxyService(t,cfg,conn,store,certificate.NewStore(conn),nil)
 if err=svc.ReloadAll(ctx);err!=nil{t.Fatal(err)}
 _,before,_,_:=svc.EngineStatus()
 occupied,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer occupied.Close()
 port:=occupied.Addr().(*net.TCPAddr).Port
 if _,err=svc.Create(ctx,proxy.CreateInput{Upstream:"http://127.0.0.1:3000",Hosts:[]string{"occupied.example.com"},ListenPort:port,ListenIPv4:true,Enabled:true});err==nil{t.Fatal("occupied port accepted")}
 rows,err:=store.List(ctx);if err!=nil||len(rows)!=0{t.Fatalf("failed mutation persisted: %d %v",len(rows),err)}
 _,after,_,_:=svc.EngineStatus()
 if after.Revision!=before.Revision{t.Fatalf("failed mutation published: %v -> %v",before.Revision,after.Revision)}
}
