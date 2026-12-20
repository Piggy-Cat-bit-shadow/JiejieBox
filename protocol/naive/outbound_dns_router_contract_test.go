//go:build with_naive_outbound

package naive

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// TestNaiveOutboundRequiresRealBoxDNSRouter pins the constructor boundary.
// A caller without the real Box adapter.DNSRouter (a bare context, not a
// running Box) must receive the prerequisite diagnostic from NewOutbound,
// before any native client can return pinned cronet-go's generic
// "DNSResolver is required" error.
func TestNaiveOutboundRequiresRealBoxDNSRouter(t *testing.T) {
	created, err := NewOutbound(
		context.Background(),
		nil,
		log.NewNOPFactory().Logger(),
		"naive-bare-context",
		option.NaiveOutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
			Username:      "test",
			Password:      "test",
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{Enabled: true, ServerName: "example.test"},
			},
		},
	)
	require.Nil(t, created)
	require.Error(t, err)
	require.Contains(t, err.Error(), "requires the DNS router of a running Box")
	require.Contains(t, err.Error(), "adapter.DNSRouter is absent")
	require.NotContains(t, err.Error(), "DNSResolver is required",
		"the constructor must diagnose its own prerequisite, not defer to cronet-go")
}
