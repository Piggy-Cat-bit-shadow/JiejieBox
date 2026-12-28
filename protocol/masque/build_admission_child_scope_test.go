//go:build with_quic

package masque

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// Box.New supplies the endpoint's construction context before creating the lifecycle scope.
// Closing that child scope cancels scope.Context but leaves the construction context live.
// Pending admission for ctx-less inbound/queue demands must follow BOTH, otherwise Scope.Close
// waits for the session loop (client.Close, registered after the device) which is still blocked
// in admission while device.Close cannot run. This test reproduces that cleanup shape without
// a live loopback session: a later-added scope cleanup waits for the pending inbound admission.
func TestChildLifecycleScopeCancelsPendingInboundAdmission(t *testing.T) {
	endpoint, scope := newCostEndpoint(t, baseCostOptions())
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

	inboundDone := make(chan error, 1)
	go func() {
		inboundDone <- facade.WriteInboundBuffers([]*buf.Buffer{buf.NewSize(20)})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("ctx-less inbound demand never reached admission")
	}

	// Added after Initialize's tunnelDevice.Close, so reverse cleanup order runs this first,
	// exactly as PostStart's c.client.Close (session loop) waits behind the inbound admission.
	admissionReleased := make(chan struct{})
	scope.Add(func() error {
		<-admissionReleased
		return nil
	})
	go func() {
		<-inboundDone
		close(admissionReleased)
	}()

	closeDone := make(chan error, 1)
	go func() { closeDone <- scope.Close() }()
	select {
	case err := <-closeDone:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("Scope.Close blocked behind pending admission after its lifecycle context was cancelled")
	}
	require.False(t, facade.Built(), "a cancelled child-scope endpoint must not build a device")
	require.Zero(t, facade.Diagnostics().Builds)
}
