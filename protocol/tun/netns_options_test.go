package tun

// `options.NetNs` had no test: `-run 'NetNs|Netns'` matched nothing, `go test -list .` had no case
// named after the namespace, and the empty match still exited 0 - a command that could never fail.
// The option is load-bearing on Linux (the TUN device, the auto-redirect rules and the stack all
// read the resolved namespace) and it is rejected everywhere else, so both halves are pinned here.
//
// What this case does NOT prove: that a device is actually created inside the namespace. That needs
// a host with CAP_NET_ADMIN and /dev/net/tun, and it is a separate evidence level.

import (
	"encoding/json"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// netnsRecordingManager is the namespace manager the inbound asks at Start time. It records the
// question so the test can prove the inbound consulted it at all.
type netnsRecordingManager struct {
	asked []string
}

func (m *netnsRecordingManager) ResolvePath(nameOrPath string) string {
	m.asked = append(m.asked, nameOrPath)
	// A real namespace file, so the device step can open it: this case is about the wiring, not
	// about what happens to a path that does not exist (netns_device_linux_test.go covers that).
	return "/proc/self/ns/net"
}

// TestTunInboundNetNsOptionIsCarriedAndPlatformGated covers the two claims the option makes:
//
//  1. off Linux the constructor refuses it with the documented message, so a config that names a
//     namespace cannot be silently accepted on a platform that has none;
//  2. on Linux the configured name reaches the effective TUN options unchanged - the option is not
//     dropped between the configuration and the device.
func TestTunInboundNetNsOptionIsCarriedAndPlatformGated(t *testing.T) {
	var options option.TunInboundOptions
	require.NoError(t, json.Unmarshal([]byte(`{"netns": "w6-close"}`), &options))
	require.Equal(t, "w6-close", options.NetNs, "the configuration spelling must survive parsing")

	namespace := &netnsRecordingManager{}
	ctx := service.ContextWith[adapter.NetworkNamespaceManager](newStackTestContext(t), namespace)
	inbound, err := NewInbound(ctx, nil, log.NewNOPFactory().Logger(), "tun-in", options)

	if !C.IsLinux {
		require.Error(t, err, "a non-Linux platform has no network namespace to place the device in")
		require.Contains(t, err.Error(), "only supported on Linux")
		require.Empty(t, namespace.asked, "the manager must not be consulted on a platform that cannot honour it")
		return
	}

	require.NoError(t, err)
	created, isTun := inbound.(*Inbound)
	require.True(t, isTun)
	require.Equal(t, "w6-close", created.tunOptions.NetNs,
		"the configured netns must reach the TUN options the device is built from")

	// StartStateStart is where the name is resolved against the namespace manager. A missing
	// manager is legal (the context may not carry one); a present one must be asked, and the
	// resolved path - not the raw name - is what the device receives. On a host without
	// /dev/net/tun the device step fails afterwards; that failure is not this option's.
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = scope.Close() })
	startErr := created.Start(adapter.StartStateStart, scope)
	require.Equal(t, []string{"w6-close"}, namespace.asked,
		"Start must ask the namespace manager to resolve the configured name")
	require.Equal(t, "/proc/self/ns/net", created.tunOptions.NetNs,
		"the device must be built from the resolved namespace path, not the configured name")
	if startErr != nil {
		require.Contains(t, startErr.Error(), "configure tun interface",
			"the namespace resolved; a later failure belongs to the device, not to the option: %v", startErr)
	}
}

// TestTunInboundNetNsAbsentDoesNotConsultTheManager is the negative half: with no `netns` the
// manager must not be asked, and the option must stay empty. Without it, "the manager was asked"
// above would pass even if the inbound asked unconditionally.
func TestTunInboundNetNsAbsentDoesNotConsultTheManager(t *testing.T) {
	var options option.TunInboundOptions
	require.NoError(t, json.Unmarshal([]byte(`{}`), &options))
	require.Empty(t, options.NetNs)

	namespace := &netnsRecordingManager{}
	ctx := service.ContextWith[adapter.NetworkNamespaceManager](newStackTestContext(t), namespace)
	inbound, err := NewInbound(ctx, nil, log.NewNOPFactory().Logger(), "tun-in", options)
	require.NoError(t, err)
	created, isTun := inbound.(*Inbound)
	require.True(t, isTun)
	require.Empty(t, created.tunOptions.NetNs)

	_ = created.Start(adapter.StartStateStart, adapter.NewScope(ctx, log.NewNOPFactory().Logger()))
	require.Empty(t, namespace.asked, "an unset netns must not resolve anything")
}
