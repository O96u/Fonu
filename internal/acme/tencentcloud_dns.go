package acme

import (
	"context"
	"time"
	"fmt"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type tencentcloudDNS struct {
	ctx context.Context
	provider *ddns.TencentCloud
	cred     ddns.Credentials
}

func newTencentCloudDNSProvider(cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	if err := cred.Validate("tencentcloud"); err != nil {
		return nil, err
	}
	if cred.Secret == "" {
		return nil, fmt.Errorf("请先在 DDNS 页面配置腾讯云 SecretKey")
	}
	return &tencentcloudDNS{
		ctx: dnsJobContext(contexts),
		provider: ddns.NewTencentCloud(),
		cred:     cred,
	}, nil
}

func (p *tencentcloudDNS) Present(domain, _ string, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return p.provider.UpsertTXTRecord(ctx, p.cred, fqdn, info.Value)
}

func (p *tencentcloudDNS) CleanUp(domain, _ string, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	// Cleanup must still run after cancellation, with its own bounded deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return p.provider.DeleteTXTRecord(ctx, p.cred, fqdn, info.Value)
}
