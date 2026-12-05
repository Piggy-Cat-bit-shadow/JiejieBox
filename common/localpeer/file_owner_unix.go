//go:build unix

package localpeer

import (
	"os"
	"syscall"
)

// fileOwner returns the uid that owns info, when the platform reports one.
func fileOwner(info os.FileInfo) (uint32, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return stat.Uid, true
}
