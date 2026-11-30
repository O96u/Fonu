package acme

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-acme/lego/v4/certcrypto"
	legocert "github.com/go-acme/lego/v4/certificate"
	"github.com/go-acme/lego/v4/lego"
	"github.com/go-acme/lego/v4/registration"

	certstore "github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/certexport"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/ddns"
	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/settings"
)

type Service struct {
	cfg      config.Config
	store    *certstore.Store
	ddnsSvc  *ddns.Service
	settings *settings.Store
	proxySvc   *service.ProxyService
	certExport *certexport.Service
	logger     *slog.Logger
	notify     *notify.Service
	jobs     *JobManager

	operationMu sync.Mutex
	expiryAlertMu sync.Mutex
	expiryAlerted map[string]string
}

func NewService(cfg config.Config, store *certstore.Store, ddnsSvc *ddns.Service, settings *settings.Store, proxySvc *service.ProxyService, certExport *certexport.Service, logger *slog.Logger, notifySvc *notify.Service) *Service {
	return &Service{
		cfg:        cfg,
		store:      store,
		ddnsSvc:    ddnsSvc,
		settings:   settings,
		proxySvc:   proxySvc,
		certExport: certExport,
		logger:     logger.With("module", "ACME"),
		notify:          notifySvc,
		jobs:            NewJobManager(),
		expiryAlerted:   map[string]string{},
	}
}

func (s *Service) List(ctx context.Context) ([]certstore.Record, error) {
	return s.store.List(ctx)
}

func (s *Service) Get(ctx context.Context, domain string) (certstore.Record, error) {
	return s.store.GetByDomain(ctx, domain)
}

type ApplyOptions struct {
	AutoRenew *bool
	DDNSConfigID   int64
	InlineDNS      InlineDNS
	SaveDNSProfile bool
	DNSProfileName string
	Export         certstore.ExportConfig
}

func (s *Service) StartApply(ctx context.Context, domains []string, ca, email string, opts ApplyOptions, name string) (string, error) {
	if opts.AutoRenew != nil && *opts.AutoRenew && opts.InlineDNS.HasValues() && opts.DDNSConfigID <= 0 && !opts.SaveDNSProfile { return "", fmt.Errorf("自动续签需要保存 DNS 凭证，请勾选保存 DNS 凭证") }
	domains, ca, email, primary, dnsZone, provider, cred, err := s.prepareApply(ctx, domains, ca, email, &opts)
	if err != nil {
		return "", err
	}
	if opts.DDNSConfigID <= 0 && !opts.InlineDNS.HasValues() {
		if cfg, _, _, err := s.ddnsSvc.CredentialsForCertDomains(ctx, domains); err == nil { opts.DDNSConfigID = cfg.ID }
	}
	job := s.jobs.Create()
	go s.runApplyJob(job, dnsZone, domains, ca, email, primary, provider, cred, name, opts.Export, opts.AutoRenew, opts.DDNSConfigID)
	return job.ID(), nil
}

func (s *Service) prepareApply(ctx context.Context, domains []string, ca, email string, opts *ApplyOptions) ([]string, string, string, string, string, string, ddns.Credentials, error) {
	normalized, normErr := NormalizeCertDomains(domains)
	if normErr != nil && opts.DDNSConfigID <= 0 && !opts.InlineDNS.HasValues() {
		return nil, "", "", "", "", "", ddns.Credentials{}, normErr
	}
	if normErr == nil {
		domains = normalized
	}
	if opts.DDNSConfigID > 0 {
		return s.prepareApplyWithConfig(ctx, domains, ca, email, opts.DDNSConfigID)
	}
	if opts.InlineDNS.HasValues() {
		domains, ca, email, primary, dnsZone, provider, cred, err := s.prepareApplyWithInline(ctx, domains, ca, email, opts.InlineDNS)
		if err != nil {
			return nil, "", "", "", "", "", ddns.Credentials{}, err
		}
		if opts.SaveDNSProfile {
			id, err := s.saveACMEDNSProfile(ctx, domains, opts.InlineDNS, opts.DNSProfileName)
			if err != nil { return nil, "", "", "", "", "", ddns.Credentials{}, err }
			opts.DDNSConfigID = id
		}
		return domains, ca, email, primary, dnsZone, provider, cred, nil
	}
	if cfg, _, _, err := s.ddnsSvc.CredentialsForCertDomains(ctx, domains); err == nil {
		opts.DDNSConfigID = cfg.ID
		return s.prepareApplyWithConfig(ctx, domains, ca, email, cfg.ID)
	}
	return nil, "", "", "", "", "", ddns.Credentials{}, fmt.Errorf("请选择已保存的 DNS 凭证，或填写 DNS 服务商 Token")
}

