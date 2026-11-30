package service

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
 "github.com/fonu/fonu/internal/certresolve"
 "github.com/fonu/fonu/internal/nativegateway"
 "github.com/fonu/fonu/internal/iplocate"
 "github.com/fonu/fonu/internal/waflog"
	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/settings"
	"github.com/fonu/fonu/internal/validate"
)

type ProxyService struct {
	applyMu sync.Mutex
	db        *sql.DB
	cfg       config.Config
	store     *proxy.Store
	certStore *certificate.Store
	settings  *settings.Store

 live *nativegateway.ListenerManager
 nativeAccess *nativegateway.AccessLog
 nativeBytes nativegateway.ByteObserver
 nativeEvents *waflog.Store
 geo *iplocate.Service
	notify    *notify.Service
}

func(s *ProxyService) SetRegionLookup(geo *iplocate.Service){s.geo=geo;if geo!=nil{geo.SetPolicyPublisher(s.publishGeoSource)}}

func NewProxyService(cfg config.Config, db *sql.DB, store *proxy.Store, certStore *certificate.Store, settingsStore *settings.Store) *ProxyService {
	return &ProxyService{db: db, cfg: cfg, store: store, certStore: certStore, settings: settingsStore}
}

func (s *ProxyService) SetNotify(notifySvc *notify.Service) {
	s.notify = notifySvc
}

func (s *ProxyService) ListEntries(ctx context.Context) ([]proxy.Entry, error) {
	return s.store.ListEntries(ctx)
}

func (s *ProxyService) ReorderEntries(ctx context.Context, ids []int64) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return s.store.ReorderEntries(ctx, ids)
}

func (s *ProxyService) CreateEntry(ctx context.Context, in proxy.EntryCreateInput) (proxy.Entry, error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil { return proxy.Entry{}, err }
	defer tx.Rollback()
	entry, err := proxy.NewStoreWithTx(tx).CreateEntry(ctx, in)
	if err != nil { return proxy.Entry{}, err }
	if err := tx.Commit(); err != nil { return proxy.Entry{}, err }
	return entry, nil
}

func (s *ProxyService) UpdateEntry(ctx context.Context, id int64, in proxy.EntryUpdateInput) (proxy.Entry, error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return mutateProxy(ctx, s, func(store *proxy.Store) (proxy.Entry, error) {
		return store.UpdateEntry(ctx, id, in)
	})
}

func (s *ProxyService) DeleteEntry(ctx context.Context, id int64) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
 _,err:=mutateProxy(ctx,s,func(store *proxy.Store)(struct{},error){
  return struct{}{},store.DeleteEntry(ctx,id)
 })
 return err
}

func (s *ProxyService) CloneEntry(ctx context.Context, sourceID int64, in proxy.EntryCloneInput) (proxy.Entry, int, error) {
 s.applyMu.Lock()
 defer s.applyMu.Unlock()
 count:=0
 entry,err:=mutateProxy(ctx,s,func(store *proxy.Store)(proxy.Entry,error){
  entry,ids,err:=store.CloneEntry(ctx,sourceID,in)
  if err!=nil{return proxy.Entry{},err}
  count=len(ids)
  for oldID:=range ids{
   old,err:=store.Get(ctx,oldID);if err!=nil{return proxy.Entry{},err}
   if old.LegacyConfigMode=="custom"{return proxy.Entry{},fmt.Errorf("历史手动规则需先转换，不能复制")}
  }
  return entry,nil
 })
 if err!=nil{return proxy.Entry{},0,err}
 return entry,count,nil
}

func (s *ProxyService) List(ctx context.Context) ([]proxy.Rule, error) {
	return s.store.List(ctx)
}

func (s *ProxyService) Get(ctx context.Context, id int64) (proxy.Rule, error) {
	return s.store.Get(ctx, id)
}

func (s *ProxyService) Create(ctx context.Context, in proxy.CreateInput) (proxy.Rule, error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return mutateProxy(ctx, s, func(store *proxy.Store) (proxy.Rule, error) {
		return store.Create(ctx, in)
	})
}

func (s *ProxyService) Update(ctx context.Context, id int64, in proxy.UpdateInput) (proxy.Rule, error) {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return mutateProxy(ctx, s, func(store *proxy.Store) (proxy.Rule, error) {
		return store.Update(ctx, id, in)
	})
}

func (s *ProxyService) Reorder(ctx context.Context, ids []int64) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return s.store.Reorder(ctx, ids)
}

