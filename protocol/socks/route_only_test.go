package socks

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"
)

func TestSOCKSIPOnlyRouteOnlyCapability(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name    string
		resolve bool
		withUoT bool
		network string
		want    bool
	}{
		{"resolve disabled TCP", false, false, N.NetworkTCP, false},
		{"resolve enabled TCP", true, false, N.NetworkTCP, true},
		{"resolve enabled UDP without UoT", true, false, N.NetworkUDP, true},
		{"resolve enabled UDP with UoT", true, true, N.NetworkUDP, false},
		{"resolve enabled TCP with UoT", true, true, N.NetworkTCP, true},
		{"resolve disabled UDP with UoT", false, true, N.NetworkUDP, false},
	} {
		outbound := &Outbound{resolve: testCase.resolve}
		if testCase.withUoT {
			outbound.uotClient = &uot.Client{}
		}
		got := outbound.IPOnly(&adapter.InboundContext{Network: testCase.network})
		if got != testCase.want {
			t.Fatalf("%s: IPOnly = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}
