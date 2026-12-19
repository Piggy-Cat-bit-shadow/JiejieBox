package mieru

// P3-M03 regressions for the recovery path where the primary has recovered
// while the preferred secondary now fails inside the primary's cooldown.
//
// Before this fix choose() kept returning the secondary for the rest of the
// cooldown, the secondary failure report was inert, and dialWithFallback
// returned an error without checking the recovered primary. The bounded
// single-flight recovery probe below uses the existing classification gate:
// only transport-class failures of the preferred secondary trigger it, its
// result is primary evidence (the only kind allowed to move the preference),
// and concurrent/repeated failures do not multiply primary attempts.

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mieruclient "github.com/enfein/mieru/v3/apis/client"
	mierumodel "github.com/enfein/mieru/v3/apis/model"
	"github.com/enfein/mieru/v3/pkg/stderror"
	"github.com/stretchr/testify/require"
)

type m03CountingClient struct {
	dialFunc func(context.Context, net.Addr) (net.Conn, error)
	dials    atomic.Int32
}

func (c *m03CountingClient) Load() (*mieruclient.ClientConfig, error) {
	return nil, mieruclient.ErrNoClientConfig
}
func (c *m03CountingClient) Store(*mieruclient.ClientConfig) error { return nil }
func (c *m03CountingClient) Start() error                          { return nil }
func (c *m03CountingClient) Stop() error                           { return nil }
func (c *m03CountingClient) IsRunning() bool                       { return true }
func (c *m03CountingClient) DialContext(ctx context.Context, addr net.Addr) (net.Conn, error) {
	c.dials.Add(1)
	return c.dialFunc(ctx, addr)
}

func m03Runtime(label string, client mieruclient.Client) *transportRuntime {
	return &transportRuntime{label: label, transport: mieruTransport{tcp: true}, client: client}
}

func m03SecondaryDown() *m03CountingClient {
	return &m03CountingClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, stderror.WrapErrorWithType(errors.New("secondary transport is down"), stderror.NETWORK_ERROR)
	}}
}

func m03HealthyConn(t *testing.T) (*m03CountingClient, *atomic.Int32) {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	})
	var closed atomic.Int32
	client := &m03CountingClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return &closeTrackingConn{Conn: clientConn, closed: &closed}, nil
	}}
	return client, &closed
}

func m03SelectorPreferringSecondary(now *time.Time) *fallbackSelector {
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return *now }
	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	return selector
}

func m03TestDestination(t *testing.T) (mierumodel.NetAddrSpec, error) {
	t.Helper()
	return toNetAddrSpec(M.ParseSocksaddr("192.0.2.75:443"), N.NetworkTCP)
}

func TestFallbackSecondaryFailureRetriesRecoveredPrimaryWithinCooldown(t *testing.T) {
	now := time.Unix(9000, 0)
	selector := m03SelectorPreferringSecondary(&now)
	require.Equal(t, fallbackSecondary, selector.snapshot().Preferred)
	require.Equal(t, now.Add(fallbackCooldown), selector.snapshot().PrimaryUntil)

	primary, closed := m03HealthyConn(t)
	secondary := m03SecondaryDown()
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := m03TestDestination(t)
	require.NoError(t, err)

	conn, err := outboundInstance.dialWithFallback(context.Background(), spec,
		m03Runtime("primary", primary), m03Runtime("secondary", secondary), selector, 1)
	require.NoError(t, err, "the recovered primary must carry this request during the cooldown")
	require.NotNil(t, conn)
	require.Equal(t, int32(1), primary.dials.Load())
	require.Equal(t, int32(1), secondary.dials.Load())

	snapshot := selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.True(t, snapshot.PrimaryUntil.IsZero())
	require.Equal(t, uint64(1), snapshot.Probes)
	require.False(t, snapshot.Probing)
	require.Equal(t, uint64(1), snapshot.PrimaryFailure)

	require.NoError(t, conn.Close())
	require.Equal(t, int32(1), closed.Load())
}

