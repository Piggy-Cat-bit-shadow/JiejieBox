package adapter

import (
	"context"
	"errors"
	"testing"
)

func TestIsEndpointNotReadyRequiresTypedCause(t *testing.T) {
	if IsEndpointNotReady(nil) {
		t.Fatal("nil is not a not-ready refusal")
	}
	if IsEndpointNotReady(errors.New("endpoint is not ready yet")) {
		t.Fatal("error text must not classify a refusal")
	}
	if !IsEndpointNotReady(ErrEndpointNotReady) {
		t.Fatal("the typed not-ready cause was not recognised")
	}
	if !IsEndpointNotReady(errors.Join(errors.New("dial failed"), ErrEndpointNotReady)) {
		t.Fatal("a wrapped typed cause was not recognised")
	}
	if IsEndpointNotReady(errors.Join(ErrEndpointNotReady, context.DeadlineExceeded)) {
		t.Fatal("a timeout must remain a measured failure, not a not-ready refusal")
	}
}
