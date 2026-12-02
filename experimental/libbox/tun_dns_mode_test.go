package libbox

// `TunOptions.GetDNSMode` must report the mode the inbound actually runs in, not the raw field.
//
// # The defect this closes
//
// `dns_mode` is optional. When it is empty, sing-tun resolves the effective mode from the other
// options: `hijack` when `auto_route` is on, `disabled` otherwise. The libbox accessor returned
// `o.Options.DNSMode` directly, so every consumer that asked for the current mode got `""` — a value
// that is not one of the three modes and that reads as "unspecified". A client that switches on this
// string therefore had no branch for the default configuration at all.
//
// Upstream fixed it by returning `DNSModeOrDefault()`; this fork had the same line. The dependency
// already exported the resolution, so the fix is one call.

import (
	"testing"

	"github.com/sagernet/sing-tun"

	"github.com/stretchr/testify/require"
)

func TestTunOptionsReportsTheEffectiveDNSMode(t *testing.T) {
	// The default configuration: no dns_mode, auto_route on.
	autoRoute := &tunOptions{Options: &tun.Options{AutoRoute: true}}
	require.Equal(t, tun.DNSModeHijack, autoRoute.GetDNSMode().Value,
		"with dns_mode unset and auto_route on, the effective mode is hijack; the raw field would "+
			"have reported an empty string, which is not a mode")

	// No dns_mode and no auto_route: nothing hijacks, so the effective mode is disabled.
	plain := &tunOptions{Options: &tun.Options{}}
	require.Equal(t, tun.DNSModeDisabled, plain.GetDNSMode().Value,
		"with dns_mode unset and auto_route off, the effective mode is disabled")

	// An explicit setting must still win over the derivation.
	for _, mode := range []string{tun.DNSModeNative, tun.DNSModeHijack, tun.DNSModeDisabled} {
		explicit := &tunOptions{Options: &tun.Options{DNSMode: mode, AutoRoute: true}}
		require.Equal(t, mode, explicit.GetDNSMode().Value,
			"an explicit dns_mode must be reported unchanged, whatever auto_route says")
	}
}
