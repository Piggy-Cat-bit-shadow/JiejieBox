package daemon

// The platform auto-redirect capability cache in protocol/tun is keyed by the platform wrapper. A
// whole-Box reload closes the old Box at daemon/started_service.go:684 and builds the replacement at
// :763 from the SAME wrapper, so a probe for that wrapper can publish in the window between the two.
// `applyServiceChange` pins the wrapper across the window and releases it on every exit; these tests
// pin that pairing: the protection is visible while the replacement is being built, and it is back to
// zero after success, after a failed rebuild and after an interrupted start.

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-box/protocol/tun"
	singtun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// handoffTestPlatform is the smallest platform implementation a Box can build and start with
// `minimalConfig`: nothing is provided by the platform, every capability answers "no", and the
// methods a minimal Box does call unconditionally are no-ops. The embedded nil interface is
// deliberate - any other method reaching it is a call these tests did not expect.
type handoffTestPlatform struct {
	adapter.PlatformInterface

	// prepareResult is what the explicit Root preparation returns; zero is "ready". The default
	// zero is harmless because the daemon only asks on Android (the tests that exercise the Root
	// path set this and platformAutoRedirectPreparationOS).
	prepareResult  int32
	prepareResults []int32
	prepareCalls   int
	// recheckStarted/recheckRelease let a cancellation test hold the second (pre-teardown)
	// platform call open, cancel the request, and then release it.
	recheckStarted chan struct{}
	recheckRelease chan struct{}
}

func (p *handoffTestPlatform) PreparePlatformAutoRedirect() (int32, error) {
	index := p.prepareCalls
	p.prepareCalls++
	if index == 1 && p.recheckStarted != nil {
		close(p.recheckStarted)
		if p.recheckRelease != nil {
			<-p.recheckRelease
		}
	}
	if index < len(p.prepareResults) {
		return p.prepareResults[index], nil
	}
	return p.prepareResult, nil
}

func (p *handoffTestPlatform) Initialize(adapter.NetworkManager) error { return nil }

func (p *handoffTestPlatform) UsePlatformAutoDetectInterfaceControl() bool { return false }

func (p *handoffTestPlatform) AutoDetectInterfaceControl(fd int) error { return nil }

func (p *handoffTestPlatform) UsePlatformInterface() bool { return false }

func (p *handoffTestPlatform) OpenInterface(options *singtun.Options, platformOptions option.TunPlatformOptions) (singtun.Tun, error) {
	return nil, nil
}

func (p *handoffTestPlatform) ProcessPlatformOptions(options option.TunPlatformOptions) error {
	return nil
}

func (p *handoffTestPlatform) UsePlatformDefaultInterfaceMonitor() bool { return false }

func (p *handoffTestPlatform) CreateDefaultInterfaceMonitor(logger logger.Logger) singtun.DefaultInterfaceMonitor {
	return nil
}

func (p *handoffTestPlatform) UsePlatformNetworkInterfaces() bool { return false }

func (p *handoffTestPlatform) NetworkInterfaces() ([]adapter.NetworkInterface, error) {
	return nil, nil
}

func (p *handoffTestPlatform) UnderNetworkExtension() bool { return false }

func (p *handoffTestPlatform) NetworkExtensionIncludeAllNetworks() bool { return false }

func (p *handoffTestPlatform) ClearDNSCache() {}

func (p *handoffTestPlatform) RequestPermissionForWIFIState() error { return nil }

func (p *handoffTestPlatform) ReadWIFIState(ctx context.Context) adapter.WIFIState {
	return adapter.WIFIState{}
}

func (p *handoffTestPlatform) UsePlatformConnectionOwnerFinder() bool { return false }

func (p *handoffTestPlatform) FindConnectionOwner(request *adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	return nil, nil
}

func (p *handoffTestPlatform) UsePlatformWIFIMonitor() bool { return false }

func (p *handoffTestPlatform) UsePlatformNotification() bool { return false }

func (p *handoffTestPlatform) SendNotification(notification *adapter.Notification) error { return nil }

func (p *handoffTestPlatform) CancelNotification(identifier string, typeID int32) error { return nil }

func (p *handoffTestPlatform) MyInterfaceAddress() []netip.Addr { return nil }

