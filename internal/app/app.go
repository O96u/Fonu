package app

import (
	"context"
 "errors"
 "net"
 "sync"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/fonu/fonu/internal/acme"
	"github.com/fonu/fonu/internal/analytics"
	"github.com/fonu/fonu/internal/api"
	"github.com/fonu/fonu/internal/auth"
	"github.com/fonu/fonu/internal/awareness"
	"github.com/fonu/fonu/internal/backup"
	"github.com/fonu/fonu/internal/certexport"
	"github.com/fonu/fonu/internal/certificate"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/db"
	"github.com/fonu/fonu/internal/ddns"
	"github.com/fonu/fonu/internal/discovery"
	"github.com/fonu/fonu/internal/dnsherenew"
	"github.com/fonu/fonu/internal/frp"
	"github.com/fonu/fonu/internal/ingest"
	"github.com/fonu/fonu/internal/iplocate"
	"github.com/fonu/fonu/internal/logstore"
 "github.com/fonu/fonu/internal/nativegateway"
	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/scheduler"
	"github.com/fonu/fonu/internal/secret"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/settings"
	"github.com/fonu/fonu/internal/traffic"
 "github.com/fonu/fonu/internal/waflog"
)

type App struct {
	cfg        config.Config
	logger     *slog.Logger
	server     *http.Server
 proxySvc *service.ProxyService
 acmeSvc *acme.Service
	frp        *frp.Manager
	scheduler  *scheduler.Scheduler
	shutdownFn context.CancelFunc
	db         interface{ Close() error }
 ingest *ingest.Service
 traffic *traffic.Collector
 notify *notify.Service
 workersDone <-chan struct{}
 shutdownMu sync.Mutex
 closed bool
}

