package route

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// Address evidence describes ONE destination. This file pins the target-identity rule for every
// entry point that can change the flow's destination, and the publication order of two resolve
// actions.
//
// Sniffing may discover Domain and Protocol, but it must not rewrite Destination or invalidate
// address evidence for that destination. The stream, packet, pre-match and buffer-growth tests
// below exercise the real functions with directly constructed sniff actions.

func addressPrefix(cidr string) *badoption.Prefixable {
	prefix := badoption.Prefixable(netip.MustParsePrefix(cidr))
	return &prefix
}

func newIndexCIDRItem(t *testing.T, cidr string) *R.IPCIDRItem {
	t.Helper()
	item, err := R.NewIPCIDRItem(false, []*badoption.Prefixable{addressPrefix(cidr)})
	require.NoError(t, err)
	return item
}

// `override_port` is not a target identity change: the address evidence still describes the same
// server, so it must survive. This is the contrast that keeps the sniff fix from being applied too
// broadly.
func TestOverridePortKeepsAddressEvidence(t *testing.T) {
	metadata := adapter.InboundContext{
		Destination:          M.Socksaddr{Fqdn: "same.example", Port: 443},
		MatchAddresses:       []netip.Addr{netip.MustParseAddr("198.51.100.10")},
		DestinationAddresses: []netip.Addr{netip.MustParseAddr("198.51.100.10")},
	}
	applyRouteOptionsMetadata(&metadata, &R.RuleActionRouteOptions{OverridePort: 8443})
	require.Equal(t, uint16(8443), metadata.Destination.Port)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.10")}, metadata.MatchAddresses)
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.10")}, metadata.DestinationAddresses)
}

// A plain resolve followed by a match_only resolve: the second action publishes the NEWER answer for
// matching and must not delete the first action's dial candidates. The two channels are separate
// publications, and their contents may legitimately be different answers.
func TestMatchOnlyAfterDialResolveKeepsCandidatesAndReplacesMatchingEvidence(t *testing.T) {
	resolver := &countingDNS{addresses: []netip.Addr{netip.MustParseAddr("198.51.100.10")}}
	router := newResolveTestRouter(resolver)
	metadata := &adapter.InboundContext{Destination: M.Socksaddr{Fqdn: "order.example", Port: 443}}

	require.NoError(t, router.actionResolve(context.Background(), metadata, &R.RuleActionResolve{}))
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.10")}, metadata.DestinationAddresses)
	require.Empty(t, metadata.MatchAddresses)

	resolver.addresses = []netip.Addr{netip.MustParseAddr("203.0.113.9")}
	require.NoError(t, router.actionResolve(context.Background(), metadata, &R.RuleActionResolve{MatchOnly: true}))

	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.10")}, metadata.DestinationAddresses,
		"the earlier action's dial candidates are legitimate and must survive")
	require.Equal(t, []netip.Addr{netip.MustParseAddr("203.0.113.9")}, metadata.MatchAddresses,
		"the newer answer is the one published for matching")

	require.True(t, newIndexCIDRItem(t, "203.0.113.0/24").Match(metadata),
		"IP rules use the newest matching publication")
	require.False(t, newIndexCIDRItem(t, "198.51.100.0/24").Match(metadata),
		"the older dial candidate must not decide the rule while newer matching evidence exists")
}

// --- test doubles for the three rewrite sites -----------------------------------------------

// sniffStreamConn is a net.Conn whose read side is a fixed ClientHello.
type sniffStreamConn struct {
	reader *bytes.Reader
}

func (c *sniffStreamConn) Read(p []byte) (int, error)       { return c.reader.Read(p) }
func (c *sniffStreamConn) Write(p []byte) (int, error)      { return len(p), nil }
func (c *sniffStreamConn) Close() error                     { return nil }
func (c *sniffStreamConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *sniffStreamConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *sniffStreamConn) SetDeadline(time.Time) error      { return nil }
func (c *sniffStreamConn) SetReadDeadline(time.Time) error  { return nil }
func (c *sniffStreamConn) SetWriteDeadline(time.Time) error { return nil }

// sniffPacketConn is the packet connection the packet arm needs to exist. The fixture is handed in
// as a pre-read buffer, so no datagram is actually read from it.
type sniffPacketConn struct{}

func (c *sniffPacketConn) ReadPacket(*buf.Buffer) (M.Socksaddr, error) { return M.Socksaddr{}, io.EOF }
func (c *sniffPacketConn) WritePacket(*buf.Buffer, M.Socksaddr) error  { return nil }
func (c *sniffPacketConn) Close() error                                { return nil }
func (c *sniffPacketConn) LocalAddr() net.Addr                         { return &net.UDPAddr{} }
func (c *sniffPacketConn) SetDeadline(time.Time) error                 { return nil }
func (c *sniffPacketConn) SetReadDeadline(time.Time) error             { return nil }
func (c *sniffPacketConn) SetWriteDeadline(time.Time) error            { return nil }

