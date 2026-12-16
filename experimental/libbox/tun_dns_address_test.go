package libbox

// The platform clients install the TUN's DNS servers whenever the effective mode is not disabled,
// independent of auto_route. The Apple client explicitly supports a split-route tunnel with an
// explicit dns_mode (ExtensionPlatformInterface.swift: "Configure tun DNS servers without auto
// route"). The old TunOptions getter asked the dependency for DNSServerAddress() on every call;
// the value-type conversion must preserve that even though the default mode with auto_route=false
// is disabled.

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"

	"github.com/stretchr/testify/require"
)

func TestTunOptionsExposeDNSServersWithoutAutoRouteWhenExplicitlyEnabled(t *testing.T) {
	options, err := newTunOptions(&tun.Options{
		AutoRoute:    false,
		DNSMode:      tun.DNSModeHijack,
		Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")},
	}, option.TunPlatformOptions{})
	require.NoError(t, err)
	require.Equal(t, tun.DNSModeHijack, options.DNSMode)
	require.Equal(t, []string{"172.19.0.2"}, options.DNSServerAddress,
		"an explicit dns_mode with auto_route=false must still expose the servers the platform has to install")
}

func TestTunOptionsOmitDNSServersWhenDNSIsDisabled(t *testing.T) {
	options, err := newTunOptions(&tun.Options{
		AutoRoute:    true,
		DNSMode:      tun.DNSModeDisabled,
		Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")},
	}, option.TunPlatformOptions{})
	require.NoError(t, err)
	require.Equal(t, tun.DNSModeDisabled, options.DNSMode)
	require.Empty(t, options.DNSServerAddress,
		"a disabled DNS mode must not ask the platform to install DNS servers")
}

func TestTunOptionsExposeDNSServersForDefaultAutoRouteMode(t *testing.T) {
	options, err := newTunOptions(&tun.Options{
		AutoRoute:    true,
		Inet4Address: []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")},
	}, option.TunPlatformOptions{})
	require.NoError(t, err)
	require.Equal(t, tun.DNSModeHijack, options.DNSMode)
	require.Equal(t, []string{"172.19.0.2"}, options.DNSServerAddress)
}
