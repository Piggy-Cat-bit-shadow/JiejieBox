package vless

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/mux"
	N "github.com/sagernet/sing/common/network"
)

func TestVLESSIPOnlyRouteOnlyCapability(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name       string
		network    string
		packetAddr bool
		multiplex  bool
		want       bool
	}{
		{"packetAddr UDP without multiplex", N.NetworkUDP, true, false, true},
		{"packetAddr TCP without multiplex", N.NetworkTCP, true, false, false},
		{"UDP without packetAddr", N.NetworkUDP, false, false, false},
		{"packetAddr UDP with multiplex", N.NetworkUDP, true, true, false},
	} {
		outbound := &Outbound{packetAddr: testCase.packetAddr}
		if testCase.multiplex {
			outbound.multiplexDialer = &mux.Client{}
		}
		got := outbound.IPOnly(&adapter.InboundContext{Network: testCase.network})
		if got != testCase.want {
			t.Fatalf("%s: IPOnly = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}
