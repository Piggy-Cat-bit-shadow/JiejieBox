//go:build windows

package testport

import (
	"syscall"
)

// The real Winsock numbers behind the three errors that mean "no IPv6 here". Go's syscall constants
// are synthetic on Windows, so both spellings are needed.
const (
	wsaEAFNOSUPPORT    = syscall.Errno(10047)
	wsaEPROTONOSUPPORT = syscall.Errno(10043)
	wsaEADDRNOTAVAIL   = syscall.Errno(10049)
)

func unavailableIPv6Errnos() []error {
	return []error{
		syscall.EAFNOSUPPORT,
		syscall.EPROTONOSUPPORT,
		syscall.EADDRNOTAVAIL,
		wsaEAFNOSUPPORT,
		wsaEPROTONOSUPPORT,
		wsaEADDRNOTAVAIL,
	}
}

// RealWinsockErrnos exposes the three real WSA codes so a test can check the classifier against the
// numbers the operating system actually produces.
func RealWinsockErrnos() []error {
	return []error{wsaEAFNOSUPPORT, wsaEPROTONOSUPPORT, wsaEADDRNOTAVAIL}
}
