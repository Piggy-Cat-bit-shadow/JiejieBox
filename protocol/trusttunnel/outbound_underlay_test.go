package trusttunnel

// T02: the session underlay belongs to the tunnel, not to the user connection that happened to
// trigger the first CONNECT.
//
// # The defect this pins
//
// The outbound handed its plain detour dialer to the TrustTunnel client. That dialer passed the
// caller's context through unchanged, so a selector used as `detour` registered the TCP connection
// of the tunnel SESSION as an EXTERNAL connection - the same class as the user's proxied connection.
// With `interrupt_exist_connections: false` (the default), a selector switch deliberately spares
// external connections, so the old session kept carrying new streams through the node that was no
// longer selected. LX's SPEC 152 wraps the same dialer with ContextForMultiplexSession, which marks
// the dial as internal to the tunnel and resets the inbound/DNS context; this tree kept only the
// comment. See transport/trusttunnel/outbound.go.
//
// The tests here are the two halves of that contract:
//   - the wrapper's observable effect: the dialer sees a context with the external flag cleared;
//   - the production shape end to end: two nodes behind a selector, one TrustTunnel session opened
//     through node A, a switch to node B, and the NEXT stream must reach B. The stream that was
//     already open is allowed to end with its session; what must not happen is that the old session
//     silently keeps accepting NEW streams.

