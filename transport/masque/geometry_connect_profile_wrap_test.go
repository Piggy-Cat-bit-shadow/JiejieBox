//go:build with_quic && go1.27 && !http2legacy && badlinkname && tfogo_checklinkname0 && http2stdlibwrap

package masque

import (
	"os"
	"strings"
)

// geometryH2ExtendedConnectTestable is true for the repository's opt-in Go 1.27 stdlib HTTP/2
// wrap: transport/http compiles client_h2_wrap.go and extended_connect_go127.go, which is the
// other build shape that can actually carry extended CONNECT. This path is not shipped, but it
// is supported and its test must run, not be skipped like the unavailable profiles.
const geometryH2ExtendedConnectTestable = true

// geometryH2ExtendedConnectReady reports whether the test's net/http server has extended CONNECT
// enabled. The Go 1.27 stdlib wrap reads the http2xconnect GODEBUG at process start; without it
// the server does not advertise the capability and the client falls back to HTTP/1.1, so the
// test is inapplicable until it is set. Match the toolchain's own lookup exactly: it tests
// whether the GODEBUG value CONTAINS "http2xconnect=1", not a parsed last-wins setting, so
// "http2xconnect=1,http2xconnect=0" still enables the server and must run the test.
func geometryH2ExtendedConnectReady() bool {
	return strings.Contains(os.Getenv("GODEBUG"), "http2xconnect=1")
}
