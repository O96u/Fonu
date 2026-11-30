package config

import (
	"os"
	"path/filepath"
	"strconv"
)

type Config struct {
	ListenAddr            string
	TLSCertFile string
	TLSKeyFile string
	DataDir               string
	SessionSecret         string
	LegacyProxyPIDFile          string
	GatewayDefaultHTTPPort  int
	GatewayDefaultHTTPSPort int
	FrpcBin               string
	FrpPIDFile            string
}

func Load() Config {
	dataDir := envOr("FONU_DATA_DIR", defaultDataDir())
	if abs, err := filepath.Abs(dataDir); err == nil {
		dataDir = abs
	}
	return Config{
		ListenAddr:            envOr("FONU_LISTEN", ":6893"),
		TLSCertFile: os.Getenv("FONU_TLS_CERT_FILE"),
		TLSKeyFile: os.Getenv("FONU_TLS_KEY_FILE"),
		DataDir:               dataDir,
		SessionSecret:         os.Getenv("FONU_SESSION_SECRET"),
		LegacyProxyPIDFile:          envOr("FONU_NGINX_PID", dataDir+"/nginx/nginx.pid"),
		GatewayDefaultHTTPPort:  envIntOr("FONU_PROXY_HTTP_PORT", envIntOr("FONU_NGINX_HTTP_PORT", 18080)),
		GatewayDefaultHTTPSPort: envIntOr("FONU_PROXY_HTTPS_PORT", envIntOr("FONU_NGINX_HTTPS_PORT", 9443)),
		FrpcBin:               envOr("FONU_FRPC_BIN", "frpc"),
		FrpPIDFile:            envOr("FONU_FRP_PID", dataDir+"/frp/frpc.pid"),
	}
}

func (c Config) DefaultListenPort(httpsEnabled bool) int {
	if httpsEnabled {
		return c.GatewayDefaultHTTPSPort
	}
	return c.GatewayDefaultHTTPPort
}

func (c Config) DBPath() string {
	return c.DataDir + "/fonu.db"
}

func (c Config) LegacyConfigDir() string {
	return c.DataDir + "/nginx"
}

func (c Config) LegacyMainConfigPath() string {
	return c.LegacyConfigDir() + "/nginx.conf"
}

func (c Config) LegacyCustomDir() string {
	return c.LegacyConfigDir() + "/custom"
}

func (c Config) LegacyGlobalCustomPath() string {
	return c.LegacyCustomDir() + "/global.conf"
}

func (c Config) LegacyRulesDir() string {
	return c.LegacyConfigDir() + "/rules"
}

func (c Config) LogsDir() string {
	return c.DataDir + "/logs"
}

func (c Config) CertsDir() string {
	return c.DataDir + "/certs"
}

// GatewayDir is the runtime data directory for the native reverse proxy.
func (c Config) GatewayDir() string {
 return filepath.Join(c.DataDir,"gateway")
}
func (c Config) ChinaCIDRPath() string {
 return filepath.Join(c.GatewayDir(),"china_cidr.txt")
}
func (c Config) ChinaCIDRTempPath() string {
 return filepath.Join(c.GatewayDir(),"china_cidr.txt.tmp")
}
// LegacyChinaCIDRPath is read only during upgrade or historical journal recovery.
func (c Config) LegacyChinaCIDRPath() string {
 return filepath.Join(c.LegacyConfigDir(),"china_cidr.conf")
}

func (c Config) FrpDir() string {
	return c.DataDir + "/frp"
}

func (c Config) FrpConfigPath() string {
	return c.FrpDir() + "/frpc.toml"
}

func (c Config) FrpLogPath() string {
	return filepath.Join(c.LogsDir(), "frpc.log")
}

func defaultDataDir() string {
	if _, err := os.Stat("/data"); err == nil {
		return "/data"
	}
	if cwd, err := os.Getwd(); err == nil {
		return filepath.Join(cwd, ".data")
	}
	return "/data"
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
