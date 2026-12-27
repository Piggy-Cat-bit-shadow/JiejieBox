package openvpn

import (
	"context"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

func TestEndpointNotReadyRefusalIsTyped(t *testing.T) {
	endpoint := &ClientEndpoint{}
	endpoint.state.Store(&clientState{})
	err := endpoint.waitReady(context.Background())
	if !adapter.IsEndpointNotReady(err) {
		t.Fatalf("an immediate ordinary refusal must carry the typed not-ready cause, got %v", err)
	}
}

func TestEndpointTerminalErrorIsNotTypedNotReady(t *testing.T) {
	endpoint := &ClientEndpoint{}
	endpoint.state.Store(&clientState{started: true})
	endpoint.statusAccess.Lock()
	endpoint.terminalError = "authentication rejected"
	endpoint.statusAccess.Unlock()
	err := endpoint.waitReady(context.Background())
	if adapter.IsEndpointNotReady(err) {
		t.Fatalf("terminal error was returned as the typed not-ready cause: %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "authentication rejected") {
		t.Fatalf("terminal error was not surfaced, got %v", err)
	}
}
