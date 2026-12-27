package socks

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/physicalpath"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// TestSOCKSVersionNetworksRefuseDeliveredUDP is the product-level consequence of the
// advertised networks: a routing rule that proves UDP reaches a SOCKS4/4a outbound has to
// be refused at start, because the node cannot carry UDP. The positive controls keep the
// versions that do carry UDP (5, and 4a over udp_over_tcp) reachable.
func TestSOCKSVersionNetworksRefuseDeliveredUDP(t *testing.T) {
	tests := []struct {
		name        string
		version     string
		uot         bool
		wantRefused bool
	}{
		{name: "v4 default", version: "4", wantRefused: true},
		{name: "v4a default", version: "4a", wantRefused: true},
		{name: "v4a with uot", version: "4a", uot: true},
		{name: "v5 default", version: "5"},
		{name: "empty version", version: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			options := option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       tc.version,
			}
			if tc.uot {
				options.UDPOverTCP = &option.UDPOverTCPOptions{Enabled: true}
			}
			out, err := newTestOutbound(t, options)
			require.NoError(t, err)
			resolver := physicalpath.NewResolver(func(tag string) (adapter.Outbound, bool) {
				if tag == out.Tag() {
					return out, true
				}
				return nil, false
			}, physicalpath.Snapshot{})
			report, err := physicalpath.ValidateRoots(resolver, []adapter.Outbound{out}, nil,
				[]string{N.NetworkUDP}, physicalpath.Declarations{})
			require.NoError(t, err)
			if !tc.wantRefused {
				require.True(t, report.Reachable(), "networks=%v failures=%v", out.Network(), report.Failures)
				return
			}
			require.False(t, report.Reachable(),
				"a UDP route delivered to a SOCKS%s outbound that cannot carry UDP must be refused", tc.version)
			require.Len(t, report.Failures, 1)
			require.Contains(t, report.Failures[0].Reason, "does not carry udp")
		})
	}
}
