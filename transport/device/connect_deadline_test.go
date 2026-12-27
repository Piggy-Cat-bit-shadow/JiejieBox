package device

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// withShortConnectBudget shrinks the package connect budget for a test and
// restores it before the next test can run.
func withShortConnectBudget(t *testing.T, budget time.Duration) {
	t.Helper()
	previous := connectTimeout
	connectTimeout = budget
	t.Cleanup(func() { connectTimeout = previous })
}

// newBlackholeStackDevice builds a started userspace stack whose outbound
// packets are dropped: a SYN to TEST-NET-1 never receives an answer.
func newBlackholeStackDevice(t *testing.T) Device {
	t.Helper()
	instance, err := New(Options{
		Context: context.Background(),
		Logger:  log.NewNOPFactory().Logger(),
		MTU:     1280,
		Configuration: Configuration{
			MTU:     1280,
			Address: []netip.Prefix{netip.PrefixFrom(netip.MustParseAddr("172.16.0.2"), 32)},
		},
	})
	require.NoError(t, err)
	instance.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
		buf.ReleaseMulti(packetBuffers)
		return nil
	})
	require.NoError(t, instance.Start())
	t.Cleanup(func() { _ = instance.Close() })
	return instance
}

func blackholeDial(instance Device) error {
	conn, err := instance.DialContext(context.Background(), N.NetworkTCP,
		M.ParseSocksaddrHostPort("192.0.2.1", 443))
	if conn != nil {
		_ = conn.Close()
	}
	return err
}

func TestConnectContextBoundsAndKeepsEarlierDeadline(t *testing.T) {
	withShortConnectBudget(t, 5*time.Second)

	ctx, cancel := ConnectContext(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	require.True(t, ok, "a bare parent must receive the connect budget")
	require.LessOrEqual(t, time.Until(deadline), 5*time.Second)

	parent, parentCancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer parentCancel()
	child, childCancel := ConnectContext(parent)
	defer childCancel()
	childDeadline, ok := child.Deadline()
	require.True(t, ok)
	require.False(t, childDeadline.After(deadline), "the wrapper must never extend a caller deadline")
	require.NoError(t, parent.Err(), "creating the child must not expire the caller yet")
}

func TestStackDeviceBlackholeDialUsesConnectBudget(t *testing.T) {
	withShortConnectBudget(t, 80*time.Millisecond)
	instance := newBlackholeStackDevice(t)

	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- blackholeDial(instance) }()

	select {
	case err := <-done:
		elapsed := time.Since(start)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.GreaterOrEqual(t, elapsed, 60*time.Millisecond,
			"the dial must not end before its connect budget")
		require.Less(t, elapsed, 3*time.Second,
			"a silent peer must end at the connect budget, not at the SYN retransmit schedule")
	case <-time.After(3 * time.Second):
		t.Fatal("blackhole dial is still waiting after 3s: the connect is not bounded")
	}
}

func TestStackDeviceCallerCancelWinsOverConnectBudget(t *testing.T) {
	withShortConnectBudget(t, 5*time.Second)
	instance := newBlackholeStackDevice(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	start := time.Now()
	go func() {
		conn, err := instance.DialContext(ctx, N.NetworkTCP,
			M.ParseSocksaddrHostPort("192.0.2.1", 443))
		if conn != nil {
			_ = conn.Close()
		}
		done <- err
	}()
	time.Sleep(40 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
		require.Less(t, time.Since(start), 2*time.Second,
			"an active caller cancel must not wait for the connect budget")
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled dial did not return promptly")
	}
}

func TestDeferredInitialBuildIsNotChargedToConnectBudget(t *testing.T) {
	withShortConnectBudget(t, 80*time.Millisecond)
	deferred, err := NewDeferred(Options{
		Context: context.Background(),
		Logger:  log.NewNOPFactory().Logger(),
		MTU:     1280,
		Configuration: Configuration{
			MTU:     1280,
			Address: []netip.Prefix{netip.PrefixFrom(netip.MustParseAddr("172.16.0.2"), 32)},
		},
	})
	require.NoError(t, err)
	instance := deferred.(*deferredDevice)
	t.Cleanup(func() { _ = instance.Close() })

	const buildDelay = 220 * time.Millisecond
	instance.factory = func(options Options) (Device, error) {
		time.Sleep(buildDelay)
		return New(options)
	}
	require.NoError(t, instance.Start())

	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- blackholeDial(instance) }()
	select {
	case err := <-done:
		elapsed := time.Since(start)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.GreaterOrEqual(t, elapsed, buildDelay+60*time.Millisecond,
			"the initial build must finish before the connect budget starts")
		require.Less(t, elapsed, 3*time.Second)
	case <-time.After(3 * time.Second):
		t.Fatal("deferred blackhole dial is still waiting after 3s")
	}
}
