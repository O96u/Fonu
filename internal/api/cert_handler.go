package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
 "strconv"

	certstore "github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/acme"
	"github.com/fonu/fonu/internal/certexport"
)

type CertHandler struct {
	svc    *acme.Service
	export *certexport.Service
}

func NewCertHandler(svc *acme.Service, export *certexport.Service) *CertHandler {
	return &CertHandler{svc: svc, export: export}
}

func (h *CertHandler) List(w http.ResponseWriter, r *http.Request) {
	records, err := h.svc.List(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取证书失败")
		return
	}
	for i := range records {
		records[i].Export = records[i].Export.RedactSecrets()
	}
	writeJSON(w, http.StatusOK, records)
}

func (h *CertHandler) ExportPaths(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.export.PathHints())
}

func (h *CertHandler) Options(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, []map[string]string{
		{"value": acme.CALetsEncrypt, "label": acme.CALabel(acme.CALetsEncrypt)},
		{"value": acme.CAZeroSSL, "label": acme.CALabel(acme.CAZeroSSL)},
		{"value": acme.CABuypass, "label": acme.CALabel(acme.CABuypass)},
		{"value": acme.CABuypassTest, "label": acme.CALabel(acme.CABuypassTest)},
		{"value": acme.CAGoogle, "label": acme.CALabel(acme.CAGoogle)},
		{"value": acme.CASSLcom, "label": acme.CALabel(acme.CASSLcom)},
		{"value": acme.CAFreeSSL, "label": acme.CALabel(acme.CAFreeSSL)},
		{"value": acme.CAActalis, "label": acme.CALabel(acme.CAActalis)},
		{"value": acme.CACustom, "label": acme.CALabel(acme.CACustom)},
		{"value": acme.CALetsEncryptStaging, "label": acme.CALabel(acme.CALetsEncryptStaging)},
	})
}

func (h *CertHandler) Apply(w http.ResponseWriter, r *http.Request) {
	var req struct {
 ReplaceDomain string `json:"replace_domain"`
		AutoRenew *bool `json:"auto_renew"`
		Domain         string                 `json:"domain"`
		DNSZone        string                 `json:"dns_zone"`
		DDNSConfigID   int64                  `json:"ddns_config_id"`
		DNS            acme.InlineDNS         `json:"dns"`
		SaveDNSProfile bool                   `json:"save_dns_profile"`
		DNSProfileName string                 `json:"dns_profile_name"`
		Domains        []string               `json:"domains"`
		CA             string                 `json:"ca"`
		Email          string                 `json:"email"`
		Name           string                 `json:"name"`
		Export         certstore.ExportConfig `json:"export"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	domains := req.Domains
	if len(domains) == 0 && strings.TrimSpace(req.Domain) != "" {
		domains = []string{req.Domain}
	}
	jobID, err := h.svc.StartApply(r.Context(), domains, req.CA, req.Email, acme.ApplyOptions{
		AutoRenew: req.AutoRenew,
 ReplaceDomain:strings.TrimSpace(req.ReplaceDomain),
		DDNSConfigID:   req.DDNSConfigID,
		InlineDNS:      req.DNS,
		SaveDNSProfile: req.SaveDNSProfile,
		DNSProfileName: req.DNSProfileName,
		Export:         req.Export,
	}, req.Name)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

func (h *CertHandler) ActiveApplyJob(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,map[string]string{"job_id":h.svc.ActiveApplyJob()})
}
func (h *CertHandler) ApplyJobStatus(w http.ResponseWriter,r *http.Request){
 status,ok:=h.svc.ApplyJobStatus(r.PathValue("id"));if !ok{writeError(r,w,404,"任务不存在或已过期");return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,status)
}
func (h *CertHandler) CancelApplyJob(w http.ResponseWriter,r *http.Request){
 if !h.svc.CancelApplyJob(r.PathValue("id")){writeError(r,w,409,"任务已结束或不存在，请刷新状态");return}
 writeJSON(w,200,map[string]bool{"ok":true})
}
func (h *CertHandler) ApplyJobStream(w http.ResponseWriter, r *http.Request) {
	jobID := strings.TrimSpace(r.PathValue("id"))
	if jobID == "" {
		writeError(r, w, http.StatusBadRequest, "无效的任务 ID")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(r, w, http.StatusInternalServerError, "SSE 不可用")
		return
	}
	if err := h.svc.StreamJob(r.Context(), w, jobID, func() error {
		flusher.Flush()
		return nil
	}); err != nil {
		return
	}
}

func (h *CertHandler) Import(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Certificate string                 `json:"certificate"`
		PrivateKey  string                 `json:"private_key"`
		CertPath    string                 `json:"cert_path"`
		KeyPath     string                 `json:"key_path"`
		Export      certstore.ExportConfig `json:"export"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	record, err := h.svc.Import(r.Context(), req.Certificate, req.PrivateKey, req.CertPath, req.KeyPath, req.Export)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, redactCertRecord(record))
}

