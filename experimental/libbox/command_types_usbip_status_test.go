package libbox

import (
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
)

func TestUSBIPServerStatusCarriesReadOnly(t *testing.T) {
	update := usbipServerStatusUpdateFromGRPC(&daemon.USBIPServerStatusUpdate{
		Servers: []*daemon.USBIPServerStatus{
			{ServerTag: "static", ReadOnly: true},
			{ServerTag: "dynamic", ReadOnly: false},
		},
	})
	require.Len(t, update.servers, 2)
	require.Equal(t, "static", update.servers[0].ServerTag)
	require.True(t, update.servers[0].ReadOnly)
	require.Equal(t, "dynamic", update.servers[1].ServerTag)
	require.False(t, update.servers[1].ReadOnly)
}
