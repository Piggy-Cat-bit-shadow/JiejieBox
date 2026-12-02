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
	GetInet4Address() RoutePrefixIterator
	GetInet6Address() RoutePrefixIterator
	// GetInet4LoopbackAddress and GetInet6LoopbackAddress are the addresses this TUN answers for
	// locally (option `loopback_address`). The Apple client needs them as strings to add host
	// routes to NEIPv4Settings/NEIPv6Settings.includedRoutes: the route is what makes the system
	// deliver such a packet to the TUN at all, and the core's loopback handling is what answers
	// it. Without the getters the client cannot see the addresses the core will honour, and the
	// two halves could disagree.
	GetInet4LoopbackAddress() StringIterator
	GetInet6LoopbackAddress() StringIterator
	GetDNSMode() *StringBox
	GetDNSServerAddress() (StringIterator, error)
	GetMTU() int32
	GetAutoRoute() bool
	GetStrictRoute() bool
	GetInet4RouteAddress() RoutePrefixIterator
	GetInet6RouteAddress() RoutePrefixIterator
	GetInet4RouteExcludeAddress() RoutePrefixIterator
	GetInet6RouteExcludeAddress() RoutePrefixIterator
	GetInet4RouteRange() RoutePrefixIterator
	GetInet6RouteRange() RoutePrefixIterator
	GetIncludePackage() StringIterator
	GetExcludePackage() StringIterator
	IsHTTPProxyEnabled() bool
	GetHTTPProxyServer() *StringBox
	GetHTTPProxyServerPort() int32
	GetHTTPProxyBypassDomain() StringIterator
	GetHTTPProxyMatchDomain() StringIterator
}

type RoutePrefix struct {
	address netip.Addr
	prefix  int
}

// Address and Mask return *StringBox rather than string. Both are Go-implemented accessors read
// FROM the bound language, so the generated //export wrapper puts the string's pointer into
// cmd/cgo's packed result frame - the `bulkBarrierPreWrite: unaligned arguments` shape that
// gomobile_surface_test.go exists to catch. StringBox moves the pointer into a heap object and
// leaves only a refnum in the frame. The box is the package's own established workaround
// (panic.go), and the client reads it through the Value field accessor exactly as it already
// does for TunOptions.GetDNSMode:
//
//	Swift   address.address()!.value
//	Kotlin  address.address().value
//
// The identical change was applied to TunOptions.GetHTTPProxyServer and DeprecatedNote.Message
// and BridgeSession.Name in the same sweep; the shipped call sites are listed per entry in
// gomobile_surface_test.go so the eventual artifact rebuild can be checked against them.
func (p *RoutePrefix) Address() *StringBox {
	return wrapString(p.address.String())
}

func (p *RoutePrefix) Prefix() int32 {
	return int32(p.prefix)
}

func (p *RoutePrefix) Mask() *StringBox {
	var bits int
	if p.address.Is6() {
		bits = 128
	} else {
		bits = 32
	}
	return wrapString(net.IP(net.CIDRMask(p.prefix, bits)).String())
}

func (p *RoutePrefix) String() string {
	return netip.PrefixFrom(p.address, p.prefix).String()
}

type RoutePrefixIterator interface {
	Next() *RoutePrefix
	HasNext() bool
}

func mapRoutePrefix(prefixes []netip.Prefix) RoutePrefixIterator {
	return newIterator(common.Map(prefixes, func(prefix netip.Prefix) *RoutePrefix {
		return &RoutePrefix{
			address: prefix.Addr(),
			prefix:  prefix.Bits(),
		}
	}))
}

var _ TunOptions = (*tunOptions)(nil)

type tunOptions struct {
	*tun.Options
	routeRanges []netip.Prefix
	option.TunPlatformOptions
}

func (o *tunOptions) GetInet4Address() RoutePrefixIterator {
	return mapRoutePrefix(o.Inet4Address)
}

func (o *tunOptions) GetInet6Address() RoutePrefixIterator {
	return mapRoutePrefix(o.Inet6Address)
}

func (o *tunOptions) GetInet4LoopbackAddress() StringIterator {
	return mapLoopbackAddress(o.Inet4LoopbackAddress)
}

func (o *tunOptions) GetInet6LoopbackAddress() StringIterator {
	return mapLoopbackAddress(o.Inet6LoopbackAddress)
}

