//go:build linux

package backup

import "testing"

func TestRestoreSpaceThreshold(t *testing.T) {
	const block uint64 = 4096
	const mib uint64 = 1024 * 1024
	for _, tt := range []struct {
		name string
		available uint64
		needed int64
		reserve uint64
		want bool
	}{
		{"openwrt 55 MiB", 55*mib/block, 0, 16*mib, true},
		{"default 55 MiB", 55*mib/block, 0, 64*mib, false},
		{"openwrt exact reserve", 16*mib/block, 0, 16*mib, true},
		{"openwrt below reserve", 16*mib/block-1, 0, 16*mib, false},
		{"openwrt insufficient extraction", 55*mib/block, int64(40*mib), 16*mib, false},
		{"openwrt sufficient extraction", 55*mib/block, int64(39*mib), 16*mib, true},
		{"round up partial block", 16*mib/block, 1, 16*mib, false},
		{"default exact reserve", 64*mib/block, 0, 64*mib, true},
		{"negative write", 64*mib/block, -1, 16*mib, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := restoreSpaceEnough(tt.available, block, tt.needed, tt.reserve); got != tt.want {
				t.Fatalf("restoreSpaceEnough = %v, want %v", got, tt.want)
			}
		})
	}
	if restoreSpaceEnough(100, 0, 0, 16*mib) {
		t.Fatal("zero block size must fail")
	}
}
