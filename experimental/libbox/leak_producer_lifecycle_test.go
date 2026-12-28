package libbox

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLeakReasonTracksRunningServiceAfterRetainedFailure(t *testing.T) {
	server := newApplyReportServer(t)
	require.NoError(t, server.StartOrReloadService(`{"log":{"level":"error"}}`, OverrideOptions{}))
	require.True(t, server.serviceStarted.Load(), "a successful start leaves a running service")

	malformed := decodeApplyOutcome(t, server.ApplyServiceChangeReport(`{"log":`, OverrideOptions{}))
	require.False(t, malformed.OK)
	require.Equal(t, "failed", malformed.Status)
	require.NotNil(t, malformed.Report)
	require.True(t, malformed.Report.Retained)
	require.NotNil(t, server.StartedService.Instance(), "the refused reload leaves the old Box running")
	require.True(t, server.serviceStarted.Load(), "a retained failure must still report a stop, not a start error")
}

func TestCommandServerCloseConcurrent(t *testing.T) {
	server := newApplyReportServer(t)
	const callers = 8
	var waitGroup sync.WaitGroup
	gate := make(chan struct{})
	for range callers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-gate
			server.Close()
		}()
	}
	close(gate)
	waitGroup.Wait()
}
