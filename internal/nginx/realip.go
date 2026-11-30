package nginx

import (
 "fmt"
 "strings"
 "github.com/fonu/fonu/internal/proxytrust"
 "github.com/fonu/fonu/internal/validate"
)

type TrustedProxyConfig = proxytrust.TrustedProxyConfig
func ParseTrustedProxyJSON(raw string) TrustedProxyConfig {return proxytrust.ParseTrustedProxyJSON(raw)}

func writeRealIPDirectives(b *strings.Builder, cfg TrustedProxyConfig) {
	writeRealIPComment(b, cfg)
	cidrs := cfg.EffectiveCIDRs()
	if len(cidrs) == 0 {
		b.WriteString("    map $remote_addr $fonu_client_ip {\n")
		b.WriteString("        default $remote_addr;\n")
		b.WriteString("    }\n\n")
		return
	}
	for _, cidr := range cidrs {
		b.WriteString("    set_real_ip_from " + cidr + ";\n")
	}
	header := cfg.EffectiveHeader()
	b.WriteString("    real_ip_header " + header + ";\n")
	if header == "X-Forwarded-For" {
		b.WriteString("    real_ip_recursive on;\n")
	}
	b.WriteString("\n    map $remote_addr $fonu_client_ip {\n")
	b.WriteString("        default $remote_addr;\n")
	b.WriteString("    }\n\n")
}

// Validate before emitting directives, including values loaded from old DBs
// or imported backups. Never silently interpolate invalid trusted proxies.
func validateGenerateSecurity(opts GenerateOptions)error{
	for _,list:=range [][]string{opts.GlobalIPBlacklist,opts.GlobalIPWhitelist,opts.TrustedProxy.EffectiveCIDRs()}{
		if err:=validate.IPOrCIDRList(list);err!=nil{return fmt.Errorf("全局 IP 安全配置无效：%w",err)}
	}
	return opts.TrustedProxy.Validate()
}
