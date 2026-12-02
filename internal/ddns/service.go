package ddns

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/publicip"
	"github.com/fonu/fonu/internal/secret"
	"github.com/fonu/fonu/internal/settings"
)

type Service struct {
	updateMu sync.Mutex
 publicIPCache publicip.Cache
	store     *Store
	settings  *settings.Store
	secretBox *secret.Box
	providers map[string]Provider
	logger    *slog.Logger
	notify    *notify.Service
}

func NewService(store *Store, settings *settings.Store, secretBox *secret.Box, logger *slog.Logger, notifySvc *notify.Service) *Service {
	return &Service{
		store:     store,
		settings:  settings,
		secretBox: secretBox,
		providers: map[string]Provider{
			"cloudflare":   NewCloudflare(),
			"dnspod":       NewDNSPod(),
			"alidns":       NewAliDNS(),
			"tencentcloud": NewTencentCloud(),
			"volcengine":   NewVolcengine(),
			"huaweicloud":  NewHuaweiCloud(),
            "baiducloud": NewBaiduCloud(),
			"dnshe":        NewDNSHE(),
		},
		logger: logger.With("module", "DDNS"),
		notify: notifySvc,
	}
}

func (s *Service) List(ctx context.Context) ([]Config, error) {
	configs, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range configs {
		s.enrichDomainRecords(ctx, &configs[i])
		sanitizeConfig(&configs[i])
	}
	return configs, nil
}

func (s *Service) ListForACME(ctx context.Context) ([]Config, error) {
	configs, err := s.ListLite(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Config, 0, len(configs))
	for _, cfg := range configs {
		if !cfg.HasToken {
			continue
		}
		if cfg.AcmeOnly || cfg.Enabled {
			out = append(out, cfg)
		}
	}
	return out, nil
}

func (s *Service) CredentialsForCertDomains(ctx context.Context, domains []string) (Config, string, Credentials, error) {
	configs, err := s.store.List(ctx)
	if err != nil {
		return Config{}, "", Credentials{}, err
	}
	for _, cfg := range configs {
		if !cfg.HasToken || (!cfg.Enabled && !cfg.AcmeOnly) {
			continue
		}
		if !coversAllDomains(cfg, domains) {
			continue
		}
		provider, cred, err := s.credentialsForConfig(ctx, cfg)
		if err != nil {
			continue
		}
		return cfg, provider, cred, nil
	}
	return Config{}, "", Credentials{}, fmt.Errorf("未找到覆盖这些域名的 DNS 凭证")
}

func coversAllDomains(cfg Config, domains []string) bool {
	for _, domain := range domains {
		if !cfg.CoversDomain(domain) {
			return false
		}
	}
	return true
}

func (s *Service) CreateACMECredential(ctx context.Context, in SaveInput) (Config, error) {
	in.AcmeOnly = true
	in.Enabled = false
	in.IPv4Enabled = false
	in.IPv6Enabled = false
	if !in.HasCredentialUpdate() {
		return Config{}, fmt.Errorf("请填写 DNS API 凭证")
	}
	if err := validateSaveInput(in); err != nil {
		return Config{}, err
	}
	tokenEnc, err := s.encryptCredentials(in)
	if err != nil {
		return Config{}, err
	}
	return s.store.Create(ctx, in, tokenEnc)
}

func (s *Service) ListLite(ctx context.Context) ([]Config, error) {
	configs, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	for i := range configs {
		if len(configs[i].DomainRecords) == 0 {
			configs[i].DomainRecords = BuildDomainRecords(configs[i])
		}
		sanitizeConfig(&configs[i])
	}
	return configs, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Config, error) {
	cfg, err := s.store.GetByID(ctx, id)
	if err != nil {
		return Config{}, err
	}
	s.enrichDomainRecords(ctx, &cfg)
	sanitizeConfig(&cfg)
	return cfg, nil
}

func (s *Service) CredentialsForDomain(ctx context.Context, rootDomain string) (string, Credentials, error) {
	cfg, err := s.store.GetByRootDomain(ctx, rootDomain)
	if err != nil {
		return "", Credentials{}, err
	}
	return s.credentialsForConfig(ctx, cfg)
}

