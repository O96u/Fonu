package traffic

import (
	"testing"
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