func (h *CertHandler) SetDNSConfig(w http.ResponseWriter,r *http.Request) {
	var req struct { ID *int64 `json:"dns_config_id"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ID == nil { writeError(r,w,http.StatusBadRequest,"请选择 DNS 凭证"); return }
	rec,err := h.svc.SetDNSConfig(r.Context(),r.PathValue("domain"),*req.ID)
	if err != nil { writeError(r,w,http.StatusBadRequest,err.Error()); return }
	writeJSON(w,http.StatusOK,redactCertRecord(rec))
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

func (h *CertHandler) SetAutoRenew(w http.ResponseWriter, r *http.Request) {
	var req struct { AutoRenew *bool `json:"auto_renew"` }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.AutoRenew == nil { writeError(r,w,http.StatusBadRequest,"请选择自动续签状态"); return }
	record, err := h.svc.SetAutoRenew(r.Context(), strings.TrimSpace(r.PathValue("domain")), *req.AutoRenew)
	if err != nil { writeError(r,w,http.StatusBadRequest,err.Error()); return }
	writeJSON(w,http.StatusOK,redactCertRecord(record))
}

func (h *CertHandler) Update(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.PathValue("domain"))
	if domain == "" {
		writeError(r, w, http.StatusBadRequest, "域名不能为空")
		return
	}
	var req struct {
		Name        string                 `json:"name"`
		Export      certstore.ExportConfig `json:"export"`
		Certificate string                 `json:"certificate"`
		PrivateKey  string                 `json:"private_key"`
        DNSConfigID *int64 `json:"dns_config_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r, w, http.StatusBadRequest, "请求格式无效")
		return
	}
	record, err := h.svc.Update(r.Context(), domain, req.Name, req.Export, req.Certificate, req.PrivateKey, req.DNSConfigID)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, redactCertRecord(record))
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

func redactCertRecord(rec certstore.Record) certstore.Record {
	rec.Export = rec.Export.RedactSecrets()
	return rec
}

func (h *CertHandler) Download(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.PathValue("domain"))
	if domain == "" {
		writeError(r, w, http.StatusBadRequest, "域名不能为空")
		return
	}
	part := r.URL.Query().Get("part")
	filename, contentType, data, err := h.svc.Download(r.Context(), domain, part)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *CertHandler) Delete(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.PathValue("domain"))
	if domain == "" {
		writeError(r, w, http.StatusBadRequest, "域名不能为空")
		return
	}
	if err := h.svc.Delete(r.Context(), domain); err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "证书已删除"})
}

func (h *CertHandler) Renew(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain string `json:"domain"`
		CA     string `json:"ca"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	record, err := h.svc.Renew(r.Context(), req.Domain, req.CA)
	if err != nil {
		writeError(r, w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, redactCertRecord(record))
}

func(h *CertHandler) PreviewImportBundle(w http.ResponseWriter,r *http.Request){
 var req struct{Files []certstore.ImportBundleFile `json:"files"`;Password string `json:"password"`}
 r.Body=http.MaxBytesReader(w,r.Body,12<<20)
 if err:=json.NewDecoder(r.Body).Decode(&req);err!=nil{writeError(r,w,400,"文件格式无效或大小超限");return}
 out,err:=certstore.MatchImportBundle(req.Files,req.Password);if err!=nil{writeError(r,w,400,err.Error());return}
 for i:=range out.Pairs{
  pair:=&out.Pairs[i]
  if _,err=h.svc.PreviewImport(r.Context(),pair.Certificate,pair.PrivateKey,"","");err!=nil{pair.Error=err.Error()}
 }
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,out)
}
func(h *CertHandler) PreviewImport(w http.ResponseWriter,r *http.Request){
 var req struct{Certificate string `json:"certificate"`;PrivateKey string `json:"private_key"`;CertPath string `json:"cert_path"`;KeyPath string `json:"key_path"`}
 r.Body=http.MaxBytesReader(w,r.Body,4<<20)
 if err:=json.NewDecoder(r.Body).Decode(&req);err!=nil{writeError(r,w,400,"请求格式无效或文件过大");return}
 info,err:=h.svc.PreviewImport(r.Context(),req.Certificate,req.PrivateKey,req.CertPath,req.KeyPath)
 if err!=nil{writeError(r,w,400,err.Error());return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,info)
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
