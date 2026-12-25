package oomkiller

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestSnapshotPayloadAutomaticUsesLightAndManualUsesFull pins the cost split: pressure/reset
// snapshots take the light callback only; WriteReport (manual) takes the full callback and is
// still allowed after the automatic path used its light bundle.
func TestSnapshotPayloadAutomaticUsesLightAndManualUsesFull(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	fullData := bytes.Repeat([]byte("F"), 300)
	lightData := bytes.Repeat([]byte("L"), 100)
	var fullCalls, lightCalls int
	recorder := NewRecorder(RecorderOptions{
		BasePath: basePath,
		SnapshotCallback: func(directory string, prefix string) {
			fullCalls++
			require.NoError(t, os.WriteFile(filepath.Join(directory, prefix+".full"), fullData, 0o666))
		},
		LightSnapshotCallback: func(directory string, prefix string) {
			lightCalls++
			require.NoError(t, os.WriteFile(filepath.Join(directory, prefix+".light"), lightData, 0o666))
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })

	require.NoError(t, recorder.snapshot(SnapshotReasonReset,
		memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true}, false, false))
	require.Zero(t, fullCalls, "an automatic reset snapshot must not run the full profile bundle")
	require.Equal(t, 1, lightCalls)

	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 1)
	event := snapshots[0]
	require.Equal(t, snapshotPayloadResultLight, event["snapshotPayloadResult"])
	require.Equal(t, int64(len(lightData)), recorderEventInt(t, event, "snapshotPayloadBytes"))
	_, hasDuration := event["snapshotPayloadDurationNs"].(float64)
	require.True(t, hasDuration, "the light callback duration must be recorded")
	require.Equal(t, int64(maxSnapshotPayloadBytes), recorderEventInt(t, event, "snapshotPayloadBudgetBytes"))
	require.Equal(t, int64(len(lightData)), recorderEventInt(t, event, "snapshotPayloadTotalBytes"))
	require.False(t, event["snapshotPayloadBudgetExceeded"] == true)
	_, hasSkipReason := event["snapshotPayloadSkipReason"]
	require.False(t, hasSkipReason)

	// The exported manual entry point still takes the full bundle.
	require.NoError(t, recorder.WriteReport())
	require.Equal(t, 1, fullCalls)
	snapshots = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 2)
	event = snapshots[1]
	require.Equal(t, SnapshotReasonManual, event["reason"])
	require.Equal(t, snapshotPayloadResultFull, event["snapshotPayloadResult"])
	require.Equal(t, int64(len(fullData)), recorderEventInt(t, event, "snapshotPayloadBytes"))
	require.Equal(t, int64(len(lightData)+len(fullData)), recorderEventInt(t, event, "snapshotPayloadTotalBytes"))
}

// TestSnapshotPayloadBudgetSkipsAutomaticAndStillAllowsManual drives the byte budget with tiny
// files: the light callback may cross the budget once (its bytes are still recorded and it is
// marked over budget); the next automatic snapshot is skipped with the reason, while a manual
// snapshot is still allowed to take the full callback.
func TestSnapshotPayloadBudgetSkipsAutomaticAndStillAllowsManual(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	lightData := bytes.Repeat([]byte("L"), 40)
	fullData := bytes.Repeat([]byte("F"), 60)
	var lightCalls, fullCalls int
	recorder := NewRecorder(RecorderOptions{
		BasePath: basePath,
		SnapshotCallback: func(directory string, prefix string) {
			fullCalls++
			require.NoError(t, os.WriteFile(filepath.Join(directory, prefix+".full"), fullData, 0o666))
		},
		LightSnapshotCallback: func(directory string, prefix string) {
			lightCalls++
			require.NoError(t, os.WriteFile(filepath.Join(directory, prefix+".light"), lightData, 0o666))
		},
	})
	recorder.snapshotPayloadBudgetBytes = 64
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	sample := memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true}

	require.NoError(t, recorder.snapshot(SnapshotReasonReset, sample, false, true))
	event := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))[0]
	require.Equal(t, snapshotPayloadResultLight, event["snapshotPayloadResult"])
	require.Equal(t, int64(40), recorderEventInt(t, event, "snapshotPayloadTotalBytes"))
	require.False(t, event["snapshotPayloadBudgetExceeded"] == true)

	require.NoError(t, recorder.snapshot(SnapshotReasonReset, sample, false, true))
	event = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))[1]
	require.Equal(t, snapshotPayloadResultLight, event["snapshotPayloadResult"])
	require.Equal(t, int64(80), recorderEventInt(t, event, "snapshotPayloadTotalBytes"))
	require.True(t, event["snapshotPayloadBudgetExceeded"] == true,
		"crossing the budget is recorded immediately, not hidden until the next snapshot")
	require.Equal(t, 2, lightCalls)

	// 80 >= 64: the next automatic snapshot keeps its cheap event/runtime snapshot but must
	// not call either callback again.
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, sample, false, true))
	event = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))[2]
	require.Equal(t, snapshotPayloadResultSkipped, event["snapshotPayloadResult"])
	require.Equal(t, snapshotPayloadSkipBudget, event["snapshotPayloadSkipReason"])
	require.Equal(t, int64(80), recorderEventInt(t, event, "snapshotPayloadTotalBytes"))
	require.Equal(t, int64(64), recorderEventInt(t, event, "snapshotPayloadBudgetBytes"))
	require.True(t, event["snapshotPayloadBudgetExceeded"] == true)
	_, hasBytes := event["snapshotPayloadBytes"]
	require.False(t, hasBytes, "a skipped payload writes no bytes")
	_, hasDuration := event["snapshotPayloadDurationNs"]
	require.False(t, hasDuration, "a skipped payload has no callback duration")
	require.NotEmpty(t, event["runtime"], "the cheap runtime snapshot event is still recorded")
	require.Equal(t, 2, lightCalls)

	require.NoError(t, recorder.snapshot(SnapshotReasonManual, sample, false, true))
	require.Equal(t, 1, fullCalls)
	event = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))[3]
	require.Equal(t, snapshotPayloadResultFull, event["snapshotPayloadResult"])
	require.Equal(t, int64(60), recorderEventInt(t, event, "snapshotPayloadBytes"))
	require.Equal(t, int64(140), recorderEventInt(t, event, "snapshotPayloadTotalBytes"))
	require.True(t, event["snapshotPayloadBudgetExceeded"] == true)
}

