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
		if IsEdgeProvider(cfg.Provider) || !cfg.HasToken {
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
		if IsEdgeProvider(cfg.Provider) || !cfg.HasToken || (!cfg.Enabled && !cfg.AcmeOnly) {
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
	cfg, err := s.store.GetByID(ctx, id)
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
		if IsEdgeProvider(cfg.Provider) || (!cfg.Enabled && !cfg.AcmeOnly) {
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
	if IsEdgeProvider(cfg.Provider) {
		return fmt.Errorf("边缘源站同步凭据不支持证书 DNS-01 验证")
	}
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
		in.Enabled = false
		in.IPv4Enabled = false
		in.IPv6Enabled = false
	}
	if in.Provider == "" {
		in.Provider = existing.Provider
	}
	if in.Provider != existing.Provider && !in.HasCredentialUpdate() {
		return Config{}, fmt.Errorf("切换服务商后请重新填写凭据")
	}
	if existing.AcmeOnly && IsEdgeProvider(in.Provider) {
		return Config{}, fmt.Errorf("边缘源站同步凭据不支持证书 DNS-01 验证")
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

// SetFlags shares the mutation lock with the scheduler and manual updates.
// A switch must not overwrite credentials, names or DNS configuration.
func(s *Service) SetFlags(ctx context.Context,ids []int64,flags TaskFlags)([]Config,error){
 if !s.updateMu.TryLock(){return nil,ErrUpdateBusy}
 defer s.updateMu.Unlock()
 if err:=ctx.Err();err!=nil{return nil,err}
 return s.store.SetFlags(ctx,ids,flags)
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

type BatchUpdateResult struct{
 Configs []Config `json:"configs"`
 Succeeded int `json:"succeeded"`
 Failed int `json:"failed"`
 Skipped int `json:"skipped"`
 Details []BatchUpdateDetail `json:"details"`
}
type BatchUpdateDetail struct{
 ID int64 `json:"id"`
 State string `json:"state"`
}
func(s *Service) UpdateAllReport(ctx context.Context)(BatchUpdateResult,error){
 result:=BatchUpdateResult{Details:[]BatchUpdateDetail{},Configs:[]Config{}}
 configs,err:=s.store.List(ctx);if err!=nil{return result,err}
 for _,cfg:=range configs{
  if ctx.Err()!=nil{return result,ctx.Err()}
  detail:=BatchUpdateDetail{ID:cfg.ID,State:"skipped"}
  if !cfg.Enabled||cfg.AcmeOnly||!cfg.IPv4Enabled&&!cfg.IPv6Enabled{result.Skipped++}else if err:=s.runUpdate(ctx,cfg);err!=nil{
   if errors.Is(err,ErrUpdateBusy){result.Skipped++}else{result.Failed++;detail.State="failed";s.logger.Error("ddns update failed","domain",cfg.RootDomain,"error",err.Error())}
  }else{result.Succeeded++;detail.State="success"}
  result.Details=append(result.Details,detail)
 }
 result.Configs,err=s.List(ctx)
 if result.Configs==nil{result.Configs=[]Config{}}
 return result,err
}
// Legacy API clients still receive the configuration list.
func(s *Service) UpdateAll(ctx context.Context)([]Config,error){
 result,err:=s.UpdateAllReport(ctx);if err!=nil{return result.Configs,err}
 if result.Failed>0&&result.Succeeded==0{return result.Configs,fmt.Errorf("%d 个 DDNS 任务更新失败",result.Failed)}
 return result.Configs,nil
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
		if !cfg.Enabled || cfg.AcmeOnly || !cfg.IPv4Enabled&&!cfg.IPv6Enabled {
			continue
		}
		enabled++
		if err := s.runUpdateMode(ctx, cfg, true); err != nil {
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
	if err != nil {return "unknown","",0}
	return summarizeTasks(configs)
}

func summarizeTasks(configs []Config)(status string,lastUpdated string,count int){
 status="ok"
 enabled:=0
 pending,warning,failed:=false,false,false
 var latest *time.Time
 for _,cfg:=range configs{
  if cfg.AcmeOnly{continue}
  count++
  if !cfg.Enabled{continue}
  enabled++
  if !cfg.IPv4Enabled&&!cfg.IPv6Enabled{pending=true;continue}
  if cfg.LastUpdatedAt!=nil&&(latest==nil||cfg.LastUpdatedAt.After(*latest)){latest=cfg.LastUpdatedAt}
  switch cfg.LastStatus{
  case "error":failed=true
  case "warning":warning=true
  case "ok","unchanged":
  default:pending=true
  }
 }
 if enabled==0{return "disabled","",count}
 if latest!=nil{lastUpdated=latest.UTC().Format(time.RFC3339)}
 if failed{status="error"}else if warning{status="warning"}else if pending{status="pending"}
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
	if !cfg.Enabled || !cfg.HasToken || len(records) == 0 {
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
			if IsEdgeProvider(cfg.Provider) {
				records[i].OriginKnown = false
			}
			records[i].Status = "error"
			records[i].Message = err.Error()
			continue
		}
		records[i].Domain = joinDomainLine(zone, record)
		if edge, ok := provider.(*edgeProvider); ok {
			v4, v6, err := edge.sourceAddresses(ctx, cred, zone, record)
			if err != nil {
				records[i].OriginKnown = false
				records[i].Status = "error"
				records[i].Message = err.Error()
				continue
			}
			records[i].OriginKnown = true
			choice := edge.choices[normalizeOriginName(fqdn)]
			records[i].OriginSiteID, records[i].OriginRecordID = choice.SiteID, choice.RecordID
			records[i].IPv4, records[i].IPv6 = v4, v6
			if records[i].Status == "" || records[i].Status == "unknown" {
				records[i].Status = "pending"
				records[i].Message = "等待首次同步"
			}
			continue
		}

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

func (s *Service) runUpdate(ctx context.Context, cfg Config) error {
	return s.runUpdateMode(ctx, cfg, false)
}

func (s *Service) runUpdateMode(ctx context.Context, cfg Config, scheduled bool) (runErr error) {
	if !s.updateMu.TryLock() { return ErrUpdateBusy }
	defer s.updateMu.Unlock()
	if err := ctx.Err(); err != nil { return err }
	latest, err := s.store.GetByID(ctx, cfg.ID)
	if err != nil { return err }
	cfg = latest
	if !cfg.Enabled || cfg.AcmeOnly { return fmt.Errorf("该 DDNS 配置未启用或仅用于证书申请") }
 if !cfg.IPv4Enabled&&!cfg.IPv6Enabled{return fmt.Errorf("请至少启用一种 IP 地址族后再同步")}
	localSaveOnly := false
 var faults []string
 var probeAt time.Time
 defer func(){
  if s.notify==nil || errors.Is(runErr,context.Canceled) || ctx.Err()!=nil{return}
  if err:=s.notify.RecordDDNSHealth(ctx,cfg.ID,cfg.RootDomain,cfg.Provider,faults,probeAt);err!=nil{
   s.logger.Error("ddns alert state persistence failed","domain",cfg.RootDomain,"error",err)
  }
 }()

	if err := s.store.checkExistingTaskConflict(ctx, cfg); err != nil {
		faults = append(faults, "task_conflict")
		if e := s.store.UpdateStatus(ctx, cfg.ID, cfg.LastIPv4, cfg.LastIPv6, "error", err.Error()); e != nil {
			faults = append(faults, "storage")
		}
		return err
	}
	cred, err := s.loadCredentialsByID(ctx, cfg.ID)
	if err != nil {
		faults=append(faults,"credentials")
		if e:=s.store.UpdateStatus(ctx, cfg.ID, cfg.LastIPv4, cfg.LastIPv6, "error", err.Error());e!=nil{faults=append(faults,"storage")}
		return err
	}
	cred.Provider = cfg.Provider
	provider := s.providerFor(cfg.Provider)

	snapshot:=s.ProbePublicIP(ctx,false)
 if err:=ctx.Err();err!=nil{return err}
 if errors.Is(snapshot.Err,context.Canceled){return snapshot.Err}
 probeAt=snapshot.CheckedAt
 detectedIPv4,detectedIPv6:=snapshot.IPv4,snapshot.IPv6
	if detectedIPv4 != "" && !publicip.IsPublicIPv4(detectedIPv4) {
		detectedIPv4 = ""
	}
	if detectedIPv6 != "" && !publicip.IsPublicIPv6(detectedIPv6) {
		detectedIPv6 = ""
	}
	if !IsEdgeProvider(cfg.Provider) {
  if cfg.IPv4Enabled&&detectedIPv4==""{faults=append(faults,"probe_A")}
  if cfg.IPv6Enabled&&detectedIPv6==""{faults=append(faults,"probe_AAAA")}
 }
 storeIPv4 := cfg.LastIPv4
	storeIPv6 := cfg.LastIPv6
	if !publicip.IsPublicIPv4(storeIPv4) {
		storeIPv4 = ""
	}
	if !publicip.IsPublicIPv6(storeIPv6) {
		storeIPv6 = ""
	}
	// A last-known address is display history only. Never send it to a DNS
	// provider after a failed probe. The other family can still synchronize.
	if cfg.IPv4Enabled && detectedIPv4 != "" { storeIPv4 = detectedIPv4 }
	if cfg.IPv6Enabled && detectedIPv6 != "" { storeIPv6 = detectedIPv6 }

	recordNames := cfg.RecordNamesList()
	domainRecords := make([]DomainRecord, 0, len(recordNames))
	var lastErr error
	var errCount, okCount int
	var changes []string
	zoneCache := make(map[string]zoneHost)

	for _, name := range recordNames {
		fqdn := FQDNFromRecord(cfg, name)
		if scheduled && (cfg.Provider == "esa" || cfg.Provider == "edgeone") {
			if previous, ok := unchangedOrigin(cfg, fqdn, detectedIPv4, detectedIPv6); ok {
				domainRecords = append(domainRecords, previous)
				okCount++
				continue
			}
		}
		zone, record, zoneErr := s.resolveZone(ctx, provider, cred, fqdn, zoneCache)
		if zoneErr != nil {
			dr := DomainRecord{Domain: fqdn, Status: "error", Message: zoneErr.Error()}
			domainRecords = append(domainRecords, dr)
			lastErr = zoneErr
   faults=append(faults,"zone")
			errCount++
			continue
		}
		fqdn = joinDomainLine(zone, record)
		dr,recordChanges,successful,syncErr:=syncRecordFamilies(ctx,provider,cred,zone,record,fqdn,cfg,detectedIPv4,detectedIPv6,s.logger)
		changes=append(changes,recordChanges...)
		if syncErr!=nil{lastErr=syncErr;errCount++;faults=appendDDNSFaults(faults,syncErr);if successful>0{okCount++}}else{okCount++}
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
		overallError = fmt.Sprintf("%d 个域名存在地址族同步失败；其他记录已独立处理", errCount)
		lastErr = nil
 s.logger.Warn("ddns partial sync failed","domain",cfg.RootDomain,"error",overallError)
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
			s.notify.AlertResource(ctx,notify.EventDDNSIPChange,"DDNS 记录已同步",msg,fmt.Sprint(cfg.ID),"")
		}else{s.logger.Warn("ddns notification service unavailable","domain",cfg.RootDomain)}
	}
	if persistErr != nil {
		faults=append(faults,"storage")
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
	if name == "esa" || name == "edgeone" {
		return newEdgeProvider(name)
	}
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
	// Edge platforms identify records by cloud inventory, not DNS zone suffix.
	// The resolved origin is retained on the task-scoped provider for all writes.
	if edge, ok := provider.(*edgeProvider); ok {
		fqdn = normalizeOriginName(fqdn)
		_, err = edge.load(ctx, cred, "", fqdn)
		return fqdn, "@", err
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
	if in.AcmeOnly && IsEdgeProvider(in.Provider) {
		return fmt.Errorf("边缘源站同步凭据不支持证书 DNS-01 验证")
	}
	if _, err := FQDNsFromSaveInput(in); err != nil {
		return err
	}
	switch strings.TrimSpace(in.Provider) {
	case "esa", "edgeone", "dnspod", "cloudflare", "alidns", "tencentcloud", "volcengine", "huaweicloud", "baiducloud", "dnshe", "":
	default:
		return fmt.Errorf("不支持的 DNS Provider")
	}
	return nil
}

// syncRecordFamilies never receives or substitutes a historical DNS address.
func syncRecordFamilies(ctx context.Context,provider Provider,cred Credentials,zone,record,fqdn string,cfg Config,detectedIPv4,detectedIPv6 string,logger *slog.Logger)(DomainRecord,[]string,int,error){
 dr:=DomainRecord{Domain:fqdn};var changes []string
 // Edge platforms update only address families already present in the selected origin.
 // A task can include mixed IPv4-only and IPv6-only domains without false errors.
 if edge, ok := provider.(*edgeProvider); ok {
  v4,v6,err := edge.sourceAddresses(ctx,cred,zone,record)
  if err != nil {
   dr.Status,dr.Message = "error",err.Error()
   return dr,nil,0,&ddnsFault{code:"read_origin",err:err}
  }
  dr.OriginKnown = true
  choice := edge.choices[normalizeOriginName(fqdn)]
  dr.OriginSiteID, dr.OriginRecordID = choice.SiteID, choice.RecordID
  dr.IPv4,dr.IPv6 = v4,v6
  cfg.IPv4Enabled = cfg.IPv4Enabled && v4 != ""
  cfg.IPv6Enabled = cfg.IPv6Enabled && v6 != ""
  if !cfg.IPv4Enabled && !cfg.IPv6Enabled {
   err := fmt.Errorf("源站没有已启用的地址类型，请调整同步设置")
   dr.Status,dr.Message = "error",err.Error()
   return dr,nil,0,&ddnsFault{code:"origin_family",err:err}
  }
 }
 if !publicip.IsPublicIPv4(detectedIPv4){detectedIPv4=""}
 if !publicip.IsPublicIPv6(detectedIPv6){detectedIPv6=""}
		var familyErrors []error
		var successful int
		changed := false
		for _, family := range []struct{ enabled bool; kind, address string }{
			{cfg.IPv4Enabled,"A",detectedIPv4},{cfg.IPv6Enabled,"AAAA",detectedIPv6},
		} {
			if !family.enabled { continue }
			if family.address == "" {
				familyErrors=append(familyErrors,&ddnsFault{code:"probe_"+family.kind,err:fmt.Errorf("%s 公网地址探测失败，未修改 DNS",family.kind)})
				continue
			}
			current,getErr:=provider.GetRecordIP(ctx,cred,zone,record,family.kind)
			if getErr!=nil { familyErrors=append(familyErrors,&ddnsFault{code:"read_"+family.kind,err:fmt.Errorf("%s: %w",family.kind,getErr)});continue }
			if family.kind=="A" {dr.IPv4=current} else {dr.IPv6=current}
			if current!=family.address {
				if updateErr:=provider.UpdateRecord(ctx,cred,zone,record,family.kind,family.address);updateErr!=nil {
					familyErrors=append(familyErrors,&ddnsFault{code:"write_"+family.kind,err:fmt.Errorf("%s: %w",family.kind,updateErr)});continue
				}
				if family.kind=="A" {dr.IPv4=family.address} else {dr.IPv6=family.address}
				changes=append(changes,describeDNSChange(fqdn,family.kind,current,family.address))
				changed=true
				logger.Info("ddns record updated","domain",fqdn,"type",family.kind,"ip",family.address)
			}
			successful++
		}

 err:=errors.Join(familyErrors...)
 if err!=nil{dr.Status="error";dr.Message=err.Error()}else if changed{dr.Status="ok";dr.Message="已更新"}else{dr.Status="unchanged";dr.Message="记录未变化"}
 return dr,changes,successful,err
}
