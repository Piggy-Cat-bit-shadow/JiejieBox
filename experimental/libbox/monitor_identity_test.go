package libbox

import (
	"testing"

	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

type identityRecordingPlatform struct {
	PlatformInterface
	starts []InterfaceUpdateListener
	closes []InterfaceUpdateListener
}

func (p *identityRecordingPlatform) StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error {
	p.starts = append(p.starts, listener)
	return nil
}

func (p *identityRecordingPlatform) CloseDefaultInterfaceMonitor(listener InterfaceUpdateListener) error {
	p.closes = append(p.closes, listener)
	return nil
}

func newIdentityMonitor(platform *identityRecordingPlatform) *platformDefaultInterfaceMonitor {
	return &platformDefaultInterfaceMonitor{
		platformInterfaceWrapper: &platformInterfaceWrapper{iif: platform},
		logger:                   logger.NOP(),
	}
}

func TestMonitorRegistrationIdentityIsStableAcrossStartAndClose(t *testing.T) {
	platform := new(identityRecordingPlatform)
	monitor := newIdentityMonitor(platform)

	require.NoError(t, monitor.Start())
	require.Len(t, platform.starts, 1)
	require.NoError(t, monitor.Close())
	require.Len(t, platform.closes, 1)

	startID := platform.starts[0].Identity()
	closeID := platform.closes[0].Identity()
	require.NotZero(t, startID)
	require.Equal(t, startID, closeID,
		"the host must receive the same stable identity on the close crossing")
}

func TestMonitorRegistrationIdentityIsOneShotAndUniqueAcrossMonitors(t *testing.T) {
	platform := new(identityRecordingPlatform)
	firstMonitor := newIdentityMonitor(platform)
	secondMonitor := newIdentityMonitor(platform)

	require.NoError(t, firstMonitor.Start())
	require.NoError(t, firstMonitor.Close())
	require.Error(t, firstMonitor.Start(),
		"a closed monitor is one-shot; a second Start must not create a registration whose callbacks the closed fence rejects")
	require.NoError(t, secondMonitor.Start())

	require.Len(t, platform.starts, 2)
	firstID := platform.starts[0].Identity()
	secondID := platform.starts[1].Identity()
	require.NotZero(t, firstID)
	require.NotEqual(t, firstID, secondID,
		"concurrent monitors in one process must not share a registration identity")
	require.Equal(t, firstID, platform.starts[0].Identity(),
		"the first registration's identity must stay frozen after the monitor closes")
}

func TestMonitorRegistrationIdentityIsVisibleAfterClose(t *testing.T) {
	platform := new(identityRecordingPlatform)
	monitor := newIdentityMonitor(platform)
	require.NoError(t, monitor.Start())
	require.NoError(t, monitor.Close())
	require.Error(t, monitor.Start())

	startListener := platform.starts[0]
	closeListener := platform.closes[0]
	require.Equal(t, startListener.Identity(), closeListener.Identity())
	require.Len(t, platform.starts, 1, "the rejected second Start must not reach the platform")
}

func TestMonitorRegistrationRejectsASecondStartBeforeClose(t *testing.T) {
	platform := new(identityRecordingPlatform)
	monitor := newIdentityMonitor(platform)
	require.NoError(t, monitor.Start())
	require.Error(t, monitor.Start())
	require.Len(t, platform.starts, 1)
	require.NoError(t, monitor.Close())
	require.Len(t, platform.closes, 1)
	require.Equal(t, platform.starts[0].Identity(), platform.closes[0].Identity())
}

func TestClosedMonitorRegistrationRejectsLateCallbacks(t *testing.T) {
	platform := new(identityRecordingPlatform)
	monitor := newIdentityMonitor(platform)
	require.NoError(t, monitor.Start())
	listener := platform.starts[0]
	require.NoError(t, monitor.Close())

	listener.UpdateNetworkPath("stale")
	listener.UpdateDefaultInterface("stale0", 7, true, true)
	require.Empty(t, monitor.lastNetworkPath)
	require.False(t, monitor.defaultInterfaceInitialized)
}
