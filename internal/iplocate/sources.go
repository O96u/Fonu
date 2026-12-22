package iplocate

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

const (
	xdbGitHubRepo = "lionsoul2014/ip2region"
	xdbGitHubRef  = "master"
	xdbGitHubDir  = "data"
	// DefaultGitHubProxy is used until the operator saves a different prefix.
	DefaultGitHubProxy = "https://ghproxy.io"
)

// Public GitHub proxies change often. Keep more than one fallback, and skip
// jsDelivr for files over its 20 MiB GitHub limit (IPv6 XDB is larger).
var githubProxyPrefixes = []string{
	"https://gh-proxy.com/",
	"https://gh-proxy.org/",
}

func xdbDownloadURLs(name, proxy string) []string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return nil
	}
	official := xdbBaseURL + name
	seen := map[string]struct{}{}
	out := make([]string, 0, 6)
	add := func(raw string) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return
		}
		if _, ok := seen[raw]; ok {
			return
		}
		seen[raw] = struct{}{}
		out = append(out, raw)
	}
	add(official)
	if custom := githubProxyURL(proxy, official); custom != "" {
		add(custom)
	}
	if name == "ip2region_v4.xdb" {
		add("https://cdn.jsdelivr.net/gh/" + xdbGitHubRepo + "@" + xdbGitHubRef + "/" + xdbGitHubDir + "/" + name)
	}
	for _, prefix := range githubProxyPrefixes {
		add(githubProxyURL(prefix, official))
	}
	return out
}

// NormalizeGitHubProxy accepts an empty value or an http(s) prefix such as
// https://gh-proxy.com. It does not accept a local HTTP proxy URL with credentials.
func NormalizeGitHubProxy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("GitHub 代理不能包含空白")
	}
	if len(raw) > 200 {
		return "", fmt.Errorf("GitHub 代理过长")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("GitHub 代理须为 http 或 https 地址前缀，例如 https://gh-proxy.com")
	}
	return parsed.Scheme + "://" + parsed.Host + strings.TrimRight(parsed.Path, "/"), nil
}

func githubProxyURL(prefix, official string) string {
	prefix = strings.TrimSpace(prefix)
	official = strings.TrimSpace(official)
	if prefix == "" || official == "" {
		return ""
	}
	if !strings.Contains(prefix, "://") {
		prefix = "https://" + prefix
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix + official
}
