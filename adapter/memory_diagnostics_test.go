package adapter

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	tun "github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

type memoryDiagnosticsTestInbound struct {
	inboundType string
	owner       TUNMemoryOwner
}

func (i *memoryDiagnosticsTestInbound) Start(StartStage, *Scope) error { return nil }
func (i *memoryDiagnosticsTestInbound) Type() string                   { return i.inboundType }
func (i *memoryDiagnosticsTestInbound) Tag() string                    { return i.inboundType }
func (i *memoryDiagnosticsTestInbound) TUNMemoryOwner() TUNMemoryOwner {
	return i.owner
}

type memoryDiagnosticsNonTUNInbound struct{}

func (i *memoryDiagnosticsNonTUNInbound) Start(StartStage, *Scope) error { return nil }
func (i *memoryDiagnosticsNonTUNInbound) Type() string                   { return "socks" }
func (i *memoryDiagnosticsNonTUNInbound) Tag() string                    { return "socks" }

type memoryDiagnosticsTestOwner struct {
	observation  TUNMemoryObservation
	passiveCalls int
	activeCalls  int
}

func (o *memoryDiagnosticsTestOwner) TUNMemoryObservation() TUNMemoryObservation {
	o.activeCalls++
	return o.observation
}
func (o *memoryDiagnosticsTestOwner) TUNMemoryPassiveObservation() TUNMemoryObservation {
	o.passiveCalls++
	return o.observation
}
func (o *memoryDiagnosticsTestOwner) PublishTUNMemoryPermit(TUNMemoryExecutionPermit) {}
func (o *memoryDiagnosticsTestOwner) RevokeTUNMemoryPermit()                          {}
func (o *memoryDiagnosticsTestOwner) TrimTUNMemoryWithPermit(uint64, TUNMemoryExecutionPermit) TUNMemoryTrimResult {
	return TUNMemoryTrimResult{}
}

type memoryDiagnosticsTestInboundManager struct {
	inbounds []Inbound
}

func (m *memoryDiagnosticsTestInboundManager) Start(StartStage, *Scope) error { return nil }
func (m *memoryDiagnosticsTestInboundManager) Inbounds() []Inbound            { return m.inbounds }
func (m *memoryDiagnosticsTestInboundManager) Get(string) (Inbound, bool)     { return nil, false }
func (m *memoryDiagnosticsTestInboundManager) Create(context.Context, Router, log.ContextLogger, string, string, any) error {
	return nil
}

// TestCollectTUNMemoryDiagnosticsKeepsMissingHoldersVisible checks the multi-holder walk: a
// provider-capable inbound with no live owner is listed as OwnerFound=false (unknown), an inbound
// without the capability is not a TUN holder at all, and a live owner's scalar snapshot is copied.
func TestCollectTUNMemoryDiagnosticsKeepsMissingHoldersVisible(t *testing.T) {
	owner := &memoryDiagnosticsTestOwner{observation: TUNMemoryObservation{
		Available:  true,
		Generation: 42,
		Snapshot:   tun.TUNMemorySnapshot{Running: true, ReadSlotBytes: 4096},
	}}
	manager := &memoryDiagnosticsTestInboundManager{inbounds: []Inbound{
		&memoryDiagnosticsTestInbound{inboundType: "tun", owner: owner},
		&memoryDiagnosticsTestInbound{inboundType: "tun"},
		&memoryDiagnosticsNonTUNInbound{},
	}}
	// The second inbound is provider-capable with no live owner (it must be listed as unknown);
	// the third has no capability at all and is not a TUN holder.
	diagnostics := CollectTUNMemoryDiagnostics(manager)
	require.Len(t, diagnostics.Holders, 2)
	require.True(t, diagnostics.Holders[0].OwnerFound)
	require.True(t, diagnostics.Holders[0].Observation.Available)
	require.Equal(t, int64(4096), diagnostics.Holders[0].Observation.ReadSlotBytes)
	require.Equal(t, uint64(42), diagnostics.Holders[0].Observation.Generation)
	require.Equal(t, 1, owner.passiveCalls, "the report must prefer the passive read")
	require.Zero(t, owner.activeCalls, "the report must not call the oomkiller's reaping read")
	require.False(t, diagnostics.Holders[1].OwnerFound)
	require.False(t, diagnostics.Holders[1].Observation.Available)
}

