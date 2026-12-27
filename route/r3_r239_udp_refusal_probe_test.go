package route

// R3-B26 / R2-39 probe: a QUIC connection refused by a domain rule is repeated by the client
// with only a fragment of its ClientHello. The first flow is judged with the full ClientHello
// (three real Chromium Initial datagrams) and refused. The repeat carries only the first
// fragment from the same source/destination tuple. A refusal memory would answer it with the
// same rule; without one, the rules are evaluated from scratch and the default outbound is called.

import (
	"context"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func r239Fragments(t *testing.T) [][]byte {
	t.Helper()
	fragments := make([][]byte, len(r239QUICFragmentsHex))
	for i, encoded := range r239QUICFragmentsHex {
		decoded, err := hex.DecodeString(encoded)
		require.NoError(t, err)
		fragments[i] = decoded
	}
	return fragments
}

func r239DomainRejectRule(t *testing.T, domain string) adapter.Rule {
	t.Helper()
	return r239DomainRejectRuleMethod(t, domain, "default")
}

func r239DomainRejectRuleMethod(t *testing.T, domain, method string) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			Domain: badoption.Listable[string]{domain},
		},
		RuleAction: option.RuleAction{
			Action:        "reject",
			RejectOptions: option.RejectActionOptions{Method: method},
		},
	})
	require.NoError(t, err)
	return rule
}

// r239ScriptedPacketConn hands out the given datagrams and then blocks until its read deadline,
// exactly as a socket with no further client traffic would.
type r239ScriptedPacketConn struct {
	mu       sync.Mutex
	packets  [][]byte
	deadline time.Time
	closed   chan struct{}
	once     sync.Once
}

func newR239ScriptedPacketConn(packets ...[]byte) *r239ScriptedPacketConn {
	cloned := make([][]byte, len(packets))
	for i, packet := range packets {
		cloned[i] = append([]byte(nil), packet...)
	}
	return &r239ScriptedPacketConn{packets: cloned, closed: make(chan struct{})}
}

func (c *r239ScriptedPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	c.mu.Lock()
	if len(c.packets) > 0 {
		packet := c.packets[0]
		c.packets = c.packets[1:]
		c.mu.Unlock()
		_, _ = buffer.Write(packet)
		return M.ParseSocksaddrHostPort("203.0.113.20", 443), nil
	}
	deadline := c.deadline
	c.mu.Unlock()
	wait := time.Until(deadline)
	if wait <= 0 {
		return M.Socksaddr{}, os.ErrDeadlineExceeded
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return M.Socksaddr{}, os.ErrDeadlineExceeded
	case <-c.closed:
		return M.Socksaddr{}, net.ErrClosed
	}
}

func (c *r239ScriptedPacketConn) WritePacket(*buf.Buffer, M.Socksaddr) error { return nil }
func (c *r239ScriptedPacketConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}
func (c *r239ScriptedPacketConn) LocalAddr() net.Addr         { return &net.UDPAddr{} }
func (c *r239ScriptedPacketConn) SetDeadline(time.Time) error { return nil }
func (c *r239ScriptedPacketConn) SetReadDeadline(deadline time.Time) error {
	c.mu.Lock()
	c.deadline = deadline
	c.mu.Unlock()
	return nil
}
func (c *r239ScriptedPacketConn) SetWriteDeadline(time.Time) error { return nil }

func TestR239RefusedQUICFragmentRepeatStaysRefused(t *testing.T) {
	fragments := r239Fragments(t)
	require.Len(t, fragments, 3)
	outbound := &f2Outbound{tag: "direct"}
	router := f2Router(t, &f2Resolver{}, outbound,
		&stubRule{action: &R.RuleActionSniff{Timeout: 120 * time.Millisecond}},
		r239DomainRejectRule(t, "www.google.com"),
	)
	metadata := adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     N.NetworkUDP,
		Source:      M.ParseSocksaddr("192.0.2.10:40000"),
		Destination: M.ParseSocksaddr("203.0.113.20:443"),
	}

	// First attempt: the first fragment needs more data, so PreMatch continues to the stack,
	// which opens a packet session with all three fragments. The sniffed domain matches the
	// real reject rule and nothing is dialled.
	firstPreMatch := router.PreMatch(metadata, fragments[0])
	require.Equal(t, adapter.PreMatchContinue, firstPreMatch.Action)
	firstConn := newR239ScriptedPacketConn(fragments...)
	t.Cleanup(func() { _ = firstConn.Close() })
	firstErr := router.routePacketConnection(context.Background(), firstConn, metadata, nil)
	require.Error(t, firstErr, "the complete ClientHello matches the domain reject rule")
	require.True(t, R.IsRejected(firstErr), "the first attempt fails as a rule rejection")
	require.Zero(t, outbound.receivedCount(), "the first attempt must not reach the outbound")

	// Repeat: the client now sends only the first fragment from the same source and destination.
	// The domain cannot be read from that fragment, so only a refusal memory could keep it refused.
	repeatPreMatch := router.PreMatch(metadata, fragments[0])
	require.Equal(t, adapter.PreMatchContinue, repeatPreMatch.Action)
	repeatConn := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = repeatConn.Close() })
	repeatErr := router.routePacketConnection(context.Background(), repeatConn, metadata, nil)
	require.Error(t, repeatErr, "a repeat of a refused QUIC connection must stay refused")
	require.True(t, R.IsRejected(repeatErr), "the repeat must be rejected by the rule that refused it")
	require.Zero(t, outbound.receivedCount(), "no repeat of the refused flow may reach the outbound")
}

