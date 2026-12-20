package vmess

// Round22 audit: VMess had one unit test (the generation-gate listener row) and no ownership
// test of the outbound's error paths.
//
// vmessDialer.DialContext dials the carrier before switching on the requested network, and its
// default branch returns ErrUnknownNetwork without closing it. ListenPacket dials before it
// checks the packetaddr domain restriction, and returns that validation error without closing.
// Both paths own a live TCP conn at the moment of return. The real loopback listener below
// observes EOF only when the production path closes it; otherwise the read times out.

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-vmess"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const round22VMessUser = "11111111-1111-1111-1111-111111111111"

func newRound22VMessOutbound(t *testing.T, packetAddr bool, port uint16) *Outbound {
	t.Helper()
	logger := log.NewNOPFactory().NewLogger("vmess-round22")
	client, err := vmess.NewClient(round22VMessUser, "zero", 0)
	require.NoError(t, err)
	return &Outbound{
		logger:     logger,
		dialer:     N.SystemDialer,
		serverAddr: M.ParseSocksaddrHostPort("127.0.0.1", port),
		client:     client,
		packetAddr: packetAddr,
	}
}

func startRound22VMessListener(t *testing.T) (uint16, <-chan net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan net.Conn, 8)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			accepted <- conn
		}
	}()
	return uint16(listener.Addr().(*net.TCPAddr).Port), accepted
}

func requireRound22VMessConnClosedByPeer(t *testing.T, accepted <-chan net.Conn) {
	t.Helper()
	var serverConn net.Conn
	select {
	case serverConn = <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("the outbound never dialled the loopback carrier")
	}
	defer serverConn.Close()
	require.NoError(t, serverConn.SetReadDeadline(time.Now().Add(1*time.Second)))
	buffer := make([]byte, 1)
	_, readErr := serverConn.Read(buffer)
	require.ErrorIs(t, readErr, io.EOF,
		"the dialled carrier connection was not closed after the outbound returned its error: read ended with %v", readErr)
}

func TestRound22VMessFailedSetupClosesTheDialledCarrier(t *testing.T) {
	t.Run("unsupported network after dial", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		port, accepted := startRound22VMessListener(t)
		outbound := newRound22VMessOutbound(t, false, port)
		conn, err := outbound.DialContext(ctx, "unix", M.ParseSocksaddrHostPort("127.0.0.1", port))
		require.Error(t, err)
		require.Nil(t, conn)
		requireRound22VMessConnClosedByPeer(t, accepted)
	})

	t.Run("packetaddr domain rejected in ListenPacket", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		port, accepted := startRound22VMessListener(t)
		outbound := newRound22VMessOutbound(t, true, port)
		packetConn, err := outbound.ListenPacket(ctx, M.ParseSocksaddrHostPort("target.example", port))
		require.Error(t, err)
		require.Nil(t, packetConn)
		requireRound22VMessConnClosedByPeer(t, accepted)
	})
}
