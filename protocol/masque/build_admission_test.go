package masque

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

type m16AdmissionMarkerKey struct{}
type m16AdmissionMarkerValue struct{}

type m16AdmissionManager struct {
	adapter.OutboundManager
	called     atomic.Bool
	markerSeen atomic.Bool
	wait       atomic.Bool
}

func (m *m16AdmissionManager) AcquireHeavyExpansionBuild(ctx context.Context) (func(), error) {
	m.called.Store(true)
	if _, ok := ctx.Value(m16AdmissionMarkerKey{}).(m16AdmissionMarkerValue); ok {
		m.markerSeen.Store(true)
	}
	if m.wait.Load() {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	var once atomic.Bool
	return func() { once.Store(true) }, nil
}

type m16AdmissionSetter struct {
	device.Device
	set     bool
	acquire func(context.Context) (func(), error)
}

func (s *m16AdmissionSetter) SetBuildAdmission(acquire func(context.Context) (func(), error)) {
	s.set = true
	s.acquire = acquire
}

func TestInstallMasqueBuildAdmissionUsesManagerAndKeepsCallerCancellation(t *testing.T) {
	manager := &m16AdmissionManager{}
	manager.wait.Store(true)
	ctx := service.ContextWithDefaultRegistry(context.Background())
	ctx = service.ContextWith[adapter.OutboundManager](ctx, manager)
	ctx = context.WithValue(ctx, m16AdmissionMarkerKey{}, m16AdmissionMarkerValue{})
	fake := &m16AdmissionSetter{}
	installMasqueBuildAdmission(ctx, fake)
	require.True(t, fake.set)
	require.NotNil(t, fake.acquire)

	dialCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := fake.acquire(dialCtx)
		done <- err
	}()
	require.Eventually(t, manager.called.Load, 2*time.Second, 10*time.Millisecond)
	require.True(t, manager.markerSeen.Load(), "construction-time context values must reach admission")
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("admission did not return after the caller context cancelled")
	}
}

func TestInstallMasqueBuildAdmissionAbsentCapabilityLeavesDeviceAlone(t *testing.T) {
	ctx := service.ContextWithDefaultRegistry(context.Background())
	fake := &m16AdmissionSetter{}
	installMasqueBuildAdmission(ctx, fake)
	require.False(t, fake.set, "no outbound manager capability means no hook is installed")
}
