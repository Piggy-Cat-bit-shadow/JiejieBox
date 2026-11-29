package outbound

// C-06 / D10: the per-unit residency cap is a BUDGET, so the two paths that act on a budget must
// also act on it.
//
// # D10-01: the pressure transform
//
// DeferredReclaimPolicy.pressurized is documented as the one place a budget tightens: "at Armed the
// budget halves, at Critical it drops to an eighth". The per-unit cap was added as a separate count
// cap, and it was not added to that transform. A policy whose ONLY count bound is a per-unit cap
// (MaxExpanded disabled, MaxBytes disabled) is therefore COMPLETELY pressure-insensitive: the memory
// crisis the sweep exists for releases nothing, and the sweep keeps the full configured residency of
// the device-scale unit. This test drives the production entry point (ReclaimDeferredExpansions with
// a Critical pressure source), not the helper.
//
// # D10-02: the demand trigger
//
// NoteExpansionPublished is the demand half of the trigger pair: its own contract says the trigger
// "fires as soon as the live count passes the budget". It compares the pending count against
// MaxExpanded only, so a unit that passes ITS cap while the global count is inside the global budget
// (or while the global cap is disabled) never asks for a sweep at all; the over-cap heavy expansion
// waits for the idle walk, whose own debounce is MinInterval (30 s by default). This test publishes
// two expansions against a cap of one and asserts the sweep actually runs.

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// TestAPerUnitCapTightensWithPressure is D10-01's regression.
func TestAPerUnitCapTightensWithPressure(t *testing.T) {
	fixture := newDeferredFixture(t)

	// Four idle device-scale expansions. The global count and byte budgets are DISABLED on purpose:
	// a per-unit cap is a real count bound on its own, and this is the configuration whose pressure
	// behaviour is broken.
	heavy := make([]*countingEndpoint, 4)
	endpoints := make([]adapter.Endpoint, len(heavy))
	for index := range heavy {
		heavy[index] = &countingEndpoint{tag: "heavy", unit: ResidencyUnitHeavy}
		endpoints[index] = heavy[index]
	}
	policy := DeferredReclaimPolicy{
		MaxExpanded:           0,
		MaxBytes:              0,
		AssumedExpansionBytes: 3 * 1024,
		MaxEvictionsPerSweep:  16,
		MinInterval:           0,
		MaxExpandedPerUnit:    map[ResidencyUnit]int{ResidencyUnitHeavy: 4},
	}
	fixture.manager.SetDeferredReclaimPolicy(policy)
	fixture.manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		return resourceguard.LevelCritical
	})

	result := fixture.manager.ReclaimDeferredExpansions(
		contextWithEndpoint(t, endpoints), ReclaimCauseExplicit)

	require.Equal(t, 4, result.Expanded)
	// Critical is an eighth, with the documented floor of two clamped to what was configured:
	// max(4/8, 2) = 2. The sweep must therefore release two of the four.
	require.Equal(t, 2, result.Evicted,
		"a per-unit cap must tighten with pressure like every other count budget: result=%+v", result)
	require.Equal(t, 2, result.EvictedByUnit[ResidencyUnitHeavy], "result=%+v", result)
}

// triggerEndpoint is a device-scale expansion that records an EVICTION from the asynchronous demand
// sweep, so the counter must be atomic: the sweep runs on its own goroutine.
type triggerEndpoint struct {
	tag     string
	evicted atomic.Int64
}

func (e *triggerEndpoint) Type() string                                   { return "test-endpoint" }
func (e *triggerEndpoint) Tag() string                                    { return e.tag }
func (e *triggerEndpoint) Network() []string                              { return []string{N.NetworkTCP} }
func (e *triggerEndpoint) Dependencies() []string                         { return nil }
func (e *triggerEndpoint) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (e *triggerEndpoint) Close() error                                   { return nil }
func (e *triggerEndpoint) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}

func (e *triggerEndpoint) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func (e *triggerEndpoint) ExpansionObservation() ExpansionObservation {
	return ExpansionObservation{Expanded: true, Unit: ResidencyUnitHeavy}
}

func (e *triggerEndpoint) Evict() bool {
	e.evicted.Add(1)
	return true
}

// TestAHeavyUnitOverItsOwnCapTriggersTheDemandSweep is D10-02's regression.
func TestAHeavyUnitOverItsOwnCapTriggersTheDemandSweep(t *testing.T) {
	fixture := newDeferredFixture(t)

	first := &triggerEndpoint{tag: "heavy-a"}
	second := &triggerEndpoint{tag: "heavy-b"}
	endpoints := []adapter.Endpoint{first, second}
	ctx := contextWithEndpoint(t, endpoints)

	// Only a per-unit count bound: the global cap is disabled, so if the trigger reads MaxExpanded
	// alone it can never fire. The cap is one and the published namespace holds two.
	fixture.manager.SetDeferredReclaimPolicy(DeferredReclaimPolicy{
		MaxExpanded:           0,
		MaxBytes:              0,
		AssumedExpansionBytes: 3 * 1024,
		MaxEvictionsPerSweep:  16,
		MinInterval:           0,
		MaxExpandedPerUnit:    map[ResidencyUnit]int{ResidencyUnitHeavy: 1},
	})

	// Two device-scale expansions published, exactly what a second WireGuard/MASQUE-like endpoint
	// asking the manager for its budget would report.
	fixture.manager.NoteExpansionPublished(ctx)
	fixture.manager.NoteExpansionPublished(ctx)

	require.Eventually(t, func() bool {
		return first.evicted.Load()+second.evicted.Load() == 1
	}, 3*time.Second, 10*time.Millisecond,
		"publishing a heavy expansion beyond the unit's own cap must ask for a sweep; the unit cap "+
			"cannot wait for the 30 s idle walk")
}
