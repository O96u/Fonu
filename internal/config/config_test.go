package config

import "testing"

func TestNativeGatewayPortDefaults(t *testing.T){
 t.Setenv("FONU_PROXY_HTTP_PORT","")
 t.Setenv("FONU_PROXY_HTTPS_PORT","")
 t.Setenv("FONU_NGINX_HTTP_PORT","12345")
 t.Setenv("FONU_NGINX_HTTPS_PORT","23456")
 t.Setenv("FONU_NGINX_PID","/obsolete/pid")
 cfg:=Load()
 if cfg.LegacyProxyPIDFile=="/obsolete/pid"{t.Fatal("obsolete PID setting still used")}
 if cfg.DefaultListenPort(false)!=18080||cfg.DefaultListenPort(true)!=9443{t.Fatal("obsolete environment changed native defaults")}
}
func TestNativeGatewayExplicitPorts(t *testing.T){
 for _,tc:=range []struct{http,https string;wantHTTP,wantHTTPS int}{{"19080","19443",19080,19443},{"80","443",80,443}}{
  t.Setenv("FONU_PROXY_HTTP_PORT",tc.http)
  t.Setenv("FONU_PROXY_HTTPS_PORT",tc.https)
  cfg:=Load()
  if cfg.DefaultListenPort(false)!=tc.wantHTTP||cfg.DefaultListenPort(true)!=tc.wantHTTPS{t.Fatal("explicit proxy port settings ignored")}
 }
}

func TestAdminIPv6OptIn(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{
		{"", false},
		{"false", false},
		{"0", false},
		{"invalid", false},
		{"true", true},
		{"1", true},
	} {
		t.Setenv("FONU_ADMIN_IPV6", tc.value)
		if got := Load().AdminIPv6; got != tc.want {
			t.Fatalf("FONU_ADMIN_IPV6=%q: got %v, want %v", tc.value, got, tc.want)
		}
	}
}