// TestPassiveTUNMemoryObservationDoesNotReapAbandonedTrim proves the report path can read the
// same owner value without advancing the abandoned-trim conflict state. The oomkiller's
// TUNMemoryObservation still reaps a terminal receipt as before (the last assertion).
func TestPassiveTUNMemoryObservationDoesNotReapAbandonedTrim(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{Running: true, ReadSlotBytes: 512 << 10, ReadBatchCeiling: 16, ReadBatchLimit: 32},
		results:  make(map[uint64]tun.TUNMemoryTrimReceipt),
	}
	owner := NewTUNMemoryOwnerHandle(control)
	owner.receiptWaitLimit = time.Minute
	observation := owner.TUNMemoryObservation()
	permit := TUNMemoryExecutionPermit{
		Instance: 5, PermissionVersion: 311, Level: 2, AuthorityVersion: 8, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	done := make(chan TUNMemoryTrimResult, 1)
	go func() { done <- owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit) }()
	require.Eventually(t, func() bool {
		owner.mu.Lock()
		defer owner.mu.Unlock()
		return owner.outstanding != nil
	}, time.Second, time.Millisecond)
	require.True(t, owner.CancelTUNMemoryTrim(permit.PermissionVersion, permit))
	<-done

	control.mu.Lock()
	control.results[permit.PermissionVersion] = tun.TUNMemoryTrimReceipt{
		ActionID: permit.PermissionVersion, DirectiveVersion: 1, Executed: true, Reason: "trimmed-late",
	}
	control.mu.Unlock()

	passive := owner.TUNMemoryPassiveObservation()
	require.True(t, passive.Available)
	require.Equal(t, observation.Generation, passive.Generation)
	owner.mu.Lock()
	require.NotNil(t, owner.outstanding, "a report read must not reap the abandoned trim")
	owner.mu.Unlock()

	owner.TUNMemoryObservation()
	owner.mu.Lock()
	require.Nil(t, owner.outstanding, "the oomkiller read keeps its existing reap behavior")
	owner.mu.Unlock()
}

// TestTUNMemorySnapshotValueFromObservationCopiesTheOwnerLedger pins the host-independent value to
// the real pinned owner fields and keeps "not running" distinct from a measured zero.
func TestTUNMemorySnapshotValueFromObservationCopiesTheOwnerLedger(t *testing.T) {
	observation := TUNMemoryObservation{
		Available:  true,
		Generation: 17,
		Snapshot: tun.TUNMemorySnapshot{
			Running:           true,
			DirectiveVersion:  3,
			ReadBatchCeiling:  32,
			FreezeReadGrowth:  true,
			ReadBatchLimit:    16,
			ReadSlotsLive:     4,
			ReadSlotBytes:     1 << 20,
			HandedReadBuffers: 2,
			HandedReadBytes:   2 << 20,
			SlabsLive:         3,
			SlabsCached:       5,
			SlabsReusable:     4,
			SlabLogicalBytes:  3 << 20,
			SlabMappedBytes:   4 << 20,
			Flows:             7,
			FlowMapHighWater:  9,
			FlowMapRebuilds:   2,
		},
	}
	value := TUNMemorySnapshotValueFromObservation(observation)
	require.True(t, value.Available)
	require.True(t, value.Running)
	require.Equal(t, uint64(17), value.Generation)
	require.Equal(t, uint64(3), value.DirectiveVersion)
	require.Equal(t, int64(1<<20), value.ReadSlotBytes)
	require.Equal(t, int64(2<<20), value.HandedReadBytes)
	require.Equal(t, int64(3<<20), value.SlabLogicalBytes)
	require.Equal(t, 7, value.Flows)

	stopped := TUNMemorySnapshotValueFromObservation(TUNMemoryObservation{
		Available:  false,
		Generation: 18,
		Snapshot:   tun.TUNMemorySnapshot{Running: false, ReadSlotBytes: 1 << 20},
	})
	require.False(t, stopped.Available)
	require.False(t, stopped.Running)
	require.Equal(t, uint64(18), stopped.Generation)
}
