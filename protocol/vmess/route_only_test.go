package vmess

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/mux"
	N "github.com/sagernet/sing/common/network"
)

func TestVMessIPOnlyRouteOnlyCapability(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name       string
		network    string
		packetAddr bool
		multiplex  bool
		udpConnect bool
		want       bool
	}{
		{"packetAddr UDP without multiplex", N.NetworkUDP, true, false, false, true},
		{"packetAddr UDP connected", N.NetworkUDP, true, false, true, false},
		{"packetAddr TCP without multiplex", N.NetworkTCP, true, false, false, false},
		{"UDP without packetAddr", N.NetworkUDP, false, false, false, false},
		{"packetAddr UDP with multiplex", N.NetworkUDP, true, true, false, false},
	} {
		outbound := &Outbound{packetAddr: testCase.packetAddr}
		if testCase.multiplex {
			outbound.multiplexDialer = &mux.Client{}
		}
		metadata := &adapter.InboundContext{Network: testCase.network, UDPConnect: testCase.udpConnect}
		got := outbound.IPOnly(metadata)
		if got != testCase.want {
			t.Fatalf("%s: IPOnly = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}
