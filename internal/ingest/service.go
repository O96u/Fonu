package ingest

import (
	"bufio"
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/awareness"
	"github.com/fonu/fonu/internal/iplocate"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/settings"
)

const (
	batchSize       = 100
	backfillSleep   = 5 * time.Millisecond
	geoTickInterval = 15 * time.Second
	retentionTick   = 6 * time.Hour
)

type LineHandler func(ParsedLine)

type Service struct {
	path      string
	store     *Store
	settings  *settings.Store
	geo       *iplocate.Service
	notify    *notify.Service
	listRules func(ctx context.Context) ([]proxy.Rule, error)
	logger    *slog.Logger

	mu           sync.RWMutex
	bindings     proxy.BindingIndex
	handlers     []LineHandler
	realtime     *RealtimeRing
	backfillDone chan struct{}
 startOnce sync.Once
 done chan struct{}
 wake chan struct{}
 directAccess bool
 directMu sync.Mutex
 accessMu sync.Mutex
 accessSubscribers map[chan []AccessEvent]struct{}
}

func NewService(
	store *Store,
	logPath string,
	settingsStore *settings.Store,
	geo *iplocate.Service,
	notifySvc *notify.Service,
	listRules func(ctx context.Context) ([]proxy.Rule, error),
	logger *slog.Logger,
) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		path:         logPath,
		store:        store,
		settings:     settingsStore,
		geo:          geo,
		notify:       notifySvc,
		listRules:    listRules,
		logger:       logger.With("module", "INGEST"),
		realtime:     NewRealtimeRing(60 * time.Second),
		backfillDone: make(chan struct{}),
 done:make(chan struct{}),
 wake:make(chan struct{},1),
 accessSubscribers:make(map[chan []AccessEvent]struct{}),
	}
}

// WakeAccess is nonblocking; multiple flushed batches coalesce into one read.
func(s *Service) WakeAccess(){select{case s.wake<-struct{}{}:default:}}
func (s *Service) Realtime() *RealtimeRing {
	return s.realtime
}

func (s *Service) OnLine(h LineHandler) {
	s.mu.Lock()
	s.handlers = append(s.handlers, h)
	s.mu.Unlock()
}

func (s *Service) BackfillActive() bool {
	select {
	case <-s.backfillDone:
		return false
	default:
		return true
	}
}

func (s *Service) Start(ctx context.Context) {
 s.startOnce.Do(func(){
  s.refreshBindings(ctx)
  var wg sync.WaitGroup
  jobs:=[]func(context.Context){s.bindingLoop,s.geoLoop,s.retentionLoop}
  if s.directAccess{
   jobs=append(jobs,func(ctx context.Context){defer close(s.backfillDone);s.importLegacyAccess(ctx)})
  }else{
   jobs=append(jobs,func(ctx context.Context){defer close(s.backfillDone);s.runBackfill(ctx)},s.tailLoop)
  }
  for _,job:=range jobs{wg.Add(1);go func(run func(context.Context)){defer wg.Done();run(ctx)}(job)}
  go func(){wg.Wait();close(s.done)}()
 })
}

func(s *Service) Wait(ctx context.Context)error{
 select{case <-s.done:return nil;case <-ctx.Done():return ctx.Err()}
}

func (s *Service) bindingLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.refreshBindings(ctx)
		}
	}
}

func (s *Service) refreshBindings(ctx context.Context) {
	if s.listRules == nil {
		return
	}
	rules, err := s.listRules(ctx)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.bindings = proxy.BuildBindingIndex(rules)
	s.mu.Unlock()
}

