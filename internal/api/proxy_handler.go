package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/traffic"
)

type ProxyHandler struct {
	cfg     config.Config
	svc     *service.ProxyService
	logs    *LogsHandler
	traffic *traffic.Collector
}

func NewProxyHandler(cfg config.Config, svc *service.ProxyService, logs *LogsHandler, collector *traffic.Collector) *ProxyHandler {
	return &ProxyHandler{cfg: cfg, svc: svc, logs: logs, traffic: collector}
}

type proxyRequest struct {
	EntryID      *int64           `json:"entry_id"`
	Domain       string           `json:"domain"`
	Upstream     string           `json:"upstream"`
	ListenPort   *int             `json:"listen_port"`
	ListenIPv4   *bool            `json:"listen_ipv4"`
	ListenIPv6   *bool            `json:"listen_ipv6"`
	Hosts        []string         `json:"hosts"`
	HTTPSEnabled *bool            `json:"https_enabled"`
	HTTPRedirect *bool            `json:"http_redirect"`
	Enabled      *bool            `json:"enabled"`
	Name         *string          `json:"name"`
	Remark       *string          `json:"remark"` // deprecated alias for name
	Security     *securityRequest `json:"security,omitempty"`
}

type proxyReorderRequest struct {
	IDs []int64 `json:"ids"`
}

func (h *ProxyHandler) List(w http.ResponseWriter, r *http.Request) {
	rules, err := h.svc.List(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取反向代理规则失败")
		return
	}
	writeJSON(w, http.StatusOK, proxy.RulesForAPI(rules))
}

func (h *ProxyHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req proxyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}

	in,err:=h.createInput(req)
	if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}

	rule, err := h.svc.Create(r.Context(), in)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, proxy.RuleForAPI(rule))
}

func (h *ProxyHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的规则 ID")
		return
	}

	var req proxyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}

	in:=req.updateInput()

	rule, err := h.svc.Update(r.Context(), id, in)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, proxy.RuleForAPI(rule))
}

func (h *ProxyHandler) Traffic(w http.ResponseWriter, r *http.Request) {
	if h.traffic == nil {
		writeJSON(w, http.StatusOK, []traffic.RuleTraffic{})
		return
	}
	rules, err := h.svc.ListTrafficRules(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取反向代理规则失败")
		return
	}
	writeJSON(w, http.StatusOK, h.traffic.SnapshotForRules(rules))
}

func (h *ProxyHandler) TrafficSnapshot(w http.ResponseWriter,r *http.Request){
 if h.traffic==nil{writeError(r,w,http.StatusServiceUnavailable,"流量采集器未启用");return}
 rules,err:=h.svc.ListTrafficRules(r.Context());if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取反向代理规则失败");return}
 if raw:=r.URL.Query().Get("history_rule_id");raw!=""{
  id,err:=parseID(raw);if err!=nil||id<=0{writeError(r,w,http.StatusBadRequest,"无效的流量历史规则 ID");return}
  writeJSON(w,http.StatusOK,h.traffic.SnapshotWithHistory(rules,id));return
 }
 writeJSON(w,http.StatusOK,h.traffic.SnapshotAll(rules))
}

func (h *ProxyHandler) Clients(w http.ResponseWriter, r *http.Request) {
	if h.traffic == nil {
		writeJSON(w, http.StatusOK, []traffic.ClientConn{})
		return
	}
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	rule, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "规则不存在")
		return
	}
	writeJSON(w, http.StatusOK, h.traffic.ClientsForRule(rule))
}

func (h *ProxyHandler) StreamLogs(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	rule, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "规则不存在")
		return
	}
	endpoints := rule.Endpoints()
	if len(endpoints) == 0 {
		writeError(r, w, http.StatusBadRequest, "该规则没有前端域名")
		return
	}
	matches := make([]logstore.AccessEndpoint, 0, len(endpoints))
	for _, ep := range endpoints {
		matches = append(matches, logstore.AccessEndpoint{Host: ep.Hostname, Port: ep.Port})
	}
	h.logs.StreamAccessForEndpoints(w, r, matches)
}