// stubRule is an adapter.Rule whose condition and action are supplied directly, so a test can put an
// explicit sniff action in front of the real rule walk.
type stubRule struct {
	matches func(*adapter.InboundContext) bool
	action  adapter.RuleAction
	// seen is the metadata as it looked when this rule was evaluated; nil when it was never reached.
	seen *adapter.InboundContext
}

func (r *stubRule) Match(metadata *adapter.InboundContext) bool {
	captured := *metadata
	r.seen = &captured
	if r.matches == nil {
		return true
	}
	return r.matches(metadata)
}

func (r *stubRule) Type() string { return C.RuleTypeDefault }

func (r *stubRule) Start() error { return nil }

func (r *stubRule) Close() error { return nil }

func (r *stubRule) Action() adapter.RuleAction { return r.action }

func (r *stubRule) String() string {
	if r.action == nil {
		return "stub"
	}
	return r.action.String()
}

// tlsClientHelloRecord captures the first TLS flight a real crypto/tls client sends for this SNI.
func tlsClientHelloRecord(t *testing.T, serverName string) []byte {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		clientConn.Close()
		serverConn.Close()
	})
	go func() {
		// The handshake cannot complete (no server), and its error is irrelevant: the first flight is
		// already on the wire and is what the sniffer parses.
		_ = tls.Client(clientConn, &tls.Config{ServerName: serverName, InsecureSkipVerify: true}).Handshake()
	}()
	require.NoError(t, serverConn.SetReadDeadline(time.Now().Add(5*time.Second)))
	header := make([]byte, 5)
	_, err := io.ReadFull(serverConn, header)
	require.NoError(t, err)
	body := make([]byte, int(binary.BigEndian.Uint16(header[3:5])))
	_, err = io.ReadFull(serverConn, body)
	require.NoError(t, err)
	return append(header, body...)
}

func sniffTestRouter(dnsRouter adapter.DNSRouter) *Router {
	return &Router{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		dns:    dnsRouter,
	}
}

// quicClientInitial captures the first QUIC Initial a real quic-go client sends for this SNI.
//
// It is generated rather than shipped as a fixture because the single-datagram PreMatch path can
// only carry a ClientHello that fits in one datagram: a browser capture is fragmented, and a
// quic-go client with a minimal configuration is not.
func quicClientInitial(t *testing.T, serverName string) []byte {
	t.Helper()
	serverConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	require.NoError(t, err)
	defer serverConn.Close()
	clientConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	require.NoError(t, err)
	defer clientConn.Close()

	captured := make(chan []byte, 1)
	go func() {
		buffer := make([]byte, 2048)
		_ = serverConn.SetReadDeadline(time.Now().Add(5 * time.Second))
		n, _, readErr := serverConn.ReadFromUDP(buffer)
		if readErr != nil {
			return
		}
		captured <- append([]byte(nil), buffer[:n]...)
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		// The handshake cannot complete (this side never answers), and its error is irrelevant: the
		// Initial datagram is what the sniffer parses.
		_, _ = quic.Dial(ctx, clientConn, serverConn.LocalAddr(), &tls.Config{
			ServerName:         serverName,
			InsecureSkipVerify: true,
			NextProtos:         []string{"h3"},
			// A single curve keeps the ClientHello inside one datagram: Go's default post-quantum
			// key share makes the hello exceed the Initial's capacity and the sniffer would need the
			// next datagram, which the single-datagram PreMatch path never provides.
			CurvePreferences: []tls.CurveID{tls.X25519},
		}, &quic.Config{})
	}()
	select {
	case packet := <-captured:
		cancel()
		return packet
	case <-time.After(5 * time.Second):
		t.Fatal("the QUIC client sent no Initial datagram")
		return nil
	}
}

// reverseMappingDNS answers forward lookups and reports no reverse mapping.
type reverseMappingDNS struct {
	adapter.DNSRouter
	addresses []netip.Addr
}

func (r *reverseMappingDNS) Lookup(context.Context, string, adapter.DNSQueryOptions) ([]netip.Addr, error) {
	return r.addresses, nil
}

func (r *reverseMappingDNS) LookupReverseMapping(netip.Addr) (string, bool) {
	return "", false
}

// --- ordinary sniffing never rewrites the target -------------------------------------------------