func (s *Service) CredentialsForConfigID(ctx context.Context, id int64) (Config, string, Credentials, error) {
	cfg, err := s.Get(ctx, id)
	if err != nil {
		return Config{}, "", Credentials{}, fmt.Errorf("未找到所选 DNS 配置")
	}
	provider, cred, err := s.credentialsForConfig(ctx, cfg)
	if err != nil {
		return Config{}, "", Credentials{}, err
	}
	return cfg, provider, cred, nil
}

func (s *Service) ConfigForDNSZone(ctx context.Context, dnsZone string) (Config, error) {
	cfg, err := s.store.GetByRootDomain(ctx, dnsZone)
	if err != nil {
		return Config{}, err
	}
	if err := requireCredentialUsable(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (s *Service) ConfigForAnyDomain(ctx context.Context, domain string) (Config, error) {
	domain = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(domain, "*.")))
	configs, err := s.store.List(ctx)
	if err != nil {
		return Config{}, err
	}
	for _, cfg := range configs {
		if !cfg.Enabled && !cfg.AcmeOnly {
			continue
		}
		if !cfg.HasToken {
			continue
		}
		if cfg.CoversDomain(domain) {
			return cfg, nil
		}
	}
	return Config{}, fmt.Errorf("未找到域名 %s 的 DDNS 配置", domain)
}

func (s *Service) CredentialsForAnyDomain(ctx context.Context, domain string) (string, Credentials, error) {
	cfg, err := s.ConfigForAnyDomain(ctx, domain)
	if err != nil {
		return "", Credentials{}, fmt.Errorf("请先在 DDNS 页面配置域名 %s 的 DNS 凭证", strings.TrimPrefix(domain, "*."))
	}
	return s.credentialsForConfig(ctx, cfg)
}

func requireEnabled(cfg Config) error {
	if !cfg.Enabled {
		return fmt.Errorf("DNS 任务 %s 未启用，请先在 DDNS 页面开启", cfg.RootDomain)
	}
	return nil
}

func requireCredentialUsable(cfg Config) error {
	if cfg.AcmeOnly {
		if !cfg.HasToken {
			return fmt.Errorf("DNS 凭证 %s 未配置 Token", cfg.RootDomain)
		}
		return nil
	}
	return requireEnabled(cfg)
}

func (s *Service) credentialsForConfig(ctx context.Context, cfg Config) (string, Credentials, error) {
	if err := requireCredentialUsable(cfg); err != nil {
		return cfg.Provider, Credentials{}, err
	}
	cred, err := s.loadCredentialsByID(ctx, cfg.ID)
	if err != nil {
		return cfg.Provider, Credentials{}, err
	}
	cred.Provider = cfg.Provider
	return cfg.Provider, cred, nil
}

func (s *Service) Create(ctx context.Context, in SaveInput) (Config, error) {
	if err := validateSaveInput(in); err != nil {
		return Config{}, err
	}
	if !in.HasCredentialUpdate() {
		return Config{}, fmt.Errorf("请填写 DNS API 凭证")
	}
	tokenEnc, err := s.encryptCredentials(in)
	if err != nil {
		return Config{}, err
	}
	return s.store.Create(ctx, in, tokenEnc)
}

var ErrUpdateBusy = errors.New("DDNS 更新正在执行，请稍后重试")

func (s *Service) Update(ctx context.Context, id int64, in SaveInput) (Config, error) {
	if !s.updateMu.TryLock(){return Config{},ErrUpdateBusy}
	defer s.updateMu.Unlock()
	if err:=ctx.Err();err!=nil{return Config{},err}
	if err := validateSaveInput(in); err != nil {
		return Config{}, err
	}
	existing, err := s.store.GetByID(ctx, id)
	if err != nil {
		return Config{}, err
	}
	// DDNS 页面编辑时不传 acme_only，避免把「仅证书」凭证误改成普通任务
	if existing.AcmeOnly {
		in.AcmeOnly = true
	}
	tokenEnc := ""
	updateToken := in.HasCredentialUpdate()
	if updateToken {
		tokenEnc, err = s.encryptCredentials(in)
		if err != nil {
			return Config{}, err
		}
	} else if !existing.HasToken {
		return Config{}, fmt.Errorf("请填写 DNS API 凭证")
	}
	return s.store.Update(ctx, id, in, tokenEnc, updateToken)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if !s.updateMu.TryLock(){return ErrUpdateBusy}
	defer s.updateMu.Unlock()
	if err:=ctx.Err();err!=nil{return err}
	return s.store.Delete(ctx, id)
}

