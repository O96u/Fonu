package traffic

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/ingest"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/proxy"
)

const (
	rateWindow       = 5 * time.Second
	activeWindow     = 65 * time.Second
	persistInterval  = 10 * time.Second
	sampleBucket = 250 * time.Millisecond
 historyBucket = 10 * time.Second
 historyBuckets = 30
)

type RuleTraffic struct {
	RuleID       int64   `json:"rule_id"`
	UploadTotal  int64   `json:"upload_total"`
	DownloadTotal int64  `json:"download_total"`
	UploadRate   float64 `json:"upload_rate"`
	DownloadRate float64 `json:"download_rate"`
	Connections  int     `json:"connections"`
}

type ClientConn struct {
	IP       string `json:"ip"`
	LastSeen string `json:"last_seen"`
}

type Collector struct {
	store  *Store
	notify *notify.Service

	mu    sync.RWMutex
	hosts map[string]*hostState
 nativeLive bool
 historySince time.Time
 startOnce sync.Once
 startErr error
 persistMu sync.Mutex
 checkpointReady bool // guarded by persistMu
 persistenceFailed bool
 done chan struct{}
}

type hostState struct {
	persistedUpload int64
	persistedDownload int64
	uploadTotal   int64
	downloadTotal int64
	clients       map[string]time.Time
	samples       []sample
 history       []sample
}

type sample struct {
	at   time.Time
	up   int64
	down int64
}

func NewCollector(db *sql.DB, _ string, notifySvc *notify.Service) *Collector {
	return &Collector{
		store:  NewStore(db),
		notify: notifySvc,
		hosts:  map[string]*hostState{},
 done:make(chan struct{}),
 historySince:time.Now(),
	}
}

func (c *Collector) AttachIngest(ingestSvc interface{ OnLine(h ingest.LineHandler) }) {
	if ingestSvc == nil {
		return
	}
	ingestSvc.OnLine(func(p ingest.ParsedLine) {
		c.ingestEntry(p.Entry, true)
	})
}

// Restore the previous checkpoint before starting the production gateway.
func (c *Collector) Start(ctx context.Context) error {
 c.startOnce.Do(func(){
  c.persistMu.Lock()
  defer c.persistMu.Unlock()
  loadCtx,cancel:=context.WithTimeout(ctx,10*time.Second)
  defer cancel()
  var totals map[string]hostTotals
  c.startErr=db.RetryBusy(loadCtx,func(ctx context.Context)error{
   var err error
   totals,err=c.store.LoadTotals(ctx)
   return err
  })
  if c.startErr!=nil{
   close(c.done)
   return
  }
  c.mu.Lock()
  for host,t:=range totals{
   st:=c.ensureHost(host)
   st.uploadTotal+=t.Upload
   st.downloadTotal+=t.Download
   st.persistedUpload=t.Upload
   st.persistedDownload=t.Download
  }
  c.mu.Unlock()
  c.checkpointReady=true
  go func(){defer close(c.done);c.persistLoop(ctx)}()
 })
 return c.startErr
}

func(c *Collector) Wait(ctx context.Context)error{
 select{case <-c.done:return nil;case <-ctx.Done():return ctx.Err()}
}

// Flush is called after the gateway and ingest producers have stopped.
func(c *Collector) Flush(ctx context.Context)error{return c.persist(ctx)}

func (c *Collector) persistLoop(ctx context.Context) {
	ticker := time.NewTicker(persistInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			finalCtx,cancel:=context.WithTimeout(context.Background(),3*time.Second)
 if err:=c.persist(finalCtx);err!=nil{slog.Warn("traffic final checkpoint failed","module","TRAFFIC","error",err.Error())}
 cancel()
			return
		case <-ticker.C:
            c.mu.Lock()
            now:=time.Now()
            for _,st:=range c.hosts{c.pruneHost(st,now)}
            c.mu.Unlock()
			writeCtx,cancel:=context.WithTimeout(ctx,8*time.Second)
			if err:=c.persist(writeCtx);err!=nil&&ctx.Err()==nil{slog.Warn("traffic checkpoint failed; retained for retry","module","TRAFFIC","error",err.Error())}
			cancel()
		}
	}
}

