//go:build linux && fonu_openwrt

package backup

import "testing"

func TestRestoreSpaceBuildReserve(t *testing.T) {
	if restoreSpaceReserve != 16*1024*1024 {
		t.Fatalf("OpenWrt reserve = %d, want 16 MiB", restoreSpaceReserve)
	}
}
