package proxy

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type PathAccessRule struct {
	Path  string `json:"path"`
	Match string `json:"match"`
}

type PathAccessConfig struct {
	Enabled      bool             `json:"enabled"`
	Rules        []PathAccessRule `json:"rules,omitempty"`
	RootRedirect bool             `json:"root_redirect,omitempty"`
}

// CanonicalAccessPath accepts an unambiguous decoded pathname. Never clean or
// repeatedly decode an attacker-controlled path and then forward the original.
func CanonicalAccessPath(path string) bool {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "//") || !utf8.ValidString(path) || !norm.NFKC.IsNormalString(path) {
		return false
	}
	for _, r := range path {
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune("/-._~ ", r) {
			return false
		}
	}
	for _, seg := range strings.Split(path, "/") {
		if seg == "." || seg == ".." || strings.HasSuffix(seg, ".") || strings.TrimSpace(seg) != seg {
			return false
		}
	}
	return true
}

// RequestAccessPath additionally rejects encoded separators and dots even if
// decoding would produce a valid-looking path. Unicode and escaped spaces in
// ordinary filenames remain usable.
func RequestAccessPath(u *url.URL) bool {
	if u == nil || u.IsAbs() || u.Host != "" || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.RawFragment != "" || !CanonicalAccessPath(u.Path) {
		return false
	}
	escaped := u.EscapedPath()
	if u.RawPath != "" && u.RawPath != escaped {
		return false
	}
	if escaped != (&url.URL{Path: u.Path}).EscapedPath() {
		return false
	}
	lower := strings.ToLower(escaped)
	for _, bad := range []string{"%2f", "%5c", "%2e", "%25", "%3b", "%3f", "%23"} {
		if strings.Contains(lower, bad) {
			return false
		}
	}
	return true
}

func (c *PathAccessConfig) Validate() error {
	if c == nil {
		return nil
	}
	if len(c.Rules) > 64 {
		return fmt.Errorf("允许路径最多 64 条")
	}
	if c.Enabled && len(c.Rules) == 0 {
		return fmt.Errorf("指定路径模式至少添加一条允许路径")
	}
	seen := map[PathAccessRule]bool{}
	for _, r := range c.Rules {
		if len(r.Path) > 2048 || !CanonicalAccessPath(r.Path) {
			return fmt.Errorf("允许路径必须是有效的绝对路径，不得包含查询参数、编码或异常分段")
		}
		if r.Match != "exact" && r.Match != "prefix" {
			return fmt.Errorf("无效的路径匹配方式")
		}
		if r.Match == "prefix" && r.Path == "/" {
			return fmt.Errorf("根路径前缀会放行全部路径，请使用全部路径模式")
		}
		if seen[r] {
			return fmt.Errorf("允许路径重复")
		}
		seen[r] = true
	}
	if c.RootRedirect {
		if !c.Enabled || len(c.Rules) == 0 || c.Rules[0].Path == "/" {
			return fmt.Errorf("根路径跳转需要有效的非根路径")
		}
	}
	return nil
}

func (c *PathAccessConfig) Allows(path string) bool {
	if c == nil || !c.Enabled {
		return true
	}
	for _, r := range c.Rules {
		if path == r.Path {
			return true
		}
		if r.Match == "prefix" && strings.HasPrefix(path, strings.TrimSuffix(r.Path, "/")+"/") {
			return true
		}
	}
	return false
}

// Redirect returns a local-only destination for GET/HEAD root or a missing
// trailing slash on an allowed prefix. A configured exact match takes priority.
func (c *PathAccessConfig) Redirect(path, method string) string {
	if c == nil || !c.Enabled || (method != "GET" && method != "HEAD") {
		return ""
	}
	if path == "/" && c.RootRedirect && len(c.Rules) > 0 {
		return c.Rules[0].Path
	}
	if c.Allows(path) {
		return ""
	}
	for _, r := range c.Rules {
		if r.Match == "prefix" && strings.HasSuffix(r.Path, "/") && path == strings.TrimSuffix(r.Path, "/") {
			return r.Path
		}
	}
	return ""
}
