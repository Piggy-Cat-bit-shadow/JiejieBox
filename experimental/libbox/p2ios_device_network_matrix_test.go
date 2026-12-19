//go:build p2ios

package libbox

import (
	"context"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

type deviceNetworkTwoAxisPlatform struct {
	deviceAxisPlatform
	listener   InterfaceUpdateListener
	interfaces []NetworkInterface
}

func (p *deviceNetworkTwoAxisPlatform) StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error {
	p.listener = listener
	return nil
}

func (*deviceNetworkTwoAxisPlatform) CloseDefaultInterfaceMonitor(InterfaceUpdateListener) error {
	return nil
}
func (*deviceNetworkTwoAxisPlatform) UnderNetworkExtension() bool   { return false }
func (*deviceNetworkTwoAxisPlatform) UnderAppStore() bool           { return false }
func (*deviceNetworkTwoAxisPlatform) IncludeAllNetworks() bool      { return false }
func (*deviceNetworkTwoAxisPlatform) UsePlatformShell() bool        { return false }
func (*deviceNetworkTwoAxisPlatform) UsePlatformBridge() bool       { return false }
func (*deviceNetworkTwoAxisPlatform) UsePlatformAutoRedirect() bool { return false }
func (*deviceNetworkTwoAxisPlatform) ClearDNSCache()                {}
func (*deviceNetworkTwoAxisPlatform) ReadWIFIState() WIFIState      { return WIFIState{} }
func (p *deviceNetworkTwoAxisPlatform) GetInterfaces() ([]NetworkInterface, error) {
	return p.interfaces, nil
}

func TestRealDeviceNetworkAxesStayIndependentThroughWakeAndUnlock(t *testing.T) {
	ctx := libboxContextForDeviceAxis(t)
	platform := new(deviceNetworkTwoAxisPlatform)
	interfaces, err := net.Interfaces()
	require.NoError(t, err)
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil || len(addresses) == 0 {
			continue
		}
		platform.interfaces = append(platform.interfaces, NetworkInterface{Name: iface.Name, Index: int32(iface.Index), Flags: int32(syscall.IFF_UP), MTU: int32(iface.MTU)})
		if len(platform.interfaces) == 2 {
			break
		}
	}
	require.Len(t, platform.interfaces, 2, "p2ios overlay uses the real host finder and needs two available interface indices")
	first, second := platform.interfaces[0], platform.interfaces[1]
	t.Logf("monitor fixture interfaces: %s/%d and %s/%d", first.Name, first.Index, second.Name, second.Index)
	power := powerreport.NewManager()
	wrapper := &platformInterfaceWrapper{iif: platform, powerManager: power}
	service.MustRegister[*powerreport.Manager](ctx, power)
	service.MustRegister[adapter.PlatformInterface](ctx, wrapper)
	started := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	t.Cleanup(func() { _ = started.CloseService(); started.Close() })
	server := &CommandServer{StartedService: started, powerManager: power, platformWrapper: wrapper}
	require.NoError(t, started.StartOrReloadService(context.Background(), "{\"log\":{\"level\":\"error\"},\"route\":{\"auto_detect_interface\":true}}", nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	nm := instance.Box().Network()
	require.Same(t, nm, wrapper.networkManager)
	require.NotNil(t, platform.listener, "real monitor must register its listener")
	registration, ok := platform.listener.(*interfaceUpdateListenerRegistration)
	require.True(t, ok)
	require.Same(t, nm.InterfaceMonitor(), registration.platformDefaultInterfaceMonitor)
	pm := instance.PauseManager()
	require.True(t, pm.IsNetworkPaused(), "no default interface has been published yet")

	// The listener refreshes its list, finds this index, then publishes to NetworkManager.
	platform.listener.UpdateDefaultInterface(first.Name, first.Index, false, false)
	iface, err := nm.InterfaceFinder().ByIndex(int(first.Index))
	require.NoError(t, err)
	require.Equal(t, first.Name, iface.Name)
	require.NotNil(t, nm.InterfaceMonitor().DefaultInterface())
	require.False(t, pm.IsNetworkPaused(), "the installed monitor must wake the network immediately")

	server.Pause()
	require.True(t, pm.IsDevicePaused())
	platform.listener.UpdateDefaultInterface("", -1, false, false)
	require.True(t, pm.IsNetworkPaused())
	server.Wake()
	server.ReconcileLockState(true)
	require.True(t, pm.IsDevicePaused(), "a locked background wake must preserve device pause")
	require.True(t, pm.IsNetworkPaused())

	platform.listener.UpdateDefaultInterface(second.Name, second.Index, true, false)
	require.False(t, pm.IsNetworkPaused())
	require.True(t, pm.IsDevicePaused())
	require.EqualValues(t, second.Index, nm.InterfaceMonitor().DefaultInterface().Index)
	transition, ok := nm.(adapter.NetworkTransitionState)
	require.True(t, ok)
	require.Eventually(t, transition.NetworkTransitionStable, 5*time.Second, time.Millisecond)
	generation := nm.(adapter.NetworkResetCounter).NetworkResetGeneration()
	platform.listener.UpdateDefaultInterface(second.Name, second.Index, true, false)
	require.Equal(t, generation, nm.(adapter.NetworkResetCounter).NetworkResetGeneration())

	server.WakeNow()
	require.False(t, pm.IsDevicePaused())
	require.False(t, pm.IsNetworkPaused())
}
