package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/acme"
	"github.com/fonu/fonu/internal/analytics"
	certstore "github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/ddns"
	"github.com/fonu/fonu/internal/publicip"
	"github.com/fonu/fonu/internal/service"
)

type StatusHandler struct {
	cfg          config.Config
	proxySvc     *service.ProxyService
	ddnsSvc      *ddns.Service
	acmeSvc      *acme.Service
	analytics    *analytics.Service
	startedAt    string


 publicIPCache publicip.Cache
 publicIPDetect func(context.Context)(string,string,error)
 runtimeMu sync.Mutex
 runtimeVersions map[string]string
 runtimeVersionAt time.Time
}

func NewStatusHandler(cfg config.Config, proxySvc *service.ProxyService, ddnsSvc *ddns.Service, acmeSvc *acme.Service, analyticsSvc *analytics.Service, startedAt string) *StatusHandler {
	return &StatusHandler{
		cfg:          cfg,
		proxySvc:     proxySvc,
		ddnsSvc:      ddnsSvc,
		acmeSvc:      acmeSvc,
		analytics:    analyticsSvc,
		startedAt:    startedAt,

	}
}

type statusResponse struct {
	PublicIPv4           string   `json:"public_ipv4"`
	PublicIPv6           string   `json:"public_ipv6"`
	PublicIPSource       string   `json:"public_ip_source"`
	DDNSStatus           string   `json:"ddns_status"`
	DDNSCount            int      `json:"ddns_count"`
	DDNSLastUpdated      string   `json:"ddns_last_updated,omitempty"`
	CertificateStatus    string   `json:"certificate_status"`
	CertificateDays      int      `json:"certificate_days"`
	CertificateCount     int      `json:"certificate_count"`
	CertificateSummary   string   `json:"certificate_summary,omitempty"`
	ProxyCount           int      `json:"proxy_count"`
	ProxyEngine string `json:"proxy_engine"`
	GatewayStatus          string   `json:"gateway_status"`
 GatewayRequests uint64 `json:"gateway_requests"`
 AccessCompleted uint64 `json:"access_completed"`
 AccessFailed uint64 `json:"access_failed"`
	RequestToday         int      `json:"request_today"`
	RequestYesterday     int      `json:"request_yesterday"`
	RequestTrend         *int     `json:"request_trend,omitempty"`
	RequestsHourly       []int    `json:"requests_hourly"`
	RequestsHourlyLabels []string `json:"requests_hourly_labels"`
	ErrorToday           int      `json:"error_today"`
	AvgResponseMs        float64  `json:"avg_response_ms"`
	StartedAt            string   `json:"started_at"`
	UptimeSeconds        int64    `json:"uptime_seconds"`
}

func (h *StatusHandler) Get(w http.ResponseWriter, r *http.Request) {
	rules, err := h.proxySvc.List(r.Context())
	if err != nil {
		writeError(r, w, http.StatusInternalServerError, "读取状态失败")
		return
	}

 engine,live,accessCompleted,accessFailed:=h.proxySvc.EngineStatus()
 gatewayStatus:=live.State

	ddnsStatus, ddnsLastUpdated, ddnsCount := h.ddnsSvc.Summary(r.Context())
	ipv4, ipv6, ipSource := h.statusPublicIPs(r.Context(), r.URL.Query().Get("local") == "1")

	records, err := h.acmeSvc.List(r.Context())
	if err != nil { writeError(r,w,http.StatusInternalServerError,"读取证书状态失败"); return }
	certStatus, certDays, certCount, certSummary := summarizeCertificates(records)

	// 访问量由 /api/analytics/overview 提供。这里再扫一遍会让首页每次进入多等一轮聚合。
	hourly := []int{}
	hourlyLabels := []string{}

	started, _ := time.Parse(time.RFC3339, h.startedAt)
	uptime := time.Since(started).Seconds()

	writeJSON(w, http.StatusOK, statusResponse{
		PublicIPv4:           ipv4,
		PublicIPv6:           ipv6,
		PublicIPSource:       ipSource,
		DDNSStatus:           ddnsStatus,
		DDNSCount:            ddnsCount,
		DDNSLastUpdated:      ddnsLastUpdated,
		CertificateStatus:    certStatus,
		CertificateDays:      certDays,
		CertificateCount:     certCount,
		CertificateSummary:   certSummary,
		ProxyCount:           len(rules),
		ProxyEngine: engine,
		GatewayStatus:          gatewayStatus,
 GatewayRequests:live.Metrics.Requests,
 AccessCompleted:accessCompleted,
 AccessFailed:accessFailed,
		
		RequestsHourly:       hourly,
		RequestsHourlyLabels: hourlyLabels,
		StartedAt:            h.startedAt,
		UptimeSeconds:        int64(uptime),
	})
}

