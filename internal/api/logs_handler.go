package api

import (
	"net/http"
 "errors"
 "time"
	"path/filepath"
	"strconv"
	"strings"
 "sync"

	"github.com/fonu/fonu/internal/awareness"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/iplocate"
 "github.com/fonu/fonu/internal/ingest"
 "github.com/fonu/fonu/internal/analytics"
 "github.com/fonu/fonu/internal/frp"
 "github.com/fonu/fonu/internal/settings"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/service"
 "github.com/fonu/fonu/internal/waflog"
)

type LogsHandler struct {
	cfg      config.Config
	proxySvc *service.ProxyService
	geo      *iplocate.Service
 waf *waflog.Store
 ingest *ingest.Service
 settings *settings.Store
 appWriter *logstore.AppLogWriter
 frp *frp.Manager
 analytics *analytics.Service
 maintenanceMu sync.Mutex
 historyGate chan struct{}
 summaryGate chan struct{}
 streamGate chan struct{}
 historyMu sync.Mutex
 historySummary historySummary
 historySummaryRevision uint64
}

func NewLogsHandler(cfg config.Config, proxySvc *service.ProxyService, geo *iplocate.Service) *LogsHandler {
	return &LogsHandler{cfg: cfg, proxySvc: proxySvc, geo: geo, historyGate: make(chan struct{},2),summaryGate:make(chan struct{},1),streamGate:make(chan struct{},16)}
}

type accessLogRow struct {
	logstore.AccessEntry
	Geo string `json:"geo,omitempty"`
}

func (h *LogsHandler) enrichAccessRows(entries []logstore.AccessEntry) []accessLogRow {
	out := make([]accessLogRow, len(entries))
	cache := map[string]string{}
	for i := range entries {
		out[i].AccessEntry = entries[i]
		if h.geo != nil {
			out[i].Geo = h.geo.LookupCached(entries[i].ClientIP, cache)
		}
	}
	return out
}

func (h *LogsHandler) enrichFilteredRows(entries []awareness.EnrichedAccessLog) {
	if h.geo == nil {
		return
	}
	cache := map[string]string{}
	for i := range entries {
		entries[i].Geo = h.geo.LookupCached(entries[i].ClientIP, cache)
	}
}

func (h *LogsHandler) Access(w http.ResponseWriter, r *http.Request) {
 cutoff:=h.retentionCutoff(r.Context())
	limit := queryInt(r, "limit", 100)
 if limit<1{limit=100};if limit>1000{limit=1000}
	keyword := r.URL.Query().Get("keyword")
	status := queryInt(r, "status", 0)
	clientIP := strings.TrimSpace(r.URL.Query().Get("ip"))
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))

	path := filepath.Join(h.cfg.LogsDir(), "access.log")
	if kind != "" || clientIP != "" {
		var bindings proxy.BindingIndex
		if h.proxySvc != nil {
			if rules, err := h.proxySvc.List(r.Context()); err == nil {
				bindings = proxy.BuildBindingIndex(rules)
			}
		}
		filter:=awareness.AccessLogFilter{Limit:limit,Keyword:keyword,Status:status,ClientIP:clientIP,Kind:kind}
  var entries []awareness.EnrichedAccessLog
  var err error
  if h.ingest!=nil{
   var lines []string
   lines,err=h.ingest.TailAccessLines(r.Context(),awareness.AccessScanLimit(filter))
   if err==nil{entries=awareness.FilterAccessLines(logstore.FilterRetainedLines("access",lines,cutoff),filter,bindings)}
  }else{entries,err=awareness.FilterAccessLog(path,filter,bindings)}
		if err != nil {
			writeError(r, w, http.StatusInternalServerError, "读取访问日志失败")
			return
		}
		entries=filterAccessRows(entries,cutoff)
  h.enrichFilteredRows(entries)
		writeJSON(w, http.StatusOK, entries)
		return
	}

	var entries []logstore.AccessEntry
 var err error
 if h.ingest!=nil{
  var lines []string
  lines,err=h.ingest.TailAccessLines(r.Context(),limit*4)
  if err==nil{entries=logstore.ReadAccessLines(logstore.FilterRetainedLines("access",lines,cutoff),limit,keyword,status)}
 }else{entries,err=logstore.ReadAccess(path,limit,keyword,status)}
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取访问日志失败")
		return
	}
	kept:=entries[:0];for _,entry:=range entries{if at,ok:=logstore.ParseAccessTime(entry.Time);!ok||cutoff.IsZero()||!at.Before(cutoff){kept=append(kept,entry)}}
 writeJSON(w,http.StatusOK,h.enrichAccessRows(kept))
}

