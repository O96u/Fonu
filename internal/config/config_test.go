package config

import (
	"testing"
)

func TestLoadLegacyGatewayPorts(t *testing.T) {
 t.Setenv("FONU_PROXY_HTTP_PORT","")
 t.Setenv("FONU_PROXY_HTTPS_PORT","")
	t.Setenv("FONU_NGINX_HTTP_PORT", "18080")
	t.Setenv("FONU_NGINX_HTTPS_PORT", "9443")

	cfg := Load()
	if cfg.GatewayDefaultHTTPPort != 18080 {
		t.Fatalf("http port %d", cfg.GatewayDefaultHTTPPort)
	}
	if cfg.GatewayDefaultHTTPSPort != 9443 {
		t.Fatalf("https port %d", cfg.GatewayDefaultHTTPSPort)
	}
	if cfg.DefaultListenPort(false) != 18080 {
		t.Fatalf("default http listen %d", cfg.DefaultListenPort(false))
	}
	if cfg.DefaultListenPort(true) != 9443 {
		t.Fatalf("default https listen %d", cfg.DefaultListenPort(true))
	}
}

func TestLoadLegacyGatewayPortsFallback(t *testing.T) {
 t.Setenv("FONU_PROXY_HTTP_PORT","")
 t.Setenv("FONU_PROXY_HTTPS_PORT","")
	t.Setenv("FONU_NGINX_HTTP_PORT", "")
	t.Setenv("FONU_NGINX_HTTPS_PORT", "")

	cfg := Load()
	if cfg.GatewayDefaultHTTPPort != 18080 || cfg.GatewayDefaultHTTPSPort != 9443 {
		t.Fatalf("ports %d %d", cfg.GatewayDefaultHTTPPort, cfg.GatewayDefaultHTTPSPort)
	}
}

func TestProxyPortsPreferNewEnvironment(t *testing.T){
 t.Setenv("FONU_NGINX_HTTP_PORT","18080")
 t.Setenv("FONU_NGINX_HTTPS_PORT","9443")
 t.Setenv("FONU_PROXY_HTTP_PORT","19080")
 t.Setenv("FONU_PROXY_HTTPS_PORT","19443")
 cfg:=Load()
 if cfg.DefaultListenPort(false)!=19080||cfg.DefaultListenPort(true)!=19443{t.Fatalf("new proxy port environment ignored")}
}

func TestExplicitStandardPortsRemainSupported(t *testing.T){
 t.Setenv("FONU_PROXY_HTTP_PORT","80")
 t.Setenv("FONU_PROXY_HTTPS_PORT","443")
 cfg:=Load()
 if cfg.DefaultListenPort(false)!=80||cfg.DefaultListenPort(true)!=443{t.Fatal("explicit port settings changed")}
}
