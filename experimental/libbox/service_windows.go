package libbox

import "os"

func dup(fd int) (nfd int, err error) {
	return 0, os.ErrInvalid
}

// closeDescriptor releases a descriptor this package duplicated. Windows has no descriptor for
// dup to duplicate - the platform interface hands the TUN over through a different mechanism - so
// there is nothing to close, and the error mirrors dup's instead of reporting a close that did not
// happen.
func closeDescriptor(fd int) error {
	return os.ErrInvalid
}
