package acme

import (
	"context"
	"time"
	"fmt"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type cloudflareDNS struct {
	ctx context.Context
	provider *ddns.Cloudflare
	cred     ddns.Credentials
}

func newCloudflareDNSProvider(cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	if err := cred.Validate("cloudflare"); err != nil {
		return nil, err
	}
	if cred.Token == "" {
		return nil, fmt.Errorf("请先在 DDNS 页面配置 Cloudflare API Token")
	}
	return &cloudflareDNS{
		ctx: dnsJobContext(contexts),
		provider: ddns.NewCloudflare(),
		cred:     cred,
	}, nil
}

func (p *cloudflareDNS) Present(domain, _ string, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return p.provider.UpsertTXTRecord(ctx, p.cred, fqdn, info.Value)
}

func (p *cloudflareDNS) CleanUp(domain, _ string, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	// Cleanup must still run after cancellation, with its own bounded deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return p.provider.DeleteTXTRecord(ctx, p.cred, fqdn, info.Value)
}
