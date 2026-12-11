//go:build !http2legacy

package http

// h1ExtendedConnectTestable says whether this build carries the `:protocol` pseudo-header through
// the HTTP/2 client. Without `http2legacy` the header name is validated before a frame is written,
// so the extended-CONNECT case cannot run here; it skips with that reason. See the legacy file for
// the other half.
const h1ExtendedConnectTestable = false
