//go:build http2legacy

package http

// h1ExtendedConnectTestable says whether this build carries the `:protocol` pseudo-header through
// the HTTP/2 client. The shipped profile does: `release/DEFAULT_BUILD_TAGS` includes `http2legacy`,
// and that path passes the header to x/net's transport unchanged. A profile without it validates
// header names first and rejects the pseudo-header before any frame exists, which is a property of
// the build rather than of the behaviour under test - so the extended-CONNECT case may skip there,
// and only there.
const h1ExtendedConnectTestable = true
