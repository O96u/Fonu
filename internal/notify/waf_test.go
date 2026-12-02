package notify
import("context";"path/filepath";"strings";"testing";"sync";"time";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/settings")
func TestWAFWindowSurvivesRestart(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"waf-notice.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 st:=settings.NewStore(conn);s:=New(st,nil,nil,conn)
 for i:=0;i<3;i++{s.ObserveWAF(ctx,1,"service","8.8.8.8","threshold",true,false)}
 if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 box,err:=s.Inbox(ctx);if err!=nil||len(box.Rows)!=1{t.Fatalf("first %+v %v",box,err)}
 if _,err=conn.Exec("UPDATE notification_waf_window SET due_at=0");err!=nil{t.Fatal(err)}
 s=New(st,nil,nil,conn);if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||len(box.Rows)!=2||!strings.Contains(box.Rows[0].Detail,"新增拒绝 2 次"){t.Fatalf("summary %+v %v",box,err)}
 if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 box,err=s.Inbox(ctx);if err!=nil||len(box.Rows)!=2{t.Fatalf("duplicate %+v %v",box,err)}
}

func TestWAFConcurrentAggregation(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"waf-batch.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(settings.NewStore(conn),nil,nil,conn)
 var wg sync.WaitGroup
 for i:=0;i<200;i++{wg.Add(1);go func(){defer wg.Done();s.ObserveWAF(ctx,1,"svc","8.8.8.8","threshold",true,false)}()}
 wg.Wait()
 var rows int
 if err=conn.QueryRow("SELECT COUNT(*) FROM notification_waf_window").Scan(&rows);err!=nil||rows!=0{t.Fatalf("request wrote summary %d %v",rows,err)}
 if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 var count int
 if err=conn.QueryRow("SELECT count FROM notification_waf_window WHERE service_id=1").Scan(&count);err!=nil||count!=199{t.Fatalf("batch count %d %v",count,err)}
 if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 if err=conn.QueryRow("SELECT count FROM notification_waf_window WHERE service_id=1").Scan(&count);err!=nil||count!=199{t.Fatalf("duplicate batch %d %v",count,err)}
}
func TestWAFBatchRetryMerge(t *testing.T){
 s:=New(nil,nil,nil)
 s.wafPending=map[int64]wafPendingEvent{1:{id:1,count:3,firstIP:"old",ip:"old"}}
 batch,_,_:=s.takeWAFBatch()
 s.wafPending[1]=wafPendingEvent{id:1,count:4,firstIP:"new",ip:"new"}
 s.restoreWAFBatch(batch,nil)
 got:=s.wafPending[1]
 if got.count!=7||got.firstIP!="old"||got.ip!="new"{t.Fatalf("retry lost events %+v",got)}
}

func TestWAFWorkerWakesAndPersists(t *testing.T){
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"waf-worker.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(settings.NewStore(conn),nil,nil,conn)
 s.ObserveWAF(ctx,1,"svc","8.8.8.8","threshold",true,false)
 if len(s.wafWake)!=1{t.Fatal("pending events did not wake worker")}
 workerCtx,stop:=context.WithCancel(ctx);done:=make(chan struct{})
 go func(){defer close(done);s.RunWAFNotices(workerCtx)}()
 defer func(){stop();<-done}()
 ticker:=time.NewTicker(20*time.Millisecond);defer ticker.Stop()
 for {
  var n int
  err=conn.QueryRowContext(ctx,"SELECT count(*) FROM notification_waf_window WHERE service_id=1").Scan(&n)
  if err==nil&&n==1{return}
  select{case <-ctx.Done():t.Fatalf("worker did not persist: %v",err);case <-ticker.C:}
 }
}

func TestWAFWakeDoesNotExpireWindows(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"waf-expiry.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(settings.NewStore(conn),nil,nil,conn)
 for i:=0;i<3;i++{s.ObserveWAF(ctx,1,"svc","8.8.8.8","threshold",true,false)}
 if err=s.flushWAFNotices(ctx,false);err!=nil{t.Fatal(err)}
 if _,err=conn.Exec("UPDATE notification_waf_window SET due_at=0");err!=nil{t.Fatal(err)}
 s.ObserveWAF(ctx,2,"other","8.8.4.4","threshold",true,false)
 if err=s.flushWAFNotices(ctx,false);err!=nil{t.Fatal(err)}
 var n int
 if err=conn.QueryRow("SELECT count FROM notification_waf_window WHERE service_id=1").Scan(&n);err!=nil||n!=2{t.Fatalf("wake unexpectedly expired window: %d %v",n,err)}
 if err=s.FlushWAFNotices(ctx);err!=nil{t.Fatal(err)}
 if err=conn.QueryRow("SELECT count FROM notification_waf_window WHERE service_id=1").Scan(&n);err!=nil||n!=0{t.Fatalf("periodic flush did not expire window: %d %v",n,err)}
}
