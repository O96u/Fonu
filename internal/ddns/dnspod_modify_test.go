package ddns

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestDNSPodModifyExistingRecord(t *testing.T) {
	for _, tc := range []struct {
		name, recordType, oldIP, newIP, recordID, response, wantError string
	}{
		{"A", "A", "192.0.2.1", "192.0.2.2", "9876543210123", `{"status":{"code":"1"}}`, ""},
		{"AAAA", "AAAA", "2001:db8::1", "2001:db8::2", "9876543210124", `{"status":{"code":"1"}}`, ""},
		{"API rejection", "A", "192.0.2.1", "192.0.2.2", "9876543210123", `{"status":{"code":"7","message":"记录编号错误"}}`, "记录编号错误"},
		{"missing ID", "A", "192.0.2.1", "192.0.2.2", "", "", "记录编号为空"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modified := 0
			d := &DNSPod{client: &http.Client{Transport: dnsPodEmptyRecordTransport(func(req *http.Request) (*http.Response, error) {
				if err := req.ParseForm(); err != nil {
					t.Fatal(err)
				}
				var body string
				switch {
				case strings.HasSuffix(req.URL.Path, "Domain.List"):
					body = `{"status":{"code":"1"},"domains":[{"id":123,"name":"mydomain.eu.org"}]}`
				case strings.HasSuffix(req.URL.Path, "Record.List"):
					if req.Form.Get("domain_id") != "123" || req.Form.Get("sub_domain") != "h" {
						t.Fatalf("unexpected record lookup: %v", req.Form)
					}
					body = fmt.Sprintf(`{"status":{"code":"1"},"records":[{"id":%q,"name":"h","type":%q,"value":%q,"line":"默认","ttl":"600"}]}`, tc.recordID, tc.recordType, tc.oldIP)
				case strings.HasSuffix(req.URL.Path, "Record.Modify"):
					modified++
					if req.Method != http.MethodPost {
						t.Errorf("unexpected method: %s", req.Method)
					}
					for key, want := range map[string]string{
						"login_token": "test-id,test-token",
						"format":      "json",
						"domain_id":   "123",
						"record_id":   tc.recordID,
						"sub_domain":  "h",
						"record_type": tc.recordType,
						"record_line": "默认",
						"ttl":         "600",
						"value":       tc.newIP,
					} {
						if got := req.Form.Get(key); got != want {
							t.Errorf("%s = %q, want %q", key, got, want)
						}
					}
					body = tc.response
				default:
					t.Fatalf("unexpected API path: %s", req.URL.Path)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
			})}}
			ctx := context.Background()
			cred := Credentials{TokenID: "test-id", Token: "test-token"}
			zone, host, err := ResolveZoneForFQDN(ctx, func(candidate string) (bool, error) {
				return d.HasZone(ctx, cred, candidate)
			}, "h.mydomain.eu.org")
			if err != nil || zone != "mydomain.eu.org" || host != "h" {
				t.Fatalf("zone=%q host=%q err=%v", zone, host, err)
			}
			current, err := d.GetRecordIP(ctx, cred, zone, host, tc.recordType)
			if err != nil || current != tc.oldIP {
				t.Fatalf("current=%q err=%v", current, err)
			}
			err = d.UpdateRecord(ctx, cred, zone, host, tc.recordType, tc.newIP)
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("expected error containing %q, got %v", tc.wantError, err)
			}
			wantModified := 1
			if tc.recordID == "" {
				wantModified = 0
			}
			if modified != wantModified {
				t.Fatalf("modify calls=%d, want %d", modified, wantModified)
			}
		})
	}
}
