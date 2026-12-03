//go:build linux

package redirect

// The Linux half of the TProxy close proof: the product close path is the Scope, not a direct
// udpNat.Close(). TProxy.Start registers udpNat.Close with the Scope, and that registration is the
// only thing that tears the UDP NAT down when the inbound is closed. Without it the NAT keeps every
// entry, session context and cached write-back socket for the lifetime of the process.
//
// The flows also write one reply each, which is what makes the writer bind its cached TPROXY
// socket; the file-descriptor count therefore covers the sockets as well as the entries and the
// handler goroutines.

import (
	"context"
	"net/netip"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type tproxyReplyRouter struct {
	adapter.Router
	destination M.Socksaddr
	replies     atomic.Int32
}

func (r *tproxyReplyRouter) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	// One reply per flow makes the TProxy writer bind and cache its write-back socket.
	err := conn.WritePacket(buf.As([]byte("pong")), metadata.Destination)
	if err == nil {
		r.replies.Add(1)
	}
	// The router contract: when the NAT closes the session it cancels ctx, and the handler then
	// closes the connection and reports through onClose. TProxy's onClose closes the writer's
	// cached write-back socket; without this half the descriptor would outlive the entry.
	go func() {
		<-ctx.Done()
		_ = conn.Close()
		if onClose != nil {
			onClose(nil)
		}
	}()
}

func openFileDescriptors(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	require.NoError(t, err)
	return len(entries)
}

func TestTProxyScopeCloseReleasesTheNATAndItsSockets(t *testing.T) {
	require.Equal(t, 0, os.Geteuid(), "the TPROXY write-back socket needs CAP_NET_ADMIN; run as root")
	baselineGoroutines := runtime.NumGoroutine()
	baselineFiles := openFileDescriptors(t)

	tproxy, _ := newTProxyTestInbound(t)
	router := &tproxyReplyRouter{}
	tproxy.router = router
	scope := adapter.NewScope(context.Background(), logger.NOP())
	require.NoError(t, tproxy.Start(adapter.StartStateStart, scope))

	const flows = 8
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.9"), 443)
	for index := 0; index < flows; index++ {
		source := M.SocksaddrFrom(netip.MustParseAddr("10.0.0.2"), uint16(41000+index))
		tproxy.udpNat.NewPacket([][]byte{[]byte("payload")}, source, destination, nil)
	}
	require.Eventually(t, func() bool {
		return tproxy.udpNat.Stats().Entries == flows && router.replies.Load() == int32(flows)
	}, 5*time.Second, 5*time.Millisecond,
		"the NAT created %d entries and the router wrote %d replies, want %d each",
		tproxy.udpNat.Stats().Entries, router.replies.Load(), int32(flows))
	warmFiles := openFileDescriptors(t)
	require.Greater(t, warmFiles, baselineFiles, "the write-back sockets did not open; the fd assertion would be vacuous")

	require.NoError(t, scope.Close())
	require.Zero(t, tproxy.udpNat.Stats().Entries, "Scope.Close left UDP NAT entries behind")
	require.Eventually(t, func() bool {
		return openFileDescriptors(t) <= baselineFiles
	}, 3*time.Second, 10*time.Millisecond,
		"file descriptors did not return to the baseline after Scope.Close: %d > %d",
		openFileDescriptors(t), baselineFiles)
	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+1
	}, 3*time.Second, 10*time.Millisecond,
		"goroutines did not return to the baseline after Scope.Close: %d > %d",
		runtime.NumGoroutine(), baselineGoroutines+1)
}