func (c *Collector) persist(ctx context.Context) error {
	// Serialize checkpoints, including explicit shutdown flushes. Absolute
	// totals for dirty endpoints are idempotent on retry after an ambiguous commit.
	c.persistMu.Lock()
	defer c.persistMu.Unlock()
	if !c.checkpointReady{
  if c.startErr!=nil{return fmt.Errorf("traffic checkpoint unavailable: %w",c.startErr)}
  return fmt.Errorf("traffic checkpoint not initialized")
 }
	c.mu.RLock()
	snapshot := make(map[string]hostTotals, len(c.hosts))
	for host, st := range c.hosts {
		if st.uploadTotal!=st.persistedUpload||st.downloadTotal!=st.persistedDownload{
			snapshot[host] = hostTotals{Upload: st.uploadTotal, Download: st.downloadTotal}
		}
	}
	c.mu.RUnlock()
	if len(snapshot)==0{return nil}
	if err:=db.RetryBusy(ctx,func(ctx context.Context)error{return c.store.SaveTotals(ctx,snapshot)});err!=nil{
  c.mu.Lock();c.persistenceFailed=true;c.mu.Unlock()
  return err
 }
	c.mu.Lock()
 c.persistenceFailed=false
	for host,t:=range snapshot{
		if st:=c.hosts[host];st!=nil{st.persistedUpload=t.Upload;st.persistedDownload=t.Download}
	}
	c.mu.Unlock()
	return nil
}

func (c *Collector) ingestLine(line string, trackLive bool) {
	entry, ok := logstore.ParseAccess(line)
	if !ok || entry.Domain == "" {
		return
	}
	c.ingestEntry(entry, trackLive)
}

func (c *Collector) ingestEntry(entry logstore.AccessEntry, trackLive bool) {
	host := EndpointKey(entry.Domain, entry.ServerPort)
	up := entry.RequestLength
	down := entry.BytesSent
	if up == 0 && down == 0 && !trackLive {
		return
	}

	now := time.Now()
	c.mu.Lock()
 // In native mode, all byte accounting (including live IPs) comes from
 // the gateway. Completion logs can be filtered, delayed or lost; never
 // add them again. Security notifications below still consume those logs.
 if !c.nativeLive && host!="" && up>=0 && down>=0 {
  st:=c.ensureHost(host)
  st.uploadTotal+=up
  st.downloadTotal+=down
  if trackLive {
   c.addSample(st,now,up,down)
   if entry.ClientIP!=""&&entry.ClientIP!="-"&&entry.ClientIP!="invalid IP"{st.clients[entry.ClientIP]=now}
   c.pruneHost(st,now)
  }
 }
	c.mu.Unlock()
	// Notification may query settings or perform other work; never hold
	// the traffic lock while it runs.
	if trackLive&&c.notify!=nil&&entry.ClientIP!=""&&entry.ClientIP!="-"{if at,ok:=logstore.ParseAccessTime(entry.Time);ok&&now.Sub(at)<=60*time.Second&&at.Sub(now)<=5*time.Second{c.notify.RecordServiceAccessHit(context.Background(),entry.ClientIP,entry.NotifyServiceID,entry.NotifyFrequentThreshold);c.notify.ObserveAttack(context.Background(),entry,now)}}
}

func(c *Collector) addSample(st *hostState,now time.Time,up,down int64){
 if up==0&&down==0{return}
 historyAt:=now.Truncate(historyBucket)
 h:=len(st.history)
 if h>0&&st.history[h-1].at.Equal(historyAt){st.history[h-1].up+=up;st.history[h-1].down+=down}else{st.history=append(st.history,sample{at:historyAt,up:up,down:down})}
 bucket:=now.Truncate(sampleBucket)
 n:=len(st.samples)
 if n>0&&st.samples[n-1].at.Equal(bucket){st.samples[n-1].up+=up;st.samples[n-1].down+=down}else{st.samples=append(st.samples,sample{at:bucket,up:up,down:down})}
}

func (c *Collector) ensureHost(host string) *hostState {
	st, ok := c.hosts[host]
	if !ok {
		st = &hostState{clients: map[string]time.Time{}}
		c.hosts[host] = st
	}
	return st
}

