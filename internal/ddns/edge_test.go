package ddns

import (
	"context"
	"errors"
	esa "github.com/alibabacloud-go/esa-20240910/v2/client"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestESAOriginPreservesOtherAddresses(t *testing.T) {
	p := newEdgeProvider("esa")
	var writes []string
	p.origins["a.example.org"] = &edgeOrigin{[]string{"1.1.1.1", "8.8.4.4", "2001:db8::1"}, func(_ context.Context, v string) error {
		writes = append(writes, v)
		if len(writes) == 1 {
			return errors.New("failed")
		}
		return nil
	}}
	update := func(k, v string) error { return p.UpdateRecord(t.Context(), Credentials{}, "example.org", "a", k, v) }
	if update("A", "8.8.8.8") == nil {
		t.Fatal("missing error")
	}
	for _, v := range []string{"8.8.8.8", "8.8.8.8"} {
		if err := update("A", v); err != nil {
			t.Fatal(err)
		}
	}
	if err := update("AAAA", "2001:db8::2"); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 3 || writes[2] != "8.8.8.8,8.8.4.4,2001:db8::2" {
		t.Fatal(writes)
	}
}

func TestEdgeOneRefusesUnsafeReplacement(t *testing.T) {
	for _, origin := range []string{"example.net", "2001:db8::1"} {
		p := newEdgeProvider("edgeone")
		p.origins["example.org"] = &edgeOrigin{[]string{origin}, func(context.Context, string) error { t.Fatal("unexpected write"); return nil }}
		if err := p.UpdateRecord(t.Context(), Credentials{}, "example.org", "@", "A", "8.8.8.8"); err == nil {
			t.Fatal(origin)
		}
	}
}

func TestOriginScheduledSkip(t *testing.T) {
	cfg := Config{IPv4Enabled: true, DomainRecords: []DomainRecord{{Domain: "example.org", IPv4: "8.8.8.8", OriginKnown: true, Status: "ok"}}}
	for _, v := range []string{"8.8.8.8", "", "1.1.1.1"} {
		if _, ok := unchangedOrigin(cfg, "example.org", v, ""); ok != (v == "8.8.8.8") {
			t.Fatal(v)
		}
	}
	cfg.DomainRecords[0].Status = "error"
	if _, ok := unchangedOrigin(cfg, "example.org", "8.8.8.8", ""); ok {
		t.Fatal("failed sync must retry")
	}
}

func TestEdgeOneAPI(t *testing.T) {
	old := common.DefaultHttpClient
	t.Cleanup(func() { common.DefaultHttpClient = old })
	calls := 0
	common.DefaultHttpClient = &http.Client{Transport: aliACMETestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(req.Body)
		var data string
		switch req.Header.Get("X-TC-Action") {
		case "DescribeZones":
			data = `{"Zones":[{"ZoneName":"example.org","ZoneId":"zone-1"}]}`
		case "DescribeAccelerationDomains":
			data = `{"AccelerationDomains":[{"DomainName":"a.example.org","ZoneId":"zone-1","OriginDetail":{"OriginType":"IP_DOMAIN","Origin":"1.1.1.1","HostHeader":"a.example.org"}}]}`
		case "ModifyAccelerationDomain":
			for _, key := range []string{"HostHeader", "8.8.8.8", "zone-1", "a.example.org"} {
				if !strings.Contains(string(body), key) {
					t.Fatal(string(body))
				}
			}
			data = "{}"
		default:
			t.Fatal("unknown action")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"Response":` + data + "}"))}, nil
	})}
	p := newEdgeProvider("edgeone")
	c := Credentials{Token: "id", Secret: "secret"}
	got, err := p.GetRecordIP(t.Context(), c, "example.org", "a", "A")
	if err != nil || got != "1.1.1.1" {
		t.Fatal(got, err)
	}
	if err = p.UpdateRecord(t.Context(), c, "example.org", "a", "A", "8.8.8.8"); err != nil || calls != 3 {
		t.Fatal(err, calls)
	}
}

func TestOriginDiscovery(t *testing.T) {
	old := common.DefaultHttpClient
	t.Cleanup(func() { common.DefaultHttpClient = old })
	calls := 0
	common.DefaultHttpClient = &http.Client{Transport: aliACMETestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		body, _ := io.ReadAll(req.Body)
		var data string
		switch calls {
		case 1:
			data = `{"TotalCount":1,"Zones":[{"ZoneId":"zone-1"}]}`
		case 2:
			data = `{"TotalCount":3,"AccelerationDomains":[{"DomainName":"a.example.org","ZoneId":"zone-1","OriginDetail":{"OriginType":"IP_DOMAIN","Origin":"backend.example.org"}},{"DomainName":"b.example.org","ZoneId":"zone-1","OriginDetail":{"OriginType":"ORIGIN_GROUP","Origin":"1.2.3.4"}}]}`
		case 3:
			if !strings.Contains(string(body), `"Offset":2`) {
				t.Fatal(string(body))
			}
			data = `{"TotalCount":3,"AccelerationDomains":[{"DomainName":"c.example.org","ZoneId":"zone-1","OriginDetail":{"OriginType":"IP_DOMAIN","Origin":"2001:db8::1"}}]}`
		default:
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"Response":` + data + "}"))}, nil
	})}
	got, err := new(Service).TestWithOrigins(t.Context(), TestInput{Provider: "edgeone", APIToken: "id", APISecret: "secret"})
	if err != nil || len(got) != 3 || got[0].Reason == "" || got[1].Reason == "" || got[2].Domain != "c.example.org" || got[2].IP != "2001:db8::1" || !got[2].IPv6 {
		t.Fatal(got, err)
	}
}

