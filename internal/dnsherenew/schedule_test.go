package dnsherenew

import ("testing";"time";"context";"path/filepath";"github.com/fonu/fonu/internal/db";"github.com/fonu/fonu/internal/settings";"github.com/fonu/fonu/internal/scheduler")
func TestScheduledTimePreservesConfiguredTimezone(t *testing.T){
 loc:=time.FixedZone("UTC+8",8*3600)
 want:=time.Date(2026,12,4,0,0,0,0,time.UTC)
 for _,raw:=range []string{"2026-12-04 08:00:00","2026-12-04T00:00:00Z"}{
  got,ok:=parseScheduledTime(raw,loc)
  if !ok||!got.Equal(want){t.Fatalf("%s: %v",raw,got)}
 }
}

func TestDomainToggleReschedulesAndWorkerHonorsAccountSwitch(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"test.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=settings.NewStore(conn);s:=NewService(store,nil,nil)
 future:=time.Now().Add(7*24*time.Hour).UTC().Format(time.RFC3339)
 if err=s.saveRecords(ctx,[]accountRecord{{ID:"enabled",AutoRenew:true,NextCheckAt:future},{ID:"disabled",AutoRenew:false,NextCheckAt:future}});err!=nil{t.Fatal(err)}
 if err=s.SetDomainAutoRenew(ctx,"example.test",false);err!=nil{t.Fatal(err)}
 if err=s.SetDomainAutoRenew(ctx,"example.test",true);err!=nil{t.Fatal(err)}
 rows,err:=s.loadRecords(ctx);if err!=nil||rows[0].NextCheckAt!=""||rows[1].NextCheckAt!=future{t.Fatalf("schedule: %+v %v",rows,err)}
 result:=make(chan error,1)
 worker:=scheduler.New(scheduler.Job{Name:"dnshe",Interval:time.Hour,RunErr:func(ctx context.Context)error{err:=s.TickErr(ctx);select{case result<-err:default:};return err}})
 worker.Start(ctx)
 select{case err=<-result:if err==nil{t.Fatal("missing credentials reported successful")};case <-time.After(3*time.Second):t.Fatal("scheduler did not run")}
 rows,err=s.loadRecords(ctx);if err!=nil||rows[0].LastRunAt==""||rows[0].LastRunInfo==""||rows[1].LastRunAt!=""{t.Fatalf("worker result: %+v %v",rows,err)}
 cancel();wait,stop:=context.WithTimeout(context.Background(),time.Second);defer stop();if err=worker.Wait(wait);err!=nil{t.Fatal(err)}
}
