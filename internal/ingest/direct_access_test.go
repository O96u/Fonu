package ingest

import (
 "context"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/logstore"
)

func TestDirectAccessAtomicHistoryAndMigration(t *testing.T){
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"test.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 path:=filepath.Join(dir,"access.log")
 legacy:=testAccessLine(time.Now().Add(-time.Hour),1)
 if err=os.WriteFile(path,[]byte(legacy),0600);err!=nil{t.Fatal(err)}
 s:=NewService(NewStore(conn),path,nil,nil,nil,nil,nil)
 s.EnableDirectAccess()
 s.importLegacyAccess(ctx)
 s.importLegacyAccess(ctx)
 ch,unsubscribe:=s.subscribeAccess();defer unsubscribe()
 entry:=logstore.NormalizeNativeAccess(logstore.AccessEntry{Time:time.Now().UTC().Format(time.RFC3339),Domain:"example.com",ServerPort:443,Method:"GET",Path:"/direct",Status:403,ClientIP:"192.0.2.1",PolicyReason:"region_policy"})
 if err=s.WriteAccessBatch([]logstore.AccessEntry{entry});err!=nil{t.Fatal(err)}
 select{case events:=<-ch:if len(events)!=1||events[0].ID<1{t.Fatal("missing committed event")};default:t.Fatal("missing broadcast")}
 var facts int
 if err=conn.QueryRow("SELECT count(*) FROM access_facts").Scan(&facts);err!=nil||facts!=2{t.Fatalf("facts %d %v",facts,err)}
 count,err:=s.CountAccessEvents(ctx);if err!=nil||count!=1{t.Fatalf("raw count %d %v",count,err)}
 rows,err:=s.TailAccessLines(ctx,2);if err!=nil||len(rows)!=2||!strings.Contains(rows[1],"policy=region_policy"){t.Fatalf("tail %v %v",rows,err)}
 raw,err:=os.ReadFile(path);if err!=nil||string(raw)!=legacy{t.Fatal("legacy file rewritten")}
 if _,err=conn.Exec("CREATE TRIGGER reject_fact BEFORE INSERT ON access_facts BEGIN SELECT RAISE(ABORT,'test'); END");err!=nil{t.Fatal(err)}
 if err=s.WriteAccessBatch([]logstore.AccessEntry{entry});err==nil{t.Fatal("partial insert accepted")}
 count,err=s.CountAccessEvents(ctx);if err!=nil||count!=1{t.Fatal("raw event was partially committed")}
 select{case <-ch:t.Fatal("failed transaction was broadcast");default:}
}
