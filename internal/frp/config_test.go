package frp

import (
 "testing"
 "context"
 "path/filepath"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/settings"
 "github.com/fonu/fonu/internal/secret"
)

func TestNormalizeServerAddr(t *testing.T) {
	if got := normalizeServerAddr("http://127.0.0.1"); got != "127.0.0.1" {
		t.Fatalf("got %q", got)
	}
	if got := normalizeServerAddr("https://frp.example.com/path"); got != "frp.example.com" {
		t.Fatalf("got %q", got)
	}
}


func TestInvalidTokenIsNotTreatedAsConfigured(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"frp.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 settingsStore:=settings.NewStore(conn)
 box,_:=secret.NewBox("fixture-runtime-key")
 store:=NewStore(settingsStore,box)
 if err=settingsStore.Set(ctx,settings.KeyFRPAuthToken,"broken-ciphertext");err!=nil{t.Fatal(err)}
 cfg,err:=store.Load(ctx);if err!=nil||cfg.AuthTokenState!=secret.CredentialInvalid||cfg.HasAuthToken||cfg.AuthToken!=""{t.Fatalf("invalid token masked: %+v %v",cfg,err)}
 if _,_,err=store.LoadRuntime(ctx);err==nil{t.Fatal("invalid token accepted at runtime")}
 in:=SaveInput{Enabled:true,ServerAddr:"example.test",ServerPort:7000}
 if err=store.Save(ctx,in,true);err==nil{t.Fatal("invalid saved token reused")}
 in.Enabled=false
 if err=store.Save(ctx,in,true);err!=nil{t.Fatal(err)}
 if v,err:=settingsStore.Get(ctx,settings.KeyFRPAuthToken);err!=nil||v!="broken-ciphertext"{t.Fatal("disabled edit changed original token")}
 in.AuthToken="replacement";in.Enabled=true
 if err=store.Save(ctx,in,false);err!=nil{t.Fatal(err)}
 cfg,plain,err:=store.LoadRuntime(ctx);if err!=nil||plain!="replacement"||cfg.AuthTokenState!=secret.CredentialValid||!cfg.HasAuthToken{t.Fatal("replacement token not usable")}
}
