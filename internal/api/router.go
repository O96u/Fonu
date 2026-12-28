package api

import (
	"context"
	"io/fs"
 "encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"
 "github.com/fonu/fonu/internal/nativegateway"
 "strconv"

	"github.com/fonu/fonu/internal/auth"
 "github.com/fonu/fonu/internal/iplocate"
)

func NewRouter(deps Deps) http.Handler {
	logsHandler := NewLogsHandler(deps.Config, deps.Proxy, deps.IPLocate)
 logsHandler.waf=deps.WAFLogs
 logsHandler.ingest=deps.Ingest
 logsHandler.settings=deps.Settings
 logsHandler.appWriter=deps.AppLogWriter
 logsHandler.frp=deps.FRP
 logsHandler.analytics=deps.Analytics
	r := &Router{
		authHandler:      NewAuthHandler(deps.Auth, deps.Notify),
		proxyHandler:     NewProxyHandler(deps.Config, deps.Proxy, logsHandler, deps.Traffic),
		statusHandler:    NewStatusHandler(deps.Config, deps.Proxy, deps.DDNS, deps.ACME, deps.Analytics, deps.StartedAt),
		ddnsHandler:      NewDDNSHandler(deps.DDNS),
		certHandler:      NewCertHandler(deps.ACME, deps.CertExport),
		settingsHandler:  NewSettingsHandler(deps.Settings, deps.Proxy, deps.Notify),
		logsHandler:      logsHandler,
		backupHandler:    NewBackupHandler(deps.Backup),
		discoveryHandler: NewDiscoveryHandler(deps.Discovery),
		authSvc:          deps.Auth,
		staticFS:         deps.StaticFS,
	}

	r.ddnsHandler.onNetworkChanged = r.statusHandler.InvalidatePublicIP
 r.settingsHandler.onRetentionChanged=func(){logsHandler.invalidateLogSummary();if deps.RetentionChanged!=nil{deps.RetentionChanged()}}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/version", Version(deps.Config))
	mux.HandleFunc("GET /api/auth/status", r.authHandler.Status)
	mux.HandleFunc("POST /api/auth/setup", r.authHandler.Setup)
	mux.HandleFunc("POST /api/auth/login", r.authHandler.Login)
	mux.HandleFunc("POST /api/auth/logout", r.authHandler.Logout)

	protect := func(pattern string, handler http.HandlerFunc) {
		mux.Handle(pattern, RequireAuth(deps.Auth)(http.HandlerFunc(handler)))
	}

	if deps.Settings!=nil{
  mcpHandler:=newMCP(deps,logsHandler)
  mux.Handle("/mcp",mcpHandler)
  protect("POST /api/settings/mcp/test",mcpHandler.testConnection)
  protect("GET /api/settings/mcp/audit",mcpHandler.audit)
  protect("GET /api/settings/mcp",mcpHandler.settings)
  protect("GET /api/settings/mcp/approvals",mcpHandler.approvals)
  protect("GET /api/settings/mcp/history",mcpHandler.history)
  protect("POST /api/settings/mcp/history",mcpHandler.history)
  protect("POST /api/settings/mcp/approvals",mcpHandler.approvals)
  protect("POST /api/settings/mcp",mcpHandler.settings)
  adminAccess:=newAdminAccessHandler(deps.Settings)
  protect("GET /api/settings/admin-access",adminAccess.Get)
  protect("PUT /api/settings/admin-access",adminAccess.Put)
 }
 protect("POST /api/auth/password", r.authHandler.ChangePassword)
	protect("POST /api/auth/username", r.authHandler.ChangeUsername)
	protect("PUT /api/auth/account", r.authHandler.UpdateAccount)
	protect("GET /api/status", r.statusHandler.Get)
 if deps.WAFLogs!=nil{
  protect("GET /api/waf/summary",func(w http.ResponseWriter,r *http.Request){var id int64;if raw:=r.URL.Query().Get("service_id");raw!=""{var e error;id,e=strconv.ParseInt(raw,10,64);if e!=nil||id<1{writeError(r,w,http.StatusBadRequest,"无效服务 ID");return}};result,err:=deps.WAFLogs.Summary24hForService(r.Context(),id);if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取 WAF 统计失败");return};writeJSON(w,http.StatusOK,result)})
 }
 if deps.NativeGateway!=nil{
  protect("GET /api/native-gateway/compatibility",func(w http.ResponseWriter,r *http.Request){result,err:=deps.Proxy.NativeCompatibility(r.Context());if err!=nil{writeError(r,w,http.StatusInternalServerError,"读取代理配置检查失败");return};writeJSON(w,http.StatusOK,result)})
  protect("GET /api/native-gateway/status",func(w http.ResponseWriter,r *http.Request){st:=deps.NativeGateway.Status();engine,live,completed,failed:=deps.Proxy.EngineStatus();st.ProductionEngine=engine;var partial,partialBlocked uint64;if deps.WAFLogs!=nil{partial,partialBlocked=deps.WAFLogs.PartialCounts()};writeJSON(w,http.StatusOK,struct{nativegateway.Status;Live nativegateway.LiveStatus `json:"live"`;AccessCompleted uint64 `json:"access_completed"`;AccessFailed uint64 `json:"access_failed"`;LivePartial uint64 `json:"live_partial"`;LivePartialBlocked uint64 `json:"live_partial_blocked"`}{st,live,completed,failed,partial,partialBlocked})})
  protect("POST /api/native-gateway/self-test",func(w http.ResponseWriter,r *http.Request){result,err:=deps.NativeGateway.SelfTest();if err!=nil{writeError(r,w,http.StatusServiceUnavailable,"防护引擎自检失败，请检查系统日志");return};writeJSON(w,http.StatusOK,result)})
 }
 protect("GET /api/public-ip",r.statusHandler.PublicIP)
 protect("GET /api/ddns/network", r.ddnsHandler.GetNetwork)
 protect("PUT /api/ddns/network", r.ddnsHandler.SaveNetwork)
 protect("POST /api/ddns/network/test", r.ddnsHandler.TestNetwork)
	protect("GET /api/runtime", r.statusHandler.Runtime)
 protect("GET /api/runtime/heap-profile", r.statusHandler.HeapProfile)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Cache-Control", "no-store"); w.WriteHeader(http.StatusOK); _, _ = w.Write([]byte("ok\n")) })
	if deps.Analytics != nil {
		awarenessHandler := NewAwarenessHandler(deps.Analytics, deps.IPLocate)
		protect("GET /api/awareness/live", awarenessHandler.Live)
		analyticsHandler := NewAnalyticsHandler(deps.Analytics)
		protect("GET /api/analytics/overview", analyticsHandler.Overview)
		protect("GET /api/analytics/detail", analyticsHandler.Detail)
	}
	protect("GET /api/proxy-groups", r.proxyHandler.BusinessGroups)
	protect("POST /api/proxy-groups", r.proxyHandler.ChangeBusinessGroups)
	protect("GET /api/proxies", r.proxyHandler.List)
	protect("PUT /api/waf/services/mode", r.proxyHandler.UpdateWAFModes)
	protect("GET /api/waf/profiles", r.proxyHandler.WAFProfiles)
	protect("GET /api/waf/rules/{name}/download", r.proxyHandler.DownloadWAFRule)
	protect("PUT /api/waf/profiles", r.proxyHandler.SaveWAFProfiles)
	protect("GET /api/waf/bans", r.proxyHandler.WAFBans)
	protect("POST /api/waf/bans/release", r.proxyHandler.ReleaseWAFBan)
	protect("GET /api/proxies/{id}/favicon", r.proxyHandler.Favicon)
	protect("GET /api/proxy-entries", r.proxyHandler.ListEntries)
	protect("POST /api/proxy-entries", r.proxyHandler.CreateEntry)
	protect("PUT /api/proxy-entries/reorder", r.proxyHandler.ReorderEntries)
	protect("PUT /api/proxy-entries/{id}", r.proxyHandler.UpdateEntry)
	protect("POST /api/proxy-entries/{id}/clone", r.proxyHandler.CloneEntry)
	protect("DELETE /api/proxy-entries/{id}", r.proxyHandler.DeleteEntry)
	protect("GET /api/proxies/traffic", r.proxyHandler.Traffic)
	protect("GET /api/proxies/traffic/snapshot", r.proxyHandler.TrafficSnapshot)
	protect("GET /api/proxies/{id}/diagnostics", r.proxyHandler.Diagnostics)
	protect("POST /api/proxies/{id}/diagnostics", r.proxyHandler.RunDiagnostics)
	protect("POST /api/proxies", r.proxyHandler.Create)
	protect("POST /api/proxies/batch", r.proxyHandler.SaveBatch)
	protect("POST /api/proxies/access-blacklist", r.proxyHandler.AccessBlacklist)
	protect("POST /api/proxies/global-blacklist", r.proxyHandler.GlobalBlacklist)
	protect("POST /api/proxies/log-blacklist", r.proxyHandler.LogBlacklist)
	protect("POST /api/proxies/log-blacklist-status", r.proxyHandler.LogBlacklistStatus)
	protect("PUT /api/proxies/reorder", r.proxyHandler.Reorder)
	protect("PUT /api/proxies/{id}", r.proxyHandler.Update)
	protect("DELETE /api/proxies/{id}", r.proxyHandler.Delete)
	protect("GET /api/proxies/{id}/logs/stream", r.proxyHandler.StreamLogs)
	protect("GET /api/proxies/{id}/clients", r.proxyHandler.Clients)
	protect("GET /api/ddns", r.ddnsHandler.List)
	protect("POST /api/ddns", r.ddnsHandler.Create)
	protect("PUT /api/ddns/{id}", r.ddnsHandler.Update)
 protect("PATCH /api/ddns/flags", r.ddnsHandler.SetFlags)
	protect("DELETE /api/ddns/{id}", r.ddnsHandler.Delete)
	protect("POST /api/ddns/test", r.ddnsHandler.Test)
	protect("POST /api/ddns/update", r.ddnsHandler.UpdateAll)
	protect("POST /api/ddns/{id}/update", r.ddnsHandler.UpdateOne)
	dnsheHandler := NewDNSHEHandler(deps.DNSHERenew, deps.DDNS)
	protect("GET /api/dnshe/accounts", dnsheHandler.ListAccounts)
	protect("POST /api/dnshe/accounts", dnsheHandler.CreateAccount)
	protect("PUT /api/dnshe/accounts/reorder", dnsheHandler.ReorderAccounts)
	protect("PUT /api/dnshe/accounts/{id}", dnsheHandler.UpdateAccount)
	protect("DELETE /api/dnshe/accounts/{id}", dnsheHandler.DeleteAccount)
	protect("GET /api/dnshe/accounts/{id}/credentials", dnsheHandler.RevealCredentials)
	protect("POST /api/dnshe/accounts/{id}/push-to-ddns", dnsheHandler.PushToDDNS)
	protect("GET /api/dnshe/accounts/{id}/domains", dnsheHandler.ListDomains)
	protect("POST /api/dnshe/accounts/{id}/domains/{subId}/renew", dnsheHandler.RenewDomain)
	protect("POST /api/dnshe/accounts/{id}/domains/{subId}/delete", dnsheHandler.DeleteDomain)
	protect("PUT /api/dnshe/accounts/{id}/domains/reorder", dnsheHandler.ReorderDomains)
	protect("POST /api/dnshe/accounts/{id}/domains/register", dnsheHandler.RegisterDomain)
	protect("PUT /api/dnshe/domains/auto-renew", dnsheHandler.SetDomainAutoRenew)
	protect("GET /api/dnshe/accounts/{id}/gifts", dnsheHandler.ListGifts)
	protect("POST /api/dnshe/accounts/{id}/gifts", dnsheHandler.InitiateGift)
	protect("POST /api/dnshe/accounts/{id}/gifts/accept", dnsheHandler.AcceptGift)
	protect("POST /api/dnshe/accounts/{id}/gifts/{giftId}/cancel", dnsheHandler.CancelGift)
	protect("GET /api/certificates", r.certHandler.List)
 protect("GET /api/certificate-ssh-hosts",r.certHandler.SSHHosts)
 protect("POST /api/certificate-ssh-hosts",r.certHandler.SaveSSHHost)
 protect("POST /api/certificate-ssh-hosts/probe-key",r.certHandler.ProbeSSHHostKey)
 protect("POST /api/certificate-ssh-hosts/test-draft",r.certHandler.TestSSHHostDraft)
 protect("PUT /api/certificate-ssh-hosts/{id}",r.certHandler.SaveSSHHost)
 protect("DELETE /api/certificate-ssh-hosts/{id}",r.certHandler.DeleteSSHHost)
 protect("POST /api/certificate-ssh-hosts/{id}/test",r.certHandler.TestSSHHost)
	protect("GET /api/certificates/export-paths", r.certHandler.ExportPaths)
	protect("GET /api/certificates/ca-options", r.certHandler.Options)
	protect("POST /api/certificates/apply", r.certHandler.Apply)
	protect("GET /api/certificates/jobs/{id}/stream", r.certHandler.ApplyJobStream)
 protect("GET /api/certificates/jobs/active",r.certHandler.ActiveApplyJob)
 protect("GET /api/certificates/jobs/{id}/status",r.certHandler.ApplyJobStatus)
 protect("POST /api/certificates/jobs/{id}/cancel",r.certHandler.CancelApplyJob)
	protect("POST /api/certificates/import/preview",r.certHandler.PreviewImport)
 protect("POST /api/certificates/import/bundle-preview",r.certHandler.PreviewImportBundle)
 protect("POST /api/certificates/import", r.certHandler.Import)
	protect("POST /api/certificates/renew", r.certHandler.Renew)
	protect("PUT /api/certificates/{domain}", r.certHandler.Update)
	protect("PUT /api/certificates/{domain}/auto-renew", r.certHandler.SetAutoRenew)
	protect("PUT /api/certificates/{domain}/dns-config", r.certHandler.SetDNSConfig)
	protect("POST /api/certificates/ssh-test", r.certHandler.TestSSH)
 protect("POST /api/certificates/local-directory-test",r.certHandler.TestLocalDirectory)
	protect("GET /api/certificates/{domain}/deployment-history", r.certHandler.DeploymentHistory)
 protect("GET /api/certificates/{domain}/deployment-targets",r.certHandler.DeploymentTargets)
	protect("POST /api/certificates/{domain}/export/sync", r.certHandler.SyncExport)
	protect("GET /api/certificates/{domain}/download", r.certHandler.Download)
	protect("DELETE /api/certificates/{domain}", r.certHandler.Delete)
	notifyHandler := NewNotifyHandler(deps.Notify)
	protect("GET /api/settings", r.settingsHandler.Get)
	protect("PUT /api/settings", r.settingsHandler.Put)
	if deps.IPLocate!=nil{
		protect("GET /api/settings/geo/database",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Cache-Control","no-store");writeJSON(w,http.StatusOK,deps.IPLocate.DatabaseStatus())})
		protect("GET /api/settings/geo/github-proxy",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Cache-Control","no-store");writeJSON(w,http.StatusOK,map[string]string{"proxy":deps.IPLocate.GitHubProxy(r.Context())})})
		protect("PUT /api/settings/geo/github-proxy",func(w http.ResponseWriter,r *http.Request){
			var in struct{Proxy string `json:"proxy"`}
			r.Body=http.MaxBytesReader(w,r.Body,1024)
			if json.NewDecoder(r.Body).Decode(&in)!=nil{writeError(r,w,http.StatusBadRequest,"无效 GitHub 代理");return}
			proxy,err:=deps.IPLocate.SaveGitHubProxy(r.Context(),in.Proxy)
			if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
			writeJSON(w,http.StatusOK,map[string]string{"proxy":proxy})
		})
        protect("GET /api/settings/geo/policy",func(w http.ResponseWriter,r *http.Request){
          w.Header().Set("Cache-Control","no-store")
          if deps.Proxy==nil{writeJSON(w,http.StatusOK,map[string]any{});return}
          _,live,_,_:=deps.Proxy.EngineStatus();writeJSON(w,http.StatusOK,live)
        })
        protect("GET /api/settings/geo/provider",func(w http.ResponseWriter,r *http.Request){w.Header().Set("Cache-Control","no-store");writeJSON(w,http.StatusOK,deps.IPLocate.DatasetStatus())})
        protect("POST /api/settings/geo/provider/test",func(w http.ResponseWriter,r *http.Request){
          var in struct{Mode string `json:"mode"`;iplocate.DatasetConfig}
          r.Body=http.MaxBytesReader(w,r.Body,16384)
          if json.NewDecoder(r.Body).Decode(&in)!=nil{writeError(r,w,http.StatusBadRequest,"无效服务配置");return}
          if in.Mode=="builtin"{
           if deps.Proxy==nil{writeError(r,w,http.StatusServiceUnavailable,"网关未初始化");return}
           preview,err:=deps.Proxy.PreviewGeoProvider(r.Context(),nil);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
           db:=deps.IPLocate.XDBStatus();st:=iplocate.DatasetStatus{Mode:"builtin",IPv4Enabled:db.IPv4.Ready,IPv6Enabled:db.IPv6.Ready,ProvinceV4:db.IPv4.Province,ProvinceV6:db.IPv6.Province,CityV4:db.IPv4.City,CityV6:db.IPv6.City,DistrictV4:db.IPv4.District,DistrictV6:db.IPv6.District,ISPV4:db.IPv4.ISP,ISPV6:db.IPv6.ISP,Preview:&preview};writeJSON(w,http.StatusOK,st);return
          }
          if in.Mode!=""&&in.Mode!="custom"{writeError(r,w,http.StatusBadRequest,"无效 IP 数据模式");return}
          if in.Kind!="generated"{writeError(r,w,http.StatusBadRequest,"仅支持本地生成或文件导入");return}
          data,err:=deps.IPLocate.FetchDataset(r.Context(),in.DatasetConfig);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
          st:=data.Status();if deps.Proxy!=nil{preview,err:=deps.Proxy.PreviewGeoProvider(r.Context(),data);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};st.Preview=&preview}
          writeJSON(w,http.StatusOK,st)
        })
        protect("POST /api/settings/geo/provider/local",func(w http.ResponseWriter,r *http.Request){
          if deps.Proxy==nil{writeError(r,w,http.StatusServiceUnavailable,"网关未初始化");return}
          r.Body=http.MaxBytesReader(w,r.Body,iplocate.MaxCIDRImportBytes)
          c,err:=iplocate.ReadLocalCIDR(r.Context(),r.Body,r.URL.Query().Get("ipv4"),r.URL.Query().Get("ipv6"));if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
          if r.URL.Query().Get("preview")=="1"{data,err:=deps.IPLocate.FetchDataset(r.Context(),c);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};preview,err:=deps.Proxy.PreviewGeoProvider(r.Context(),data);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};st:=data.Status();st.Preview=&preview;writeJSON(w,http.StatusOK,st);return}
          st,err:=deps.Proxy.ConfigureGeoProvider(r.Context(),"custom",c);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};writeJSON(w,http.StatusOK,st)
        })
        protect("POST /api/settings/geo/xdb/import",func(w http.ResponseWriter,r *http.Request){
          q:=r.URL.Query();v6:=q.Get("family")=="ipv6";if !v6&&q.Get("family")!="ipv4"{writeError(r,w,http.StatusBadRequest,"无效地址族");return}
          r.Body=http.MaxBytesReader(w,r.Body,iplocate.MaxImportBytes);err:=deps.IPLocate.ImportDatabase(r.Context(),v6,q.Get("format"),q.Get("sample"),r.Body);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};writeJSON(w,http.StatusOK,deps.IPLocate.XDBStatus())
        })
        protect("POST /api/settings/geo/xdb/restore",func(w http.ResponseWriter,r *http.Request){
          family:=r.URL.Query().Get("family");if family!="ipv4"&&family!="ipv6"{writeError(r,w,http.StatusBadRequest,"无效地址族");return}
          ctx,cancel:=context.WithTimeout(context.WithoutCancel(r.Context()),iplocate.RestoreTimeout());defer cancel()
          if err:=deps.IPLocate.RestoreOfficial(ctx,family=="ipv6");err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return};writeJSON(w,http.StatusOK,deps.IPLocate.XDBStatus())
        })
        protect("GET /api/settings/geo/xdb/status",func(w http.ResponseWriter,r *http.Request){writeJSON(w,http.StatusOK,deps.IPLocate.XDBStatus())})
        protect("PUT /api/settings/geo/provider",func(w http.ResponseWriter,r *http.Request){
          var in struct{Mode string `json:"mode"`;iplocate.DatasetConfig}
          r.Body=http.MaxBytesReader(w,r.Body,16384)
          if json.NewDecoder(r.Body).Decode(&in)!=nil||deps.Proxy==nil{writeError(r,w,http.StatusBadRequest,"无效服务配置");return}
          st,err:=deps.Proxy.ConfigureGeoProvider(r.Context(),in.Mode,in.DatasetConfig);if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
          writeJSON(w,http.StatusOK,st)
        })
        protect("POST /api/settings/geo/provider/refresh",func(w http.ResponseWriter,r *http.Request){
          if deps.Proxy==nil{writeError(r,w,http.StatusServiceUnavailable,"网关未初始化");return}
          if err:=deps.Proxy.RefreshGeoProvider(r.Context(),false);err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
          writeJSON(w,http.StatusOK,deps.IPLocate.DatasetStatus())
        })
		protect("POST /api/settings/geo/database/refresh",func(w http.ResponseWriter,r *http.Request){
			ctx,cancel:=context.WithTimeout(context.WithoutCancel(r.Context()),iplocate.RefreshTimeout());defer cancel()
			result,err:=deps.IPLocate.RefreshDatabase(ctx)
			if err!=nil{writeError(r,w,http.StatusBadRequest,err.Error());return}
			writeJSON(w,http.StatusOK,result)
		})
	}
	protect("POST /api/settings/notify/test", notifyHandler.Test)
 protect("GET /api/settings/notify/history",notifyHandler.History)
 protect("GET /api/notifications",notifyHandler.Inbox)
 protect("POST /api/notifications/read",notifyHandler.ReadInbox)
 protect("POST /api/notifications/read-all",notifyHandler.ReadAllInbox)
 protect("DELETE /api/notifications/read",notifyHandler.ClearReadInbox)
	protect("GET /api/logs/summary", r.logsHandler.Summary)
 protect("GET /api/logs/history", r.logsHandler.History)
 protect("DELETE /api/logs/waf", r.logsHandler.ClearWAF)
 protect("DELETE /api/logs/{source}", r.logsHandler.ClearSource)
 protect("PATCH /api/logs/waf/review", r.logsHandler.ReviewWAF)
 protect("GET /api/logs/waf/groups", r.logsHandler.WAFReviewGroups)
 protect("PATCH /api/logs/waf/review-batch", r.logsHandler.ReviewWAFBatch)
 protect("GET /api/logs/access", r.logsHandler.Access)
	protect("GET /api/logs/system", r.logsHandler.System)
	protect("GET /api/logs/stream", r.logsHandler.Stream)
	protect("GET /api/credentials/status",r.backupHandler.CredentialStatus)
 protect("GET /api/backup/export", r.backupHandler.Export)
	protect("POST /api/backup/key", r.backupHandler.Key)
	protect("POST /api/backup/restore", r.backupHandler.Restore)
 protect("GET /api/backup/local",r.backupHandler.ListLocal)
 protect("POST /api/backup/local",r.backupHandler.CreateLocal)
 protect("GET /api/backup/local/{name}",r.backupHandler.DownloadLocal)
 protect("DELETE /api/backup/local/{name}",r.backupHandler.DeleteLocal)
 protect("POST /api/backup/local/{name}/restore",r.backupHandler.RestoreLocal)
	protect("GET /api/discovery/scan", r.discoveryHandler.Scan)
	fsHandler := NewFSHandler()
	protect("GET /api/fs/directories", fsHandler.ListDirectories)
	if deps.FRP != nil {
		frpHandler := NewFRPHandler(deps.FRP, deps.Proxy)
		protect("GET /api/frp", frpHandler.Get)
		protect("PUT /api/frp", frpHandler.Put)
		protect("GET /api/frp/status", frpHandler.Status)
		protect("POST /api/frp/restart", frpHandler.Restart)
		protect("POST /api/frp/diagnostics", frpHandler.Diagnostics)
		protect("POST /api/frp/export-config", frpHandler.ExportConfig)
		protect("POST /api/frp/sync-domains", frpHandler.SyncDomains)
		protect("GET /api/frp/domain-candidates", frpHandler.DomainCandidates)
		protect("GET /api/frp/logs", frpHandler.Logs)
	}

	if deps.StaticFS != nil {
		mux.Handle("/", r.spaHandler())
	}

	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return loggingMiddleware(logger, restrictAdminAccess(deps.Settings, protectRequests(SessionMiddleware(deps.Auth)(mux))))
}