func (h *ProxyHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	var req proxyReorderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if err := h.svc.Reorder(r.Context(), req.IDs); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ProxyHandler) ListEntries(w http.ResponseWriter, r *http.Request) {
	entries, err := h.svc.ListEntries(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取反向代理入口失败")
		return
	}
	writeJSON(w, http.StatusOK, proxy.EntriesForAPI(entries))
}

type proxyEntryRequest struct {
	Name         *string `json:"name"`
	ListenPort   *int    `json:"listen_port"`
	ListenIPv4   *bool   `json:"listen_ipv4"`
	ListenIPv6   *bool   `json:"listen_ipv6"`
	HTTPSEnabled *bool   `json:"https_enabled"`
	HTTPRedirect *bool   `json:"http_redirect"`
}

func (h *ProxyHandler) CreateEntry(w http.ResponseWriter, r *http.Request) {
	var req proxyEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if req.ListenPort == nil {
		writeError(r, w, http.StatusBadRequest, "监听端口不能为空")
		return
	}
	name := ""
	if req.Name != nil {
		name = *req.Name
	}
	entry, err := h.svc.CreateEntry(r.Context(), proxy.EntryCreateInput{
		Name:         name,
		ListenPort:   *req.ListenPort,
		ListenIPv4:   boolDefault(req.ListenIPv4, true),
		ListenIPv6:   boolDefault(req.ListenIPv6, false),
		HTTPSEnabled: boolDefault(req.HTTPSEnabled, true),
		HTTPRedirect: boolDefault(req.HTTPRedirect, true),
	})
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (h *ProxyHandler) UpdateEntry(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的入口 ID")
		return
	}
	var req proxyEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	in := proxy.EntryUpdateInput{}
	if req.Name != nil {
		in.Name = req.Name
	}
	if req.ListenPort != nil {
		in.ListenPort = req.ListenPort
	}
	if req.ListenIPv4 != nil {
		in.ListenIPv4 = req.ListenIPv4
	}
	if req.ListenIPv6 != nil {
		in.ListenIPv6 = req.ListenIPv6
	}
	if req.HTTPSEnabled != nil {
		in.HTTPSEnabled = req.HTTPSEnabled
	}
	if req.HTTPRedirect != nil {
		in.HTTPRedirect = req.HTTPRedirect
	}
	entry, err := h.svc.UpdateEntry(r.Context(), id, in)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (h *ProxyHandler) DeleteEntry(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的入口 ID")
		return
	}
	if err := h.svc.DeleteEntry(r.Context(), id); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ProxyHandler) CloneEntry(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的入口 ID")
		return
	}

	var req proxyEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if req.ListenPort == nil {
		writeError(r, w, http.StatusBadRequest, "监听端口不能为空")
		return
	}
	name := ""
	if req.Name != nil {
		name = *req.Name
	}

	entry, _, err := h.svc.CloneEntry(r.Context(), id, proxy.EntryCloneInput{
		Name:         name,
		ListenPort:   *req.ListenPort,
		ListenIPv4:   boolDefault(req.ListenIPv4, true),
		ListenIPv6:   boolDefault(req.ListenIPv6, false),
		HTTPSEnabled: boolDefault(req.HTTPSEnabled, true),
		HTTPRedirect: boolDefault(req.HTTPRedirect, true),
	})
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (h *ProxyHandler) ReorderEntries(w http.ResponseWriter, r *http.Request) {
	var req proxyReorderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if err := h.svc.ReorderEntries(r.Context(), req.IDs); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ProxyHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的规则 ID")
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (req proxyRequest) resolveName() *string {
	if req.Name != nil {
		return req.Name
	}
	return req.Remark
}

func (req proxyRequest) hosts() []string {
	if len(req.Hosts) > 0 {
		return req.Hosts
	}
	if req.Domain != "" {
		return []string{req.Domain}
	}
	return nil
}

func intDefault(v *int, fallback int) int {
	if v == nil {
		return fallback
	}
	return *v
}

func parseID(raw string) (int64, error) {
	return strconv.ParseInt(raw, 10, 64)
}

func boolDefault(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

func(h *ProxyHandler) createInput(req proxyRequest)(proxy.CreateInput,error){
	hosts := req.hosts()
	if len(hosts) == 0 {
		return proxy.CreateInput{}, fmt.Errorf("至少需要一个前端域名")
	}

	listenPort := intDefault(req.ListenPort, h.cfg.DefaultListenPort(boolDefault(req.HTTPSEnabled, true)))
	name := ""
	if resolved := req.resolveName(); resolved != nil {
		name = *resolved
	}
	return proxy.CreateInput{
		EntryID:      req.EntryID,
		Upstream:     req.Upstream,
		ListenPort:   listenPort,
		ListenIPv4:   boolDefault(req.ListenIPv4, true),
		ListenIPv6:   boolDefault(req.ListenIPv6, false),
		Hosts:        hosts,
		HTTPSEnabled: boolDefault(req.HTTPSEnabled, true),
		HTTPRedirect: boolDefault(req.HTTPRedirect, true),
		Enabled:      boolDefault(req.Enabled, true),
		Name:         name,
		Security:     req.securityInput(),
	},nil
}

func(req proxyRequest) updateInput()proxy.UpdateInput{
	in := proxy.UpdateInput{}
	if req.EntryID != nil {
		in.EntryID = req.EntryID
	}
	if req.Upstream != "" {
		in.Upstream = &req.Upstream
	}
	if req.ListenPort != nil {
		in.ListenPort = req.ListenPort
	}
	if req.ListenIPv4 != nil {
		in.ListenIPv4 = req.ListenIPv4
	}
	if req.ListenIPv6 != nil {
		in.ListenIPv6 = req.ListenIPv6
	}
	if hosts := req.hosts(); len(hosts) > 0 {
		in.Hosts = &hosts
	}
	if req.HTTPSEnabled != nil {
		in.HTTPSEnabled = req.HTTPSEnabled
	}
	if req.HTTPRedirect != nil {
		in.HTTPRedirect = req.HTTPRedirect
	}
	if req.Enabled != nil {
		in.Enabled = req.Enabled
	}
	if resolved := req.resolveName(); resolved != nil {
		in.Name = resolved
	}
	if req.Security != nil {
		sec := req.securityInput()
		in.Security = &sec
	}


	return in
}

func(h *ProxyHandler) SaveBatch(w http.ResponseWriter,r *http.Request){
	r.Body=http.MaxBytesReader(w,r.Body,1<<20)
	var req struct{
		UpdateID int64 `json:"update_id"`
		Update *proxyRequest `json:"update"`
		Create []proxyRequest `json:"create"`
	}
	if err:=json.NewDecoder(r.Body).Decode(&req);err!=nil{
		writeError(r,w,http.StatusBadRequest,"请求格式无效");return
	}
	if (req.Update==nil)!=(req.UpdateID==0)||req.UpdateID<0||len(req.Create)>100{
		writeError(r,w,http.StatusBadRequest,"无效的批量操作");return
	}
	creates:=make([]proxy.CreateInput,0,len(req.Create))
	for _,item:=range req.Create{
		in,err:=h.createInput(item)
		if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
		creates=append(creates,in)
	}
	var update *proxy.UpdateInput
	if req.Update!=nil{in:=req.Update.updateInput();update=&in}
	rows,err:=h.svc.SaveBatch(r.Context(),req.UpdateID,update,creates)
	if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
	writeJSON(w,http.StatusOK,proxy.RulesForAPI(rows))
}
