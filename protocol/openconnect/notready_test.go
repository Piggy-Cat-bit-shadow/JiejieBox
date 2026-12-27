package openconnect

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

func TestEndpointNotReadyRefusalIsTyped(t *testing.T) {
	endpoint := &Endpoint{}
	endpoint.state.Store(&clientState{})
	err := endpoint.waitReady(context.Background())
	if !adapter.IsEndpointNotReady(err) {
		t.Fatalf("an immediate ordinary refusal must carry the typed not-ready cause, got %v", err)
	}
}
