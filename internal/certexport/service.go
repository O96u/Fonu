package certexport

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	certstore "github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
)

type Service struct {
	deploymentMu sync.Mutex
	cfg    config.Config
	certs  *certstore.Store
	logger *slog.Logger
}

func New(cfg config.Config, certs *certstore.Store, logger *slog.Logger) *Service {
	return &Service{
		cfg:    cfg,
		certs:  certs,
		logger: logger.With("module", "CERT_EXPORT"),
	}
}


// Startup is handled by the persisted renewal/delivery scheduler. Legacy
// records without a pending generation require an explicit deployment or renewal.
func (s *Service) SyncAllEnabled(ctx context.Context) {}

func (s *Service) SyncRecord(ctx context.Context, domain string) error {
	rec, err := s.certs.GetByDomain(ctx, domain)
	if err != nil {
		return err
	}
	return s.syncRecord(ctx, rec, false)
}

func (s *Service) SyncFromRecord(ctx context.Context, rec certstore.Record) {
	if err := s.syncRecord(ctx, rec, false); err != nil {
		s.logger.Warn("cert export sync failed", "domain", rec.Domain, "error", err.Error())
	}
}

func (s *Service) RemoveFromRecord(ctx context.Context, rec certstore.Record) {
	if err := s.syncRecord(ctx, rec, true); err != nil {
		s.logger.Warn("cert export remove failed", "domain", rec.Domain, "error", err.Error())
	}
}

func (s *Service) SaveExport(ctx context.Context, domain string, cfg certstore.ExportConfig) (certstore.Record, error) {
	existing, err := s.certs.GetForRenewal(ctx, domain)
 if err!=nil{return certstore.Record{},err}
 if existing.ExportCredentialError!=""{return existing,fmt.Errorf("旧 SSH 凭据无法解密，请在证书编辑中确认替换")}
 cfg=certstore.MergeExportSecrets(cfg,existing.Export)
	norm, err := s.certs.ValidateDeployment(ctx,cfg,s.cfg.CertsDir())
	if err != nil {
		return certstore.Record{}, err
	}
	if err := s.certs.SetExport(ctx, domain, norm); err != nil {
		return certstore.Record{}, err
	}
	return s.certs.GetByDomain(ctx, domain)
}

func exportSyncEnabled(cfg certstore.ExportConfig) bool {
	if cfg.SSH.Enabled {
		return true
	}
	return cfg.Enabled && len(cfg.Targets) > 0
}

