package route

import (
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func TestPacketTimeoutInboundAndTailcatRules(t *testing.T) {
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 9999)
	unmappedDestination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 65000)
	tests := []struct {
		name     string
		metadata adapter.InboundContext
		want     time.Duration
	}{
		{
			name:     "route timeout wins over an inbound floor when shorter",
			metadata: adapter.InboundContext{Destination: destination, UDPTimeout: 10 * time.Second, InboundUDPTimeout: 30 * time.Second},
			want:     10 * time.Second,
		},
		{
			name:     "inbound timeout caps a longer protocol/route timeout",
			metadata: adapter.InboundContext{Destination: destination, InboundUDPTimeout: 5 * time.Second},
			want:     5 * time.Second,
		},
		{
			name:     "route timeout is capped by a shorter inbound timeout",
			metadata: adapter.InboundContext{Destination: destination, UDPTimeout: 60 * time.Second, InboundUDPTimeout: 5 * time.Second},
			want:     5 * time.Second,
		},
		{
			name:     "tailcat default inbound timeout is used without a protocol mapping",
			metadata: adapter.InboundContext{InboundType: C.TypeTailcat, Destination: unmappedDestination, InboundUDPTimeout: C.UDPTimeout},
			want:     C.UDPTimeout,
		},
		{
			name:     "tailcat default inbound timeout caps a longer route timeout",
			metadata: adapter.InboundContext{InboundType: C.TypeTailcat, Destination: unmappedDestination, UDPTimeout: 10 * time.Minute, InboundUDPTimeout: C.UDPTimeout},
			want:     C.UDPTimeout,
		},
		{
			name:     "tailcat default inbound timeout keeps a shorter route timeout",
			metadata: adapter.InboundContext{InboundType: C.TypeTailcat, Destination: unmappedDestination, UDPTimeout: 90 * time.Second, InboundUDPTimeout: C.UDPTimeout},
			want:     90 * time.Second,
		},
		{
			name:     "shorter route timeout takes precedence over tailcat default inbound timeout",
			metadata: adapter.InboundContext{InboundType: C.TypeTailcat, Destination: unmappedDestination, UDPTimeout: 5 * time.Second, InboundUDPTimeout: C.UDPTimeout},
			want:     5 * time.Second,
		},
		{
			name:     "inbound type alone does not supply a timeout",
			metadata: adapter.InboundContext{InboundType: C.TypeTailcat, Destination: unmappedDestination},
			want:     0,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, packetTimeout(&testCase.metadata))
		})
	}
}
