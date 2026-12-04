//go:build with_quic

package http

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// The HTTP/3 path of this package must be admitted before it dials.
//
// # The seam this covers
//
// HTTP/1.1 and HTTP/2 connections from this package are charged through common/tls, because every
// one of them performs its handshake through that dialer. HTTP/3 does not: acquire() opens a UDP
// socket and calls quic.DialEarlyConn directly, on a connection that is then reused by every
// stream. MASQUE's tunnel (protocol/masque/client.go builds its HTTP client here, and
// transport/masque/client.go calls OpenTunnelWithInfo on it) therefore created its one physical H3
// connection with no process admission at all, while its HTTP/2 sibling was capped.
//
// # Why these tests drive the real constructor and the real dial entry point
//
// The property is "a refused creation never enters the UDP dial, and the permit is released on
// every exit path". Reaching the refusal through NewClientWithTLS + DialContext (the same pair
// protocol/masque uses) keeps the test from re-implementing the seam it is checking, and the
// recording dialer is the independent result: under a saturated gate it must not be called.
//
// # Why the guard is read on the DIAL path
//
// A Box constructs its endpoints BEFORE it constructs the oomkiller service that registers the
// guard (box.go: endpoints, then services). The service registry is a shared mutable value, so the
// endpoint's construction context sees the guard only after the service was built. A guard captured
// at construction would therefore be nil for exactly the endpoint this admission is for; the last
// test pins that the dial path sees a guard registered after the client was built.

const h3AdmissionTestDestination = "example.test:443"

// h3AdmissionDialer stands in for the UDP socket the H3 creation opens. It counts attempts so a
// refusal can be asserted to happen BEFORE the socket, and can block until its context ends so the
// cancel path can be observed while a permit is actually held.
type h3AdmissionDialer struct {
	access  sync.Mutex
	calls   int
	err     error
	started chan struct{}
	block   bool
}

func (d *h3AdmissionDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.access.Lock()
	d.calls++
	started := d.started
	d.access.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if d.block {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if d.err != nil {
		return nil, d.err
	}
	return nil, errors.New("the admission test dialer has no socket")
}

func (d *h3AdmissionDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("the admission test dialer is not a packet dialer")
}

func (d *h3AdmissionDialer) callCount() int {
	d.access.Lock()
	defer d.access.Unlock()
	return d.calls
}

// newH3AdmissionClient goes through the production constructor, so the client under test is the
// object protocol/masque builds. Strict mode isolates the H3 branch: a fallback would otherwise
// dial the TCP dialer and blur which version the assertion is about.
func newH3AdmissionClient(t *testing.T, ctx context.Context, dialer N.Dialer, server option.ServerOptions) *Client {
	t.Helper()
	client, err := NewClientWithTLS(ctx, logger.NOP(), dialer, server,
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		ClientOptions{Version: 3, DisableVersionFallback: true})
	require.NoError(t, err)
	return client
}

// TestH3CreationIsRefusedBeforeTheUDPDial is the red -> green control.
//
// RED on the tree before the fix: the first DialContext below opened the UDP socket and returned a
// dial error while the process budget was saturated (`dialer.calls` was 1 and the error was not
// ErrQueueFull). GREEN after: the creation is refused in constant time, the dialer is never
// reached, and once the slot is released the next creation runs.
func TestH3CreationIsRefusedBeforeTheUDPDial(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 0,
		Wait:  100 * time.Millisecond,
	}, nil)
	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)

	guardCtx := resourceguard.NewContext(context.Background(), guard)
	dialer := &h3AdmissionDialer{err: errors.New("the test dialer refuses the UDP socket")}
	client := newH3AdmissionClient(t, guardCtx, dialer, option.ServerOptions{Server: "127.0.0.1", ServerPort: 443})
	defer client.Close()

	_, err = client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	require.ErrorIs(t, err, resourceguard.ErrQueueFull,
		"an H3 creation ran while the process budget was saturated")
	require.Zero(t, dialer.callCount(), "the UDP socket was opened before admission")

	// Release the slot: the same client must be able to create now.
	held.Release()
	_, err = client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	require.Error(t, err, "after the permit is released the real creation path must run")
	require.Equal(t, 1, dialer.callCount())

	// The counters include the permit this test holds to saturate the gate: requested 3 =
	// held-acquire + refused creation + admitted creation.
	stats := guard.Stats().Gate
	require.EqualValues(t, 3, stats.Requested)
	require.EqualValues(t, 1, stats.Refused)
	require.EqualValues(t, 2, stats.Admitted)
	require.EqualValues(t, 2, stats.Released)
	require.Zero(t, stats.Inflight)
}