// SyncRenewalChannel retries only one requested channel, never another successful hook.
func (s *Service) SyncRenewalChannel(ctx context.Context,domain,channel string)error{
 if channel!="local"&&channel!="ssh"{return fmt.Errorf("未知部署渠道")}
 rec,err:=s.certs.GetForRenewal(ctx,domain);if err!=nil{return err}
 return s.syncRecordChannel(ctx,rec,false,channel)
}
func (s *Service) syncRecord(ctx context.Context, rec certstore.Record, remove bool) error {
 return s.syncRecordChannel(ctx,rec,remove,"")
}
func (s *Service) syncRecordChannel(ctx context.Context,rec certstore.Record,remove bool,channel string)error{
 s.deploymentMu.Lock()
	defer s.deploymentMu.Unlock()
	if err:=ctx.Err();err!=nil{return err}
	if !remove {
  var latest certstore.Record;var err error
  if channel==""{latest,err=s.certs.GetByDomain(ctx,rec.Domain)}else{latest,err=s.certs.GetForRenewal(ctx,rec.Domain)}
  if err!=nil{return err};rec=latest
 }
	cfg := rec.Export
	if !exportSyncEnabled(cfg) {
		if remove || channel!="" {
			return nil
		}
		return fmt.Errorf("未启用本地映射或 SSH 上传")
	}
	names := certstore.RecordStorageNames(rec)
	display := displayName(rec)
	var firstErr error

	if (channel==""||channel=="local")&&cfg.Enabled && len(cfg.Targets) > 0 {
		var err error
  if remove{err=s.syncStorages(ctx,cfg,names,display,true)}else{err=s.syncLocalTargets(ctx,rec,names,display)}
		s.recordLocalSyncResult(ctx, rec.Domain, err)
		s.recordDeployment(ctx, rec.Domain, "local", remove, err)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	if (channel==""||channel=="ssh")&&cfg.SSH.Enabled {
  var err error
  if rec.ExportCredentialError!=""{err=fmt.Errorf("SSH 部署凭据无法解密")}else{var resolved certstore.SSHExportConfig;resolved,err=s.certs.ResolveSSH(ctx,cfg.SSH);if err==nil{if remove{err=syncSSHUpload(ctx,resolved,s.cfg.CertsDir(),names,display,true)}else{err=s.syncSSHTargets(ctx,rec,resolved,names,display)}}}
		s.recordSSHSyncResult(ctx, rec.Domain, err)
		s.recordDeployment(ctx, rec.Domain, "ssh", remove, err)
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

func (s *Service) syncStorages(ctx context.Context, cfg certstore.ExportConfig, storageNames []string, displayName string, remove bool) error {
	if len(storageNames) == 0 {
		return nil
	}
	certsDir := s.cfg.CertsDir()
	var firstErr error
	for _, storageName := range storageNames {
		srcDir := filepath.Join(certsDir, storageName)
		for _, targetRoot := range cfg.Targets {
			targetRoot = cleanAbs(targetRoot)
			dstDir := filepath.Join(targetRoot, storageName)
			if err := ValidateTargetPath(targetRoot, certsDir); err != nil { if firstErr == nil { firstErr = err }; continue }
			if err := rejectSymlinkPath(dstDir); err != nil { if firstErr == nil { firstErr = err }; continue }
			if remove {
				if err := removePEMPair(dstDir); err != nil && firstErr == nil {
					firstErr = err
				}
				continue
			}
			if err := copyPEMPair(srcDir, dstDir); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	meta := metaForStorage(certsDir, storageNames[0], displayName, remove)
	if firstErr != nil { return firstErr }
	return runOnChangeShell(ctx, cfg.OnChangeShell, meta, s.logger)
}

func displayName(rec certstore.Record) string {
	if strings.TrimSpace(rec.Name) != "" {
		return rec.Name
	}
	return rec.Domain
}

func (s *Service) recordLocalSyncResult(ctx context.Context, domain string, err error) {
	s.recordSyncResult(ctx,domain,false,err)
}
func (s *Service) recordSSHSyncResult(ctx context.Context, domain string, err error) {
	s.recordSyncResult(ctx,domain,true,err)
}
func (s *Service) recordSyncResult(ctx context.Context, domain string, remote bool, err error) {
	detail:="";if err!=nil{detail=err.Error()}
	if e:=s.certs.SetDeploymentResult(ctx,domain,remote,time.Now().UTC().Format(time.RFC3339),detail);e!=nil{
		s.logger.Warn("save deployment status failed","domain",domain,"error",e.Error())
	}
}

func (s *Service) recordDeployment(ctx context.Context, domain, channel string, remove bool, err error) {
	op := "sync"; if remove { op = "remove" }
	if e := s.certs.AddDeploymentEvent(ctx, domain, channel, op, err == nil); e != nil { s.logger.Warn("save deployment history failed", "error", e.Error()) }
}
func (s *Service) DeploymentHistory(ctx context.Context, domain string) ([]certstore.DeploymentEvent,error) { return s.certs.DeploymentHistory(ctx,domain) }
func (s *Service) TestSSH(ctx context.Context, domain string, cfg certstore.SSHExportConfig,writeTest ...bool) error {
	if domain != "" { old, err := s.certs.GetByDomain(ctx,domain); if err != nil { return err }; cfg = certstore.MergeExportSecrets(certstore.ExportConfig{SSH:cfg},old.Export).SSH }
	var err error;cfg,err=s.certs.ResolveSSH(ctx,cfg);if err!=nil{return err}
 cfg.Enabled = true
 cfg = cfg.Normalize()
	if err := cfg.Validate(); err != nil { return err }
	return testSSH(ctx,cfg,writeTest...)
}

func(s *Service) ListSSHHosts(ctx context.Context)([]certstore.SSHHost,error){return s.certs.ListSSHHosts(ctx)}
func(s *Service) SaveSSHHost(ctx context.Context,h certstore.SSHHost)(int64,error){s.deploymentMu.Lock();defer s.deploymentMu.Unlock();return s.certs.SaveSSHHost(ctx,h)}
func(s *Service) DeleteSSHHost(ctx context.Context,id int64)error{s.deploymentMu.Lock();defer s.deploymentMu.Unlock();return s.certs.DeleteSSHHost(ctx,id)}
func(s *Service) TestSSHHost(ctx context.Context,id int64)error{
 cfg,raw,err:=s.certs.SSHHostForTest(ctx,id);if err!=nil{return err}
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 client,err:=sshClientConn(ctx,cfg);if err==nil{client.Close()}
 saveCtx,cancelSave:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second);defer cancelSave()
 if saveErr:=s.certs.SaveSSHHostTest(saveCtx,id,raw,err==nil);saveErr!=nil{return saveErr};return err
}

func(s *Service) DeploymentTargets(ctx context.Context,domain string)([]certstore.DeploymentTarget,error){return s.certs.DeploymentTargets(ctx,domain)}