type TestInput struct {
	ConfigID   int64
	Provider   string
	APIToken   string
	APITokenID string
	APISecret  string
}

func (s *Service) Test(ctx context.Context, in TestInput) error {
	providerName := strings.TrimSpace(in.Provider)
	cred := CredentialsFromSave(SaveInput{
		Provider:   providerName,
		APIToken:   in.APIToken,
		APITokenID: in.APITokenID,
		APISecret:  in.APISecret,
	})

	if cred.HasValues() {
		if providerName == "" {
			providerName = "cloudflare"
		}
		cred.Provider = providerName
		return s.providerFor(providerName).Verify(ctx, cred)
	}

	if in.ConfigID > 0 {
		cfg, err := s.store.GetByID(ctx, in.ConfigID)
		if err != nil {
			return err
		}
		cred, err = s.loadCredentialsByID(ctx, in.ConfigID)
		if err != nil {
			return err
		}
		cred.Provider = cfg.Provider
		return s.providerFor(cfg.Provider).Verify(ctx, cred)
	}

	return fmt.Errorf("请填写 DNS API 凭证")
}

func (s *Service) UpdateNow(ctx context.Context, id int64) (Config, error) {
	cfg, err := s.store.GetByID(ctx, id)
	if err != nil {
		return Config{}, err
	}
	if !cfg.Enabled {
		return Config{}, fmt.Errorf("该 DDNS 配置未启用")
	}
	if err := s.runUpdate(ctx, cfg); err != nil {
		return Config{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) UpdateAll(ctx context.Context) ([]Config, error) {
	configs, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	var lastErr error
	var failCount int
	var runCount int
	for _, cfg := range configs {
		if !cfg.Enabled || cfg.AcmeOnly {
			continue
		}
		runCount++
		if err := s.runUpdate(ctx, cfg); err != nil {
			lastErr = err
			failCount++
			s.logger.Error("ddns update failed", "domain", cfg.RootDomain, "error", err.Error())
		}
	}
	list, listErr := s.List(ctx)
	if listErr != nil {
		return nil, listErr
	}
	if failCount > 0 && failCount == runCount {
		return list, lastErr
	}
	return list, nil
}

func (s *Service) Tick(ctx context.Context) { _ = s.TickErr(ctx) }

func (s *Service) TickErr(ctx context.Context) error {
	configs, err := s.store.List(ctx)
	if err != nil {
		s.logger.Warn("ddns scheduled check skipped", "error", err.Error())
		return err
	}
	var enabled int
	var failed int
	for _, cfg := range configs {
		if err := ctx.Err(); err != nil { return err }
		if !cfg.Enabled || cfg.AcmeOnly {
			continue
		}
		enabled++
		if err := s.runUpdate(ctx, cfg); err != nil {
			// An overlapping manual operation is not a DNS provider failure.
			if errors.Is(err,ErrUpdateBusy){continue}
			failed++
			s.logger.Error("ddns update failed", "domain", cfg.RootDomain, "error", err.Error())

		}
	}
	if enabled > 0 {
		s.logger.Info("ddns scheduled check finished", "enabled_tasks", enabled, "failed", failed)
	}
	if failed > 0 { return fmt.Errorf("%d DDNS updates failed", failed) }
	return ctx.Err()
}

// PublicIPs returns the most recently synced public IPs from enabled DDNS configs.
func (s *Service) PublicIPs(ctx context.Context) (ipv4, ipv6 string, ok bool) {
	return s.latestStoredPublicIPs(ctx, true)
}

// LastKnownPublicIPs returns stored public IPs from the most recently updated config,
// including paused tasks. Used to avoid live IP detection when DDNS is temporarily disabled.
func (s *Service) LastKnownPublicIPs(ctx context.Context) (ipv4, ipv6 string, ok bool) {
	return s.latestStoredPublicIPs(ctx, false)
}

func (s *Service) latestStoredPublicIPs(ctx context.Context, enabledOnly bool)(ipv4,ipv6 string,ok bool){
 configs,err:=s.store.List(ctx);if err!=nil{return "","",false}
 var at4,at6 time.Time
 for _,cfg:=range configs{
  if cfg.AcmeOnly||(enabledOnly&&!cfg.Enabled){continue}
  at:=time.Time{};if cfg.LastUpdatedAt!=nil{at=*cfg.LastUpdatedAt}
  if cfg.IPv4Enabled&&publicip.IsPublicIPv4(cfg.LastIPv4)&&(ipv4==""||at.After(at4)){ipv4=cfg.LastIPv4;at4=at}
  if cfg.IPv6Enabled&&publicip.IsPublicIPv6(cfg.LastIPv6)&&(ipv6==""||at.After(at6)){ipv6=cfg.LastIPv6;at6=at}
 }
 return ipv4,ipv6,ipv4!=""||ipv6!=""
}

func (s *Service) Summary(ctx context.Context) (status string, lastUpdated string, count int) {
	configs, err := s.store.List(ctx)
	if err != nil || len(configs) == 0 {
		return "disabled", "", 0
	}
	count = len(configs)
	status = "ok"
	hasEnabled := false
	var latest *Config
	for _, cfg := range configs {
		if cfg.Enabled {
			hasEnabled = true
		}
		if latest == nil || (cfg.LastUpdatedAt != nil && (latest.LastUpdatedAt == nil || cfg.LastUpdatedAt.After(*latest.LastUpdatedAt))) {
			latest = &cfg
		}
		if cfg.LastStatus == "error" {
			status = "error"
		}
	}
	if !hasEnabled {
		return "disabled", "", count
	}
	if latest != nil && latest.LastUpdatedAt != nil {
		lastUpdated = latest.LastUpdatedAt.UTC().Format(time.RFC3339)
	}
	if status != "error" && latest != nil && latest.LastStatus != "" {
		status = latest.LastStatus
	}
	return status, lastUpdated, count
}

func sanitizeConfig(cfg *Config) {
	if !publicip.IsPublicIPv4(cfg.LastIPv4) {
		cfg.LastIPv4 = ""
	}
	if !publicip.IsPublicIPv6(cfg.LastIPv6) {
		cfg.LastIPv6 = ""
	}
}

func (s *Service) enrichDomainRecords(ctx context.Context, cfg *Config) {
	records := BuildDomainRecords(*cfg)
	if !cfg.HasToken || len(records) == 0 {
		cfg.DomainRecords = records
		return
	}
	cred, err := s.loadCredentialsByID(ctx, cfg.ID)
	if err != nil {
		cfg.DomainRecords = records
		return
	}
	cred.Provider = cfg.Provider
	provider := s.providerFor(cfg.Provider)
	zoneCache := make(map[string]zoneHost)

	for i := range records {
		prevIPv4 := records[i].IPv4
		prevIPv6 := records[i].IPv6
		prevStatus := records[i].Status
		prevMessage := records[i].Message

		fqdn := FQDNFromRecord(*cfg, records[i].Domain)
		zone, record, err := s.resolveZone(ctx, provider, cred, fqdn, zoneCache)
		if err != nil {
			records[i].Domain = fqdn
			records[i].Status = "error"
			records[i].Message = err.Error()
			continue
		}
		records[i].Domain = joinDomainLine(zone, record)

		if cfg.IPv4Enabled {
			ip, err := provider.GetRecordIP(ctx, cred, zone, record, "A")
			switch {
			case err != nil:
				records[i].IPv4 = prevIPv4
				if prevStatus == "" || prevStatus == "unknown" {
					records[i].Status = "error"
					records[i].Message = err.Error()
				}
			case ip != "":
				records[i].IPv4 = ip
				if prevStatus == "" || prevStatus == "unknown" {
					records[i].Status = "unchanged"
					records[i].Message = "记录未变化"
				} else {
					records[i].Status = prevStatus
					records[i].Message = prevMessage
				}
			default:
				records[i].IPv4 = prevIPv4
			}
		}
		if cfg.IPv6Enabled {
			ip, err := provider.GetRecordIP(ctx, cred, zone, record, "AAAA")
			switch {
			case err != nil:
				records[i].IPv6 = prevIPv6
				if records[i].Status == "" || records[i].Status == "unknown" {
					records[i].Status = "error"
					records[i].Message = err.Error()
				}
			case ip != "":
				records[i].IPv6 = ip
			default:
				records[i].IPv6 = prevIPv6
			}
		}
		if records[i].Status == "" {
			records[i].Status = "unknown"
		}
	}
	cfg.DomainRecords = records
}

func (s *Service) runUpdate(ctx context.Context, cfg Config) (runErr error) {
	if !s.updateMu.TryLock() { return ErrUpdateBusy }
	defer s.updateMu.Unlock()
	if err := ctx.Err(); err != nil { return err }
	latest, err := s.store.GetByID(ctx, cfg.ID)
	if err != nil { return err }
	cfg = latest
	if !cfg.Enabled || cfg.AcmeOnly { return fmt.Errorf("该 DDNS 配置未启用或仅用于证书申请") }
	localSaveOnly := false
	defer func() {
		if runErr != nil && s.notify != nil && !errors.Is(runErr,context.Canceled) {
			title := "DDNS 更新失败"
			if localSaveOnly {
				title = "DDNS 同步状态保存失败"
			}
			s.notify.Alert(ctx, notify.EventDDNSFailure, title, cfg.RootDomain+": "+runErr.Error())
		}
	}()

	cred, err := s.loadCredentialsByID(ctx, cfg.ID)
	if err != nil {
		_ = s.store.UpdateStatus(ctx, cfg.ID, cfg.LastIPv4, cfg.LastIPv6, "error", err.Error())
		return err
	}
	cred.Provider = cfg.Provider
	provider := s.providerFor(cfg.Provider)

	detectedIPv4, detectedIPv6, _ := s.DetectPublicIP(ctx)
	if detectedIPv4 != "" && !publicip.IsPublicIPv4(detectedIPv4) {
		detectedIPv4 = ""
	}
	if detectedIPv6 != "" && !publicip.IsPublicIPv6(detectedIPv6) {
		detectedIPv6 = ""
	}
	storeIPv4 := cfg.LastIPv4
	storeIPv6 := cfg.LastIPv6
	if !publicip.IsPublicIPv4(storeIPv4) {
		storeIPv4 = ""
	}
	if !publicip.IsPublicIPv6(storeIPv6) {
		storeIPv6 = ""
	}
	ipv4DetectFallback := false
	ipv6DetectFallback := false
	if cfg.IPv4Enabled && detectedIPv4 == "" && storeIPv4 != "" {
		detectedIPv4 = storeIPv4
		ipv4DetectFallback = true
	}
	if cfg.IPv6Enabled && detectedIPv6 == "" && storeIPv6 != "" {
		detectedIPv6 = storeIPv6
		ipv6DetectFallback = true
	}
	if cfg.IPv4Enabled && detectedIPv4 != "" && !ipv4DetectFallback {
		storeIPv4 = detectedIPv4
	}
	if cfg.IPv6Enabled && detectedIPv6 != "" && !ipv6DetectFallback {
		storeIPv6 = detectedIPv6
	}

	if cfg.IPv4Enabled && detectedIPv4 == "" {
		msg := "无法获取公网 IPv4，已跳过更新（不会写入内网 IP）"
		_ = s.store.UpdateStatus(ctx, cfg.ID, storeIPv4, storeIPv6, "error", msg)
		return fmt.Errorf("%s", msg)
	}
	if cfg.IPv6Enabled && detectedIPv6 == "" {
		msg := "无法获取公网 IPv6，已跳过更新"
		_ = s.store.UpdateStatus(ctx, cfg.ID, storeIPv4, storeIPv6, "error", msg)
		return fmt.Errorf("%s", msg)
	}
	if ipv4DetectFallback || ipv6DetectFallback {
		s.logger.Warn("ddns using last known public ip after detect failure",
			"domain", cfg.RootDomain, "ipv4_fallback", ipv4DetectFallback, "ipv6_fallback", ipv6DetectFallback)
	}

	recordNames := cfg.RecordNamesList()
	domainRecords := make([]DomainRecord, 0, len(recordNames))
	var lastErr error
	var errCount, okCount int
	var changes []string
	zoneCache := make(map[string]zoneHost)

	for _, name := range recordNames {
		fqdn := FQDNFromRecord(cfg, name)
		zone, record, zoneErr := s.resolveZone(ctx, provider, cred, fqdn, zoneCache)
		if zoneErr != nil {
			dr := DomainRecord{Domain: fqdn, Status: "error", Message: zoneErr.Error()}
			domainRecords = append(domainRecords, dr)
			lastErr = zoneErr
			errCount++
			continue
		}
		fqdn = joinDomainLine(zone, record)
		dr := DomainRecord{Domain: fqdn}

		if cfg.IPv4Enabled && detectedIPv4 != "" {
			current, getErr := provider.GetRecordIP(ctx, cred, zone, record, "A")
			if getErr != nil {
				dr.Status = "error"
				dr.Message = getErr.Error()
				lastErr = getErr
				errCount++
				domainRecords = append(domainRecords, dr)
				continue
			}
			dr.IPv4 = current
			if current == detectedIPv4 {
				dr.Status = "unchanged"
				dr.Message = "记录未变化"
			} else if !publicip.IsPublicIPv4(detectedIPv4) {
				dr.Status = "error"
				dr.Message = "检测到内网 IPv4，拒绝更新"
				lastErr = fmt.Errorf("检测到内网 IPv4，拒绝更新")
			} else if err := provider.UpdateRecord(ctx, cred, zone, record, "A", detectedIPv4); err != nil {
				dr.Status = "error"
				dr.Message = err.Error()
				lastErr = err
			} else {
				dr.IPv4 = detectedIPv4
				dr.Status = "ok"
				dr.Message = "已更新"
				changes = append(changes, describeDNSChange(fqdn,"A",current,detectedIPv4))
				s.logger.Info("ddns ipv4 updated", "domain", fqdn, "ip", detectedIPv4)
			}
		}

		if cfg.IPv6Enabled && detectedIPv6 != "" && dr.Status != "error" {
			current, getErr := provider.GetRecordIP(ctx, cred, zone, record, "AAAA")
			if getErr != nil {
				dr.Status = "error"
				dr.Message = getErr.Error()
				lastErr = getErr
			} else {
				dr.IPv6 = current
				if current == detectedIPv6 {
					if dr.Status == "" {
						dr.Status = "unchanged"
						dr.Message = "记录未变化"
					}
				} else if !publicip.IsPublicIPv6(detectedIPv6) {
					dr.Status = "error"
					dr.Message = "检测到内网 IPv6，拒绝更新"
					lastErr = fmt.Errorf("检测到内网 IPv6，拒绝更新")
				} else if err := provider.UpdateRecord(ctx, cred, zone, record, "AAAA", detectedIPv6); err != nil {
					dr.Status = "error"
					dr.Message = err.Error()
					lastErr = err
				} else {
					dr.IPv6 = detectedIPv6
					dr.Status = "ok"
					dr.Message = "已更新"
					changes = append(changes, describeDNSChange(fqdn,"AAAA",current,detectedIPv6))
					s.logger.Info("ddns ipv6 updated", "domain", fqdn, "ip", detectedIPv6)
				}
			}
		}

		if dr.Status == "" {
			dr.Status = "unchanged"
			dr.Message = "记录未变化"
		}
		if dr.Status == "error" {
			errCount++
		} else {
			okCount++
		}
		domainRecords = append(domainRecords, dr)
	}

	overallStatus := "ok"
	overallError := ""
	switch {
	case errCount > 0 && okCount == 0:
		overallStatus = "error"
		if lastErr != nil {
			overallError = lastErr.Error()
		}
	case errCount > 0:
		overallStatus = "warning"
		overallError = fmt.Sprintf("%d 个域名同步失败，其余正常", errCount)
		lastErr = nil
 if s.notify!=nil{s.notify.Alert(ctx,notify.EventDDNSFailure,"DDNS 部分更新失败",cfg.RootDomain+": "+overallError)}
	case ipv4DetectFallback || ipv6DetectFallback:
		overallStatus = "warning"
		overallError = "公网 IP 在线探测失败，已使用上次成功的公网 IP 继续同步"
	}
	// Persist synchronization before sending, so a slow notification cannot
	// prevent the DNS result from being visible in the task.
	persistCtx,cancel:=context.WithTimeout(context.WithoutCancel(ctx),15*time.Second)
	persistErr:=s.store.UpdateSyncResult(persistCtx,cfg.ID,storeIPv4,storeIPv6,overallStatus,overallError,domainRecords)
	cancel()
	if len(changes)>0{
		s.logger.Info("ddns records updated","provider",cfg.Provider,"domain",cfg.RootDomain,"changed_records",len(changes))
		if s.notify!=nil{
			msg:=formatDNSChanges(cfg.RootDomain,changes)
			if overallStatus!="ok"{msg+="\n同步状态："+overallError}
			if persistErr!=nil{msg+="\nDNS 已修改，但本地状态保存失败，请检查系统日志。"}
			s.notify.Alert(ctx,notify.EventDDNSIPChange,"DDNS 记录已同步",msg)
		}else{s.logger.Warn("ddns notification service unavailable","domain",cfg.RootDomain)}
	}
	if persistErr != nil {
		localSaveOnly = errCount == 0
		s.logger.Error("ddns sync result persistence failed", "domain", cfg.RootDomain, "error", persistErr)
		if localSaveOnly {
			return fmt.Errorf("DNS 同步已完成，但本地状态保存失败: %w", persistErr)
		}
		return errors.Join(lastErr, fmt.Errorf("保存 DDNS 同步结果失败: %w", persistErr))
	}
	return lastErr
}

func describeDNSChange(domain,recordType,oldIP,newIP string)string{
 if oldIP==""{oldIP="（无记录）"}
 return fmt.Sprintf("%s [%s]: %s → %s",domain,recordType,oldIP,newIP)
}
func formatDNSChanges(domain string,changes []string)string{
 // Keep notification size bounded for tasks containing many records.
 const maxDetails=10
 n:=len(changes)
 if n>maxDetails{changes=changes[:maxDetails]}
 message:=fmt.Sprintf("%s\n已更新 %d 条 DNS 记录\n%s",domain,n,strings.Join(changes,"\n"))
 if n>maxDetails{message+=fmt.Sprintf("\n另有 %d 条，请查看动态域名任务。",n-maxDetails)}
 return message
}

func formatDDNSIPChangeMessage(domain, prevIPv4, prevIPv6, newIPv4, newIPv6 string) string {
	var parts []string
	if newIPv4 != "" && newIPv4 != prevIPv4 {
		if prevIPv4 != "" {
			parts = append(parts, fmt.Sprintf("IPv4: %s → %s", prevIPv4, newIPv4))
		} else {
			parts = append(parts, fmt.Sprintf("IPv4: %s", newIPv4))
		}
	}
	if newIPv6 != "" && newIPv6 != prevIPv6 {
		if prevIPv6 != "" {
			parts = append(parts, fmt.Sprintf("IPv6: %s → %s", prevIPv6, newIPv6))
		} else {
			parts = append(parts, fmt.Sprintf("IPv6: %s", newIPv6))
		}
	}
	if len(parts) == 0 {
		return domain
	}
	return domain + "\n" + strings.Join(parts, "\n")
}

func (s *Service) encryptCredentials(in SaveInput) (string, error) {
	cred := CredentialsFromSave(in)
	if err := cred.Validate(in.Provider); err != nil {
		return "", err
	}
	raw, err := cred.Marshal()
	if err != nil {
		return "", err
	}
	return s.secretBox.Encrypt(string(raw))
}

func (s *Service) loadCredentialsByID(ctx context.Context, id int64) (Credentials, error) {
	enc, err := s.store.GetTokenByID(ctx, id)
	if err != nil || enc == "" {
		return Credentials{}, fmt.Errorf("DNS API 凭证未配置")
	}
	raw, err := s.secretBox.Decrypt(enc)
	if err != nil {
		return Credentials{}, secret.DecryptHint(err)
	}
	return ParseCredentials(raw)
}

func (s *Service) providerFor(name string) Provider {
	if p, ok := s.providers[name]; ok {
		return p
	}
	return s.providers["cloudflare"]
}

func (s *Service) resolveZone(ctx context.Context, provider Provider, cred Credentials, fqdn string, cache map[string]zoneHost) (zone, host string, err error) {
	if cache != nil {
		if item, ok := cache[fqdn]; ok {
			return item.zone, item.host, item.err
		}
	}
	zone, host, err = ResolveZoneForFQDN(ctx, func(candidate string) (bool, error) {
		ok, err := provider.HasZone(ctx, cred, candidate)
		if err != nil {
			return false, fmt.Errorf("查询 DNS Zone %s（域名 %s，服务商 %s）：%w", candidate, fqdn, provider.Name(), err)
		}
		return ok, nil
	}, fqdn)
	if cache != nil {
		cache[fqdn] = zoneHost{zone: zone, host: host, err: err}
	}
	return zone, host, err
}

type zoneHost struct {
	zone string
	host string
	err  error
}

func validateSaveInput(in SaveInput) error {
	if _, err := FQDNsFromSaveInput(in); err != nil {
		return err
	}
	switch strings.TrimSpace(in.Provider) {
	case "dnspod", "cloudflare", "alidns", "tencentcloud", "volcengine", "huaweicloud", "baiducloud", "dnshe", "":
	default:
		return fmt.Errorf("不支持的 DNS Provider")
	}
	return nil
}
