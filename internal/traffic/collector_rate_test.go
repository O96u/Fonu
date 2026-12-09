package traffic

import (
	"testing"
 "time"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/logstore"
)
func TestHighRateSamplesPreserveBytes(t *testing.T){
	c:=NewCollector(nil,"",nil)
	for i:=0;i<1000;i++{c.ingestEntry(logstore.AccessEntry{Domain:"test.example.com",ServerPort:8080,RequestLength:100,BytesSent:200},true)}
	r:=proxy.Rule{ID:1,ListenPort:8080,Hosts:[]proxy.Host{{Hostname:"test.example.com"}}}
	s:=c.SnapshotForRules([]proxy.Rule{r})[0]
	if s.UploadTotal!=100000||s.DownloadTotal!=200000||s.UploadRate!=20000||s.DownloadRate!=40000{t.Fatalf("unexpected traffic: %+v",s)}
}

func TestNativeLiveSamplesAreNotCountedTwice(t *testing.T){
 c:=NewCollector(nil,"",nil);c.SetNativeLive()
 r:=proxy.Rule{ID:1,ListenPort:8080,Hosts:[]proxy.Host{{Hostname:"test.example.com"}}}
 c.ObserveNativeBytes("test.example.com",8080,"192.0.2.3",1000,2000)
 first:=c.SnapshotForRules([]proxy.Rule{r})[0]
 if first.UploadRate!=200||first.DownloadRate!=400||first.UploadTotal!=1000||first.DownloadTotal!=2000||first.Connections!=1{t.Fatalf("during transfer: %+v",first)}
 c.ingestEntry(logstore.AccessEntry{Domain:"test.example.com",ServerPort:8080,ClientIP:"192.0.2.3",RequestLength:1000,BytesSent:2000},true)
 final:=c.SnapshotForRules([]proxy.Rule{r})[0]
 if final.UploadTotal!=1000||final.DownloadTotal!=2000||final.UploadRate!=200||final.DownloadRate!=400{t.Fatalf("completed: %+v",final)}
}

func TestNativeTrafficDoesNotDependOnCompletionLogs(t *testing.T){
 c:=NewCollector(nil,"",nil);c.SetNativeLive()
 r:=proxy.Rule{ID:1,ListenPort:8080,Hosts:[]proxy.Host{{Hostname:"test.example.com"}}}
 for i:=0;i<100;i++{c.ObserveNativeBytes("test.example.com",8080,"192.0.2.3",17,4096)}
 // No completion log (e.g. SSE, filtered path or failed log transaction).
 s:=c.SnapshotAll([]proxy.Rule{r})
 if s.Total.UploadTotal!=1700||s.Total.DownloadTotal!=409600||s.Rules[0].DownloadTotal!=409600{t.Fatalf("live totals: %+v",s)}
 c.ingestEntry(logstore.AccessEntry{Domain:"test.example.com",ServerPort:8080,RequestLength:1700,BytesSent:409600},true)
 c.ingestEntry(logstore.AccessEntry{Domain:"test.example.com",ServerPort:8080,RequestLength:1700,BytesSent:409600},true)
 if s=c.SnapshotAll([]proxy.Rule{r});s.Total.UploadTotal!=1700||s.Total.DownloadTotal!=409600{t.Fatalf("duplicated logs: %+v",s)}
 c.ObserveNativeBytes("test.example.com",8080,"192.0.2.3",-1,100)
 if s=c.SnapshotAll([]proxy.Rule{r});s.Total.DownloadTotal!=409600{t.Fatalf("invalid sample: %+v",s)}
}

func TestFiveMinuteHistoryRetainsCompletedBuckets(t *testing.T){
 c:=NewCollector(nil,"",nil)
 now:=time.Date(2026,12,9,14,50,5,0,time.UTC)
 end:=now.Truncate(historyBucket)
 c.historySince=end.Add(-2*historyBucket)
 r:=proxy.Rule{ID:1,ListenPort:8080,Hosts:[]proxy.Host{{Hostname:"test.example.com"}}}
 st:=c.ensureHost(EndpointKey("test.example.com",8080))
 c.addSample(st,end.Add(-6*time.Minute),9000,9000)
 c.addSample(st,end.Add(-historyBucket+time.Second),1000,2000)
 c.addSample(st,end.Add(-historyBucket+2*time.Second),500,1000)
 c.addSample(st,end.Add(time.Second),1000,1000)
 c.pruneHost(st,now)
 if len(st.history)!=2{t.Fatalf("retention: %+v",st.history)}
 eps:=r.Endpoints()
 history:=c.historyLocked(r.ID,append(eps,eps...),now)
 if len(history.Points)!=historyBuckets||history.RuleID!=r.ID{t.Fatalf("history: %+v",history)}
 p:=history.Points
 if p[27].UploadRate!=nil||p[27].DownloadRate!=nil{t.Fatal("pre-start bucket must be unknown")}
 if p[28].UploadRate==nil||*p[28].UploadRate!=0||p[28].DownloadRate==nil||*p[28].DownloadRate!=0{t.Fatal("known idle bucket must be zero")}
 if p[29].UploadRate==nil||*p[29].UploadRate!=150||p[29].DownloadRate==nil||*p[29].DownloadRate!=300{t.Fatalf("unexpected completed bucket: %+v",p[29])}
 if p[29].At!=end.Format(time.RFC3339){t.Fatalf("unexpected bucket time: %s",p[29].At)}
 c.pruneHost(st,now.Add(6*time.Minute))
 if len(st.history)!=0{t.Fatal("expired history retained")}
}
