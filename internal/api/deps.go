package api

import (
	"io/fs"
	"log/slog"

	"github.com/fonu/fonu/internal/acme"
	"github.com/fonu/fonu/internal/analytics"
	"github.com/fonu/fonu/internal/ingest"
 "github.com/fonu/fonu/internal/logstore"
	"github.com/fonu/fonu/internal/auth"
	"github.com/fonu/fonu/internal/certexport"
	"github.com/fonu/fonu/internal/backup"
	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/ddns"
	"github.com/fonu/fonu/internal/discovery"
	"github.com/fonu/fonu/internal/dnsherenew"
	"github.com/fonu/fonu/internal/frp"
	"github.com/fonu/fonu/internal/iplocate"
	"github.com/fonu/fonu/internal/notify"
	"github.com/fonu/fonu/internal/service"
	"github.com/fonu/fonu/internal/settings"
	"github.com/fonu/fonu/internal/traffic"
 "github.com/fonu/fonu/internal/waflog"
 "github.com/fonu/fonu/internal/nativegateway"
)

type Deps struct {
	Config     config.Config
	Logger     *slog.Logger
	Auth       *auth.Service
	Proxy      *service.ProxyService
	DDNS       *ddns.Service
	ACME       *acme.Service
	CertExport *certexport.Service
	Settings   *settings.Store
	Backup     *backup.Service
	Discovery  *discovery.Service
	DNSHERenew *dnsherenew.Service
	FRP        *frp.Manager
	Traffic    *traffic.Collector
	Analytics  *analytics.Service
	Ingest     *ingest.Service
 AppLogWriter *logstore.AppLogWriter
 RetentionChanged func()
 WAFLogs *waflog.Store
 NativeGateway *nativegateway.Preview
	IPLocate   *iplocate.Service
	Notify     *notify.Service
	StaticFS   fs.FS
	StartedAt  string
}
