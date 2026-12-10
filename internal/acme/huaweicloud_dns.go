package acme

import (
	"context"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type huaweiCloudDNS struct {
	ctx context.Context
	provider *ddns.HuaweiCloud
	cred     ddns.Credentials
}

func newHuaweiCloudDNSProvider(cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	if err := cred.Validate("huaweicloud"); err != nil {
		return nil, err
	}
	return &huaweiCloudDNS{
		ctx: dnsJobContext(contexts),
		provider: ddns.NewHuaweiCloud(),
		cred:     cred,
	}, nil
}

func (p *huaweiCloudDNS) Present(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return p.provider.UpsertTXTRecord(ctx, p.cred, fqdn, info.Value)
}

func (p *huaweiCloudDNS) CleanUp(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	// Cleanup must still run after cancellation, with its own bounded deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return p.provider.DeleteTXTRecord(ctx, p.cred, fqdn, info.Value)
}