func TestFallbackSecondaryTransportFailuresProbePrimary(t *testing.T) {
	for _, failureClass := range []dialFailureClass{
		dialTransportFailure,
		dialSocketFailure,
		dialSocketTimeout,
		dialEndpointFailure,
	} {
		t.Run(failureClass.String(), func(t *testing.T) {
			now := time.Unix(9100, 0)
			selector := m03SelectorPreferringSecondary(&now)
			primary, _ := m03HealthyConn(t)
			secondary := aggregateAttempt(t, failureClass)
			outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
			spec, err := m03TestDestination(t)
			require.NoError(t, err)

			conn, err := outboundInstance.dialWithFallback(context.Background(), spec,
				m03Runtime("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
			require.NoError(t, err)
			require.NotNil(t, conn)
			require.Equal(t, int32(1), primary.dials.Load())
			require.Equal(t, 1, secondary.dials)
			require.Equal(t, fallbackPrimary, selector.snapshot().Preferred)
			require.NoError(t, conn.Close())
		})
	}
}

func TestFallbackSecondaryNonTransportFailureDoesNotProbePrimary(t *testing.T) {
	for _, failureClass := range []dialFailureClass{
		dialTargetFailure,
		dialAmbiguousFailure,
		dialCallerCancel,
		dialCallerDeadline,
		dialLocalFailure,
	} {
		t.Run(failureClass.String(), func(t *testing.T) {
			now := time.Unix(9200, 0)
			selector := m03SelectorPreferringSecondary(&now)
			before := selector.snapshot()
			primary := &m03CountingClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
				t.Fatal("a non-transport secondary failure must not probe the primary")
				return nil, nil
			}}
			secondary := aggregateAttempt(t, failureClass)
			outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
			spec, err := m03TestDestination(t)
			require.NoError(t, err)

			conn, err := outboundInstance.dialWithFallback(context.Background(), spec,
				m03Runtime("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
			require.Nil(t, conn)
			require.Error(t, err)
			require.Zero(t, primary.dials.Load())
			require.Equal(t, 1, secondary.dials)

			after := selector.snapshot()
			require.Equal(t, before.Preferred, after.Preferred)
			require.Equal(t, before.PrimaryUntil, after.PrimaryUntil)
			require.Equal(t, before.PrimaryFailure, after.PrimaryFailure)
			require.Equal(t, before.Probes, after.Probes)
			require.False(t, after.Probing)
		})
	}
}

func TestFallbackSecondaryFailureProbeIsSingleFlight(t *testing.T) {
	now := time.Unix(9300, 0)
	selector := m03SelectorPreferringSecondary(&now)
	primaryConn, peer := net.Pipe()
	defer peer.Close()
	primaryEntered := make(chan struct{})
	releasePrimary := make(chan struct{})
	var primaryOnce sync.Once
	var primaryClosed atomic.Int32
	primary := &m03CountingClient{dialFunc: func(ctx context.Context, _ net.Addr) (net.Conn, error) {
		primaryOnce.Do(func() { close(primaryEntered) })
		select {
		case <-releasePrimary:
			return &closeTrackingConn{Conn: primaryConn, closed: &primaryClosed}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	secondary := m03SecondaryDown()
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := m03TestDestination(t)
	require.NoError(t, err)

	const callers = 24
	results := make(chan error, callers)
	for i := 0; i < callers; i++ {
		go func() {
			conn, dialErr := outboundInstance.dialWithFallback(context.Background(), spec,
				m03Runtime("primary", primary), m03Runtime("secondary", secondary), selector, 1)
			if dialErr == nil && conn != nil {
				_ = conn.Close()
			}
			results <- dialErr
		}()
	}
	select {
	case <-primaryEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("no caller claimed the primary recovery probe")
	}
	require.Eventually(t, func() bool { return secondary.dials.Load() == callers }, 5*time.Second, time.Millisecond,
		"all callers should have made and failed their secondary attempt before the probe result")
	require.Equal(t, int32(1), primary.dials.Load(), "only one concurrent primary recovery probe is allowed")
	time.Sleep(20 * time.Millisecond)
	require.Equal(t, int32(1), primary.dials.Load())

	close(releasePrimary)
	var successes, failures int
	for i := 0; i < callers; i++ {
		select {
		case err := <-results:
			if err == nil {
				successes++
			} else {
				failures++
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a caller did not return after the primary probe completed")
		}
	}
	require.Equal(t, 1, successes, "only the probe's caller may receive the recovered primary connection")
	require.Equal(t, callers-1, failures)
	require.Equal(t, int32(1), primary.dials.Load())
	require.Equal(t, int32(callers), secondary.dials.Load())
	snapshot := selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.Equal(t, uint64(1), snapshot.Probes)
	require.False(t, snapshot.Probing)
}

func TestFallbackSecondaryFailureProbeIsBoundedPerCooldownWindow(t *testing.T) {
	now := time.Unix(9400, 0)
	selector := m03SelectorPreferringSecondary(&now)
	primary := aggregateAttempt(t, dialSocketFailure)
	secondary := aggregateAttempt(t, dialSocketFailure)
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := m03TestDestination(t)
	require.NoError(t, err)

	conn, err := outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, 1, primary.dials, "the early probe must be used once")
	require.Equal(t, 1, secondary.dials)
	snapshot := selector.snapshot()
	require.Equal(t, fallbackSecondary, snapshot.Preferred)
	require.Equal(t, uint64(2), snapshot.PrimaryFailure, "the failed probe is primary evidence")
	require.Equal(t, now.Add(2*fallbackCooldown), snapshot.PrimaryUntil,
		"a failed early probe doubles the cooldown like any other failed probe")
	require.Equal(t, uint64(1), snapshot.Probes)
	require.False(t, snapshot.Probing)

	// The window already spent its early probe. The next request on the still
	// broken secondary must not try the still broken primary again; it fails
	// with one secondary attempt and leaves the cooldown in place.
	conn, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, 1, primary.dials)
	require.Equal(t, 2, secondary.dials)
	require.Equal(t, snapshot.PrimaryUntil, selector.snapshot().PrimaryUntil)
	require.Equal(t, snapshot.PrimaryFailure, selector.snapshot().PrimaryFailure)
	require.Equal(t, snapshot.Probes, selector.snapshot().Probes)

	// Once the doubled cooldown elapses, a scheduled probe is allowed again.
	now = now.Add(2 * fallbackCooldown)
	choice, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackPrimary, choice)
	require.True(t, probe)
}

func TestFallbackLateSecondaryFailureAfterPrimaryRecoveredDoesNotProbe(t *testing.T) {
	now := time.Unix(9500, 0)
	selector := m03SelectorPreferringSecondary(&now)
	secondaryEntered := make(chan struct{})
	releaseSecondary := make(chan struct{})
	var secondaryOnce sync.Once
	secondary := &m03CountingClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		secondaryOnce.Do(func() { close(secondaryEntered) })
		<-releaseSecondary
		return nil, stderror.WrapErrorWithType(errors.New("late secondary failure"), stderror.NETWORK_ERROR)
	}}
	primary := &m03CountingClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		t.Fatal("a late secondary failure after the primary already recovered must not probe the primary")
		return nil, nil
	}}
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := m03TestDestination(t)
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() {
		conn, dialErr := outboundInstance.dialWithFallback(context.Background(), spec,
			m03Runtime("primary", primary), m03Runtime("secondary", secondary), selector, 1)
		if conn != nil {
			_ = conn.Close()
		}
		done <- dialErr
	}()
	select {
	case <-secondaryEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the secondary attempt never started")
	}

	// Another primary probe succeeded while this secondary attempt was still
	// in flight. The late secondary failure must stay inert.
	selector.report(1, fallbackPrimary, true, dialSuccess)
	close(releaseSecondary)
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the late secondary dial did not return")
	}
	require.Zero(t, primary.dials.Load())
	snapshot := selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.True(t, snapshot.PrimaryUntil.IsZero())
	require.False(t, snapshot.Probing)
}

func TestFallbackRecoveryProbeTargetFailureKeepsTargetFacts(t *testing.T) {
	now := time.Unix(9600, 0)
	selector := m03SelectorPreferringSecondary(&now)
	primary := aggregateAttempt(t, dialTargetFailure)
	secondary := m03SecondaryDown()
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := m03TestDestination(t)
	require.NoError(t, err)

	conn, err := outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), m03Runtime("secondary", secondary), selector, 1)
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, 1, primary.dials)
	require.Equal(t, int32(1), secondary.dials.Load())
	facts, known := adapter.FailureFactsOf(err)
	require.True(t, known)
	require.Equal(t, adapter.TargetFailureFacts(), facts,
		"a target refusal from the recovered primary is the answer; it must not be degraded to the secondary's path failure")
	snapshot := selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.True(t, snapshot.PrimaryUntil.IsZero())
	require.False(t, snapshot.Probing)
}
