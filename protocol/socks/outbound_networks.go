package socks

import (
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/protocol/socks"
)

// outboundNetworks reports the networks this outbound can actually carry.
//
// SOCKS4 and SOCKS4a have no UDP ASSOCIATE command. SOCKS4a can still carry UDP inside
// udp_over_tcp; SOCKS4 cannot, because UoT opens its stream to a domain name and a SOCKS4
// request only carries an IPv4 address. Reporting the configured list unchanged makes the
// router, groups, the Clash API and the physical-path validation believe the node carries
// UDP, and the error only surfaces at the dial ("socks4: udp unsupported").
func outboundNetworks(version socks.Version, options option.SOCKSOutboundOptions) ([]string, error) {
	networks := options.Network.Build()
	switch {
	case version == socks.Version5:
		return networks, nil
	case version == socks.Version4A && common.PtrValueOrDefault(options.UDPOverTCP).Enabled:
		return networks, nil
	}
	networks = common.Filter(networks, func(it string) bool {
		return it != N.NetworkUDP
	})
	if len(networks) == 0 {
		if version == socks.Version4A {
			return nil, E.New("socks4a does not support UDP; enable udp_over_tcp or use version 5")
		}
		return nil, E.New("socks4 does not support UDP")
	}
	return networks, nil
}
