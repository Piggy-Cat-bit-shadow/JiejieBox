//go:build windows

package localpeer

import "os"

// recordPermissionsSafe: on Windows the file's DACL, not the POSIX mode bits Go
// reports, is the boundary. The owner record is a macOS/Linux trust anchor; the
// Windows daemon authenticates its named pipe by the peer's token instead.
func recordPermissionsSafe(os.FileMode) bool {
	return true
}
