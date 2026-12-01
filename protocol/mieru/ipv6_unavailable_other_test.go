//go:build !windows

package mieru

import "syscall"

// On these platforms the syscall constants are the real errno values, so the portable three are all
// the classifier needs. See ipv6_unavailable_windows_test.go for the Windows spelling problem.
func ipv6UnavailableErrnos() []error {
	return []error{
		syscall.EAFNOSUPPORT,
		syscall.EPROTONOSUPPORT,
		syscall.EADDRNOTAVAIL,
	}
}
