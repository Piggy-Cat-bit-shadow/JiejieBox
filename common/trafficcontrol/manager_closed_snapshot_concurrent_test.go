package trafficcontrol

// The concurrency contract of the closed window.
//
// The closed history is read by the Clash API and the OOM report on their own goroutines while the
// data plane closes connections, and the projection changes what a close COPIES. This test drives
// both sides at once - four closers and four readers over Connections/ClosedConnections/Total/
// ConnectionsLen, plus an event subscriber - so `-race` can see any read/write pair the projection
// introduced on a shared per-flow object. It makes no ordering assertion; the field, sequence and
// total contracts live in the deterministic tests.

import (
	"context"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

func TestClosedHistoryConcurrentReadAndCloseIsRaceFree(t *testing.T) {
	manager := NewManager()
	subscription, _, err := manager.SubscribeEvents()
	require.NoError(t, err)
	t.Cleanup(func() { manager.UnSubscribeEvents(subscription) })

	stop := make(chan struct{})

	var readers sync.WaitGroup
	for range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = manager.Connections()
				_ = manager.ClosedConnections()
				_, _ = manager.Total()
				_ = manager.ConnectionsLen()
			}
		}()
	}

	var events sync.WaitGroup
	events.Add(1)
	go func() {
		defer events.Done()
		for {
			select {
			case <-stop:
				return
			case <-subscription:
			}
		}
	}()

	outbound := closedSnapshotOutbound{}
	source := M.SocksaddrFrom(netip.MustParseAddr("192.0.2.20"), 12345)
	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443)

	var writers sync.WaitGroup
	for worker := range 4 {
		writers.Add(1)
		go func(worker int) {
			defer writers.Done()
			for index := range 200 {
				metadata := adapter.InboundContext{
					Inbound:       "mixed-in",
					InboundType:   "mixed",
					IPVersion:     4,
					Network:       "tcp",
					Source:        source,
					Destination:   destination,
					Outbound:      "proxy",
					Domain:        "example.com",
					OutboundChain: []adapter.Outbound{outbound},
					DestinationAddresses: []netip.Addr{
						netip.MustParseAddr("203.0.113.10"),
					},
					DNSResponse:  nil,
					SniffContext: make([]byte, 256),
					ProcessInfo:  &adapter.ConnectionOwner{ProcessID: uint32(worker)},
				}
				tracked := manager.RoutedConnection(context.Background(), closedSnapshotConn{}, metadata, nil, outbound)
				if index%2 == 0 {
					_ = tracked.Close()
				}
			}
			manager.CloseAllConnections()
		}(worker)
	}

	writers.Wait()
	close(stop)
	readers.Wait()
	events.Wait()

	require.LessOrEqual(t, len(manager.ClosedConnections()), closedConnectionsLimit)
	require.Zero(t, manager.ConnectionsLen(), "CloseAll must leave no live connection behind")
}
