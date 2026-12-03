package http

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// QP2-07 at the HTTP outbound / MASQUE client entry point. Both build
// ClientOptions in code and call NewClientWithTLS, so the ceiling must be
// validated there before the HTTP/3 client narrows it to uint16.
func TestNewClientWithTLSRejectsAnUnrepresentableCeiling(t *testing.T) {
	for _, value := range []int{-1, 1199, 65536, 131072} {
		_, err := NewClientWithTLS(context.Background(), logger.NOP(), N.SystemDialer,
			option.ServerOptions{Server: "127.0.0.1", ServerPort: 1},
			option.OutboundTLSOptions{Enabled: true, Insecure: true},
			ClientOptions{
				Version:      1,
				HTTP3Options: option.QUICOptions{InitialPacketSizeCeiling: value},
			})
		require.Error(t, err, "initial_packet_size_ceiling=%d must be refused at the client entry", value)
		require.Contains(t, err.Error(), "initial_packet_size_ceiling")
		require.NotContains(t, err.Error(), "initial_packet_size must",
			"the error must name the ceiling field, not initial_packet_size")
	}
}

// TestNewClientWithTLSAcceptsTheCeilingBoundaries pins the accepted values at the
// same entry point. Version 1 is used because the HTTP/3 client is not built for
// it; the option validation is version-independent and applies to every caller.
func TestNewClientWithTLSAcceptsTheCeilingBoundaries(t *testing.T) {
	for _, value := range []int{0, 1200, 65535} {
		client, err := NewClientWithTLS(context.Background(), logger.NOP(), N.SystemDialer,
			option.ServerOptions{Server: "127.0.0.1", ServerPort: 1},
			option.OutboundTLSOptions{Enabled: true, Insecure: true},
			ClientOptions{
				Version:      1,
				HTTP3Options: option.QUICOptions{InitialPacketSizeCeiling: value},
			})
		require.NoError(t, err, "initial_packet_size_ceiling=%d must be accepted", value)
		require.NotNil(t, client)
		require.NoError(t, client.Close())
	}
}
