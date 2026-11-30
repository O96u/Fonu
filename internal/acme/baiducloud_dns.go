package acme

import (
	"context"

	"github.com/go-acme/lego/v4/challenge"
	"github.com/go-acme/lego/v4/challenge/dns01"

	"github.com/fonu/fonu/internal/ddns"
)

type baiduCloudDNS struct {
	provider *ddns.BaiduCloud
	cred     ddns.Credentials
}

func newBaiduCloudDNSProvider(cred ddns.Credentials) (challenge.Provider, error) {
	if err := cred.Validate("baiducloud"); err != nil {
		return nil, err
	}
	return &baiduCloudDNS{
		provider: ddns.NewBaiduCloud(),
		cred:     cred,
	}, nil
}

func (p *baiduCloudDNS) Present(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	return p.provider.UpsertTXTRecord(context.Background(), p.cred, fqdn, info.Value)
}

func (p *baiduCloudDNS) CleanUp(domain, token, keyAuth string) error {
	info := dns01.GetChallengeInfo(domain, keyAuth)
	fqdn := dns01.UnFqdn(info.EffectiveFQDN)
	return p.provider.DeleteTXTRecord(context.Background(), p.cred, fqdn, info.Value)
}