// TestSnapshotPayloadAutomaticSkipsWhenLightCallbackAbsent is the negative control for the old
// all-in-one callback: an automatic snapshot must not silently fall back to the full bundle.
func TestSnapshotPayloadAutomaticSkipsWhenLightCallbackAbsent(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	var fullCalls int
	recorder := NewRecorder(RecorderOptions{
		BasePath: basePath,
		SnapshotCallback: func(directory string, prefix string) {
			fullCalls++
			require.NoError(t, os.WriteFile(filepath.Join(directory, prefix+".full"), []byte("full"), 0o666))
		},
	})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	sample := memorySample{usage: 46 << 20}

	require.NoError(t, recorder.snapshot(SnapshotReasonReset, sample, false, true))
	require.Zero(t, fullCalls, "the full callback must not run for an automatic snapshot")
	event := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))[0]
	require.Equal(t, snapshotPayloadResultSkipped, event["snapshotPayloadResult"])
	require.Equal(t, snapshotPayloadSkipLightCallbackAbsent, event["snapshotPayloadSkipReason"])
	require.Equal(t, int64(0), recorderEventIntOrZero(event, "snapshotPayloadBytes"))

	require.NoError(t, recorder.snapshot(SnapshotReasonManual, sample, false, true))
	require.Equal(t, 1, fullCalls)
	events := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Equal(t, snapshotPayloadResultFull, events[1]["snapshotPayloadResult"])
}

func recorderEventIntOrZero(event map[string]any, field string) int64 {
	value, ok := event[field].(float64)
	if !ok {
		return 0
	}
	return int64(value)
}

// TestSnapshotPayloadFieldsStayAbsentWithoutCallbacks keeps old recorder users' events shaped as
// before when they configure no snapshot callback at all.
func TestSnapshotPayloadFieldsStayAbsentWithoutCallbacks(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 46 << 20}, false, true))
	event := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))[0]
	for _, field := range []string{
		"snapshotPayloadResult", "snapshotPayloadBytes", "snapshotPayloadDurationNs",
		"snapshotPayloadSkipReason", "snapshotPayloadTotalBytes", "snapshotPayloadBudgetBytes",
		"snapshotPayloadBudgetExceeded",
	} {
		_, exists := event[field]
		require.False(t, exists, "unexpected %s without any configured snapshot callback", field)
	}
}

// TestPeriodicSampleIsUnaffectedBySnapshotPayloadBudget pins that the ordinary timeline
// sampler stays available: it takes no snapshot callback and consumes no snapshot-payload
// budget, so exhausting the profile budget cannot silence the periodic memory sample.
func TestPeriodicSampleIsUnaffectedBySnapshotPayloadBudget(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	var fullCalls, lightCalls int
	recorder := NewRecorder(RecorderOptions{
		BasePath: basePath,
		SnapshotCallback: func(string, string) {
			fullCalls++
		},
		LightSnapshotCallback: func(string, string) {
			lightCalls++
		},
	})
	recorder.snapshotPayloadBudgetBytes = 1
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })

	recorder.sample(memorySample{usage: 46 << 20, available: 2 << 20, availableKnown: true}, pressureStateNormal, 12)
	require.Zero(t, fullCalls+lightCalls, "the periodic sampler must not invoke snapshot callbacks")
	content, err := os.ReadFile(filepath.Join(draftPath, timelineFileName))
	require.NoError(t, err)
	require.Contains(t, string(content), `"memoryBytes":48234496`)
	require.Empty(t, recorder.snapshotPayloadBytesInDraft(),
		"a plain sample writes no snapshot-* payload files")
}
