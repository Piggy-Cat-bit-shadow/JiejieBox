//go:build !linux && !darwin && !(windows && (amd64 || 386))

package bridge

// bridgeBackendAvailable is false where newBackend is the stub, so a test may skip instead of
// reporting a missing platform as a failure.
const bridgeBackendAvailable = false
