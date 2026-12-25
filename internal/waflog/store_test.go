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
 if n,err:=s.CountFiltered(ctx,Filter{Keyword:"942100",IP:"192.0.2.10",Limit:1,Offset:1});err!=nil||n!=2{t.Fatalf("filtered total %d %v",n,err)}
 if n,err:=s.CountFiltered(ctx,Filter{Action:"block",ServiceID:1});err!=nil||n!=1{t.Fatalf("block total %d %v",n,err)}
 if n,err:=s.CountFiltered(ctx,Filter{ServiceID:2});err!=nil||n!=0{t.Fatalf("empty total %d %v",n,err)}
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

func TestDiagnosticRoundTripClearAndSummary(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"diag.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,nil)
 yes:=true
 event:=Event{ServiceID:7,ClientIP:"192.0.2.1",Method:"POST",RuleIDs:[]int{942290,949110},Action:"detect",Category:"sql_injection",Score:5,Threshold:5,ThresholdReached:&yes,WouldBlock:&yes,EffectiveMode:"detect",CRSVersion:"4.31.0",CorazaVersion:"3.8.1",ProfileID:"default",ProfileName:"默认防护",PolicyRevision:"abc",Reason:"inbound_threshold",InterruptRuleID:949110,Path:"/api/[已隐藏]",RequestID:"0123456789abcdef0123456789abcdef",Matches:[]Match{{RuleID:942290,Name:"MongoDB injection",Targets:[]Target{{Variable:"ARGS",Field:"q"}}}}}
 if !s.Record(event){t.Fatal("diagnostic event rejected")}
 if err=s.flush(ctx,[]Event{<-s.queue});err!=nil{t.Fatal(err)}
 rows,_,err:=s.Query(ctx,Filter{RuleID:942290,Limit:10})
 if err!=nil||len(rows)!=1{t.Fatalf("query: %+v %v",rows,err)}
 got:=rows[0]
 if got.Score!=5||got.Threshold!=5||got.ThresholdReached==nil||!*got.ThresholdReached||got.WouldBlock==nil||!*got.WouldBlock||got.EffectiveMode!="detect"||got.RequestID!=event.RequestID||got.CRSVersion!=event.CRSVersion||got.CorazaVersion!=event.CorazaVersion||got.ProfileID!=event.ProfileID||got.ProfileName!=event.ProfileName||got.PolicyRevision!=event.PolicyRevision||got.Reason!=event.Reason||got.InterruptRuleID!=event.InterruptRuleID||len(got.Matches)!=1||got.Matches[0].Targets[0].Field!="q"{t.Fatalf("round trip: %+v",got)}
 rows,_,err=s.Query(ctx,Filter{RuleID:94229,Limit:10});if err!=nil||len(rows)!=0{t.Fatal("rule filter must be exact")}
 legacy:=event;legacy.RuleIDs=[]int{901340};legacy.Score=-1;legacy.Threshold=0;legacy.ThresholdReached=nil;legacy.WouldBlock=nil;legacy.Matches=nil
 if !s.Record(legacy){t.Fatal("legacy fixture rejected")}
 if err=s.flush(ctx,[]Event{<-s.queue});err!=nil{t.Fatal(err)}
 now:=time.Now().UTC().Format(time.RFC3339)
 if _,err=conn.ExecContext(ctx,"INSERT INTO access_events(ts,client_ip,status,line,request_id,waf_inspected,waf_hit,waf_threshold_hit,waf_would_block,waf_score_known,waf_service_id) VALUES(?,?,?,?,?,?,?,?,?,?,?),(?,?,?,?,?,?,?,?,?,?,?)",now,event.ClientIP,200,"fixture",event.RequestID,1,1,1,1,1,7,now,event.ClientIP,200,"clean","",1,0,0,0,1,7);err!=nil{t.Fatal(err)}
 summary,err:=s.Summary24hForService(ctx,7)
 if err!=nil||summary.Detect!=1||summary.Inspected!=2||summary.InspectedHits!=1||summary.ThresholdHits!=1||summary.WouldBlockHits!=1||summary.ScoreKnown!=2{t.Fatalf("summary: %+v %v",summary,err)}
 if !s.Record(event){t.Fatal("queued fixture rejected")};queued:=<-s.queue
 if n,err:=s.Clear(ctx);err!=nil||n!=2{t.Fatalf("clear: %d %v",n,err)}
 if err=s.flush(ctx,[]Event{queued});err!=nil{t.Fatal(err)}
 if n,err:=s.Count(ctx);err!=nil||n!=0{t.Fatalf("old queued event resurrected: %d %v",n,err)}
 if !s.Record(event){t.Fatal("new event rejected")}
 if err=s.flush(ctx,[]Event{<-s.queue});err!=nil{t.Fatal(err)}
 if n,err:=s.Count(ctx);err!=nil||n!=1{t.Fatalf("new event missing: %d %v",n,err)}
 var count int;if err=conn.QueryRowContext(ctx,"SELECT COUNT(*) FROM access_events").Scan(&count);err!=nil||count!=2{t.Fatal("clear deleted access records")}
}

