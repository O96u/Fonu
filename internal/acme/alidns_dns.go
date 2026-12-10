package acme

import (
	"context"
	"time"
	"fmt"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type alidnsDNS struct {
	ctx context.Context
	provider *ddns.AliDNS
	cred     ddns.Credentials
}

func newAliDNSDNSProvider(cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	if err := cred.Validate("alidns"); err != nil {
		return nil, err
	}
	if cred.Secret == "" {
		return nil, fmt.Errorf("请先在 DDNS 页面配置阿里云 AccessKey")
	}
	return &alidnsDNS{
		ctx: dnsJobContext(contexts),
		provider: ddns.NewAliDNS(),
		cred:     cred,
	}, nil
}

func (p *alidnsDNS) Present(domain, _ string, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return p.provider.UpsertTXTRecord(ctx, p.cred, fqdn, info.Value)
}

func (p *alidnsDNS) CleanUp(domain, _ string, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	// Cleanup must still run after cancellation, with its own bounded deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return p.provider.DeleteTXTRecord(ctx, p.cred, fqdn, info.Value)
}
