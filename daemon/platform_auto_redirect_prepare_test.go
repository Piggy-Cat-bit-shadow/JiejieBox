package daemon

import (
	"testing"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// TestPlatformAutoRedirectRequiredUsesTheEffectiveTun pins the decision the daemon makes before
// closing a healthy instance. The overrides have already been merged into the options, so a TUN
// with AutoRedirect true requires a Root preparation; a plain proxy, or a TUN with the override
// off, must not start a Root probe.
func TestPlatformAutoRedirectRequiredUsesTheEffectiveTun(t *testing.T) {
	require.True(t, platformAutoRedirectRequired(option.Options{
		Inbounds: []option.Inbound{
			{Type: "tun", Options: &option.TunInboundOptions{AutoRedirect: true}},
		},
	}))
	require.False(t, platformAutoRedirectRequired(option.Options{
		Inbounds: []option.Inbound{
			{Type: "tun", Options: &option.TunInboundOptions{AutoRedirect: false}},
		},
	}))
	require.True(t, platformAutoRedirectRequired(option.Options{
		Inbounds: []option.Inbound{
			{Type: "mixed", Options: &option.HTTPMixedInboundOptions{}},
			{Type: "tun", Options: &option.TunInboundOptions{AutoRedirect: true}},
		},
	}))
	require.False(t, platformAutoRedirectRequired(option.Options{
		Inbounds: []option.Inbound{
			{Type: "mixed", Options: &option.HTTPMixedInboundOptions{}},
		},
	}))
	require.False(t, platformAutoRedirectRequired(option.Options{}))
}