func r239RouterFor(t *testing.T, outbound *f2Outbound) *Router {
	t.Helper()
	return f2Router(t, &f2Resolver{}, outbound,
		&stubRule{action: &R.RuleActionSniff{Timeout: 80 * time.Millisecond}},
		r239DomainRejectRule(t, "www.google.com"),
	)
}

func r239Metadata() adapter.InboundContext {
	return adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     N.NetworkUDP,
		Source:      M.ParseSocksaddr("192.0.2.10:40000"),
		Destination: M.ParseSocksaddr("203.0.113.20:443"),
	}
}

func TestR239UDPRefusalExpiresAndIsRenewed(t *testing.T) {
	fragments := r239Fragments(t)
	outbound := &f2Outbound{tag: "direct"}
	router := r239RouterFor(t, outbound)
	metadata := r239Metadata()
	clock := time.Now()
	router.udpRefusals.now = func() time.Time { return clock }

	first := newR239ScriptedPacketConn(fragments...)
	t.Cleanup(func() { _ = first.Close() })
	require.Error(t, router.routePacketConnection(context.Background(), first, metadata, nil))
	require.EqualValues(t, 1, router.udpRefusals.size.Load())

	// Twenty seconds after the refusal a repeat is refused, and it moves the deadline by 30s more.
	clock = clock.Add(20 * time.Second)
	renewed := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = renewed.Close() })
	require.Error(t, router.routePacketConnection(context.Background(), renewed, metadata, nil))
	require.Zero(t, outbound.receivedCount())

	// 31 seconds after the first refusal is only 11 seconds after the repeat: still refused.
	clock = clock.Add(11 * time.Second)
	stillRefused := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = stillRefused.Close() })
	require.Error(t, router.routePacketConnection(context.Background(), stillRefused, metadata, nil))
	require.Zero(t, outbound.receivedCount())

	// 31 seconds after the last attempt the fragment is judged by the rules again. It has no
	// domain, so the domain rule does not match and the default outbound is reached.
	clock = clock.Add(31 * time.Second)
	expired := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = expired.Close() })
	require.NoError(t, router.routePacketConnection(context.Background(), expired, metadata, nil))
	require.Equal(t, 1, outbound.receivedCount())
	require.Zero(t, router.udpRefusals.size.Load())
}

