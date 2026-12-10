//go:build linux && !fonu_openwrt

package backup

import "testing"

func TestRestoreSpaceBuildReserve(t *testing.T) {
	if restoreSpaceReserve != 64*1024*1024 {
		t.Fatalf("default reserve = %d, want 64 MiB", restoreSpaceReserve)
	}
}
