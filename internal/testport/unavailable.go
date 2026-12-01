// Package testport holds test-only helpers for socket ports. Nothing here ships: the package is
// imported exclusively from _test files.
package testport

import "errors"

// IPv6Unavailable reports whether err means the platform cannot provide IPv6 sockets at all, which is
// the only condition a test may turn into a skip. Address occupation, access denial, resource
// exhaustion and unknown failures are real failures: a fixture that skips them hides a broken bind
// behind a green run.
//
// Go's syscall constants on Windows are synthetic (APPLICATION_ERROR+iota), so they never equal the
// numbers Winsock returns; the platform files add the real WSA codes. The same trap is documented in
// common/dialer/windows_socket_errors.go.
func IPv6Unavailable(err error) bool {
	if err == nil {
		return false
	}
	for _, target := range unavailableIPv6Errnos() {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
