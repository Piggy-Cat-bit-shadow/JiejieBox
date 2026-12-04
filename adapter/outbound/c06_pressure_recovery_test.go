package outbound

// C-06 third part: pressure RECOVERY, and the stored policy is not the sweep's scratch space.
//
// The 02 lane covered ESCALATION (c06_pressure_trigger_test.go: at Critical the per-unit cap tightens
// and the sweep evicts). The other direction had no test through the Manager, and it is the one with a
// permanent failure mode: a sweep that carried its compressed copy forward would leave the process at
// the crisis budget after the crisis ended - the cap would never return to the operator's number, and
// every later sweep would evict a healthy residency.
//
// The existing unit test `TestAttackPressurizedBudgetNeverExceedsTheConfiguredOne` cannot catch that,
// for two reasons: it never goes through ReclaimDeferredExpansions (which is what reads the STORED
// policy), and its recovery assertion compares the policy to itself - an in-place mutation of the
// shared map would make both sides the mutated map and compare equal.
//
// This fixture uses a Heavy endpoint that reports no byte estimate on purpose. Production's
// MaxBytes = 256 KiB is smaller than one real device, so a Heavy object that reported megabytes would
// be evicted by the BYTE budget before the per-unit COUNT cap could be observed; a count-only fixture
// is what isolates the mechanism under test. That EstimatedBytes = 0 on a real device is the 02 lane's
// documented boundary, not something this test changes.

import (
	"context"
	"net"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// pressureRecoveryEndpoint is a Heavy residency candidate with no byte estimate and no release
// bookkeeping: Evict reports success but the object stays expanded, so a second sweep observes the
// same corpus and whatever it does next is the policy, not the fixture's state transition.
type pressureRecoveryEndpoint struct {
	tag     string
	evicted int
}

func (e *pressureRecoveryEndpoint) Type() string                                   { return "test-endpoint" }
func (e *pressureRecoveryEndpoint) Tag() string                                    { return e.tag }
func (e *pressureRecoveryEndpoint) Network() []string                              { return []string{N.NetworkTCP} }
func (e *pressureRecoveryEndpoint) Dependencies() []string                         { return nil }
func (e *pressureRecoveryEndpoint) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (e *pressureRecoveryEndpoint) Close() error                                   { return nil }
func (e *pressureRecoveryEndpoint) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}

func (e *pressureRecoveryEndpoint) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func (e *pressureRecoveryEndpoint) ExpansionObservation() ExpansionObservation {
	return ExpansionObservation{Expanded: true, Unit: ResidencyUnitHeavy}
}

func (e *pressureRecoveryEndpoint) Evict() bool {
	e.evicted++
	return true
}

// TestPressureRecoveryRestoresTheProductionPerUnitCap is the recovery half. The policy under test is
// the real production one, installed by the same function the Box assembly calls.
func TestPressureRecoveryRestoresTheProductionPerUnitCap(t *testing.T) {
	fixture := newDeferredFixture(t)
	heavy := make([]*pressureRecoveryEndpoint, 4)
	endpoints := make([]adapter.Endpoint, len(heavy))
	for index := range heavy {
		heavy[index] = &pressureRecoveryEndpoint{tag: "heavy-" + string(rune('a'+index))}
		endpoints[index] = heavy[index]
	}
	fixture.manager.SetDeferredReclaimPolicy(ProductionDeferredReclaimPolicy())

	var level atomic.Int32
	level.Store(int32(resourceguard.LevelNormal))
	fixture.manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		return resourceguard.Level(level.Load())
	})
	ctx := contextWithEndpoint(t, endpoints)

	normal := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)
	require.Equal(t, 4, normal.Expanded)
	require.Zero(t, normal.Evicted,
		"four heavy objects are exactly the production cap: nothing to reclaim at LevelNormal: %+v", normal)

	level.Store(int32(resourceguard.LevelArmed))
	armed := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)
	require.Equal(t, 2, armed.Evicted,
		"Armed halves the heavy cap 4 -> 2, with the documented floor clamped to what was configured: %+v",
		armed)
	require.Equal(t, 2, armed.EvictedByUnit[ResidencyUnitHeavy], "result=%+v", armed)

	stored, enabled := fixture.manager.DeferredReclaimPolicy()
	require.True(t, enabled)
	require.Equal(t, 4, stored.MaxExpandedPerUnit[ResidencyUnitHeavy],
		"the sweep must scale a COPY: mutating the stored map would change the operator's policy on "+
			"the first pressure event and no diagnostic could see the difference")

	level.Store(int32(resourceguard.LevelNormal))
	recovered := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)
	require.Equal(t, 4, recovered.Expanded)
	require.Zero(t, recovered.Evicted,
		"after pressure returns to Normal the configured cap is 4 again; evicting here means the "+
			"Armed sweep's compressed per-unit map was carried forward: %+v", recovered)
}
