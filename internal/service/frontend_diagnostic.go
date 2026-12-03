package service

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strconv"
	"time"
 "github.com/fonu/fonu/internal/proxy"
)

// FrontendDiagnostic is a local observation, not an Internet reachability test.
type FrontendDiagnostic struct {
	Host string `json:"host"`
	Port int `json:"port"`
	IPv4 []string `json:"ipv4"`
	IPv6 []string `json:"ipv6"`
	DNSError string `json:"dns_error,omitempty"`
	Warnings []string `json:"warnings"`
	Listeners []FrontendListenerDiagnostic `json:"listeners"`
}

type FrontendListenerDiagnostic struct {
	Family string `json:"family"`
	State string `json:"state"`
	Detail string `json:"detail"`
 TCPUS *int64 `json:"tcp_us,omitempty"`
 TLSUS *int64 `json:"tls_us,omitempty"`
 TLSVersion string `json:"tls_version,omitempty"`
 CertificateExpires string `json:"certificate_expires,omitempty"`
}

func frontendDNSWarnings(has4, has6, listen4, listen6 bool) []string {
	warnings := []string{}
	if has4 && !listen4 {
		warnings = append(warnings, "域名存在 A 记录，但本规则未启用 IPv4 监听；请核对 DNS 与实际入口。")
	}
	if has6 && !listen6 {
		warnings = append(warnings, "域名存在 AAAA 记录，但本规则未启用 IPv6 监听；若只使用 IPv4，请在 DNS 服务商检查并清理已废弃的 AAAA 记录。")
	}
	if !has4 && !has6 {
		warnings = append(warnings, "服务器当前未解析到 A 或 AAAA 地址；请核对 DNS。")
	}
	return warnings
}

// Bound work even when the rule contains many aliases.
func probeFrontendBindings(ctx context.Context,endpoints []proxy.Endpoint,listen4,listen6,secure bool)[]FrontendDiagnostic{
 const maxBindings=4
 if len(endpoints)>maxBindings{endpoints=endpoints[:maxBindings]}
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 results:=make([]chan FrontendDiagnostic,len(endpoints))
 for i,ep:=range endpoints{
  ch:=make(chan FrontendDiagnostic,1);results[i]=ch
  go func(ep proxy.Endpoint){ch<-probeFrontend(ctx,ep.Hostname,ep.Port,listen4,listen6,secure)}(ep)
 }
 out:=make([]FrontendDiagnostic,0,len(results));for _,ch:=range results{out=append(out,<-ch)}
 return out
}
func probeFrontend(ctx context.Context, host string, port int, listen4, listen6, secure bool) FrontendDiagnostic {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out := FrontendDiagnostic{Host:host, Port:port, IPv4:[]string{}, IPv6:[]string{}, Warnings:[]string{}, Listeners:[]FrontendListenerDiagnostic{}}
	// Only dial loopback. Never contact a DNS-resolved IP or forward credentials.
	type endpoint struct { family, network, address string }
	var endpoints []endpoint
	if listen4 { endpoints = append(endpoints, endpoint{"IPv4","tcp4","127.0.0.1"}) }
	if listen6 { endpoints = append(endpoints, endpoint{"IPv6","tcp6","::1"}) }
	// Each probe has its own result slot. Parallel work shares one deadline.
	results := make([]chan FrontendListenerDiagnostic, len(endpoints))
	for i, ep := range endpoints {
		result := make(chan FrontendListenerDiagnostic, 1)
		results[i] = result
		go func(e endpoint) {
			result <- probeFrontendListener(ctx, host, port, e.family, e.network, e.address, secure)
		}(ep)
	}
	dnsCtx, stopDNS := context.WithTimeout(ctx, 2*time.Second)
	addresses, err := net.DefaultResolver.LookupIPAddr(dnsCtx, host)
	stopDNS()
	if err != nil {
		out.DNSError = "服务器 DNS 查询失败，请检查域名记录或本机 DNS。"
	} else {
		for _, address := range addresses {
			if address.IP.To4()!=nil { out.IPv4=append(out.IPv4,address.IP.String()) } else if address.IP.To16()!=nil { out.IPv6=append(out.IPv6,address.IP.String()) }
		}
		out.Warnings=frontendDNSWarnings(len(out.IPv4)>0,len(out.IPv6)>0,listen4,listen6)
	}
	for _, result := range results { out.Listeners=append(out.Listeners,<-result) }
	return out
}

func probeFrontendListener(ctx context.Context, host string, port int, family, network, address string, secure bool) FrontendListenerDiagnostic {
	out:=FrontendListenerDiagnostic{Family:family,State:"failed"}
	dialer:=net.Dialer{Timeout:3*time.Second}
	start:=time.Now()
 conn,err:=dialer.DialContext(ctx,network,net.JoinHostPort(address,strconv.Itoa(port)))
	if err!=nil {out.Detail="本机 TCP 连接失败，请检查网关监听端口及地址族";return out}
 out.TCPUS=elapsedUS(start)
	defer conn.Close()
	if !secure {out.State="ok";out.Detail="本机 TCP 连接成功（未发送 HTTP 请求）";return out}
	client:=tls.Client(conn,&tls.Config{ServerName:host,MinVersion:tls.VersionTLS12})
	start=time.Now()
 if err:=client.HandshakeContext(ctx);err!=nil {out.State="tls_error";out.Detail="本机 TLS 或证书信任校验失败，请检查证书、SNI 与 HTTPS 监听";return out}
 out.TLSUS=elapsedUS(start)
	state:=client.ConnectionState()
 out.TLSVersion=tls.VersionName(state.Version)
 if len(state.PeerCertificates)>0{out.CertificateExpires=state.PeerCertificates[0].NotAfter.UTC().Format(time.RFC3339)}
	out.State="ok"
	out.Detail=fmt.Sprintf("%s；域名与系统 CA 信任校验通过，服务端发送 %d 张证书",tls.VersionName(state.Version),len(state.PeerCertificates))
	return out
}
