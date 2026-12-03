//go:build !with_quic

package httpclient

// IsH3GracefulShutdown reports whether err is an HTTP/3 GOAWAY refusal. Without the with_quic
// tag there is no HTTP/3 transport and therefore no such error; the predicate exists so callers
// that classify errors need no build-tag of their own.
func IsH3GracefulShutdown(err error) bool {
	return false
}
