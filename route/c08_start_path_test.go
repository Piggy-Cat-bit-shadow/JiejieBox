package route

// C-08 on the REAL Start path.
//
// c08_apply_loop_test.go pins the loop contract with a hand-built manager, and reference_pause_test.go
// proves the initial protection is delivered after Start returns. What neither pins is the incident
// itself: an owner whose keeper is held by its own dial path must not hold ReferenceManager.Start.
// This test starts the production manager over the production outbound manager with a keeper parked
// inside SetKeepIdleConnections before Start runs, and requires:
//
//   - Start returns while the keeper is still parked (the regression would block it),
//   - the KEEPER call still happens, with the initial verdict, so nothing was skipped,
//   - teardown still completes after the keeper is released.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// TestC08StartReturnsWhileAKeeperIsParked is the C-08 regression at the Start boundary.
func TestC08StartReturnsWhileAKeeperIsParked(t *testing.T) {
	registry := outbound.NewRegistry()
	outbound.Register[publishKeeperOptions](registry, "publish-test",
		func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, options publishKeeperOptions) (adapter.Outbound, error) {
			options.keeper.tag = tag
			return options.keeper, nil
		})
	manager := outbound.NewManager(registry, nil, "")

	// The parked owner is referenced by a live inbound, so the first eligibility pass must tell it
	// keep=true. It is created BEFORE Start, which is what puts the keeper call on Start's pass.
	parked := &publishKeeper{gate: make(chan struct{}), entered: make(chan struct{})}
	inbound := &publishReferrerInbound{}
	inbound.setReferences("p/x")
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &reuseTestEndpointManager{})
	ctx = service.ContextWith[adapter.InboundManager](ctx, &publishInboundManager{inbound: inbound})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &reuseTestDNSTransportManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})
	require.NoError(t, manager.Create(ctx, nil, log.NewNOPFactory().NewLogger("test"), "p/x", "publish-test",
		&publishKeeperOptions{keeper: parked}))

	reference := NewReferenceManager(ctx, log.NewNOPFactory().NewLogger("reference"), option.Options{})
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())

	var releaseOnce sync.Once
	releaseKeeper := func() { releaseOnce.Do(func() { close(parked.gate) }) }
	t.Cleanup(func() {
		releaseKeeper()
		_ = scope.Close()
	})

	started := make(chan error, 1)
	startedAt := time.Now()
	go func() {
		started <- reference.Start(adapter.StartStateStarted, scope)
	}()

	var startErr error
	select {
	case startErr = <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("ReferenceManager.Start did not return while an owner's keeper was parked; the " +
			"keeper call is back on the synchronous start path")
	}
	startElapsed := time.Since(startedAt)
	require.NoError(t, startErr)

	// The loop must be the goroutine parked in the keeper, not the caller.
	select {
	case <-parked.entered:
	case <-time.After(2 * time.Second):
		t.Fatal("the keeper was never called, so the initial protection was skipped instead of deferred")
	}
	require.Less(t, startElapsed, time.Second,
		"Start took %s while the keeper was parked; it must return before the keeper call completes", startElapsed)

	// Deferred, not skipped: releasing the keeper delivers the initial verdict.
	releaseKeeper()
	require.Eventually(t, func() bool {
		return len(parked.verdictCount()) == 1 && parked.verdictCount()[0]
	}, 2*time.Second, time.Millisecond,
		"the initial protection was never delivered after the keeper was released")
}
