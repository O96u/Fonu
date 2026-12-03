package ingest

import (
 "context"
 "fmt"
 "path/filepath"
 "os"
 "strconv"
 "sync"
 "sync/atomic"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/logstore"
)

func TestConcurrentAccessRetentionSoak(t *testing.T){
 seconds,err:=strconv.Atoi(os.Getenv("FONU_SQLITE_SOAK_SECONDS"))
 if err!=nil||seconds<=0{t.Skip("set FONU_SQLITE_SOAK_SECONDS")}
 if seconds>1800{t.Fatal("soak capped at 1800 seconds")}
 ctx:=context.Background()
 dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"soak.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=NewStore(conn);svc:=NewService(store,filepath.Join(dir,"legacy.log"),nil,nil,nil,nil,nil)
 now:=time.Now().UTC();cutoff:=now.Add(-24*time.Hour)
 entry:=func(at time.Time)logstore.AccessEntry{return logstore.NormalizeNativeAccess(logstore.AccessEntry{Time:at.Format(time.RFC3339),Domain:"example.com",ServerPort:443,Method:"GET",Path:"/soak",Status:200,ClientIP:"192.0.2.1"})}
 // Continuously delete old entries while preserving every fresh entry.
 run,cancel:=context.WithTimeout(ctx,time.Duration(seconds)*time.Second);defer cancel()
 failures:=make(chan error,3);var wg sync.WaitGroup;var fresh,queries,purges atomic.Int64
 task:=func(fn func()error,delay time.Duration){
  wg.Add(1);go func(){defer wg.Done();for run.Err()==nil{
   if e:=fn();e!=nil{failures<-e;cancel();return}
   select{case <-run.Done():return;case <-time.After(delay):}
  }}()
 }
 task(func()error{
  rows:=make([]logstore.AccessEntry,32)
  for i:=range rows{at:=now;if i%2==0{at=now.Add(-48*time.Hour)};rows[i]=entry(at)}
  if e:=svc.WriteAccessBatch(rows);e!=nil{return e};fresh.Add(16);return nil
 },25*time.Millisecond)
 task(func()error{
  if e:=store.PurgeAccessEvents(ctx,cutoff);e!=nil{return e}
  if _,e:=store.PurgeBefore(ctx,cutoff);e!=nil{return e};purges.Add(1);return nil
 },100*time.Millisecond)
 task(func()error{
  var n int64
  if e:=conn.QueryRowContext(ctx,"SELECT count(*) FROM access_facts WHERE ts>=?",cutoff.Format(time.RFC3339)).Scan(&n);e!=nil{return e}
  queries.Add(1);return nil
 },50*time.Millisecond)
 wg.Wait();close(failures);for e:=range failures{t.Error(e)}
 if t.Failed(){return}
 if err=store.PurgeAccessEvents(ctx,cutoff);err!=nil{t.Fatal(err)}
 if _,err=store.PurgeBefore(ctx,cutoff);err!=nil{t.Fatal(err)}
 raw,err:=svc.CountAccessEvents(ctx);if err!=nil{t.Fatal(err)}
 var facts int64
 if err=conn.QueryRowContext(ctx,"SELECT count(*) FROM access_facts").Scan(&facts);err!=nil{t.Fatal(err)}
 var integrity string
 if err=conn.QueryRowContext(ctx,"PRAGMA quick_check").Scan(&integrity);err!=nil{t.Fatal(err)}
 t.Logf("sqlite soak: fresh=%d raw=%d facts=%d queries=%d purges=%d integrity=%s",fresh.Load(),raw,facts,queries.Load(),purges.Load(),integrity)
 if fresh.Load()==0||queries.Load()==0||purges.Load()==0||int64(raw)!=fresh.Load()||facts!=fresh.Load()||integrity!="ok"{t.Fatal(fmt.Sprintf("retention consistency failed: %d %d %d %s",fresh.Load(),raw,facts,integrity))}
}
