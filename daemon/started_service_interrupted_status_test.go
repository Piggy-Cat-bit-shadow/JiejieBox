package daemon

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// An interrupted start must return to a terminal status. If the call that interrupted it then
// exits before starting a replacement (invalid configuration, cancellation), the service used to
// stay STARTING with no instance, so every WaitStartedInstance/stream waiter blocked until its
// context deadline.
func TestAnInterruptedStartDoesNotLeaveServiceStarting(t *testing.T) {
	service := NewStartedService(ServiceOptions{Context: libboxContext(t)})
	t.Cleanup(service.Close)
	entered := make(chan struct{})
	release := make(chan struct{})
	service.beforeInstanceStart = func() {
		close(entered)
		<-release
	}
	firstDone := make(chan error, 1)
	go func() {
		_, err := service.ApplyServiceChange(context.Background(), minimalConfig, nil)
		firstDone <- err
	}()
	<-entered
	secondDone := make(chan error, 1)
	go func() {
		_, err := service.ApplyServiceChange(context.Background(), `{"log":`, nil)
		secondDone <- err
	}()
	// Let the second call cancel the starting instance and queue behind lifecycleAccess.
	time.Sleep(100 * time.Millisecond)
	close(release)
	require.NoError(t, <-firstDone)
	require.Error(t, <-secondDone)

	service.serviceAccess.RLock()
	status := service.serviceStatus.Status
	instance := service.instance
	service.serviceAccess.RUnlock()
	require.Nil(t, instance)
	require.Equal(t, ServiceStatus_IDLE, status, "an interrupted start left no instance but status %v", status)

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := service.WaitStartedInstance(ctx)
	require.ErrorIs(t, err, os.ErrInvalid, "status IDLE must fail fast for waiters, not hold them to the deadline")

	// And the service must still accept a valid start after the interrupted attempt.
	service.beforeInstanceStart = nil
	report, err := service.ApplyServiceChange(context.Background(), minimalConfig, nil)
	require.NoError(t, err)
	require.NotNil(t, report)
	require.NotNil(t, service.Instance())
}
