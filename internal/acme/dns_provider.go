package acme

import (
	"fmt"
	"context"
	"strings"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"
	"sync"

	"github.com/fonu/fonu/internal/ddns"
)

func dnsJobContext(contexts []context.Context) context.Context {
	if len(contexts)>0 && contexts[0]!=nil { return contexts[0] }; return context.Background()
}

func newDNS01Provider(provider string, cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	switch provider {
	case "esa", "edgeone":
		return nil, fmt.Errorf("边缘源站同步凭据不支持证书 DNS-01 验证")
	case "dnspod":
		return newDNSPodDNSProvider(cred, contexts...)
	case "alidns":
		return newAliDNSDNSProvider(cred, contexts...)
	case "tencentcloud":
		return newTencentCloudDNSProvider(cred, contexts...)
	case "volcengine":
		return newVolcengineDNSProvider(cred, contexts...)
	case "huaweicloud":
		return newHuaweiCloudDNSProvider(cred, contexts...)
	case "baiducloud":
		return newBaiduCloudDNSProvider(cred, contexts...)
	case "dnshe":
		return newDNSHEDNSProvider(cred, contexts...)
	default:
		return newCloudflareDNSProvider(cred, contexts...)
	}
}

func dnsProviderName(provider string) string {
	switch provider {
	case "dnspod", "alidns", "tencentcloud", "volcengine", "huaweicloud", "baiducloud", "dnshe":
		return provider
	default:
		return "cloudflare"
	}
}

type loggingDNSProvider struct {
	mu sync.Mutex
	inner challenge.Provider
	job   *Job
}

func wrapDNSProvider(inner challenge.Provider, job *Job) challenge.Provider {
	
	return &loggingDNSProvider{inner: inner, job: job}
}

func (p *loggingDNSProvider) Present(domain, token, keyAuth string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job != nil {
		info:=dns01.GetChallengeInfo(domain,keyAuth)
		p.job.Info(fmt.Sprintf("为 %s 添加 TXT %s（同名多条并存，不覆盖）", strings.TrimSuffix(domain,"."),info.EffectiveFQDN))
	}
	if err := p.inner.Present(domain, token, keyAuth); err != nil {
		if p.job!=nil {p.job.Error(fmt.Sprintf("添加 DNS TXT 记录失败: %v", err))}
		return err
	}
	if p.job!=nil {p.job.Info("DNS TXT 记录已添加，等待 DNS 传播…")}
	return nil
}

func (p *loggingDNSProvider) CleanUp(domain, token, keyAuth string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.job!=nil {p.job.Info("清理当前 DNS TXT 验证值…")}
	err:=p.inner.CleanUp(domain,token,keyAuth)
	if err!=nil&&p.job!=nil {p.job.Warn(fmt.Sprintf("清理 DNS TXT 失败: %v",err))}
	return err
}

type dnsProviderWithTimeout struct {
	challenge.Provider
	timeout  time.Duration
	interval time.Duration
}

func wrapDNSProviderTimeout(inner challenge.Provider, timeout time.Duration) challenge.Provider {
	if timeout <= 0 {
		return inner
	}
	return &dnsProviderWithTimeout{
		Provider: inner,
		timeout:  timeout,
		interval: 2 * time.Second,
	}
}

func (p *dnsProviderWithTimeout) Timeout() (time.Duration, time.Duration) {
	return p.timeout, p.interval
}

func validateDNSCredentials(provider string, cred ddns.Credentials) error {
	if ddns.IsEdgeProvider(provider) {
		return fmt.Errorf("边缘源站同步凭据不支持证书 DNS-01 验证")
	}
	if err := cred.Validate(dnsProviderName(provider)); err != nil {
		return err
	}
	if provider == "dnspod" && cred.TokenID == "" {
		return fmt.Errorf("请先在 DDNS 页面配置 DNSPod ID 和 Token")
	}
	if provider == "alidns" && cred.Secret == "" {
		return fmt.Errorf("请先在 DDNS 页面配置阿里云 AccessKey")
	}
	if provider == "tencentcloud" && cred.Secret == "" {
		return fmt.Errorf("请先在 DDNS 页面配置腾讯云 SecretKey")
	}
	if provider == "volcengine" && cred.Secret == "" {
		return fmt.Errorf("请先在 DDNS 页面配置火山引擎 Secret Access Key")
	}
	if provider == "huaweicloud" && cred.Secret == "" {
		return fmt.Errorf("请先在 DDNS 页面配置华为云 Secret Access Key")
	}
	if provider == "dnshe" && cred.Secret == "" {
		return fmt.Errorf("请先在 DDNS 页面配置 DNSHE API Secret")
	}
	if provider != "dnspod" && provider != "alidns" && provider != "tencentcloud" && provider != "volcengine" && provider != "huaweicloud" && provider != "baiducloud" && provider != "dnshe" && cred.Token == "" {
		return fmt.Errorf("请先在 DDNS 页面配置 Cloudflare API Token")
	}
	return nil
}
