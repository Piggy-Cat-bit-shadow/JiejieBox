package httpclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

var errManagedTransportReferenceDial = errors.New("managed transport reference test dial")

type managedTransportReferenceOutbound struct {
	dials       atomic.Int32
	entered     chan struct{}
	enteredOnce sync.Once
	finish      <-chan struct{}
}

func (o *managedTransportReferenceOutbound) Type() string           { return "reference-test" }
func (o *managedTransportReferenceOutbound) Tag() string            { return "reference-test" }
func (o *managedTransportReferenceOutbound) Network() []string      { return []string{"tcp"} }
func (o *managedTransportReferenceOutbound) Dependencies() []string { return nil }
func (o *managedTransportReferenceOutbound) Close() error           { return nil }

func (o *managedTransportReferenceOutbound) DialContext(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
	o.dials.Add(1)
	if o.entered != nil {
		o.enteredOnce.Do(func() { close(o.entered) })
	}
	if o.finish != nil {
		select {
		case <-o.finish:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, errManagedTransportReferenceDial
}

func (o *managedTransportReferenceOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errManagedTransportReferenceDial
}

// managedTransportReferenceManager models the reference lease the real outbound manager hands to
// a resolved DetourDialer: one persistent cache lease and one hand-off lease per active call.
type managedTransportReferenceManager struct {
	adapter.OutboundManager
	object adapter.Outbound

	access   sync.Mutex
	refs     int
	leases   int
	releases int
	closed   bool
}

func (m *managedTransportReferenceManager) Outbound(tag string) (adapter.Outbound, bool) {
	return m.object, tag == m.object.Tag()
}

func (m *managedTransportReferenceManager) Default() adapter.Outbound {
	return m.object
}

func (m *managedTransportReferenceManager) AcquireOutbound(object adapter.Outbound) (func(), bool) {
	return m.acquire(object)
}

func (m *managedTransportReferenceManager) AcquireOutboundReference(object adapter.Outbound) (func(), bool) {
	return m.acquire(object)
}

func (m *managedTransportReferenceManager) acquire(object adapter.Outbound) (func(), bool) {
	m.access.Lock()
	if object != m.object || m.closed {
		m.access.Unlock()
		return func() {}, false
	}
	m.refs++
	m.leases++
	m.access.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.access.Lock()
			m.refs--
			m.releases++
			if m.refs == 0 {
				m.closed = true
			}
			m.access.Unlock()
		})
	}, true
}

func (m *managedTransportReferenceManager) state() (refs, leases, releases int, closed bool) {
	m.access.Lock()
	defer m.access.Unlock()
	return m.refs, m.leases, m.releases, m.closed
}

func newManagedTransportReferenceFixture(t *testing.T) (*ManagedTransport, *managedTransportReferenceOutbound, *managedTransportReferenceManager) {
	t.Helper()
	outbound := &managedTransportReferenceOutbound{}
	manager := &managedTransportReferenceManager{object: outbound}
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)
	transport, err := NewTransport(ctx, logger.NOP(), "reference-test", option.HTTPClientOptions{
		Version:         1,
		DefaultOutbound: true,
	})
	require.NoError(t, err)
	require.NotNil(t, transport.dialerReferences)
	require.True(t, transport.dialerReferences.HasReferences(), "NewTransport must own the DetourDialer release")
	return transport, outbound, manager
}

// A terminal close closes the inner transport first and then releases the shared dialer's cache
// lease, even when closing the inner transport fails. A repeated close must not release it again.
func TestManagedTransportCloseReleasesDialerReferencesAfterInnerClose(t *testing.T) {
	ctx, references := adapter.WithDialerReferenceCollector(context.Background())
	var released atomic.Int32
	adapter.TrackDialerReference(ctx, func() { released.Add(1) })
	closeErr := errors.New("close inner transport failed")
	inner := &managedTransportCloseErrorInner{closeErr: closeErr}
	transport := &ManagedTransport{dialerReferences: references}
	transport.epoch.Store(&transportEpoch{transport: inner})

	require.ErrorIs(t, transport.close(), closeErr)
	require.EqualValues(t, 1, inner.closed.Load())
	require.EqualValues(t, 1, released.Load(), "the dialer must be released after the inner close, including on error")
	require.NoError(t, transport.close(), "the epoch is already gone on a repeated close")
	require.EqualValues(t, 1, released.Load(), "a repeated close must not release the shared dialer again")
}

type managedTransportCloseErrorInner struct {
	closed   atomic.Int32
	closeErr error
}

func (i *managedTransportCloseErrorInner) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("unexpected round trip")
}
func (i *managedTransportCloseErrorInner) CloseIdleConnections() {}
func (i *managedTransportCloseErrorInner) Close() error {
	i.closed.Add(1)
	return i.closeErr
}

