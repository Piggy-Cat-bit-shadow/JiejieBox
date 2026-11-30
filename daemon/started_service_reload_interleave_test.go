package daemon

// The reload interleaving of the explicit close-all reclaim.
//
// # The exact window
//
// CloseAllConnections captures the running Instance under serviceAccess, runs both close passes,
// releases the lock, and only THEN looks up the oomkiller service in the captured instance's own
// context. A reload can publish a replacement Instance in that window.
//
// # Why the barrier has to sit BEFORE the context selection
//
// The earlier version of this test published the replacement from a context.Value hook. That hook
// runs INSIDE service.FromContext, i.e. after `nowService.ctx` (or even `s.instance.ctx`) has already
// been evaluated, so an implementation that re-read the CURRENT instance still passed: the hook fired
// while the current instance was still the captured one. Codex proved that by replacing the delivery
// context with `s.instance.ctx` and keeping the old test green.
//
// The barrier is therefore moved to the last instruction before the selection: the route manager's
// tracker Close, inside trafficManager.CloseAllConnections. It runs after the connection-manager close
// pass, with both managers' work still owned by the captured instance, and immediately before
// CloseAllConnections chooses the reclaim context. Any implementation that reads s.instance at that
// point delivers to the replacement and fails: the captured instance's counter stays 0.
//
// The tests also pin the close ORDER (connection pass, then route pass, then the publication) and the
// stop rule: a replacement published while the captured instance is being retired must not receive
// the close's request, and the RPC must not panic or revive the retired instance.

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// reclaimStepLog records the observed order of the close passes and the reload publication.
type reclaimStepLog struct {
	access sync.Mutex
	steps  []string
}

func (l *reclaimStepLog) add(step string) {
	l.access.Lock()
	defer l.access.Unlock()
	l.steps = append(l.steps, step)
}

func (l *reclaimStepLog) snapshot() []string {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]string(nil), l.steps...)
}

// reclaimProbeConnectionManager records the first close pass and optionally runs a hook inside it.
type reclaimProbeConnectionManager struct {
	adapter.ConnectionManager
	log     *reclaimStepLog
	onClose func()

	calls           int
	requestsAtClose uint64
	reclaim         interface{ PostCloseReclaimRequests() uint64 }
}

func (m *reclaimProbeConnectionManager) CloseAll() {
	m.calls++
	if m.reclaim != nil {
		m.requestsAtClose = m.reclaim.PostCloseReclaimRequests()
	}
	m.log.add("connection-close")
	if m.onClose != nil {
		m.onClose()
	}
}

// reclaimProbeConn is the transport behind the route manager's tracker. The route manager closes it
// from CloseAllConnections, so its Close is the last owned instruction before the reclaim context is
// selected.
type reclaimProbeConn struct {
	log     *reclaimStepLog
	onClose func()
}

