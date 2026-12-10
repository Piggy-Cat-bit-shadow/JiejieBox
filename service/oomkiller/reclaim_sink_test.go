package oomkiller

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type forwardedReclaim struct {
	OperationID string
	Kind        string
	Stage       string
	Before      uint64
	After       uint64
	Gain        uint64
	LowYield    bool
	CooldownAt  time.Time
}

type recordingReclaimSink struct {
	access sync.Mutex
	items  []forwardedReclaim
}

func (s *recordingReclaimSink) RecordReclaim(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string) {
	s.access.Lock()
	defer s.access.Unlock()
	s.items = append(s.items, forwardedReclaim{
		Kind: kind, Stage: stage, Before: beforeBytes, After: afterBytes, Gain: gainBytes,
		LowYield: lowYield, CooldownAt: cooldownUntil, OperationID: operationID,
	})
}

func (s *recordingReclaimSink) snapshot() []forwardedReclaim {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]forwardedReclaim(nil), s.items...)
}

type reclaimSinkFunc func(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string)

func (f reclaimSinkFunc) RecordReclaim(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string) {
	f(kind, stage, at, beforeBytes, afterBytes, gainBytes, lowYield, cooldownUntil, operationID)
}

// One completed action is forwarded verbatim, and the observer's own accounting is unchanged.
func TestReclaimObserverForwardsCompletedActions(t *testing.T) {
	observer := newReclaimObserver()
	sink := &recordingReclaimSink{}
	observer.SetSink(sink)

	cooldown := time.Now().Add(time.Minute)
	observer.record(reclaimActionRecord{
		Kind:          reclaimActionKindIdle,
		OperationID:   "op-1",
		Stage:         reclaimLayerRuntime,
		At:            time.Now(),
		BeforeBytes:   2048,
		AfterBytes:    1024,
		GainBytes:     1024,
		LowYield:      true,
		CooldownUntil: cooldown,
	})
	observer.record(reclaimActionRecord{Kind: reclaimActionKindPostClose, Stage: reclaimLayerPools})

	items := sink.snapshot()
	require.Len(t, items, 2)
	require.Equal(t, reclaimActionKindIdle, items[0].Kind)
	require.Equal(t, reclaimLayerRuntime, items[0].Stage)
	require.EqualValues(t, 2048, items[0].Before)
	require.EqualValues(t, 1024, items[0].After)
	require.EqualValues(t, 1024, items[0].Gain)
	require.Equal(t, "op-1", items[0].OperationID)
	require.True(t, items[0].LowYield)
	require.Equal(t, cooldown, items[0].CooldownAt)
	require.Equal(t, reclaimActionKindPostClose, items[1].Kind)

	// The observer keeps its own history: the sink is additive, not a replacement.
	snapshot := observer.snapshot(time.Now())
	require.EqualValues(t, 2, snapshot.Actions)
	require.Len(t, snapshot.Recent, 2)
}

// The forwarder must run after the observer releases its lock. A sink that reads the observer
// would deadlock otherwise, so a completed snapshot from inside the sink is the proof.
func TestReclaimSinkRunsOutsideTheObserverLock(t *testing.T) {
	observer := newReclaimObserver()
	done := make(chan struct{})
	observer.SetSink(reclaimSinkFunc(func(string, string, time.Time, uint64, uint64, uint64, bool, time.Time, string) {
		_ = observer.snapshot(time.Now())
		close(done)
	}))
	observer.record(reclaimActionRecord{Kind: reclaimActionKindIdle})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the reclaim sink ran while the observer lock was held")
	}
}

// No sink is a normal configuration: recording must stay a no-op rather than a panic.
func TestReclaimObserverWithoutSinkRecords(t *testing.T) {
	observer := newReclaimObserver()
	observer.record(reclaimActionRecord{Kind: reclaimActionKindCrisis})
	require.EqualValues(t, 1, observer.snapshot(time.Now()).Actions)

	var nilObserver *reclaimObserver
	nilObserver.record(reclaimActionRecord{})
	nilObserver.SetSink(&recordingReclaimSink{})
}