func (s *Service) tailLoop(ctx context.Context) {
	select {
	case <-s.backfillDone:
	case <-ctx.Done():
		return
	}
	s.rewindSkippedTail(ctx)
	st, _ := s.store.LoadState(ctx, s.path)
	offset := st.Offset

	for {
		if ctx.Err() != nil {
			return
		}
		// 必须把新偏移赋给外层 offset。写成 offset, batch := 会在 for 里重新声明，
		// 外层偏移停住，同一段日志会按每批反复写入。
		next,batch:=s.readFrom(offset)
		if next!=offset || len(batch)>0 {
			if err:=s.commitRead(ctx,next,batch);err!=nil{
				s.logger.Warn("insert batch failed","error",err.Error())
				time.Sleep(500*time.Millisecond)
				continue
			}
			for _,row:=range batch{s.realtime.Add(row)}
			s.dispatch(batch)
			offset=next
		}
		if next!=offset || len(batch)>=batchSize{continue}
        // New native writes notify the reader. A slow fallback still picks
        // up externally copied legacy logs and avoids idle disk polling.
        timer:=time.NewTimer(5*time.Second)
        select{case <-ctx.Done():timer.Stop();return;case <-s.wake:timer.Stop();case <-timer.C:}
	}
}

func (s *Service) commitRead(ctx context.Context,offset int64,rows []FactRow)error{
	info,err:=os.Stat(s.path);if err!=nil{return err}
	return s.store.InsertBatchAndState(ctx,rows,s.path,IngestState{Offset:offset,FileSize:info.Size(),MtimeNs:info.ModTime().UnixNano()})
}

func (s *Service) persistOffset(ctx context.Context, offset int64) error {
	info, err := os.Stat(s.path)
	if err != nil {
		return err
	}
	return s.store.SaveState(ctx, s.path, IngestState{
		Offset:   offset,
		FileSize: info.Size(),
		MtimeNs:  info.ModTime().UnixNano(),
	})
}

func (s *Service) readFrom(offset int64) (int64, []FactRow) {
	file, err := os.Open(s.path)
	if err != nil {
		return offset, nil
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return offset, nil
	}
	if info.Size() < offset {
		offset = 0
	}
	if _, err := file.Seek(offset, 0); err != nil {
		return offset, nil
	}

	s.mu.RLock()
	bindings := s.bindings
	s.mu.RUnlock()

	// 按实际读到的字节推进偏移。不能用 SeekCurrent：bufio 会预读，
	// 文件位置已经跑到缓冲区末尾，下一次会把还没解析的行跳掉。
	var batch []FactRow
	reader := bufio.NewReader(file)
	var consumed int64
	for {
		line, err := reader.ReadString('\n')
		// Wait for a complete record before committing its byte offset.
		if err != nil && !strings.HasSuffix(line, "\n") {
			return offset + consumed, batch
		}
		if len(line) > 0 {
			consumed += int64(len(line))
			row, ok := s.parseLine(strings.TrimRight(strings.TrimRight(line, "\n"), "\r"), bindings)
			if ok {
				batch = append(batch, row)
			}
			if len(batch) >= batchSize {
				return offset + consumed, batch
			}
		}
		if err != nil {
			return offset + consumed, batch
		}
	}
}

// rewindSkippedTail 补上「扫描中途遇到 EOF，随后又把偏移记到文件末尾」漏掉的尾巴。
// 迁移或复制 access.log 时，文件还在变长就会出现这种情况。
func (s *Service) rewindSkippedTail(ctx context.Context) {
	st, err := s.store.LoadState(ctx, s.path)
	if err != nil || st.Offset <= 0 {
		return
	}
	info, err := os.Stat(s.path)
	if err != nil || info.Size() == 0 || st.Offset < info.Size() {
		return
	}
	maxTS, ok := s.store.MaxTS(ctx)
	if !ok {
		return
	}
	off, found := s.firstByteAfter(maxTS)
	if !found || off >= st.Offset {
		return
	}
	s.logger.Info("access log tail was skipped, rereading", "from_offset", off, "saved_offset", st.Offset)
	_ = s.persistOffset(ctx, off)
}

func (s *Service) firstByteAfter(maxTS time.Time) (int64, bool) {
	file, err := os.Open(s.path)
	if err != nil {
		return 0, false
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	var pos int64
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			entry, ok := logstore.ParseAccess(strings.TrimRight(strings.TrimRight(line, "\n"), "\r"))
			if ok {
				if at, okTime := logstore.ParseAccessTime(entry.Time); okTime && at.After(maxTS) {
					return pos, true
				}
			}
			pos += int64(len(line))
		}
		if err != nil {
			return 0, false
		}
	}
}

