//go:build linux && fonu_openwrt

package backup

// Native OpenWrt/ImmortalWrt packages need a smaller reserve on limited overlays.
const restoreSpaceReserve uint64 = 16 * 1024 * 1024