// mapLoopbackAddress renders the core's addresses the way the clients compare them: IPv4-mapped
// IPv6 unmapped and any zone stripped, so "::ffff:10.7.0.1" and "10.7.0.1" are one string and a
// host route is never installed twice for the same address. Invalid entries are dropped rather
// than rendered as "<nil>", which would reach the system as a garbage route.
func mapLoopbackAddress(addresses []netip.Addr) StringIterator {
	return newIterator(common.Map(common.Filter(addresses, func(address netip.Addr) bool {
		return address.IsValid()
	}), func(address netip.Addr) string {
		return address.Unmap().WithZone("").String()
	}))
}

func (o *tunOptions) GetDNSMode() *StringBox {
	// The EFFECTIVE mode, not the raw field.
	//
	// `dns_mode` is optional: when it is empty the inbound runs in whatever mode the other options
	// imply — hijack when auto_route is on, disabled otherwise. Returning the raw field handed an empty
	// string to every consumer that asks "what DNS mode am I actually in", which reads as "unspecified"
	// and is not a mode at all. The dependency already exposes the resolution
	// (`(*tun.Options).DNSModeOrDefault`), so this is the whole fix.
	return wrapString(o.Options.DNSModeOrDefault())
}

func (o *tunOptions) GetDNSServerAddress() (StringIterator, error) {
	dnsServers, err := o.Options.DNSServerAddress()
	if err != nil {
		return nil, err
	}
	return newIterator(common.Map(dnsServers, netip.Addr.String)), nil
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

func (o *tunOptions) GetInet4RouteAddress() RoutePrefixIterator {
	return mapRoutePrefix(o.Inet4RouteAddress)
}

func (o *tunOptions) GetInet6RouteAddress() RoutePrefixIterator {
	return mapRoutePrefix(o.Inet6RouteAddress)
}

func (o *tunOptions) GetInet4RouteExcludeAddress() RoutePrefixIterator {
	return mapRoutePrefix(o.Inet4RouteExcludeAddress)
}

func (o *tunOptions) GetInet6RouteExcludeAddress() RoutePrefixIterator {
	return mapRoutePrefix(o.Inet6RouteExcludeAddress)
}

func (o *tunOptions) GetInet4RouteRange() RoutePrefixIterator {
	return mapRoutePrefix(common.Filter(o.routeRanges, func(it netip.Prefix) bool {
		return it.Addr().Is4()
	}))
}

func (o *tunOptions) GetInet6RouteRange() RoutePrefixIterator {
	return mapRoutePrefix(common.Filter(o.routeRanges, func(it netip.Prefix) bool {
		return it.Addr().Is6()
	}))
}

func (o *tunOptions) GetIncludePackage() StringIterator {
	return newIterator(o.IncludePackage)
}

func (o *tunOptions) GetExcludePackage() StringIterator {
	return newIterator(o.ExcludePackage)
}

func (o *tunOptions) IsHTTPProxyEnabled() bool {
	if o.TunPlatformOptions.HTTPProxy == nil {
		return false
	}
	return o.TunPlatformOptions.HTTPProxy.Enabled
}

// GetHTTPProxyServer returns the HTTP proxy address the platform should point the TUN interface at.
//
// # Why this now returns *StringBox
//
// It has the shape that the package rule exists to catch: a Go-implemented accessor read FROM the
// bound language, so it goes through the generated cgo //export wrapper and its packed result
// frame. Returning *StringBox applies the same fix GetDNSMode already uses - the pointer lives in
// a heap object and only a refnum crosses the frame.
//
// This was registered debt until the client side could move with it, because changing the result
// type rewrites the generated ObjC method from `- (NSString *)` to `- (LibboxStringBox *)` and
// the one shipped call site then has to read `.value`:
//
//	clients/apple/Library/Network/ExtensionPlatformInterface.swift
//	    options.getHTTPProxyServer()!.value
//
// That Swift change is carried in a worktree cut from the recorded clients/apple gitlink (the
// user's checkout is dirty and must not be touched), together with the other Apple call sites of
// this sweep. The clients link a PREBUILT Libbox.xcframework, so the Go signature, the Swift
// call sites and the rebuilt framework are one release unit; the register in
// gomobile_surface_test.go records each shipped call site so that unit can be verified.
func (o *tunOptions) GetHTTPProxyServer() *StringBox {
	return wrapString(o.TunPlatformOptions.HTTPProxy.Server)
}

func (o *tunOptions) GetHTTPProxyServerPort() int32 {
	return int32(o.TunPlatformOptions.HTTPProxy.ServerPort)
}

func (o *tunOptions) GetHTTPProxyBypassDomain() StringIterator {
	return newIterator(o.TunPlatformOptions.HTTPProxy.BypassDomain)
}

func (o *tunOptions) GetHTTPProxyMatchDomain() StringIterator {
	return newIterator(o.TunPlatformOptions.HTTPProxy.MatchDomain)
}
