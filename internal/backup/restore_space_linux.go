//go:build linux

package backup

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func checkRestoreSpace(dir string, needed int64) error {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return err
	}
	if st.Bsize <= 0 || !restoreSpaceEnough(uint64(st.Bavail), uint64(st.Bsize), needed, restoreSpaceReserve) {
		return fmt.Errorf("磁盘剩余空间不足，无法安全恢复备份（需预留 %d MiB，另需本次写入空间）", restoreSpaceReserve/(1024*1024))
	}
	return nil
}

// Compare available blocks without overflowing a block-count multiplication.
func restoreSpaceEnough(availableBlocks, blockSize uint64, needed int64, reserve uint64) bool {
	if blockSize == 0 || needed < 0 {
		return false
	}
	required := uint64(needed) + reserve
	blocks := required / blockSize
	if required%blockSize != 0 {
		blocks++
	}
	return availableBlocks >= blocks
}