// Resolution takes the DetourDialer's persistent lease. Reset/rebuild reuses the same dialer and
// must keep the lease; only the terminal close releases it and lets the outbound retire.
func TestNewTransportDetourReferenceLifetimeAcrossResetAndClose(t *testing.T) {
	transport, outbound, manager := newManagedTransportReferenceFixture(t)

	_, err := transport.RoundTrip(newTestRequest())
	require.Error(t, err)
	refs, leases, releases, closed := manager.state()
	require.Equal(t, 1, refs, "the resolved detour must hold its persistent lease")
	require.Equal(t, 2, leases, "resolution and the active dial each acquired a lease")
	require.Equal(t, 1, releases, "the short hand-off lease returned when the failed dial ended")
	require.False(t, closed)
	require.EqualValues(t, 1, outbound.dials.Load())

	transport.Reset()
	refs, leases, releases, closed = manager.state()
	require.Equal(t, 1, refs, "Reset replaces only the inner transport; the shared dialer stays leased")
	require.Equal(t, 2, leases)
	require.Equal(t, 1, releases)
	require.False(t, closed)

	_, err = transport.RoundTrip(newTestRequest())
	require.Error(t, err)
	require.EqualValues(t, 2, outbound.dials.Load(), "the rebuilt transport must still be able to dial through the shared detour")
	refs, leases, releases, closed = manager.state()
	require.Equal(t, 1, refs)
	require.Equal(t, 3, leases, "a rebuild reuses the already-resolved DetourDialer")
	require.Equal(t, 2, releases, "only the second call's hand-off lease returned")
	require.False(t, closed)

	require.NoError(t, transport.close())
	refs, leases, releases, closed = manager.state()
	require.Zero(t, refs, "terminal close must drop the cache lease")
	require.Equal(t, 3, leases)
	require.Equal(t, 3, releases)
	require.True(t, closed)

	require.NoError(t, transport.close())
	_, _, releases, _ = manager.state()
	require.Equal(t, 3, releases, "repeated close must not double-release")

	_, err = transport.RoundTrip(newTestRequest())
	require.Error(t, err)
	require.EqualValues(t, 2, outbound.dials.Load(), "a closed transport must not dial again")
}

// Releasing the cache lease during an in-flight dial drops only that persistent lease. The
// DetourDialer's per-call hand-off lease keeps the resolved outbound alive until the call returns.
func TestCloseReleasesDetourCacheWhileInflightDialKeepsHandoffLease(t *testing.T) {
	finish := make(chan struct{})
	outbound := &managedTransportReferenceOutbound{entered: make(chan struct{}), finish: finish}
	manager := &managedTransportReferenceManager{object: outbound}
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)
	transport, err := NewTransport(ctx, logger.NOP(), "reference-test", option.HTTPClientOptions{
		Version:         1,
		DefaultOutbound: true,
	})
	require.NoError(t, err)

	result := make(chan error, 1)
	go func() {
		_, roundTripErr := transport.RoundTrip(newTestRequest())
		result <- roundTripErr
	}()
	select {
	case <-outbound.entered:
	case <-time.After(time.Second):
		t.Fatal("the request never entered the resolved outbound")
	}
	refs, leases, releases, closed := manager.state()
	require.Equal(t, 2, refs, "one persistent cache lease and one hand-off lease")
	require.Equal(t, 2, leases)
	require.Zero(t, releases)
	require.False(t, closed)

	require.NoError(t, transport.close())
	refs, leases, releases, closed = manager.state()
	require.Equal(t, 1, refs, "the in-flight hand-off keeps the outbound alive")
	require.Equal(t, 2, leases)
	require.Equal(t, 1, releases, "terminal close releases the persistent cache lease")
	require.False(t, closed)

	close(finish)
	select {
	case <-result:
	case <-time.After(time.Second):
		t.Fatal("the in-flight request did not return after the outbound was released")
	}
	require.Eventually(t, func() bool {
		refs, _, releases, closed = manager.state()
		return refs == 0 && releases == 2 && closed
	}, time.Second, time.Millisecond, "the hand-off lease must be returned when the dial exits")
	require.EqualValues(t, 1, outbound.dials.Load())
}

// A failed construction after NewWithOptions must release the collector it created. Otherwise its
// tracked release would retain the otherwise-discarded DetourDialer until a finalizer could run.
func TestNewTransportReleasesDialerReferencesOnConstructionFailure(t *testing.T) {
	original := newDialerReferenceCollector
	t.Cleanup(func() { newDialerReferenceCollector = original })

	for _, testCase := range []struct {
		name    string
		options option.HTTPClientOptions
	}{
		{
			name: "unknown engine after dialer construction",
			options: option.HTTPClientOptions{
				Version:         1,
				DefaultOutbound: true,
				Engine:          "dialer-release-invalid-engine",
			},
		},
		{
			name: "unknown version after dialer construction",
			options: option.HTTPClientOptions{
				Version:         99,
				DefaultOutbound: true,
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			outbound := &managedTransportReferenceOutbound{}
			manager := &managedTransportReferenceManager{object: outbound}
			ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)
			var captured *adapter.DialerReferenceCollector
			newDialerReferenceCollector = func(parent context.Context) (context.Context, *adapter.DialerReferenceCollector) {
				derived, collector := original(parent)
				captured = collector
				return derived, collector
			}
			transport, err := NewTransport(ctx, logger.NOP(), "reference-test", testCase.options)
			require.Nil(t, transport)
			require.Error(t, err)
			require.NotNil(t, captured)
			require.False(t, captured.HasReferences(), "the failed constructor must release its tracked dialer reference")
			refs, leases, releases, closed := manager.state()
			require.Zero(t, refs)
			require.Zero(t, leases)
			require.Zero(t, releases)
			require.False(t, closed)
		})
	}
}

var _ innerTransport = (*managedTransportCloseErrorInner)(nil)
