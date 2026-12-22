package route

// The optional activity sequence consumed by the sustained-empty idle trigger.

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

func TestConnectionActivitySequenceCountsNewInboundFlows(t *testing.T) {
	manager, _ := newHealthManager(t)
	require.Zero(t, manager.ConnectionActivitySequence())
	require.False(t, manager.ConnectionActivityBusy())

	inbound, peer := net.Pipe()
	t.Cleanup(func() { _ = peer.Close() })
	manager.NewConnection(context.Background(), admissionRejectingDialer{
		dialErr: errors.New("test dial refusal"),
	}, inbound, adapter.InboundContext{
		Destination:   M.ParseSocksaddrHostPort("example.com", 443),
		OutboundChain: historyChain(),
	}, nil)
	require.Equal(t, uint64(1), manager.ConnectionActivitySequence(),
		"a new inbound stream must advance the activity sequence")
	require.False(t, manager.ConnectionActivityBusy(), "the failed setup has returned")

	manager.NewPacketConnection(context.Background(), admissionRejectingDialer{
		listenErr: errors.New("test packet refusal"),
	}, packetConnStub{}, adapter.InboundContext{
		Destination:   M.ParseSocksaddrHostPort("stun.example", 3478),
		OutboundChain: historyChain(),
	}, nil)
	require.Equal(t, uint64(2), manager.ConnectionActivitySequence(),
		"a new inbound packet flow must advance the activity sequence")

	// TrackConn/TrackPacketConn wrap every dialled socket (including internal probes);
	// they must not look like new user business to the idle latch.
	wrapped, wrappedPeer := net.Pipe()
	t.Cleanup(func() { _ = wrappedPeer.Close() })
	_ = manager.TrackConn(wrapped)
	require.Equal(t, uint64(2), manager.ConnectionActivitySequence(),
		"a tracked outbound socket is not a new inbound business event")
}
