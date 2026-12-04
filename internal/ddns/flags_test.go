package ddns

import("context";"path/filepath";"testing";"github.com/fonu/fonu/internal/db")
func TestSetFlagsPreservesTaskIdentityAndRollsBackBatch(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=NewStore(conn)
 if _,err=conn.Exec("INSERT INTO ddns_configs(provider,root_domain,record_name,record_names,enabled,ipv4_enabled,ipv6_enabled,api_token_enc,remark) VALUES('dnshe','example.test','www','[\"www\"]',1,1,0,'fixture','DNSHE account')");err!=nil{t.Fatal(err)}
 rows,err:=store.List(ctx);if err!=nil||len(rows)!=1{t.Fatalf("%+v %v",rows,err)}
 id:=rows[0].ID;off:=false
 if _,err=store.SetFlags(ctx,[]int64{id,id+100},TaskFlags{Enabled:&off});err==nil{t.Fatal("invalid batch succeeded")}
 row,err:=store.GetByID(ctx,id);if err!=nil||!row.Enabled{t.Fatalf("partial update: %+v %v",row,err)}
 updated,err:=store.SetFlags(ctx,[]int64{id},TaskFlags{Enabled:&off})
 if err!=nil||len(updated)!=1||updated[0].Enabled||updated[0].Remark!="DNSHE account"||updated[0].RootDomain!="example.test"||!updated[0].HasToken||!updated[0].IPv4Enabled{t.Fatalf("switch: %+v %v",updated,err)}
 on:=true
 updated,err=store.SetFlags(ctx,[]int64{id},TaskFlags{Enabled:&on})
 if err!=nil||len(updated)!=1||!updated[0].Enabled||updated[0].LastStatus!="pending"{t.Fatalf("re-enabled: %+v %v",updated,err)}
}