func sniffEvidenceMetadata(network string) *adapter.InboundContext {
	return &adapter.InboundContext{
		Network:              network,
		Destination:          M.Socksaddr{Fqdn: "old.example", Port: 443},
		MatchAddresses:       []netip.Addr{netip.MustParseAddr("198.51.100.10")},
		DestinationAddresses: []netip.Addr{netip.MustParseAddr("198.51.100.10")},
	}
}

func requireSniffPreservedEvidence(t *testing.T, metadata *adapter.InboundContext) {
	t.Helper()
	require.Equal(t, "new.example", metadata.Domain, "the sniffer still recovers the name")
	require.Equal(t, M.Socksaddr{Fqdn: "old.example", Port: 443}, metadata.Destination,
		"sniffing is not a destination rewrite")
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.10")}, metadata.MatchAddresses,
		"matching evidence still describes the unchanged destination")
	require.Equal(t, []netip.Addr{netip.MustParseAddr("198.51.100.10")}, metadata.DestinationAddresses,
		"dial candidates still describe the unchanged destination")
}

// The stream arm: a TLS ClientHello on a TCP flow.
func TestSniffKeepsDestinationAndEvidenceOnTheStreamArm(t *testing.T) {
	router := sniffTestRouter(nil)
	metadata := sniffEvidenceMetadata(N.NetworkTCP)
	buffer, _, err := router.actionSniff(context.Background(), metadata, &R.RuleActionSniff{},
		&sniffStreamConn{reader: bytes.NewReader(tlsClientHelloRecord(t, "new.example"))}, nil, nil, nil)
	require.NoError(t, err)
	if buffer != nil {
		buffer.Release()
	}
	require.Equal(t, "tls", metadata.Protocol)
	requireSniffPreservedEvidence(t, metadata)
}

// The packet arm of the same function: a QUIC Initial on a datagram flow.
func TestSniffKeepsDestinationAndEvidenceOnThePacketArm(t *testing.T) {
	initial := quicClientInitial(t, "new.example")
	router := sniffTestRouter(nil)
	metadata := sniffEvidenceMetadata(N.NetworkUDP)
	packetBuffers := []*N.PacketBuffer{
		{Buffer: buf.As(initial), Destination: metadata.Destination},
	}
	buffer, retained, err := router.actionSniff(context.Background(), metadata, &R.RuleActionSniff{},
		nil, &sniffPacketConn{}, nil, packetBuffers)
	require.NoError(t, err)
	require.Empty(t, retained, "a complete ClientHello is not retained as a fragment")
	if buffer != nil {
		buffer.Release()
	}
	require.Equal(t, "quic", metadata.Protocol)
	requireSniffPreservedEvidence(t, metadata)
}

// The pre-match loop sniffed the flow, but must leave both its destination and the resolved
// address that a following CIDR rule matches. Reaching the CIDR reject is the positive evidence
// that sniffing did not replace the target; the final capture rule must not run.
func TestPreMatchSniffKeepsEvidenceForTheNextRule(t *testing.T) {
	initial := quicClientInitial(t, "new.example")
	cidrReject := &stubRule{action: &R.RuleActionReject{Method: C.RuleActionRejectMethodDefault}}
	cidrReject.matches = newIndexCIDRItem(t, "198.51.100.0/24").Match
	capture := &stubRule{action: &R.RuleActionReject{Method: C.RuleActionRejectMethodDefault}}
	router := sniffTestRouter(&reverseMappingDNS{addresses: []netip.Addr{netip.MustParseAddr("198.51.100.10")}})
	router.rules = []adapter.Rule{
		&stubRule{action: &R.RuleActionResolve{MatchOnly: true}},
		&stubRule{action: &R.RuleActionSniff{}},
		cidrReject,
		capture,
	}
	metadata := adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     N.NetworkUDP,
		Source:      M.SocksaddrFrom(netip.MustParseAddr("198.18.0.2"), 40000),
		Destination: M.Socksaddr{Fqdn: "old.example", Port: 443},
	}
	result := router.PreMatch(metadata, initial)
	require.Equal(t, adapter.PreMatchReject, result.Action, "the CIDR rule still matches the resolved address")
	require.NotNil(t, cidrReject.seen, "the sniffed flow reaches the following CIDR rule")
	require.Equal(t, "new.example", cidrReject.seen.Domain)
	require.Equal(t, "quic", cidrReject.seen.Protocol)
	require.Equal(t, M.Socksaddr{Fqdn: "old.example", Port: 443}, cidrReject.seen.Destination)
	require.NotEmpty(t, cidrReject.seen.MatchAddresses)
	require.Nil(t, capture.seen, "the earlier CIDR rejection ends the walk")
}
