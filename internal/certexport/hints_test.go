//go:build !fnstore

package certexport

import (
	"reflect"
	"testing"

	"github.com/fonu/fonu/internal/config"
)

func TestSuggestExportTargetsOnlyAuthorizedDirectories(t *testing.T) {
	accessible := []string{"/vol1/1000/certificates", "/vol1/1000/certificates/", "relative", "/", "", "/vol2/export"}
	want := []string{"/vol1/1000/certificates", "/vol2/export"}
	if got := suggestExportTargets(accessible); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPathHintsForFNOS(t *testing.T) {
	t.Setenv("TRIM_PKGVAR", "/var/apps/fonu/var")
	t.Setenv("TRIM_DATA_SHARE_PATHS", "/vol1/@appshare/fonu/certs:/vol1/@appshare/fonu/www")
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	cfg := config.Config{DataDir: t.TempDir()}
	h := PathHintsFor(cfg)
	if h.DeployKind != "fnos" {
		t.Fatalf("deploy kind %q", h.DeployKind)
	}
	if len(h.SuggestedExportTargets) != 0 {
		t.Fatalf("unexpected legacy share recommendations: %v", h.SuggestedExportTargets)
	}
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "/vol1/1000/my-certs:/vol1/1000/my-certs/")
	h = PathHintsFor(cfg)
	if !reflect.DeepEqual(h.SuggestedExportTargets, []string{"/vol1/1000/my-certs"}) {
		t.Fatalf("unexpected authorized paths: %v", h.SuggestedExportTargets)
	}
	// An explicitly authorized legacy location remains a valid choice.
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "/vol1/@appshare/fonu/certs")
	h = PathHintsFor(cfg)
	if !reflect.DeepEqual(h.SuggestedExportTargets, []string{"/vol1/@appshare/fonu/certs"}) {
		t.Fatalf("explicit legacy authorization was lost: %v", h.SuggestedExportTargets)
	}
}
