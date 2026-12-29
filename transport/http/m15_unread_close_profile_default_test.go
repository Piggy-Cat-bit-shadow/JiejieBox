//go:build go1.27 && !http2legacy

package http

// Go 1.27's default build uses the stdlib wrapper, not the patched legacy
// transport. Keep the original blocked-close characterization for that profile.
const m15UnreadCloseBounded = false
