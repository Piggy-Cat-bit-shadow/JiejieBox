package route

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/mixed"
	socksProtocol "github.com/sagernet/sing-box/protocol/socks"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func open26SOCKS5UDPAssociate(t *testing.T, inbound adapter.Inbound, outbound *open26Outbound) {
	t.Helper()
	tcpListener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer tcpListener.Close()

	clientTCP, err := net.DialTimeout("tcp4", tcpListener.Addr().String(), 3*time.Second)
	require.NoError(t, err)
	defer clientTCP.Close()
	require.NoError(t, clientTCP.SetDeadline(time.Now().Add(5*time.Second)))

	serverTCP, err := tcpListener.Accept()
	require.NoError(t, err)
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		defer serverTCP.Close()
		inbound.(interface {
			NewConnection(context.Context, net.Conn, adapter.InboundContext, N.CloseHandlerFunc)
		}).NewConnection(
			context.Background(), serverTCP,
			adapter.InboundContext{
				Source:      M.SocksaddrFromNet(serverTCP.RemoteAddr()).Unwrap(),
				Destination: M.SocksaddrFromNet(serverTCP.LocalAddr()).Unwrap(),
			}, nil,
		)
	}()

	_, err = clientTCP.Write([]byte{0x05, 0x01, 0x00})
	require.NoError(t, err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(clientTCP, greeting)
	require.NoError(t, err)
	require.Equal(t, []byte{0x05, 0x00}, greeting)

	// SOCKS5 UDP ASSOCIATE with the conventional 0.0.0.0:0 request target.
	_, err = clientTCP.Write([]byte{0x05, 0x03, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	require.NoError(t, err)
	reply := make([]byte, 4)
	_, err = io.ReadFull(clientTCP, reply)
	require.NoError(t, err)
	require.Equal(t, []byte{0x05, 0x00, 0x00, 0x01}, reply)
	relayAddress := make([]byte, 6)
	_, err = io.ReadFull(clientTCP, relayAddress)
	require.NoError(t, err)
	relay := &net.UDPAddr{
		IP:   net.IP(relayAddress[:4]),
		Port: int(binary.BigEndian.Uint16(relayAddress[4:6])),
	}

	clientUDP, err := net.DialUDP("udp4", nil, relay)
	require.NoError(t, err)

	send := func(target netip.AddrPort, payload string) {
		datagram := make([]byte, 0, 4+4+2+len(payload))
		datagram = append(datagram, 0x00, 0x00, 0x00, 0x01)
		address := target.Addr().As4()
		datagram = append(datagram, address[:]...)
		datagram = binary.BigEndian.AppendUint16(datagram, target.Port())
		datagram = append(datagram, payload...)
		_, writeErr := clientUDP.Write(datagram)
		require.NoError(t, writeErr)
	}

	allowed := netip.MustParseAddrPort("203.0.113.10:53")
	rejected := netip.MustParseAddrPort("10.0.0.5:53")
	send(allowed, "allowed")
	require.Eventually(t, func() bool {
		destinations, _ := outbound.record()
		return len(destinations) >= 1
	}, 3*time.Second, 10*time.Millisecond, "the allowed first datagram must reach the outbound")
	send(rejected, "rejected-internal")
	// Give the route guard time to discard the rejected datagram, then close the
	// control connection so the SOCKS UDP association (and its reader) ends.
	time.Sleep(150 * time.Millisecond)
	_ = clientUDP.Close()
	_ = clientTCP.Close()
	select {
	case <-outbound.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the outbound packet connection did not stop after the SOCKS association closed")
	}
	select {
	case <-serverDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the SOCKS TCP handshake handler did not return")
	}
	destinations, payloads := outbound.record()
	require.Equal(t, []M.Socksaddr{
		M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 53),
	}, destinations, "a later datagram to a rule-rejected destination must be dropped")
	require.Equal(t, []string{"allowed"}, payloads)
}

func TestOpen26SOCKS5UDPAssociateGuardsLaterDatagrams(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		newFunc func(adapter.Router) adapter.Inbound
	}{
		{
			name: "socks5",
			newFunc: func(router adapter.Router) adapter.Inbound {
				inbound, err := socksProtocol.NewInbound(
					context.Background(), router,
					log.NewNOPFactory().NewLogger("open26-socks"), "open26-socks",
					option.SocksInboundOptions{},
				)
				require.NoError(t, err)
				return inbound
			},
		},
		{
			name: "mixed-socks5",
			newFunc: func(router adapter.Router) adapter.Inbound {
				inbound, err := mixed.NewInbound(
					context.Background(), router,
					log.NewNOPFactory().NewLogger("open26-mixed"), "open26-mixed",
					option.HTTPMixedInboundOptions{},
				)
				require.NoError(t, err)
				return inbound
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			outbound := &open26Outbound{tag: "open26-out", done: make(chan struct{})}
			router := open26Router(t, outbound, f2RejectAddresses(t))
			open26SOCKS5UDPAssociate(t, testCase.newFunc(router), outbound)
		})
	}
}