func (s *Service) saveACMEDNSProfile(ctx context.Context, domains []string, inline InlineDNS, remark string) (int64,error) {
	zones := InferDNSZonesFromDomains(domains)
	if len(zones) == 0 {
		return 0,fmt.Errorf("无法从域名推断 DNS 区域")
	}
	domainLines := make([]string, 0, len(zones))
	for _, zone := range zones {
		domainLines = append(domainLines, zone)
	}
	cfg, err := s.ddnsSvc.CreateACMECredential(ctx, ddns.SaveInput{
		Provider:   inline.Provider,
		Remark:     strings.TrimSpace(remark),
		Domains:    domainLines,
		APIToken:   inline.APIToken,
		APITokenID: inline.APITokenID,
		APISecret:  inline.APISecret,
	})
	return cfg.ID,err
}

func (s *Service) prepareApplyWithInline(ctx context.Context, domains []string, ca, email string, inline InlineDNS) ([]string, string, string, string, string, string, ddns.Credentials, error) {
	domains, err := NormalizeCertDomains(domains)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	primary := PrimaryCertDomain(domains)
	if primary == "" {
		return nil, "", "", "", "", "", ddns.Credentials{}, fmt.Errorf("请填写至少一个域名")
	}
	email, err = s.resolveACMEEmail(ctx, email)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	ca, err = s.resolveCA(ctx, ca)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	if err := ValidateCADomains(ca, domains); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	provider := strings.TrimSpace(inline.Provider)
	if provider == "" {
		provider = "cloudflare"
	}
	cred := inline.credentials()
	if err := validateDNSCredentials(provider, cred); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	zones := InferDNSZonesFromDomains(domains)
	if err := DomainsUnderZones(domains, zones); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	dnsZone := zones[0]
	if cfg, _, _, err := s.ddnsSvc.CredentialsForCertDomains(ctx, domains); err == nil {
		dnsZone = cfg.RootDomain
		zones = cfg.ManagedDNSZones()
		if len(zones) > 0 {
			dnsZone = zones[0]
		}
	}
	return domains, ca, email, primary, dnsZone, provider, cred, nil
}

func (s *Service) StreamJob(ctx context.Context, w http.ResponseWriter, jobID string, flush func() error) error {
	return s.jobs.Stream(ctx, w, jobID, flush)
}

func (s *Service) prepareApplyWithConfig(ctx context.Context, domains []string, ca, email string, ddnsConfigID int64) ([]string, string, string, string, string, string, ddns.Credentials, error) {
	domains, err := NormalizeCertDomains(domains)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	primary := PrimaryCertDomain(domains)
	if primary == "" {
		return nil, "", "", "", "", "", ddns.Credentials{}, fmt.Errorf("请填写至少一个域名")
	}
	email, err = s.resolveACMEEmail(ctx, email)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	ca, err = s.resolveCA(ctx, ca)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	if err := ValidateCADomains(ca, domains); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}

	cfg, provider, cred, err := s.ddnsSvc.CredentialsForConfigID(ctx, ddnsConfigID)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	if err := validateDNSCredentials(provider, cred); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	zones := cfg.ManagedDNSZones()
	if err := DomainsUnderZones(domains, zones); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	dnsZone := cfg.RootDomain
	if len(zones) > 0 {
		dnsZone = zones[0]
	}
	return domains, ca, email, primary, dnsZone, provider, cred, nil
}

func (s *Service) prepareApplyByZone(ctx context.Context, dnsZone string, domains []string, ca, email string) ([]string, string, string, string, string, string, ddns.Credentials, error) {
	domains, err := NormalizeCertDomains(domains)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	dnsZone = strings.ToLower(strings.TrimSpace(dnsZone))
	ddnsCfg, err := s.ddnsSvc.ConfigForDNSZone(ctx, dnsZone)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	if err := DomainsUnderZones(domains, ddnsCfg.ManagedDNSZones()); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	primary := PrimaryCertDomain(domains)
	if primary == "" {
		return nil, "", "", "", "", "", ddns.Credentials{}, fmt.Errorf("请填写至少一个域名")
	}
	email, err = s.resolveACMEEmail(ctx, email)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	ca, err = s.resolveCA(ctx, ca)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	if err := ValidateCADomains(ca, domains); err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	provider, cred, err := s.dnsCredentialsForDomain(ctx, dnsZone)
	if err != nil {
		return nil, "", "", "", "", "", ddns.Credentials{}, err
	}
	return domains, ca, email, primary, dnsZone, provider, cred, nil
}