// Local dashboard status must never wait for an external IP probe.
func(h *StatusHandler) statusPublicIPs(ctx context.Context,localOnly bool)(string,string,string){
 if localOnly{return "","","none"}
 return h.resolvePublicIPs(ctx)
}

func(h *StatusHandler) resolvePublicIPs(ctx context.Context)(ipv4,ipv6,source string){
 detectCtx,cancel:=context.WithTimeout(ctx,1500*time.Millisecond);defer cancel()
 ipv4,ipv6,_=h.detectPublicIPs(detectCtx,false)
 if ipv4!=""||ipv6!=""{return ipv4,ipv6,"detect"}
 return "","","none"
}
func(h *StatusHandler) detectPublicIPs(ctx context.Context,force bool)(v4,v6 string,checked time.Time){
 if h.ddnsSvc!=nil&&h.publicIPDetect==nil{v:=h.ddnsSvc.ProbePublicIP(ctx,force);return v.IPv4,v.IPv6,v.CheckedAt}
 detect:=h.publicIPDetect
 if detect==nil{detect=publicip.Detect}
 v:=h.publicIPCache.Get(ctx,"default",force,detect,nil)
 return v.IPv4,v.IPv6,v.CheckedAt
}
// The DDNS configuration setter invalidates the shared production cache.
func(h *StatusHandler) InvalidatePublicIP(){h.publicIPCache.Invalidate()}
func(h *StatusHandler) PublicIP(w http.ResponseWriter,r *http.Request){
 v4,v6,checked:=h.detectPublicIPs(r.Context(),r.URL.Query().Get("refresh")=="1")
 w.Header().Set("Cache-Control","no-store")
 at:="";if !checked.IsZero(){at=checked.UTC().Format(time.RFC3339)}
 writeJSON(w,http.StatusOK,map[string]string{"public_ipv4":v4,"public_ipv6":v6,"checked_at":at})
}

func summarizeCertificates(records []certstore.Record) (status string, days int, count int, summary string) {
	if len(records) == 0 {
		return "none", 0, 0, ""
	}
	count = len(records)
	status = "ok"
	days = records[0].DaysLeft
	for _, rec := range records {
		if rec.DaysLeft < days {
			days = rec.DaysLeft
		}
		threshold:=rec.Renewal.ThresholdDays
        if threshold<1||threshold>90{threshold=30}
        expired:=rec.DaysLeft<=0
        due:=rec.DaysLeft<=threshold
        if rec.ExpiresAt!=nil{
         remaining:=time.Until(*rec.ExpiresAt)
         expired=remaining<=0
         due=remaining<=time.Duration(threshold)*24*time.Hour
        }
        failed:=rec.Status=="error"||rec.ExportCredentialError!=""||rec.Renewal.Pending()||rec.AutoRenew&&rec.Renewal.IssueError!=""||rec.Export.Enabled&&rec.Export.LastError!=""||rec.Export.SSH.Enabled&&rec.Export.SSH.LastError!=""
		switch {
		case expired||failed:
			status = "error"
		case due && status != "error":
			status = "expiring"
		}
	}
	if count == 1 {
		summary = certificateSummaryName(records[0])
	} else {
		summary = fmt.Sprintf("%d 张证书", count)
	}
	return status, days, count, summary
}

func requestTrendPercent(today, yesterday int) *int {
	if yesterday <= 0 {
		if today <= 0 {
			return nil
		}
		v := 100
		return &v
	}
	v := int(math.Round(float64(today-yesterday) / float64(yesterday) * 100))
	return &v
}

func certificateSummaryName(rec certstore.Record) string {
	for _, domain := range rec.Domains {
		if strings.HasPrefix(domain, "*.") {
			return domain
		}
	}
	if rec.Wildcard {
		return "*." + rec.Domain
	}
	return rec.Domain
}