func New(cfg config.Config, staticFS fs.FS, migrationsDir string) (*App, error) {
	tlsConfig, err := consoleTLSConfig(cfg)
	if err != nil { return nil, err }
	appLogWriter := logstore.NewAppLogWriter(cfg.LogsDir())
	logger := slog.New(slog.NewJSONHandler(io.MultiWriter(os.Stdout, appLogWriter), &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := os.MkdirAll(cfg.DataDir, 0755); err != nil { return nil, err }
	explicitKey:=cfg.SessionSecret
	if err := backup.ApplyPending(cfg.DataDir,explicitKey); err != nil { return nil, err }
	for _, dir := range []string{cfg.GatewayDir(), cfg.LogsDir(), cfg.CertsDir(), cfg.FrpDir()} {
		if err := os.MkdirAll(dir, 0755); err != nil { return nil, err }
	}

	key, err := secret.ResolveFPKKey(cfg.DataDir, cfg.SessionSecret, os.Getenv("FONU_LEGACY_FPK_KEY_FILE"))
	if err != nil {
		return nil, fmt.Errorf("resolve encryption key: %w", err)
	}
	cfg.SessionSecret = key
	
	// An absent database is a fresh installation; upgrades retain their access behavior.
 _,statErr:=os.Stat(cfg.DBPath())
 freshDatabase:=os.IsNotExist(statErr)
	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(context.Background(), conn, migrationsDir); err != nil {
		conn.Close()
		return nil, err
	}

	if key == secret.LegacyDefaultKey || secret.HasPendingRotation(cfg.DataDir) {
		key, err = secret.RotateLegacyKey(context.Background(), conn, cfg.DataDir, key)
		if err != nil { conn.Close(); return nil, fmt.Errorf("rotate legacy encryption key: %w", err) }
		cfg.SessionSecret = key
		logger.Info("legacy encryption key rotation completed", "module", "SYSTEM")
	}
	secretBox, err := secret.NewBox(cfg.SessionSecret)
	if err != nil {
		conn.Close()
		return nil, err
	}

	settingsStore := settings.NewStore(conn)
	ctx := context.Background()
	// Persist the restrictive default before consuming the one-time installer file.
	if freshDatabase {
		if err := settingsStore.Set(ctx, settings.KeyAdminAccess, `{"lan_only":true,"allowed":[],"trusted_proxies":[]}`); err != nil {
			conn.Close()
			return nil, fmt.Errorf("initialize admin access: %w", err)
		}
	}
	authSvc := auth.New(conn)
	allowPublic, err := authSvc.ApplyInstallAdmin(ctx, cfg.DataDir+"/admin.bootstrap", logger)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("bootstrap admin: %w", err)
	}
	if freshDatabase && allowPublic {
		if err := settingsStore.Set(ctx, settings.KeyAdminAccess, `{"lan_only":false,"allowed":[],"trusted_proxies":[]}`); err != nil {
			conn.Close()
			return nil, fmt.Errorf("apply install admin access: %w", err)
		}
	}
	proxyStore := proxy.NewStore(conn)
	ddnsStore := ddns.NewStore(conn)
	certStore := certificate.NewStore(conn, secretBox)
	if err := certStore.MigrateExportSecrets(context.Background()); err != nil {
		conn.Close()
		return nil, fmt.Errorf("migrate certificate deployment credentials: %w", err)
	}

 if err:=certStore.MigrateSSHHosts(context.Background());err!=nil{conn.Close();return nil,fmt.Errorf("migrate SSH hosts: %w",err)}
	// Historical storage is accessed only by upgrade recovery.

	proxySvc := service.NewProxyService(cfg, conn, proxyStore, certStore, settingsStore)
	notifySvc := notify.New(settingsStore, secretBox, logger, conn)
	proxySvc.SetNotify(notifySvc)
	ddnsSvc := ddns.NewService(ddnsStore, settingsStore, secretBox, logger, notifySvc)
	dnsheRenewSvc := dnsherenew.NewService(settingsStore, secretBox, logger)
	certExportSvc := certexport.New(cfg, certStore, logger)
	acmeSvc := acme.NewService(cfg, certStore, ddnsSvc, settingsStore, proxySvc, certExportSvc, logger, notifySvc)
	backupSvc := backup.New(cfg.DataDir,explicitKey,cfg.SessionSecret)
	discoverySvc := discovery.New()
	frpStore := frp.NewStore(settingsStore, secretBox)
	frpMgr := frp.NewManager(cfg, frpStore, logger)
	if err := frpMgr.EnsureDirs(); err != nil {
		conn.Close()
		return nil, err
	}
	startedAt := time.Now().UTC().Format(time.RFC3339)
	legacyAccessLogPath := filepath.Join(cfg.LogsDir(), "access.log")
	ipLocateSvc := iplocate.New(cfg)
	ipLocateSvc.SetSettings(settingsStore)
 proxySvc.SetRegionLookup(ipLocateSvc)
	ingestStore := ingest.NewStore(conn)
	ingestSvc := ingest.NewService(ingestStore, legacyAccessLogPath, settingsStore, ipLocateSvc, notifySvc, proxySvc.List, logger)
	trafficCollector := traffic.NewCollector(conn, legacyAccessLogPath, notifySvc)
	trafficCollector.AttachIngest(ingestSvc)
	analyticsSvc := analytics.New(conn, settingsStore, ingestSvc)
 analyticsSvc.SetServiceRules(proxySvc.List)
	serverGeo := analytics.NewServerGeo(ddnsSvc, ipLocateSvc)
	analyticsSvc.SetServerGeo(serverGeo.Resolve)
	analyticsSvc.SetEventGeo(func(events []awareness.Event) {
		awareness.EnrichEventsGeo(events, ipLocateSvc)
	})

	wafLogs:=waflog.New(conn,settingsStore)
 native:=nativegateway.NewPreview(wafLogs)
 // v3 has one production engine; historical logs are import-only.
 if err:=proxySvc.EnableNativeDirect(wafLogs,ingestSvc.WriteAccessBatch);err!=nil{conn.Close();return nil,err}
 serverGeo.Warm()
 trafficCollector.SetNativeLive()
 proxySvc.SetNativeByteObserver(trafficCollector.ObserveNativeBytes)
 retentionRequested:=make(chan struct{},1)
 requestRetention:=func(){select{case retentionRequested<-struct{}{}:default:}}
 maintainFileLogs:=func(ctx context.Context)error{
  days,err:=settingsStore.GetInt(ctx,settings.KeyLogRetentionDays);if err!=nil{return err};if days<1||days>365{return fmt.Errorf("invalid log retention days")}
  cutoff:=time.Now().UTC().AddDate(0,0,-days)
  return errors.Join(appLogWriter.Maintain(ctx,cutoff,false),frpMgr.MaintainLogs(ctx,cutoff,false))
 }
 handler := api.NewRouter(api.Deps{
		Config:     cfg,
		Logger:     logger,
		Auth:       authSvc,
		Proxy:      proxySvc,
		DDNS:       ddnsSvc,
		ACME:       acmeSvc,
		CertExport: certExportSvc,
		Settings:   settingsStore,
		Notify:     notifySvc,
		Backup:     backupSvc,
		Discovery:  discoverySvc,
		DNSHERenew: dnsheRenewSvc,
		FRP:        frpMgr,
		Traffic:    trafficCollector,
		Analytics:  analyticsSvc,
		Ingest:     ingestSvc,
 AppLogWriter:appLogWriter,
 RetentionChanged:requestRetention,
 WAFLogs: wafLogs,
 NativeGateway: native,
		IPLocate:   ipLocateSvc,
		StaticFS:   staticFS,
		StartedAt:  startedAt,
	})
	ctx, cancel := context.WithCancel(context.Background())
 server := &http.Server{
 BaseContext:func(net.Listener)context.Context{return ctx},
		Addr:              cfg.ListenAddr,
		TLSConfig: tlsConfig,
		Handler:           api.DesktopGateway(handler),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}

	intervalMinutes, _ := settingsStore.GetInt(ctx, settings.KeyDDNSCheckInterval)
	if intervalMinutes <= 0 {
		intervalMinutes = 5
	}
 maintenanceFailed:=func(ctx context.Context,key,title string,err error){if err!=nil&&ctx.Err()!=context.Canceled{notifySvc.AlertResourceOnce(ctx,notify.EventMaintenanceFailure,title,"自动维护任务未完成，请查看系统日志。",key,"",key,6*time.Hour)}}
 firstGeoRefresh:=true
 	sched := scheduler.New(
        scheduler.Job{Name:"geo_database",Interval:24*time.Hour,Timeout:14*time.Minute,RunErr:func(ctx context.Context)(err error){
          defer func(){maintenanceFailed(ctx,"geo_database","IP 数据更新失败",err)}()
          // Ensure loads the installed databases at startup; do not race it
          // with an unnecessary download on the scheduler's first invocation.
          if firstGeoRefresh{firstGeoRefresh=false;return nil}
          result,err:=ipLocateSvc.RefreshDatabase(ctx);if err!=nil{return err}
          if result.IPv4Error!=""||result.IPv6Error!=""{return fmt.Errorf("%s %s",result.IPv4Error,result.IPv6Error)}
          return nil
        }},
 scheduler.Job{Name:"local_backup",Interval:time.Minute,Timeout:10*time.Minute,RunErr:func(ctx context.Context)(err error){
 defer func(){maintenanceFailed(ctx,"local_backup","自动备份失败",err)}()
 enabled,err:=settingsStore.GetBool(ctx,settings.KeyLocalBackupEnabled);if err!=nil||!enabled{return err}
 keep,err:=settingsStore.GetInt(ctx,settings.KeyLocalBackupKeep);if err!=nil{return err}
 return backupSvc.AutoBackup(ctx,keep)
 }},
        scheduler.Job{Name:"notification_outbox",Interval:5*time.Second,Timeout:45*time.Second,RunErr:notifySvc.DrainOutbox},
        scheduler.Job{Name:"notification_inbox_cleanup",Interval:24*time.Hour,Timeout:30*time.Second,RunErr:notifySvc.CleanupInbox},
		scheduler.Job{Name: "session_cleanup", Interval: time.Hour, Timeout: 30*time.Second, Run: authSvc.CleanupSessions},
        scheduler.Job{Name:"log_archive_retention",Interval:time.Hour,Timeout:30*time.Second,RunErr:maintainFileLogs},
        scheduler.Job{Name:"public_ip_probe",Interval:time.Duration(intervalMinutes)*time.Minute,Timeout:90*time.Second,IntervalOf:func(ctx context.Context)time.Duration{m,_:=settingsStore.GetInt(ctx,settings.KeyDDNSCheckInterval);if m<=0{m=5};return time.Duration(m)*time.Minute},RunErr:func(ctx context.Context)error{_,_,err:=ddnsSvc.DetectPublicIP(ctx);return err}},
		scheduler.Job{
			Name:     "ddns",
			Timeout: 2 * time.Minute,
			Interval: time.Duration(intervalMinutes) * time.Minute,
			IntervalOf: func(ctx context.Context) time.Duration {
				m, _ := settingsStore.GetInt(ctx, settings.KeyDDNSCheckInterval)
				if m <= 0 {
					m = 5
				}
				return time.Duration(m) * time.Minute
			},
			RunErr: ddnsSvc.TickErr,
			RetryMin: time.Minute,
			RetryMax: 15*time.Minute,
		},
		scheduler.Job{
			Name:     "acme",
			// Each certificate has its own 30-minute budget; a slow certificate
   // cannot consume the deadline of the whole collection.
   Interval: 15*time.Minute,
   RunErr: acmeSvc.TickErr,
   RetryMin: 15*time.Minute,
   RetryMax: time.Hour,
		},
		scheduler.Job{
			Name:     "dnshe_renew",
			Timeout: 5 * time.Minute,
            // Account-specific due times still govern actual renewal calls.
			Interval: 15 * time.Minute,
			RunErr: func(ctx context.Context)error{err:=dnsheRenewSvc.TickErr(ctx);maintenanceFailed(ctx,"dnshe_renew","域名自动续期失败",err);return err},
			RetryMin: 15*time.Minute,
			RetryMax: 2*time.Hour,
		},
	)
	if err:=trafficCollector.Start(ctx);err!=nil{
  cancel()
  _=proxySvc.CloseNative()
  _=conn.Close()
  return nil,fmt.Errorf("restore proxy traffic checkpoint: %w",err)
 }
 sched.Start(ctx)
 ingestSvc.Start(ctx)
 workers:=&sync.WaitGroup{}
 workers.Add(5)
 go func(){
  defer workers.Done()
  for{select{case <-ctx.Done():return;case <-retentionRequested:
   work,cancel:=context.WithTimeout(ctx,2*time.Minute)
   err:=errors.Join(maintainFileLogs(work),ingestSvc.MaintainRetention(work),wafLogs.MaintainRetention(work))
   cancel();analyticsSvc.InvalidateAccessOverview()
   if err!=nil{logger.Warn("log retention cleanup incomplete","error",err)}
  }}
 }()
 go func(){
  defer workers.Done()
  checkCtx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
  report,err:=secret.Inspect(checkCtx,conn,secretBox)
  if err!=nil{logger.Warn("credential health check unavailable","module","SYSTEM");return}
  if report.Invalid>0{
   labels:=report.InvalidLabels()
   logger.Warn("stored credentials need attention","module","SYSTEM","invalid",labels)
   if err:=notifySvc.CredentialWarning(checkCtx,labels);err!=nil{logger.Warn("credential health notice unavailable","module","SYSTEM")}
  }
 }()
 go func(){defer workers.Done();wafLogs.Run(ctx)}()
 go func(){defer workers.Done();notifySvc.RunWAFNotices(ctx)}()
	go func() {
 defer workers.Done()
		if err := ipLocateSvc.Ensure(ctx); err != nil {
			logger.Warn("ip2region init failed; geo labels disabled until database is available", "module", "IPLOCATE", "error", err.Error())
		} else {
			logger.Info("ip2region ready", "module", "IPLOCATE", "path", ipLocateSvc.DBPath())
		}
	}()

 workersDone:=make(chan struct{})
 go func(){workers.Wait();close(workersDone)}()

	app := &App{
		cfg:        cfg,
		logger:     logger,
		server:     server,
 proxySvc:proxySvc,acmeSvc:acmeSvc,
		frp:        frpMgr,
		scheduler:  sched,
		shutdownFn: cancel,
		db:         conn,
 ingest:ingestSvc,traffic:trafficCollector,notify:notifySvc,workersDone:workersDone,
	}
	backupSvc.SetOnRestored(func() {
		time.Sleep(2 * time.Second)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = app.Shutdown(ctx)
		time.Sleep(300 * time.Millisecond)
		if err := relaunch(); err != nil {
			app.logger.Error("restore relaunch failed", "module", "SYSTEM", "error", err.Error())
			os.Exit(1)
		}
	})

	if err := app.bootstrapGateway(context.Background(), proxySvc); err != nil {
		cleanup,stop:=context.WithTimeout(context.Background(),15*time.Second)
  _ = app.Shutdown(cleanup);stop()
		return nil, err
	}
	if err := frpMgr.Bootstrap(context.Background()); err != nil {
		logger.Warn("initial frpc bootstrap skipped", "module", "FRP", "error", err.Error())
	}

	logger.Info("application started", "module", "SYSTEM", "listen", cfg.ListenAddr, "https", tlsConfig != nil)
	return app, nil
}

func (a *App) bootstrapGateway(ctx context.Context, proxySvc *service.ProxyService) error {
 if err:=proxySvc.ReloadAll(ctx);err!=nil{return fmt.Errorf("原生网关启动失败：%w",err)}
 return nil
}

func (a *App) Run() error {
	// Use the same explicit listener for HTTP and HTTPS. A generic TCP
	// wildcard can also accept public IPv6 connections on dual-stack hosts.
	ln, err := listenAdmin(a.cfg)
	if err != nil {
		return fmt.Errorf("listen on management address: %w", err)
	}
	defer ln.Close()
	if path := os.Getenv("FONU_DESKTOP_SOCKET"); path != "" {
		a.serveDesktop(path)
	}
	if a.cfg.AdminIPv6 {
		a.logger.Warn("management IPv6 listening enabled; restrict access to trusted networks", "module", "SYSTEM", "listen", ln.Addr().String())
	}
	a.logger.Info("management listener ready", "module", "SYSTEM", "listen", ln.Addr().String(), "ipv6_enabled", a.cfg.AdminIPv6)
	if a.server.TLSConfig != nil {
		return a.server.ServeTLS(ln, "", "")
	}
	return a.server.Serve(ln)
}

func (a *App) Shutdown(ctx context.Context) error {
 a.shutdownMu.Lock()
 defer a.shutdownMu.Unlock()
 if a.closed{return nil}
 a.logger.Info("application shutting down","module","SYSTEM")
 var result error
 if a.acmeSvc!=nil{a.acmeSvc.CancelApply()}
 if a.proxySvc!=nil{result=errors.Join(result,a.proxySvc.CloseNative())}
 if a.shutdownFn!=nil{a.shutdownFn()}
 workersStopped:=true
 if err:=a.server.Shutdown(ctx);err!=nil{
  workersStopped=false
  result=errors.Join(result,err,a.server.Close())
 }
 wait:=func(err error){if err!=nil{workersStopped=false;result=errors.Join(result,err)}}
 if a.acmeSvc!=nil{wait(a.acmeSvc.WaitApply(ctx))}
 if a.scheduler!=nil{wait(a.scheduler.Wait(ctx))}
 if a.ingest!=nil{wait(a.ingest.Wait(ctx))}
 if a.traffic!=nil{
  wait(a.traffic.Wait(ctx))
  if workersStopped{result=errors.Join(result,a.traffic.Flush(ctx))}
 }
 if a.workersDone!=nil{
  select{case <-a.workersDone:case <-ctx.Done():wait(ctx.Err())}
 }
 // A timeout in one subsystem must not skip child-process cleanup.
 cleanup,cancel:=context.WithTimeout(context.WithoutCancel(ctx),5*time.Second)
 defer cancel()
 if a.frp!=nil{result=errors.Join(result,a.frp.Stop(cleanup))}
 if workersStopped&&a.notify!=nil{result=errors.Join(result,a.notify.FlushWAFNotices(cleanup))}
 if workersStopped&&a.db!=nil{result=errors.Join(result,a.db.Close());a.closed=true}
 return result
}

func ResolveMigrationsDir() (string, error) {
	if dir := os.Getenv("FONU_MIGRATIONS_DIR"); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
		return "", fmt.Errorf("FONU_MIGRATIONS_DIR is not a directory: %s", dir)
	}
	candidates := []string{
		"migrations",
		filepath.Join("..", "migrations"),
		filepath.Join("..", "..", "migrations"),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("migrations directory not found")
}
