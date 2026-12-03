//go:build !windows

package libbox

import "syscall"

func dup(fd int) (nfd int, err error) {
	return syscall.Dup(fd)
}

// closeDescriptor releases a descriptor this package duplicated. It exists beside dup so the
// external-descriptor ownership rule (handover.go) has one platform-appropriate close primitive.
func closeDescriptor(fd int) error {
	return syscall.Close(fd)
}
