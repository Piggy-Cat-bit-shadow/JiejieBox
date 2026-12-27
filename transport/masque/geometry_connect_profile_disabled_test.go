//go:build with_quic && !http2legacy && !(go1.27 && badlinkname && tfogo_checklinkname0 && http2stdlibwrap)

package masque

// geometryH2ExtendedConnectTestable is false only where this test's HTTP/2 extended CONNECT path
// is unavailable:
//   - Go 1.27 without badlinkname compiles transport/http/extended_connect_disabled.go, which
//     removes the HTTP/2 tunnel path outright;
//   - Go 1.27 with badlinkname but without http2legacy or the http2stdlibwrap opt-in rejects the
//     `:protocol` pseudo-header in the client before any frame exists (the same build property
//     transport/http's h1ExtendedConnectTestable records).
//
// These profiles cannot run this acceptance; the http2legacy profile and the documented
// http2stdlibwrap opt-in are the two build shapes that can, and they run it.
const geometryH2ExtendedConnectTestable = false

func geometryH2ExtendedConnectReady() bool { return false }