type Router struct {
	authHandler      *AuthHandler
	proxyHandler     *ProxyHandler
	statusHandler    *StatusHandler
	ddnsHandler      *DDNSHandler
	certHandler      *CertHandler
	settingsHandler  *SettingsHandler
	logsHandler      *LogsHandler
	backupHandler    *BackupHandler
	discoveryHandler *DiscoveryHandler
	authSvc          *auth.Service
	staticFS         fs.FS
}

var hashedAsset = regexp.MustCompile(`-[A-Za-z0-9_-]{8,}\.[A-Za-z0-9]+$`)

func (r *Router) spaHandler() http.Handler {
	fileServer := http.FileServer(http.FS(r.staticFS))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") {
			http.NotFound(w, req)
			return
		}

		path := strings.TrimPrefix(req.URL.Path, "/")
		if path == "" { path = "index.html" }
		if _,err:=fs.Stat(r.staticFS,path);err!=nil {
			if strings.HasPrefix(path,"assets/")||filepath.Ext(path)!="" {
				http.NotFound(w,req)
				return
			}
			w.Header().Set("Cache-Control","no-cache")
			content,err:=fs.ReadFile(r.staticFS,"index.html")
			if err!=nil {http.NotFound(w,req);return}
			w.Header().Set("Content-Type","text/html; charset=utf-8")
			http.ServeContent(w,req,"index.html",time.Time{},strings.NewReader(string(content)))
			return
		}
		if strings.HasPrefix(path,"assets/")&&hashedAsset.MatchString(path) {
			w.Header().Set("Cache-Control","public, max-age=31536000, immutable")
		} else {w.Header().Set("Cache-Control","no-cache")}

		fileServer.ServeHTTP(w, req)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

// Unwrap lets http.ResponseController reach the underlying connection.
func (w *statusRecorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusRecorder) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusRecorder) Flush() { _ = w.FlushError() }
func (w *statusRecorder) FlushError() error { return http.NewResponseController(w.ResponseWriter).Flush() }

func loggingMiddleware(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") &&
			!strings.Contains(r.URL.Path, "/logs/stream") &&
			!strings.Contains(r.URL.Path, "/certificates/jobs/") &&
			rec.status >= 400 {
			level := slog.LevelWarn
			msg := "api request completed with client error"
			if rec.status >= 500 {
				level = slog.LevelError
				msg = "api request failed"
			}
			logger.Log(r.Context(), level, msg,
				"module", "HTTP",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"duration_ms", time.Since(start).Milliseconds(),
			)
		}
	})
}
