package api
import (
	"encoding/json"
	"net/http"
	"net/netip"
	"mime"
	"errors"
	"io/fs"
	"github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/proxy"
)
func(h *ProxyHandler) WAFProfiles(w http.ResponseWriter,r *http.Request){
	state,err:=h.svc.WAFProfiles(r.Context())
	if err!=nil{writeError(r,w,http.StatusInternalServerError,err.Error());return}
	writeJSON(w,http.StatusOK,state)
}
func(h *ProxyHandler) DownloadWAFRule(w http.ResponseWriter,r *http.Request){
	name:=r.PathValue("name")
	data,err:=nativegateway.ReadRuleFile(name)
	if err!=nil{
		if errors.Is(err,fs.ErrNotExist){writeError(r,w,http.StatusNotFound,"规则文件不存在");return}
		writeError(r,w,http.StatusInternalServerError,"读取规则文件失败");return
	}
	w.Header().Set("Content-Type","application/octet-stream")
	w.Header().Set("Content-Disposition",mime.FormatMediaType("attachment",map[string]string{"filename":name}))
	w.Header().Set("X-Content-Type-Options","nosniff")
	w.Header().Set("Cache-Control","no-store")
	_,_=w.Write(data)
}
func(h *ProxyHandler) SaveWAFProfiles(w http.ResponseWriter,r *http.Request){
	var req struct{
		Config proxy.WAFProfiles `json:"config"`
		Revision string `json:"revision"`
		Rollback bool `json:"rollback"`
	}
	dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,512*1024))
	dec.DisallowUnknownFields()
	if err:=dec.Decode(&req);err!=nil{writeError(r,w,http.StatusBadRequest,"规则组请求格式无效");return}
	state,err:=h.svc.SaveWAFProfiles(r.Context(),req.Config,req.Revision,req.Rollback)
	if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
	writeJSON(w,http.StatusOK,state)
}
func(h *ProxyHandler) WAFBans(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,h.svc.WAFBans())}
func(h *ProxyHandler) ReleaseWAFBan(w http.ResponseWriter,r *http.Request){
	var req struct{
		ServiceID int64 `json:"service_id"`
		IP string `json:"ip"`
	}
	if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,4096)).Decode(&req);err!=nil{writeError(r,w,http.StatusBadRequest,"请求格式无效");return}
	ip,err:=netip.ParseAddr(req.IP)
	if err!=nil||ip.Zone()!=""||req.ServiceID<1{writeError(r,w,http.StatusBadRequest,"服务或 IP 无效");return}
	h.svc.ReleaseWAFBan(req.ServiceID,ip)
	writeJSON(w,http.StatusOK,map[string]bool{"released":true})
}
