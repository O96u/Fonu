package analytics

import (
 "context"
 "path/filepath"
 "testing"
 "time"

 "github.com/fonu/fonu/internal/awareness"
 "github.com/fonu/fonu/internal/db"
)

func TestRollingWindowsAndMetricDetails(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"rolling.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 now:=time.Date(2025,12,1,0,10,23,0,time.UTC)
 s:=New(conn,nil,nil)
 for _,tc:=range []struct{key,kind string;count int;duration time.Duration}{
 {awareness.Range1h,"minute",60,time.Hour},{awareness.Range24h,"hour",24,24*time.Hour},{awareness.Range7d,"rolling_day",7,7*24*time.Hour},
 }{
  p,_:=retainedPeriod(tc.key,now,time.UTC,30)
  if p.MaxBuckets!=tc.count||p.BucketKind!=tc.kind||p.End.Add(time.Second).Sub(p.Start)!=tc.duration{t.Fatalf("bad range %+v",p)}
 }
 p,_:=retainedPeriod("1h",now,time.UTC,30)
 for _,row:=range []struct{at time.Time;ip,kind string;status int}{
 {p.Start.Add(-time.Second),"8.8.8.9","access",200},
 {p.Start,"8.8.8.8","access",200},
 {p.Start.Add(time.Minute),"8.8.8.8","scan_suspected",404},
 {now,"1.1.1.1","blocked",403},
 {now.Add(time.Second),"9.9.9.9","access",200},
 }{if _,err=conn.Exec("INSERT INTO access_facts(ts,client_ip,kind,status) VALUES(?,?,?,?)",row.at.Format(time.RFC3339),row.ip,row.kind,row.status);err!=nil{t.Fatal(err)}}
 series,current,err:=s.querySeries(ctx,p,"");if err!=nil{t.Fatal(err)}
 if len(series.Labels)!=60||current!=59||series.Requests[0]!=1||series.Requests[1]!=1||series.Requests[59]!=1{t.Fatalf("minute series %+v",series)}
 kpi,funnel,err:=s.queryKPI(ctx,p.Start.Format(time.RFC3339),p.End.Format(time.RFC3339),"");if err!=nil{t.Fatal(err)}
 for metric,want:=range map[string]int{"requests":kpi.TotalRequests,"ips":kpi.UniqueIPs,"blocked":funnel.BlockedTotal,"scan":funnel.ScanSuspected}{
  detail,err:=s.Detail(ctx,"1h",metric,now,0,50);if err!=nil{t.Fatal(err)}
  if detail.Total!=want||len(detail.Rows)!=want{t.Fatalf("%s: %+v want %d",metric,detail,want)}
 }
 if kpi.TotalRequests!=3||kpi.UniqueIPs!=2||funnel.BlockedTotal!=1||funnel.ScanSuspected!=1{t.Fatalf("unexpected totals %+v %+v",kpi,funnel)}
 page,err:=s.Detail(ctx,"1h","requests",now,1,1);if err!=nil||page.Total!=3||len(page.Rows)!=1{t.Fatalf("pagination %+v %v",page,err)}
}