func (p *handoffTestPlatform) UsePlatformNeighborResolver() bool { return false }

func (p *handoffTestPlatform) StartNeighborMonitor(listener adapter.NeighborUpdateListener) error {
	return nil
}

func (p *handoffTestPlatform) CloseNeighborMonitor(listener adapter.NeighborUpdateListener) error {
	return nil
}

func (p *handoffTestPlatform) UsePlatformShell() bool { return false }

func (p *handoffTestPlatform) CheckPlatformShell() error { return nil }

func (p *handoffTestPlatform) OpenShellSession(user *adapter.PlatformUser, command string, env []string, term string, rows int32, cols int32) (adapter.ShellSession, error) {
	return nil, nil
}

func (p *handoffTestPlatform) LookupUser(username string) (*adapter.PlatformUser, error) {
	return nil, nil
}

func (p *handoffTestPlatform) LookupSFTPServer() (string, error) { return "", nil }

func (p *handoffTestPlatform) ReadSystemSSHHostKey() ([]byte, error) { return nil, nil }

func (p *handoffTestPlatform) TailscaleHostname() string { return "" }

func (p *handoffTestPlatform) UsePlatformBridge() bool { return false }

func (p *handoffTestPlatform) CreateBridge(options adapter.BridgeOptions) (adapter.BridgeSession, error) {
	return nil, nil
}

func (p *handoffTestPlatform) UsePlatformAutoRedirect() bool { return false }

func (p *handoffTestPlatform) CreateAutoRedirect(options adapter.AutoRedirectOptions) (adapter.AutoRedirectSession, error) {
	return nil, nil
}

// newPlatformHandoffService builds the service libbox builds, with the platform wrapper registered in
// the same context the Box is created from.
func newPlatformHandoffService(t *testing.T) (*StartedService, *handoffTestPlatform) {
	t.Helper()
	platformInterface := &handoffTestPlatform{}
	ctx := libboxContext(t)
	service.MustRegister[adapter.PlatformInterface](ctx, platformInterface)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(started.Close)
	return started, platformInterface
}

// TestPlatformHandoffPinIsHeldAcrossTheReloadWindow is the success path: the replacement Box is built
// while the wrapper is pinned, and the pin is gone when the reload returns.
func TestPlatformHandoffPinIsHeldAcrossTheReloadWindow(t *testing.T) {
	started, platformInterface := newPlatformHandoffService(t)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	require.Zero(t, tun.PlatformAutoRedirectPinCount(platformInterface),
		"a first start has no handoff to protect")

	var duringHandoff []int
	started.beforeInstanceStart = func() {
		duringHandoff = append(duringHandoff, tun.PlatformAutoRedirectPinCount(platformInterface))
	}
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	require.Equal(t, []int{1}, duringHandoff,
		"the replacement must be built while the wrapper is pinned")
	require.Zero(t, tun.PlatformAutoRedirectPinCount(platformInterface),
		"the handoff must return the protection when it ends")
}

// TestPlatformHandoffPinIsReturnedWhenTheRebuildFails is the failure path: the old Box is closed and
// the replacement cannot start, so the deferred release is the only thing that returns the pin.
func TestPlatformHandoffPinIsReturnedWhenTheRebuildFails(t *testing.T) {
	started, platformInterface := newPlatformHandoffService(t)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))

	err := started.StartOrReloadService(context.Background(), buildFailingConfig, nil)
	require.Error(t, err, "the candidate cannot start after the old Box is closed")
	require.Zero(t, tun.PlatformAutoRedirectPinCount(platformInterface),
		"a failed rebuild must return the handoff protection instead of leaking it")
}

// TestPlatformHandoffPinIsReturnedWhenTheStartIsInterrupted is the interrupted path: the replacement
// is built, the start is interrupted and the Box is discarded; the pin must still come back.
func TestPlatformHandoffPinIsReturnedWhenTheStartIsInterrupted(t *testing.T) {
	started, platformInterface := newPlatformHandoffService(t)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	started.beforeInstanceStart = started.interruptStart

	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	require.Zero(t, tun.PlatformAutoRedirectPinCount(platformInterface),
		"an interrupted start must return the handoff protection")
}
