package dialer

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

var errReleaseTestDial = errors.New("release test dial reached the cached outbound")

type releaseTestOutbound struct {
	tag     string
	entered chan struct{}
	finish  chan struct{}
	dials   atomic.Int32
	closes  atomic.Int32
}

func (o *releaseTestOutbound) Type() string           { return "release-test" }
func (o *releaseTestOutbound) Tag() string            { return o.tag }
func (o *releaseTestOutbound) Network() []string      { return []string{"tcp", "udp"} }
func (o *releaseTestOutbound) Dependencies() []string { return nil }
func (o *releaseTestOutbound) Close() error           { o.closes.Add(1); return nil }

func (o *releaseTestOutbound) DialContext(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
	o.dials.Add(1)
	if o.entered != nil {
		o.entered <- struct{}{}
	}
	if o.finish != nil {
		select {
		case <-o.finish:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, errReleaseTestDial
}

func (o *releaseTestOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	o.dials.Add(1)
	return nil, errReleaseTestDial
}

type releaseLeaseManager struct {
	adapter.OutboundManager
	object adapter.Outbound
	access sync.Mutex
	refs   int
	closed bool
}

func (m *releaseLeaseManager) Outbound(string) (adapter.Outbound, bool) { return m.object, true }
func (m *releaseLeaseManager) Default() adapter.Outbound                { return m.object }

func (m *releaseLeaseManager) AcquireOutbound(object adapter.Outbound) (func(), bool) {
	m.access.Lock()
	if object != m.object || m.closed {
		m.access.Unlock()
		return func() {}, false
	}
	m.refs++
	m.access.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.access.Lock()
			m.refs--
			shouldClose := m.refs == 0 && !m.closed
			if shouldClose {
				m.closed = true
			}
			m.access.Unlock()
			if shouldClose {
				_ = common.Close(object)
			}
		})
	}, true
}

func (m *releaseLeaseManager) AcquireOutboundReference(object adapter.Outbound) (func(), bool) {
	return m.AcquireOutbound(object)
}

func (m *releaseLeaseManager) state() (refs int, closed bool) {
	m.access.Lock()
	defer m.access.Unlock()
	return m.refs, m.closed
}

func newReleaseTestDetour(t *testing.T, object *releaseTestOutbound) (*DetourDialer, *releaseLeaseManager) {
	t.Helper()
	manager := &releaseLeaseManager{object: object}
	detour := NewDetour(manager, object.tag, false).(*DetourDialer)
	return detour, manager
}

func TestReleasedDetourRejectsEveryEntryPoint(t *testing.T) {
	object := &releaseTestOutbound{tag: "p/n"}
	detour, manager := newReleaseTestDetour(t, object)
	resolved, err := detour.Dialer()
	require.NoError(t, err)
	require.Same(t, object, resolved)
	require.Same(t, object, detour.Upstream())
	refs, closed := manager.state()
	require.Equal(t, 1, refs)
	require.False(t, closed)

	detour.Release()
	refs, closed = manager.state()
	require.Zero(t, refs, "Release must return the deterministic long-lived cache lease")
	require.True(t, closed)
	require.EqualValues(t, 1, object.closes.Load())

	_, err = detour.Dialer()
	require.ErrorIs(t, err, os.ErrClosed)
	require.Nil(t, detour.Upstream())
	_, err = detour.DialContext(context.Background(), "tcp", M.ParseSocksaddr("127.0.0.1:1"))
	require.ErrorIs(t, err, os.ErrClosed)
	_, err = detour.ListenPacket(context.Background(), M.ParseSocksaddr("127.0.0.1:1"))
	require.ErrorIs(t, err, os.ErrClosed)
	require.Zero(t, object.dials.Load(), "a released DetourDialer must not enter the closed cached object")
	require.Error(t, InitializeDetour(detour))

	detour.Release()
	refs, _ = manager.state()
	require.Zero(t, refs)
	require.EqualValues(t, 1, object.closes.Load(), "repeated Release is idempotent")
}

func TestReleaseDuringInFlightDialKeepsObjectUntilTheHandoffReturns(t *testing.T) {
	object := &releaseTestOutbound{
		tag:     "p/n",
		entered: make(chan struct{}, 1),
		finish:  make(chan struct{}),
	}
	detour, manager := newReleaseTestDetour(t, object)
	_, err := detour.Dialer()
	require.NoError(t, err)

	result := make(chan error, 1)
	go func() {
		_, dialErr := detour.DialContext(context.Background(), "tcp", M.ParseSocksaddr("127.0.0.1:1"))
		result <- dialErr
	}()
	<-object.entered
	refs, _ := manager.state()
	require.Equal(t, 2, refs, "one persistent cache lease and one in-flight hand-off lease")

	detour.Release()
	refs, closed := manager.state()
	require.Equal(t, 1, refs, "the in-flight hand-off keeps the cached object alive")
	require.False(t, closed)
	require.Zero(t, object.closes.Load())
	_, err = detour.Dialer()
	require.ErrorIs(t, err, os.ErrClosed)
	_, err = detour.DialContext(context.Background(), "tcp", M.ParseSocksaddr("127.0.0.1:1"))
	require.ErrorIs(t, err, os.ErrClosed)
	require.EqualValues(t, 1, object.dials.Load(), "a new call after Release must not reach the old object")

	close(object.finish)
	require.ErrorIs(t, <-result, errReleaseTestDial, "the already-started call completes normally")
	require.Eventually(t, func() bool {
		refs, closed = manager.state()
		return refs == 0 && closed
	}, time.Second, time.Millisecond)
	require.EqualValues(t, 1, object.closes.Load())
}

func TestReleaseRacesWithFirstResolutionWithoutUseAfterRelease(t *testing.T) {
	for i := 0; i < 50; i++ {
		object := &releaseTestOutbound{tag: "p/n"}
		detour, manager := newReleaseTestDetour(t, object)
		start := make(chan struct{})
		var waitGroup sync.WaitGroup
		waitGroup.Add(2)
		go func() {
			defer waitGroup.Done()
			<-start
			_, _ = detour.Dialer()
		}()
		go func() {
			defer waitGroup.Done()
			<-start
			detour.Release()
		}()
		close(start)
		waitGroup.Wait()
		_, err := detour.Dialer()
		require.ErrorIs(t, err, os.ErrClosed)
		require.Nil(t, detour.Upstream())
		refs, closed := manager.state()
		require.Zero(t, refs)
		if closed {
			// Dialer won the race and acquired/released the cache lease.
			require.EqualValues(t, 1, object.closes.Load())
		} else {
			// Release won and, as required for an unused detour, never initialized the manager lookup.
			require.Zero(t, object.closes.Load())
		}
	}
}

type releaseTestWrapper struct {
	N.Dialer
}

func (d *releaseTestWrapper) Upstream() any { return d.Dialer }

func TestReleaseDetourWalksAWrappedDialerChain(t *testing.T) {
	object := &releaseTestOutbound{tag: "p/n"}
	detour, manager := newReleaseTestDetour(t, object)
	_, err := detour.Dialer()
	require.NoError(t, err)
	require.NoError(t, ReleaseDetour(&releaseTestWrapper{Dialer: detour}))
	_, closed := manager.state()
	require.True(t, closed)
	_, err = detour.Dialer()
	require.ErrorIs(t, err, os.ErrClosed)
}
