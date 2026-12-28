package device

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// Inbound packet delivery and outbound-queue creation have no context parameter in the Device
// interface. Their admission wait must use the owner's construction context (the MASQUE endpoint
// context, cancelled by Scope.Close before any cleanup runs) instead of Background, so teardown
// never waits for an unrelated heavy-build permit.
func TestDeferredInboundAdmissionUsesDeviceContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	instance := newTestDeferred(t, nil)
	instance.options.Context = ctx
	entered := make(chan struct{})
	var acquires atomic.Int32
	instance.SetBuildAdmission(func(admissionCtx context.Context) (func(), error) {
		acquires.Add(1)
		close(entered)
		<-admissionCtx.Done()
		return nil, admissionCtx.Err()
	})
	packet := buf.NewSize(20)
	done := make(chan error, 1)
	go func() {
		done <- instance.writeInbound([]*buf.Buffer{packet}, "", false)
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("inbound demand never reached admission")
	}
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("inbound admission did not cancel with the device owner context")
	}
	require.EqualValues(t, 1, acquires.Load())
	require.Zero(t, instance.Diagnostics().Builds, "a canceled inbound admission must not build")
	require.False(t, instance.Built())
}

func TestDeferredQueueAdmissionUsesDeviceContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	instance := newTestDeferred(t, nil)
	instance.options.Context = ctx
	entered := make(chan struct{})
	instance.SetBuildAdmission(func(admissionCtx context.Context) (func(), error) {
		close(entered)
		<-admissionCtx.Done()
		return nil, admissionCtx.Err()
	})
	done := make(chan struct{})
	go func() {
		_ = instance.NewOutboundQueue(func([]*buf.Buffer) {})
		close(done)
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("queue demand never reached admission")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("outbound queue admission did not cancel with the device owner context")
	}
	require.Zero(t, instance.Diagnostics().Builds, "a canceled queue admission must not build")
	require.False(t, instance.Built())
}
