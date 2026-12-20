package route

import (
	"context"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/network"
)

// packetHandoffLeaseManager publishes old for the rule lookup, then refuses the
// lease once (the publication point retired old) and serves replacement under
// the same tag. This is the packet-session counterpart of the stream hand-off
// race already retried by routeConnection.
type packetHandoffLeaseManager struct {
	*stubOutboundManager
	old         *f2Outbound
	replacement *f2Outbound
	mu          sync.Mutex
	refused     bool
}

func (m *packetHandoffLeaseManager) AcquireOutbound(object adapter.Outbound) (func(), bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if object == m.old && !m.refused {
		m.refused = true
		m.byTag["proxy"] = m.replacement
		return nil, false
	}
	if object == m.old {
		return nil, false
	}
	return func() {}, true
}

func TestPacketRouteRetriesOnceWhenLeafReplacedAtHandoff(t *testing.T) {
	oldOutbound := &f2Outbound{tag: "proxy"}
	replacement := &f2Outbound{tag: "proxy"}
	manager := &packetHandoffLeaseManager{
		stubOutboundManager: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{"proxy": oldOutbound},
			def:   oldOutbound,
		},
		old:         oldOutbound,
		replacement: replacement,
	}
	router := f2Router(t, &f2Resolver{}, oldOutbound, f2RouteRule(t, "proxy"))
	router.outbound = manager

	err := router.routePacketConnection(
		context.Background(), &plainPacketConn{}, f2Metadata(network.NetworkUDP), func(error) {},
	)
	if err != nil {
		t.Fatalf("packet route failed although the tag still resolves to a live outbound: %v", err)
	}
	if oldOutbound.receivedCount() != 0 {
		t.Fatalf("retired old outbound received %d packet sessions, want 0", oldOutbound.receivedCount())
	}
	if replacement.receivedCount() != 1 {
		t.Fatalf("replacement outbound received %d packet sessions, want 1", replacement.receivedCount())
	}
}