import (
	"context"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/group"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// recordingDialer records the context each dial was given and hands back a loopback connection.
type recordingDialer struct {
	access    sync.Mutex
	contexts  []context.Context
	dialCount atomic.Int32
}

func (d *recordingDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.access.Lock()
	d.contexts = append(d.contexts, ctx)
	d.access.Unlock()
	d.dialCount.Add(1)
	return &idleConn{}, nil
}

func (d *recordingDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

func (d *recordingDialer) lastContext(t *testing.T) context.Context {
	t.Helper()
	d.access.Lock()
	defer d.access.Unlock()
	require.NotEmpty(t, d.contexts)
	return d.contexts[len(d.contexts)-1]
}

type idleConn struct{}

func (c *idleConn) Read(p []byte) (int, error)       { return 0, io.EOF }
func (c *idleConn) Write(p []byte) (int, error)      { return len(p), io.EOF }
func (c *idleConn) LocalAddr() net.Addr              { return nil }
func (c *idleConn) RemoteAddr() net.Addr             { return nil }
func (c *idleConn) SetDeadline(time.Time) error      { return nil }
func (c *idleConn) SetReadDeadline(time.Time) error  { return nil }
func (c *idleConn) SetWriteDeadline(time.Time) error { return nil }
func (c *idleConn) Close() error                     { return nil }

// TestSessionUnderlayContextIsInternal is the unit-level contract of the wrapper the outbound must
// use: a dial made from a user connection context (external=true, traffic class and DNS transport
// tag attached) reaches the real dialer with the external flag cleared and the transport-scoped
// fields reset. Without the wrapper the flag is still there and the selector owns the socket.
func TestSessionUnderlayContextIsInternal(t *testing.T) {
	inner := &recordingDialer{}
	wrapped := dialer.NewSessionDialerLx(inner)

	userCtx := context.Background()
	userCtx = interrupt.ContextWithIsExternalConnection(userCtx, true)
	userCtx = adapter.ContextWithDNSTransportTag(userCtx, "bootstrap-dns")
	userCtx = adapter.WithContext(userCtx, &adapter.InboundContext{
		Inbound:   "inbound-1",
		Domain:    "example.com",
		Protocol:  "tls",
		RouteRule: "rule-1",
	})

	_, err := wrapped.DialContext(userCtx, N.NetworkTCP, M.ParseSocksaddr("127.0.0.1:443"))
	require.NoError(t, err)
	require.False(t, interrupt.IsExternalConnectionFromContext(inner.lastContext(t)),
		"the session underlay dial must not be registered as an external connection: a selector "+
			"switch would otherwise leave the old node carrying new streams")
	if tag, loaded := adapter.DNSTransportTagFromContext(inner.lastContext(t)); loaded && tag != "" {
		t.Fatalf("the session underlay still carries the user connection's DNS transport tag %q", tag)
	}
	metadata := adapter.ContextFrom(inner.lastContext(t))
	require.NotNil(t, metadata)
	require.Empty(t, metadata.Inbound, "the session context must be transport-scoped")
	require.Empty(t, metadata.Domain, "the session context must not inherit the user's domain")
	require.Empty(t, metadata.RouteRule, "the session context must not inherit the user's rule")
	require.Empty(t, metadata.OutboundChain, "the session context must not inherit the user's chain")

	// The wrapper must remain transparent to the rest of the dialer contract: the copy engine and
	// the detour diagnostics reach the real dialer through Upstream.
	upstream, hasUpstream := wrapped.(interface{ Upstream() any })
	require.True(t, hasUpstream)
	require.Same(t, inner, upstream.Upstream())
}

// fixedPortOutbound stands in for one selector node: it dials the TrustTunnel server through the
// node it represents, so a test can tell which node a session underlay actually used. It ignores the
// requested destination on purpose - in production every node reaches the SAME configured server
// address, and a section of the topology has to be distinguishable by the server it lands on.
type fixedPortOutbound struct {
	adapter.Outbound
	tag     string
	address string
	dials   atomic.Int32
}

func (o *fixedPortOutbound) Type() string      { return "direct" }
func (o *fixedPortOutbound) Tag() string       { return o.tag }
func (o *fixedPortOutbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *fixedPortOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	o.dials.Add(1)
	return new(net.Dialer).DialContext(ctx, network, o.address)
}

func (o *fixedPortOutbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

// testOutboundManager is the minimal adapter.OutboundManager the selector and the detour dialer
// resolve through.
type testOutboundManager struct {
	access sync.Mutex
	byTag  map[string]adapter.Outbound
	def    adapter.Outbound
}

func (m *testOutboundManager) Start(stage adapter.StartStage, scope *adapter.Scope) error { return nil }
func (m *testOutboundManager) Outbounds() []adapter.Outbound {
	m.access.Lock()
	defer m.access.Unlock()
	outbounds := make([]adapter.Outbound, 0, len(m.byTag))
	for _, outbound := range m.byTag {
		outbounds = append(outbounds, outbound)
	}
	return outbounds
}
func (m *testOutboundManager) Outbound(tag string) (adapter.Outbound, bool) {
	m.access.Lock()
	defer m.access.Unlock()
	outbound, loaded := m.byTag[tag]
	return outbound, loaded
}
func (m *testOutboundManager) Default() adapter.Outbound {
	m.access.Lock()
	defer m.access.Unlock()
	return m.def
}
func (m *testOutboundManager) Create(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, outboundType string, options any) error {
	return nil
}

// TestSelectorSwitchMovesNewTrustTunnelStreamsToTheNewNode is the production shape. Both servers are
// real TrustTunnel endpoints; the selector is the same group the product uses; the TrustTunnel
// outbound is constructed exactly as configuration constructs it, with `detour: selector`.
//
// `interrupt_exist_connections` stays false: that is the default this defect survived under. The
// switch is not allowed to keep sending NEW streams to the node the user left.
func TestSelectorSwitchMovesNewTrustTunnelStreamsToTheNewNode(t *testing.T) {
	handlerA := &trustTunnelCarrierHandler{target: startTrustTunnelCarrierEcho(t)}
	handlerB := &trustTunnelCarrierHandler{target: startTrustTunnelCarrierEcho(t)}
	portA := startTrustTunnelCarrierServer(t, handlerA)
	portB := startTrustTunnelCarrierServer(t, handlerB)

	nodeA := &fixedPortOutbound{tag: "node-a", address: net.JoinHostPort("127.0.0.1", strconv.Itoa(int(portA)))}
	nodeB := &fixedPortOutbound{tag: "node-b", address: net.JoinHostPort("127.0.0.1", strconv.Itoa(int(portB)))}
	manager := &testOutboundManager{byTag: map[string]adapter.Outbound{"node-a": nodeA, "node-b": nodeB}}
	manager.def = nodeA
	ctx := service.ContextWith[adapter.OutboundManager](context.Background(), manager)

	created, err := group.NewSelector(ctx, nil, log.NewNOPFactory().NewLogger("underlay-selector"), "selector",
		option.SelectorOutboundOptions{
			Outbounds:                 []string{"node-a", "node-b"},
			Default:                   "node-a",
			InterruptExistConnections: false,
		})
	require.NoError(t, err)
	selector, isSelector := created.(*group.Selector)
	require.True(t, isSelector)
	require.NoError(t, selector.Start(adapter.StartStateStart, &adapter.Scope{}))
	manager.access.Lock()
	manager.byTag["selector"] = selector
	manager.access.Unlock()

	ttCreated, err := NewOutbound(ctx, nil, log.NewNOPFactory().NewLogger("underlay-tt"), "underlay-tt",
		option.TrustTunnelOutboundOptions{
			DialerOptions: option.DialerOptions{Detour: "selector"},
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: portA},
			Username:      trustTunnelCarrierUser,
			Password:      trustTunnelCarrierPassword,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{
					Enabled:    true,
					ServerName: "localhost",
					Insecure:   true,
				},
			},
		})
	require.NoError(t, err)
	outbound, isOutbound := ttCreated.(*Outbound)
	require.True(t, isOutbound)
	t.Cleanup(func() { _ = outbound.Close() })

	// A user connection is EXTERNAL: that is what the route layer marks before it hands a flow to an
	// outbound, and the reason the underlay must be reset before the dialer sees it.
	userCtx, cancel := context.WithTimeout(interrupt.ContextWithIsExternalConnection(context.Background(), true), trustTunnelSettle)
	defer cancel()
	first, err := outbound.DialContext(userCtx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	_, err = first.Write([]byte("through-node-a"))
	require.NoError(t, err)
	echo := make([]byte, len("through-node-a"))
	_, err = io.ReadFull(first, echo)
	require.NoError(t, err)
	require.Equal(t, "through-node-a", string(echo))
	require.EqualValues(t, 1, handlerA.streams.Load(), "the first session must be carried by node A")
	require.EqualValues(t, 0, handlerB.streams.Load())

	// The user moves the selector to node B, keeping interrupt_exist_connections false.
	require.True(t, selector.SelectOutbound("node-b"))

	// The session underlay was registered as INTERNAL, so the selector's switch closes it: the
	// server side of the first CONNECT ends. Without the fix the socket is external, the switch
	// spares it, and this never happens.
	require.Eventually(t, func() bool { return handlerA.closed.Load() >= 1 }, 5*time.Second, 5*time.Millisecond,
		"the pre-switch TrustTunnel session was not interrupted: its underlay is still registered "+
			"as an external connection")

	// The next stream must be carried by the newly selected node. The already-open stream may end
	// with its session; a NEW stream on the old session is the defect.
	next, err := outbound.DialContext(userCtx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = next.Close() })
	_, err = next.Write([]byte("through-node-b"))
	require.NoError(t, err)
	echo = make([]byte, len("through-node-b"))
	_, err = io.ReadFull(next, echo)
	require.NoError(t, err)
	require.Equal(t, "through-node-b", string(echo))
	require.EqualValues(t, 1, handlerB.streams.Load(),
		"the stream opened after the selector switch was still carried by the old node")
	require.EqualValues(t, 1, handlerA.streams.Load(),
		"the old node received a stream opened after the switch")
	_ = first.Close()
}