func (c *reclaimProbeConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *reclaimProbeConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (c *reclaimProbeConn) Close() error {
	c.log.add("route-close")
	if c.onClose != nil {
		c.onClose()
	}
	return nil
}
func (c *reclaimProbeConn) LocalAddr() net.Addr              { return reclaimProbeAddr{} }
func (c *reclaimProbeConn) RemoteAddr() net.Addr             { return reclaimProbeAddr{} }
func (c *reclaimProbeConn) SetDeadline(time.Time) error      { return nil }
func (c *reclaimProbeConn) SetReadDeadline(time.Time) error  { return nil }
func (c *reclaimProbeConn) SetWriteDeadline(time.Time) error { return nil }

type reclaimProbeAddr struct{}

func (reclaimProbeAddr) Network() string { return "test" }
func (reclaimProbeAddr) String() string  { return "test" }

type reclaimProbeOutbound struct {
	adapter.Outbound
}

func (reclaimProbeOutbound) Tag() string  { return "direct" }
func (reclaimProbeOutbound) Type() string { return "direct" }

// newTrackedRouteManager builds the REAL traffic-control manager with one live tracker, so
// CloseAllConnections runs the production close path and the tracker's transport is what publishes
// the replacement.
func newTrackedRouteManager(t *testing.T, conn net.Conn) *trafficcontrol.Manager {
	t.Helper()
	manager := trafficcontrol.NewManager()
	outbound := reclaimProbeOutbound{}
	manager.RoutedConnection(context.Background(), conn, adapter.InboundContext{
		OutboundChain: []adapter.Outbound{outbound},
	}, nil, outbound)
	require.Equal(t, 1, manager.ConnectionsLen(), "the tracker must be live before the close")
	return manager
}

// publishReplacementLocked installs the replacement the way a reload does (the same
// setInstanceLocked the reload path calls), so the next capture sees it.
func publishReplacementLocked(started *StartedService, replacement *Instance) {
	started.serviceAccess.Lock()
	started.setInstanceLocked(replacement)
	started.serviceAccess.Unlock()
}

func TestCloseAllConnectionsDeliversToTheCapturedInstanceAcrossAReload(t *testing.T) {
	ctxA, reclaimA, _ := newReclaimTestOOMService(t)
	ctxB, reclaimB, _ := newReclaimTestOOMService(t)

	steps := &reclaimStepLog{}
	started := &StartedService{}
	published := make(chan struct{})
	instanceA := &Instance{ctx: ctxA}
	probe := &reclaimProbeConnectionManager{log: steps, reclaim: reclaimA}
	instanceA.connectionManager = probe
	instanceA.trafficManager = newTrackedRouteManager(t, &reclaimProbeConn{
		log: steps,
		onClose: func() {
			// The reload lands on the last instruction before the reclaim context is selected.
			steps.add("publish-reload")
			publishReplacementLocked(started, &Instance{ctx: ctxB})
			close(published)
		},
	})
	started.serviceAccess.Lock()
	started.setInstanceLocked(instanceA)
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	select {
	case <-published:
	default:
		t.Fatal("the reload did not land inside the capture-to-delivery window")
	}

	require.Equal(t, []string{"connection-close", "route-close", "publish-reload"}, steps.snapshot(),
		"the reload must land after both close passes and before the reclaim context is selected")
	require.Equal(t, 1, probe.calls, "the connection manager's close pass must run exactly once")
	require.Zero(t, probe.requestsAtClose,
		"the reclaim request must be sent after the close passes, not before them")

	// THE assertion the old barrier could not make: the replacement is already published, so an
	// implementation that selected s.instance here would deliver to B (A would stay 0).
	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests(),
		"the close that captured the old instance must deliver to the old instance's policy")
	require.Zero(t, reclaimB.PostCloseReclaimRequests(),
		"the replacement must not reclaim for connections it never closed")

	// The old instance is not revived: the next close-all captures the published replacement.
	_, err = started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests(),
		"a later close-all must not re-use the retired instance")
	require.Equal(t, uint64(1), reclaimB.PostCloseReclaimRequests())
}

// The stop rule at this layer: the captured instance is being retired while its close passes run (its
// context is cancelled), and a replacement is published. The request must still go to the captured
// instance - whose own stopped timer refuses it - and must never be redirected to the replacement.
func TestCloseAllConnectionsDoesNotRedirectAStoppedInstanceToTheReplacement(t *testing.T) {
	baseCtxA, reclaimA, _ := newReclaimTestOOMService(t)
	ctxA, cancelA := context.WithCancel(baseCtxA)
	ctxB, reclaimB, _ := newReclaimTestOOMService(t)

	steps := &reclaimStepLog{}
	started := &StartedService{}
	published := make(chan struct{})
	instanceA := &Instance{ctx: ctxA}
	probe := &reclaimProbeConnectionManager{
		log: steps,
		onClose: func() {
			// A stop/reload boundary lands between the two close passes.
			cancelA()
			steps.add("publish-reload")
			publishReplacementLocked(started, &Instance{ctx: ctxB})
			close(published)
		},
	}
	instanceA.connectionManager = probe
	started.serviceAccess.Lock()
	started.setInstanceLocked(instanceA)
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err, "a close on a retiring instance must not panic")
	select {
	case <-published:
	default:
		t.Fatal("the stop/reload boundary did not land inside the close-all")
	}
	require.Equal(t, []string{"connection-close", "publish-reload"}, steps.snapshot())
	require.Zero(t, probe.requestsAtClose,
		"the reclaim request must be sent after the close passes, not before them")
	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests(),
		"the retiring instance is still the close's owner; its policy refuses the request itself")
	require.Zero(t, reclaimB.PostCloseReclaimRequests(),
		"a stopped instance's close must never be charged to the replacement")
}