func (s *ProxyService) Delete(ctx context.Context, id int64) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	_, err := mutateProxy(ctx, s, func(store *proxy.Store) (struct{}, error) {
		return struct{}{}, store.Delete(ctx, id)
	})
	if err != nil { return err }
	return nil
}

func (s *ProxyService) ReloadAll(ctx context.Context) error {
	return s.applyGateway(ctx)
}

func (s *ProxyService) applyGateway(ctx context.Context) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.recoverPendingLocked(ctx); err != nil { return err }
	return s.applyGatewayLocked(ctx)
}

func (s *ProxyService) applyGatewayLocked(ctx context.Context) error {
	rules, err := s.store.ListEnabled(ctx)
	if err != nil {
		return err
	}
	certs, err := s.loadCertSources(ctx)
	if err != nil {
		return err
	}
	opts := s.loadGatewayOptions(ctx)
 if s.live==nil{return fmt.Errorf("原生网关未初始化")}
 mode,err:=s.nativeMode(ctx);if err!=nil{return err}
 candidate,err:=s.compileForPublication(rules,certs,opts,mode);if err!=nil{return err}
 err=s.live.Apply(candidate)
 if err!=nil&&s.notify!=nil{s.notify.Alert(ctx,notify.EventGatewayPublicationFailure,"原生网关配置发布失败",err.Error())}
 return err
}

func (s *ProxyService) ValidateRule(ctx context.Context, candidate proxy.Rule, existing []proxy.Rule) error {
	rules := make([]proxy.Rule, 0, len(existing)+1)
	replaced := false
	for _, r := range existing {
		if r.ID == candidate.ID {
			if candidate.Enabled {
				rules = append(rules, candidate)
			}
			replaced = true
			continue
		}
		if r.Enabled {
			rules = append(rules, r)
		}
	}
	if !replaced && candidate.Enabled {
		rules = append(rules, candidate)
	}
	certs, err := s.loadCertSources(ctx)
	if err != nil {
		return err
	}
 mode,err:=s.nativeMode(ctx);if err!=nil{return err}
 snapshot,err:=s.compileForPublication(rules,certs,s.loadGatewayOptions(ctx),mode)
 if snapshot!=nil{snapshot.Discard()}
 return err
}

func hostsFromRule(rule proxy.Rule) []string {
	hosts := make([]string, 0, len(rule.Hosts))
	for _, host := range rule.Hosts {
		if host.ListenPort != nil && *host.ListenPort > 0 && *host.ListenPort != rule.ListenPort {
			hosts = append(hosts, host.Hostname+":"+strconv.Itoa(*host.ListenPort))
			continue
		}
		hosts = append(hosts, host.Hostname)
	}
	return hosts
}

func (s *ProxyService) validateHTTPSInput(ctx context.Context, hosts []string, httpsEnabled bool) error {
	if !httpsEnabled || len(hosts) == 0 {
		return nil
	}
	certs, err := s.loadCertSources(ctx)
	if err != nil {
		return err
	}
	parsedHosts := make([]string, 0, len(hosts))
	for _, host := range hosts {
		hostname, _, err := validate.FrontendAddress(host)
		if err != nil {
			return err
		}
		parsedHosts = append(parsedHosts, hostname)
	}
	for _, hostname := range parsedHosts {
		if !certresolve.HasCertificateForHosts(s.cfg.CertsDir(), []string{hostname}, certs) {
			return certresolve.HTTPSCoverageError(hostname, certs)
		}
	}
	return nil
}

func (s *ProxyService) loadCertSources(ctx context.Context) ([]certresolve.CertSource, error) {
	records, err := s.certStore.List(ctx)
	if err != nil {
		return nil, err
	}
	sources := make([]certresolve.CertSource, 0, len(records))
	for _, record := range records {
		sources = append(sources, certresolve.CertSource{
			Domains:  record.Domains,
			CertPath: record.CertPath,
			KeyPath:  record.KeyPath,
		})
	}
	return sources, nil
}

 // ApplyChinaCIDR serializes CIDR publication with the regular full configuration flow.
