package vless

// Round22 audit: the outbound owned a connection before a switch that can return an error.
//
// After dialling the carrier, vlessDialer.DialContext handed the conn to the sing-vmess client
// and returned its (conn, error) pair unchanged. DialEarlyConn/DialEarlyXUDPPacketConn run
// prepareConn first, which for a Vision flow rejects a carrier that is not a supported TLS
// conn; the returned nil, error leaves the dialled conn open with no owner. The same shape
// exists for the two pre-send validation failures (unsupported network, packetaddr with a
// domain destination) in both DialContext and ListenPacket. The peer below is a real loopback
// TCP listener: the only way its accepted socket sees EOF is the production path closing it.

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	singvless "github.com/sagernet/sing-vmess/vless"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const round22VLESSUser = "11111111-1111-1111-1111-111111111111"

func newRound22VLESSOutbound(t *testing.T, flow string, packetAddr bool, port uint16) *Outbound {
	t.Helper()
	logger := log.NewNOPFactory().NewLogger("vless-round22")
	client, err := singvless.NewClient(round22VLESSUser, flow, logger)
	require.NoError(t, err)
	return &Outbound{
		logger:     logger,
		dialer:     N.SystemDialer,
		serverAddr: M.ParseSocksaddrHostPort("127.0.0.1", port),
		client:     client,
		packetAddr: packetAddr,
	}
}

func startRound22VLESSListener(t *testing.T) (uint16, <-chan net.Conn) {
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

func requireRound22VLESSConnClosedByPeer(t *testing.T, accepted <-chan net.Conn) {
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

func TestRound22VLESSFailedSetupClosesTheDialledCarrier(t *testing.T) {
	t.Run("vision carrier rejected by prepareConn", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		port, accepted := startRound22VLESSListener(t)
		outbound := newRound22VLESSOutbound(t, singvless.FlowVision, false, port)
		conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("127.0.0.1", port))
		require.Error(t, err, "Vision over a plain carrier must fail")
		require.Nil(t, conn)
		requireRound22VLESSConnClosedByPeer(t, accepted)
	})

	t.Run("unsupported network after dial", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		port, accepted := startRound22VLESSListener(t)
		outbound := newRound22VLESSOutbound(t, "", false, port)
		conn, err := outbound.DialContext(ctx, "unix", M.ParseSocksaddrHostPort("127.0.0.1", port))
		require.Error(t, err)
		require.Nil(t, conn)
		requireRound22VLESSConnClosedByPeer(t, accepted)
	})

	t.Run("packetaddr domain rejected in DialContext", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		port, accepted := startRound22VLESSListener(t)
		outbound := newRound22VLESSOutbound(t, "", true, port)
		conn, err := outbound.DialContext(ctx, N.NetworkUDP, M.ParseSocksaddrHostPort("target.example", port))
		require.Error(t, err)
		require.Nil(t, conn)
		requireRound22VLESSConnClosedByPeer(t, accepted)
	})

	t.Run("packetaddr domain rejected in ListenPacket", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		port, accepted := startRound22VLESSListener(t)
		outbound := newRound22VLESSOutbound(t, "", true, port)
		packetConn, err := outbound.ListenPacket(ctx, M.ParseSocksaddrHostPort("target.example", port))
		require.Error(t, err)
		require.Nil(t, packetConn)
		requireRound22VLESSConnClosedByPeer(t, accepted)
	})
}
