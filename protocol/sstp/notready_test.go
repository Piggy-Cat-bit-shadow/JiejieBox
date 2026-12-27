package sstp

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	extsstp "github.com/sagernet/sing-sstp"
)

func TestEndpointNotReadyRefusalIsTyped(t *testing.T) {
	endpoint := &ClientEndpoint{client: &extsstp.Client{}}
	err := endpoint.waitForTunnel(context.Background())
	if !adapter.IsEndpointNotReady(err) {
		t.Fatalf("an immediate ordinary refusal must carry the typed not-ready cause, got %v", err)
	}
}
