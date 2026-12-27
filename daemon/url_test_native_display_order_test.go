package daemon

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/urltest"
	"github.com/stretchr/testify/require"
)

func TestNativeManualDisplayOrdersByProbeStartNotCompletion(t *testing.T) {
	history := urltest.NewHistoryStorage()
	const tag = "node"
	scope := urltest.MeasurementScope{}
	tagEpoch, scopeEpoch := history.EvidenceStamp(tag, scope)
	ownership := urltest.EvidenceOwnership{TagEpoch: tagEpoch, ScopeEpoch: scopeEpoch}
	base := time.Unix(1_800_000_000, 0)

	newerAttempt := base.Add(2 * time.Second)
	newerProbe := newerAttempt.Add(10 * time.Millisecond)
	newerCompleted := newerProbe.Add(20 * time.Millisecond)
	recordNativeManualDisplay(history, tag, scope, 35,
		newerProbe, newerAttempt, newerCompleted, ownership, true)

	olderAttempt := base
	olderProbe := base.Add(5 * time.Millisecond)
	olderCompleted := newerCompleted.Add(time.Second)
	recordNativeManualDisplay(history, tag, scope, 1,
		olderProbe, olderAttempt, olderCompleted, ownership, true)

	legacy := history.LoadURLTestHistory(tag)
	require.NotNil(t, legacy)
	require.EqualValues(t, 35, legacy.Delay)
	require.Equal(t, newerProbe, legacy.Time)
	result, loaded := history.LoadDisplayResult(tag)
	require.True(t, loaded)
	require.EqualValues(t, 35, result.Delay)
	require.Equal(t, newerProbe, result.StartedAt)
	require.Equal(t, newerCompleted, result.CompletedAt)
}

func TestNativeManualDisplayOlderFailureCannotReplaceNewerResult(t *testing.T) {
	history := urltest.NewHistoryStorage()
	const tag = "node"
	scope := urltest.MeasurementScope{}
	tagEpoch, scopeEpoch := history.EvidenceStamp(tag, scope)
	ownership := urltest.EvidenceOwnership{TagEpoch: tagEpoch, ScopeEpoch: scopeEpoch}
	base := time.Unix(1_800_000_000, 0)

	newerAttempt := base.Add(2 * time.Second)
	newerProbe := newerAttempt.Add(10 * time.Millisecond)
	newerCompleted := newerProbe.Add(20 * time.Millisecond)
	recordNativeManualDisplay(history, tag, scope, 41,
		newerProbe, newerAttempt, newerCompleted, ownership, true)
	olderAttempt := base
	olderCompleted := newerCompleted.Add(time.Second)
	recordNativeManualDisplay(history, tag, scope, 0,
		time.Time{}, olderAttempt, olderCompleted, ownership, false)

	legacy := history.LoadURLTestHistory(tag)
	require.NotNil(t, legacy)
	require.EqualValues(t, 41, legacy.Delay)
	require.Equal(t, newerProbe, legacy.Time)
	result, loaded := history.LoadDisplayResult(tag)
	require.True(t, loaded)
	require.EqualValues(t, 41, result.Delay)
	require.Equal(t, newerProbe, result.StartedAt)
	require.Equal(t, newerCompleted, result.CompletedAt)
}
