package acme

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
 "crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
 "reflect"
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
 applyMu sync.Mutex
 applyClosed bool
 applyCancel context.CancelFunc
 applyDone chan struct{}
 applyJobID string
 applyCooldown map[string]time.Time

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
	}
}

func (s *Service) List(ctx context.Context) ([]certstore.Record, error) {
	rows,err:=s.store.List(ctx);if err!=nil{return nil,err}
 threshold:=s.renewThreshold(ctx)
 now:=time.Now()
 for i:=range rows{decorateRenewal(&rows[i],threshold,now)}
 return rows,nil
}

func (s *Service) Get(ctx context.Context, domain string) (certstore.Record, error) {
 rec,err:=s.store.GetForRenewal(ctx,domain);if err!=nil{return rec,err}
 decorateRenewal(&rec,s.renewThreshold(ctx),time.Now())
 return rec,nil
}

type ApplyOptions struct {
 ReplaceDomain string
	AutoRenew *bool
	DDNSConfigID   int64
	InlineDNS      InlineDNS
	SaveDNSProfile bool
	DNSProfileName string
	Export         certstore.ExportConfig
}

// CancelApply prevents new asynchronous applications and cancels the current one.
func(s *Service) CancelApply(){
 s.applyMu.Lock();defer s.applyMu.Unlock()
 s.applyClosed=true
 if s.applyCancel!=nil{s.applyCancel()}
}
func(s *Service) WaitApply(ctx context.Context)error{
 s.applyMu.Lock();done:=s.applyDone;s.applyMu.Unlock()
 if done==nil{return nil}
 select{case <-done:return nil;case <-ctx.Done():return ctx.Err()}
}
func (s *Service) StartApply(ctx context.Context, domains []string, ca, email string, opts ApplyOptions, name string) (string, error) {
 s.applyMu.Lock()
 if s.applyClosed||!s.operationMu.TryLock(){s.applyMu.Unlock();return "",fmt.Errorf("已有证书操作正在执行或应用正在停止")}
 jobCtx,cancel:=context.WithTimeout(context.Background(),30*time.Minute)
 done:=make(chan struct{})
 s.applyCancel,s.applyDone=cancel,done
 s.applyMu.Unlock()
 finish:=func(){cancel();s.applyMu.Lock();s.applyCancel=nil;s.applyDone=nil;s.applyJobID="";close(done);s.operationMu.Unlock();s.applyMu.Unlock()}
 launched:=false
 defer func(){if !launched{finish()}}()
 // Request cancellation applies to preparation only; the accepted job survives navigation.
 stopRequest:=context.AfterFunc(ctx,cancel)
 defer stopRequest()
 ctx=jobCtx
	if opts.AutoRenew != nil && *opts.AutoRenew && opts.InlineDNS.HasValues() && opts.DDNSConfigID <= 0 && !opts.SaveDNSProfile { return "", fmt.Errorf("自动续签需要保存 DNS 凭证，请勾选保存 DNS 凭证") }
	domains, ca, email, primary, dnsZone, provider, cred, err := s.prepareApply(ctx, domains, ca, email, &opts)
	if err != nil {
		return "", err
	}
 if opts.ReplaceDomain!="" {
  if primary!=opts.ReplaceDomain{return "",fmt.Errorf("重新申请必须保留原主域名；其他域名可调整")}
  old,e:=s.store.GetForRenewal(ctx,primary);if e!=nil{return "",e}
  if old.ACMECA=="imported"||old.CertPath==""||old.Renewal.Pending(){return "",fmt.Errorf("请选择已签发且部署完成的 ACME 证书")}
  if old.Renewal.RateLimitedUntil!=nil&&old.Renewal.RateLimitedUntil.After(time.Now()){return "",fmt.Errorf("CA 限流，请在 %s 后重试",old.Renewal.RateLimitedUntil.Local().Format("2006-01-02 15:04"))}
  if old.ExportCredentialError!=""{return "",fmt.Errorf("请先修复证书部署凭据")}
  if err=s.store.CheckStorageConflict(ctx,primary,domains,true);err!=nil{return "",err}
  // Keep existing deployment credentials and targets; edit these independently.
  opts.Export=old.Export
  // Do not remove storage names still potentially referenced by existing services.
  oldDomains:=old.Domains
  if len(oldDomains)==0{oldDomains=LegacyCertDomains(old.Domain,old.Wildcard)}
  for _,n:=range oldDomains{if !storageNameInList(n,domains){return "",fmt.Errorf("为保护现有反代与部署，重新申请暂不允许移除原有域名；可新增域名或更换 CA")}}
 }else{
  if err=s.store.CheckApplyConflict(ctx,primary,domains);err!=nil{return "",err}
  opts.Export,err=s.store.ValidateDeployment(ctx,opts.Export,s.cfg.CertsDir());if err!=nil{return "",err}
 }
 s.applyMu.Lock();until:=s.applyCooldown[ca];s.applyMu.Unlock()
 if until.After(time.Now()){return "",fmt.Errorf("CA 限流，请在 %s 后重试",until.Local().Format("2006-01-02 15:04"))}
	if opts.DDNSConfigID <= 0 && !opts.InlineDNS.HasValues() {
		if cfg, _, _, err := s.ddnsSvc.CredentialsForCertDomains(ctx, domains); err == nil { opts.DDNSConfigID = cfg.ID }
	}
 if err:=jobCtx.Err();err!=nil{return "",err}
 if !stopRequest(){return "",context.Canceled}
 job:=s.jobs.Create()
 if job==nil{return "",fmt.Errorf("证书任务记录已满，请稍后重试")}
 s.applyMu.Lock();s.applyJobID=job.ID();s.applyMu.Unlock()
 launched=true
 go func(){defer finish();s.runApplyJob(jobCtx,job,dnsZone,domains,ca,email,primary,provider,cred,name,opts.Export,opts.AutoRenew,opts.DDNSConfigID,opts.ReplaceDomain!="")}()
 return job.ID(),nil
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


func (s *Service) runApplyJob(ctx context.Context, job *Job, dnsZone string, domains []string, ca, email, primary, provider string, cred ddns.Credentials, name string, export certstore.ExportConfig, autoRenew *bool, dnsConfigID int64, replacing ...bool) {
 if ctx.Err()!=nil{job.Finish(JobDonePayload{OK:false,Error:applyContextMessage(ctx.Err()),Domain:primary});return}
	job.Info("开始申请证书…")
	job.Info(fmt.Sprintf("主域名: %s", primary))
	job.Info(fmt.Sprintf("覆盖域名: %s", formatApplyDomains(domains)))
	job.Info(fmt.Sprintf("DNS 凭证: %s (%s)", dnsZone, provider))

 replaceExisting:=len(replacing)>0&&replacing[0]
 var rec certstore.Record
 var err error
 for attempt:=0;attempt<3;attempt++{
  if attempt>0{delay:=30*time.Second;if attempt==2{delay=120*time.Second};job.Info(fmt.Sprintf("网络异常，%s 后进行第 %d 次重试",delay,attempt));timer:=time.NewTimer(delay);select{case <-ctx.Done():timer.Stop();err=ctx.Err();case <-timer.C:};if ctx.Err()!=nil{break}}
  rec,err=s.obtain(ctx,job,ca,email,provider,cred,primary,domains,replaceExisting,export)
  if err==nil{break}
  var limited *caRetryError
  if errors.As(err,&limited)||isRateLimited(err){
   until:=time.Now().Add(6*time.Hour);if limited!=nil{until=limited.until}
   s.applyMu.Lock();if s.applyCooldown==nil{s.applyCooldown=map[string]time.Time{}};s.applyCooldown[ca]=until;s.applyMu.Unlock()
   err=fmt.Errorf("CA 限流，请在 %s 后重试：%w",until.Local().Format("2006-01-02 15:04"),err);job.Warn(err.Error());break
  }
  if ctx.Err()!=nil||!retryableApplyError(err){break}
 }
	if err != nil {
  if ctx.Err()!=nil{job.Finish(JobDonePayload{OK:false,Error:applyContextMessage(ctx.Err()),Domain:primary});return}
  if !replaceExisting{s.markCertError(ctx,primary,domains,ca,err);s.setCertName(ctx,primary,name)}
		job.Error(err.Error())
		job.Finish(JobDonePayload{OK: false, Error: err.Error(), Domain: primary})
		return
	}
	metaCtx,metaCancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer metaCancel()
	s.setCertName(metaCtx, primary, name)
	if autoRenew != nil {
		if err := s.store.SetAutoRenew(metaCtx, primary, *autoRenew); err != nil {
			job.Error("证书已签发，但保存自动续签策略失败：" + err.Error())
			job.Finish(JobDonePayload{OK: false, Error: "证书已签发，但自动续签策略保存失败", Domain: primary})
			return
		}
	}
	if dnsConfigID > 0 || replaceExisting { if err := s.store.SetDNSConfig(metaCtx, primary, dnsConfigID); err != nil { job.Warn("保存 DNS 凭证关联失败：" + err.Error()) } }
 	if err := s.settings.Set(metaCtx, settings.KeyACMECA, ca); err != nil {
		job.Warn("保存 ACME 颁发机构设置失败: " + err.Error())
	}
	if updated,err:=s.store.GetForRenewal(ctx,primary);err==nil{rec=updated}
 rec,err=s.finishRenewal(ctx,rec,s.renewActions())
 if err!=nil{job.Warn("证书已签发，网关或部署尚未完成，将自动重试");job.Finish(jobDoneFromRecord(rec,err));return}
 job.Info("证书申请及部署完成")
 job.Finish(jobDoneFromRecord(rec,nil))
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

 norm,err:=s.store.ValidateDeployment(ctx,export,s.cfg.CertsDir());if err!=nil{return certstore.Record{},err}
 if err=s.store.CheckStorageConflict(ctx,info.Primary,info.Domains,false);err!=nil{return certstore.Record{},err}
 if err:=ctx.Err();err!=nil{return certstore.Record{},err}
	unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
 if err:=ctx.Err();err!=nil{return certstore.Record{},err}
	certPath, keyPath, finishFiles, err := stageCertFiles(s.cfg.CertsDir(), info.Domains, certBytes, keyBytes)
	if err != nil {
		return certstore.Record{}, err
	}
	defer finishFiles(false)

 record,err:=s.store.ImportNew(ctx,info,certPath,keyPath,norm);if err!=nil{return certstore.Record{},err}
 if err:=finishFiles(true);err!=nil{return record,err}
 unlockPublication()
 rec,deliveryErr:=s.finishRenewal(ctx,record,s.renewActions())
 if deliveryErr!=nil{s.logger.Warn("imported certificate delivery incomplete","domain",info.Primary)}
 decorateRenewal(&rec,s.renewThreshold(ctx),time.Now())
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
	// External deployments are intentionally retained on deletion.
	if err := s.proxySvc.ReloadAll(ctx); err != nil {
		s.logger.Warn("gateway publication after cert delete failed", "error", err.Error())
	}
	s.logger.Info("certificate deleted", "domain", domain)
	return nil
}

func (s *Service) Renew(ctx context.Context,domain,ca string)(certstore.Record,error){
 if !s.operationMu.TryLock(){return certstore.Record{},fmt.Errorf("已有证书操作正在执行，请稍后重试")}
 defer s.operationMu.Unlock()
 domain=strings.ToLower(strings.TrimSpace(strings.TrimPrefix(domain,"*.")))
 if domain==""{return certstore.Record{},fmt.Errorf("请选择要续签的证书域名")}
 rec,err:=s.store.GetForRenewal(ctx,domain);if err!=nil{return rec,err}
 if rec.ACMECA=="imported"&&!rec.Renewal.Pending(){return rec,fmt.Errorf("手动导入的证书无法自动续签，请重新导入")}
 runCtx,cancel:=context.WithTimeout(ctx,30*time.Minute);defer cancel()
 out,err:=s.renewLocked(runCtx,rec,ca,s.renewActions())
 decorateRenewal(&out,s.renewThreshold(ctx),time.Now())
 return out,err
}

func (s *Service) issueRenewal(ctx context.Context,existing certstore.Record,ca string)(certstore.Record,error){
 fail:=func(stage,msg string,err error)(certstore.Record,error){return existing,&renewalFailure{stage:stage,message:msg,cause:err}}
 if ca==""{ca=existing.ACMECA}
 ca,err:=s.resolveCA(ctx,ca);if err!=nil{return fail("configuration","颁发机构配置无效，请检查 ACME 设置",err)}
 email,err:=s.resolveACMEEmail(ctx,"");if err!=nil{return fail("configuration","ACME 邮箱不可用，请检查证书设置",err)}
 domains:=existing.Domains
 if len(domains)==0{domains=LegacyCertDomains(existing.Domain,existing.Wildcard)}
 if err:=ValidateCADomains(ca,domains);err!=nil{return fail("configuration","域名与颁发机构配置不兼容",err)}
 var provider string
 var cred ddns.Credentials
 if existing.DNSConfigID>0{
  cfg,p,c,e:=s.ddnsSvc.CredentialsForConfigID(ctx,existing.DNSConfigID)
  if e!=nil{return fail("credentials","已关联 DNS 凭据不可用，请检查凭据及加密状态",e)}
  if e=DomainsUnderZones(domains,cfg.ManagedDNSZones());e!=nil{return fail("credentials","DNS 凭据无法管理证书域名",e)}
  provider,cred=p,c
 }else{
  _,p,c,e:=s.ddnsSvc.CredentialsForCertDomains(ctx,domains)
  if e!=nil{return fail("credentials","未找到可用的 DNS 凭据，请重新关联",e)}
  provider,cred=p,c
 }
 if err:=validateDNSCredentials(provider,cred);err!=nil{return fail("credentials","DNS 凭据配置不完整，请重新填写",err)}
 rec,err:=s.obtain(ctx,nil,ca,email,provider,cred,existing.Domain,domains,true)
 if err!=nil{return fail("issuance","ACME 签发失败，请检查 DNS 验证、CA 状态及网络",err)}
 return rec,nil
}

func (s *Service) Update(ctx context.Context, domain, name string, export certstore.ExportConfig, certPEM, keyPEM string,dnsIDs ...*int64) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	certPEM = strings.TrimSpace(certPEM)
	keyPEM = strings.TrimSpace(keyPEM)
	if certPEM == "" && keyPEM == "" {
		return s.UpdateMeta(ctx, domain, name, export,dnsIDs...)
	}

	if len(dnsIDs)>0&&dnsIDs[0]!=nil{return certstore.Record{},fmt.Errorf("导入证书不需要 DNS 凭证")}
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

	if err=s.store.CheckStorageConflict(ctx,existing.Domain,info.Domains,true);err!=nil{return certstore.Record{},err}
 norm,err:=s.store.ValidateDeployment(ctx,certstore.MergeExportSecrets(export,existing.Export),s.cfg.CertsDir());if err!=nil{return certstore.Record{},err}
 oldNames := certstore.RecordStorageNames(existing)
	unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
	certPath, keyPath, finishFiles, err := stageCertFiles(s.cfg.CertsDir(), info.Domains, certBytes, keyBytes)
	if err != nil {
		return certstore.Record{}, err
	}
	defer finishFiles(false)

 rec,err:=s.store.ImportNew(ctx,info,certPath,keyPath,norm);if err!=nil{return certstore.Record{},err}
 if err:=finishFiles(true);err!=nil{return rec,err}
 if err:=s.store.SetName(ctx,existing.Domain,name);err!=nil{return rec,err}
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
	rec,err=s.finishRenewal(ctx,rec,s.renewActions());if err!=nil{s.logger.Warn("updated certificate delivery incomplete","domain",existing.Domain)}
 decorateRenewal(&rec,s.renewThreshold(ctx),time.Now())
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

func (s *Service) UpdateMeta(ctx context.Context, domain, name string, export certstore.ExportConfig,dnsIDs ...*int64) (certstore.Record, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return certstore.Record{}, fmt.Errorf("域名不能为空")
	}
	existing, err := s.store.GetForRenewal(ctx, domain)
 if err!=nil{return certstore.Record{},err}
 var dnsID *int64
 if len(dnsIDs)>0{dnsID=dnsIDs[0]}
 if dnsID!=nil{if err:=s.validateDNSBinding(ctx,existing,*dnsID);err!=nil{return existing,err}}
 if existing.ExportCredentialError!=""{
  if !export.ReplaceUnreadableSSH{return existing,fmt.Errorf("旧 SSH 凭据无法解密，请确认替换并重新填写后保存")}
  // Acknowledged replacement must not rely on old presence markers.
  export.SSH.HasPassword=false;export.SSH.HasPrivateKey=false;export.SSH.HasPassphrase=false;export.SSH.HasProxyPassword=false
  if export.SSH.Enabled&&export.SSH.ProxyEnabled&&existing.Export.SSH.HasProxyPassword&&export.SSH.ProxyPassword==""{return existing,fmt.Errorf("请重新填写 SSH 代理密码")}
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
	norm, err := s.store.ValidateDeployment(ctx,export,s.cfg.CertsDir())
	if err != nil {
		return certstore.Record{}, err
	}
	st:=existing.Renewal
 localChanged:=existing.Export.Enabled!=norm.Enabled||!reflect.DeepEqual(existing.Export.Targets,norm.Targets)||existing.Export.OnChangeShell!=norm.OnChangeShell
 priorSSH,nextSSH:=existing.Export.SSH,norm.SSH
 priorSSH.LastError="";nextSSH.LastError="";priorSSH.LastSyncAt="";nextSSH.LastSyncAt=""
 sshChanged:=existing.ExportCredentialError!=""||!reflect.DeepEqual(priorSSH,nextSSH)
 if localChanged{norm.LastSyncAt="";norm.LastError=""}
 if sshChanged{norm.SSH.LastSyncAt="";norm.SSH.LastError=""}
 if st.Pending(){
  if existing.Export.Enabled!=norm.Enabled||!reflect.DeepEqual(existing.Export.Targets,norm.Targets)||existing.Export.OnChangeShell!=norm.OnChangeShell{st.Local="pending";st.LocalError=""}
  oldSSH,newSSH:=existing.Export.SSH,norm.SSH
  oldSSH.LastError="";newSSH.LastError="";oldSSH.LastSyncAt="";newSSH.LastSyncAt=""
  if existing.ExportCredentialError!=""||!reflect.DeepEqual(oldSSH,newSSH){st.SSH="pending";st.SSHError=""}
  st.NextAttemptAt=nil
  if err:=s.store.UpdateMetaWithDNS(ctx,domain,name,norm,dnsID,st);err!=nil{return existing,err}
  return s.Get(ctx,domain)
 }
 if dnsID!=nil&&*dnsID!=existing.DNSConfigID{st.LastCheckedAt=nil;st.NextAttemptAt=st.RateLimitedUntil;if err:=s.store.UpdateMetaWithDNS(ctx,domain,name,norm,dnsID,st);err!=nil{return existing,err}}else if err:=s.store.UpdateMeta(ctx,domain,name,norm);err!=nil{return existing,err}
 return s.Get(ctx,domain)
}

func (s *Service) validateDNSBinding(ctx context.Context,rec certstore.Record,id int64)error{
	if rec.ACMECA == "imported" { return fmt.Errorf("导入证书不需要 DNS 凭证") }
	if id < 0 { return fmt.Errorf("无效的 DNS 凭证") }
	if id > 0 {
		cfg, provider, cred, e := s.ddnsSvc.CredentialsForConfigID(ctx, id)
		if e != nil { return e }
		if e = DomainsUnderZones(rec.Domains, cfg.ManagedDNSZones()); e != nil { return e }
		if e = validateDNSCredentials(provider, cred); e != nil { return e }
	}
	return nil
}

func (s *Service) SetDNSConfig(ctx context.Context, domain string, id int64) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	rec, err := s.store.GetForRenewal(ctx, domain)
	if err != nil { return rec, err }
	if err=s.validateDNSBinding(ctx,rec,id);err!=nil{return rec,err}
	if err = s.store.SetDNSConfig(ctx, domain, id); err != nil { return rec, err }
 if !rec.Renewal.Pending(){
  rec.Renewal.LastCheckedAt=nil;rec.Renewal.NextAttemptAt=rec.Renewal.RateLimitedUntil
  if err=s.store.SaveRenewal(ctx,domain,rec.Renewal,nil);err!=nil{return rec,err}
 }
 return s.Get(ctx, domain)
}

