//go:build go1.27 && !http2legacy

package trusttunnel

// Go 1.27's x/net/http2 is a wrapper around net/http's ClientConn. Its State() only sets
// Closing/Closed once net/http reports Err()!=nil; a graceful GOAWAY with a live stream is not
// surfaced there. The connection still stops accepting new requests (CanTakeNewRequest is false).
const http2StateReportsGracefulClosing = false
