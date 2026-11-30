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
 historyGate chan struct{}
 streamGate chan struct{}
 historyMu sync.Mutex
 historySummary historySummary
}

func NewLogsHandler(cfg config.Config, proxySvc *service.ProxyService, geo *iplocate.Service) *LogsHandler {
	return &LogsHandler{cfg: cfg, proxySvc: proxySvc, geo: geo, historyGate: make(chan struct{},2),streamGate:make(chan struct{},16)}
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
  if h.ingest.DirectAccess(){
   var lines []string
   lines,err=h.ingest.TailAccessLines(r.Context(),awareness.AccessScanLimit(filter))
   if err==nil{entries=awareness.FilterAccessLines(lines,filter,bindings)}
  }else{entries,err=awareness.FilterAccessLog(path,filter,bindings)}
		if err != nil {
			writeError(r, w, http.StatusInternalServerError, "读取访问日志失败")
			return
		}
		h.enrichFilteredRows(entries)
		writeJSON(w, http.StatusOK, entries)
		return
	}

	var entries []logstore.AccessEntry
 var err error
 if h.ingest.DirectAccess(){
  var lines []string
  lines,err=h.ingest.TailAccessLines(r.Context(),limit*4)
  if err==nil{entries=logstore.ReadAccessLines(lines,limit,keyword,status)}
 }else{entries,err=logstore.ReadAccess(path,limit,keyword,status)}
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取访问日志失败")
		return
	}
	writeJSON(w, http.StatusOK, h.enrichAccessRows(entries))
}

func (h *LogsHandler) System(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 100)
	level := r.URL.Query().Get("level")
	keyword := r.URL.Query().Get("keyword")
	entries, err := logstore.ReadSystem(filepath.Join(h.cfg.LogsDir(), "app.log"), limit, level, keyword)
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
	if kind == "access" {
		filter = logstore.AccessHostFilter(r.URL.Query()["host"])
	}
 out:=deadlineWriter{w:w,controller:controller}
 flush:=func()error{err:=controller.Flush();_ = controller.SetWriteDeadline(time.Time{});return err}
 if h.ingest.DirectAccess(){_ = h.ingest.StreamAccess(r.Context(),out,flush,tail,filter);return}
 _ = logstore.StreamFile(r.Context(),path,out,flush,tail,filter)
}

func (h *LogsHandler) StreamAccessForHosts(w http.ResponseWriter, r *http.Request, hosts []string) {
	endpoints := make([]logstore.AccessEndpoint, 0, len(hosts))
	for _, host := range hosts {
		endpoints = append(endpoints, logstore.AccessEndpoint{Host: host})
	}
	h.StreamAccessForEndpoints(w, r, endpoints)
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
	filter := logstore.AccessEndpointFilter(endpoints)
 out:=deadlineWriter{w:w,controller:controller}
 flush:=func()error{err:=controller.Flush();_ = controller.SetWriteDeadline(time.Time{});return err}
 if h.ingest.DirectAccess(){_ = h.ingest.StreamAccess(r.Context(),out,flush,tail,filter);return}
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
