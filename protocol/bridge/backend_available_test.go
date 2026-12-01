//go:build linux || darwin || (windows && (amd64 || 386))

package bridge

// bridgeBackendAvailable mirrors the build constraint that decides whether newBackend exists for
// real or is the stub: backend_stub.go compiles this package on every other platform.
const bridgeBackendAvailable = true
