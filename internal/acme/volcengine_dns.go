package acme

import (
	"context"
	"time"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type volcengineDNS struct {
	ctx context.Context
	provider *ddns.Volcengine
	cred     ddns.Credentials
}

func newVolcengineDNSProvider(cred ddns.Credentials, contexts ...context.Context) (challenge.Provider, error) {
	if err := cred.Validate("volcengine"); err != nil {
		return nil, err
	}
	return &volcengineDNS{
		ctx: dnsJobContext(contexts),
		provider: ddns.NewVolcengine(),
		cred:     cred,
	}, nil
}

func (p *volcengineDNS) Present(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
	defer cancel()
	return p.provider.UpsertTXTRecord(ctx, p.cred, fqdn, info.Value)
}

func (p *volcengineDNS) CleanUp(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	// Cleanup must still run after cancellation, with its own bounded deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return p.provider.DeleteTXTRecord(ctx, p.cred, fqdn, info.Value)
}
