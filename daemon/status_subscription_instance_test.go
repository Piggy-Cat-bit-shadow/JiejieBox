package daemon

// R2-10 / SPEC 202: a status subscription's traffic baseline belongs to one instance.
//
// These tests use the REAL StartedService.SubscribeStatus and the REAL trafficcontrol.Manager.
// Only the gRPC stream is a test double: it hands every frame to the test and waits for an
// acknowledgement, so the test decides exactly when the next status read may begin. No ordering
// depends on sleeping.

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/metadata"
)

// r3StatusStream is the server side of one SubscribeStatus call. Send publishes the frame and
// then waits for the test's acknowledgement before the subscription can read the next sample.
type r3StatusStream struct {
	ctx    context.Context
	frames chan *Status
	ack    chan struct{}
}

func (s *r3StatusStream) Send(status *Status) error {
	select {
	case s.frames <- status:
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
	select {
	case <-s.ack:
		return nil
	case <-s.ctx.Done():
		return s.ctx.Err()
	}
}

func (s *r3StatusStream) SetHeader(metadata.MD) error  { return nil }
func (s *r3StatusStream) SendHeader(metadata.MD) error { return nil }
func (s *r3StatusStream) SetTrailer(metadata.MD)       {}
func (s *r3StatusStream) Context() context.Context     { return s.ctx }
func (s *r3StatusStream) SendMsg(any) error            { return nil }
func (s *r3StatusStream) RecvMsg(any) error            { return nil }

type r3StatusHarness struct {
	t       *testing.T
	service *StartedService
	cancel  context.CancelFunc
	stream  *r3StatusStream
	done    chan error
	drained bool
}

// r3StatusReplace publishes an instance (or nil for a stop) the same way production does: both
// the instance and its identity change together under serviceAccess.
func r3StatusReplace(t *testing.T, service *StartedService, instance *Instance) {
	t.Helper()
	service.serviceAccess.Lock()
	service.setInstanceLocked(instance)
	service.serviceAccess.Unlock()
}

func newR3StatusService(initial *Instance) *StartedService {
	service := &StartedService{ctx: context.Background()}
	if initial != nil {
		service.serviceAccess.Lock()
		service.setInstanceLocked(initial)
		service.serviceAccess.Unlock()
	}
	return service
}

func subscribeR3Status(t *testing.T, service *StartedService, interval time.Duration) *r3StatusHarness {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stream := &r3StatusStream{ctx: ctx, frames: make(chan *Status), ack: make(chan struct{})}
	h := &r3StatusHarness{t: t, service: service, cancel: cancel, stream: stream, done: make(chan error, 1)}
	go func() {
		h.done <- service.SubscribeStatus(&SubscribeStatusRequest{Interval: int64(interval)}, stream)
	}()
	t.Cleanup(func() {
		if h.drained {
			return
		}
		cancel()
		select {
		case <-h.done:
		case <-time.After(10 * time.Second):
			t.Errorf("SubscribeStatus did not return after the stream context was cancelled")
		}
	})
	return h
}

func (h *r3StatusHarness) next(label string) *Status {
	h.t.Helper()
	select {
	case frame := <-h.stream.frames:
		return frame
	case <-time.After(10 * time.Second):
		h.t.Fatalf("%s: timed out waiting for a status frame", label)
		return nil
	}
}

func (h *r3StatusHarness) release(label string) {
	h.t.Helper()
	select {
	case h.stream.ack <- struct{}{}:
	case <-time.After(10 * time.Second):
		h.t.Fatalf("%s: timed out acknowledging a status frame", label)
	}
}

func (h *r3StatusHarness) close(label string) error {
	h.t.Helper()
	h.drained = true
	h.cancel()
	select {
	case err := <-h.done:
		return err
	case <-time.After(10 * time.Second):
		h.t.Fatalf("%s: SubscribeStatus did not return after close", label)
		return nil
	}
}

type r3StatusOutbound struct{ adapter.Outbound }

func (r3StatusOutbound) Tag() string  { return "r3-status-direct" }
func (r3StatusOutbound) Type() string { return "direct" }

func newR3StatusTrafficManager(t *testing.T, upload, download int) *trafficcontrol.Manager {
	t.Helper()
	manager := trafficcontrol.NewManager()
	if upload > 0 || download > 0 {
		growR3StatusTraffic(t, manager, upload, download)
	}
	return manager
}

func writeR3StatusAll(writer io.Writer, size int) error {
	buffer := make([]byte, size)
	for len(buffer) > 0 {
		n, err := writer.Write(buffer)
		if n > 0 {
			buffer = buffer[n:]
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// growR3StatusTraffic carries exactly upload bytes from the peer into the traffic-tracked
// connection (the tracker counts a read as upload) and download bytes back out, then closes the
// connection so the totals also pass through the manager's closed-connection retention.
func growR3StatusTraffic(t *testing.T, manager *trafficcontrol.Manager, upload, download int) {
	t.Helper()
	beforeUpload, beforeDownload := manager.Total()
	local, peer := net.Pipe()
	outbound := r3StatusOutbound{}
	conn := manager.RoutedConnection(context.Background(), local,
		adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}, nil, outbound)

	var waitGroup sync.WaitGroup
	errCh := make(chan error, 4)
	if upload > 0 {
		waitGroup.Add(2)
		go func() {
			defer waitGroup.Done()
			errCh <- writeR3StatusAll(peer, upload)
		}()
		go func() {
			defer waitGroup.Done()
			_, err := io.ReadFull(conn, make([]byte, upload))
			errCh <- err
		}()
	}
	if download > 0 {
		waitGroup.Add(2)
		go func() {
			defer waitGroup.Done()
			errCh <- writeR3StatusAll(conn, download)
		}()
		go func() {
			defer waitGroup.Done()
			_, err := io.ReadFull(peer, make([]byte, download))
			errCh <- err
		}()
	}
	waitGroup.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}
	require.NoError(t, conn.Close())
	require.NoError(t, peer.Close())
	require.Eventually(t, func() bool {
		uploadTotal, downloadTotal := manager.Total()
		return uploadTotal == beforeUpload+int64(upload) && downloadTotal == beforeDownload+int64(download)
	}, 5*time.Second, time.Millisecond,
		"the traffic manager must report %d/%d bytes", beforeUpload+int64(upload), beforeDownload+int64(download))
}

// r3StatusBlockingConnectionManager is a connection manager whose Count call can be held: it
// stands in for a status read that began on the old instance and completes after the instance
// was replaced.
type r3StatusBlockingConnectionManager struct {
	adapter.ConnectionManager
	blockAt int32
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func newR3StatusBlockingConnectionManager(blockAt int32) *r3StatusBlockingConnectionManager {
	return &r3StatusBlockingConnectionManager{
		blockAt: blockAt,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (m *r3StatusBlockingConnectionManager) Count() int {
	if m.calls.Add(1) == m.blockAt {
		close(m.entered)
		<-m.release
	}
	return 1
}

func TestStatusSubscriptionAcrossInstanceReplacement(t *testing.T) {
	first := newR3StatusTrafficManager(t, 60, 0) // the historical -6/0 shape: upload-only old total
	service := newR3StatusService(&Instance{trafficManager: first, instanceIdentity: "r3-status-instance-1"})
	h := subscribeR3Status(t, service, 2*time.Millisecond)

	frame := h.next("first frame")
	require.True(t, frame.TrafficAvailable)
	require.EqualValues(t, 60, frame.UplinkTotal)
	require.Zero(t, frame.DownlinkTotal)
	require.Zero(t, frame.Uplink, "the first frame carries no rate")
	require.Zero(t, frame.Downlink)

	// Replace the old instance (60/0) with an empty new one: the old baseline must not be used.
	second := newR3StatusTrafficManager(t, 0, 0)
	r3StatusReplace(t, service, &Instance{trafficManager: second, instanceIdentity: "r3-status-instance-2"})
	h.release("first frame")

	frame = h.next("first frame of empty new instance")
	require.True(t, frame.TrafficAvailable)
	require.Zero(t, frame.UplinkTotal)
	require.Zero(t, frame.DownlinkTotal)
	require.Zero(t, frame.Uplink, "new instance first delta must not subtract the old total")
	require.Zero(t, frame.Downlink)

	// Same-instance growth is the exact difference from the same instance's previous totals.
	growR3StatusTraffic(t, second, 7, 3)
	h.release("empty new instance")

	frame = h.next("growth on the new instance")
	require.EqualValues(t, 7, frame.UplinkTotal)
	require.EqualValues(t, 3, frame.DownlinkTotal)
	require.EqualValues(t, 7, frame.Uplink)
	require.EqualValues(t, 3, frame.Downlink)

	growR3StatusTraffic(t, second, 5, 2)
	h.release("growth on the new instance")

	frame = h.next("second growth on the same instance")
	require.EqualValues(t, 12, frame.UplinkTotal)
	require.EqualValues(t, 5, frame.DownlinkTotal)
	require.EqualValues(t, 5, frame.Uplink)
	require.EqualValues(t, 2, frame.Downlink)

	// A new instance whose totals are already larger than the old final total counts from zero.
	third := newR3StatusTrafficManager(t, 40, 10)
	r3StatusReplace(t, service, &Instance{trafficManager: third, instanceIdentity: "r3-status-instance-3"})
	h.release("second growth on the same instance")

	frame = h.next("richer new instance")
	require.EqualValues(t, 40, frame.UplinkTotal)
	require.EqualValues(t, 10, frame.DownlinkTotal)
	require.EqualValues(t, 40, frame.Uplink, "a new instance counts from zero even above the old total")
	require.EqualValues(t, 10, frame.Downlink)

	// A new instance whose totals stay below the old final total must not go negative.
	shallow := newR3StatusTrafficManager(t, 4, 1)
	r3StatusReplace(t, service, &Instance{trafficManager: shallow, instanceIdentity: "r3-status-instance-4"})
	h.release("richer new instance")

	frame = h.next("new instance below the old final totals")
	require.EqualValues(t, 4, frame.UplinkTotal)
	require.EqualValues(t, 1, frame.DownlinkTotal)
	require.EqualValues(t, 4, frame.Uplink)
	require.EqualValues(t, 1, frame.Downlink)

	// The old instance stops: no instance means zero totals and zero deltas, not a negative one.
	r3StatusReplace(t, service, nil)
	h.release("new instance below the old final totals")

	frame = h.next("stopped")
	require.False(t, frame.TrafficAvailable)
	require.Zero(t, frame.UplinkTotal)
	require.Zero(t, frame.DownlinkTotal)
	require.Zero(t, frame.Uplink)
	require.Zero(t, frame.Downlink)
	h.release("stopped")

	frame = h.next("still stopped")
	require.False(t, frame.TrafficAvailable)
	require.Zero(t, frame.UplinkTotal)
	require.Zero(t, frame.Uplink)

	// Restart after the stop counts the new instance from zero as well.
	fourth := newR3StatusTrafficManager(t, 9, 2)
	r3StatusReplace(t, service, &Instance{trafficManager: fourth, instanceIdentity: "r3-status-instance-5"})
	h.release("still stopped")

	frame = h.next("restart after stop")
	require.True(t, frame.TrafficAvailable)
	require.EqualValues(t, 9, frame.UplinkTotal)
	require.EqualValues(t, 2, frame.DownlinkTotal)
	require.EqualValues(t, 9, frame.Uplink)
	require.EqualValues(t, 2, frame.Downlink)

	require.ErrorIs(t, h.close("primary subscription"), context.Canceled)
}

func TestStatusSubscriptionAcrossThreeStopStartRounds(t *testing.T) {
	base := newR3StatusTrafficManager(t, 50, 30)
	service := newR3StatusService(&Instance{trafficManager: base, instanceIdentity: "r3-status-rounds-base"})
	h := subscribeR3Status(t, service, 2*time.Millisecond)

	frame := h.next("base frame")
	require.EqualValues(t, 50, frame.UplinkTotal)
	require.EqualValues(t, 30, frame.DownlinkTotal)
	require.Zero(t, frame.Uplink)
	require.Zero(t, frame.Downlink)
	r3StatusReplace(t, service, nil)
	h.release("base frame")

	for round := 0; round < 3; round++ {
		frame = h.next(fmt.Sprintf("round %d: no instance", round))
		require.False(t, frame.TrafficAvailable)
		require.Zero(t, frame.UplinkTotal)
		require.Zero(t, frame.DownlinkTotal)
		require.Zero(t, frame.Uplink)
		require.Zero(t, frame.Downlink)

		started := newR3StatusTrafficManager(t, 11+round, 4+round) // always below the previous final total
		r3StatusReplace(t, service, &Instance{trafficManager: started, instanceIdentity: fmt.Sprintf("r3-status-round-%d", round)})
		h.release(fmt.Sprintf("round %d: no instance", round))

		frame = h.next(fmt.Sprintf("round %d: started", round))
		require.True(t, frame.TrafficAvailable)
		require.EqualValues(t, 11+round, frame.UplinkTotal)
		require.EqualValues(t, 4+round, frame.DownlinkTotal)
		require.EqualValues(t, 11+round, frame.Uplink)
		require.EqualValues(t, 4+round, frame.Downlink)

		growR3StatusTraffic(t, started, 3, 5)
		h.release(fmt.Sprintf("round %d: started", round))

		frame = h.next(fmt.Sprintf("round %d: grew", round))
		require.EqualValues(t, 14+round, frame.UplinkTotal)
		require.EqualValues(t, 9+round, frame.DownlinkTotal)
		require.EqualValues(t, 3, frame.Uplink)
		require.EqualValues(t, 5, frame.Downlink)

		r3StatusReplace(t, service, nil)
		h.release(fmt.Sprintf("round %d: grew", round))
	}

	frame = h.next("after three rounds: stopped")
	require.False(t, frame.TrafficAvailable)
	require.Zero(t, frame.UplinkTotal)
	require.Zero(t, frame.Uplink)

	require.ErrorIs(t, h.close("three-round subscription"), context.Canceled)
}

func TestStatusSubscriptionMultipleSubscribersShareOneInstance(t *testing.T) {
	manager := newR3StatusTrafficManager(t, 10, 20)
	service := newR3StatusService(&Instance{trafficManager: manager, instanceIdentity: "r3-status-shared-1"})
	first := subscribeR3Status(t, service, 2*time.Millisecond)
	second := subscribeR3Status(t, service, 2*time.Millisecond)

	firstFrame := first.next("first subscriber, first frame")
	secondFrame := second.next("second subscriber, first frame")
	for name, frame := range map[string]*Status{"first subscriber": firstFrame, "second subscriber": secondFrame} {
		require.True(t, frame.TrafficAvailable, name)
		require.EqualValues(t, 10, frame.UplinkTotal, name)
		require.EqualValues(t, 20, frame.DownlinkTotal, name)
		require.Zero(t, frame.Uplink, name)
		require.Zero(t, frame.Downlink, name)
	}

	growR3StatusTraffic(t, manager, 5, 7)
	first.release("first subscriber, first frame")
	second.release("second subscriber, first frame")

	firstFrame = first.next("first subscriber, growth")
	secondFrame = second.next("second subscriber, growth")
	for name, frame := range map[string]*Status{"first subscriber": firstFrame, "second subscriber": secondFrame} {
		require.EqualValues(t, 15, frame.UplinkTotal, name)
		require.EqualValues(t, 27, frame.DownlinkTotal, name)
		require.EqualValues(t, 5, frame.Uplink, name)
		require.EqualValues(t, 7, frame.Downlink, name)
	}

	replacement := newR3StatusTrafficManager(t, 2, 3)
	r3StatusReplace(t, service, &Instance{trafficManager: replacement, instanceIdentity: "r3-status-shared-2"})
	first.release("first subscriber, growth")
	second.release("second subscriber, growth")

	firstFrame = first.next("first subscriber, after replacement")
	secondFrame = second.next("second subscriber, after replacement")
	for name, frame := range map[string]*Status{"first subscriber": firstFrame, "second subscriber": secondFrame} {
		require.EqualValues(t, 2, frame.UplinkTotal, name)
		require.EqualValues(t, 3, frame.DownlinkTotal, name)
		require.EqualValues(t, 2, frame.Uplink, name)
		require.EqualValues(t, 3, frame.Downlink, name)
	}

	// A subscriber that joins later seeds its own baseline from the current totals.
	late := subscribeR3Status(t, service, 2*time.Millisecond)
	lateFrame := late.next("late subscriber, first frame")
	require.EqualValues(t, 2, lateFrame.UplinkTotal)
	require.EqualValues(t, 3, lateFrame.DownlinkTotal)
	require.Zero(t, lateFrame.Uplink)
	require.Zero(t, lateFrame.Downlink)

	growR3StatusTraffic(t, replacement, 1, 1)
	first.release("first subscriber, after replacement")
	second.release("second subscriber, after replacement")
	late.release("late subscriber, first frame")

	firstFrame = first.next("first subscriber, late growth")
	secondFrame = second.next("second subscriber, late growth")
	lateFrame = late.next("late subscriber, growth")
	for name, frame := range map[string]*Status{"first subscriber": firstFrame, "second subscriber": secondFrame, "late subscriber": lateFrame} {
		require.EqualValues(t, 3, frame.UplinkTotal, name)
		require.EqualValues(t, 4, frame.DownlinkTotal, name)
		require.EqualValues(t, 1, frame.Uplink, name)
		require.EqualValues(t, 1, frame.Downlink, name)
	}

	// Closing one subscriber must not move the other subscribers' baselines.
	require.ErrorIs(t, first.close("first subscriber"), context.Canceled)
	growR3StatusTraffic(t, replacement, 4, 0)
	second.release("second subscriber, late growth")
	late.release("late subscriber, growth")

	secondFrame = second.next("second subscriber, after first closed")
	lateFrame = late.next("late subscriber, after first closed")
	for name, frame := range map[string]*Status{"second subscriber": secondFrame, "late subscriber": lateFrame} {
		require.EqualValues(t, 7, frame.UplinkTotal, name)
		require.EqualValues(t, 4, frame.DownlinkTotal, name)
		require.EqualValues(t, 4, frame.Uplink, name)
		require.Zero(t, frame.Downlink, name)
	}

	require.ErrorIs(t, second.close("second subscriber"), context.Canceled)
	require.ErrorIs(t, late.close("late subscriber"), context.Canceled)
}

func TestStatusSubscriptionDiscardsLateOldInstanceRead(t *testing.T) {
	oldManager := newR3StatusTrafficManager(t, 60, 0)
	blocker := newR3StatusBlockingConnectionManager(2)
	oldInstance := &Instance{
		trafficManager:    oldManager,
		connectionManager: blocker,
		instanceIdentity:  "r3-status-late-old",
	}
	service := newR3StatusService(oldInstance)
	h := subscribeR3Status(t, service, 2*time.Millisecond)

	frame := h.next("first frame")
	require.EqualValues(t, 60, frame.UplinkTotal)
	require.Zero(t, frame.Uplink)
	h.release("first frame")

	select {
	case <-blocker.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the second status read never reached the old instance's connection manager")
	}

	replacement := newR3StatusTrafficManager(t, 5, 5)
	r3StatusReplace(t, service, &Instance{trafficManager: replacement, instanceIdentity: "r3-status-late-new"})
	close(blocker.release)

	frame = h.next("first frame after the late old read")
	require.True(t, frame.TrafficAvailable)
	require.EqualValues(t, 5, frame.UplinkTotal, "the late read of the old instance must be discarded, not published")
	require.EqualValues(t, 5, frame.DownlinkTotal)
	require.EqualValues(t, 5, frame.Uplink, "the new instance's first delta counts from zero")
	require.EqualValues(t, 5, frame.Downlink)
	h.release("first frame after the late old read")

	frame = h.next("new instance, no growth")
	require.EqualValues(t, 5, frame.UplinkTotal)
	require.EqualValues(t, 5, frame.DownlinkTotal)
	require.Zero(t, frame.Uplink)
	require.Zero(t, frame.Downlink)

	require.ErrorIs(t, h.close("late-read subscription"), context.Canceled)
}

func TestStatusSubscriptionCloseAndInstanceReplacementConcurrently(t *testing.T) {
	oldManager := newR3StatusTrafficManager(t, 10, 0)
	blocker := newR3StatusBlockingConnectionManager(2)
	service := newR3StatusService(&Instance{
		trafficManager:    oldManager,
		connectionManager: blocker,
		instanceIdentity:  "r3-status-close-old",
	})
	h := subscribeR3Status(t, service, 2*time.Millisecond)

	frame := h.next("first frame")
	require.EqualValues(t, 10, frame.UplinkTotal)
	h.release("first frame")

	select {
	case <-blocker.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the second status read never reached the old instance's connection manager")
	}

	// The status read is in flight on the old instance. Replacements must still be able to
	// publish (the read does not hold serviceAccess across the manager calls), while the stream
	// is closed concurrently.
	replacements := make([]*Instance, 0, 8)
	for round := 0; round < 8; round++ {
		if round%2 == 0 {
			replacements = append(replacements, &Instance{
				trafficManager:   newR3StatusTrafficManager(t, round+1, round),
				instanceIdentity: fmt.Sprintf("r3-status-close-%d", round),
			})
		} else {
			replacements = append(replacements, nil)
		}
	}
	replacementsDone := make(chan struct{})
	go func() {
		defer close(replacementsDone)
		for _, instance := range replacements {
			service.serviceAccess.Lock()
			service.setInstanceLocked(instance)
			service.serviceAccess.Unlock()
		}
	}()

	h.cancel()
	close(blocker.release)

	select {
	case <-replacementsDone:
	case <-time.After(10 * time.Second):
		t.Fatal("instance replacement was blocked by a status read")
	}
	h.drained = true
	select {
	case err := <-h.done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("SubscribeStatus did not return after its stream was closed during replacement")
	}
}

// TestStatusSubscriptionDirectInstanceAssignmentResets guards the fixture shape used by the LX
// SPEC 202 test and older daemon tests: instance is assigned directly, without setInstanceLocked.
// The snapshot identity must still come from the captured instance, not from an empty mirror.
func TestStatusSubscriptionDirectInstanceAssignmentResets(t *testing.T) {
	service := &StartedService{ctx: context.Background()}
	first := newR3StatusTrafficManager(t, 60, 0)
	service.serviceAccess.Lock()
	service.instance = &Instance{trafficManager: first}
	service.serviceAccess.Unlock()
	h := subscribeR3Status(t, service, 2*time.Millisecond)

	frame := h.next("direct-assignment first frame")
	require.EqualValues(t, 60, frame.UplinkTotal)
	require.Zero(t, frame.Uplink)

	second := newR3StatusTrafficManager(t, 5, 5)
	service.serviceAccess.Lock()
	service.instance = &Instance{trafficManager: second}
	service.serviceAccess.Unlock()
	h.release("direct-assignment first frame")

	frame = h.next("direct-assignment replacement")
	require.EqualValues(t, 5, frame.UplinkTotal)
	require.EqualValues(t, 5, frame.DownlinkTotal)
	require.EqualValues(t, 5, frame.Uplink, "a directly assigned new instance must also restart the baseline")
	require.EqualValues(t, 5, frame.Downlink)

	require.ErrorIs(t, h.close("direct-assignment subscription"), context.Canceled)
}
