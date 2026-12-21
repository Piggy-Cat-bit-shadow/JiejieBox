package route

import (
	"testing"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// A single-target FakeIP session receives an unsolicited fallback reply from
// remote X:3478, shown to the app as A:3478 (a non-origin port identity). The
// app then uploads to A:3478 and the guard pins the same X:3478 (simulated by
// the observer). The existing mapping is refreshed, but hasNonOriginRequest is
// not set because recordReturnMapping only sets it when creating a new entry.
// An unknown reply from Y:5353 will still be accepted by single-target fallback
// even though the app has used a second original identity.
func TestR39FallbackIdentityUploadMustDisableFallback(t *testing.T) {
	origin := M.ParseSocksaddr("198.18.0.5:443")
	remote := M.ParseSocksaddr("203.0.113.77:3478")
	other := M.ParseSocksaddr("203.0.113.78:5353")
	peer := &fakePacketPeer{}
	wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin,
		M.ParseSocksaddr("fallback-flag.example:443"))

	// Unsolicited fallback reply reserves X:3478 -> A:3478 before delivery.
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("fallback")), remote))
	require.Len(t, peer.writes, 1)
	require.Equal(t, M.Socksaddr{Addr: origin.Addr, Port: remote.Port}, peer.writes[0].destination)

	// App sends to the non-origin identity A:3478; the guarded inner read pins
	// the same remote X:3478, so the existing mapping is merely refreshed.
	wrapper.setReadOriginalDestinationObserver(func() (M.Socksaddr, bool) {
		return M.ParseSocksaddr("198.18.0.5:3478"), true
	})
	peer.reads = []fakeRead{{payload: []byte("upload"), destination: remote}}
	readBuffer := buf.NewSize(32)
	_, err := wrapper.ReadPacket(readBuffer)
	require.NoError(t, err)
	readBuffer.Release()

	// Once the app used A:3478, unknown replies from another endpoint must not
	// fall back to the FakeIP origin.
	err = wrapper.WritePacket(buf.As([]byte("unknown")), other)
	t.Logf("unknown reply after non-origin upload: err=%v writes=%d", err, len(peer.writes))
	require.Error(t, err, "fallback must be disabled after app upload to a non-origin identity")
}
