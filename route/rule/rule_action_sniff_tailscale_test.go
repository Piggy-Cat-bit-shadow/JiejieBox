package rule

import (
	"context"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

func TestRuleActionSniffRegistersTailscaleDisco(t *testing.T) {
	t.Parallel()
	payload := make([]byte, len("TS💬")+32+24)
	copy(payload, "TS💬")
	for _, names := range [][]string{
		{C.ProtocolTailscaleDisco},
		{C.ProtocolTailscaleDisco, C.ProtocolWireGuard, C.ProtocolBitTorrent},
	} {
		action := &RuleActionSniff{SnifferNames: names}
		require.NoError(t, action.build())
		tailscaleIndex := -1
		for index, sniffer := range action.PacketSniffers {
			if reflect.ValueOf(sniffer).Pointer() == reflect.ValueOf(sniff.TailscaleDisco).Pointer() {
				tailscaleIndex = index
				break
			}
		}
		require.NotEqual(t, -1, tailscaleIndex, "TailscaleDisco must be registered")
		var metadata adapter.InboundContext
		require.NoError(t, sniff.PeekPacket(context.Background(), &metadata, payload, action.PacketSniffers...))
		require.Equal(t, C.ProtocolTailscaleDisco, metadata.Protocol)
		require.Equal(t, C.ClientTailscale, metadata.Client)
	}
}
