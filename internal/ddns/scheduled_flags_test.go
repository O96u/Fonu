package ddns

import (
 "context"
 "log/slog"
 "path/filepath"
 "testing"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/secret"
 "github.com/fonu/fonu/internal/settings"
)
func TestScheduledDDNSRespectsFlagsAndPersistsFailures(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"fonu.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=NewStore(conn)
 box,err:=secret.NewBox("scheduled-ddns-fixture");if err!=nil{t.Fatal(err)}
 svc:=NewService(store,settings.NewStore(conn),box,slog.Default(),nil)
 row,err:=store.Create(ctx,SaveInput{Provider:"cloudflare",RootDomain:"example.test",RecordName:"www",Enabled:false,IPv4Enabled:true},"invalid");if err!=nil{t.Fatal(err)}
 if err=svc.TickErr(ctx);err!=nil{t.Fatal(err)}
 on,off:=true,false
 if _,err=svc.SetFlags(ctx,[]int64{row.ID},TaskFlags{Enabled:&on,IPv4Enabled:&off});err!=nil{t.Fatal(err)}
 if err=svc.TickErr(ctx);err!=nil{t.Fatal(err)}
 if _,err=svc.UpdateNow(ctx,row.ID);err==nil{t.Fatal("no address family accepted")}
 if _,err=svc.SetFlags(ctx,[]int64{row.ID},TaskFlags{IPv4Enabled:&on});err!=nil{t.Fatal(err)}
 if err=svc.TickErr(ctx);err==nil{t.Fatal("scheduled update did not execute")}
 got,err:=store.GetByID(ctx,row.ID);if err!=nil||got.LastStatus!="error"||got.LastUpdatedAt==nil{t.Fatalf("result=%+v err=%v",got,err)}
 if _,err=svc.SetFlags(ctx,[]int64{row.ID},TaskFlags{Enabled:&off});err!=nil{t.Fatal(err)}
 if err=svc.TickErr(ctx);err!=nil{t.Fatal("disabled task was executed",err)}
}
