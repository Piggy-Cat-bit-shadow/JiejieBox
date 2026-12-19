//go:build with_quic

package masque

// A controlled CONNECT-IP peer over a real HTTP/3 connection, used to drive the client's control
// capsule handling without the production server deciding the sequence.
//
// Two invariants are pinned here:
//   - an ADDRESS_ASSIGN entry with the RFC 9484 "no address was assigned" sentinel
//     (0.0.0.0/32 or ::/128) is a refusal, not an address. A refusal carrying RequestID 0 is
//     still a refusal: RequestID is request-correlation metadata, not an address-validity flag.
//     Accepting it would make WaitReady succeed and stop any retry with no usable source address.
//   - withdrawing the addresses must reach the handler as the complete configuration the
//     session published (empty Address, routes/DNS/PREF64 still in force), so the device stops
//     reporting the old local address.

import (
	"context"
	stdTLS "crypto/tls"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/logger"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/stretchr/testify/require"
)

type q04ControlledPeer struct {
	address  string
	accepted chan struct{}
	send     chan []byte
}

// startQ04ControlledPeer accepts one CONNECT-IP tunnel over real HTTP/3 on loopback UDP and
// forwards the raw capsule bytes queued through send to the accepted request stream.
func startQ04ControlledPeer(t *testing.T) *q04ControlledPeer {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)

	peer := &q04ControlledPeer{
		accepted: make(chan struct{}, 4),
		send:     make(chan []byte, 16),
	}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	http3Server := &http3.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Capsule-Protocol", "?1")
			writer.WriteHeader(http.StatusOK)
			flusher, isFlusher := writer.(http.Flusher)
			require.True(t, isFlusher, "the HTTP/3 response writer must be flushable")
			flusher.Flush()
			stream, isStream := transportHTTP.HTTP3StreamFunc(request.Context(), writer)
			if !isStream {
				return
			}
			peer.accepted <- struct{}{}
			go func() { _, _ = io.Copy(io.Discard, stream) }()
			for {
				select {
				case payload := <-peer.send:
					if _, writeErr := stream.Write(payload); writeErr != nil {
						return
					}
				case <-request.Context().Done():
					return
				}
			}
		}),
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{certificate},
			NextProtos:   []string{http3.NextProtoH3},
		},
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 5 * time.Second,
			MaxIdleTimeout:       60 * time.Second,
			EnableDatagrams:      true,
		},
		EnableDatagrams: true,
	}
	go func() { _ = http3Server.Serve(packetConn) }()
	t.Cleanup(func() {
		_ = http3Server.Close()
		_ = packetConn.Close()
	})
	peer.address = packetConn.LocalAddr().String()
	return peer
}

func (p *q04ControlledPeer) sendBytes(t *testing.T, payload []byte) {
	t.Helper()
	select {
	case p.send <- payload:
	case <-time.After(5 * time.Second):
		t.Fatal("the controlled peer could not queue a capsule write")
	}
}

func (p *q04ControlledPeer) waitAccepted(t *testing.T) {
	t.Helper()
	select {
	case <-p.accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the client never opened the CONNECT-IP tunnel")
	}
}

// q04SendAddressAssign builds the real wire capsule and hands it to the controlled peer.
func q04SendAddressAssign(t *testing.T, peer *q04ControlledPeer, addresses []AssignedAddress) {
	t.Helper()
	capsule := newAddressCapsule(capsuleTypeAddressAssign, addresses)
	payload := append([]byte(nil), capsule.Bytes()...)
	capsule.Release()
	peer.sendBytes(t, payload)
}

