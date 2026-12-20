package route

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	hysteria1 "github.com/sagernet/sing-box/protocol/hysteria"
	hysteria2 "github.com/sagernet/sing-box/protocol/hysteria2"
	"github.com/sagernet/sing-box/protocol/tuic"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// OPEN-26-01: the QUIC server-side packet connections from sing-quic return a
// destination for every datagram. A session authorised for the first target
// must not deliver a later datagram to a destination the route rules reject.
type open26Packet struct {
	destination M.Socksaddr
	payload     string
}

type open26PacketSource struct {
	mu      sync.Mutex
	packets []open26Packet
	index   int
}

func (c *open26PacketSource) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.index >= len(c.packets) {
		return M.Socksaddr{}, io.EOF
	}
	packet := c.packets[c.index]
	c.index++
	_, _ = buffer.Write([]byte(packet.payload))
	return packet.destination, nil
}

func (c *open26PacketSource) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	buffer.Release()
	return nil
}

func (c *open26PacketSource) Close() error                     { return nil }
func (c *open26PacketSource) LocalAddr() net.Addr              { return &net.UDPAddr{} }
func (c *open26PacketSource) SetDeadline(time.Time) error      { return nil }
func (c *open26PacketSource) SetReadDeadline(time.Time) error  { return nil }
func (c *open26PacketSource) SetWriteDeadline(time.Time) error { return nil }

type open26Outbound struct {
	adapter.Outbound
	tag  string
	done chan struct{}

	mu           sync.Mutex
	destinations []M.Socksaddr
	payloads     []string
}

func (o *open26Outbound) Tag() string       { return o.tag }
func (o *open26Outbound) Type() string      { return "open26-test" }
func (o *open26Outbound) String() string    { return o.tag }
func (o *open26Outbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *open26Outbound) NewPacketConnection(_ context.Context, conn N.PacketConn, _ adapter.InboundContext, onClose N.CloseHandlerFunc) {
	if o.done != nil {
		defer close(o.done)
	}
	for {
		buffer := buf.NewSize(256)
		destination, err := conn.ReadPacket(buffer)
		if err != nil {
			buffer.Release()
			break
		}
		o.mu.Lock()
		o.destinations = append(o.destinations, destination)
		o.payloads = append(o.payloads, string(buffer.Bytes()))
		o.mu.Unlock()
		buffer.Release()
	}
	_ = conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

func (o *open26Outbound) record() ([]M.Socksaddr, []string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]M.Socksaddr(nil), o.destinations...), append([]string(nil), o.payloads...)
}

type open26PacketInbound interface {
	adapter.Inbound
	NewPacketConnectionEx(context.Context, N.PacketConn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc)
}

func open26Certificate(t *testing.T) (string, string) {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(time.Hour))
	require.NoError(t, err)
	directory := t.TempDir()
	certificatePath := filepath.Join(directory, "cert.pem")
	keyPath := filepath.Join(directory, "key.pem")
	require.NoError(t, os.WriteFile(certificatePath, certPEM, 0o600))
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))
	return certificatePath, keyPath
}

func open26TLSContainer(certificatePath, keyPath string) option.InboundTLSOptionsContainer {
	return option.InboundTLSOptionsContainer{TLS: &option.InboundTLSOptions{
		Enabled:         true,
		ServerName:      "localhost",
		CertificatePath: certificatePath,
		KeyPath:         keyPath,
	}}
}

func open26Router(t *testing.T, outbound *open26Outbound, rules ...adapter.Rule) *Router {
	t.Helper()
	return &Router{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		dns:            &f2Resolver{},
		dnsTransport:   &d06NoFakeIP{},
		rules:          rules,
		ruleNeedsPaths: make([]bool, len(rules)),
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{outbound.tag: outbound},
			def:   outbound,
		},
	}
}

func TestOpen26QUICPacketInboundsGuardLaterDatagrams(t *testing.T) {
	certificatePath, keyPath := open26Certificate(t)
	for _, testCase := range []struct {
		name       string
		newInbound func(adapter.Router) adapter.Inbound
	}{
		{
			name: "hysteria2",
			newInbound: func(router adapter.Router) adapter.Inbound {
				inbound, err := hysteria2.NewInbound(context.Background(), router, log.NewNOPFactory().NewLogger("open26-h2"), "open26-h2",
					option.Hysteria2InboundOptions{
						UpMbps:                     10,
						DownMbps:                   10,
						Users:                      []option.Hysteria2User{{Name: "u", Password: "p"}},
						InboundTLSOptionsContainer: open26TLSContainer(certificatePath, keyPath),
					})
				require.NoError(t, err)
				return inbound
			},
		},
		{
			name: "hysteria",
			newInbound: func(router adapter.Router) adapter.Inbound {
				inbound, err := hysteria1.NewInbound(context.Background(), router, log.NewNOPFactory().NewLogger("open26-h1"), "open26-h1",
					option.HysteriaInboundOptions{
						UpMbps:                     10,
						DownMbps:                   10,
						Users:                      []option.HysteriaUser{{Name: "u", AuthString: "p"}},
						InboundTLSOptionsContainer: open26TLSContainer(certificatePath, keyPath),
					})
				require.NoError(t, err)
				return inbound
			},
		},
		{
			name: "tuic",
			newInbound: func(router adapter.Router) adapter.Inbound {
				inbound, err := tuic.NewInbound(context.Background(), router, log.NewNOPFactory().NewLogger("open26-tuic"), "open26-tuic",
					option.TUICInboundOptions{
						Users:                      []option.TUICUser{{Name: "u", UUID: "d0b6c1e4-1a2b-4c3d-8e9f-0123456789ab", Password: "p"}},
						InboundTLSOptionsContainer: open26TLSContainer(certificatePath, keyPath),
					})
				require.NoError(t, err)
				return inbound
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			allowed := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 53)
			rejected := M.SocksaddrFrom(netip.MustParseAddr("10.0.0.5"), 53)
			outbound := &open26Outbound{tag: "open26-out"}
			router := open26Router(t, outbound, f2RejectAddresses(t))
			inbound := testCase.newInbound(router)
			packetInbound, ok := inbound.(open26PacketInbound)
			require.True(t, ok)
			conn := &open26PacketSource{packets: []open26Packet{
				{destination: allowed, payload: "allowed"},
				{destination: rejected, payload: "rejected-internal"},
			}}
			// Server-side services invoke the handler with an authenticated user id.
			ctx := auth.ContextWithUser(context.Background(), 0)
			packetInbound.NewPacketConnectionEx(
				ctx, conn,
				M.SocksaddrFrom(netip.MustParseAddr("198.51.100.1"), 40000),
				allowed, nil,
			)
			destinations, payloads := outbound.record()
			require.Equal(t, []M.Socksaddr{allowed}, destinations,
				"a later datagram to a rule-rejected destination must not reach the outbound")
			require.Equal(t, []string{"allowed"}, payloads)
		})
	}
}
