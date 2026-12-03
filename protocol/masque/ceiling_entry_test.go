package masque

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// QP2-07 at the MASQUE endpoint entry points. Both constructors receive
// QUICOptions from a struct as well as from JSON, so both validate the ceiling
// before anything is narrowed or defaulted. The accepted boundaries are pinned
// once by option.TestInitialPacketSizeCeilingBounds, which is the shared
// validator these constructors call.
func TestMASQUEEndpointsRejectAnUnrepresentableCeiling(t *testing.T) {
	for _, value := range []int{-1, 1199, 65536, 131072} {
		t.Run("server", func(t *testing.T) {
			_, err := NewServerEndpoint(context.Background(), nil, logger.NOP(), "masque-server",
				option.MASQUEServerEndpointOptions{
					HTTP3Options: option.QUICOptions{InitialPacketSizeCeiling: value},
				})
			require.Error(t, err)
			require.Contains(t, err.Error(), "initial_packet_size_ceiling")
			require.NotContains(t, err.Error(), "initial_packet_size must")
		})
		t.Run("client", func(t *testing.T) {
			_, err := NewClientEndpoint(context.Background(), nil, logger.NOP(), "masque-client",
				option.MASQUEClientEndpointOptions{
					HTTP3Options: option.QUICOptions{InitialPacketSizeCeiling: value},
				})
			require.Error(t, err)
			require.Contains(t, err.Error(), "initial_packet_size_ceiling")
			require.NotContains(t, err.Error(), "initial_packet_size must")
		})
	}
}
