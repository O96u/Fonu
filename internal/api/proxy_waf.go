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
	}
	if err := json.NewDecoder(http.MaxBytesReader(w,r.Body,32*1024)).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	rows, err := h.svc.UpdateWAFPolicies(r.Context(), req.IDs, req.Mode, req.ProfileID)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, proxy.RulesForAPI(rows))
}