func (s *Service) runApplyJob(job *Job, dnsZone string, domains []string, ca, email, primary, provider string, cred ddns.Credentials, name string, export certstore.ExportConfig, autoRenew *bool, dnsConfigID int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if !s.operationMu.TryLock() {
		job.Finish(JobDonePayload{OK:false, Error:"已有证书操作正在执行，请稍后重试", Domain:primary})
		return
	}
	defer s.operationMu.Unlock()
	job.Info("开始申请证书…")
	job.Info(fmt.Sprintf("主域名: %s", primary))
	job.Info(fmt.Sprintf("覆盖域名: %s", formatApplyDomains(domains)))
	job.Info(fmt.Sprintf("DNS 凭证: %s (%s)", dnsZone, provider))

	rec, err := s.obtain(ctx, job, ca, email, provider, cred, primary, domains)
	if err != nil {
		s.markCertError(ctx, primary, domains, ca, err)
		s.setCertName(ctx, primary, name)
		job.Error(err.Error())
		job.Finish(JobDonePayload{OK: false, Error: err.Error(), Domain: primary})
		return
	}
	s.setCertName(ctx, primary, name)
	if autoRenew != nil {
		if err := s.store.SetAutoRenew(ctx, primary, *autoRenew); err != nil {
			job.Error("证书已签发，但保存自动续签策略失败：" + err.Error())
			job.Finish(JobDonePayload{OK: false, Error: "证书已签发，但自动续签策略保存失败", Domain: primary})
			return
		}
	}
	if dnsConfigID > 0 { if err := s.store.SetDNSConfig(ctx, primary, dnsConfigID); err != nil { job.Warn("保存 DNS 凭证关联失败：" + err.Error()) } }
	s.saveCertExport(ctx, primary, export)
	if err := s.settings.Set(ctx, settings.KeyACMECA, ca); err != nil {
		job.Warn("保存 ACME 颁发机构设置失败: " + err.Error())
	}
	if updated, err := s.store.GetByDomain(ctx, primary); err == nil { rec = updated }
	s.syncCertExport(ctx, rec)
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		job.Warn("原生网关发布失败: " + err.Error())
	} else {
		job.Info("原生网关配置已发布")
	}
	job.Info("证书申请完成")
	job.Finish(jobDoneFromRecord(rec, nil))
}

func (s *Service) Apply(ctx context.Context, dnsZone string, domains []string, ca, email string) ([]certstore.Record, error) {
	if !s.operationMu.TryLock() { return nil,fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	domains, ca, email, primary, _, provider, cred, err := s.prepareApplyByZone(ctx, dnsZone, domains, ca, email)
	if err != nil {
		return nil, err
	}
	rec, err := s.obtain(ctx, nil, ca, email, provider, cred, primary, domains)
	if err != nil {
		s.markCertError(ctx, primary, domains, ca, err)
		return nil, err
	}
	if err := s.settings.Set(ctx, settings.KeyACMECA, ca); err != nil {
		s.logger.Warn("save acme ca setting failed", "error", err.Error())
	}
	s.syncCertExport(ctx, rec)
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		s.logger.Error("gateway publication after cert apply failed", "error", err.Error())
	}
	_ = rec
	return s.store.List(ctx)
}

func (s *Service) Import(ctx context.Context, certPEM, keyPEM, certFile, keyFile string, export certstore.ExportConfig) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	certBytes, err := certstore.ResolvePEMSource(certPEM, certFile)
	if err != nil {
		return certstore.Record{}, fmt.Errorf("证书：%w", err)
	}
	keyBytes, err := certstore.ResolvePEMSource(keyPEM, keyFile)
	if err != nil {
		return certstore.Record{}, fmt.Errorf("私钥：%w", err)
	}

	info, err := certstore.InspectImport(certBytes, keyBytes)
	if err != nil {
		return certstore.Record{}, err
	}

	unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
	certPath, keyPath, finishFiles, err := stageCertFiles(s.cfg.CertsDir(), info.Domains, certBytes, keyBytes)
	if err != nil {
		return certstore.Record{}, err
	}
	defer finishFiles(false)

	status := "ok"
	if time.Now().After(info.ExpiresAt) {
		status = "expired"
	}

	domainsJSON := EncodeCertDomains(info.Domains)
	record, err := s.store.Upsert(ctx, info.Primary, info.Wildcard, domainsJSON, "imported", certPath, keyPath, info.ExpiresAt, status, "")
	if err != nil {
		return certstore.Record{}, err
	}

	if err := finishFiles(true); err != nil { return certstore.Record{}, err }
	unlockPublication()
	s.saveCertExport(ctx, info.Primary, export)
	rec, err := s.store.GetByDomain(ctx, info.Primary)
	if err != nil {
		return record, nil
	}
	s.syncCertExport(ctx, rec)
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		s.logger.Warn("gateway publication after cert import failed", "error", err.Error())
	}
	s.logger.Info("certificate imported", "domain", info.Primary, "domains", info.Domains, "expires_at", info.ExpiresAt.Format(time.RFC3339))
	return rec, nil
}

func (s *Service) Delete(ctx context.Context, domain string) error {
	if !s.operationMu.TryLock() { return fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return fmt.Errorf("域名不能为空")
	}
	existing, err := s.store.GetByDomain(ctx, domain)
	if err != nil {
		return err
	}
	unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
	if err:=s.proxySvc.CheckCertificateDeletionLocked(ctx,existing);err!=nil{return err}
	if err := s.store.Delete(ctx, domain); err != nil { return err }
	if err := removeCertFiles(s.cfg.CertsDir(), existing); err != nil {
		s.logger.Warn("remove cert files failed", "domain", domain, "error", err.Error())
	}
	unlockPublication()
	s.removeCertExport(ctx, existing)
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		s.logger.Warn("gateway publication after cert delete failed", "error", err.Error())
	}
	s.logger.Info("certificate deleted", "domain", domain)
	return nil
}