func TestR239UDPRefusalGenerationReloadAndChangedRule(t *testing.T) {
	fragments := r239Fragments(t)
	t.Run("generation", func(t *testing.T) {
		outbound := &f2Outbound{tag: "direct"}
		router := r239RouterFor(t, outbound)
		metadata := r239Metadata()
		full := newR239ScriptedPacketConn(fragments...)
		t.Cleanup(func() { _ = full.Close() })
		require.Error(t, router.routePacketConnection(context.Background(), full, metadata, nil))
		router.packetGuardEpoch.Add(1)
		repeat := newR239ScriptedPacketConn(fragments[0])
		t.Cleanup(func() { _ = repeat.Close() })
		require.NoError(t, router.routePacketConnection(context.Background(), repeat, metadata, nil),
			"a network or rule-set generation change drops the old refusal")
		require.Equal(t, 1, outbound.receivedCount())
		require.Zero(t, router.udpRefusals.size.Load())
	})

	t.Run("fresh router", func(t *testing.T) {
		oldOutbound := &f2Outbound{tag: "direct"}
		oldRouter := r239RouterFor(t, oldOutbound)
		metadata := r239Metadata()
		full := newR239ScriptedPacketConn(fragments...)
		t.Cleanup(func() { _ = full.Close() })
		require.Error(t, oldRouter.routePacketConnection(context.Background(), full, metadata, nil))

		newOutbound := &f2Outbound{tag: "direct"}
		reloaded := r239RouterFor(t, newOutbound)
		repeat := newR239ScriptedPacketConn(fragments[0])
		t.Cleanup(func() { _ = repeat.Close() })
		require.NoError(t, reloaded.routePacketConnection(context.Background(), repeat, metadata, nil),
			"a reload builds a new router with an empty refusal memory")
		require.Equal(t, 1, newOutbound.receivedCount())
		require.Zero(t, reloaded.udpRefusals.size.Load())
	})

	t.Run("changed rule at the same index", func(t *testing.T) {
		outbound := &f2Outbound{tag: "direct"}
		router := r239RouterFor(t, outbound)
		metadata := r239Metadata()
		full := newR239ScriptedPacketConn(fragments...)
		t.Cleanup(func() { _ = full.Close() })
		require.Error(t, router.routePacketConnection(context.Background(), full, metadata, nil))
		router.rules[1] = r239DomainRejectRule(t, "www.google.com")
		repeat := newR239ScriptedPacketConn(fragments[0])
		t.Cleanup(func() { _ = repeat.Close() })
		require.NoError(t, router.routePacketConnection(context.Background(), repeat, metadata, nil),
			"a different action object at the same index invalidates its old entry")
		require.Equal(t, 1, outbound.receivedCount())
		require.Zero(t, router.udpRefusals.size.Load())
	})
}

func TestR239UDPRefusalMemoryBoundAndEviction(t *testing.T) {
	var memory udpRefusalMemory
	start := time.Unix(1000, 0)
	const epoch = uint64(7)
	key := func(i int) udpRefusalKey {
		return udpRefusalKey{
			inbound:     "tun-in",
			source:      netip.MustParseAddrPort("192.0.2.10:40000"),
			destination: netip.AddrPortFrom(netip.MustParseAddr("203.0.113.20"), uint16(1000+i)),
		}
	}
	for i := 0; i < udpRefusalLimit; i++ {
		memory.add(key(i), udpRefusalEntry{ruleIndex: i}, start.Add(time.Duration(i)*time.Millisecond), epoch)
	}
	require.EqualValues(t, udpRefusalLimit, memory.size.Load())
	at := start.Add(time.Duration(udpRefusalLimit-1) * time.Millisecond)
	_, ok := memory.hit(key(0), at, epoch)
	require.True(t, ok, "the first entry is live before the next write")
	memory.add(key(udpRefusalLimit), udpRefusalEntry{}, at, epoch)
	require.EqualValues(t, udpRefusalLimit, memory.size.Load(), "the memory never exceeds 1024 live entries")
	_, ok = memory.hit(key(0), at, epoch)
	require.True(t, ok, "an entry whose deadline was moved is not the nearest deadline")
	_, ok = memory.hit(key(1), at, epoch)
	require.False(t, ok, "a full write evicts the nearest deadline")
	_, ok = memory.hit(key(udpRefusalLimit), at, epoch)
	require.True(t, ok, "the write that evicted another entry is retained")
	for i := 0; i < 100; i++ {
		memory.add(key(3000+i), udpRefusalEntry{}, at, epoch)
	}
	require.LessOrEqual(t, int(memory.size.Load()), udpRefusalLimit)

	later := at.Add(udpRefusalLifetime + time.Second)
	memory.add(key(5000), udpRefusalEntry{}, later, epoch)
	require.EqualValues(t, 1, memory.size.Load(), "expired entries are removed before a full memory evicts a live one")
	_, ok = memory.hit(key(5000), later.Add(udpRefusalLifetime), epoch)
	require.False(t, ok, "an entry expires at 30 seconds without another attempt")
	require.Zero(t, memory.size.Load())
}

