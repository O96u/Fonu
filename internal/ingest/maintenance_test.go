package ingest

import(
 "context"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/settings"
)

func TestRetentionAndClearPreserveIndependentAnalytics(t *testing.T){
 ctx:=context.Background();dir:=t.TempDir()
 conn,err:=db.Open(filepath.Join(dir,"test.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 store:=NewStore(conn);cfg:=settings.NewStore(conn)
 if err=cfg.SetMany(ctx,map[string]string{settings.KeyLogRetentionDays:"30",settings.KeyAnalyticsRetentionDays:"60"});err!=nil{t.Fatal(err)}
 path:=filepath.Join(dir,"access.log");now:=time.Now().UTC()
 old:=testAccessLine(now.AddDate(0,0,-35),1);fresh:=testAccessLine(now.Add(-time.Hour),2)
 if err=os.WriteFile(path,[]byte(old+fresh),0600);err!=nil{t.Fatal(err)}
 svc:=NewService(store,path,cfg,nil,nil,nil,nil);svc.importLegacyAccess(ctx);close(svc.backfillDone)
 if err=svc.MaintainRetention(ctx);err!=nil{t.Fatal(err)}
 raw,err:=os.ReadFile(path);if err!=nil||strings.Contains(string(raw),strings.TrimSpace(old))||!strings.Contains(string(raw),strings.TrimSpace(fresh)){t.Fatalf("legacy: %q %v",raw,err)}
 entry:=func(at time.Time)logstore.AccessEntry{return logstore.NormalizeNativeAccess(logstore.AccessEntry{Time:at.Format(time.RFC3339),Domain:"example.com",ServerPort:443,Method:"GET",Path:"/new",Status:200,ClientIP:"192.0.2.1"})}
 if err=svc.WriteAccessBatch([]logstore.AccessEntry{entry(now.Add(-time.Minute))});err!=nil{t.Fatal(err)}
 count:=func(table string)int{t.Helper();var n int;if err:=conn.QueryRow("SELECT count(*) FROM "+table).Scan(&n);err!=nil{t.Fatal(err)};return n}
 if count("access_facts")!=3{t.Fatal("analytics retention not independent")}
 if _,err=svc.ClearAccess(ctx,false);err!=nil{t.Fatal(err)}
 if count("access_events")!=0||count("access_facts")!=3{t.Fatal("clear removed independent analytics")}
 // Old queued requests may still contribute to preserved analytics, never raw history.
 if err=svc.WriteAccessBatch([]logstore.AccessEntry{entry(now.Add(-time.Minute))});err!=nil{t.Fatal(err)}
 if count("access_events")!=0||count("access_facts")!=4{t.Fatal("queued request reappeared in cleared history")}
 // A recreated legacy file must not be imported after a completed native migration.
 if err=os.WriteFile(path,[]byte(old+fresh),0600);err!=nil{t.Fatal(err)}
 restarted:=NewService(store,path,cfg,nil,nil,nil,nil);restarted.importLegacyAccess(ctx);close(restarted.backfillDone)
 if count("access_facts")!=4{t.Fatal("legacy stats were imported again")}
 if _,err=restarted.ClearAccess(ctx,true);err!=nil{t.Fatal(err)}
 if count("access_events")!=0||count("access_facts")!=0||count("access_minute_ip")!=0{t.Fatal("analytics clear incomplete")}
 if err=restarted.WriteAccessBatch([]logstore.AccessEntry{entry(now.Add(-time.Minute))});err!=nil{t.Fatal(err)}
 if count("access_events")!=0||count("access_facts")!=0{t.Fatal("queued data resurrected")}
 if err=restarted.WriteAccessBatch([]logstore.AccessEntry{entry(time.Now().Add(2*time.Second))});err!=nil{t.Fatal(err)}
 if count("access_events")!=1||count("access_facts")!=1{t.Fatal("new data not recorded")}
}