func (s *Service) Renew(ctx context.Context, domain string, ca string) (_ certstore.Record, renewErr error) {
	if !s.operationMu.TryLock() { return certstore.Record{},fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	if err:=ctx.Err();err!=nil {return certstore.Record{},err}
	rootDomain := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(domain, "*.")))
	if rootDomain == "" {
		return certstore.Record{}, fmt.Errorf("请选择要续签的证书域名")
	}
	existing, err := s.store.GetByDomain(ctx, rootDomain)
	if err != nil {
		return certstore.Record{}, err
	}
	if existing.ACMECA == "imported" {
		return certstore.Record{}, fmt.Errorf("手动导入的证书无法自动续签，请在编辑中更换证书或重新导入")
	}
 defer func(){if renewErr!=nil&&s.notify!=nil&&ctx.Err()==nil{s.notify.Alert(ctx,notify.EventCertRenewFailure,"证书续签失败",fmt.Sprintf("%s: %s",rootDomain,renewErr.Error()))}}()
	if ca == "" {
		ca = existing.ACMECA
	}
	ca, err = s.resolveCA(ctx, ca)
	if err != nil {
		return certstore.Record{}, err
	}
	email, err := s.resolveACMEEmail(ctx, "")
	if err != nil {
		return certstore.Record{}, err
	}
	domains := existing.Domains
	if len(domains) == 0 {
		domains = LegacyCertDomains(existing.Domain, existing.Wildcard)
	}
	var provider string
	var cred ddns.Credentials
	if existing.DNSConfigID > 0 {
		cfg, p, c, e := s.ddnsSvc.CredentialsForConfigID(ctx, existing.DNSConfigID)
		if e != nil { return certstore.Record{}, fmt.Errorf("已关联 DNS 凭证不可用：%w", e) }
		if e = DomainsUnderZones(domains, cfg.ManagedDNSZones()); e != nil { return certstore.Record{}, e }
		provider, cred = p, c
	} else {
		_, p, c, e := s.ddnsSvc.CredentialsForCertDomains(ctx, domains)
		if e != nil { return certstore.Record{}, e }
		provider, cred = p, c
	}
	if err := validateDNSCredentials(provider, cred); err != nil { return certstore.Record{}, err }
	rec, err := s.obtain(ctx, nil, ca, email, provider, cred, existing.Domain, domains)
	if err != nil {
		s.markCertError(ctx, rootDomain, domains, ca, err)
		return certstore.Record{}, err
	}
	s.syncCertExport(ctx, rec)
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		s.logger.Error("gateway publication after cert renew failed", "error", err.Error())
	}
	out, err := s.store.GetByDomain(ctx, rootDomain)
	if err != nil {
		return certstore.Record{}, err
	}
	if s.notify != nil {
		expires := "未知"
		if out.ExpiresAt != nil {
			expires = out.ExpiresAt.Local().Format("2006-01-02")
		}
		s.notify.Alert(ctx, notify.EventCertRenewSuccess, "证书续签成功",
			fmt.Sprintf("%s 已续签，到期 %s", rootDomain, expires))
	}
	return out, nil
}

func (s *Service) saveCertExport(ctx context.Context, domain string, export certstore.ExportConfig) {
	if s.certExport == nil {
		return
	}
	if !export.Enabled && len(export.Targets) == 0 && strings.TrimSpace(export.OnChangeShell) == "" && !export.SSH.Enabled {
		return
	}
	if _, err := s.certExport.SaveExport(ctx, domain, export); err != nil {
		s.logger.Warn("save cert export failed", "domain", domain, "error", err.Error())
	}
}

func (s *Service) syncCertExport(ctx context.Context, rec certstore.Record) {
	if s.certExport == nil {
		return
	}
	s.certExport.SyncFromRecord(ctx, rec)
}

func (s *Service) removeCertExport(ctx context.Context, rec certstore.Record) {
	if s.certExport == nil {
		return
	}
	s.certExport.RemoveFromRecord(ctx, rec)
}