func (s *ProxyService) ApplyChinaCIDR(ctx context.Context, body string) error {
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.recoverPendingLocked(ctx); err != nil { return err }
	rules, err := s.store.ListEnabled(ctx)
	if err != nil { return err }
	certs, err := s.loadCertSources(ctx)
	if err != nil { return err }
	final := s.cfg.ChinaCIDRPath()
	if err:=os.MkdirAll(filepath.Dir(final),0755);err!=nil{return err}
	old, err := os.ReadFile(final)
	hadOld := err == nil
	if err != nil && !os.IsNotExist(err) { return err }
	tmp, err := writeCIDRTemp(filepath.Dir(final), []byte(body))
	if err != nil { return err }
	defer os.Remove(tmp)
	opts := s.loadGatewayOptions(ctx)
	opts.ChinaCIDRPathOverride = tmp
 if s.live==nil{return fmt.Errorf("原生网关未初始化")}
 mode,err:=s.nativeMode(ctx);if err!=nil{return err}
 candidate,err:=s.compileForPublication(rules,certs,opts,mode);if err!=nil{return err}
 commit,abort,err:=s.live.Prepare(candidate);if err!=nil{return err};defer abort()
 journal,err:=s.beginProxyJournalWithCIDR(&cidrSnapshot{Exists:hadOld,Body:old})
 if err!=nil{return err}
 if err=os.Rename(tmp,final);err!=nil{return s.abortProxyJournal(journal,err)}
 if _,err=s.db.ExecContext(ctx,`INSERT INTO proxy_publication_commit(id,token) VALUES (1,?) ON CONFLICT(id) DO UPDATE SET token=excluded.token`,journal.Token);err!=nil{return s.abortProxyJournal(journal,err)}
 commit()
 _=s.clearProxyJournal()
 return nil
}

func writeCIDRTemp(dir string, body []byte) (string, error) {
	f, err := os.CreateTemp(dir, "cidr-*.txt")
	if err != nil { return "", err }
	if err = f.Chmod(0644); err == nil { _, err = f.Write(body) }
	if err==nil{err=f.Sync()}
	closeErr := f.Close()
	if err == nil { err = closeErr }
	if err != nil { os.Remove(f.Name()); return "", err }
	return f.Name(), nil
}

// SaveBatch applies the entire edit/create set in one SQLite transaction
// and one native publication. No partial success is returned.
func (s *ProxyService) SaveBatch(ctx context.Context, id int64, update *proxy.UpdateInput, creates []proxy.CreateInput)([]proxy.Rule,error){
	count:=len(creates)
	if update!=nil{count++}
	if count<1||count>100{return nil,fmt.Errorf("单次批量操作支持 1–100 条规则")}
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	return mutateProxy(ctx,s,func(store *proxy.Store)([]proxy.Rule,error){
		out:=make([]proxy.Rule,0,count)
		if update!=nil{
			r,err:=store.Update(ctx,id,*update)
			if err!=nil{return nil,err}
			out=append(out,r)
		}
		for _,in:=range creates{
			r,err:=store.Create(ctx,in)
			if err!=nil{return nil,err}
			out=append(out,r)
		}
		return out,nil
	})
}

func (s *ProxyService) ListTrafficRules(ctx context.Context)([]proxy.Rule,error){
	return s.store.ListTrafficRules(ctx)
}


// LockCertificateMutation protects the short local certificate file/record
// replacement phase from gateway publication. Do not hold it during
// ACME network operations or call ReloadAll before releasing it.
func (s *ProxyService) LockCertificateMutation() func(){
	if s==nil{return func(){}}
	s.applyMu.Lock()
	var once sync.Once
	return func(){once.Do(s.applyMu.Unlock)}
}

// CheckCertificateDeletionLocked conservatively protects enabled HTTPS rules
// and direct references in the current generated configuration.
func (s *ProxyService) CheckCertificateDeletionLocked(ctx context.Context,rec certificate.Record)error{
	if s==nil{return nil}
	rules,err:=s.store.ListEnabled(ctx)
	if err!=nil{return err}
	domains:=rec.Domains
	if len(domains)==0{domains=[]string{rec.Domain};if rec.Wildcard{domains=append(domains,"*."+rec.Domain)}}
	for _,rule:=range rules{
		if !rule.HTTPSEnabled{continue}
		for _,host:=range rule.Hostnames(){
			for _,domain:=range domains{
				hostLower,domainLower:=strings.ToLower(host),strings.ToLower(domain)
				if hostLower==domainLower||(strings.HasPrefix(domainLower,"*.")&&strings.HasSuffix(hostLower,domainLower[1:])&&!strings.Contains(strings.TrimSuffix(hostLower,domainLower[1:]),".")){
					return fmt.Errorf("证书关联已启用的 HTTPS 规则 %d（%s），请先调整或停用规则",rule.ID,host)
				}
			}
		}
	}
	return nil
}
