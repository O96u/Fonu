package config

import (
	"os"
	"path/filepath"
	"strconv"
)

type Config struct {
	ListenAddr            string
	AdminIPv6             bool // independent of reverse-proxy listeners
	TLSCertFile string
	TLSKeyFile string
	DataDir               string
	SessionSecret         string
	LegacyProxyPIDFile          string // upgrade guard only; never used to launch a process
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
	adminIPv6, _ := strconv.ParseBool(os.Getenv("FONU_ADMIN_IPV6"))
	return Config{
		ListenAddr:            envOr("FONU_LISTEN", ":6893"),
		AdminIPv6:             adminIPv6,
		TLSCertFile: os.Getenv("FONU_TLS_CERT_FILE"),
		TLSKeyFile: os.Getenv("FONU_TLS_KEY_FILE"),
		DataDir:               dataDir,
		SessionSecret:         os.Getenv("FONU_SESSION_SECRET"),
		LegacyProxyPIDFile:          filepath.Join(dataDir,"nginx","nginx.pid"),
		GatewayDefaultHTTPPort:  envIntOr("FONU_PROXY_HTTP_PORT", 18080),
		GatewayDefaultHTTPSPort: envIntOr("FONU_PROXY_HTTPS_PORT", 9443),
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