func (s *Service) dispatch(rows []FactRow) {
	for _, row := range rows {
		entry := logstore.AccessEntry{
			Time:          row.TS.UTC().Format(time.RFC3339),
			Domain:        row.Host,
			ServerPort:    row.ServerPort,
			Method:        row.Method,
			Path:          row.Path,
			Status:        row.Status,
			ResponseTime:  row.RequestMS / 1000,
			ClientIP:      row.ClientIP,
			RequestLength: row.RequestLength,
			BytesSent:     row.BytesSent,
			UserAgent:     row.UserAgent,
		}
		p := ParsedLine{Entry: entry, At: row.TS}
		s.mu.RLock()
		handlers := append([]LineHandler(nil), s.handlers...)
		s.mu.RUnlock()
		for _, h := range handlers {
			if h != nil {
				h(p)
			}
		}
	}
}

func (s *Service) parseLine(line string, bindings proxy.BindingIndex) (FactRow, bool) {
	entry, ok := logstore.ParseAccess(line)
	if !ok{return FactRow{},false}
    return s.entryToFact(entry,bindings)
}
func (s *Service) entryToFact(entry logstore.AccessEntry,bindings proxy.BindingIndex)(FactRow,bool){
    if !logstore.IsDashboardAccess(entry){return FactRow{},false}
	at, okTime := logstore.ParseAccessTime(entry.Time)
	if !okTime {
		at = time.Now()
	}
	service := proxy.ResolveServiceLabel(entry.Domain, entry.ServerPort, entry.Upstream, bindings)
	kind := string(awareness.ClassifyStatic(entry.Status, entry.Path, entry.UserAgent))
	geo := s.resolveGeo(entry.ClientIP)
	reqMS := entry.ResponseTime * 1000
	return FactRow{
		TS:            at,
		ClientIP:      entry.ClientIP,
		Host:          entry.Domain,
		ServerPort:    entry.ServerPort,
		Service:       service,
		Method:        entry.Method,
		Path:          entry.Path,
		Status:        entry.Status,
		RequestLength: entry.RequestLength,
		BytesSent:     entry.BytesSent,
		RequestMS:     reqMS,
		UserAgent:     entry.UserAgent,
		Kind:          kind,
		GeoCountry:    geo.GeoCountry,
		GeoProvince:   geo.GeoProvince,
		GeoCity:       geo.GeoCity,
		GeoLabel:      geo.GeoLabel,
		GeoPending:    geo.GeoPending,
	}, true
}

func (s *Service) resolveGeo(ip string) FactRow {
	ip = strings.TrimSpace(ip)
	if ip == "" || ip == "—" {
		return FactRow{GeoPending: false}
	}
	ctx := context.Background()
	opt:=iplocate.RemoteOptions{Fallback:true}
	if s.geo!=nil{opt=s.geo.Options()}
	cacheKey:=opt.CacheKey(ip)
	if cached, ok, _ := s.store.LoadGeoCache(ctx, cacheKey); ok && cached.GeoLabel != "" {
		return FactRow{
			GeoCountry:  cached.GeoCountry,
			GeoProvince: cached.GeoProvince,
			GeoCity:     cached.GeoCity,
			GeoLabel:    cached.GeoLabel,
			GeoPending:  false,
		}
	}
	if s.geo != nil {
		reg:=iplocate.Region{}
		if opt.Enabled&&iplocate.IsPublicIP(ip){
			if cached,ok:=s.geo.RemoteCached(opt,ip);ok{reg=cached}
		}else{reg=s.geo.LocalRegion(ip)}
		if reg.Label != "" {
			row := FactRow{
				GeoCountry:  reg.Country,
				GeoProvince: reg.Province,
				GeoCity:     reg.City,
				GeoLabel:    reg.Label,
				GeoPending:  false,
			}
			_ = s.store.SaveGeoCache(ctx, cacheKey, row)
			return row
		}
	}
	if !iplocate.IsPublicIP(ip) {
		if s.geo != nil {
			reg := s.geo.ParseRegion(ip)
			return FactRow{
				GeoCountry: reg.Country,
				GeoLabel:   reg.Label,
				GeoPending: false,
			}
		}
		return FactRow{GeoPending: false}
	}
	return FactRow{GeoPending: true}
}