func (h *LogsHandler) System(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 100)
	level := r.URL.Query().Get("level")
	keyword := r.URL.Query().Get("keyword")
	if limit<1{limit=100};if limit>1000{limit=1000}
 entries, err := logstore.ReadSystemRetained(filepath.Join(h.cfg.LogsDir(), "app.log"), limit, level, keyword,h.retentionCutoff(r.Context()))
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取系统日志失败")
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (h *LogsHandler) Stream(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("type")
	if kind == "" {
		kind = "access"
	}
	var path string
	switch kind {
	case "access":
		path = filepath.Join(h.cfg.LogsDir(), "access.log")
	default:
		writeError(r, w, http.StatusBadRequest, "实时日志仅支持反代访问日志")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	if !h.acquireStream(w){return}
	defer func(){<-h.streamGate}()
	controller:=http.NewResponseController(w)
	defer controller.SetWriteDeadline(time.Time{})
	tail := queryInt(r, "tail", 100)
	var filter logstore.LineFilter
	if kind=="access"{filter=logstore.AccessHostFilter(r.URL.Query()["host"])}
 filter=retainedStreamFilter(filter,h.retentionCutoff(r.Context()))
 out:=deadlineWriter{w:w,controller:controller}
 flush:=func()error{err:=controller.Flush();_ = controller.SetWriteDeadline(time.Time{});return err}
 if h.ingest!=nil{_ = h.ingest.StreamAccess(r.Context(),out,flush,tail,filter);return}
 _ = logstore.StreamFile(r.Context(),path,out,flush,tail,filter)
}


func (h *LogsHandler) StreamAccessForEndpoints(w http.ResponseWriter, r *http.Request, endpoints []logstore.AccessEndpoint) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	if !h.acquireStream(w){return}
	defer func(){<-h.streamGate}()
	controller:=http.NewResponseController(w)
	defer controller.SetWriteDeadline(time.Time{})
	path := filepath.Join(h.cfg.LogsDir(), "access.log")
	tail := queryInt(r, "tail", 100)
	filter := retainedStreamFilter(logstore.AccessEndpointFilter(endpoints),h.retentionCutoff(r.Context()))
 out:=deadlineWriter{w:w,controller:controller}
 flush:=func()error{err:=controller.Flush();_ = controller.SetWriteDeadline(time.Time{});return err}
 if h.ingest!=nil{_ = h.ingest.StreamAccess(r.Context(),out,flush,tail,filter);return}
 _ = logstore.StreamFile(r.Context(),path,out,flush,tail,filter)
}

func queryInt(r *http.Request, key string, fallback int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}

func (h *LogsHandler) acquireStream(w http.ResponseWriter)bool{
 select{
 case h.streamGate<-struct{}{}:return true
 default:
  w.Header().Set("Content-Type","application/json")
  w.Header().Del("Connection")
  w.Header().Set("Retry-After","5")
  writeJSON(w,http.StatusTooManyRequests,map[string]string{"error":"实时日志连接过多，请稍后重试"})
  return false
 }
}

type deadlineWriter struct{w http.ResponseWriter;controller *http.ResponseController}
func (d deadlineWriter) Write(p []byte)(int,error){
 if err:=d.controller.SetWriteDeadline(time.Now().Add(10*time.Second));err!=nil&&!errors.Is(err,http.ErrNotSupported){return 0,err}
 return d.w.Write(p)
}

func filterAccessRows(rows []awareness.EnrichedAccessLog,cutoff time.Time)[]awareness.EnrichedAccessLog{
 out:=rows[:0];for _,row:=range rows{if at,ok:=logstore.ParseAccessTime(row.Time);!ok||cutoff.IsZero()||!at.Before(cutoff){out=append(out,row)}};return out
}
func retainedStreamFilter(filter logstore.LineFilter,cutoff time.Time)logstore.LineFilter{
 return func(line string)bool{return logstore.RetainedLine("access",line,cutoff)&&(filter==nil||filter(line))}
}