func startQ04ControlledClient(t *testing.T, peer *q04ControlledPeer, handler ClientHandler) *Client {
	t.Helper()
	host, portText, err := net.SplitHostPort(peer.address)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), logger.NOP(), e2eUDPDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	client, err := NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		Protocol:   "connect-ip",
		Path:       "/",
		Handler:    handler,
	})
	require.NoError(t, err)
	client.Start()
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestRejectedAddressAssignmentDoesNotMakeTheSessionReady(t *testing.T) {
	peer := startQ04ControlledPeer(t)
	handler := &omitTestConfigurationHandler{}
	client := startQ04ControlledClient(t, peer, handler)
	peer.waitAccepted(t)

	q04SendAddressAssign(t, peer, []AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("0.0.0.0/32")},
		{RequestID: 0, Prefix: netip.MustParsePrefix("::/128")},
	})

	short, cancelShort := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancelShort()
	err := client.WaitReady(short)
	require.ErrorIs(t, err, context.DeadlineExceeded,
		"an ADDRESS_ASSIGN carrying only the no-address sentinel must not make the session ready")
	require.Empty(t, handler.received(), "the refusal sentinel must not be applied to the handler as an address")

	// A later valid assignment still completes setup on the same generation.
	q04SendAddressAssign(t, peer, []AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("10.9.0.2/32")},
	})
	ready, cancelReady := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelReady()
	require.NoError(t, client.WaitReady(ready))
	require.Eventually(t, func() bool { return len(handler.received()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.9.0.2/32")}, handler.received()[0].Address)
}

func TestWithdrawalAppliesEmptyAddressConfigurationToTheHandler(t *testing.T) {
	peer := startQ04ControlledPeer(t)
	handler := &omitTestConfigurationHandler{}
	client := startQ04ControlledClient(t, peer, handler)
	peer.waitAccepted(t)

	q04SendAddressAssign(t, peer, []AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("10.9.0.2/32")},
	})
	ready, cancelReady := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelReady()
	require.NoError(t, client.WaitReady(ready))

	route := []AddressRange{{
		Start:    netip.MustParseAddr("192.0.2.0"),
		End:      netip.MustParseAddr("192.0.2.255"),
		Protocol: 0,
	}}
	routeCapsule := newRouteCapsule(route)
	peer.sendBytes(t, append([]byte(nil), routeCapsule.Bytes()...))
	routeCapsule.Release()
	require.Eventually(t, func() bool {
		received := handler.received()
		return len(received) >= 2 && len(received[len(received)-1].Routes) == 1
	}, 5*time.Second, 5*time.Millisecond, "the route advertisement never reached the handler")

	dnsCapsule, err := encodeDNSAssign([]DNSConfiguration{{
		Nameservers:     []DNSNameserver{{ServicePriority: 1, IPv4Addresses: []netip.Addr{netip.MustParseAddr("10.9.0.53")}}},
		InternalDomains: []string{""},
	}})
	require.NoError(t, err)
	peer.sendBytes(t, append([]byte(nil), dnsCapsule.Bytes()...))
	dnsCapsule.Release()
	require.Eventually(t, func() bool {
		received := handler.received()
		return received[len(received)-1].DNS != nil
	}, 5*time.Second, 5*time.Millisecond, "the DNS assignment never reached the handler")

	q04SendAddressAssign(t, peer, nil)
	require.Eventually(t, func() bool {
		received := handler.received()
		last := received[len(received)-1]
		return len(last.Address) == 0
	}, 5*time.Second, 5*time.Millisecond,
		"an empty ADDRESS_ASSIGN must apply the empty address configuration to the handler")
	last := handler.received()[len(handler.received())-1]
	require.Len(t, last.Routes, 1, "a route advertisement was not withdrawn and must stay in the rebuilt configuration")
	require.NotNil(t, last.DNS, "a DNS assignment was not withdrawn and must stay in the rebuilt configuration")
	require.False(t, client.Ready())

	// With no usable address the session is not ready, and a replacement assignment makes it
	// ready again on the same generation.
	short, cancelShort := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelShort()
	require.ErrorIs(t, client.WaitReady(short), context.DeadlineExceeded)
	q04SendAddressAssign(t, peer, []AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("10.9.0.3/32")},
	})
	readyAgain, cancelAgain := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelAgain()
	require.NoError(t, client.WaitReady(readyAgain))
	received := handler.received()
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.9.0.3/32")}, received[len(received)-1].Address)
}