func (s *Service) geoLoop(ctx context.Context) {
	ticker := time.NewTicker(geoTickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runGeoEnrich(ctx)
		}
	}
}

func (s *Service) runGeoEnrich(ctx context.Context) {
	if s.geo==nil{return}
	ips,err:=s.store.PendingIPs(ctx,100)
	if err!=nil||len(ips)==0{return}
	opt:=s.geo.Options()
	found:=map[string]iplocate.Region{}
	if opt.Enabled{
		batch,cancel:=context.WithTimeout(ctx,2*time.Second)
		found=s.geo.ResolveRemoteBatch(batch,opt,ips);cancel()
		if s.geo.Options()!=opt{return}
	}
	for _,ip:=range ips{
		reg:=found[ip]
		remoteHit:=reg.Label!=""
		if !remoteHit&&(!opt.Enabled||opt.Fallback||!iplocate.IsPublicIP(ip)){reg=s.geo.LocalRegion(ip)}
		if reg.Label==""{continue}
		row:=FactRow{GeoCountry:reg.Country,GeoProvince:reg.Province,GeoCity:reg.City,GeoLabel:reg.Label}
		if remoteHit||!opt.Enabled{_ = s.store.SaveGeoCache(ctx,opt.CacheKey(ip),row)}
		_ = s.store.ApplyGeo(ctx,ip,row)
	}
}

func (s *Service) retentionLoop(ctx context.Context) {
	ticker := time.NewTicker(retentionTick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.purgeRetention(ctx)
		}
	}
}

func (s *Service) purgeRetention(ctx context.Context) {
	if s.settings==nil{return}
 days, err := s.settings.GetInt(ctx, settings.KeyAnalyticsRetentionDays)
	if err != nil || days <= 0 {
		days = 30
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days)
 if s.directAccess{
   days,err:=s.settings.GetInt(ctx,settings.KeyLogRetentionDays);if err!=nil||days<1||days>365{days=30}
   if err:=s.store.PurgeAccessEvents(ctx,time.Now().UTC().AddDate(0,0,-days));err!=nil{s.logger.Warn("purge raw access events failed","error",err.Error())}
 }
	if n, err := s.store.PurgeBefore(ctx, cutoff); err == nil && n > 0 {
		s.logger.Info("purged access analytics rows", "count", n, "before", cutoff.Format(time.RFC3339))
	}
}

func (s *Service) runBackfill(ctx context.Context) {
	st, err := s.store.LoadState(ctx, s.path)
	if err != nil {
		s.seekEOF(ctx)
		return
	}
	if st.Offset > 0 {
		return
	}
	skip:=false
 if s.settings!=nil{skip,_=s.settings.GetBool(ctx,settings.KeyAnalyticsSkipHistoryBackfill)}
	if skip {
		s.seekEOF(ctx)
		return
	}

	offset := int64(0)
	for {
		if ctx.Err() != nil {
			return
		}
		info, err := os.Stat(s.path)
		if err != nil {
			return
		}
		if offset >= info.Size() {
			break
		}
		next, batch := s.readFrom(offset)
		if next<=offset && len(batch)==0 {break}
		if err:=s.commitRead(ctx,next,batch);err!=nil{
			s.logger.Warn("backfill batch failed","error",err.Error())
			return
		}
		for _,row:=range batch{s.realtime.Add(row)}
		offset=next
		// 这一轮已经读到当时的文件尾。后面若还在追加，交给 tail。
		if len(batch) < batchSize {
			break
		}
		time.Sleep(backfillSleep)
	}
	s.logger.Info("access analytics backfill finished", "offset", offset)
}

func (s *Service) seekEOF(ctx context.Context) {
	info, err := os.Stat(s.path)
	if err != nil {
		return
	}
	_ = s.store.SaveState(ctx, s.path, IngestState{
		Offset:   info.Size(),
		FileSize: info.Size(),
		MtimeNs:  info.ModTime().UnixNano(),
	})
}
