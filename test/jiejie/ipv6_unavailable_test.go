package jiejie_test

import (
	"errors"
	"syscall"
)

// ipv6Unavailable reports whether err means this host cannot provide IPv6 at all, which is the only
// condition a fixture may turn into a skip. Address occupation, access denial and unknown failures
// are real failures: a skip there would hide a broken bind behind a green run.
//
// Go's syscall constants on Windows are synthetic, so the real Winsock numbers are listed too - the
// same trap common/dialer/windows_socket_errors.go documents.
func ipv6Unavailable(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range []error{
		syscall.EAFNOSUPPORT,
		syscall.EPROTONOSUPPORT,
		syscall.EADDRNOTAVAIL,
		syscall.Errno(10047),
		syscall.Errno(10043),
		syscall.Errno(10049),
	} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// addressUnavailable reports whether err means the address itself cannot be bound here, which is the
// only condition the self-ACL origin may skip on. Go's syscall.EADDRNOTAVAIL is synthetic on Windows,
// where the operating system reports Winsock 10049 (WSAEADDRNOTAVAIL), so both are listed.
func addressUnavailable(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range []error{syscall.EADDRNOTAVAIL, syscall.Errno(10049)} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
