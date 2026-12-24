package api

import (
	"github.com/fonu/fonu/internal/proxy"
)

type securityRequest struct {
 PathAccess *proxy.PathAccessConfig `json:"path_access,omitempty"`
 WAFMode *string `json:"waf_mode,omitempty"`
 WAFProfileID *string `json:"waf_profile_id,omitempty"`
 WAFLargeBodyPaths *[]string `json:"waf_large_body_paths,omitempty"`
 WAFExceptions *[]proxy.WAFException `json:"waf_exceptions,omitempty"`
 FrequentAccessThreshold *int `json:"frequent_access_threshold,omitempty"`
	IPBlacklist       []string               `json:"ip_blacklist,omitempty"`
	IPWhitelist       []string               `json:"ip_whitelist,omitempty"`
 IPWhitelistWAF *string `json:"ip_whitelist_waf,omitempty"`
	IPWhitelistMode   *bool                  `json:"ip_whitelist_mode,omitempty"`
	IPBlacklistText   *string                `json:"ip_blacklist_text,omitempty"`
	IPWhitelistText   *string                `json:"ip_whitelist_text,omitempty"`
	ChinaOnly         *bool                  `json:"china_only,omitempty"`
 RegionPolicy *proxy.RegionPolicy `json:"region_policy,omitempty"`
	BasicAuth         *basicAuthRequest      `json:"basic_auth,omitempty"`
	RateLimit         *proxy.RateLimitConfig `json:"rate_limit,omitempty"`
	ConnLimit         *proxy.ConnLimitConfig `json:"conn_limit,omitempty"`
	ProxySSLVerifyOff *bool                  `json:"proxy_ssl_verify_off,omitempty"`
	ProxyHostUpstream *bool                  `json:"proxy_host_upstream,omitempty"`
	TLSMin13Only      *bool                  `json:"tls_min_13_only,omitempty"`
	SecurityHeaders   *bool                  `json:"security_headers,omitempty"`
	SafeHeaders *bool `json:"safe_headers,omitempty"`
	BlockSensitivePaths *bool `json:"block_sensitive_paths,omitempty"`
	MaxBodyMB *int `json:"max_body_mb,omitempty"`
	AllowedMethods *[]string `json:"allowed_methods,omitempty"`
}

type basicAuthRequest struct {
	Enabled  *bool   `json:"enabled,omitempty"`
	Username *string `json:"username,omitempty"`
	Password *string `json:"password,omitempty"`
}

func (req *proxyRequest) securityInput() proxy.SecurityInput {
	if req.Security == nil {
		return proxy.SecurityInput{}
	}
	s := req.Security
	in := proxy.SecurityInput{
 PathAccess:s.PathAccess,
 FrequentAccessThreshold:s.FrequentAccessThreshold,WAFMode:s.WAFMode,WAFProfileID:s.WAFProfileID,WAFExceptions:s.WAFExceptions,WAFLargeBodyPaths:s.WAFLargeBodyPaths,
		IPBlacklist:       s.IPBlacklist,
		IPWhitelist:       s.IPWhitelist,
  IPWhitelistWAF:s.IPWhitelistWAF,
		IPWhitelistMode:   s.IPWhitelistMode,
		ChinaOnly:         s.ChinaOnly,
 RegionPolicy:s.RegionPolicy,
		RateLimit:         s.RateLimit,
		ConnLimit:         s.ConnLimit,
		ProxySSLVerifyOff: s.ProxySSLVerifyOff,
		ProxyHostUpstream: s.ProxyHostUpstream,
		TLSMin13Only:      s.TLSMin13Only,
		SecurityHeaders:   s.SecurityHeaders,
		SafeHeaders: s.SafeHeaders,
		BlockSensitivePaths: s.BlockSensitivePaths,
		MaxBodyMB: s.MaxBodyMB,
		AllowedMethods: s.AllowedMethods,
	}
	if s.IPBlacklistText != nil {
		in.IPBlacklist = proxy.ParseIPListText(*s.IPBlacklistText)
	}
	if s.IPWhitelistText != nil {
		in.IPWhitelist = proxy.ParseIPListText(*s.IPWhitelistText)
	}
	if s.BasicAuth != nil {
		in.BasicAuth = &proxy.BasicAuthInput{
			Enabled:  s.BasicAuth.Enabled,
			Username: s.BasicAuth.Username,
			Password: s.BasicAuth.Password,
		}
	}
	return in
}
