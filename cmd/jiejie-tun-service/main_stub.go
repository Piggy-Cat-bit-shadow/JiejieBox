//go:build !darwin

// Command jiejie-tun-service is the privileged macOS half of the certificate-free
// native-TUN prototype; see main.go for the Darwin implementation.
//
// This stub exists so `go build ./...` and the cross-platform vet pass: the
// product is macOS-only (utun, launchd, LOCAL_PEERCRED), and a build for another
// platform gets a clear answer instead of a package that silently disappears.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "jiejie-tun-service: this binary is macOS-only")
	os.Exit(2)
}
