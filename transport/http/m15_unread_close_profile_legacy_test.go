//go:build !go1.27 || http2legacy

package http

// The owner x/net fork's patched transport is selected on pre-1.27 Go or when
// the shipped profiles request http2legacy.
const m15UnreadCloseBounded = true
