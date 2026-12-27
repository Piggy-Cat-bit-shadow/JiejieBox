package sstp

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"unsafe"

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

func TestEndpointTerminalErrorIsNotTypedNotReady(t *testing.T) {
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
