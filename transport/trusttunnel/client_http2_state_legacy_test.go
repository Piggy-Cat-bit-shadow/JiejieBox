//go:build !go1.27 || http2legacy

package trusttunnel

// x/net/http2's own ClientConn reports a graceful GOAWAY as
// ClientConnState{Closing: true, Closed: false} while accepted streams keep running.
const http2StateReportsGracefulClosing = true
