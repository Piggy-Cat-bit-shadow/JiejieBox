package route

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	outbound "github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// guardGenerationOutbound is a real UDP forwarding handler. Each generation
// owns a distinct real loopback receiver target, so the old and new outbound
// generations can be distinguished by actual received packet counts.
type guardGenerationOutbound struct {
	adapter.Outbound
	tag    string
	target *net.UDPAddr
}

func (o *guardGenerationOutbound) Tag() string            { return o.tag }
func (o *guardGenerationOutbound) Type() string           { return "guard-generation" }
func (o *guardGenerationOutbound) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (o *guardGenerationOutbound) Dependencies() []string { return nil }

func (o *guardGenerationOutbound) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	defer func() {
		_ = conn.Close()
		if onClose != nil {
			onClose(nil)
		}
	}()
	for {
		packet := buf.NewSize(2048)
		_, err := conn.ReadPacket(packet)
		if err != nil {
			packet.Release()
			return
		}
		socket, dialErr := net.DialUDP("udp4", nil, o.target)
		if dialErr == nil {
			_, _ = socket.Write(packet.Bytes())
			_ = socket.Close()
		}
		packet.Release()
	}
}

type guardGenerationRegistry struct {
	mu      sync.Mutex
	targets []*net.UDPAddr
	next    int
}

func (r *guardGenerationRegistry) OptionTypes() []string            { return []string{"guard-generation"} }
func (r *guardGenerationRegistry) CreateOptions(string) (any, bool) { return nil, true }
func (r *guardGenerationRegistry) CreateOutbound(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, _ string, _ any) (adapter.Outbound, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.next >= len(r.targets) {
		return nil, nil
	}
	target := r.targets[r.next]
	r.next++
	return &guardGenerationOutbound{tag: tag, target: target}, nil
}

func guardWaitReceiverCount(t *testing.T, count interface{ Load() int32 }, want int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if count.Load() == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("receiver count = %d, want %d", count.Load(), want)
}

func TestPacketDestinationGuardGenerationPinnedToOldOutboundReceiver(t *testing.T) {
	oldReceiver, oldCount := guardStartUDPReceiver(t)
	newReceiver, newCount := guardStartUDPReceiver(t)
	registry := &guardGenerationRegistry{
		targets: []*net.UDPAddr{
			oldReceiver.LocalAddr().(*net.UDPAddr),
			newReceiver.LocalAddr().(*net.UDPAddr),
		},
	}
	manager := outbound.NewManager(registry, nil, "")
	logger := log.NewNOPFactory().Logger()
	require.NoError(t, manager.Create(context.Background(), nil, logger, "direct", "guard-generation", nil))
	oldOutbound, loaded := manager.Outbound("direct")
	require.True(t, loaded)
	routeAction := option.RuleAction{
		Action:       C.RuleActionTypeRoute,
		RouteOptions: option.RouteActionOptions{Outbound: "direct"},
	}
	router := &Router{
		ctx:            context.Background(),
		logger:         logger,
		rules:          []adapter.Rule{guardCIDRRule(t, "203.0.113.0/24", routeAction)},
		ruleNeedsPaths: []bool{false},
		outbound:       manager,
	}
	client := newGuardFakeIPClientConn()
	metadata := adapter.InboundContext{
		Inbound:                 "test-in",
		Network:                 N.NetworkUDP,
		Source:                  M.ParseSocksaddr("192.0.2.10:40000"),
		Destination:             M.ParseSocksaddr("203.0.113.10:53"),
		UoTDatagramDestinations: true,
	}
	routeDone := make(chan error, 1)
	go func() {
		routeDone <- router.routePacketConnection(context.Background(), client, metadata, nil)
	}()
	t.Cleanup(func() {
		_ = client.Close()
		select {
		case <-routeDone:
		case <-time.After(5 * time.Second):
		}
	})

	// The session is created with the old outbound generation; its first
	// datagram reaches the old generation's real receiver.
	client.uploads <- M.ParseSocksaddr("203.0.113.10:53")
	client.payloads <- []byte("old-generation")
	guardWaitReceiverCount(t, oldCount, 1)
	require.Zero(t, newCount.Load())

	// A provider publishes a new object under the SAME tag while the packet
	// session is live. The guard cache is invalidated by the topology stamp and
	// the new per-datagram destination must not be authorised: the live session
	// is fixed to the old outbound generation, not merely the tag string.
	require.NoError(t, manager.ReplaceOwned(context.Background(), nil, logger, "direct", "guard-generation", nil, "provider"))
	newOutbound, loaded := manager.Outbound("direct")
	require.True(t, loaded)
	require.NotSame(t, oldOutbound, newOutbound)

	client.uploads <- M.ParseSocksaddr("203.0.113.20:53")
	client.payloads <- []byte("new-generation-destination")
	time.Sleep(150 * time.Millisecond)
	require.Equal(t, int32(1), oldCount.Load(),
		"a new per-datagram destination must not be delivered by the old already-established outbound")
	require.Zero(t, newCount.Load(),
		"a live packet session must not be silently retargeted to the new provider generation")
}
