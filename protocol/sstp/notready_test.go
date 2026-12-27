package sstp

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"unsafe"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxready"
	extsstp "github.com/sagernet/sing-sstp"
)

func expireBringUpWindowForR2R62(t *testing.T) {
	t.Helper()
	// With R2-62 the ordinary path first enters the bring-up window. A
	// zero-value sing-sstp client cannot answer WaitEndpointReady, so these
	// refusal-cause fixtures use an already-expired window to reach the
	// R254 refusal tail without starting a tunnel.
	timeout := lxready.Timeout
	lxready.Timeout = 0
	t.Cleanup(func() { lxready.Timeout = timeout })
}

func TestEndpointNotReadyRefusalIsTyped(t *testing.T) {
	expireBringUpWindowForR2R62(t)
	endpoint := &ClientEndpoint{client: &extsstp.Client{}}
	err := endpoint.waitForTunnel(context.Background())
	if !adapter.IsEndpointNotReady(err) {
		t.Fatalf("an immediate ordinary refusal must carry the typed not-ready cause, got %v", err)
	}
}

func TestEndpointTerminalErrorIsNotTypedNotReady(t *testing.T) {
	expireBringUpWindowForR2R62(t)
	client := &extsstp.Client{}
	terminalErr := errors.New("authentication rejected")
	status := client.Status()
	status.TerminalError = terminalErr
	field := reflect.ValueOf(client).Elem().FieldByName("status")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(status))
	endpoint := &ClientEndpoint{client: client}
	err := endpoint.waitForTunnel(context.Background())
	if adapter.IsEndpointNotReady(err) {
		t.Fatalf("terminal error was returned as the typed not-ready cause: %v", err)
	}
	if !errors.Is(err, terminalErr) {
		t.Fatalf("terminal error was not surfaced, got %v", err)
	}
}
