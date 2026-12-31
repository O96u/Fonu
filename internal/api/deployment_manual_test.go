//go:build fnstore

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFnStoreRoutesAndInlineDeployment(t *testing.T) {
	r := &Router{}
	r.registerDeploymentRoutes(func(pattern string, _ http.HandlerFunc) {
		t.Fatalf("unexpected store route %s", pattern)
	})
	h := &CertHandler{}
	for _, handler := range []http.HandlerFunc{h.Apply, h.Import, h.Update} {
		for _, body := range []string{
			`{"export":{"ssh":{"password":"fixture"}}}`,
			`{"export":{"ssh":{"private_key":"fixture","private_key_passphrase":"fixture"}}}`,
			`{"export":{"enabled":true,"targets":["/tmp"],"on_change_shell":"fixture"}}`,
		} {
			req := httptest.NewRequest("POST", "/api/certificates", strings.NewReader(body))
			req.SetPathValue("domain", "example.test")
			res := httptest.NewRecorder()
			handler(res, req)
			if res.Code != http.StatusBadRequest || strings.Contains(res.Body.String(), "fixture") {
				t.Fatalf("unexpected response %d %s", res.Code, res.Body)
			}
		}
	}
}
