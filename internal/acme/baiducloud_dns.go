package acme

import (
	"context"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type baiduCloudDNS struct {
	ctx context.Context
	provider *ddns.BaiduCloud
	cred     ddns.Credentials
}

func newBaiduCloudDNSProvider(cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	if err := cred.Validate("baiducloud"); err != nil {
		return nil, err
	}
	return &baiduCloudDNS{
		ctx: dnsJobContext(contexts),
		provider: ddns.NewBaiduCloud(),
		cred:     cred,
	}, nil
}

func (p *baiduCloudDNS) Present(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return p.provider.UpsertTXTRecord(ctx, p.cred, fqdn, info.Value)
}

func (p *baiduCloudDNS) CleanUp(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	// Cleanup must still run after cancellation, with its own bounded deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return p.provider.DeleteTXTRecord(ctx, p.cred, fqdn, info.Value)
}