func (c *Collector) pruneHost(st *hostState, now time.Time) {
	cutoff := now.Add(-rateWindow)
	i:=0
	for i<len(st.samples)&&!st.samples[i].at.Add(sampleBucket).After(cutoff){i++}
	if i>0{st.samples=st.samples[i:]}
 historyCutoff:=now.Truncate(historyBucket).Add(-historyBuckets*historyBucket)
 j:=0
 for j<len(st.history)&&st.history[j].at.Before(historyCutoff){j++}
 if j>0{st.history=st.history[j:]}
 if len(st.history)==0{st.history=nil}
	activeCutoff := now.Add(-activeWindow)
	for ip, seen := range st.clients {
		if seen.Before(activeCutoff) {
			delete(st.clients, ip)
		}
	}
}

func (c *Collector) aggregateEndpoints(endpoints []proxy.Endpoint, now time.Time) (uploadTotal, downloadTotal int64, uploadRate, downloadRate float64, connections int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.aggregateLocked(endpoints,now)
}

func (c *Collector) aggregateLocked(endpoints []proxy.Endpoint, now time.Time) (uploadTotal, downloadTotal int64, uploadRate, downloadRate float64, connections int) {

	var upSamples, downSamples int64
	clientSet := map[string]time.Time{}
	seenEndpoints:=map[string]bool{}

	for _, ep := range endpoints {
		key := EndpointKey(ep.Hostname, ep.Port)
		if seenEndpoints[key]{continue}
		seenEndpoints[key]=true
		st, ok := c.hosts[key]
		if !ok {
			continue
		}
		uploadTotal += st.uploadTotal
		downloadTotal += st.downloadTotal
		cutoff := now.Add(-rateWindow)
		for _, s := range st.samples {
			if !s.at.Add(sampleBucket).After(cutoff) {
				continue
			}
			upSamples += s.up
			downSamples += s.down
		}
		activeCutoff := now.Add(-activeWindow)
		for ip, seen := range st.clients {
			if seen.Before(activeCutoff) {
				continue
			}
			if prev, ok := clientSet[ip]; !ok || seen.After(prev) {
				clientSet[ip] = seen
			}
		}
	}

	// A fixed rolling window avoids exaggerated rates after isolated
	// requests and keeps all high-frequency samples within that window.
	span:=rateWindow.Seconds()
	if upSamples > 0 {
		uploadRate = float64(upSamples) / span
	}
	if downSamples > 0 {
		downloadRate = float64(downSamples) / span
	}
	connections = len(clientSet)
	return uploadTotal, downloadTotal, uploadRate, downloadRate, connections
}

func (c *Collector) SnapshotForRules(rules []proxy.Rule) []RuleTraffic {
	now := time.Now()
	out := make([]RuleTraffic, 0, len(rules))
	for _, rule := range rules {
		endpoints := rule.Endpoints()
		up, down, upRate, downRate, conns := c.aggregateEndpoints(endpoints, now)
		out = append(out, RuleTraffic{
			RuleID:        rule.ID,
			UploadTotal:   up,
			DownloadTotal: down,
			UploadRate:    upRate,
			DownloadRate:  downRate,
			Connections:   conns,
		})
	}
	return out
}

// A coherent snapshot of all rules and globally deduplicated endpoints/IPs.
type Snapshot struct {
 Rules []RuleTraffic `json:"rules"`
 Total RuleTraffic `json:"total"`
 SampledAt string `json:"sampled_at"`
 ActiveWindowSeconds int `json:"active_window_seconds"`
 RateWindowSeconds int `json:"rate_window_seconds"`
 PersistenceFailed bool `json:"persistence_failed,omitempty"`
 History *RuleHistory `json:"history,omitempty"`
}
func (c *Collector) SnapshotAll(rules []proxy.Rule) Snapshot {return c.SnapshotWithHistory(rules,0)}