func (s *Service) Update(ctx context.Context, domain, name string, export certstore.ExportConfig, certPEM, keyPEM string) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	certPEM = strings.TrimSpace(certPEM)
	keyPEM = strings.TrimSpace(keyPEM)
	if certPEM == "" && keyPEM == "" {
		return s.UpdateMeta(ctx, domain, name, export)
	}

	existing, err := s.store.GetByDomain(ctx, domain)
	if err != nil {
		return certstore.Record{}, err
	}
	if existing.ACMECA != "imported" {
		return certstore.Record{}, fmt.Errorf("仅手动导入的证书支持更换证书与私钥")
	}
	if certPEM == "" || keyPEM == "" {
		return certstore.Record{}, fmt.Errorf("更换证书需同时提供证书与私钥")
	}

	certBytes, err := certstore.ResolvePEMSource(certPEM, "")
	if err != nil {
		return certstore.Record{}, fmt.Errorf("证书：%w", err)
	}
	keyBytes, err := certstore.ResolvePEMSource(keyPEM, "")
	if err != nil {
		return certstore.Record{}, fmt.Errorf("私钥：%w", err)
	}
	info, err := certstore.InspectImport(certBytes, keyBytes)
	if err != nil {
		return certstore.Record{}, err
	}
	if strings.ToLower(info.Primary) != strings.ToLower(existing.Domain) {
		return certstore.Record{}, fmt.Errorf("新证书与当前记录域名不一致，请删除后重新导入")
	}

	oldNames := certstore.RecordStorageNames(existing)
	unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
	certPath, keyPath, finishFiles, err := stageCertFiles(s.cfg.CertsDir(), info.Domains, certBytes, keyBytes)
	if err != nil {
		return certstore.Record{}, err
	}
	defer finishFiles(false)

	status := "ok"
	if time.Now().After(info.ExpiresAt) {
		status = "expired"
	}
	domainsJSON := EncodeCertDomains(info.Domains)
	if _, err := s.store.Upsert(ctx, existing.Domain, info.Wildcard, domainsJSON, "imported", certPath, keyPath, info.ExpiresAt, status, ""); err != nil {
		return certstore.Record{}, err
	}

	if err := finishFiles(true); err != nil { return certstore.Record{}, err }
	rec, err := s.store.GetByDomain(ctx, existing.Domain)
	if err != nil {
		return certstore.Record{}, err
	}
	newNames := certstore.RecordStorageNames(rec)
	certsDir := s.cfg.CertsDir()
	for _, old := range oldNames {
		if !storageNameInList(old, newNames) {
			if err := os.RemoveAll(filepath.Join(certsDir, old)); err != nil {
				s.logger.Warn("remove old cert storage failed", "dir", old, "error", err.Error())
			}
		}
	}

	unlockPublication()
	rec, err = s.UpdateMeta(ctx, existing.Domain, name, export)
	if err != nil {
		return certstore.Record{}, err
	}
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		s.logger.Warn("gateway publication after cert update failed", "error", err.Error())
	}
	s.logger.Info("imported certificate updated", "domain", existing.Domain)
	return rec, nil
}

func storageNameInList(name string, list []string) bool {
	for _, n := range list {
		if n == name {
			return true
		}
	}
	return false
}

func (s *Service) UpdateMeta(ctx context.Context, domain, name string, export certstore.ExportConfig) (certstore.Record, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return certstore.Record{}, fmt.Errorf("域名不能为空")
	}
	existing, err := s.store.GetByDomain(ctx, domain)
	if err != nil {
		return certstore.Record{}, err
	}
	if export.LastSyncAt == "" {
		export.LastSyncAt = existing.Export.LastSyncAt
	}
	if export.LastError == "" && !export.Enabled {
		export.LastError = existing.Export.LastError
	}
	if export.SSH.LastSyncAt == "" {
		export.SSH.LastSyncAt = existing.Export.SSH.LastSyncAt
	}
	if export.SSH.LastError == "" && !export.SSH.Enabled {
		export.SSH.LastError = existing.Export.SSH.LastError
	}
	export = certstore.MergeExportSecrets(export, existing.Export)
	norm, err := export.Normalize(s.cfg.CertsDir())
	if err != nil {
		return certstore.Record{}, err
	}
	if err := s.store.UpdateMeta(ctx, domain, name, norm); err != nil {
		return certstore.Record{}, err
	}
	rec, err := s.store.GetByDomain(ctx, domain)
	if err != nil {
		return certstore.Record{}, err
	}
	if rec.Export.Enabled || rec.Export.SSH.Enabled {
		s.syncCertExport(ctx, rec)
	}
	return rec, nil
}

func (s *Service) SetDNSConfig(ctx context.Context, domain string, id int64) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	rec, err := s.store.GetByDomain(ctx, domain)
	if err != nil { return rec, err }
	if rec.ACMECA == "imported" { return rec, fmt.Errorf("导入证书不需要 DNS 凭证") }
	if id < 0 { return rec, fmt.Errorf("无效的 DNS 凭证") }
	if id > 0 {
		cfg, provider, cred, e := s.ddnsSvc.CredentialsForConfigID(ctx, id)
		if e != nil { return rec, e }
		if e = DomainsUnderZones(rec.Domains, cfg.ManagedDNSZones()); e != nil { return rec, e }
		if e = validateDNSCredentials(provider, cred); e != nil { return rec, e }
	}
	if err = s.store.SetDNSConfig(ctx, domain, id); err != nil { return rec, err }
	return s.store.GetByDomain(ctx, domain)
}

func (s *Service) SetAutoRenew(ctx context.Context, domain string, enabled bool) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	rec, err := s.store.GetByDomain(ctx, domain)
	if err != nil { return rec, err }
	if rec.ACMECA == "imported" { return rec, fmt.Errorf("手动导入证书不支持自动续签") }
	if err := s.store.SetAutoRenew(ctx, domain, enabled); err != nil { return rec, err }
	return s.store.GetByDomain(ctx, domain)
}

