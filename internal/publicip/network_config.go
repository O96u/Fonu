package publicip

import (
	"fmt"
	"net/url"
	"strings"
)

// NetworkConfig controls direct exit-IP probes, not provider API requests.
type NetworkConfig struct {
	IPv4Method string `json:"ipv4_method"`
	IPv6Method string `json:"ipv6_method"`
	IPv4Interface string `json:"ipv4_interface"`
	IPv6Interface string `json:"ipv6_interface"`
	IPv4Sources []string `json:"ipv4_sources"`
	IPv6Sources []string `json:"ipv6_sources"`
	PublicDNS   string   `json:"public_dns"`
}

var dnsServers = map[string]string{
	"system": "",
	"aliyun": "223.5.5.5:53",
	"cloudflare": "1.1.1.1:53",
	"google": "8.8.8.8:53",
}

func DefaultNetworkConfig() NetworkConfig {
	return NetworkConfig{
		IPv4Method: "auto",
		IPv6Method: "auto",
		IPv4Sources: append([]string(nil), ipv4Providers...),
		IPv6Sources: append([]string(nil), ipv6Providers...),
		PublicDNS: "system",
	}
}

// Empty methods are legacy HTTP-only settings and API requests.
func (c NetworkConfig) Normalize() NetworkConfig {
	if c.IPv4Method == "" { c.IPv4Method = "http" }
	if c.IPv6Method == "" { c.IPv6Method = "http" }
	return c
}

func (c NetworkConfig) Validate() error {
	c = c.Normalize()
	for _, method := range []string{c.IPv4Method,c.IPv6Method} {
		if method != "auto" && method != "nic" && method != "http" {
			return fmt.Errorf("无效的 IP 获取方式")
		}
	}
	for _, name := range []string{c.IPv4Interface,c.IPv6Interface} {
		if len(name)>255 || strings.TrimSpace(name)!=name || strings.ContainsAny(name,"\x00\r\n") {
			return fmt.Errorf("无效的网络接口名称")
		}
	}
	if _, ok := dnsServers[c.PublicDNS]; !ok {
		return fmt.Errorf("无效的公共 DNS 选项")
	}
	for _, family := range [][]string{c.IPv4Sources, c.IPv6Sources} {
		if len(family) < 1 || len(family) > 12 {
			return fmt.Errorf("每个 IP 类型需配置 1–12 个探测地址")
		}
		for _, endpoint := range family {
			u, err := url.Parse(endpoint)
			if err != nil || len(endpoint) > 2048 || strings.TrimSpace(endpoint) != endpoint ||
				u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" {
				return fmt.Errorf("探测地址必须是有效的 HTTP/HTTPS URL，且不能包含账号密码或片段")
			}
		}
	}
	return nil
}