func (c *Collector) SnapshotWithHistory(rules []proxy.Rule, historyRuleID int64) Snapshot {
 c.mu.RLock()
 defer c.mu.RUnlock()
 now:=time.Now()
 out:=Snapshot{Rules:make([]RuleTraffic,0,len(rules)),SampledAt:now.UTC().Format(time.RFC3339Nano),ActiveWindowSeconds:int(activeWindow.Seconds()),RateWindowSeconds:int(rateWindow.Seconds()),PersistenceFailed:c.persistenceFailed}
 endpoints:=[]proxy.Endpoint{}
 for _,r:=range rules{
  eps:=r.Endpoints()
  endpoints=append(endpoints,eps...)
  if historyRuleID>0&&r.ID==historyRuleID{out.History=c.historyLocked(r.ID,eps,now)}
  up,down,ur,dr,n:=c.aggregateLocked(eps,now)
  out.Rules=append(out.Rules,RuleTraffic{RuleID:r.ID,UploadTotal:up,DownloadTotal:down,UploadRate:ur,DownloadRate:dr,Connections:n})
 }
 up,down,ur,dr,n:=c.aggregateLocked(endpoints,now)
 out.Total=RuleTraffic{UploadTotal:up,DownloadTotal:down,UploadRate:ur,DownloadRate:dr,Connections:n}
 return out
}

// Ten-second completed byte buckets are retained in memory only. No
// historical rates are reconstructed from totals or completion logs.
type HistoryPoint struct {
 At string `json:"at"`
 UploadRate *float64 `json:"upload_rate"`
 DownloadRate *float64 `json:"download_rate"`
}
type RuleHistory struct {
 RuleID int64 `json:"rule_id"`
 Points []HistoryPoint `json:"points"`
}
func (c *Collector) historyLocked(id int64,endpoints []proxy.Endpoint,now time.Time)*RuleHistory{
 end:=now.Truncate(historyBucket)
 start:=end.Add(-historyBuckets*historyBucket)
 var up,down [historyBuckets]int64
 seen:=map[string]bool{}
 for _,ep:=range endpoints{
  key:=EndpointKey(ep.Hostname,ep.Port)
  if seen[key]{continue};seen[key]=true
  st:=c.hosts[key];if st==nil{continue}
  for _,s:=range st.history{
   if s.at.Before(start)||!s.at.Before(end){continue}
   i:=int(s.at.Sub(start)/historyBucket)
   up[i]+=s.up;down[i]+=s.down
  }
 }
 result:=&RuleHistory{RuleID:id,Points:make([]HistoryPoint,0,historyBuckets)}
 for i:=0;i<historyBuckets;i++{
  at:=start.Add(time.Duration(i)*historyBucket)
  p:=HistoryPoint{At:at.Add(historyBucket).UTC().Format(time.RFC3339)}
  if !at.Before(c.historySince){
   u,d:=float64(up[i])/historyBucket.Seconds(),float64(down[i])/historyBucket.Seconds()
   p.UploadRate=&u;p.DownloadRate=&d
  }
  result.Points=append(result.Points,p)
 }
 return result
}

func (c *Collector) ClientsForRule(rule proxy.Rule) []ClientConn {
	now := time.Now()
	activeCutoff := now.Add(-activeWindow)
	clientSet := map[string]time.Time{}

	c.mu.RLock()
	for _, ep := range rule.Endpoints() {
		key := EndpointKey(ep.Hostname, ep.Port)
		st, ok := c.hosts[key]
		if !ok {
			continue
		}
		for ip, seen := range st.clients {
			if seen.Before(activeCutoff) {
				continue
			}
			if prev, ok := clientSet[ip]; !ok || seen.After(prev) {
				clientSet[ip] = seen
			}
		}
	}
	c.mu.RUnlock()

	out := make([]ClientConn, 0, len(clientSet))
	for ip, seen := range clientSet {
		out = append(out, ClientConn{IP: ip, LastSeen: seen.UTC().Format(time.RFC3339)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastSeen==out[j].LastSeen{return out[i].IP<out[j].IP}
		return out[i].LastSeen > out[j].LastSeen
	})
	return out
}

func(c *Collector)SetNativeLive(){c.mu.Lock();defer c.mu.Unlock();c.nativeLive=true}
func(c *Collector)ObserveNativeBytes(host string,port int,ip string,up,down int64){
 if up<0||down<0||host==""||port<=0{return}
 c.mu.Lock();defer c.mu.Unlock()
 if !c.nativeLive{return}
 now:=time.Now();st:=c.ensureHost(EndpointKey(host,port))
 // Account bytes as they are actually consumed or written, even if the
 // request remains open, the access log is filtered, or its sink fails.
 st.uploadTotal+=up
 st.downloadTotal+=down
 c.addSample(st,now,up,down)
 if ip!=""&&ip!="-"&&ip!="invalid IP"{st.clients[ip]=now}
 c.pruneHost(st,now)
}
