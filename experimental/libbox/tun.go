package libbox

import (
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
)

const (
	DNSModeDisabled = tun.DNSModeDisabled
	DNSModeNative   = tun.DNSModeNative
	DNSModeHijack   = tun.DNSModeHijack
)

type TunOptions interface {
	GetInet4Address() []RoutePrefix
	GetInet6Address() []RoutePrefix
	// GetInet4LoopbackAddress and GetInet6LoopbackAddress are the addresses this TUN answers for
	// locally (option `loopback_address`). The Apple client needs them as strings to add host
	// routes to NEIPv4Settings/NEIPv6Settings.includedRoutes: the route is what makes the system
	// deliver such a packet to the TUN at all, and the core's loopback handling is what answers
	// it. Without the getters the client cannot see the addresses the core will honour, and the
	// two halves could disagree.
	GetInet4LoopbackAddress() []string
	GetInet6LoopbackAddress() []string
	GetDNSMode() string
	GetDNSServerAddress() ([]string, error)
	GetMTU() int32
	GetAutoRoute() bool
	GetStrictRoute() bool
	GetInet4RouteAddress() []RoutePrefix
	GetInet6RouteAddress() []RoutePrefix
	GetInet4RouteExcludeAddress() []RoutePrefix
	GetInet6RouteExcludeAddress() []RoutePrefix
	GetInet4RouteRange() []RoutePrefix
	GetInet6RouteRange() []RoutePrefix
	GetIncludePackage() []string
	GetExcludePackage() []string
	IsHTTPProxyEnabled() bool
	GetHTTPProxyServer() string
	GetHTTPProxyServerPort() int32
	GetHTTPProxyBypassDomain() []string
	GetHTTPProxyMatchDomain() []string
}

type RoutePrefix struct {
	Address string
	Prefix  int32
	Mask    string
}

func mapRoutePrefix(prefixes []netip.Prefix) []RoutePrefix {
	return common.Map(prefixes, func(prefix netip.Prefix) RoutePrefix {
		bits := 32
		if prefix.Addr().Is6() {
			bits = 128
		}
		return RoutePrefix{
			Address: prefix.Addr().String(),
			Prefix:  int32(prefix.Bits()),
			Mask:    net.IP(net.CIDRMask(prefix.Bits(), bits)).String(),
		}
	})
}

var _ TunOptions = (*tunOptions)(nil)

type tunOptions struct {
	*tun.Options
	routeRanges []netip.Prefix
	option.TunPlatformOptions
}

func (o *tunOptions) GetInet4Address() []RoutePrefix {
	return mapRoutePrefix(o.Inet4Address)
}

func (o *tunOptions) GetInet6Address() []RoutePrefix {
	return mapRoutePrefix(o.Inet6Address)
}

func (o *tunOptions) GetInet4LoopbackAddress() []string {
	return mapLoopbackAddress(o.Inet4LoopbackAddress)
}

func (o *tunOptions) GetInet6LoopbackAddress() []string {
	return mapLoopbackAddress(o.Inet6LoopbackAddress)
}

// mapLoopbackAddress renders the core's addresses the way the clients compare them: IPv4-mapped
// IPv6 unmapped and any zone stripped, so "::ffff:10.7.0.1" and "10.7.0.1" are one string and a
// host route is never installed twice for the same address. Invalid entries are dropped rather
// than rendered as "<nil>", which would reach the system as a garbage route.
func mapLoopbackAddress(addresses []netip.Addr) []string {
	return common.Map(common.Filter(addresses, func(address netip.Addr) bool {
		return address.IsValid()
	}), func(address netip.Addr) string {
		return address.Unmap().WithZone("").String()
	})
}

func (o *tunOptions) GetDNSMode() string {
	// The EFFECTIVE mode, not the raw field.
	//
	// `dns_mode` is optional: when it is empty the inbound runs in whatever mode the other options
	// imply — hijack when auto_route is on, disabled otherwise. Returning the raw field handed an empty
	// string to every consumer that asks "what DNS mode am I actually in", which reads as "unspecified"
	// and is not a mode at all. The dependency already exposes the resolution
	// (`(*tun.Options).DNSModeOrDefault`), so this is the whole fix.
	return o.Options.DNSModeOrDefault()
}

func (o *tunOptions) GetDNSServerAddress() ([]string, error) {
	dnsServers, err := o.Options.DNSServerAddress()
	if err != nil {
		return nil, err
	}
	return common.Map(dnsServers, netip.Addr.String), nil
}

func (o *tunOptions) GetMTU() int32 {
	return int32(o.MTU)
}

func (o *tunOptions) GetAutoRoute() bool {
	return o.AutoRoute
}

func (o *tunOptions) GetStrictRoute() bool {
	return o.StrictRoute
}

func (o *tunOptions) GetInet4RouteAddress() []RoutePrefix {
	return mapRoutePrefix(o.Inet4RouteAddress)
}

func (o *tunOptions) GetInet6RouteAddress() []RoutePrefix {
	return mapRoutePrefix(o.Inet6RouteAddress)
}

func (o *tunOptions) GetInet4RouteExcludeAddress() []RoutePrefix {
	return mapRoutePrefix(o.Inet4RouteExcludeAddress)
}

func (o *tunOptions) GetInet6RouteExcludeAddress() []RoutePrefix {
	return mapRoutePrefix(o.Inet6RouteExcludeAddress)
}

func (o *tunOptions) GetInet4RouteRange() []RoutePrefix {
	return mapRoutePrefix(common.Filter(o.routeRanges, func(it netip.Prefix) bool {
		return it.Addr().Is4()
	}))
}

func (o *tunOptions) GetInet6RouteRange() []RoutePrefix {
	return mapRoutePrefix(common.Filter(o.routeRanges, func(it netip.Prefix) bool {
		return it.Addr().Is6()
	}))
}

func (o *tunOptions) GetIncludePackage() []string {
	return o.IncludePackage
}

func (o *tunOptions) GetExcludePackage() []string {
	return o.ExcludePackage
}

func (o *tunOptions) IsHTTPProxyEnabled() bool {
	if o.TunPlatformOptions.HTTPProxy == nil {
		return false
	}
	return o.TunPlatformOptions.HTTPProxy.Enabled
}

func (o *tunOptions) GetHTTPProxyServer() string {
	return o.TunPlatformOptions.HTTPProxy.Server
}

func (o *tunOptions) GetHTTPProxyServerPort() int32 {
	return int32(o.TunPlatformOptions.HTTPProxy.ServerPort)
}

func (o *tunOptions) GetHTTPProxyBypassDomain() []string {
	return o.TunPlatformOptions.HTTPProxy.BypassDomain
}

func (o *tunOptions) GetHTTPProxyMatchDomain() []string {
	return o.TunPlatformOptions.HTTPProxy.MatchDomain
}
