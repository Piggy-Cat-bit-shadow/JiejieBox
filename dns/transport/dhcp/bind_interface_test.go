package dhcp

import (
	"net"
	"net/netip"
	"testing"

	"github.com/sagernet/sing/common/control"

	"github.com/stretchr/testify/require"
)

// TestBindInterfaceSnapshotDiffing pins the three things that count as a change of the CONFIGURED interface, and the one
// that does not. The finder reports every interface on every change, so a callback that fires on the snapshot itself
// refreshes DHCP servers when an unrelated NIC comes up - and one that only looks for the name never refreshes when the
// configured interface goes away, which is the case that matters most.
func TestBindInterfaceSnapshotDiffing(t *testing.T) {
	eth0 := control.Interface{Name: "eth0", Flags: net.FlagUp, Addresses: []netip.Prefix{}}
	eth0WithAddress := control.Interface{Name: "eth0", Flags: net.FlagUp, Addresses: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24")}}
	eth0Down := control.Interface{Name: "eth0", Flags: 0}
	eth1 := control.Interface{Name: "eth1", Flags: net.FlagUp}

	cases := []struct {
		name     string
		bound    *control.Interface
		snapshot []control.Interface
		want     bool
	}{
		{"unrelated interface only", &eth0, []control.Interface{eth0, eth1}, false},
		{"same state again", &eth0, []control.Interface{eth0}, false},
		{"target went down", &eth0, []control.Interface{eth0Down}, true},
		{"target gained an address", &eth0, []control.Interface{eth0WithAddress}, true},
		{"target disappeared", &eth0, []control.Interface{eth1}, true},
		{"target appeared", nil, []control.Interface{eth0}, true},
		{"nothing at all", nil, nil, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			transport := &Transport{interfaceName: "eth0"}
			transport.bindInterface.Store(testCase.bound)
			require.Equal(t, testCase.want, transport.bindInterfaceChanged(testCase.snapshot))
		})
	}
}
