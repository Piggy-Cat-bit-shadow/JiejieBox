package socks

import (
	"context"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// TestSOCKSVersionNetworkCapability pins the networks a socks outbound advertises for each
// version/udp_over_tcp combination. SOCKS4/4a have no UDP ASSOCIATE command; only 4a can
// carry UDP inside udp_over_tcp, because the UoT stream dials a domain name.
func TestSOCKSVersionNetworkCapability(t *testing.T) {
	tests := []struct {
		name    string
		version string
		network string
		uot     bool
		want    []string
		wantErr string
	}{
		{name: "empty version default", version: "", want: []string{N.NetworkTCP, N.NetworkUDP}},
		{name: "v5 default", version: "5", want: []string{N.NetworkTCP, N.NetworkUDP}},
		{name: "v5 explicit udp", version: "5", network: N.NetworkUDP, want: []string{N.NetworkUDP}},
		{name: "v4 default", version: "4", want: []string{N.NetworkTCP}},
		{name: "v4 explicit tcp", version: "4", network: N.NetworkTCP, want: []string{N.NetworkTCP}},
		{name: "v4 explicit udp", version: "4", network: N.NetworkUDP, wantErr: "socks4 does not support UDP"},
		{name: "v4 udp with uot", version: "4", network: N.NetworkUDP, uot: true, wantErr: "socks4 does not support UDP"},
		{name: "v4 default with uot", version: "4", uot: true, want: []string{N.NetworkTCP}},
		{name: "v4a default", version: "4a", want: []string{N.NetworkTCP}},
		{name: "v4a explicit tcp", version: "4a", network: N.NetworkTCP, want: []string{N.NetworkTCP}},
		{name: "v4a explicit udp without uot", version: "4a", network: N.NetworkUDP, wantErr: "socks4a does not support UDP; enable udp_over_tcp or use version 5"},
		{name: "v4a explicit udp with uot", version: "4a", network: N.NetworkUDP, uot: true, want: []string{N.NetworkUDP}},
		{name: "v4a default with uot", version: "4a", uot: true, want: []string{N.NetworkTCP, N.NetworkUDP}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			options := option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       tc.version,
				Network:       option.NetworkList(tc.network),
			}
			if tc.uot {
				options.UDPOverTCP = &option.UDPOverTCPOptions{Enabled: true}
			}
			out, err := newTestOutbound(t, options)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				require.Nil(t, out)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, out.Network())
		})
	}
}

// TestSOCKS4AdvertisedUDPIsCarryable fails when the outbound advertises UDP that its own
// client refuses with a protocol-capability error. It passes both when UDP is truly carried
// and when UDP is no longer advertised.
func TestSOCKS4AdvertisedUDPIsCarryable(t *testing.T) {
	for _, version := range []string{"4", "4a"} {
		t.Run(version, func(t *testing.T) {
			out, err := newTestOutbound(t, option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       version,
			})
			require.NoError(t, err)
			if !slices.Contains(out.Network(), N.NetworkUDP) {
				return
			}
			_, err = out.DialContext(context.Background(), N.NetworkUDP, M.ParseSocksaddr("127.0.0.1:53"))
			require.Error(t, err)
			require.NotContains(t, err.Error(), "udp unsupported")
		})
	}
}
