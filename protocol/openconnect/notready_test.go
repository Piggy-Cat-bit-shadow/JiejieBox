package openconnect

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	endpointpkg "github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/lxready"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/group"
	openconnect "github.com/sagernet/sing-openconnect"
	N "github.com/sagernet/sing/common/network"
)

func TestEndpointNotReadyRefusalIsTyped(t *testing.T) {
	endpoint := &Endpoint{}
	endpoint.state.Store(&clientState{})
	err := endpoint.waitReady(context.Background())
	if !adapter.IsEndpointNotReady(err) {
		t.Fatalf("an immediate ordinary refusal must carry the typed not-ready cause, got %v", err)
	}
}

func newTerminalTestEndpoint() *Endpoint {
	endpoint := &Endpoint{client: &openconnect.Client{}}
	endpoint.endpointBase.Adapter = endpointpkg.NewAdapter(C.TypeOpenConnect, "terminal-openconnect",
		[]string{N.NetworkTCP, N.NetworkUDP}, nil)
	endpoint.logger = log.NewNOPFactory().NewLogger("openconnect")
	endpoint.state.Store(&clientState{started: true, tunnelConfigured: true})
	endpoint.statusAccess.Lock()
	endpoint.terminalError = "gateway returned 401 authentication rejected"
	endpoint.statusAccess.Unlock()
	return endpoint
}

func TestEndpointTerminalErrorIsNotTypedNotReady(t *testing.T) {
	// With R2-62 the ordinary path first enters the bring-up window. Expire it
	// here so this test observes the terminal error from the refusal tail; the
	// zero-value sing-openconnect client is not a WaitEndpointReady fixture.
	timeout := lxready.Timeout
	lxready.Timeout = 0
	t.Cleanup(func() { lxready.Timeout = timeout })
	endpoint := newTerminalTestEndpoint()
	err := endpoint.waitReady(context.Background())
	if adapter.IsEndpointNotReady(err) {
		t.Fatalf("terminal error was returned as the typed not-ready cause: %v", err)
	}
	if err == nil || !strings.Contains(err.Error(), "401 authentication rejected") {
		t.Fatalf("terminal error was not surfaced, got %v", err)
	}
}

func TestEndpointTerminalErrorInvalidatesURLTestHealth(t *testing.T) {
	const link = "https://probe.example/generate_204"
	endpoint := newTerminalTestEndpoint()
	storage := urltest.NewHistoryStorage()
	scope, err := urltest.NewMeasurementScope(link, nil)
	if err != nil {
		t.Fatal(err)
	}
	storage.StoreHealthHistory(endpoint.Tag(), scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})

	results := group.URLTestOutbounds(context.Background(), nil, storage, log.NewNOPFactory().NewLogger("urltest"),
		[]adapter.Outbound{endpoint}, link, 0, true)
	if len(results) != 0 {
		t.Fatalf("terminal-error probe produced a result: %v", results)
	}
	if storage.LoadURLTestHistoryFor(endpoint.Tag(), scope) != nil {
		t.Fatal("terminal auth error retained stale health")
	}
	if _, loaded := storage.LoadDisplayResultFor(endpoint.Tag(), scope); !loaded {
		t.Fatal("terminal auth error did not record a display failure")
	}
}
