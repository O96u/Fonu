package publicip

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNetworkConfigValidation(t *testing.T) {
	cfg := DefaultNetworkConfig()
	if err := cfg.Validate(); err != nil { t.Fatal(err) }
	cfg.IPv4Sources[0] = "file:///etc/passwd"
	if err := cfg.Validate(); err == nil { t.Fatal("invalid scheme accepted") }
	if DefaultNetworkConfig().IPv4Sources[0] == cfg.IPv4Sources[0] { t.Fatal("defaults mutated") }
	cfg = DefaultNetworkConfig()
	cfg.PublicDNS = "unknown"
	if err := cfg.Validate(); err == nil { t.Fatal("unknown DNS accepted") }
	cfg = DefaultNetworkConfig()
	cfg.IPv6Sources = nil
	if err := cfg.Validate(); err == nil { t.Fatal("empty sources accepted") }
}

func TestDetectWithConfigUsesCustomSources(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" { http.Error(w, "fail", http.StatusServiceUnavailable); return }
		_, _ = w.Write([]byte("8.8.4.4\n"))
	}))
	defer server.Close()
	cfg := NetworkConfig{IPv4Sources: []string{server.URL+"/fail",server.URL}, IPv6Sources: []string{server.URL}, PublicDNS:"system"}
	v4, v6, err := DetectWithConfig(context.Background(),cfg)
	if err != nil || v4 != "8.8.4.4" || v6 != "" { t.Fatalf("custom probes: %q %q %v", v4,v6,err) }
}

func TestProbeFeedbackPartial(t *testing.T) {
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte("8.8.4.4"))}))
 defer server.Close()
 cfg:=NetworkConfig{IPv4Sources:[]string{server.URL},IPv6Sources:[]string{server.URL},PublicDNS:"system"}
 result,err:=ProbeWithConfig(context.Background(),cfg)
 if err!=nil||result.IPv4!="8.8.4.4"||result.IPv4Error!=""||result.IPv6!=""||result.IPv6Error==""{t.Fatalf("unexpected result: %+v %v",result,err)}
}
