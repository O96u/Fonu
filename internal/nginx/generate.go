package nginx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fonu/fonu/internal/config"
	"github.com/fonu/fonu/internal/proxy"
	"github.com/fonu/fonu/internal/validate"
	"github.com/fonu/fonu/internal/wafroute"
)

func Generate(cfg config.Config, rules []proxy.Rule, certs []CertSource, opts GenerateOptions) (string, error) {
	if err:=validateGenerateSecurity(opts);err!=nil{return "",err}
	if opts.certificateResolver==nil{opts.certificateResolver=newCertificateResolver(cfg.CertsDir(),certs)}
	var b strings.Builder

	b.WriteString(`worker_processes auto;
error_log ` + absNginxPath(filepath.Join(cfg.LogsDir(), "error.log")) + ` warn;
pid ` + absNginxPath(cfg.NginxPIDFile) + `;
lock_file ` + absNginxPath(filepath.Join(cfg.NginxDir(), "nginx.lock")) + `;

events {
    worker_connections 1024;
}

http {
    include       ` + absNginxPath(cfg.NginxMimeTypes) + `;
    default_type  application/octet-stream;

    client_body_temp_path ` + absNginxPath(filepath.Join(cfg.NginxDir(), "client_body_temp")) + `;
    proxy_temp_path ` + absNginxPath(filepath.Join(cfg.NginxDir(), "proxy_temp")) + `;
    fastcgi_temp_path ` + absNginxPath(filepath.Join(cfg.NginxDir(), "fastcgi_temp")) + `;
    uwsgi_temp_path ` + absNginxPath(filepath.Join(cfg.NginxDir(), "uwsgi_temp")) + `;
    scgi_temp_path ` + absNginxPath(filepath.Join(cfg.NginxDir(), "scgi_temp")) + `;

    log_format fonu_access '$time_iso8601 $host $server_port $request_method $request_uri $status $request_time $remote_addr $upstream_addr $request_length $bytes_sent "$http_user_agent"';
    access_log ` + absNginxPath(filepath.Join(cfg.LogsDir(), "access.log")) + ` fonu_access;

    sendfile on;
    keepalive_timeout 65;

    map $http_upgrade $connection_upgrade {
        default upgrade;
        ''      close;
    }

    limit_req_status 429;
    limit_conn_status 503;

`)

	writeRealIPDirectives(&b, opts.TrustedProxy)
	writeGlobalDenyList(&b, opts.GlobalIPBlacklist)
	writeGlobalAllowList(&b, opts.GlobalIPWhitelist)
	writeLimitZones(&b, rules)
	writeChinaGeoBlocks(&b, cfg, opts, rules)
	writeChinaOnlyBypassGeo(&b, rules, opts)
	if err := writeGlobalCustomInclude(&b, cfg, opts); err != nil { return "", err }

	catchAllEndpoints := collectListenEndpointsWithResolver(rules, opts.certificateResolver)
	if err := validateListenProtocols(catchAllEndpoints); err != nil { return "",err }

	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if rule.NginxMode == "custom" {
			if rule.Security.WAFEnabled() { return "", fmt.Errorf("规则 %d：Coraza WAF 仅支持自动生成 Nginx 配置", rule.ID) }
			if err := writeCustomRuleBlocks(&b, cfg, rule.ID, opts); err != nil {
				return "", err
			}
			continue
		}
		if err := writeRuleBlocks(&b, cfg, rule, certs, opts); err != nil {
			return "", err
		}
	}

	writeUnmatchedHostCatchAllServers(&b, cfg, catchAllEndpoints)

	b.WriteString("}\n")
	content := b.String()
	if err := assertValidSSLBlocks(content); err != nil {
		return "", err
	}
	return content, nil
}

func GenerateRuleBlocks(cfg config.Config, rule proxy.Rule, certs []CertSource, opts GenerateOptions) (string, error) {
	if err:=validateGenerateSecurity(opts);err!=nil{return "",err}
	if opts.certificateResolver==nil{opts.certificateResolver=newCertificateResolver(cfg.CertsDir(),certs)}
	var b strings.Builder
	writeRulePreambleComments(&b, rule)
	if err := writeRuleBlocks(&b, cfg, rule, certs, opts); err != nil {
		return "", err
	}
	content := b.String()
	if err := assertValidSSLBlocks(content); err != nil {
		return "", err
	}
	return content, nil
}

func writeGlobalCustomInclude(b *strings.Builder, cfg config.Config, opts GenerateOptions) error {
	if opts.GlobalCustomMode == "auto" {
		writeIndentedHTTPSnippet(b, DefaultGlobalHTTPSnippet())
		return nil
	}
	if opts.GlobalCustomOverrideSet || strings.TrimSpace(opts.GlobalCustomOverride) != "" {
		writeIndentedHTTPSnippet(b, opts.GlobalCustomOverride)
		return nil
	}
	if opts.GlobalCustomMode == "custom" {
		// Embed the selected version so a later file write cannot mutate active config.
		content, err := ReadGlobalCustom(cfg)
		if err != nil { return err }
		writeIndentedHTTPSnippet(b, content)
		return nil
	}
	if globalCustomShouldInclude(cfg, opts) {
		path := globalCustomPath(cfg, opts)
		b.WriteString(fmt.Sprintf("    include %s;\n\n", absNginxPath(path)))
		return nil
	}
	writeIndentedHTTPSnippet(b, DefaultGlobalHTTPSnippet())
	return nil
}

