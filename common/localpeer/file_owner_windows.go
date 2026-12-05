//go:build windows

package localpeer

import "os"

// fileOwner is not available on Windows. The owner record is a UNIX-socket trust
// anchor; the Windows daemon authenticates its named pipe by the peer's token
// instead (experimental/boxdd/user_token_windows.go).
func fileOwner(os.FileInfo) (uint32, bool) {
	return 0, false
}