func (s *Service) Tick(ctx context.Context) { _ = s.TickErr(ctx) }

func (s *Service) TickErr(ctx context.Context) error {
	records, err := s.store.List(ctx)
	if err != nil { return err }
	failed := 0
	threshold, err := s.settings.GetInt(ctx, settings.KeyCertRenewThreshold)
	if err != nil || threshold <= 0 {
		threshold = 30
	}
	for _, rec := range records {
		if err:=ctx.Err();err!=nil {return err}
		if rec.ExpiresAt == nil {
			continue
		}
		if rec.DaysLeft <= threshold {
			s.maybeAlertCertExpiry(ctx, rec.Domain, rec.DaysLeft)
		}
		if rec.DaysLeft <= threshold {
			if rec.ACMECA == "imported" || !rec.AutoRenew {
				continue
			}
			if _, err := s.Renew(ctx, rec.Domain, rec.ACMECA); err != nil {
				failed++
				s.logger.Error("certificate renew failed", "domain", rec.Domain, "error", err.Error())

			}
		}
	}
	if failed > 0 { return fmt.Errorf("%d certificate renewals failed",failed) }
	return ctx.Err()
}

func (s *Service) maybeAlertCertExpiry(ctx context.Context, domain string, daysLeft int) {
	if s.notify == nil {
		return
	}
	today := time.Now().Format("2006-01-02")
	s.expiryAlertMu.Lock()
	if s.expiryAlerted[domain] == today {
		s.expiryAlertMu.Unlock()
		return
	}
	s.expiryAlerted[domain] = today
	s.expiryAlertMu.Unlock()

	msg := fmt.Sprintf("%s 剩余 %d 天到期", domain, daysLeft)
	if daysLeft <= 0 {
		msg = fmt.Sprintf("%s 已到期或即将失效", domain)
	}
	s.notify.Alert(ctx, notify.EventCertExpiry, "证书即将到期", msg)
}

// setCertName 保存证书自定义名称（仅本地识别用途）；名称为空则跳过，保留原名。
func (s *Service) setCertName(ctx context.Context, primary, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	if err := s.store.SetName(ctx, primary, name); err != nil {
		s.logger.Warn("save cert name failed", "domain", primary, "error", err.Error())
	}
}

func (s *Service) markCertError(ctx context.Context, primary string, domains []string, ca string, err error) {
	if err == nil {
		return
	}
	errMsg := err.Error()
	s.logger.Error("certificate operation failed", "domain", primary, "error", errMsg)
	if old, e := s.store.GetByDomain(ctx, primary); e == nil && old.CertPath != "" {
		_ = s.store.UpdateStatus(ctx, primary, "error", errMsg)
		return
	}
	_, upsertErr := s.store.Upsert(ctx, primary, HasWildcardDomain(domains), EncodeCertDomains(domains), ca, "", "", time.Time{}, "error", errMsg)
	if upsertErr != nil {
		s.logger.Error("save cert error status failed", "domain", primary, "error", upsertErr.Error())
	}
}

func (s *Service) resolveCA(ctx context.Context, ca string) (string, error) {
	if strings.TrimSpace(ca) == "" {
		ca, err := s.settings.Get(ctx, settings.KeyACMECA)
		if err != nil || strings.TrimSpace(ca) == "" {
			ca = CALetsEncrypt
		}
	}
	ca = NormalizeCA(ca)
	if err := ValidateCA(ca); err != nil {
		return "", err
	}
	return ca, nil
}