func writeIndentedHTTPSnippet(b *strings.Builder, content string) {
	for _, line := range strings.Split(strings.TrimRight(content, "\n"), "\n") {
		b.WriteString("    " + line + "\n")
	}
	b.WriteString("\n")
}

func writeCustomRuleBlocks(b *strings.Builder, cfg config.Config, ruleID int64, opts GenerateOptions) error {
	content := strings.TrimSpace(ruleCustomContent(cfg, ruleID, opts))
	if content == "" {
		return fmt.Errorf("规则 %d 的自定义 Nginx 配置为空", ruleID)
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	b.WriteString(content)
	return nil
}

func writeRuleBlocks(b *strings.Builder, cfg config.Config, rule proxy.Rule, certs []CertSource, opts GenerateOptions) error {
	// Revalidate persisted structured rules, including data imported from backups.
	upstream, err := validate.Upstream(rule.Upstream)
	if err != nil { return fmt.Errorf("规则 %d 目标地址无效",rule.ID) }
	rule.Upstream=upstream
	for _,group:=range rule.PortGroups(){
		if err:=validate.ListenPort(group.Port);err!=nil{return fmt.Errorf("规则 %d 监听端口无效",rule.ID)}
		for _,name:=range group.Hostnames{
			if name!=strings.TrimSpace(name)||validate.Domain(name)!=nil{return fmt.Errorf("规则 %d 前端域名无效",rule.ID)}
		}
	}
	for _,list:=range [][]string{rule.Security.IPBlacklist,rule.Security.IPWhitelist}{
		if err:=validate.IPOrCIDRList(list);err!=nil{return fmt.Errorf("规则 %d IP 列表无效",rule.ID)}
	}
	if err := proxy.ValidateRequestProtection(rule.Security); err != nil { return fmt.Errorf("规则 %d 请求防护：%w", rule.ID, err) }
	if rule.Security.WAFEnabled() {
		if cfg.SessionSecret == "" { return fmt.Errorf("规则 %d：WAF 路由密钥不可用", rule.ID) }
		if err := wafroute.ValidateSocketPath(absNginxPath(wafroute.SocketPath(cfg.NginxDir()))); err != nil { return err }
	}
	if strings.HasPrefix(rule.Upstream,"https://") && rule.Security.ProxySSLVerifyConfigured && !rule.Security.ProxySSLVerifyOff && systemCABundle() == "" {
		return fmt.Errorf("系统 CA 证书文件不可用，请安装 CA 证书或明确关闭上游 TLS 验证")
	}
	for _, group := range rule.PortGroups() {
		if len(group.Hostnames) == 0 {
			continue
		}
		serverNames := strings.Join(group.Hostnames, " ")
		wroteBlock := false
		if rule.HTTPSEnabled {
			for _, hostname := range group.Hostnames {
				cert := opts.certificateResolver.find([]string{hostname})
				if !appendSSLServerBlock(b, cfg, group.Port, hostname, cert, rule, opts) {
					return HTTPSCoverageError(hostname, certs)
				}
			}
			wroteBlock = true
		}

		if !wroteBlock {
			writeServerBlockHeaderComment(b, rule, serverNames, group.Port, "http")
			b.WriteString("server {\n")
			writeListenComments(b, group.Port, false, rule.ListenIPv4, rule.ListenIPv6)
			writeListenDirectives(b, group.Port, false, rule.ListenIPv4, rule.ListenIPv6, false)
			b.WriteString(fmt.Sprintf("    server_name %s;\n", serverNames))
			writeServerSecurityHeaders(b, rule.Security, false)
			writeErrorPages(b, cfg)
			writeLocationWithSecurity(b, cfg, rule, opts)
			b.WriteString("}\n")
		}
	}
	return nil
}

func appendSSLServerBlock(b *strings.Builder, cfg config.Config, port int, serverNames string, cert *certFiles, rule proxy.Rule, opts GenerateOptions) bool {
	if !certUsable(cert) {
		return false
	}
	var block strings.Builder
	writeServerBlockHeaderComment(&block, rule, serverNames, port, "https")
	block.WriteString("server {\n")
	writeListenComments(&block, port, true, rule.ListenIPv4, rule.ListenIPv6)
	writeListenDirectives(&block, port, true, rule.ListenIPv4, rule.ListenIPv6, false)
	block.WriteString(fmt.Sprintf("    server_name %s;\n\n", serverNames))
	writeCommentLine(&block, 4, "SSL 证书")
	block.WriteString(fmt.Sprintf("    ssl_certificate %s;\n", absNginxPath(cert.CertPath)))
	block.WriteString(fmt.Sprintf("    ssl_certificate_key %s;\n", absNginxPath(cert.KeyPath)))
	writeTLSProtocols(&block, rule.Security)
	writeServerSecurityHeaders(&block, rule.Security, true)
	writeErrorPages(&block, cfg)
	if rule.HTTPRedirect {
		// 同端口再生成一个普通 HTTP server 块会与 SSL 块/其他 HTTP 块冲突，
		// nginx 会报 conflicting server name 并忽略它。
		// 改用 497（明文 HTTP 请求发到 HTTPS 端口）在 SSL 块内实现跳转。
		writeCommentLine(&block, 4, "HTTP 访问自动跳转 HTTPS")
		block.WriteString("    error_page 497 =301 https://$host:$server_port$request_uri;\n")
	}
	writeLocationWithSecurity(&block, cfg, rule, opts)
	block.WriteString("}\n")
	b.WriteString(block.String())
	return true
}

func writeLocationWithSecurity(b *strings.Builder, cfg config.Config, rule proxy.Rule, opts GenerateOptions) {
	writeLocationHeaderComment(b, rule.Upstream)
	b.WriteString("    location / {\n")
	writeLocationSecurity(b, cfg, rule, opts)
	if rule.Security.WAFEnabled() {
		sec := rule.Security
		token := wafroute.Sign(cfg.SessionSecret, wafroute.Route{ID:rule.ID, Name:rule.Name, Upstream:rule.Upstream, Mode:sec.WAFMode, VerifyTLS:sec.ProxySSLVerifyConfigured && !sec.ProxySSLVerifyOff, UpstreamHost:sec.ProxyHostUpstream})
		fmt.Fprintf(b, "        proxy_set_header %s %s;\n", wafroute.Header, token)
		sec.ProxyHostUpstream = false // inspect the public Host before rewriting it upstream
		writeProxyLocationBody(b, "http://unix:"+absNginxPath(wafroute.SocketPath(cfg.NginxDir())), sec)
	} else {
		fmt.Fprintf(b, "        proxy_set_header %s \"\";\n", wafroute.Header)
		writeProxyLocationBody(b, rule.Upstream, rule.Security)
	}
	b.WriteString("    }\n")
}

func writeProxyLocationBody(b *strings.Builder, upstream string, sec proxy.SecurityConfig) {
	sec = sec.Normalize()
	writeProxyBodyComments(b, upstream, sec)
	hostHeader := "$http_host"
	if sec.ProxyHostUpstream {
		hostHeader = "$proxy_host"
	}
	sslBlock := ""
	if strings.HasPrefix(upstream, "https://") {
		if !sec.ProxySSLVerifyConfigured || sec.ProxySSLVerifyOff {
			sslBlock = `        proxy_ssl_verify off;
        proxy_ssl_server_name on;
`
		} else {
			sslBlock = fmt.Sprintf("        proxy_ssl_server_name on;\n        proxy_ssl_verify on;\n        proxy_ssl_trusted_certificate %s;\n        proxy_ssl_verify_depth 5;\n",systemCABundle())
		}
	}
	b.WriteString(fmt.Sprintf(`%s        proxy_pass %s;
        proxy_http_version 1.1;
        proxy_set_header Host %s;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-Port $server_port;
        proxy_set_header X-Real-Proto $scheme;
        proxy_set_header Origin $http_origin;
        proxy_set_header Referer $http_referer;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_buffering off;
        proxy_read_timeout 3600s;
`, sslBlock, upstream, hostHeader))
}

func writeListenDirectives(b *strings.Builder, port int, ssl bool, ipv4 bool, ipv6 bool, defaultServer bool) {
	sslSuffix := ""
	if ssl {
		sslSuffix = " ssl"
	}
	if defaultServer {
		sslSuffix += " default_server"
	}
	if ipv4 {
		b.WriteString(fmt.Sprintf("    listen %d%s;\n", port, sslSuffix))
	}
	if ipv6 {
		b.WriteString(fmt.Sprintf("    listen [::]:%d%s;\n", port, sslSuffix))
	}
}

type certFiles struct {
	CertPath string
	KeyPath  string
}

func findCertificate(certsDir, domain string) *certFiles {
	parts := strings.Split(domain, ".")
	for i := 1; i < len(parts)-1 && i == 1; i++ {
		wildcard := "*." + strings.Join(parts[i:], ".")
		if c := certAt(certsDir, wildcard); c != nil {
			return c
		}
	}
	if c := certAt(certsDir, domain); c != nil {
		return c
	}
	return nil
}

func certAt(certsDir, name string) *certFiles {
	safeName := strings.ReplaceAll(name, "*", "wildcard")
	dir := filepath.Join(certsDir, safeName)
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privatekey.pem")
	if fileExists(certPath) && fileExists(keyPath) {
		return &certFiles{CertPath: absNginxPath(certPath), KeyPath: absNginxPath(keyPath)}
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func systemCABundle() string {
	for _, path := range []string{"/etc/ssl/certs/ca-certificates.crt","/etc/pki/tls/certs/ca-bundle.crt","/etc/ssl/cert.pem"} {
		if fileExists(path) { return path }
	}
	return ""
}
