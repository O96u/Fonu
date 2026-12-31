//go:build !fnstore

package api

import (
 "encoding/json"
 "net/http"
 "strconv"
 "strings"

 certstore "github.com/fonu/fonu/internal/certificate"
 "github.com/fonu/fonu/internal/certexport"
)

func (r *Router) registerDeploymentRoutes(protect func(string, http.HandlerFunc)) {
 protect("GET /api/certificate-ssh-hosts",r.certHandler.SSHHosts)
 protect("POST /api/certificate-ssh-hosts",r.certHandler.SaveSSHHost)
 protect("POST /api/certificate-ssh-hosts/probe-key",r.certHandler.ProbeSSHHostKey)
 protect("POST /api/certificate-ssh-hosts/test-draft",r.certHandler.TestSSHHostDraft)
 protect("PUT /api/certificate-ssh-hosts/{id}",r.certHandler.SaveSSHHost)
 protect("DELETE /api/certificate-ssh-hosts/{id}",r.certHandler.DeleteSSHHost)
 protect("POST /api/certificate-ssh-hosts/{id}/test",r.certHandler.TestSSHHost)
	protect("GET /api/certificates/export-paths", r.certHandler.ExportPaths)
	protect("POST /api/certificates/ssh-test", r.certHandler.TestSSH)
 protect("POST /api/certificates/local-directory-test",r.certHandler.TestLocalDirectory)
	protect("GET /api/certificates/{domain}/deployment-history", r.certHandler.DeploymentHistory)
 protect("GET /api/certificates/{domain}/deployment-targets",r.certHandler.DeploymentTargets)
	protect("POST /api/certificates/{domain}/export/sync", r.certHandler.SyncExport)
}

func (h *CertHandler) ExportPaths(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.export.PathHints())
}

func (h *CertHandler) TestSSH(w http.ResponseWriter,r *http.Request) {
	var req struct { Domain string `json:"domain"`; SSH certstore.SSHExportConfig `json:"ssh"`; WriteTest bool `json:"write_test"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil { writeError(r,w,http.StatusBadRequest,"请求格式无效"); return }
	if err := h.export.TestSSH(r.Context(),req.Domain,req.SSH,req.WriteTest); err != nil { writeError(r,w,http.StatusBadRequest,err.Error()); return }
	writeJSON(w,http.StatusOK,map[string]bool{"ok":true})
}
func (h *CertHandler) DeploymentHistory(w http.ResponseWriter,r *http.Request) {
	rows,err := h.export.DeploymentHistory(r.Context(),r.PathValue("domain"))
	if err != nil { writeError(r,w,http.StatusInternalServerError,"读取部署历史失败"); return }
	writeJSON(w,http.StatusOK,rows)
}

func (h *CertHandler) SyncExport(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.PathValue("domain"))
	if domain == "" {
		writeError(r, w, http.StatusBadRequest, "域名不能为空")
		return
	}
	rec, err := h.svc.Deploy(r.Context(), domain)
	if err != nil {
		writeError(r, w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, redactCertRecord(rec))
}

func(h *CertHandler) ProbeSSHHostKey(w http.ResponseWriter,r *http.Request){
 var cfg certstore.SSHExportConfig
 r.Body=http.MaxBytesReader(w,r.Body,16<<10)
 if err:=json.NewDecoder(r.Body).Decode(&cfg);err!=nil{writeError(r,w,400,"无效的 SSH 连接参数");return}
 fingerprint,err:=certexport.ProbeSSHHostKey(r.Context(),cfg)
 if err!=nil{writeError(r,w,400,err.Error());return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]string{"fingerprint":fingerprint})
}
func(h *CertHandler) TestSSHHostDraft(w http.ResponseWriter,r *http.Request){
 var req certstore.SSHHost;r.Body=http.MaxBytesReader(w,r.Body,2<<20)
 if err:=json.NewDecoder(r.Body).Decode(&req);err!=nil||req.ID<0{writeError(r,w,400,"无效的 SSH 主机参数");return}
 algorithm,err:=h.export.TestSSHHostDraft(r.Context(),req);if err!=nil{writeError(r,w,400,err.Error());return}
 writeJSON(w,200,map[string]any{"ok":true,"key_algorithm":algorithm})
}
func(h *CertHandler) SSHHosts(w http.ResponseWriter,r *http.Request){
 rows,err:=h.export.ListSSHHosts(r.Context());if err!=nil{writeError(r,w,500,"读取 SSH 主机失败");return};w.Header().Set("Cache-Control","no-store");writeJSON(w,200,rows)
}
func(h *CertHandler) SaveSSHHost(w http.ResponseWriter,r *http.Request){
 var req certstore.SSHHost;r.Body=http.MaxBytesReader(w,r.Body,2<<20)
 if err:=json.NewDecoder(r.Body).Decode(&req);err!=nil{writeError(r,w,400,"请求格式无效");return}
 req.ID=0
 if r.Method=="PUT"{id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeError(r,w,400,"主机 ID 无效");return};req.ID=id}
 id,err:=h.svc.SaveSSHHost(r.Context(),req);if err!=nil{writeError(r,w,400,err.Error());return};writeJSON(w,200,map[string]int64{"id":id})
}
func(h *CertHandler) DeleteSSHHost(w http.ResponseWriter,r *http.Request){
 id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeError(r,w,400,"主机 ID 无效");return}
 if err=h.svc.DeleteSSHHost(r.Context(),id);err!=nil{writeError(r,w,400,err.Error());return};writeJSON(w,200,map[string]bool{"ok":true})
}
func(h *CertHandler) TestSSHHost(w http.ResponseWriter,r *http.Request){
 id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeError(r,w,400,"主机 ID 无效");return}
 if err=h.export.TestSSHHost(r.Context(),id);err!=nil{writeError(r,w,400,err.Error());return};writeJSON(w,200,map[string]bool{"ok":true})
}

func(h *CertHandler) DeploymentTargets(w http.ResponseWriter,r *http.Request){
 rows,err:=h.export.DeploymentTargets(r.Context(),r.PathValue("domain"));if err!=nil{writeError(r,w,500,"读取部署目标状态失败");return};writeJSON(w,200,rows)
}

func(h *CertHandler) TestLocalDirectory(w http.ResponseWriter,r *http.Request){
 var req struct{Path string `json:"path"`}
 if err:=json.NewDecoder(r.Body).Decode(&req);err!=nil{writeError(r,w,400,"请求格式无效");return}
 if err:=h.export.TestLocalDirectory(req.Path);err!=nil{writeError(r,w,400,err.Error());return};writeJSON(w,200,map[string]bool{"ok":true})
}
