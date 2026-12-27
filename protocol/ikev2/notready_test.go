package ikev2

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"unsafe"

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

func TestEndpointTerminalErrorIsNotTypedNotReady(t *testing.T) {
	client := &extikev2.Client{}
	terminalErr := errors.New("authentication rejected")
	field := reflect.ValueOf(client).Elem().FieldByName("terminalError")
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(terminalErr))
	endpoint := &ClientEndpoint{client: client}
	endpoint.state.Store(&clientState{})
	err := endpoint.waitReady(context.Background())
	if adapter.IsEndpointNotReady(err) {
		t.Fatalf("terminal error was returned as the typed not-ready cause: %v", err)
	}
	if !errors.Is(err, terminalErr) {
		t.Fatalf("terminal error was not surfaced, got %v", err)
	}
}
