package route

import (
	"context"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

func TestDefaultPacketSniffersClassifyTailscaleDiscoBetweenWireGuardAndUTP(t *testing.T) {
	t.Parallel()
	payload := make([]byte, len("TS💬")+32+24)
	copy(payload, "TS💬")
	var metadata adapter.InboundContext
	require.NoError(t, sniff.PeekPacket(context.Background(), &metadata, payload, defaultPacketSniffers...))
	require.Equal(t, C.ProtocolTailscaleDisco, metadata.Protocol)
	require.Equal(t, C.ClientTailscale, metadata.Client)

	wireGuardIndex := -1
	tailscaleIndex := -1
	utpIndex := -1
	for index, sniffer := range defaultPacketSniffers {
		pointer := reflect.ValueOf(sniffer).Pointer()
		switch pointer {
		case reflect.ValueOf(sniff.WireGuard).Pointer():
			wireGuardIndex = index
		case reflect.ValueOf(sniff.TailscaleDisco).Pointer():
			tailscaleIndex = index
		case reflect.ValueOf(sniff.UTP).Pointer():
			utpIndex = index
		}
	}
	require.NotEqual(t, -1, wireGuardIndex)
	require.NotEqual(t, -1, tailscaleIndex)
	require.NotEqual(t, -1, utpIndex)
	require.Less(t, wireGuardIndex, tailscaleIndex, "WireGuard remains before TailscaleDisco")
	require.Less(t, tailscaleIndex, utpIndex, "TailscaleDisco precedes UTP")
}
