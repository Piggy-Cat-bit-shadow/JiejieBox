//go:build with_quic

package masque

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// Direct ClientEndpoint.Close() (outside the Scope cleanup order) must release a pending
// deferred-device admission wait before waiting for the session loop. Without the device.Close
// in ClientEndpoint.Close there is no context cancellation on this path.
func TestDirectEndpointCloseCancelsPendingInboundAdmission(t *testing.T) {
	endpoint, _ := newCostEndpoint(t, baseCostOptions())
	facade := deferredOf(t, endpoint)
	setter, ok := facade.(interface {
		SetBuildAdmission(func(context.Context) (func(), error))
	})
	require.True(t, ok, "the deferred facade must expose the admission hook")
	entered := make(chan struct{})
	setter.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})

	done := make(chan error, 1)
	go func() {
		done <- facade.WriteInboundBuffers([]*buf.Buffer{buf.NewSize(20)})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("ctx-less inbound demand never reached admission")
	}
	require.False(t, facade.Built())

	closed := make(chan error, 1)
	go func() { closed <- endpoint.Close() }()
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("direct ClientEndpoint.Close blocked on pending admission wait")
	}
	select {
	case err := <-done:
		require.Error(t, err, "the pending admission waiter must be released by direct Close")
	case <-time.After(2 * time.Second):
		t.Fatal("direct ClientEndpoint.Close did not release the pending inbound admission wait")
	}
	require.False(t, facade.Built(), "a cancelled endpoint must not build a device")
	require.Zero(t, facade.Diagnostics().Builds)
}
