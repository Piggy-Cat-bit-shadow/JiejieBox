//go:build !windows

package powerreport

import "os"

func currentProcessID() uint32 {
	return uint32(os.Getpid())
}
