//go:build linux && !fonu_openwrt

package backup

const restoreSpaceReserve uint64 = 64 * 1024 * 1024