func TestESAOriginChoices(t *testing.T) {
	r := &esa.ListRecordsResponseBodyRecords{RecordId: dara.Int64(1), RecordType: dara.String("A/AAAA"), Data: &esa.ListRecordsResponseBodyRecordsData{}, Proxied: dara.Bool(false)}
	if isESAOrigin(r) {
		t.Fatal("ordinary DNS record")
	}
	r.Proxied = dara.Bool(true)
	if !isESAOrigin(r) {
		t.Fatal("expected proxied origin")
	}
	choices := map[string]OriginChoice{}
	addChoice(choices, "a.example.org", "1.1.1.1,2001:db8::1", "")
	if !choices["a.example.org"].IPv4 || !choices["a.example.org"].IPv6 {
		t.Fatal("missing dual stack choice")
	}
	addChoice(choices, "a.example.org", "8.8.8.8", "")
	if choices["a.example.org"].Reason == "" {
		t.Fatal("ambiguous choice")
	}
}

func TestEdgeSyncOnlyExistingFamilies(t *testing.T) {
	for _, tc := range []struct {
		provider string
		ips      []string
		want     string
	}{
		{"esa", []string{"1.1.1.1", "8.8.4.4"}, "8.8.8.8,8.8.4.4"},
		{"edgeone", []string{"2606:4700::1001"}, "2606:4700::1111"},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			p := newEdgeProvider(tc.provider)
			var writes []string
			p.origins["nas.example.com"] = &edgeOrigin{tc.ips, func(_ context.Context, value string) error {
				writes = append(writes, value)
				return nil
			}}
			cfg := Config{Provider: tc.provider, IPv4Enabled: true, IPv6Enabled: true}
			got, _, successes, err := syncRecordFamilies(t.Context(), p, Credentials{}, "example.com", "nas", "nas.example.com", cfg, "8.8.8.8", "2606:4700::1111", slog.Default())
			if err != nil || !got.OriginKnown || successes != 1 || len(writes) != 1 || writes[0] != tc.want {
				t.Fatalf("result=%+v successful=%d writes=%v err=%v", got, successes, writes, err)
			}
			cfg.DomainRecords = []DomainRecord{got}
			if _, ok := unchangedOrigin(cfg, got.Domain, "8.8.8.8", "2606:4700::1111"); !ok {
				t.Fatal("unchanged mixed-family task should skip provider call")
			}
			// The opposite address family must never be appended by an explicit write.
			if got.IPv4 != "" {
				err = p.UpdateRecord(t.Context(), Credentials{}, "example.com", "nas", "AAAA", "2606:4700::1111")
			} else {
				err = p.UpdateRecord(t.Context(), Credentials{}, "example.com", "nas", "A", "8.8.8.8")
			}
			if err == nil || len(writes) != 1 {
				t.Fatal("missing address family was added")
			}
		})
	}
}
