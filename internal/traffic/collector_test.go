package traffic

import (
	"testing"
 "context"
 "path/filepath"
 "github.com/fonu/fonu/internal/db"
	"time"

	"github.com/fonu/fonu/internal/proxy"
)

func TestCollectorAttributesConnectionsByHostAndPort(t *testing.T) {
	c := NewCollector(nil, "", nil)
	now := time.Now()
	line6893 := "2026-09-17T08:30:00+08:00 xxx.com 6893 GET /login 200 0.010 218.88.23.20 192.168.8.3:6893 100 200"
	line8443 := "2026-09-17T08:30:01+08:00 xxx.com 8443 GET / 200 0.010 218.88.23.20 192.168.8.3:8443 100 200"

	c.ingestLine(line6893, true)
	c.ingestLine(line8443, true)

	rules := []proxy.Rule{
		{
			ID:         1,
			ListenPort: 6893,
			Hosts:      []proxy.Host{{Hostname: "xxx.com"}},
		},
		{
			ID:         2,
			ListenPort: 8443,
			Hosts:      []proxy.Host{{Hostname: "xxx.com"}},
		},
	}

	stats := c.SnapshotForRules(rules)
	if len(stats) != 2 {
		t.Fatalf("expected 2 stats, got %d", len(stats))
	}
	byID := map[int64]RuleTraffic{}
	for _, s := range stats {
		byID[s.RuleID] = s
	}
	if byID[1].Connections != 1 {
		t.Fatalf("rule 6893 connections=%d want 1", byID[1].Connections)
	}
	if byID[2].Connections != 1 {
		t.Fatalf("rule 8443 connections=%d want 1", byID[2].Connections)
	}
	_ = now
}

func TestEndpointKeyIncludesPort(t *testing.T) {
	if got := EndpointKey("XXX.com", 6893); got != "xxx.com:6893" {
		t.Fatalf("got %q", got)
	}
}

func TestCollectorWaitAndFlush(t *testing.T){
 conn,err:=db.Open(filepath.Join(t.TempDir(),"traffic.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err:=db.Migrate(context.Background(),conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 c:=NewCollector(conn,"",nil)
 if err:=c.Start(ctx);err!=nil{t.Fatal(err)};if err:=c.Start(ctx);err!=nil{t.Fatal(err)}
 cancel()
 wait,stop:=context.WithTimeout(context.Background(),3*time.Second);defer stop()
 if err:=c.Wait(wait);err!=nil{t.Fatal(err)}
 c.ingestLine("2026-09-17T08:30:00+08:00 example.com 6893 GET / 200 0.010 8.8.8.8 192.168.8.3:6893 100 200",true)
 if err:=c.Flush(wait);err!=nil{t.Fatal(err)}
 totals,err:=c.store.LoadTotals(wait);if err!=nil{t.Fatal(err)}
 got:=totals[EndpointKey("example.com",6893)]
 if got.Upload!=100||got.Download!=200{t.Fatalf("final totals=%+v",got)}
}

func TestNativeCheckpointRecoveryAndFailedWrite(t *testing.T){
 ctx:=context.Background()
 conn,err:=db.Open(filepath.Join(t.TempDir(),"traffic.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 if err=db.Migrate(ctx,conn,filepath.Join("..","..","migrations"));err!=nil{t.Fatal(err)}
 key:=EndpointKey("example.com",6893)
 if err=NewStore(conn).SaveTotals(ctx,map[string]hostTotals{key:{Upload:1000,Download:2000}});err!=nil{t.Fatal(err)}
 running,cancel:=context.WithCancel(ctx);defer cancel()
 c:=NewCollector(conn,"",nil);c.SetNativeLive()
 if err=c.Start(running);err!=nil{t.Fatal(err)}
 r:=proxy.Rule{ID:1,ListenPort:6893,Hosts:[]proxy.Host{{Hostname:"example.com"}}}
 c.ObserveNativeBytes("example.com",6893,"192.0.2.1",300,400)
 failedCtx,stop:=context.WithCancel(ctx);stop()
 if err=c.Flush(failedCtx);err==nil{t.Fatal("expected checkpoint failure")}
 s:=c.SnapshotAll([]proxy.Rule{r})
 if !s.PersistenceFailed||s.Total.UploadTotal!=1300||s.Total.DownloadTotal!=2400{t.Fatalf("lost dirty totals: %+v",s)}
 if err=c.Flush(ctx);err!=nil{t.Fatal(err)}
 if err=c.Flush(ctx);err!=nil{t.Fatal(err)}
 if c.SnapshotAll([]proxy.Rule{r}).PersistenceFailed{t.Fatal("failure not cleared")}
 c.ObserveNativeBytes("example.com",6893,"192.0.2.1",7,9)
 cancel()
 if err=c.Wait(ctx);err!=nil{t.Fatal(err)}
 if err=c.Flush(ctx);err!=nil{t.Fatal(err)}
 nextCtx,nextStop:=context.WithCancel(ctx);defer nextStop()
 next:=NewCollector(conn,"",nil);next.SetNativeLive()
 if err=next.Start(nextCtx);err!=nil{t.Fatal(err)}
 s=next.SnapshotAll([]proxy.Rule{r})
 if s.Total.UploadTotal!=1307||s.Total.DownloadTotal!=2409{t.Fatalf("restart totals: %+v",s)}
 nextStop();if err=next.Wait(ctx);err!=nil{t.Fatal(err)}
}

func TestCheckpointLoadFailureDoesNotStartCollector(t *testing.T){
 conn,err:=db.Open(filepath.Join(t.TempDir(),"missing-schema.db"));if err!=nil{t.Fatal(err)};defer conn.Close()
 c:=NewCollector(conn,"",nil);c.SetNativeLive()
 if err=c.Start(context.Background());err==nil{t.Fatal("missing schema must not silently discard historical totals")}
 if err=c.Wait(context.Background());err!=nil{t.Fatal(err)}
 c.ObserveNativeBytes("example.com",6893,"192.0.2.1",1,2)
 if err=c.Flush(context.Background());err==nil{t.Fatal("must not persist without historical checkpoint")}
}
