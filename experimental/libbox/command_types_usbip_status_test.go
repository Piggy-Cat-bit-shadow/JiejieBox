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
	require.Len(t, update.Servers, 2)
	require.Equal(t, "static", update.Servers[0].ServerTag)
	require.True(t, update.Servers[0].ReadOnly)
	require.Equal(t, "dynamic", update.Servers[1].ServerTag)
	require.False(t, update.Servers[1].ReadOnly)
}
