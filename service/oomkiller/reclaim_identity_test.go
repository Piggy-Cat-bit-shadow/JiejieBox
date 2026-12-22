package oomkiller

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type m16IdentitySink struct {
	oldCalls int
	newCalls int
	actionID string
	source   string
}

func (s *m16IdentitySink) RecordReclaim(string, string, time.Time, uint64, uint64, uint64, bool, time.Time, string) {
	s.oldCalls++
}

func (s *m16IdentitySink) RecordReclaimWithIdentity(_ string, _ string, _ time.Time, _, _, _ uint64, _ bool, _ time.Time, _ string, actionID string, source string) {
	s.newCalls++
	s.actionID = actionID
	s.source = source
}

// TestReclaimObserverForwardsDirectorIdentityAdditively checks that a sink implementing the
// optional identity extension receives ActionID/source, while an old ReclaimEventSink still gets
// the original RecordReclaim call. The director identity event must not change the legacy
// executor aggregate (otherwise the residual post-close count would be inflated).
func TestReclaimObserverForwardsDirectorIdentityAdditively(t *testing.T) {
	observer := newReclaimObserver()
	sink := &m16IdentitySink{}
	observer.SetSink(sink)
	observer.forwardIdentity(reclaimActionRecord{
		Kind: "director", Stage: "flow-retire", At: time.Unix(1800300000, 0),
		BeforeBytes: 4096, AfterBytes: 3072, GainBytes: 1024,
		ActionID: "memory-director-i000007-000001", Source: "memory-director",
	})
	require.Equal(t, 0, sink.oldCalls, "the identity sink must receive the extended call, not the old signature")
	require.Equal(t, 1, sink.newCalls)
	require.Equal(t, "memory-director-i000007-000001", sink.actionID)
	require.Equal(t, "memory-director", sink.source)
	snapshot := observer.snapshot(time.Unix(1800300001, 0))
	require.Zero(t, snapshot.Actions, "the additive identity event must not enter the legacy action counters")
	require.Empty(t, snapshot.Recent)

	oldSink := &recordingReclaimSink{}
	observer.SetSink(oldSink)
	observer.record(reclaimActionRecord{Kind: reclaimActionKindIdle})
	require.Len(t, oldSink.snapshot(), 1, "an old sink must keep using the original ReclaimEventSink method")
	require.EqualValues(t, 1, observer.snapshot(time.Unix(1800300002, 0)).Actions)
}
