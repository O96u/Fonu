package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/fonu/fonu/internal/ddns"
	"github.com/fonu/fonu/internal/publicip"
)

type DDNSHandler struct {
	svc *ddns.Service
	onNetworkChanged func()
}

func NewDDNSHandler(svc *ddns.Service) *DDNSHandler {
	return &DDNSHandler{svc: svc}
}

type ddnsRequest struct {
	Provider    string   `json:"provider"`
	Remark      *string  `json:"remark"`
	RootDomain  string   `json:"root_domain"`
	RecordName  string   `json:"record_name"`
	RecordNames []string `json:"record_names"`
	Domains     []string `json:"domains"`
	IPv4Enabled *bool    `json:"ipv4_enabled"`
	IPv6Enabled *bool  `json:"ipv6_enabled"`
	Enabled     *bool  `json:"enabled"`
	APIToken    string `json:"api_token"`
	APITokenID  string `json:"api_token_id"`
	APISecret   string `json:"api_secret"`
	AcmeOnly    *bool  `json:"acme_only"`
}

func (h *DDNSHandler) toInput(req ddnsRequest) ddns.SaveInput {
	remark := ""
	if req.Remark != nil {
		remark = *req.Remark
	}
	return ddns.SaveInput{
		Provider:    req.Provider,
		Remark:      remark,
		PreserveRemark: req.Remark == nil,
		RootDomain:  req.RootDomain,
		RecordName:  req.RecordName,
		RecordNames: req.RecordNames,
		Domains:     req.Domains,
		IPv4Enabled: boolDefault(req.IPv4Enabled, true),
		IPv6Enabled: boolDefault(req.IPv6Enabled, false),
		Enabled:     boolDefault(req.Enabled, true),
		AcmeOnly:    boolDefault(req.AcmeOnly, false),
		APIToken:    req.APIToken,
		APITokenID:  req.APITokenID,
		APISecret:   req.APISecret,
	}
}

func (h *DDNSHandler) List(w http.ResponseWriter, r *http.Request) {
	var configs []ddns.Config
	var err error
	switch {
	case r.URL.Query().Get("for_acme") == "1":
		configs, err = h.svc.ListForACME(r.Context())
	case r.URL.Query().Get("lite") == "1":
		configs, err = h.svc.ListLite(r.Context())
	default:
		configs, err = h.svc.List(r.Context())
	}
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取 DDNS 配置失败")
		return
	}
	writeJSON(w, http.StatusOK, configs)
}

func (h *DDNSHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req ddnsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	cfg, err := h.svc.Create(r.Context(), h.toInput(req))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *DDNSHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的配置 ID")
		return
	}
	var req ddnsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	cfg, err := h.svc.Update(r.Context(), id, h.toInput(req))
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func(h *DDNSHandler) SetFlags(w http.ResponseWriter,r *http.Request){
 var req struct{IDs []int64 `json:"ids"`;ddns.TaskFlags}
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,64*1024)).Decode(&req);err!=nil{writeError(r,w,http.StatusBadRequest,"无效开关参数");return}
 rows,err:=h.svc.SetFlags(r.Context(),req.IDs,req.TaskFlags)
 if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
 writeJSON(w,http.StatusOK,rows)
}

func (h *DDNSHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的配置 ID")
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DDNSHandler) Test(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConfigID   int64  `json:"config_id"`
		Provider   string `json:"provider"`
		APIToken   string `json:"api_token"`
		APITokenID string `json:"api_token_id"`
		APISecret  string `json:"api_secret"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	origins, err := h.svc.TestWithOrigins(r.Context(), ddns.TestInput{
		ConfigID:   req.ConfigID,
		Provider:   req.Provider,
		APIToken:   req.APIToken,
		APITokenID: req.APITokenID,
		APISecret:  req.APISecret,
	})
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": "连接成功", "origins": origins})
}

func (h *DDNSHandler) UpdateOne(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, "无效的配置 ID")
		return
	}
	cfg, err := h.svc.UpdateNow(r.Context(), id)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *DDNSHandler) UpdateAll(w http.ResponseWriter, r *http.Request) {
 if r.URL.Query().Get("report")=="1"{
  report,err:=h.svc.UpdateAllReport(r.Context());if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};writeJSON(w,http.StatusOK,report);return
 }
	configs, err := h.svc.UpdateAll(r.Context())
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, configs)
}

func (h *DDNSHandler) GetNetwork(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.svc.NetworkConfig(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取动态域名网络设置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config":cfg, "defaults":publicip.DefaultNetworkConfig(), "interfaces":publicip.InterfaceNames()})
}

func readDDNSNetwork(w http.ResponseWriter, r *http.Request) (publicip.NetworkConfig, bool) {
	var cfg publicip.NetworkConfig
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return cfg, false
	}
	if err := cfg.Validate(); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return cfg, false
	}
	return cfg, true
}

func (h *DDNSHandler) SaveNetwork(w http.ResponseWriter, r *http.Request) {
	cfg, ok := readDDNSNetwork(w, r)
	if !ok { return }
	if err := h.svc.SaveNetworkConfig(r.Context(), cfg); err != nil {
		writeError(r, w, http.StatusInternalServerError, "保存动态域名网络设置失败")
		return
	}
	if h.onNetworkChanged != nil { h.onNetworkChanged() }
	writeJSON(w, http.StatusOK, cfg)
}

func (h *DDNSHandler) TestNetwork(w http.ResponseWriter, r *http.Request) {
	cfg, ok := readDDNSNetwork(w, r)
	if !ok { return }
	result, err := publicip.ProbeWithConfig(r.Context(), cfg)
	if err != nil { writeError(r,w,http.StatusBadRequest,err.Error()); return }
	writeJSON(w, http.StatusOK, result)
}
