package api

import (
	"encoding/json"
	"net/http"

	"github.com/fonu/fonu/internal/proxy"
)

func (h *ProxyHandler) UpdateWAFModes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []int64 `json:"ids"`
		Mode *string `json:"mode"`
		ProfileID *string `json:"profile_id"`
  Whitelist *[]string `json:"ip_whitelist"`
  WhitelistWAF *string `json:"ip_whitelist_waf"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w,r.Body,32*1024)).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	rows, err := h.svc.UpdateWAFPoliciesAndWhitelist(r.Context(), req.IDs, req.Mode, req.ProfileID,req.Whitelist,req.WhitelistWAF)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, proxy.RulesForAPI(rows))
}
