package adapter

import (
	"context"
	"errors"
	"os"
)

// ErrEndpointNotReady is the cause an endpoint returns with an immediate refusal because its
// tunnel was not up when the operation ran. It is carried by the returned error chain, so a
// later state change (the tunnel becoming ready) cannot rewrite why that attempt failed.
var ErrEndpointNotReady = errors.New("endpoint is not ready yet")

// IsEndpointNotReady reports whether the attempted operation actually returned an immediate
// endpoint-not-ready refusal. It inspects only the error chain, never mutable endpoint state;
// a timeout is not this refusal and wins over a coincidentally joined marker.
func IsEndpointNotReady(err error) bool {
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}
	return errors.Is(err, ErrEndpointNotReady)
}
