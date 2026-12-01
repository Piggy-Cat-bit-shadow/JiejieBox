//go:build !windows

package testport

import "syscall"

// On these platforms the syscall constants carry the real errno values, so the portable three are all
// the classifier needs.
func unavailableIPv6Errnos() []error {
	return []error{
		syscall.EAFNOSUPPORT,
		syscall.EPROTONOSUPPORT,
		syscall.EADDRNOTAVAIL,
	}
}

// RealWinsockErrnos is empty off Windows: there is no synthetic-constant trap to verify.
func RealWinsockErrnos() []error {
	return nil
}
