//go:build with_tailscale

package tailscale

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
)

func TestTailcatIPOnlyRouteOnlyCapability(t *testing.T) {
	t.Parallel()

	outbound := &TailcatOutbound{}
	for _, metadata := range []*adapter.InboundContext{
		nil,
		{Network: N.NetworkTCP},
		{Network: N.NetworkUDP},
	} {
		if !outbound.IPOnly(metadata) {
			t.Fatalf("Tailcat IPOnly(%v) = false, want true", metadata)
		}
	}
}