func (s *Service) registerACMEAccount(ctx context.Context, client *lego.Client, ca string, logStep func(string)) (*registration.Resource, error) {
	reg, err := client.Registration.ResolveAccountByKey()
	if err == nil {
		return reg, nil
	}
	logStep("注册 ACME 账户…")
	switch NormalizeCA(ca) {
	case CAZeroSSL:
		apiKey, _ := s.settings.Get(ctx, settings.KeyZeroSSLAPIKey)
		kid, _ := s.settings.Get(ctx, settings.KeyZeroSSLEABKid)
		hmac, _ := s.settings.Get(ctx, settings.KeyZeroSSLEABHmac)
		kid, hmac, eabErr := resolveZeroSSLEAB(ctx, apiKey, kid, hmac)
		if eabErr != nil {
			return nil, eabErr
		}
		return client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
			TermsOfServiceAgreed: true,
			Kid:                  kid,
			HmacEncoded:          hmac,
		})
	case CAGoogle:
		kid, _ := s.settings.Get(ctx, settings.KeyGoogleEABKid)
		hmac, _ := s.settings.Get(ctx, settings.KeyGoogleEABHmac)
		kid, hmac = strings.TrimSpace(kid), strings.TrimSpace(hmac)
		if kid == "" || hmac == "" {
			return nil, fmt.Errorf("请先在设置中配置 Google Trust Services EAB Kid 和 Hmac")
		}
		return client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
			TermsOfServiceAgreed: true,
			Kid:                  kid,
			HmacEncoded:          hmac,
		})
	case CASSLcom:
		kid, _ := s.settings.Get(ctx, settings.KeySSLcomEABKid)
		hmac, _ := s.settings.Get(ctx, settings.KeySSLcomEABHmac)
		kid, hmac = strings.TrimSpace(kid), strings.TrimSpace(hmac)
		if kid == "" || hmac == "" {
			return nil, fmt.Errorf("请先在设置中配置 SSL.com EAB Kid 和 Hmac")
		}
		return client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
			TermsOfServiceAgreed: true,
			Kid:                  kid,
			HmacEncoded:          hmac,
		})
	case CAFreeSSL:
		kidStored, _ := s.settings.Get(ctx, settings.KeyFreeSSLEABKid)
		hmacStored, _ := s.settings.Get(ctx, settings.KeyFreeSSLEABHmac)
		autoToken, _ := s.settings.Get(ctx, settings.KeyFreeSSLAutomationToken)
		kid, hmac, eabErr := resolveFreeSSLEAB(ctx, autoToken, kidStored, hmacStored)
		if eabErr != nil {
			return nil, eabErr
		}
		return client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
			TermsOfServiceAgreed: true,
			Kid:                  kid,
			HmacEncoded:          hmac,
		})
	case CAActalis:
		kid, _ := s.settings.Get(ctx, settings.KeyActalisEABKid)
		hmac, _ := s.settings.Get(ctx, settings.KeyActalisEABHmac)
		kid, hmac = strings.TrimSpace(kid), strings.TrimSpace(hmac)
		if kid == "" || hmac == "" {
			return nil, fmt.Errorf("请先在设置中配置 Actalis EAB Kid 和 Hmac（actalis.com 客户区 → Manage with ACME → ACME Credentials 获取）")
		}
		return client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
			TermsOfServiceAgreed: true,
			Kid:                  kid,
			HmacEncoded:          hmac,
		})
	case CACustom:
		kid, _ := s.settings.Get(ctx, settings.KeyCustomACMEEABKid)
		hmac, _ := s.settings.Get(ctx, settings.KeyCustomACMEEABHmac)
		kid, hmac = strings.TrimSpace(kid), strings.TrimSpace(hmac)
		if kid == "" && hmac == "" {
			return client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
		}
		if kid == "" || hmac == "" {
			return nil, fmt.Errorf("自定义 ACME 的 EAB Kid 和 Hmac 需成对配置，或同时留空")
		}
		return client.Registration.RegisterWithExternalAccountBinding(registration.RegisterEABOptions{
			TermsOfServiceAgreed: true,
			Kid:                  kid,
			HmacEncoded:          hmac,
		})
	default:
		return client.Registration.Register(registration.RegisterOptions{TermsOfServiceAgreed: true})
	}
}

