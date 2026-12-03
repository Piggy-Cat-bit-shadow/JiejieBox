package option

import (
	"net/netip"

	"github.com/sagernet/sing/common/json/badoption"
)

type WireGuardEndpointOptions struct {
	System       bool                             `json:"system,omitempty"`
	Name         string                           `json:"name,omitempty"`
	MTU          uint32                           `json:"mtu,omitempty"`
	Address      badoption.Listable[netip.Prefix] `json:"address"`
	PrivateKey   string                           `json:"private_key"`
	ListenPort   uint16                           `json:"listen_port,omitempty"`
	Peers        []WireGuardPeer                  `json:"peers,omitempty"`
	UDPTimeout   badoption.Duration               `json:"udp_timeout,omitempty"`
	UDPMapping   UDPNATBehavior                   `json:"udp_mapping,omitempty"`
	UDPFiltering UDPNATBehavior                   `json:"udp_filtering,omitempty"`
	UDPNATMax    uint32                           `json:"udp_nat_max,omitempty"`
	Workers      int                              `json:"workers,omitempty"`
	OnDemand     bool                             `json:"on_demand,omitempty"`
	// AmneziaWG 3.x obfuscation parameters, embedded so the fields sit at the endpoint root
	// (awg-quick layout). Effective only with the with_awg build tag; without it a non-empty
	// value is an explicit error instead of being silently sent as plain WireGuard.
	AmneziaWGOptions
	DialerOptions
}

type WireGuardPeer struct {
	Address      string                       `json:"address,omitempty"`
	Port         uint16                       `json:"port,omitempty"`
	PublicKey    string                       `json:"public_key,omitempty"`
	PreSharedKey string                       `json:"pre_shared_key,omitempty"`
	AllowedIPs   LegacyListable[netip.Prefix] `json:"allowed_ips,omitempty"`
	// PersistentKeepaliveInterval is the plain WireGuard number of seconds, or
	// the AWG 3.x inclusive "min-max" range the device re-picks from at every
	// arming. The ranged form needs the with_awg build tag: without it the
	// endpoint refuses a range instead of silently sending a fixed interval.
	PersistentKeepaliveInterval AWGRange `json:"persistent_keepalive_interval,omitempty"`
	Reserved                    []uint8  `json:"reserved,omitempty"`
}
