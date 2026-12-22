package socks

import (
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestChainAuditRelayDomain(t *testing.T) {
	recorder := &recordingDialer{}
	relay := newRelayDialer(recorder, M.ParseSocksaddr("203.0.113.7:1080"))
	require.NoError(t, relayDialAndClose(t, relay, N.NetworkUDP, "relay.example:2000"))
	require.Equal(t, []dialRecord{{network: N.NetworkUDP, destination: "relay.example:2000"}}, recorder.records())
}
