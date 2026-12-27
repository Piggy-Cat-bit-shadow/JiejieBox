//go:build with_quic && http2legacy

package masque

// geometryH2ExtendedConnectTestable is true in the http2legacy profile carried by
// release/DEFAULT_BUILD_TAGS* and the verify.yml with_quic step. The HTTP/2 replacement
// assertion of the H3 geometry test runs there.
const geometryH2ExtendedConnectTestable = true

// geometryH2ExtendedConnectReady: the legacy x/net HTTP/2 path is enabled by the build tags
// themselves and needs no runtime GODEBUG switch for the test's net/http server.
func geometryH2ExtendedConnectReady() bool { return true }
