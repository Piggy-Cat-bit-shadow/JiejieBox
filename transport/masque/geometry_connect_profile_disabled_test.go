//go:build with_quic && !http2legacy

package masque

// geometryH2ExtendedConnectTestable mirrors transport/http's h1ExtendedConnectTestable: only the
// http2legacy profile (the shipped/CI tags) carries an HTTP/2 client that can send the
// `:protocol` pseudo-header for extended CONNECT. Without http2legacy the client rejects that
// header before a frame exists (or transport/http compiles extended_connect_disabled.go on
// Go 1.27 without badlinkname, which removes the HTTP/2 tunnel path outright). This test asserts
// an HTTP/2 replacement after the H3 geometry verdict, so it is a proof of that profile's path
// and skips elsewhere; it is not an acceptance relaxation for the shipped profile.
const geometryH2ExtendedConnectTestable = false
