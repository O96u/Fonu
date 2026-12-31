//go:build fnstore

package acme

import (
	"context"
	"testing"
	"time"

	"github.com/fonu/fonu/internal/certificate"
)

func TestFnStoreRenewalSkipsLegacyTargets(t *testing.T) {
	s, _ := renewalFixture(t)
	now := time.Now()
	row := insertRenewalFixture(t, s, "example.test", "le", now.Add(time.Hour), true)
	row.Renewal = certificate.RenewalState{IssuedAt: &now, Gateway: "pending", Local: "failed", SSH: "pending"}
	row.Export.Enabled = true
	row.Export.Targets = []string{"/tmp"}
	row.Export.SSH.Enabled = true
	reloaded := false
	result, err := s.finishRenewal(context.Background(), row, renewalActions{
		gateway: func(context.Context) error { reloaded = true; return nil },
		deploy: func(context.Context, string, string) error {
			t.Fatal("unexpected external deployment")
			return nil
		},
	})
	if err != nil || !reloaded || result.Renewal.Pending() || result.Renewal.SSH != "skipped" || result.Renewal.Local != "skipped" {
		t.Fatalf("unexpected renewal state %+v, %v", result.Renewal, err)
	}
}