func (s *Service) obtain(ctx context.Context, job *Job, ca, email, provider string, cred ddns.Credentials, rootDomain string, domains []string) (certstore.Record, error) {
	logStep := func(msg string) {
		if job != nil {
			job.Info(msg)
		}
	}
	caDir, err := DirectoryURL(ca)
	if err != nil {
		return certstore.Record{}, err
	}
	if NormalizeCA(ca) == CAFreeSSL {
		customURL, _ := s.settings.Get(ctx, settings.KeyFreeSSLDirectoryURL)
		autoToken, _ := s.settings.Get(ctx, settings.KeyFreeSSLAutomationToken)
		caDir = resolveFreeSSLDirectoryURL(customURL, autoToken)
	}
	if NormalizeCA(ca) == CACustom {
		customURL, _ := s.settings.Get(ctx, settings.KeyCustomACMEDirectoryURL)
		customURL = strings.Trim(strings.TrimSpace(customURL), "`")
		if customURL == "" {
			return certstore.Record{}, fmt.Errorf("请先在设置中配置自定义 ACME Directory URL")
		}
		if !strings.HasPrefix(customURL, "https://") && !strings.HasPrefix(customURL, "http://") {
			return certstore.Record{}, fmt.Errorf("自定义 ACME Directory URL 需以 https:// 开头")
		}
		caDir = customURL
	}
	logStep(fmt.Sprintf("连接 ACME 服务器 (%s)", CALabel(ca)))
	user, err := newUser(email)
	if err != nil {
		return certstore.Record{}, err
	}
	config := lego.NewConfig(user)
	config.CADirURL = caDir
	config.Certificate.KeyType = certcrypto.EC256

	client, err := lego.NewClient(config)
	if err != nil {
		return certstore.Record{}, err
	}

	dnsProvider, err := newDNS01Provider(provider, cred)
	if err != nil {
		return certstore.Record{}, fmt.Errorf("初始化 DNS Provider 失败：%w", err)
	}
	dnsProvider = wrapDNSProvider(dnsProvider, job)
	dnsOpts := s.loadDNS01Options(ctx)
	logStep(fmt.Sprintf("DNS 传播等待: %s；权威 DNS 检查: %t；跳过传播检查: %t；递归解析器: %s", dnsOpts.PropagationTimeout,!dnsOpts.DisableAuthNS,dnsOpts.SkipPropagation,strings.Join(dnsOpts.RecursiveNS,", ")))
	dnsProvider = wrapDNSProviderTimeout(dnsProvider, dnsOpts.PropagationTimeout)
	challengeOpts := applyDNS01Options(dnsOpts)
	if err := client.Challenge.SetDNS01Provider(dnsProvider, challengeOpts...); err != nil {
		return certstore.Record{}, err
	}

	logStep("检查 ACME 账户…")
	reg, err := s.registerACMEAccount(ctx, client, ca, logStep)
	if err != nil {
		return certstore.Record{}, fmt.Errorf("ACME 注册失败：%w", err)
	}
	user.registration = reg

	logStep("开始 DNS-01 验证并申请证书（可能需要 1～3 分钟）…")
	request := legocert.ObtainRequest{
		Domains: domains,
		Bundle:  true,
	}
	cert, err := client.Certificate.Obtain(request)
	if err != nil {
		return certstore.Record{}, fmt.Errorf("证书申请失败：%w", err)
	}

	unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
	certPath, keyPath, finishFiles, err := stageCertFiles(s.cfg.CertsDir(), domains, cert.Certificate, cert.PrivateKey)
	if err != nil {
		return certstore.Record{}, err
	}
	defer finishFiles(false)
	logStep(fmt.Sprintf("证书已保存: %s", certPath))
	logStep(fmt.Sprintf("私钥已保存: %s", keyPath))

	expiresAt, err := parseCertExpiry(cert.Certificate)
	if err != nil {
		return certstore.Record{}, err
	}
	logStep(fmt.Sprintf("到期时间: %s", expiresAt.Local().Format("2006-01-02 15:04:ss")))
	rec, err := s.store.Upsert(ctx, rootDomain, HasWildcardDomain(domains), EncodeCertDomains(domains), ca, certPath, keyPath, expiresAt, "ok", "")
	if err != nil {
		return certstore.Record{}, err
	}
	if err := finishFiles(true); err != nil { return certstore.Record{}, err }
	s.logger.Info("certificate obtained", "domain", rootDomain, "ca", ca, "expires_at", expiresAt.Format(time.RFC3339))
	return rec, nil
}

func (s *Service) resolveACMEEmail(ctx context.Context, email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		stored, err := s.settings.Get(ctx, settings.KeyACMEEmail)
		if err != nil || strings.TrimSpace(stored) == "" {
			return "", fmt.Errorf("请先填写 ACME 邮箱，用于注册 ACME 账户（首次申请必填）")
		}
		email = strings.TrimSpace(stored)
	}
	if err := validateACMEEmail(email); err != nil {
		return "", err
	}
	if err := s.settings.Set(ctx, settings.KeyACMEEmail, email); err != nil {
		s.logger.Warn("save acme email failed", "error", err.Error())
	}
	return email, nil
}

func validateACMEEmail(email string) error {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return fmt.Errorf("ACME 邮箱格式不正确，请填写类似 admin@example.com 的地址")
	}
	return nil
}

func (s *Service) resolveDNSZone(ctx context.Context, domains []string) (string, error) {
	for _, domain := range domains {
		cfg, err := s.ddnsSvc.ConfigForAnyDomain(ctx, domain)
		if err == nil {
			return cfg.RootDomain, nil
		}
	}
	return "", fmt.Errorf("请先在 DDNS 页面配置对应域名的 DNS 凭证")
}

func (s *Service) dnsCredentialsForDomain(ctx context.Context, rootDomain string) (string, ddns.Credentials, error) {
	provider, cred, err := s.ddnsSvc.CredentialsForDomain(ctx, rootDomain)
	if err != nil {
		return "", ddns.Credentials{}, fmt.Errorf("请先在 DDNS 页面为 %s 配置 DNS 凭证", rootDomain)
	}
	if err := validateDNSCredentials(provider, cred); err != nil {
		return "", ddns.Credentials{}, err
	}
	return provider, cred, nil
}

func removeCertFiles(certsDir string, record certstore.Record) error {
	var firstErr error
	for _, name := range certstore.RecordStorageNames(record) {
		dir := filepath.Join(certsDir, name)
		if err := os.RemoveAll(dir); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func parseCertExpiry(pemBytes []byte) (time.Time, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return time.Time{}, fmt.Errorf("invalid pem")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, err
	}
	return cert.NotAfter, nil
}

type acmeUser struct {
	email        string
	registration *registration.Resource
	key          crypto.PrivateKey
}

func (u *acmeUser) GetEmail() string                        { return u.email }
func (u *acmeUser) GetRegistration() *registration.Resource { return u.registration }
func (u *acmeUser) GetPrivateKey() crypto.PrivateKey        { return u.key }

func newUser(email string) (*acmeUser, error) {
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &acmeUser{email: email, key: privateKey}, nil
}
