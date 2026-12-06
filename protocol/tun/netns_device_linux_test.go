//go:build linux

package tun

// The Linux half of the `options.NetNs` contract: the configured namespace is not just carried in
// the options, it is OPENED when the device is built. A test that only checked the field would pass
// for an option that is never read; these two cases make the difference observable through the
// error the device step returns, without needing a real TUN device:
//
//   * a path that does not exist must fail at `open netns` - that is the option being consumed,
//   * the caller's own namespace (/proc/self/ns/net) is a real namespace file, so the same step
//     must get past the open. Whatever fails afterwards belongs to the device (missing
//     /dev/net/tun, no CAP_NET_ADMIN), not to the option.

import (
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// startWithNetNs builds the inbound with the given netns path and runs the start stage that opens
// the device. The returned error is the device step's own report.
func startWithNetNs(t *testing.T, path string) error {
	t.Helper()
	ctx := newStackTestContext(t)
	inbound, err := NewInbound(ctx, nil, log.NewNOPFactory().Logger(), "tun-in",
		option.TunInboundOptions{NetNs: path})
	require.NoError(t, err)
	created, isTun := inbound.(*Inbound)
	require.True(t, isTun)
	require.Equal(t, path, created.tunOptions.NetNs,
		"the configured netns must reach the TUN options")
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = scope.Close() })
	return created.Start(adapter.StartStateStart, scope)
}

// TestTunInboundNetNsMissingNamespaceFailsAtTheOpen proves the option is consumed: a namespace the
// process cannot open is refused, and the message names the namespace path rather than a generic
// device failure.
func TestTunInboundNetNsMissingNamespaceFailsAtTheOpen(t *testing.T) {
	err := startWithNetNs(t, "/run/netns/w6-close-does-not-exist")
	require.Error(t, err, "a netns that does not exist must not silently fall back to the host namespace")
	require.Contains(t, err.Error(), "netns",
		"the failure must name the namespace option, got: %v", err)
	require.Contains(t, err.Error(), "w6-close-does-not-exist",
		"the failure must name the configured namespace, got: %v", err)
}

// TestTunInboundNetNsRealNamespaceIsOpened is the positive half: /proc/self/ns/net is a real
// namespace file, so the device step must get past opening it and fail on the device instead.
func TestTunInboundNetNsRealNamespaceIsOpened(t *testing.T) {
	err := startWithNetNs(t, "/proc/self/ns/net")
	if err == nil {
		// A host that can actually create the device: the option was honoured end to end.
		return
	}
	require.NotContains(t, err.Error(), "open netns",
		"a real namespace file must open; the device can fail afterwards, got: %v", err)
	require.True(t, strings.Contains(err.Error(), "configure tun interface"),
		"the failure must come from the device step, got: %v", err)
}
