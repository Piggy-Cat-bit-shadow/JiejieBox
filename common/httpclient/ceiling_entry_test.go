package httpclient

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// QP2-07 at the `http_clients` entry point: NewTransport receives
// option.HTTPClientOptions from a constructor as well as from JSON, so it must
// validate the ceiling before any transport is built. A 65536 ceiling used to
// become 0 when narrowed to uint16, which REMOVED the cap.
func TestNewTransportRejectsAnUnrepresentableCeiling(t *testing.T) {
	for _, value := range []int{-1, 1199, 65536, 131072} {
		_, err := NewTransport(context.Background(), logger.NOP(), "", option.HTTPClientOptions{
			Version:      3,
			HTTP3Options: option.QUICOptions{InitialPacketSizeCeiling: value},
		})
		require.Error(t, err, "initial_packet_size_ceiling=%d must be refused at the http_clients entry", value)
		require.Contains(t, err.Error(), "initial_packet_size_ceiling")
		require.NotContains(t, err.Error(), "initial_packet_size must",
			"the error must name the ceiling field, not initial_packet_size")
	}
}

// TestNewTransportAcceptsTheCeilingBoundaries pins 0 (unset) and the exact
// representable range at the same entry point. The transport construction is
// allowed to succeed without a live network: nothing here dials.
func TestNewTransportAcceptsTheCeilingBoundaries(t *testing.T) {
	for _, value := range []int{0, 1200, 65535} {
		transport, err := NewTransport(context.Background(), logger.NOP(), "", option.HTTPClientOptions{
			Version:      2,
			HTTP3Options: option.QUICOptions{InitialPacketSizeCeiling: value},
		})
		require.NoError(t, err, "initial_packet_size_ceiling=%d must be accepted", value)
		require.NotNil(t, transport)
		require.NoError(t, transport.close())
	}
}