// TestH3CreationPermitIsReleasedAfterEveryCreationAndClose is the leak detector: repeated
// create/close cycles must leave the guard exactly at its baseline, with admitted == released.
//
// The creation fails at the UDP dial, which is the path MASQUE takes against a dead address; each
// cycle then closes the client the way the endpoint does. A permit retained by either path would
// show up as Inflight above zero (or as Released below Admitted) after the loop.
func TestH3CreationPermitIsReleasedAfterEveryCreationAndClose(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 0,
		Wait:  time.Second,
	}, nil)
	guardCtx := resourceguard.NewContext(context.Background(), guard)
	const cycles = 8
	for index := 0; index < cycles; index++ {
		dialer := &h3AdmissionDialer{err: errors.New("refused by the test socket")}
		// A distinct destination per cycle keeps the fast-fail policy's per-destination window
		// out of this test: the property under test is the gate's permit, not the rate policy.
		client := newH3AdmissionClient(t, guardCtx, dialer, option.ServerOptions{
			Server:     "127.0.0.1",
			ServerPort: uint16(41000 + index),
		})
		_, err := client.DialContext(guardCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
		require.Error(t, err)
		require.Equal(t, 1, dialer.callCount())
		require.Zero(t, guard.Stats().Gate.Inflight, "cycle %d kept its creation permit", index)
		require.NoError(t, client.Close())
	}
	stats := guard.Stats().Gate
	require.Zero(t, stats.Inflight, "create/close cycles leaked a permit")
	require.EqualValues(t, cycles, stats.Requested)
	require.EqualValues(t, cycles, stats.Admitted)
	require.EqualValues(t, cycles, stats.Released)
	require.Zero(t, stats.Refused)
}

// TestH3CreationPermitIsReleasedWhenTheCreationIsCancelled covers the cancel path while a permit
// is ACTUALLY held: the UDP dial blocks, the caller cancels, and the permit must be released when
// the creation returns the cancellation. This is the path a Box takes on Close/Suspend/network
// change, where the endpoint's context is cancelled under an in-flight CONNECT.
func TestH3CreationPermitIsReleasedWhenTheCreationIsCancelled(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 1,
		Wait:  5 * time.Second,
	}, nil)
	guardCtx := resourceguard.NewContext(context.Background(), guard)
	dialer := &h3AdmissionDialer{started: make(chan struct{}, 1), block: true}
	client := newH3AdmissionClient(t, guardCtx, dialer, option.ServerOptions{Server: "127.0.0.1", ServerPort: 42000})
	defer client.Close()

	ctx, cancel := context.WithCancel(guardCtx)
	done := make(chan error, 1)
	go func() {
		_, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
		done <- err
	}()
	select {
	case <-dialer.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the H3 creation never reached the UDP dial")
	}
	require.Equal(t, 1, guard.Stats().Gate.Inflight,
		"the creation must hold its permit while the UDP dial is in flight")

	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the cancelled H3 creation did not return")
	}
	require.Zero(t, guard.Stats().Gate.Inflight, "the cancelled creation leaked its permit")
	stats := guard.Stats().Gate
	require.EqualValues(t, 1, stats.Admitted)
	require.EqualValues(t, 1, stats.Released)
}

// TestH3AdmissionSeesAGuardRegisteredAfterTheClientWasBuilt pins the ordering fact that makes the
// admission reach MASQUE at all: the Box builds endpoints before the oomkiller service that
// registers the guard, so a guard captured in NewClientWithTLS would be nil for the endpoint this
// seam exists for. Reading it from the DIAL context (the shared service registry) is what makes a
// later registration visible.
func TestH3AdmissionSeesAGuardRegisteredAfterTheClientWasBuilt(t *testing.T) {
	// A registry is present at construction time, exactly as in a Box, but it does not hold a
	// guard yet.
	ctx := service.ContextWithDefaultRegistry(context.Background())
	dialer := &h3AdmissionDialer{err: errors.New("the test dialer refuses the UDP socket")}
	client := newH3AdmissionClient(t, ctx, dialer, option.ServerOptions{Server: "127.0.0.1", ServerPort: 43000})
	defer client.Close()

	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 0,
		Wait:  100 * time.Millisecond,
	}, nil)
	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	// This is what the oomkiller service does during box construction, after the endpoint exists.
	service.MustRegister[*resourceguard.Guard](ctx, guard)

	_, err = client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	require.ErrorIs(t, err, resourceguard.ErrQueueFull,
		"the guard registered after construction was not seen by the dial path")
	require.Zero(t, dialer.callCount(), "the UDP socket was opened before admission")

	held.Release()
	_, err = client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("example.test", 443))
	require.Error(t, err)
	require.Equal(t, 1, dialer.callCount())
	require.Zero(t, guard.Stats().Gate.Inflight)
}
