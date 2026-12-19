//go:build with_quic

package masque

// End-to-end control-plane cases against a controlled HTTP/3 CONNECT-IP peer, observed through
// the real protocol/masque ClientEndpoint (its state and its device), not a recording handler.
//
//   - the RFC 9484 no-address sentinel (0.0.0.0/32, ::/128) does not configure the endpoint;
//   - withdrawing ADDRESS_ASSIGN clears the old local address from the endpoint state and device
//     while the route advertisement (a separate capsule, not withdrawn) stays in state;
//   - a replacement assignment reuses the same generation and becomes usable again.

import (
	"context"
	stdTLS "crypto/tls"
	"io"
	"net"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/service"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/stretchr/testify/require"
)

type q04ControlPeer struct {
	address  string
	accepted chan struct{}
	send     chan []byte
}

func startQ04ControlPeer(t *testing.T) *q04ControlPeer {
	t.Helper()
	certPEM, keyPEM := newLoopbackCertificate(t)
	certificate, err := stdTLS.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	require.NoError(t, err)

	peer := &q04ControlPeer{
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
			require.True(t, isFlusher)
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

func (p *q04ControlPeer) waitAccepted(t *testing.T) {
	t.Helper()
	select {
	case <-p.accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the client never opened a CONNECT-IP tunnel to the controlled peer")
	}
}

func (p *q04ControlPeer) sendBytes(t *testing.T, payload []byte) {
	t.Helper()
	select {
	case p.send <- payload:
	case <-time.After(5 * time.Second):
		t.Fatal("the controlled peer could not send")
	}
}

func q04AppendVarint(dst []byte, value uint64) []byte {
	var scratch [8]byte
	written := transportHTTP.PutVarint(scratch[:], value)
	return append(dst, scratch[:written]...)
}

func q04AddressAssignCapsule(entries []masque.AssignedAddress) []byte {
	var payload []byte
	for _, entry := range entries {
		payload = q04AppendVarint(payload, entry.RequestID)
		if entry.Prefix.Addr().Is4() {
			payload = append(payload, 4)
			bytes := entry.Prefix.Addr().As4()
			payload = append(payload, bytes[:]...)
		} else {
			payload = append(payload, 6)
			bytes := entry.Prefix.Addr().As16()
			payload = append(payload, bytes[:]...)
		}
		payload = append(payload, byte(entry.Prefix.Bits()))
	}
	capsule := q04AppendVarint(nil, 0x01)
	capsule = q04AppendVarint(capsule, uint64(len(payload)))
	return append(capsule, payload...)
}

func q04RouteAdvertisementCapsule(routes []masque.AddressRange) []byte {
	var payload []byte
	for _, route := range routes {
		if route.Start.Is4() {
			payload = append(payload, 4)
			start := route.Start.As4()
			end := route.End.As4()
			payload = append(payload, start[:]...)
			payload = append(payload, end[:]...)
		} else {
			payload = append(payload, 6)
			start := route.Start.As16()
			end := route.End.As16()
			payload = append(payload, start[:]...)
			payload = append(payload, end[:]...)
		}
		payload = append(payload, route.Protocol)
	}
	capsule := q04AppendVarint(nil, 0x03)
	capsule = q04AppendVarint(capsule, uint64(len(payload)))
	return append(capsule, payload...)
}

func startQ04ControlEndpoint(t *testing.T, peer *q04ControlPeer) *ClientEndpoint {
	t.Helper()
	_, portText, err := net.SplitHostPort(peer.address)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: uint16(port)},
		Version:       3,
		Path:          "/",
	}
	clientOptions.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.test",
		Insecure:   true,
	}
	clientContext := service.ContextWithDefaultRegistry(context.Background())
	clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
	created, err := NewClientEndpoint(clientContext, nil, logger, "q04-controlled-endpoint", clientOptions)
	require.NoError(t, err)
	clientEndpoint, isClient := created.(*ClientEndpoint)
	require.True(t, isClient)
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, clientEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return clientEndpoint
}

func TestClientEndpointRejectsNoAddressSentinelThenConfiguresAndWithdraws(t *testing.T) {
	requireHTTP3Client(t)
	peer := startQ04ControlPeer(t)
	endpoint := startQ04ControlEndpoint(t, peer)
	peer.waitAccepted(t)

	// A refusal sentinel carrying RequestID 0 is still a refusal: nothing may be configured.
	peer.sendBytes(t, q04AddressAssignCapsule([]masque.AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("0.0.0.0/32")},
		{RequestID: 0, Prefix: netip.MustParsePrefix("::/128")},
	}))
	time.Sleep(300 * time.Millisecond)
	require.False(t, endpoint.client.Ready(), "a no-address sentinel must not make the endpoint Ready")
	require.False(t, endpoint.state.Load().configured, "a no-address sentinel must not configure the endpoint")

	// A real assignment now configures the endpoint and its device.
	peer.sendBytes(t, q04AddressAssignCapsule([]masque.AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("10.9.0.2/32")},
	}))
	require.Eventually(t, func() bool {
		return endpoint.state.Load().configured && endpoint.client.Ready()
	}, 10*time.Second, 5*time.Millisecond)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.9.0.2/32")}, endpoint.state.Load().localAddresses)
	inet4, _ := endpoint.PortAddresses()
	require.Equal(t, netip.MustParseAddr("10.9.0.2"), inet4)
	require.True(t, endpoint.device.IsLocalAddress(netip.MustParseAddr("10.9.0.2")))

	route := []masque.AddressRange{{
		Start:    netip.MustParseAddr("192.0.2.0"),
		End:      netip.MustParseAddr("192.0.2.255"),
		Protocol: 0,
	}}
	peer.sendBytes(t, q04RouteAdvertisementCapsule(route))
	require.Eventually(t, func() bool {
		return len(endpoint.state.Load().routes) == 1
	}, 5*time.Second, 5*time.Millisecond, "the route advertisement never reached the endpoint state")

	// Withdraw the addresses. The old local address must disappear from both the state and the
	// device; the route advertisement was not withdrawn so it stays in state.
	peer.sendBytes(t, q04AddressAssignCapsule(nil))
	require.Eventually(t, func() bool {
		return len(endpoint.state.Load().localAddresses) == 0
	}, 5*time.Second, 5*time.Millisecond, "the withdrawn address stayed in the endpoint state")
	require.False(t, endpoint.client.Ready())
	inet4, inet6 := endpoint.PortAddresses()
	require.False(t, inet4.IsValid(), "the device still reports the withdrawn IPv4 address %s", inet4)
	require.False(t, inet6.IsValid())
	require.False(t, endpoint.device.IsLocalAddress(netip.MustParseAddr("10.9.0.2")),
		"the device still considers the withdrawn address local")
	require.Len(t, endpoint.state.Load().routes, 1, "the still-advertised route must remain in state")

	// A replacement assignment becomes ready again on the same generation.
	peer.sendBytes(t, q04AddressAssignCapsule([]masque.AssignedAddress{
		{RequestID: 0, Prefix: netip.MustParsePrefix("10.9.0.3/32")},
	}))
	require.Eventually(t, func() bool {
		return endpoint.client.Ready() && len(endpoint.state.Load().localAddresses) == 1
	}, 10*time.Second, 5*time.Millisecond)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.9.0.3/32")}, endpoint.state.Load().localAddresses)
	inet4, _ = endpoint.PortAddresses()
	require.Equal(t, netip.MustParseAddr("10.9.0.3"), inet4)
}
