package socks

// Round22 audit: the SOCKS outbound is the one pooled outbound whose pool is created at
// construction (TCPPreconnect) and whose Close was documented as the framework's cleanup. But
// Outbound had no Start(stage, scope) at all, so the outbound manager never treated it as a
// Lifecycle component, never handed it a scope, and Box.Close (and replacement teardown) only
// closed outbounds through the lifecycle scope. The preconnect refill goroutine and its parked
// authenticated sockets therefore outlived a Box close. The HTTP outbound does register
// `scope.Add(h.client.Close)` in its Start; SOCKS had no equivalent.
//
// The peer below is a real loopback SOCKS5 server. It answers the greeting, then waits for the
// CONNECT command. The pool's refill connections park exactly there; only a real pool Close
// closes those sockets, which the server observes as EOF before any command.

import (
	"bufio"
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestRound22SOCKSOutboundPreconnectPoolIsOwnedByItsScope(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	var waitingBeforeCommand atomic.Int32
	var closedBeforeCommand atomic.Int32
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				greeting := make([]byte, 2)
				if _, readErr := io.ReadFull(reader, greeting); readErr != nil {
					return
				}
				methods := make([]byte, int(greeting[1]))
				if _, readErr := io.ReadFull(reader, methods); readErr != nil {
					return
				}
				if _, writeErr := conn.Write([]byte{5, 0}); writeErr != nil {
					return
				}
				waitingBeforeCommand.Add(1)
				requestHeader := make([]byte, 4)
				if _, readErr := io.ReadFull(reader, requestHeader); readErr != nil {
					closedBeforeCommand.Add(1)
					waitingBeforeCommand.Add(-1)
					return
				}
				waitingBeforeCommand.Add(-1)
				// Consume the address and port of the CONNECT request and accept it with a dummy bind.
				var addressLength int
				switch requestHeader[3] {
				case 1:
					addressLength = 4
				case 3:
					lengthByte, lengthErr := reader.ReadByte()
					if lengthErr != nil {
						return
					}
					addressLength = int(lengthByte)
				case 4:
					addressLength = 16
				default:
					return
				}
				discard := make([]byte, addressLength+2)
				if _, readErr := io.ReadFull(reader, discard); readErr != nil {
					return
				}
				if _, writeErr := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); writeErr != nil {
					return
				}
				// Keep the tunnel open until the client closes it.
				_, _ = io.Copy(io.Discard, reader)
			}(conn)
		}
	}()
	port := uint16(listener.Addr().(*net.TCPAddr).Port)

	created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("socks-round22"), "socks-preconnect", option.SOCKSOutboundOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       "5",
		TCPPreconnect: &option.SOCKSOutboundPreconnectOptions{Enabled: true},
	})
	require.NoError(t, err)
	outbound := created.(*Outbound)
	lifecycle, isLifecycle := created.(adapter.Lifecycle)
	require.True(t, isLifecycle,
		"the SOCKS outbound owns a preconnect pool and must expose Lifecycle.Start so its scope owns Close")
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().NewLogger("socks-round22-scope"))
	require.NoError(t, lifecycle.Start(adapter.StartStateInitialize, scope))
	t.Cleanup(func() { _ = scope.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tunnel, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("127.0.0.1", 9))
	require.NoError(t, err)
	defer tunnel.Close()

	require.Eventually(t, func() bool {
		return waitingBeforeCommand.Load() >= 2
	}, 3*time.Second, 5*time.Millisecond,
		"the preconnect pool never parked its default MinIdle=2 authenticated connections")
	require.EqualValues(t, 0, closedBeforeCommand.Load())

	require.NoError(t, scope.Close())
	require.Eventually(t, func() bool {
		return closedBeforeCommand.Load() >= 2
	}, 2*time.Second, 5*time.Millisecond,
		"closing the outbound's scope did not close the parked preconnect sockets: the refill pool outlives the Box")
}
