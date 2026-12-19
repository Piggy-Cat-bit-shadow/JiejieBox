//go:build with_quic

package masque

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

func newWithdrawalReadyFixture(handler ClientHandler) (*Client, *clientSession) {
	ctx, cancel := context.WithCancelCause(context.Background())
	client := &Client{handler: handler, stateUpdated: make(chan struct{})}
	current := &clientSession{
		client:        client,
		session:       &session{ctx: ctx, cancel: cancel},
		ready:         true,
		configuration: Configuration{Address: []netip.Prefix{netip.MustParsePrefix("10.9.0.2/32")}},
	}
	current.publishStateLocked()
	client.current = current
	return client, current
}

// An address withdrawal stops Ready before the synchronous handler sees it.
// If the handler then fails, the generation must not become Ready again with
// an empty published address while the old device state could not be removed.
func TestAddressWithdrawalHandlerErrorMustNotLeaveReady(t *testing.T) {
	handler := &setupTestConfigurationHandler{failCall: func(int, Configuration) error {
		return errors.New("injected handler failure")
	}}
	client, current := newWithdrawalReadyFixture(handler)
	if err := current.setAddresses(nil); err == nil {
		t.Fatal("expected the injected withdrawal error")
	}
	if current.ready || current.loadState().ready || client.Ready() {
		t.Fatalf("failed address withdrawal left session ready (ready=%v state.ready=%v addresses=%v timer=%v)",
			current.ready, current.loadState().ready, current.configuration.Address, current.setupTimer != nil)
	}
}

func TestAddressWithdrawalNotReadyDuringHandler(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	first := true
	handler := &setupTestConfigurationHandler{hook: func(_ int, _ Configuration) error {
		if first {
			first = false
			close(entered)
			<-release
		}
		return nil
	}}
	client, current := newWithdrawalReadyFixture(handler)
	done := make(chan error, 1)
	go func() { done <- current.setAddresses(nil) }()
	<-entered
	readyDuring := client.Ready()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if readyDuring {
		t.Fatal("client reports Ready while handler is applying an address withdrawal")
	}
}
