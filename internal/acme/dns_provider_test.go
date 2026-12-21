package acme

import (
	"testing"

	"github.com/fonu/fonu/internal/ddns"
)

func TestValidateDNSCredentialsVolcengine(t *testing.T) {
	if err := validateDNSCredentials("volcengine", ddns.Credentials{Token: "ak", Secret: "sk"}); err != nil {
		t.Fatalf("expected volcengine credentials to pass: %v", err)
	}
}

func TestNewDNSHEDNSProvider(t *testing.T) {
	_, err := newDNSHEDNSProvider(ddns.Credentials{Provider: "dnshe", Token: "key"})
	if err == nil {
		t.Fatal("expected validation error without secret")
	}
	p, err := newDNSHEDNSProvider(ddns.Credentials{Provider: "dnshe", Token: "key", Secret: "sec"})
	if err != nil || p == nil {
		t.Fatalf("provider: %v err=%v", p, err)
	}
}

func TestNewDNSPodDNSProvider(t *testing.T) {
	p, err := newDNSPodDNSProvider(ddns.Credentials{TokenID: "id", Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	if p == nil {
		t.Fatal("expected provider")
	}
}

func TestNewAliDNSDNSProvider(t *testing.T) {
	p, err := newAliDNSDNSProvider(ddns.Credentials{Token: "ak", Secret: "sk"})
	if err != nil {
		t.Fatal(err)
	}
	if p == nil {
		t.Fatal("expected provider")
	}
}

func TestNewTencentCloudDNSProvider(t *testing.T) {
	p, err := newTencentCloudDNSProvider(ddns.Credentials{Token: "id", Secret: "key"})
	if err != nil {
		t.Fatal(err)
	}
	if p == nil {
		t.Fatal("expected provider")
	}
}

func TestNewCloudflareDNSProvider(t *testing.T) {
	p, err := newCloudflareDNSProvider(ddns.Credentials{Token: "token"})
	if err != nil {
		t.Fatal(err)
	}
	if p == nil {
		t.Fatal("expected provider")
	}
}

func TestNewVolcengineDNSProvider(t *testing.T) {
	p, err := newVolcengineDNSProvider(ddns.Credentials{Token: "ak", Secret: "sk"})
	if err != nil {
		t.Fatal(err)
	}
	if p == nil {
		t.Fatal("expected provider")
	}
}

func TestRejectEdgeProviderForDNS01(t *testing.T) {
	for _, provider := range []string{"esa", "edgeone"} {
		cred := ddns.Credentials{Provider: provider, Token: "id", Secret: "secret"}
		if err := validateDNSCredentials(provider, cred); err == nil {
			t.Fatal("edge origin credential validated for ACME")
		}
		if _, err := newDNS01Provider(provider, cred); err == nil {
			t.Fatal("edge origin credential silently fell back to Cloudflare")
		}
	}
}
