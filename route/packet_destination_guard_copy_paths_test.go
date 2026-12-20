package route

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// guardPoisonReadWaiterSource would bypass ReadPacket if the actual copy entry
// path unwrapped it: its waiter hands out a forbidden destination directly.
type guardPoisonReadWaiterSource struct {
	*guardReviewSource
	waiterCalls atomic.Int32
}

func (s *guardPoisonReadWaiterSource) InitializeReadWaiter(N.ReadWaitOptions) bool { return false }

func (s *guardPoisonReadWaiterSource) WaitReadPacket() (*buf.Buffer, M.Socksaddr, error) {
	if s.waiterCalls.Add(1) > 1 {
		return nil, M.Socksaddr{}, errGuardReviewExhausted
	}
	buffer := buf.NewSize(13)
	_, _ = buffer.WriteString("waiter-poison")
	return buffer, M.ParseSocksaddr("10.0.0.66:53"), nil
}

type guardPoisonBatchReadWaiterSource struct {
	*guardReviewSource
	batchCalls atomic.Int32
}

func (s *guardPoisonBatchReadWaiterSource) InitializeReadWaiter(N.ReadWaitOptions) bool { return false }

func (s *guardPoisonBatchReadWaiterSource) WaitReadPackets() ([]*buf.Buffer, []M.Socksaddr, error) {
	if s.batchCalls.Add(1) > 1 {
		return nil, nil, errGuardReviewExhausted
	}
	buffer := buf.NewSize(12)
	_, _ = buffer.WriteString("batch-poison")
	return []*buf.Buffer{buffer}, []M.Socksaddr{M.ParseSocksaddr("10.0.0.77:53")}, nil
}

// guardCopyRecorder is both an ordinary packet writer and a batch writer, so
// the real copy automation can choose whichever path the source exposes.
type guardCopyRecorder struct {
	mu           sync.Mutex
	destinations []M.Socksaddr
	payloads     []string
	batchCalls   int
}

func (w *guardCopyRecorder) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	w.mu.Lock()
	w.destinations = append(w.destinations, destination)
	w.payloads = append(w.payloads, string(buffer.Bytes()))
	w.mu.Unlock()
	buffer.Release()
	return nil
}

func (w *guardCopyRecorder) WritePacketBatch(buffers []*buf.Buffer, destinations []M.Socksaddr) error {
	w.mu.Lock()
	w.batchCalls++
	for index, buffer := range buffers {
		if index < len(destinations) {
			w.destinations = append(w.destinations, destinations[index])
		}
		w.payloads = append(w.payloads, string(buffer.Bytes()))
	}
	w.mu.Unlock()
	for _, buffer := range buffers {
		buffer.Release()
	}
	return nil
}

func TestPacketDestinationGuardActualCopyWaiterPathsDoNotBypass(t *testing.T) {
	ctx := context.Background()
	router := &Router{
		ctx:            ctx,
		logger:         log.NewNOPFactory().Logger(),
		rules:          []adapter.Rule{guardRejectCIDR(t, "10.0.0.0/8")},
		ruleNeedsPaths: []bool{false},
	}
	allowed := M.ParseSocksaddr("203.0.113.10:53")
	forbidden := M.ParseSocksaddr("10.0.0.5:53")

	t.Run("read-waiter positive control and guarded fallback", func(t *testing.T) {
		// Without the guard the real CopyPacket entry takes the waiter fast
		// path. This control proves the fixture is capable of bypassing a
		// guard that exposed the waiter.
		unprotected := &guardPoisonReadWaiterSource{
			guardReviewSource: &guardReviewSource{},
		}
		control := &guardCopyRecorder{}
		_, _ = bufio.CopyPacket(control, unprotected)
		require.NotEmpty(t, control.destinations)
		require.Equal(t, M.ParseSocksaddr("10.0.0.66:53"), control.destinations[0])
		require.Positive(t, unprotected.waiterCalls.Load())

		source := &guardPoisonReadWaiterSource{
			guardReviewSource: &guardReviewSource{packets: []guardReviewPacket{
				{destination: allowed, payload: "allowed-via-read"},
				{destination: forbidden, payload: "blocked-fallback"},
			}},
		}
		guard := newPacketDestinationGuard(ctx, router, source, adapter.InboundContext{Network: N.NetworkUDP}, nil)
		recorder := &guardCopyRecorder{}
		_, _ = bufio.CopyPacket(recorder, guard)
		require.Equal(t, []string{"allowed-via-read"}, recorder.payloads)
		require.Equal(t, []M.Socksaddr{allowed}, recorder.destinations)
		require.Zero(t, source.waiterCalls.Load(),
			"the guard must hide the inner packet waiter from CopyPacket's actual entry path")
	})

	t.Run("batch-reader positive control and guarded fallback", func(t *testing.T) {
		unprotected := &guardPoisonBatchReadWaiterSource{
			guardReviewSource: &guardReviewSource{},
		}
		control := &guardCopyRecorder{}
		_, _ = bufio.CopyPacket(control, unprotected)
		require.Positive(t, control.batchCalls)
		require.NotEmpty(t, control.destinations)
		require.Equal(t, M.ParseSocksaddr("10.0.0.77:53"), control.destinations[0])
		require.Positive(t, unprotected.batchCalls.Load())

		source := &guardPoisonBatchReadWaiterSource{
			guardReviewSource: &guardReviewSource{packets: []guardReviewPacket{
				{destination: allowed, payload: "allowed-via-batch-entry"},
				{destination: forbidden, payload: "blocked-batch-fallback"},
			}},
		}
		guard := newPacketDestinationGuard(ctx, router, source, adapter.InboundContext{Network: N.NetworkUDP}, nil)
		recorder := &guardCopyRecorder{}
		// CopyPacketWithCounters is the route copy loop's actual entry point.
		_, _ = bufio.CopyPacketWithCounters(recorder, guard, guard, nil, nil)
		require.Equal(t, []string{"allowed-via-batch-entry"}, recorder.payloads)
		require.Equal(t, []M.Socksaddr{allowed}, recorder.destinations)
		require.Zero(t, recorder.batchCalls)
		require.Zero(t, source.batchCalls.Load(),
			"the guard must hide the inner batch waiter from CopyPacketWithCounters")
	})
}
