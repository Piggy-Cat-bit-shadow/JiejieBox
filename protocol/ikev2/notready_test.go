package ikev2

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	extikev2 "github.com/sagernet/sing-ikev2"
)

func TestEndpointNotReadyRefusalIsTyped(t *testing.T) {
	endpoint := &ClientEndpoint{client: &extikev2.Client{}}
	endpoint.state.Store(&clientState{})
	err := endpoint.waitReady(context.Background())
	if !adapter.IsEndpointNotReady(err) {
		t.Fatalf("an immediate ordinary refusal must carry the typed not-ready cause, got %v", err)
	}
}
