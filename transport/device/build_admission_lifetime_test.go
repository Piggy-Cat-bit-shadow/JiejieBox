package device

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// The lifecycle-scope context is checked DIRECTLY at the admission grant handoff. The owner-scoped
// ctx used for the wait only learns about lifecycle cancellation through an asynchronous
// AfterFunc; a permit granted in that window must be returned exactly once without building.
func TestDeferredBuildAdmissionLifecycleCancelAtGrantHandoffReturnsPermit(t *testing.T) {
	lifecycleCtx, cancelLifecycle := context.WithCancel(context.Background())
	defer cancelLifecycle()
	instance := newTestDeferred(t, nil)
	instance.SetBuildAdmissionLifetime(lifecycleCtx)
	entered := make(chan struct{})
	grant := make(chan struct{})
	var releases atomic.Int32
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		close(entered)
		<-grant
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
			}
		}, nil
	})
	done := make(chan error, 1)
	go func() {
		done <- instance.writeInbound([]*buf.Buffer{buf.NewSize(20)}, "", false)
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("ctx-less inbound demand never reached admission")
	}

	// Lifecycle is cancelled first, then the unrelated permit is granted before the asynchronous
	// ownerCtx propagation has run (this test cancels only lifecycleCtx, not the demand ctx).
	cancelLifecycle()
	close(grant)
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("handoff did not return after lifecycle cancellation")
	}
	require.EqualValues(t, 1, releases.Load(), "the racing permit must be returned exactly once")
	require.Zero(t, instance.Diagnostics().Builds, "no build may start after lifecycle cancellation")
	require.False(t, instance.Built())
}