func TestR239UDPRefusalLeavesOtherTuplesAndTCPAlone(t *testing.T) {
	fragments := r239Fragments(t)
	outbound := &f2Outbound{tag: "direct"}
	router := r239RouterFor(t, outbound)
	metadata := r239Metadata()
	full := newR239ScriptedPacketConn(fragments...)
	t.Cleanup(func() { _ = full.Close() })
	require.Error(t, router.routePacketConnection(context.Background(), full, metadata, nil))

	otherSource := metadata
	otherSource.Source = M.ParseSocksaddr("192.0.2.10:40001")
	sourceConn := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = sourceConn.Close() })
	require.NoError(t, router.routePacketConnection(context.Background(), sourceConn, otherSource, nil))

	otherDestination := metadata
	otherDestination.Destination = M.ParseSocksaddr("203.0.113.21:443")
	destinationConn := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = destinationConn.Close() })
	require.NoError(t, router.routePacketConnection(context.Background(), destinationConn, otherDestination, nil))

	otherInbound := metadata
	otherInbound.Inbound = "another-in"
	inboundConn := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = inboundConn.Close() })
	require.NoError(t, router.routePacketConnection(context.Background(), inboundConn, otherInbound, nil))
	require.Equal(t, 3, outbound.receivedCount(), "another source port, destination or inbound is judged normally")

	plain := metadata
	plain.Source = M.ParseSocksaddr("192.0.2.10:40002")
	plainConn := newR239ScriptedPacketConn([]byte("an ordinary UDP datagram, not a QUIC Initial"))
	t.Cleanup(func() { _ = plainConn.Close() })
	require.NoError(t, router.routePacketConnection(context.Background(), plainConn, plain, nil))
	require.Equal(t, 4, outbound.receivedCount(), "unrelated UDP is not refused by the memory")

	tcp := metadata
	tcp.Network = N.NetworkTCP
	require.Equal(t, adapter.PreMatchContinue, router.PreMatch(tcp, fragments[0]).Action,
		"the refusal memory is never consulted for TCP")
	require.NoError(t, f2RouteConnection(router, &f2CountingConn{}, tcp))
	require.Equal(t, 5, outbound.receivedCount(), "the TCP path is not affected by a UDP refusal")
	require.EqualValues(t, 1, router.udpRefusals.size.Load())
}

func TestR239PreMatchRefusalIsRememberedForFragmentRepeat(t *testing.T) {
	fragments := r239Fragments(t)
	outbound := &f2Outbound{tag: "direct"}
	router := r239RouterFor(t, outbound)
	metadata := r239Metadata()
	initial := quicClientInitial(t, "www.google.com")
	require.Equal(t, adapter.PreMatchReject, router.PreMatch(metadata, initial).Action)
	require.EqualValues(t, 1, router.udpRefusals.size.Load())
	require.Equal(t, adapter.PreMatchContinue, router.PreMatch(metadata, fragments[0]).Action,
		"a repeat fragment continues to the full pass instead of being cached as a pre-match rejection")
	repeat := newR239ScriptedPacketConn(fragments[0])
	t.Cleanup(func() { _ = repeat.Close() })
	require.Error(t, router.routePacketConnection(context.Background(), repeat, metadata, nil))
	require.Zero(t, outbound.receivedCount())
}

func TestR239ReplyRejectAndNonQUICRefusalLeaveNoEntry(t *testing.T) {
	fragments := r239Fragments(t)
	metadata := r239Metadata()

	replyOutbound := &f2Outbound{tag: "direct"}
	replyRouter := f2Router(t, &f2Resolver{}, replyOutbound,
		&stubRule{action: &R.RuleActionSniff{Timeout: 80 * time.Millisecond}},
		r239DomainRejectRuleMethod(t, "www.google.com", "reply"),
	)
	replyConn := newR239ScriptedPacketConn(fragments...)
	t.Cleanup(func() { _ = replyConn.Close() })
	require.Error(t, replyRouter.routePacketConnection(context.Background(), replyConn, metadata, nil))
	require.Zero(t, replyRouter.udpRefusals.size.Load(), "method reply is not a supported UDP refusal and is not remembered")
	require.Zero(t, replyOutbound.receivedCount())

	plainOutbound := &f2Outbound{tag: "direct"}
	plainRouter := f2Router(t, &f2Resolver{}, plainOutbound,
		&stubRule{action: &R.RuleActionReject{Method: "default"}},
	)
	plainConn := newR239ScriptedPacketConn([]byte("an ordinary UDP datagram"))
	t.Cleanup(func() { _ = plainConn.Close() })
	require.Error(t, plainRouter.routePacketConnection(context.Background(), plainConn, metadata, nil))
	require.Zero(t, plainRouter.udpRefusals.size.Load(), "a refusal of non-QUIC UDP is not remembered")
	require.Zero(t, plainOutbound.receivedCount())
}