func (s *Service) SetAutoRenew(ctx context.Context, domain string, enabled bool) (certstore.Record, error) {
	if !s.operationMu.TryLock() { return certstore.Record{}, fmt.Errorf("已有证书操作正在执行，请稍后重试") }
	defer s.operationMu.Unlock()
	rec, err := s.store.GetForRenewal(ctx, domain)
	if err != nil { return rec, err }
	if rec.ACMECA == "imported" { return rec, fmt.Errorf("手动导入证书不支持自动续签") }
 if enabled&&!rec.AutoRenew&&!rec.Renewal.Pending(){
  rec.Renewal.LastCheckedAt=nil;rec.Renewal.NextAttemptAt=rec.Renewal.RateLimitedUntil
  err=s.store.SetAutoRenew(ctx,domain,enabled,rec.Renewal)
 }else{err=s.store.SetAutoRenew(ctx,domain,enabled)}
 if err!=nil{return rec,err}
 return s.Get(ctx, domain)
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

func (s *Service) obtain(ctx context.Context, job *Job, ca, email, provider string, cred ddns.Credentials, rootDomain string, domains []string, renewal bool,exports ...certstore.ExportConfig) (_ certstore.Record, obtainErr error) {
 var rateLimitUntil time.Time
 var rateMu sync.Mutex
 defer func(){
  rateMu.Lock();defer rateMu.Unlock()
  if obtainErr!=nil&&!rateLimitUntil.IsZero(){obtainErr=&caRetryError{until:rateLimitUntil,cause:obtainErr}}
 }()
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
 // Lego uses a context-free Obtain API; bind its HTTP transport to the job.
 if config.HTTPClient!=nil{
  clientCopy:=*config.HTTPClient
  base:=clientCopy.Transport
  if base==nil{base=http.DefaultTransport}
  clientCopy.Transport=jobTransport{ctx:ctx,base:base,onRateLimit:func(until time.Time){rateMu.Lock();defer rateMu.Unlock();if until.After(rateLimitUntil){rateLimitUntil=until}}}
  config.HTTPClient=&clientCopy
 }

	client, err := lego.NewClient(config)
	if err != nil {
		return certstore.Record{}, err
	}

	dnsProvider, err := newDNS01Provider(provider, cred, ctx)
	if err != nil {
		return certstore.Record{}, fmt.Errorf("初始化 DNS Provider 失败：%w", err)
	}
	dnsProvider = wrapDNSProvider(dnsProvider, job)
	dnsOpts := s.loadDNS01Options(ctx)
	logStep(fmt.Sprintf("DNS 传播等待: %s；权威 DNS 检查: %t；跳过传播检查: %t；递归解析器: %s", dnsOpts.PropagationTimeout,!dnsOpts.DisableAuthNS,dnsOpts.SkipPropagation,strings.Join(dnsOpts.RecursiveNS,", ")))
	dnsProvider = wrapDNSProviderTimeout(dnsProvider, dnsOpts.PropagationTimeout)
	challengeOpts := applyDNS01Options(dnsOpts, ctx)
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

 expiresAt,err:=validateIssuedCertificate(cert.Certificate,cert.PrivateKey,domains,time.Now())
 if err!=nil{return certstore.Record{},err}
 if err:=ctx.Err();err!=nil{return certstore.Record{},err}
 unlockPublication:=s.proxySvc.LockCertificateMutation()
	defer unlockPublication()
 if err:=ctx.Err();err!=nil{return certstore.Record{},err}
	certPath, keyPath, finishFiles, err := stageCertFiles(s.cfg.CertsDir(), domains, cert.Certificate, cert.PrivateKey)
	if err != nil {
		return certstore.Record{}, err
	}
	defer finishFiles(false)
	logStep(fmt.Sprintf("证书已保存: %s", certPath))
	logStep(fmt.Sprintf("私钥已保存: %s", keyPath))

	logStep(fmt.Sprintf("到期时间: %s", expiresAt.Local().Format("2006-01-02 15:04:05")))
	var rec certstore.Record
 if renewal{rec,err=s.store.UpsertRenewed(ctx,rootDomain,HasWildcardDomain(domains),EncodeCertDomains(domains),ca,certPath,keyPath,expiresAt)}else if len(exports)>0{rec,err=s.store.UpsertIssued(ctx,rootDomain,HasWildcardDomain(domains),EncodeCertDomains(domains),ca,certPath,keyPath,expiresAt,exports[0])}else{rec,err=s.store.Upsert(ctx,rootDomain,HasWildcardDomain(domains),EncodeCertDomains(domains),ca,certPath,keyPath,expiresAt,"ok","")}
	if err != nil {
		return certstore.Record{}, err
	}
	if err := finishFiles(true); err != nil { return certstore.Record{}, err }
	s.logger.Info("certificate obtained", "domain", rootDomain, "ca", ca, "expires_at", expiresAt.Format(time.RFC3339))
	return rec, nil
}

func applyContextMessage(err error) string {
 if errors.Is(err,context.DeadlineExceeded){return "证书申请超时，请检查 DNS 验证、CA 及网络后重试"}
 if errors.Is(err,context.Canceled){return "证书申请已取消"}
 return err.Error()
}

// Only retry explicitly transient transport errors, never validation or CA errors.
func retryableApplyError(err error) bool {
 var n net.Error
 return !errors.Is(err,context.Canceled)&&errors.As(err,&n)&&n.Timeout()
}

func (s *Service) ApplyJobStatus(id string) (JobSnapshot,bool) {
 j:=s.jobs.Get(id);if j==nil{return JobSnapshot{},false};return j.Snapshot(),true
}

func (s *Service) CancelApplyJob(id string) bool {
 s.applyMu.Lock();defer s.applyMu.Unlock()
 if id==""||s.applyJobID!=id||s.applyCancel==nil{return false}
 s.applyCancel();return true
}

func (s *Service) ActiveApplyJob() string {
 s.applyMu.Lock();defer s.applyMu.Unlock();return s.applyJobID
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

func validateIssuedCertificate(certPEM,keyPEM []byte,domains []string,now time.Time)(time.Time,error){
 pair,err:=tls.X509KeyPair(certPEM,keyPEM);if err!=nil||len(pair.Certificate)==0{return time.Time{},fmt.Errorf("签发证书与私钥不匹配")}
 leaf,err:=x509.ParseCertificate(pair.Certificate[0]);if err!=nil{return time.Time{},fmt.Errorf("签发证书解析失败")}
 if now.Before(leaf.NotBefore)||!now.Before(leaf.NotAfter){return time.Time{},fmt.Errorf("签发证书不在有效期内")}
 for _,domain:=range domains{
  found:=false;for _,san:=range leaf.DNSNames{if strings.EqualFold(san,domain){found=true;break}}
  if !found{return time.Time{},fmt.Errorf("签发证书缺少请求的域名")}
 }
 return parseCertExpiry(certPEM)
}

func(s *Service) PreviewImport(ctx context.Context,certPEM,keyPEM,certFile,keyFile string)(certstore.ImportInfo,error){
 c,err:=certstore.ResolvePEMSource(certPEM,certFile);if err!=nil{return certstore.ImportInfo{},err}
 k,err:=certstore.ResolvePEMSource(keyPEM,keyFile);if err!=nil{return certstore.ImportInfo{},err}
 info,err:=certstore.InspectImport(c,k);if err!=nil{return info,err}
 return info,s.store.CheckStorageConflict(ctx,info.Primary,info.Domains,false)
}

func(s *Service) Deploy(ctx context.Context,domain string)(certstore.Record,error){
 if !s.operationMu.TryLock(){return certstore.Record{},fmt.Errorf("已有证书操作正在执行，请稍后重试")};defer s.operationMu.Unlock()
 rec,err:=s.store.GetForRenewal(ctx,domain);if err!=nil{return rec,err}
 if rec.Renewal.Pending(){return s.finishRenewal(ctx,rec,s.renewActions())}
 if s.certExport==nil{return rec,fmt.Errorf("证书部署服务未初始化")}
 if !rec.Export.Enabled&&!rec.Export.SSH.Enabled{return rec,fmt.Errorf("未启用本地或 SSH 部署")}
 if err=s.store.ResetDeploymentTargets(ctx,domain);err!=nil{return rec,err}
 st:=rec.Renewal;st.Origin="deploy";st.CompletedAt=nil;st.Gateway="skipped";st.Local="pending";st.SSH="pending";st.NextAttemptAt=nil;st.Failures=0
 if err=s.store.SaveRenewal(ctx,domain,st,nil);err!=nil{return rec,err}
 rec.Renewal=st;return s.finishRenewal(ctx,rec,s.renewActions())
}

func(s *Service) SaveSSHHost(ctx context.Context,h certstore.SSHHost)(int64,error){
 if !s.operationMu.TryLock(){return 0,fmt.Errorf("已有证书操作正在执行，请稍后重试")};defer s.operationMu.Unlock()
 return s.certExport.SaveSSHHost(ctx,h)
}
func(s *Service) DeleteSSHHost(ctx context.Context,id int64)error{
 if !s.operationMu.TryLock(){return fmt.Errorf("已有证书操作正在执行，请稍后重试")};defer s.operationMu.Unlock()
 return s.certExport.DeleteSSHHost(ctx,id)
}
