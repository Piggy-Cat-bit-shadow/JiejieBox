package outbound

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// TestLazyCarrierLeaseObservationKeepsAllStatesVisible is the report-side companion of the
// scheduler's CarrierObservations test. That interface deliberately returns only a published
// expansion (and is empty while building/retiring/never-built); the report must not infer zero
// leases from that absence. The same owner's all-state observation keeps the real counters, and
// a lease with no open connection is still a holder.
func TestLazyCarrierLeaseObservationKeepsAllStatesVisible(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.start(t)
	lazy := fixture.create(t, "carrier-lease-report")
	lazy.SetExpansionEstimate(8192)
	lazy.SetExpansionUnit(ResidencyUnitHeavy)

	neverBuilt := lazy.CarrierLeaseObservations()
	require.Len(t, neverBuilt, 1, "a deferred owner exists before its first build")
	require.Equal(t, "never-built", neverBuilt[0].State)
	require.False(t, neverBuilt[0].Expanded)
	require.False(t, neverBuilt[0].Idle)
	require.Zero(t, neverBuilt[0].Leased)
	require.Equal(t, int64(8192), neverBuilt[0].EstimatedBytes)
	require.Equal(t, "heavy", neverBuilt[0].Unit)
	require.Empty(t, lazy.CarrierObservations(), "the scheduler view still has no published expansion")

	conn, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("lease-report.example", 443))
	require.NoError(t, err)
	ready := lazy.CarrierLeaseObservations()[0]
	require.Equal(t, "ready", ready.State)
	require.True(t, ready.Expanded)
	require.Equal(t, 1, ready.OpenConns)
	require.Zero(t, ready.Leased)
	require.False(t, ready.Idle)

	releaseLease, ok := lazy.AcquireExpansionLease()
	require.True(t, ok)
	held := lazy.CarrierLeaseObservations()[0]
	require.Equal(t, 1, held.Leased)
	require.Equal(t, 1, held.OpenConns)
	require.False(t, held.Idle)

	require.NoError(t, conn.Close())
	require.Eventually(t, func() bool {
		return lazy.CarrierLeaseObservations()[0].OpenConns == 0
	}, time.Second, time.Millisecond)
	leaseOnly := lazy.CarrierLeaseObservations()[0]
	require.Zero(t, leaseOnly.OpenConns)
	require.Equal(t, 1, leaseOnly.Leased, "the hand-off lease is a separate holder from the flow")
	require.False(t, leaseOnly.Idle)

	diagnostics := adapter.CollectCarrierLeaseDiagnostics([]adapter.Outbound{lazy})
	require.Equal(t, 1, diagnostics.Owners)
	require.Equal(t, 1, diagnostics.Reporting)
	require.Zero(t, diagnostics.Unsupported)
	require.Equal(t, 1, diagnostics.Leased)
	require.Zero(t, diagnostics.OpenConns)
	require.Len(t, diagnostics.Records, 1)
	require.Equal(t, 1, diagnostics.Records[0].Leased)
	require.Equal(t, "heavy", diagnostics.Records[0].Unit)

	releaseLease()
	require.Eventually(t, func() bool {
		return lazy.CarrierLeaseObservations()[0].Idle
	}, time.Second, time.Millisecond)
	require.True(t, lazy.Evict(), "the idle real expansion must still be evictable")
	require.Empty(t, lazy.CarrierObservations(), "the old scheduler view has no published expansion to report")
	afterEvict := lazy.CarrierLeaseObservations()
	require.Len(t, afterEvict, 1, "the report view still exists after eviction")
	require.Equal(t, "never-built", afterEvict[0].State)
	require.False(t, afterEvict[0].Expanded)
	require.Zero(t, afterEvict[0].Leased)
	require.Zero(t, afterEvict[0].OpenConns)

	conn, err = lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("lease-report.example", 443))
	require.NoError(t, err)
	rebuilt := lazy.CarrierLeaseObservations()[0]
	require.Equal(t, "ready", rebuilt.State)
	require.Greater(t, rebuilt.Reference.Generation, afterEvict[0].Reference.Generation,
		"a rebuilt carrier must not be reported under the retired generation")
	require.NoError(t, conn.Close())
}

// TestLazyCarrierLeaseObservationCoversBuilding parks a real first build and shows that the
// building state is visible. The scheduler view is empty during the same window; using its
// absence as a zero would report an unknown state as no holder.
func TestLazyCarrierLeaseObservationCoversBuilding(t *testing.T) {
	fixture := newDeferredFixture(t)
	fixture.start(t)
	blocker := &dialGate{entered: make(chan struct{}), release: make(chan struct{})}
	fixture.buildBlocker = blocker
	lazy := fixture.create(t, "carrier-building")

	type dialResult struct {
		conn interface{ Close() error }
		err  error
	}
	done := make(chan dialResult, 1)
	go func() {
		conn, err := lazy.DialContext(context.Background(), "tcp", M.ParseSocksaddrHostPort("building.example", 443))
		done <- dialResult{conn: conn, err: err}
	}()
	select {
	case <-blocker.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first build did not start")
	}
	building := lazy.CarrierLeaseObservations()[0]
	require.Equal(t, "building", building.State)
	require.False(t, building.Expanded)
	require.Zero(t, building.Leased)
	require.Zero(t, building.OpenConns)
	require.Empty(t, lazy.CarrierObservations(), "the scheduler view hides the in-flight build")

	close(blocker.release)
	select {
	case result := <-done:
		require.NoError(t, result.err)
		if result.conn != nil {
			require.NoError(t, result.conn.Close())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the parked build did not finish")
	}
}