func TestReviewAndDualScoreRoundTrip(t *testing.T){
 ctx:=context.Background();conn,err:=db.Open(filepath.Join(t.TempDir(),"review.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,nil);score:=8;levels:=[4]int{5,3,0,0}
 if !s.Record(Event{ServiceID:1,ClientIP:"192.0.2.1",RuleIDs:[]int{911100,949110},Category:CategoryForRules([]int{911100,949110}),Action:"detect",Score:5,Paranoia:1,DetectionParanoia:2,DetectionScore:&score,LevelScores:&levels}){t.Fatal("record failed")}
 if err=s.flush(ctx,[]Event{<-s.queue});err!=nil{t.Fatal(err)}
 rows,_,err:=s.Query(ctx,Filter{Review:"unreviewed",Limit:10});if err!=nil||len(rows)!=1{t.Fatalf("%+v %v",rows,err)}
 got:=rows[0];if got.Category!="method_policy"||got.DetectionParanoia!=2||got.DetectionScore==nil||*got.DetectionScore!=8||got.LevelScores==nil||*got.LevelScores!=levels{t.Fatalf("diagnostics %+v",got)}
 if ok,err:=s.SetReview(ctx,got.ID,"false_positive");err!=nil||!ok{t.Fatalf("review %v %v",ok,err)}
 rows,_,err=s.Query(ctx,Filter{Review:"false_positive",Limit:10});if err!=nil||len(rows)!=1||rows[0].Action!="detect"||rows[0].Score!=5{t.Fatalf("review mutated decision %+v %v",rows,err)}
 if ok,err:=s.SetReview(ctx,got.ID,"");err!=nil||!ok{t.Fatalf("reset %v %v",ok,err)}
 if CategoryForRules([]int{949110,942290})!="sql_injection"||CategoryForRules([]int{200009})!="parser"||CategoryForRules([]int{100123})!="custom"{t.Fatal("incorrect categories")}
}

func TestReviewGroupsAndAtomicBatch(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"groups.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,nil);yes:=true
 event:=Event{ServiceID:7,Service:"Media",Domain:"example.test",Port:443,ClientIP:"192.0.2.1",Method:"GET",Path:"/api/[已隐藏]",RuleIDs:[]int{930130,949110},Matches:[]Match{{RuleID:930130,Name:"Restricted file access",Targets:[]Target{{Variable:"REQUEST_FILENAME"}}}},Action:"detect",WouldBlock:&yes,PolicyRevision:"v1"}
 for i:=0;i<4;i++{e:=event;if i==2{e.PolicyRevision="v2"};if i==3{e.ServiceID=8};if !s.Record(e){t.Fatal("record")}}
 if err=s.flush(ctx,[]Event{<-s.queue,<-s.queue,<-s.queue,<-s.queue});err!=nil{t.Fatal(err)}
 groups,err:=s.ReviewGroups24h(ctx);if err!=nil||len(groups.Groups)!=3||groups.Groups[0].Count!=2||groups.Groups[0].WouldBlock!=2||groups.Groups[0].SourceIPs!=1||groups.Groups[0].FirstAtMS<=0||groups.Groups[0].LastAtMS<groups.Groups[0].FirstAtMS{t.Fatalf("groups %+v %v",groups,err)}
 filter:=Filter{GroupID:groups.Groups[0].SampleID,Limit:20,From:groups.From,To:groups.To}
 rows,_,err:=s.Query(ctx,filter);if err!=nil||len(rows)!=2{t.Fatalf("group members %+v %v",rows,err)}
 ids:=[]int64{rows[0].ID,rows[1].ID}
 if _,err=s.SetReviews(ctx,[]int64{ids[0],999999},"false_positive");err==nil{t.Fatal("partial update accepted")}
 rows,_,err=s.Query(ctx,filter);if err!=nil||rows[0].Review!=""{t.Fatal("batch was not atomic")}
 if n,err:=s.SetReviews(ctx,ids,"false_positive");err!=nil||n!=2{t.Fatalf("batch: %d %v",n,err)}
 groups,err=s.ReviewGroups24h(ctx);if err!=nil||groups.Groups[0].FalsePositive!=2||groups.Groups[0].Unreviewed!=0{t.Fatalf("reviewed groups %+v %v",groups,err)}
 if n,err:=s.CountFiltered(ctx,Filter{Review:"unreviewed"});err!=nil||n!=2{t.Fatalf("unrelated events changed %d %v",n,err)}
}

func TestFullReviewWindow(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"window.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,nil);yes:=true
 var events []Event
 for i:=0;i<34;i++{
  e:=Event{ServiceID:1,Method:"POST",Path:"/api",ClientIP:"192.0.2.1",Action:"detect",WouldBlock:&yes,RuleIDs:[]int{930120,930120,949110},RequestID:"0123456789abcdef0123456789abcdef",Matches:[]Match{{RuleID:930120,Targets:[]Target{{Variable:"ARGS",Field:"[已隐藏]",Tag:HiddenTag(string(rune('a'+i)))}}}}}
  if i==0{e.Action="whitelist"}
  if i==1{e.WouldBlock=nil}
  if !s.Record(e){t.Fatal("record")}
  events=append(events,<-s.queue)
 }
 if err=s.flush(ctx,events);err!=nil{t.Fatal(err)}
 g,err:=s.ReviewGroups24h(ctx)
 if err!=nil||len(g.Groups)!=30||!g.HasMore||g.Total!=34||g.Pending!=32||g.Predicted!=32||g.Unknown!=1||g.RuleCounts[930120]!=34||g.RuleCounts[949110]!=0||g.Groups[0].SampleRequestID!=events[0].RequestID{t.Fatalf("unexpected window: %+v %v",g,err)}
 totals,err:=s.ReviewTotals24h(ctx)
 if err!=nil||totals.Total!=g.Total||totals.RuleCounts[930120]!=34||len(totals.Groups)!=0{t.Fatal("invalid totals",err)}
 target:=Target{Tag:HiddenTag("unknown"),Variable:"ARGS"}
 if scopeTag(1,target)==scopeTag(2,target)||scopeTag(1,target)!=scopeTag(1,target){t.Fatal("invalid field isolation")}
}

func TestReviewGroupsSeparateVersions(t *testing.T) {
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"versions.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 s:=New(conn,nil)
 var events []Event
 for _,v:=range [][2]string{{"3.8.1","4.31.0"},{"3.9.0","4.31.0"},{"3.9.0","4.32.0"},{"3.9.0","4.32.0"}}{
  if !s.Record(Event{ServiceID:1,Method:"GET",Path:"/api",Action:"detect",ClientIP:"192.0.2.1",RuleIDs:[]int{930130},CorazaVersion:v[0],CRSVersion:v[1]}){t.Fatal("record")}
  events=append(events,<-s.queue)
 }
 if err=s.flush(ctx,events);err!=nil{t.Fatal(err)}
 g,err:=s.ReviewGroups24h(ctx)
 if err!=nil||len(g.Groups)!=3||g.Groups[0].Count!=2||g.Total!=4{t.Fatalf("version groups %+v %v",g,err)}
}
