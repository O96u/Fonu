package waflog

import(
 "context"
 "path/filepath"
 "testing"
 "time"
 "github.com/fonu/fonu/internal/db"
 "github.com/fonu/fonu/internal/settings"
)
func TestStoreFiltersAndRetention(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"waf.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,settings.NewStore(conn))
 for _,action:=range []string{"detect","block"}{
  if !s.Record(Event{ServiceID:1,Service:"Media",ClientIP:"192.0.2.10",Method:"GET",RuleIDs:[]int{942100,942100},Action:action,Category:"sql_injection"}){t.Fatal("valid event rejected")}
 }
 if s.Record(Event{ServiceID:1,ClientIP:"not-an-ip",RuleIDs:[]int{1},Action:"block"}){t.Fatal("invalid event accepted")}
 events:=[]Event{<-s.queue,<-s.queue}
 old:=events[0];old.Time=time.Now().AddDate(0,0,-40);events=append(events,old)
 if err=s.flush(ctx,events);err!=nil{t.Fatal(err)}
 rows,more,err:=s.Query(ctx,Filter{Keyword:"942100",IP:"192.0.2.10",Limit:1})
 if err!=nil||!more||len(rows)!=1||len(rows[0].RuleIDs)!=1{t.Fatalf("rows=%+v more=%v error=%v",rows,more,err)}
 rows,more,err=s.Query(ctx,Filter{Action:"block",Limit:20})
 if err!=nil||more||len(rows)!=1||rows[0].Action!="block"{t.Fatalf("%+v %v %v",rows,more,err)}
 if err=s.prune(ctx);err!=nil{t.Fatal(err)}
 count,err:=s.Count(ctx);if err!=nil||count!=2{t.Fatalf("count=%d error=%v",count,err)}
 rows,more,err=s.Query(ctx,Filter{ServiceID:2,Limit:20});if err!=nil||more||len(rows)!=0{t.Fatalf("wrong service: %+v %v",rows,err)}
 rows,more,err=s.Query(ctx,Filter{ServiceID:1,Limit:20});if err!=nil||more||len(rows)!=2{t.Fatalf("service query: %+v %v",rows,err)}
}

func TestPreviewEventsAreExplicitlyMarked(t *testing.T){
 s:=New(nil,nil)
 e:=Event{ServiceID:0,ClientIP:"127.0.0.1",RuleIDs:[]int{942100},Action:"block",Score:-1}
 if s.Record(e){t.Fatal("normal event accepted without service")}
 if !s.RecordPreview(e){t.Fatal("preview event rejected")}
 got:=<-s.queue
 if got.ServiceID!=0||got.Service!="原生网关测试"||got.Score!=-1{t.Fatalf("%+v",got)}
}

func TestSummarySeparatesPreview(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"waf.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,settings.NewStore(conn))
 for _,action:=range []string{"detect","block"}{
  if !s.Record(Event{ServiceID:1,ClientIP:"192.0.2.1",RuleIDs:[]int{942100,942200},Category:"sql_injection",Action:action,Score:-1}){t.Fatal("event rejected")}
 }
 if !s.RecordPreview(Event{ClientIP:"127.0.0.1",RuleIDs:[]int{942100},Action:"block",Category:"sql_injection"}){t.Fatal("preview rejected")}
 events:=[]Event{<-s.queue,<-s.queue,<-s.queue}
 old:=events[0];old.Time=time.Now().Add(-48*time.Hour);events=append(events,old)
 if err=s.flush(ctx,events);err!=nil{t.Fatal(err)}
 result,err:=s.Summary24h(ctx)
 if err!=nil||result.Detect!=1||result.Block!=1||result.Preview!=1||len(result.Categories)!=1||result.Categories[0].Count!=2{t.Fatalf("%+v %v",result,err)}
 var detects,blocks int;for _,b:=range result.Trend{detects+=b.Detect;blocks+=b.Block};if len(result.Trend)!=6||detects!=result.Detect||blocks!=result.Block{t.Fatalf("trend mismatch: %+v",result)}
 result,err=s.Summary24hForService(ctx,1);if err!=nil||result.Detect!=1||result.Block!=1||result.Preview!=0{t.Fatalf("service summary: %+v %v",result,err)}
 result,err=s.Summary24hForService(ctx,2);if err!=nil||result.Detect+result.Block+result.Preview!=0{t.Fatalf("wrong service summary: %+v %v",result,err)}
}

func TestWhitelistEventsAreSeparateFromAttackStatistics(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"waf.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,settings.NewStore(conn))
 for _,action:=range []string{"detect","block","whitelist"}{
  if !s.Record(Event{ServiceID:1,ClientIP:"192.0.2.1",RuleIDs:[]int{942100},Category:"sql_injection",Action:action,Score:-1}){t.Fatal("event rejected")}
 }
 if err=s.flush(ctx,[]Event{<-s.queue,<-s.queue,<-s.queue});err!=nil{t.Fatal(err)}
 for _,action:=range []string{"detect","block","whitelist"}{
  rows,_,err:=s.Query(ctx,Filter{Action:action,Limit:10})
  if err!=nil||len(rows)!=1||rows[0].Action!=action{t.Fatalf("%s: %+v %v",action,rows,err)}
 }
 out,err:=s.Summary24h(ctx)
 if err!=nil||out.Whitelist!=1||out.Detect!=1||out.Block!=1||len(out.Categories)!=1||out.Categories[0].Count!=2{t.Fatalf("%+v %v",out,err)}
 count:=0;for _,b:=range out.Trend{count+=b.Whitelist};if count!=1{t.Fatal("whitelist trend missing")}
}
