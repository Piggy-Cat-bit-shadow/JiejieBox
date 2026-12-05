//go:build !windows

package localpeer

import "os"

// recordPermissionsSafe reports whether the record's POSIX mode lets only its
// owner read or write it.
func recordPermissionsSafe(mode os.FileMode) bool {
	return mode.Perm()&0o077 == 0
}
