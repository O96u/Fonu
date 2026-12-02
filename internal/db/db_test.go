package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrate(t *testing.T) {
	dir := t.TempDir()
	conn, err := Open(filepath.Join(dir, "fonu.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := Migrate(context.Background(), conn, migrationsDir); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	if err := Migrate(context.Background(), conn, migrationsDir); err != nil {
		t.Fatalf("second migrate failed: %v", err)
	}
}

func TestRetireCustomIconsOnUpgradeAndRestore(t *testing.T) {
 ctx:=context.Background()
 all:=filepath.Join("..","..","migrations")
 old:=t.TempDir()
 entries,err:=os.ReadDir(all);if err!=nil{t.Fatal(err)}
 for _,entry:=range entries{
  if entry.IsDir()||entry.Name()=="3016_retire_proxy_custom_icons.sql"{continue}
  if filepath.Ext(entry.Name())!=".sql"{continue}
  data,e:=os.ReadFile(filepath.Join(all,entry.Name()));if e!=nil{t.Fatal(e)}
  if e=os.WriteFile(filepath.Join(old,entry.Name()),data,0600);e!=nil{t.Fatal(e)}
 }
 path:=filepath.Join(t.TempDir(),"old.db")
 conn,err:=Open(path);if err!=nil{t.Fatal(err)}
 if err=Migrate(ctx,conn,old);err!=nil{conn.Close();t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO proxy_rules(id,upstream) VALUES(1,'http://127.0.0.1:8080')");err!=nil{conn.Close();t.Fatal(err)}
 if _,err=conn.Exec("INSERT INTO proxy_custom_icons(rule_id,png) VALUES(1,?)",[]byte("fixture"));err!=nil{conn.Close();t.Fatal(err)}
 if err=conn.Close();err!=nil{t.Fatal(err)}
 restored:=filepath.Join(t.TempDir(),"restored.db")
 if err=Snapshot(path,restored);err!=nil{t.Fatal(err)}
 for _,p:=range []string{path,restored,filepath.Join(t.TempDir(),"fresh.db")}{
  t.Run(filepath.Base(p),func(t *testing.T){
   c,e:=Open(p);if e!=nil{t.Fatal(e)};defer c.Close()
   for i:=0;i<2;i++{if e=Migrate(ctx,c,all);e!=nil{t.Fatal(e)}}
   var n int
   if e=c.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='proxy_custom_icons'").Scan(&n);e!=nil||n!=0{t.Fatalf("retired table: %d %v",n,e)}
   if e=c.QueryRow("SELECT count(*) FROM schema_migrations WHERE version IN (3015,3016)").Scan(&n);e!=nil||n!=2{t.Fatalf("migration history: %d %v",n,e)}
   if p==path||p==restored{if e=c.QueryRow("SELECT count(*) FROM proxy_rules WHERE id=1 AND upstream='http://127.0.0.1:8080'").Scan(&n);e!=nil||n!=1{t.Fatalf("proxy data: %d %v",n,e)}}
  })
 }
}
