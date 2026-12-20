package openconnect

// Round22 audit: JudgeFlow read `e.deviceOptions.System`, but Start's Initialize stage tears the
// options down (`e.deviceOptions = nil`) after building the device. The device is handed the
// Endpoint as its tun.Handler, and the gVisor/system stacks call Handler.JudgeFlow for every new
// flow once the device starts, so the first tunneled flow reaches a nil dereference.
//
// This test holds the Endpoint in exactly that post-Initialize shape (deviceOptions cleared,
// local addresses published in state) and calls the exported JudgeFlow entry the device calls.
// A local destination keeps the assertion independent of a router: the pre-fix panic happens
// while reading deviceOptions.System, before any routing decision.

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"

	"github.com/stretchr/testify/require"
)

func TestRound22OpenConnectJudgeFlowAfterInitializeDoesNotDereferenceNilOptions(t *testing.T) {
	endpoint := &Endpoint{}
	endpoint.state.Store(&clientState{
		localAddresses: []netip.Prefix{netip.MustParsePrefix("10.77.0.1/32")},
	})
	destination := netip.MustParseAddrPort("10.77.0.1:443")
	source := netip.MustParseAddrPort("10.77.0.2:40000")

	require.NotPanics(t, func() {
		verdict := endpoint.JudgeFlow(uint8(header.TCPProtocolNumber), source, destination, nil)
		require.Equal(t, tun.ActionAccept, verdict.Action,
			"with no host port registered the endpoint-local flow stays accepted")
	}, "JudgeFlow must use the endpoint's saved system flag, not deviceOptions which Initialize clears")
}
