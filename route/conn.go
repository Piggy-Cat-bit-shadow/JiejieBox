package route

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/sniff"
	"github.com/sagernet/sing-box/common/tlsfragment"
	"github.com/sagernet/sing-box/common/tlsspoof"
	"github.com/sagernet/sing-box/common/trafficclass"
	"github.com/sagernet/sing-box/common/trafficsched"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/x/list"
)

var _ adapter.ConnectionManager = (*ConnectionManager)(nil)
var _ adapter.ConnectionActivityCounter = (*ConnectionManager)(nil)

type ConnectionManager struct {
	logger logger.ContextLogger
	// ownerID is this manager instance's process-unique numeric identity. Flow observations and
	// receipts carry it so a scheduler can tell two managers apart; it is assigned lazily to
	// keep test managers built with a struct literal usable.
	ownerID atomic.Uint64
	// flowRetirePermitGate is the lock-free shared authorization state for one explicit flow
	// retirement. The scheduler can Publish/Revoke it at its own decision boundary without taking
	// m.access; RetireFlowWithPermit claims it inside m.access, the same critical section that
	// verifies the flow identity and detaches it. Its zero value is an empty, revoked gate.
	flowRetirePermitGate adapter.FlowRetirePermitGate
	// flowRetirePermitAcceptedTestHook, when set by a test, runs after the owner's shared-gate
	// Claim succeeded and before the flow is marked detached. It is used to park a claimed action
	// while another goroutine revokes/replaces the permit. Production never sets it.
	flowRetirePermitAcceptedTestHook func()
	// flowRetirePermitBeforeClaimTestHook, when set by a test, runs at the very entry of
	// RetireFlowWithPermit before the owner takes m.access. It parks the old action inside the
	// owner entrance while the scheduler's revocation runs. Production never sets it.
	flowRetirePermitBeforeClaimTestHook func()
	// urlTestHistory, when set, lets a failed connection through a URLTest group clear that group's
	// measurement for the leaf it chose. Without it the next flow reuses a node that just failed to
	// dial. It is optional because most tests construct a manager without a Box context.
	urlTestHistory *urltest.HistoryStorage
	access         sync.Mutex
	// connections holds every dialled connection the manager owns, with the lifecycle record the
	// reclaim policies decide on. It used to be a list of bare io.Closer, which is why the only
	// thing it could do on a network change was close all of them; see conn_reclaim.go.
	connections list.List[managedConn]
	// generation counts network transitions, so "belongs to a path the device has left" is one integer
	// comparison.
	//
	// The stamp is taken when the connection is TRACKED, not when the dial began - `initConnState` reads
	// it, and tracking happens after the dial returns. This comment used to say "at dial time", which is a
	// different instant and was measured to matter: a dial can begin before a transition and be tracked
	// after it, and the two readings disagree about which path the resulting connection belongs to. That
	// disagreement is why the transition's counter bump and its setup-gate advance are now one indivisible
	// step (see dialSetupGate.advanceAndBump); naming the instant correctly here is the same fact stated
	// where a reader will look for it.
	//
	// # This is NOT the network epoch, and the two must never be compared
	//
	// The dialer's admission policy, the candidate scheduler and the family-health namespace are all
	// scoped to `NetworkManager.networkResetGeneration` (Phase 01's capability ownership epoch). This
	// counter is a different number with a different advance rule: it moves only inside a DRAINING
	// reclaim, so it does not move at all for ReclaimDeadPath, while the network epoch moves on every
	// claim. There is no fixed relationship between the two values, nothing in the tree compares them,
	// and a future check of the form "the setup's generation equals the policy's" must pick ONE of them
	// and derive the other rather than assume they agree.
	generation atomic.Uint64
	// connectionActivity is the monotonic new-business sequence exposed to the memory
	// scheduler (adapter.ConnectionActivityCounter). It is incremented when an inbound
	// stream or packet flow enters this manager, before its dial. It is deliberately NOT
	// bumped by TrackConn/TrackPacketConn: those wrap every dialled socket including
	// internal DNS/URLTest traffic, and an internal probe must not look like a new user
	// session that re-arms the sustained-empty idle latch.
	connectionActivity atomic.Uint64
	// pendingNewFlows counts NewConnection/NewPacketConnection calls that have not
	// finished establishing yet. Count() can be zero while one of these is still
	// dialling; the idle trigger must not call such a process empty.
	pendingNewFlows atomic.Int64
	// sweepAccess guards sweepTimer, sweepBackoff and closed.
	sweepAccess sync.Mutex
	sweepTimer  *time.Timer
	// sweepBackoff counts consecutive sweeps that reclaimed nothing, and doubles the interval each
	// time up to drainSweepMaxInterval. See scheduleDrainSweepLocked.
	sweepBackoff int
	closed       atomic.Bool
	// closeOnce makes Close idempotent; see the comment there for why two callers exist.
	closeOnce sync.Once
	// disposal owns the physical close of every connection that has already left the tracked
	// set. One worker per manager; pending counts objects not yet physically closed, so
	// shutdown waits on a number rather than on a goroutine set. See stageDisposals.
	disposal               disposalState
	disposalBudgetOverride int
	// disposalStageHook, when set (tests only), runs after the tracked objects were removed and
	// before their disposal was registered. It makes the hand-off window deterministic.
	disposalStageHook func()
	// reclaimLog, when set, reports each reclaim pass. Diagnostics only; nil in production.
	reclaimLog func(reason ReclaimReason, closed int, generation uint64)
	// drainIdleGraceOverride and drainSweepIntervalOverride exist so a test can exercise the drain
	// without sleeping for the production windows. Zero means "use the constant".
	drainIdleGraceOverride     time.Duration
	drainSweepIntervalOverride time.Duration
	// dialGovernor bounds concurrent outbound dials in the window after a transition. Inert unless a
	// transition opened it; see dial_governor.go.
	dialGovernor dialGovernor
	// dialSetups gates the setup context of every dial this manager starts, so a transition can
	// cancel a dial that has not produced a connection yet. It is the half of a transition the
	// connection list cannot reach: a blackholed dial is not in the list until it returns. See
	// dial_setup.go for the ownership rule and the Close ordering.
	dialSetups dialSetupGate
	// Transition and drain diagnostics. One atomic add per transition and per reclaim pass,
	// never per byte. See transition_diagnostics.go for what these numbers can and cannot say.
	transitions transitionDiagnostics
	// Session-level handover diagnostics. One atomic add per UDP session, never per
	// packet. See splice_diagnostics.go for why, and for what these numbers can and
	// cannot tell you - in particular, that "accepted" is not "the kernel moved the bytes".
	spliceDiagnostics spliceDiagnostics
	// Stream-level handover diagnostics, with the same discipline: one atomic add per TCP
	// connection that reaches the decision, never per read or per byte. A separate array
	// rather than a shared one so each transport's
	// Attempts == Accepted + sum(Reasons) holds on its own.
	tcpSpliceDiagnostics spliceDiagnostics
	// scheduler arbitrates the upload write path of every managed flow.
	//
	// It lives here rather than on the Router because the connection manager is what creates a
	// flow and what finalises it, so the scheduler's flow lifetime is exactly a connection's.
	// See trafficsched.Scheduler for the ownership reasoning.
	scheduler *trafficsched.Scheduler
	// growth bounds how many flow directions may hold an enlarged copy buffer at
	// once, answers the per-direction threshold the copy engine uses, and provides the
	// growth-boundary seam that decides at the actual moment of growth.
	//
	// It is installed in Start, not here: the pressure source is the process guard
	// (iOS Network Extension, registered by the oomkiller service) and it only exists
	// in the start context. A manager that never started - every unit test built by
	// NewConnectionManager - keeps the nil value, and nil means "the pre-existing
	// per-flow thresholds, no sum", so the wiring cannot change behaviour for a
	// caller that did not start a Box. See common/resourceguard/growth.go.
	growth *resourceguard.GrowthBudget
	// copyActive/copyCompleted count the actual stream and packet copy goroutines. CloseAll can
	// return after sockets are closed while these owners are still unwinding with their copy
	// buffers. Completed increments after the copy engine has returned and its buffers are
	// released; the post-close reclaim timer reads this optional drain observation to wait
	// (bounded) for real completion and to justify at most one follow-up for that operation.
	copyActive    atomic.Int64
	copyCompleted atomic.Uint64
	// copyDiagnostics is the bounded aggregate read by ConnectionMemoryDiagnostics. It is updated
	// only at copy-owner lifecycle and growth-grant boundaries (never per byte or per packet) and
	// is guarded by copyDiagnosticsAccess. copyActive/copyCompleted remain the atomics existing
	// callers read; the two are updated in the same critical sections.
	copyDiagnosticsAccess sync.Mutex
	copyDiagnostics       copyDiagnosticState
	// copyCapacityObservation is the opt-in for the sing buffer-capacity hook. It is false by
	// default; an active Power Report recorder's live sample may enable it, and the recording
	// state listener closes eligibility when recording stops (a late sample cannot reopen it).
	// A process that never records a report pays no per-buffer observer callbacks. The generation
	// buckets below hold only scalar atomics and are keyed by the copy's own network generation.
	copyCapacityObservation atomic.Bool
	copyCapacityAccess      sync.Mutex
	copyCapacityGenerations map[uint64]*copyCapacityGeneration
	// copyOwnersAccess guards the live copy-owner set and each CloseAll's captured batch. A
	// batch is only counts/owner tokens: it does not hold a connection or a buffer. CloseAll
	// captures the active owners at the same detachment point as its tracked connections, so a
	// later reclaim can wait for and follow exactly that batch, not an unrelated completion.
	copyOwnersAccess sync.Mutex
	copyOwners       map[*copyOwner]struct{}
	lastCopyBatch    *copyOwnerBatch
	// copyLaunchHook lets a test park immediately after an owner was registered and before
	// the production goroutine starts, proving that registration is at the launch boundary.
	copyLaunchHook func()
	// halfClose carries the liveness-observation timings for a stream that has half-closed.
	//
	// Zero means "use the constants", and it exists so a test can exercise the observation without
	// waiting for the production windows - the same convention as drainIdleGraceOverride. The
	// mechanism itself, and why it is a keepalive rather than a timeout, is in conn_halfclose.go.
	halfClose halfCloseOptions
	// halfCloseDiag counts what that observation did, so a real-device run proves the mechanism
	// without instrumentation. See conn_halfclose_diagnostics.go.
	halfCloseDiag halfCloseDiagnostics
	// spliceKeepAlive overrides the liveness keepalive given to a handed-over stream; zero means
	// use the constants. See armSplicedLiveness.
	spliceKeepAlive spliceKeepAliveOptions
	// spliceLivenessArmed counts handed-over streams whose liveness keepalive was armed, so a
	// device log can prove the path ran rather than infer it. See armSplicedLiveness.
	spliceLivenessArmed atomic.Uint64
	// observersAccess guards observers, the set of half-closed flows whose probe has not settled
	// yet. It exists so shutdown can settle them instead of reporting them as pending; see
	// settlePendingObservers.
	observersAccess sync.Mutex
	observers       map[*halfClosedObserver]struct{}
}

func NewConnectionManager(logger logger.ContextLogger) *ConnectionManager {
	return &ConnectionManager{
		logger: logger,
		// The production default is a scheduler that is INSTALLED but deliberately inert.
		//
		// The contention experiment in common/trafficsched measured that the models which only
		// change when a write starts - admission ordering and service slots - do not move the
		// receiver-visible p99 at all, because the bytes that delay an interactive message are
		// already inside the sender's acceptance window. Only shaping the managed upload rate
		// helps, and a rate has to come from somewhere.
		//
		// So the gate goes in the path, observes every byte, and admits all of them: shaping is
		// switched on by installing a rate source, not by changing the shape of the data path.
		// See trafficsched.Options.RateSource.
		scheduler: trafficsched.NewScheduler(trafficsched.Options{Mode: trafficsched.ModePaced}),
	}
}

// SetURLTestHistory installs the Box-owned URLTest history. Optional: a manager constructed without
// it (every unit test) keeps the previous behaviour.
func (m *ConnectionManager) SetURLTestHistory(storage *urltest.HistoryStorage) {
	m.urlTestHistory = storage
}

// deleteURLTestHistory clears the chosen leaf's measurement when a connection through a URLTest
// group fails. Upstream 5372a195b3e; without it the group's next selection prefers the node that
// just failed to dial until the periodic test overwrites the entry.
func (m *ConnectionManager) deleteURLTestHistory(chain []adapter.Outbound) {
	if m.urlTestHistory == nil || len(chain) == 0 {
		return
	}
	if !slices.ContainsFunc(chain, func(it adapter.Outbound) bool {
		_, isURLTestGroup := it.(adapter.URLTestGroup)
		return isURLTestGroup
	}) {
		return
	}
	m.urlTestHistory.DeleteURLTestHistory(chain[len(chain)-1].Tag())
}

func (m *ConnectionManager) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage != adapter.StartStateInitialize {
		return nil
	}
	// The relay copy-growth policy: one budget for this process's connections,
	// pressured by the same guard the expensive-creation admission uses (on iOS the
	// oomkiller service installs it in the start context). Without a guard the budget
	// still bounds the sum, at LevelNormal.
	// When that guard is authority-backed, growth reservations use that same BudgetAuthority
	// (tickets); legacy guards keep the pressure-closure GrowthBudget unchanged.
	if m.growth == nil {
		var pressure func() resourceguard.Level
		var authority *resourceguard.BudgetAuthority
		if guard := resourceguard.FromContext(scope.Context()); guard != nil {
			if guardAuthority := guard.BudgetAuthority(); guardAuthority != nil {
				authority = guardAuthority
			} else {
				pressure = guard.Level
			}
		}
		if authority != nil {
			m.growth = resourceguard.NewGrowthBudgetWithAuthority(resourceguard.DefaultGrowthConfig(), authority)
		} else {
			m.growth = resourceguard.NewGrowthBudget(resourceguard.DefaultGrowthConfig(), pressure)
		}
	}
	// The FULL shutdown, not CloseAll: the summaries and the pending-observation settlement live in Close, and a
	// scope close is the only teardown a real tunnel ever performs. Calling CloseAll here closed the flows and then
	// reported nothing about them, which is indistinguishable from a tunnel that carried no traffic at all.
	scope.Add(m.Close)
	return nil
}

func (m *ConnectionManager) Count() int {
	m.access.Lock()
	defer m.access.Unlock()
	return m.connections.Len()
}

// ConnectionActivitySequence returns the number of new inbound stream and packet flows
// this manager has accepted for handling. See adapter.ConnectionActivityCounter.
func (m *ConnectionManager) ConnectionActivitySequence() uint64 {
	return m.connectionActivity.Load()
}

// ConnectionActivityBusy reports whether an inbound flow is being established or a copy
// owner has not returned yet. See adapter.ConnectionActivityCounter.
func (m *ConnectionManager) ConnectionActivityBusy() bool {
	return m.pendingNewFlows.Load() > 0 || m.copyActive.Load() > 0
}

func (m *ConnectionManager) CloseAll() {
	_ = m.CloseAllAndCaptureCopyOwners()
}

// CloseAllAndCaptureCopyOwners is CloseAll returning the exact copy-owner credential captured at
// this traversal's detachment point. A concurrent close can never substitute another batch: the
// caller passes this returned value with its operationID to the reclaim request.
func (m *ConnectionManager) CloseAllAndCaptureCopyOwners() adapter.CopyOwnerBatch {
	// Cancel in-flight dials first. "Close all" has to include a connection that does not exist
	// yet: a blackholed dial is owned by this manager from the moment it starts, and leaving it
	// running would let it install a connection after every socket this manager owned was closed -
	// on a network the caller has already declared gone. The gate re-arms rather than closing, so
	// a later dial (a reconnect on the new path, a control-plane CloseAllConnections that is not a
	// shutdown) is unaffected.
	m.dialSetups.advance()
	// Release the flows first. A flow parked in the shaper is not inside a write, so closing its
	// socket does not wake it, and it can be parked for as long as the period its own last write is
	// worth at the configured rate. See trafficsched.Scheduler.ReleaseAll.
	if m.scheduler != nil {
		m.scheduler.ReleaseAll()
	}
	m.access.Lock()
	var closers []managedConn
	for element := m.connections.Front(); element != nil; {
		nextElement := element.Next()
		closers = append(closers, element.Value)
		m.connections.Remove(element)
		element = nextElement
	}
	// Account the batch while it is still under the same lock that detached it. Once the objects
	// leave the tracked set, a concurrent Close's waitForDisposals must already see them as
	// synchronous closes; taking the account after the unlock leaves a window in which the ledger is
	// all zero and Close can return while this caller has not started closing the sockets yet.
	if len(closers) > 0 {
		m.beginSynchronousCloses(len(closers))
	}
	// This is the detachment point: from here on the closers run outside the list. Capture the
	// copy owners that belong to this close in the same window; the timer follows this exact
	// batch. The credential is only an owner token and counts, never a connection or buffer.
	batch := m.captureCopyBatch(closers)
	m.access.Unlock()
	if len(closers) > 0 {
		for _, closer := range closers {
			common.Close(closer)
		}
		m.endSynchronousCloses(len(closers))
	}
	// The condemned set is owned by this manager but not tracked, so "close all" must take it
	// too. takeCondemnedLocked accounts the batch as synchronous closes, so the final Close
	// cannot return while this caller is still inside one of them.
	m.disposal.mu.Lock()
	m.initDisposalLocked()
	condemned := m.takeCondemnedLocked()
	m.signalRoomLocked()
	m.disposal.mu.Unlock()
	for _, entry := range condemned {
		common.Close(entry.closer)
	}
	m.endSynchronousCloses(len(condemned))
	m.waitForTrackedCloses()
	return batch
}

// SetUploadRate installs the managed upload shaping rate from the configuration.
//
// This is the one place configuration reaches the scheduler. A rate source rather than a number is
// what makes the value live: the scheduler reads it on every refill, so a controller installed here
// later changes the shaping without the connection manager, the gate or any flow being rebuilt.
//
// A zero or negative rate installs no source, which leaves the scheduler inert: it still observes
// every managed byte, and it admits all of them immediately with no queue, no lock and no timer.
// A configuration that does not ask for shaping must not get it.
func (m *ConnectionManager) SetUploadRate(bytesPerSecond int64) {
	if m.scheduler == nil {
		return
	}
	if bytesPerSecond <= 0 {
		m.scheduler.SetRateSource(nil)
		return
	}
	m.scheduler.SetRateSource(trafficsched.NewFixedRate(bytesPerSecond))
}

// UploadRate reports the shaping rate currently in effect, in bytes per second. Zero means the
// scheduler is inert. It is the read side of SetUploadRate, and what the configuration tests assert
// against, so that "the option was accepted" and "the shaper is using it" cannot drift apart.
func (m *ConnectionManager) UploadRate() int64 {
	if m.scheduler == nil {
		return 0
	}
	return m.scheduler.Rate()
}

func (m *ConnectionManager) Close() error {
	// Idempotent, because two things may close a manager: the scope drain that owns teardown, and an explicit
	// teardown path. Running the sequence twice would settle observations that are already settled and print
	// the summaries twice, which would look like two tunnel lifetimes in the log.
	first := false
	m.closeOnce.Do(func() { first = true })
	if !first {
		return nil
	}
	// Order matters: mark closed so a sweep in flight will not reschedule itself, then close the
	// dial setup gate so no in-flight dial can still establish and no later dial can start, then
	// stop the timer, and only then tear the connections down. A timer that fired after this
	// returned would be reclaiming connections on behalf of a manager whose lifecycle has ended.
	m.closed.Store(true)
	// Shutdown and the hand-off use one protocol. A reclaim stages its batch while holding
	// m.access, and CloseAll below takes the same lock, so any batch that left the tracked set
	// before shutdown is in the pending count before the wait below can observe zero. A batch
	// staged after shutdown is counted too; the worker still drains it, and the wait covers it.
	m.disposal.mu.Lock()
	m.initDisposalLocked()
	m.disposal.shutdown = true
	m.disposal.cond.Broadcast()
	m.disposal.mu.Unlock()
	m.dialSetups.close()
	m.stopDrainSweep()
	m.CloseAll()
	// CloseAll has closed everything still tracked and waited for anything already handed off.
	// This second wait is belt and braces for a batch staged while CloseAll was running.
	m.waitForDisposals()
	// Releasing the scheduler here is what unblocks a copy goroutine parked in the gate. Closing
	// the connections above does not: a flow waiting for a permit is not inside a write, so it
	// never observes the closed socket.
	if m.scheduler != nil {
		_ = m.scheduler.Close()
	}
	// Settle the half-close observations that are still waiting on a timer. Called AFTER the
	// connections are closed: at this point the flows ended because the tunnel did, and an
	// observation that has not read its next probe yet has no verdict to report. Leaving them
	// pending would print "pending N" for flows this call just closed.
	m.settlePendingObservers()
	// One line per tunnel lifetime, and only when UDP actually went through the splice
	// decision. This is the only place the diagnostics are reported, deliberately: a
	// per-session or per-packet log would be the very cost the counters exist to measure.
	//
	// Emitting it here means a real-device run needs no instrumentation at all - start the
	// VPN, use the app, stop the VPN, read one line from the log.
	if snapshot := m.SpliceDiagnostics(); snapshot.Attempts > 0 {
		m.logger.Info(snapshot.SpliceSummary())
	}
	if snapshot := m.TCPSpliceDiagnostics(); snapshot.Attempts > 0 {
		m.logger.Info(snapshot.TCPSpliceSummary())
	}
	// One line per tunnel lifetime, and only when the tunnel actually saw a network change. This is
	// the evidence the drain works on a real device: it needs no instrumentation beyond starting and
	// stopping the tunnel across a few network changes.
	//
	// The nil check is not decoration like it would be for the summaries above, whose counters stay
	// zero unless a splice decision was reached: a manager can legitimately be built without a logger
	// (the tests do), and a transition is exactly the event that would then dereference it.
	if m.logger != nil {
		if snapshot := m.TransitionDiagnostics(); snapshot.Transitions > 0 {
			m.logger.Info(snapshot.TransitionSummary())
		}
		// The half-close observation summary, on the same terms: one line, only when the mechanism
		// actually ran, so a phone run reports it without any instrumentation of its own.
		// Counted, not just observed: a tunnel whose every flow was unarmable (skipped > 0, observed 0) used to
		// print nothing at all, which reads exactly like a tunnel that carried no traffic. The skip reasons are
		// what distinguish them, so they have to reach the log.
		if snapshot := m.HalfCloseDiagnostics(); snapshot.Observed > 0 ||
			snapshot.SkippedUnarmable > 0 || snapshot.SkippedUnobservable > 0 {
			m.logger.Info(snapshot.HalfCloseSummary())
		}
	}
	return nil
}

func (m *ConnectionManager) newTrackedConn(conn net.Conn) *trackedConn {
	tracked := &trackedConn{
		Conn:        conn,
		socketOwner: socketOwner{original: conn},
		manager:     m,
	}
	m.initConnState(&tracked.managedConnState, conn)
	return tracked
}

func (m *ConnectionManager) TrackConn(conn net.Conn) net.Conn {
	tracked := m.newTrackedConn(conn)
	m.access.Lock()
	tracked.element = m.connections.PushBack(tracked)
	m.access.Unlock()
	return tracked
}

func (m *ConnectionManager) newTrackedPacketConn(conn net.PacketConn) *trackedPacketConn {
	tracked := &trackedPacketConn{
		NetPacketConn: bufio.NewPacketConn(conn),
		socketOwner:   socketOwner{original: conn},
		manager:       m,
	}
	m.initConnState(&tracked.managedConnState, conn)
	// Datagram flows are class A at a transition: see managedConnState.packet.
	tracked.managedConnState.packet = true
	return tracked
}

func (m *ConnectionManager) TrackPacketConn(conn net.PacketConn) net.PacketConn {
	tracked := m.newTrackedPacketConn(conn)
	m.access.Lock()
	tracked.element = m.connections.PushBack(tracked)
	m.access.Unlock()
	return tracked
}

// initConnState stamps a connection with the path it was dialled on.
//
// It writes into the caller's storage rather than returning a value, because the record holds
// atomics and copying one is a lock copy - which is also why the embedded field is a value: method
// promotion is what makes *trackedConn satisfy managedConn.
//
// The generation is read from the manager rather than passed in, so it cannot be forgotten at a call
// site: every tracked connection is stamped with the transition in effect when it entered the list.
func (m *ConnectionManager) initConnState(state *managedConnState, conn any) {
	state.createdAt = time.Now()
	state.generation = m.generation.Load()
	state.flowID = flowIdentitySequence.Add(1)
	state.carrier = flowCarrierReferenceOf(conn)
	// Optimistic: a fresh connection is observable until a splice handover proves otherwise. The
	// other default would exempt every connection from the drain until something marked it, which is
	// the state this change exists to leave behind.
	state.activityObservable.Store(true)
}

// destinationForError renders the destination a failed connection was for, for the message an operator
// reads.
//
// # Why the port is always included
//
// The candidate-list form used to render as a bare bracketed list with NO port - `[2409:8c54:...::2c]`
// - while the single-address form included it. A refusal logged without its port cannot be matched to
// the `inbound ... connection to <addr>:<port>` line that produced it, and on a machine where one flow
// to a host:port fails while another to the same host succeeds (the WeChat case: port 80 refused over
// IPv6, port 443 fine over the proxy), that is the one field needed to tell them apart.
//
// # Why it lives here rather than being inlined three times
//
// All three arms of NewConnection/NewPacketConnection (stream, connected packet, unconnected packet)
// reported the destination, and the unconnected packet arm did not - which is where the production log
// showed `listen packet connection using  using outbound/direct[direct]`, two blanks and no destination
// at all. One function means the arms cannot drift again, and it makes the format assertable without
// standing up a whole connection.
func destinationForError(metadata adapter.InboundContext) string {
	if len(metadata.DestinationAddresses) == 0 {
		return metadata.Destination.String()
	}
	addresses := strings.Join(common.Map(metadata.DestinationAddresses, netip.Addr.String), ",")
	if metadata.Destination.Port == 0 {
		// A caller that supplied candidates and no port has no port to report; appending ":0" would
		// claim one it never had.
		return "[" + addresses + "]"
	}
	return "[" + addresses + "]:" + strconv.Itoa(int(metadata.Destination.Port))
}

// admissionBackpressure reports whether err is this process's creation policy refusing or delaying
// the work, rather than a dial that ran and failed.
//
// # Why this is narrower than resourceguard.IsLocalRejection
//
// IsLocalRejection is the admission package's wider notion: it also covers a caller cancellation and
// a deadline. Those are "local" in the sense that the far side did not answer, but they are NOT
// evidence that the process refused to start the work - a dial that timed out is exactly the kind of
// path failure the URLTest ledger and the ERROR log exist for, and this fork's logging contract pins
// that a timeout keeps its ERROR line (route/conn_nxdomain_log_test.go).
//
// Only the three gate outcomes mean "the expensive creation never started": queue full, wait
// timeout, and the fast-fail rate window.
func admissionBackpressure(err error) bool {
	return E.IsMulti(err, resourceguard.ErrQueueFull, resourceguard.ErrWaitTimeout, resourceguard.ErrRateLimited)
}

// logDialFailure reports one failed flow setup.
//
// A DNS NXDOMAIN is a normal negative answer: the name does not exist, the resolver did its job,
// and a caller that asked for it gets the same connection failure it always did. Logging it at
// Error once per connection (and once per address family underneath) turns ordinary traffic into
// an ERROR stream and trains the operator to ignore the level. The error itself is unchanged and
// is still handed to onClose and to N.CloseOnHandshakeFailure.
//
// The predicate is the DNS package's typed one, not a string match: it walks the whole error tree
// and requires EVERY leaf to be RcodeError(NXDOMAIN). A mixed A=NXDOMAIN/AAAA=SERVFAIL or
// NXDOMAIN+timeout outcome therefore keeps its Error line, which is the distinction between a
// normal negative answer and a query that actually failed.
//
// Admission backpressure is the same kind of non-event for the log: the gate refused to START this
// process's work, so nothing about the path was learned. Under pressure every flow of the burst would
// otherwise produce an ERROR line, which is exactly when the log is most expensive and least
// informative. See recordSetupFailure for the health ledger half of the same rule.
func (m *ConnectionManager) logDialFailure(ctx context.Context, err error) {
	if dns.IsNXDomain(err) || admissionBackpressure(err) {
		m.logger.DebugContext(ctx, err)
		return
	}
	m.logger.ErrorContext(ctx, err)
}

// recordSetupFailure reports a failed flow setup and updates the URLTest health ledger.
//
// # Why the two halves are decided together
//
// Clearing the selected leaf's measurement on a dial failure is correct when the dial learned
// something about the path. It is wrong when the error is this process's own admission decision:
// resourceguard.ErrQueueFull / ErrWaitTimeout / ErrRateLimited mean the far side was never tried.
// Deleting the measurement then forces the group to treat a healthy member as unmeasured and can
// make it re-select because the process was busy - local backpressure turned into node-health
// evidence.
//
// The exposure is shared by every creation-admission seam (AnyTLS, the QUIC clients, TrustTunnel,
// Mieru, Naive, shared TLS) and round 1 added one more of them for transport.type=quic, so the rule
// lives here, once, rather than in each protocol.
//
// A real dial failure - including a timeout or a caller cancellation - keeps the previous behaviour:
// the measurement is cleared and the error is logged at its usual level.
func (m *ConnectionManager) recordSetupFailure(ctx context.Context, metadata adapter.InboundContext, err error) {
	if !admissionBackpressure(err) {
		m.deleteURLTestHistory(metadata.OutboundChain)
	}
	m.logDialFailure(ctx, err)
}

func (m *ConnectionManager) NewConnection(ctx context.Context, this N.Dialer, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	m.connectionActivity.Add(1)
	m.pendingNewFlows.Add(1)
	defer m.pendingNewFlows.Add(-1)
	ctx = adapter.WithContext(ctx, &metadata)
	var (
		remoteConn net.Conn
		err        error
	)
	// The dial gate. Inert unless a transition opened its window in the last few seconds, and it
	// never delays a flow whose class says a person is waiting on it; see dial_governor.go.
	// The class has to reach the admission seam inside the outbound, which only receives a
	// context. Attached here, once, at the point the flow's class is already resolved.
	ctx = trafficclass.WithClass(ctx, metadata.TrafficClass)
	releaseDial := m.enterDialGate(ctx, metadata.TrafficClass)
	// The setup context, and nothing else, owns the dial.
	//
	// It is the caller's context with one addition: a network transition cancels it for a dial that
	// belongs to the generation the device has left. The scope is deliberately narrow - the two
	// dial calls below, and no further - because the ownership rule is that setup authority ends at
	// establishment. Everything after the dial (the handshake report, the splice, the copy loops)
	// uses the caller's own ctx, so a transition that arrives after the dial returned cannot reach
	// the connection through any context this layer created. See dial_setup.go.
	setupCtx, finishSetup := m.dialSetups.begin(ctx)
	if len(metadata.DestinationAddresses) > 0 || metadata.Destination.IsIP() {
		remoteConn, err = dialer.DialSerialNetwork(setupCtx, this, N.NetworkTCP, metadata.Destination, metadata.DestinationAddresses, metadata.NetworkStrategy, metadata.NetworkType, metadata.FallbackNetworkType, metadata.FallbackDelay)
	} else {
		remoteConn, err = this.DialContext(setupCtx, N.NetworkTCP, metadata.Destination)
	}
	// Establishment, or failure: either way the setup is over. On success this is the ownership
	// transfer - the generation watch is stopped before the setup is released, so a later
	// transition has no handle on the connection that now exists. On failure it releases the
	// context so a long-lived caller context does not accumulate one dead registration per failed
	// dial.
	finishSetup()
	releaseDial()
	if err != nil {
		var dialerString string
		if outbound, isOutbound := this.(adapter.Outbound); isOutbound {
			dialerString = " using outbound/" + outbound.Type() + "[" + outbound.Tag() + "]"
		}
		err = E.Cause(err, "open connection to ", destinationForError(metadata), dialerString)
		N.CloseOnHandshakeFailure(conn, onClose, err)
		m.recordSetupFailure(ctx, metadata, err)
		return
	}
	if metadata.TLSFragment != "" {
		fragmentConn, fragmentErr := tf.NewConn(remoteConn, ctx, metadata.TLSFragment, metadata.TLSFragmentFallbackDelay)
		if fragmentErr != nil {
			fragmentErr = E.Cause(fragmentErr, "tls_fragment setup")
			remoteConn.Close()
			// This connection failed before handshake success; a URLTest attempt that produced
			// this metadata must not keep a stale success history for the same outbound chain.
			// The sibling failure paths below already clear it.
			m.deleteURLTestHistory(metadata.OutboundChain)
			N.CloseOnHandshakeFailure(conn, onClose, fragmentErr)
			m.logger.ErrorContext(ctx, fragmentErr)
			return
		}
		remoteConn = fragmentConn
	}
	err = N.ReportConnHandshakeSuccess(conn, remoteConn)
	if err != nil {
		err = E.Cause(err, "report handshake success")
		remoteConn.Close()
		m.deleteURLTestHistory(metadata.OutboundChain)
		N.CloseOnHandshakeFailure(conn, onClose, err)
		m.logger.ErrorContext(ctx, err)
		return
	}
	if metadata.TLSFragment == "" && metadata.TLSSpoof == "" {
		var spliced bool
		spliced, err = m.spliceConnection(ctx, conn, remoteConn, onClose)
		if err != nil {
			m.deleteURLTestHistory(metadata.OutboundChain)
			N.CloseOnHandshakeFailure(conn, onClose, err)
			remoteConn.Close()
			m.logger.ErrorContext(ctx, err)
			return
		}
		if spliced {
			return
		}
	} else {
		// The handover is deliberately not attempted while the fork has to rewrite the
		// stream, and that is a decision this call site makes rather than a failure inside
		// spliceConnection. It is recorded here so that every connection that reached the
		// decision contributes exactly one outcome, whether or not the attempt was made.
		m.tcpSpliceDiagnostics.recordOutcome(spliceReasonSkippedForTLSRewrite)
	}
	if metadata.TLSSpoof != "" {
		spoofConn, spoofErr := tlsspoof.NewConn(remoteConn, metadata.TLSSpoofMethod, metadata.TLSSpoof)
		if spoofErr != nil {
			spoofErr = E.Cause(spoofErr, "tls_spoof setup")
			remoteConn.Close()
			m.deleteURLTestHistory(metadata.OutboundChain)
			N.CloseOnHandshakeFailure(conn, onClose, spoofErr)
			m.logger.ErrorContext(ctx, spoofErr)
			return
		}
		remoteConn = spoofConn
	}
	serverFirst := sniff.Skip(&metadata)
	var done atomic.Bool
	if m.kickWriteHandshake(ctx, conn, remoteConn, serverFirst, false, &done, onClose) {
		return
	}
	if m.kickWriteHandshake(ctx, remoteConn, conn, serverFirst, true, &done, onClose) {
		return
	}
	// Each copy direction resolves its OWN threshold and growth seam, because the reason
	// to grow early is a property of the WRITER that copy feeds.
	//
	// The upload copy (conn -> remoteConn) ends at the outbound's writer; the download
	// copy (remoteConn -> conn) ends at the inbound's writer. Resolving once and reusing
	// the value for both - which is what an inbound-type check did - applied the inbound
	// writer's tuning to the outbound direction as well.
	//
	// The arguments follow the copy: growthThreshold's `destination` is the end the copy
	// WRITES to. It used to be the other end for both directions, which handed each
	// direction the other one's tuning: the only opted-in writers today are the Native
	// Naive INBOUND connections (protocol/naive), whose padding needs the larger buffer on
	// the copy that writes INTO them - the download direction - and they were instead
	// growing the upload direction, which writes to an ordinary outbound writer. The
	// per-direction seam below made that visible; the argument order is fixed with it.
	//
	// The shared growth budget may only refuse growth, never widen it. It is NOT asked
	// here: the seam is handed to the copy engine and asked at the actual growth
	// boundary, so a direction that never copies enough bytes holds no permit and a
	// direction that does grow holds exactly one until its copy returns. The release is
	// owned by the copy engine's exit path, which is why neither goroutine below has a
	// deferred Release. See resourceguard.GrowthBudget.GrowthBoundary.
	uploadIncreaseBufferAfter, uploadGrowthPlan := m.growthThreshold(metadata.TrafficClass, this, remoteConn, conn)
	downloadIncreaseBufferAfter, downloadGrowthPlan := m.growthThreshold(metadata.TrafficClass, this, conn, remoteConn)
	uploadWriter, uploadFlow := m.uploadStreamGate(conn, remoteConn, metadata.TrafficClass)
	// One teardown for this flow, shared by both copy directions and by the half-close observer.
	//
	// The decision used to be spelled `done.Swap(true)`: the first direction to finish got false and
	// left the connection alone, the second got true and tore it down. That is correct for exactly
	// two participants, and the observer is a third. See conn_halfclose.go.
	teardown := newFlowTeardown(ctx, onClose, conn, remoteConn)
	m.launchConnectionCopy(ctx, conn, remoteConn, false, uploadIncreaseBufferAfter, &done, onClose, uploadWriter, uploadFlow, teardown, uploadGrowthPlan)
	m.launchConnectionCopy(ctx, remoteConn, conn, true, downloadIncreaseBufferAfter, &done, onClose, nil, nil, teardown, downloadGrowthPlan)
}

// growthThreshold resolves the copy-buffer threshold for one direction and returns the
// growth-boundary seam that direction's copy asks only when it actually needs to grow.
//
// The budget never chooses the base threshold: connectionIncreaseBufferAfter already
// answers what the writer needs (1 for a direction whose framing requires the larger
// buffer, bufio.DefaultIncreaseBufferAfter otherwise), and the budget only decides
// whether the direction may grow when the copy engine reaches that point. A nil budget,
// or a manager that never started, therefore keeps the exact pre-existing thresholds and
// returns a nil seam, which means unconditional growth exactly as before.
//
// The second result is a seam, not an acquired permit. It is passed to
// bufio.CopyWithIncreateBufferPermit, which asks it at the actual growth boundary and
// calls the release it returns exactly once when the direction's copy returns. That is
// what separates "configured to try to grow" from "holds an enlarged buffer": a
// direction that never reaches the threshold never touches the budget.
func (m *ConnectionManager) growthThreshold(class trafficclass.Class, dialer N.Dialer, destination net.Conn, source net.Conn) (int64, growthPlan) {
	base := connectionIncreaseBufferAfter(dialer, destination, source)
	return base, growthPlan{class: class, geometry: base == earlyConnectionBufferIncreaseAfter}
}

// growthPlan is what one copy direction hands connectionCopy so IT can build the seam
// from the operands the copy engine actually uses.
//
// The seam cannot be built here: growthThreshold sees the inbound and outbound
// connections, but the copy engine starts from the wrapped writer the router chose
// (scheduler gate, tracker's counting connection) and then strips the counting and
// replaceable layers itself before deciding whether to vectorise. Building the seam
// here therefore answered for a layer the engine never reads or writes, which is how a
// counted direction was charged 1 unit while holding 8 buffers (MD-005). The weight is
// resolved inside connectionCopy, after the wrappers exist and with the same unwrapping
// the engine performs.
// seamFor resolves the plan into the seam the copy engine calls. Tests use it with
// their own operands; connectionCopy calls the same path with the operands the engine
// will actually copy from.
func (p growthPlan) seamFor(budget *resourceguard.GrowthBudget, source io.Reader, destination io.Writer) bufio.IncreaseBufferPermit {
	if p.seam != nil {
		return p.seam
	}
	if budget == nil {
		return nil
	}
	return budget.GrowthBoundaryFor(p.class, p.geometry, func() int {
		return growthBuffersForDirection(source, destination)
	})
}

type growthPlan struct {
	class    trafficclass.Class
	geometry bool
	// seam is an explicit override for tests; production leaves it nil so the budget
	// is asked with the runtime weight.
	seam bufio.IncreaseBufferPermit
}

// uploadStreamGate decides whether this upload flow is scheduled, and returns the writer the copy
// loop must use and the flow that must be released when it ends.
//
// # Why a kernel-splice-eligible flow is left alone
//
// bufio.copyDirect moves bytes between two syscall-capable ends without ever entering the
// userspace copy loop, so a gate there would not delay anything - it would only take the kernel
// fast path away from a flow that had it. The check below is the SAME predicate copyDirect itself
// applies, so a flow is gated only when copyDirect would have declined anyway. Managing only the
// userspace path is the stated scope of the first scheduler round, not a limitation discovered
// later.
//
// # Why the gate goes in front of the destination and not the source
//
// The copy loop's scheduling point is the write: it is the only place a flow decides to hand
// bytes to the outbound. Gating the read would leave the already-resolved writer untouched and
// make ownership of an in-flight buffer the reader's problem instead of the writer's.
func (m *ConnectionManager) uploadStreamGate(source net.Conn, destination net.Conn, class trafficclass.Class) (io.Writer, *trafficsched.Flow) {
	if m.scheduler == nil {
		return nil, nil
	}
	if N.SyscallAvailableForRead(source) && N.SyscallAvailableForWrite(destination) {
		return nil, nil
	}
	return m.gateWriter(destination, class)
}

// gateWriter installs the scheduler gate in front of destination.
//
// The destination's own write counters are extracted FIRST and carried across the gate. A
// non-replaceable gate terminates N.UnwrapCountWriter, so a gate placed outside a counter wrapper
// would make that counter read zero while the data still flowed - an accounting loss that looks
// exactly like a working connection. Counting is unchanged when the destination has no counters,
// which is the common case: upload bytes are counted on the inbound READ side by the traffic
// tracker, not here.
func (m *ConnectionManager) gateWriter(destination io.Writer, class trafficclass.Class) (io.Writer, *trafficsched.Flow) {
	flow := m.scheduler.NewFlow(class)
	upstream, counters := N.UnwrapCountWriter(destination, nil)
	if len(counters) == 0 {
		// Nothing to preserve, so there is no reason to move the gate below whatever the
		// destination is. Wrapping it directly also keeps any behaviour the destination itself
		// has: N.UnwrapCountWriter unwraps through every replaceable wrapper, not only counters,
		// and a wrapper that rewrites a write would be silently skipped if the gate sat under it.
		return trafficsched.NewGate(destination, flow), flow
	}
	return &counterPreservingWriter{gate: trafficsched.NewGate(upstream, flow), counters: counters}, flow
}

// connectionIncreaseBufferAfter reports after how many copied bytes the copy loop that
// feeds DESTINATION may switch to its larger buffer.
//
// # Why the destination writer decides, not the inbound type
//
// The copy loop is bufio.CopyWithIncreateBuffer(destination, source, threshold, ...).
// A bigger buffer only pays off when it matches the destination writer's geometry, so
// the writer is the only correct place to ask. sing's default is
// bufio.DefaultIncreaseBufferAfter (512000), which is right for an ordinary net.Conn.
//
// The previous implementation asked a different question: "is this connection's inbound
// Naive?". For Native Naive that gave the right answer on the download copy, whose
// destination is Naive's padded writer, and the WRONG answer on the upload copy, whose
// destination is an ordinary TCP or SOCKS writer. The upload copy grew early for no
// reason: it had no padding geometry to match, so the larger buffer was pure cost.
//
// Asking the writer fixes both directions at once and removes the protocol name from
// this file. Native Naive's padded writer (naiveConn, naiveH2Conn) implements
// adapter.CopyBufferGrowthTuner and opts in; every other writer - including the SOCKS
// outbound's - falls through to the default unless it opts in itself.
//
// # Precedence
//
// A destination that opts in wins, because it describes the writer in hand. Otherwise
// an outbound that opted in through adapter.ConnectionCopyTuner is honoured, which is
// how a chained SOCKS hop requests early growth without a tag or username being
// hardcoded here. `this` is the dialer actually selected for THIS connection, so a
// group resolves to the member that served it rather than to the group.
// connectionIncreaseBufferAfter reports after how many copied bytes the copy loop that
// feeds DESTINATION may switch to its larger buffer.
//
// # Why the destination writer decides, not the inbound type
//
// The copy loop is bufio.CopyWithIncreateBuffer(destination, source, threshold, ...).
// A bigger buffer only pays off when it matches the destination writer's geometry, so
// the writer is the only correct place to ask. sing's default is
// bufio.DefaultIncreaseBufferAfter (512000), which is right for an ordinary net.Conn.
//
// The previous implementation asked a different question: "is this connection's inbound
// Naive?". For Native Naive that gave the right answer on the download copy, whose
// destination is Naive's padded writer, and the WRONG answer on the upload copy, whose
// destination is an ordinary TCP or SOCKS writer. The upload copy grew early for no
// reason: it had no padding geometry to match, so the larger buffer was pure cost.
//
// Asking the writer fixes both directions at once and removes the protocol name from this
// file. Native Naive's padded writer (naiveConn, naiveH2Conn) implements
// adapter.CopyBufferGrowthTuner and opts in; every other writer - including the SOCKS
// outbound's - falls through to the default unless it opts in itself.
//
// # Precedence
//
// A destination that opts in wins, because it describes the writer in hand. Otherwise an
// outbound that opted in through adapter.ConnectionCopyTuner is honoured, which is how a
// chained SOCKS hop requests early growth without a tag or username being hardcoded here.
// `this` is the dialer actually selected for THIS connection, so a group resolves to the
// member that served it rather than to the group.
func connectionIncreaseBufferAfter(dialer N.Dialer, destination net.Conn, source net.Conn) int64 {
	// UnwrapWriter reaches past counter and other transparent wrappers to the writer
	// that actually performs the writes, which is where the capability lives. This is
	// the same unwrap the duplex half-close path above uses.
	destinationWriter, _ := N.UnwrapCountWriter(destination, nil)
	if tuner, isTuner := N.UnwrapWriter(destinationWriter).(adapter.CopyBufferGrowthTuner); isTuner {
		if tuner.EarlyCopyBufferGrowth() {
			return earlyConnectionBufferIncreaseAfter
		}
	}
	if tuner, isTuner := dialer.(adapter.ConnectionCopyTuner); isTuner {
		if tuner.EarlyConnectionBufferGrowth() {
			return earlyConnectionBufferIncreaseAfter
		}
	}
	return bufio.DefaultIncreaseBufferAfter
}

// earlyConnectionBufferIncreaseAfter is the threshold an opted-in destination or
// outbound requests: upgrade after the FIRST successful transfer instead of after
// bufio.DefaultIncreaseBufferAfter (512000) bytes.
//
// It must be positive: sing's condition is
// `IncreaseBufferAfter > 0 && n >= IncreaseBufferAfter`, so 0 means "never grow", which
// is the opposite of the intent. With 1 the first chunk is still read with the current
// default buffer and every subsequent chunk uses the larger one.
const earlyConnectionBufferIncreaseAfter = 1

func (m *ConnectionManager) NewPacketConnection(ctx context.Context, this N.Dialer, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	m.connectionActivity.Add(1)
	m.pendingNewFlows.Add(1)
	defer m.pendingNewFlows.Add(-1)
	ctx = adapter.WithContext(ctx, &metadata)
	var (
		remotePacketConn   net.PacketConn
		remoteConn         net.Conn
		destinationAddress netip.Addr
		err                error
	)
	if metadata.UDPConnect {
		// The dial gate, as for a stream. Establishing a UDP session is a dial too, and an app
		// opening a burst of them after a transition is the same herd.
		// The class has to reach the admission seam inside the outbound, which only receives a
		// context. Attached here, once, at the point the flow's class is already resolved.
		ctx = trafficclass.WithClass(ctx, metadata.TrafficClass)
		releaseDial := m.enterDialGate(ctx, metadata.TrafficClass)
		// The setup context, for the same reason as in NewConnection: a UDP "connect" to a peer
		// that never answers is a dial the connection list cannot reach until it returns.
		setupCtx, finishSetup := m.dialSetups.begin(ctx)
		// The same shape as the stream arm above, and for the same reason.
		//
		// This used to gate the whole decision on `this.(dialer.ParallelInterfaceDialer)`. The DIRECT
		// outbound does not implement that interface - it implements the richer
		// ParallelNetworkDialer and nothing narrow - so a connected UDP flow from it took the else
		// branches and went to N.DialSerial / DialContext, which accept only a destination and an
		// address list. Nothing failed: DialContext applies the family gate and reaches sniffed-domain
		// recovery. What it silently DROPPED was the rest of the per-connection dial configuration -
		// NetworkStrategy, NetworkType, FallbackNetworkType, FallbackDelay - all of which the stream
		// arm passes unconditionally. The same operator configuration therefore governed TCP traffic
		// and did not govern UDP traffic, which on a multi-homed machine is a UDP egress on an
		// interface the operator excluded.
		//
		// The guard was also redundant: `dialer.DialSerialNetwork` takes an N.Dialer and dispatches
		// itself - ParallelNetworkDialer first, then ParallelInterfaceDialer, then a plain serial loop -
		// so the outer assertion could only ever REMOVE a path. It is the same mistake as the stream
		// path's, in a third place: a capability check written against the narrow interface, discarding
		// the richer one.
		//
		// A DOMAIN destination stays on DialContext: it has no address to schedule and no candidate
		// list, and DialSerialNetwork treats that shape as invalid usage.
		if len(metadata.DestinationAddresses) > 0 || metadata.Destination.IsIP() {
			remoteConn, err = dialer.DialSerialNetwork(setupCtx, this, N.NetworkUDP, metadata.Destination, metadata.DestinationAddresses, metadata.NetworkStrategy, metadata.NetworkType, metadata.FallbackNetworkType, metadata.FallbackDelay)
		} else {
			remoteConn, err = this.DialContext(setupCtx, N.NetworkUDP, metadata.Destination)
		}
		finishSetup()
		releaseDial()
		if err != nil {
			remoteString := destinationForError(metadata)
			var dialerString string
			if outbound, isOutbound := this.(adapter.Outbound); isOutbound {
				dialerString = " using outbound/" + outbound.Type() + "[" + outbound.Tag() + "]"
			}
			err = E.Cause(err, "open packet connection to ", remoteString, dialerString)
			N.CloseOnHandshakeFailure(conn, onClose, err)
			m.recordSetupFailure(ctx, metadata, err)
			return
		}
		remotePacketConn = bufio.NewUnbindPacketConn(remoteConn)
		connRemoteAddr := M.AddrFromNet(remoteConn.RemoteAddr())
		if connRemoteAddr != metadata.Destination.Addr {
			destinationAddress = connRemoteAddr
		}
	} else {
		// The same three properties the connected arm above gets, on the arm that carries ORDINARY
		// proxied UDP.
		//
		// The TUN's NAT connection names a peer, but it does not report IsUDPConnect, so a
		// STUN/mDNS/QUIC burst - the traffic this fork's admission policy was built from - takes
		// THIS branch, not the one above. Without the gate the setup of such a flow was uncancellable
		// by a network transition and outlived the path it was dialled on; without the class the
		// outbound's admission seam saw background work even when a person was waiting, so the
		// interactive reserve was unreachable for UDP; without the dial gate the reconnect herd this
		// manager smooths for streams and connected UDP was unsmoothed here.
		//
		// The class has to reach the admission seam inside the outbound, which only receives a
		// context. See dial_setup.go: setup authority covers the listen and ends at establishment,
		// and releaseDial is called with finishSetup for the same reason as on the stream path.
		ctx = trafficclass.WithClass(ctx, metadata.TrafficClass)
		releaseDial := m.enterDialGate(ctx, metadata.TrafficClass)
		setupCtx, finishSetup := m.dialSetups.begin(ctx)
		if len(metadata.DestinationAddresses) > 0 {
			remotePacketConn, destinationAddress, err = dialer.ListenSerialNetworkPacket(setupCtx, this, metadata.Destination, metadata.DestinationAddresses, metadata.NetworkStrategy, metadata.NetworkType, metadata.FallbackNetworkType, metadata.FallbackDelay)
		} else if packetDialer, withDestination := this.(dialer.PacketDialerWithDestination); withDestination {
			remotePacketConn, destinationAddress, err = packetDialer.ListenPacketWithDestination(setupCtx, metadata.Destination)
		} else {
			remotePacketConn, err = this.ListenPacket(setupCtx, metadata.Destination)
		}
		finishSetup()
		releaseDial()
		if err != nil {
			// The destination is part of this message, not decoration.
			//
			// The connected arm above reports the address it tried; this arm used to report only the
			// outbound, which reads as `listen packet connection using  using outbound/direct[direct]`
			// - two blanks and no way to tell WHICH flow failed. A packet refusal is a property of the
			// destination's family (the local-family gate refuses before the socket exists), so a
			// message without the destination cannot be correlated with the `inbound packet connection
			// to ...` line that caused it, which is exactly what an operator needs to see.
			remoteString := destinationForError(metadata)
			var dialerString string
			if outbound, isOutbound := this.(adapter.Outbound); isOutbound {
				dialerString = " using outbound/" + outbound.Type() + "[" + outbound.Tag() + "]"
			}
			err = E.Cause(err, "listen packet connection to ", remoteString, dialerString)
			N.CloseOnHandshakeFailure(conn, onClose, err)
			m.recordSetupFailure(ctx, metadata, err)
			return
		}
	}
	err = N.ReportPacketConnHandshakeSuccess(conn, remotePacketConn)
	if err != nil {
		err = E.Cause(err, "report handshake success")
		remotePacketConn.Close()
		m.deleteURLTestHistory(metadata.OutboundChain)
		N.CloseOnHandshakeFailure(conn, onClose, err)
		m.logger.ErrorContext(ctx, err)
		return
	}
	udpTimeout := packetTimeout(&metadata)
	var (
		spliceRemote any = remotePacketConn
		spliced      bool
	)
	if remoteConn != nil {
		spliceRemote = remoteConn
	}
	conn, spliced = m.splicePacketConnection(ctx, conn, spliceRemote, &metadata, destinationAddress, udpTimeout, onClose)
	if spliced {
		return
	}
	if destinationAddress.IsValid() {
		var originDestination M.Socksaddr
		if metadata.RouteOriginalDestination.IsValid() {
			originDestination = metadata.RouteOriginalDestination
		} else {
			originDestination = metadata.Destination
		}
		if natConn, loaded := common.Cast[bufio.NATPacketConn](conn); loaded {
			natConn.UpdateDestination(destinationAddress)
		} else {
			destination := M.SocksaddrFrom(destinationAddress, metadata.Destination.Port)
			if metadata.Destination != destination {
				if metadata.UDPDisableDomainUnmapping {
					remotePacketConn = bufio.NewUnidirectionalNATPacketConn(bufio.NewPacketConn(remotePacketConn), destination, originDestination)
				} else {
					remotePacketConn = bufio.NewNATPacketConn(bufio.NewPacketConn(remotePacketConn), destination, originDestination)
				}
			} else if metadata.RouteOriginalDestination.IsValid() && metadata.RouteOriginalDestination != metadata.Destination {
				remotePacketConn = bufio.NewDestinationNATPacketConn(bufio.NewPacketConn(remotePacketConn), metadata.Destination, metadata.RouteOriginalDestination)
			}
		}
	} else if metadata.RouteOriginalDestination.IsValid() && metadata.RouteOriginalDestination != metadata.Destination {
		remotePacketConn = bufio.NewDestinationNATPacketConn(bufio.NewPacketConn(remotePacketConn), metadata.Destination, metadata.RouteOriginalDestination)
	}
	// The flow's idle timeout is enforced HERE, by the copy path that observes every datagram,
	// instead of being delegated to the connection's own timeout facility.
	//
	// # Why not canceler.NewPacketConn
	//
	// It hands the timeout to the connection when the connection implements its PacketConn
	// interface (Timeout/SetTimeout), and returns the connection unchanged when that call
	// succeeds. The TUN stack's UDP NAT connection implements it, but its SetTimeout only
	// re-arms a cache lifetime inside the stack: measured on a real device, a flow whose route
	// carried udp_timeout=2s was still charged to the traffic table 20s later, and only
	// stopping the inbound released it. The accounting - the tracker wrapped around this
	// connection - belongs to the route, so the timer that releases it has to belong to the
	// route as well.
	//
	// # Why the timer is not a connection wrapper
	//
	// The packet copy engine reaches the batch capabilities (CreatePacketBatchWriter /
	// CreatePacketBatchReadWaiter) by unwrapping Upstream() through replaceable wrappers.
	// canceler's own wrapper does not forward them, so delegating to it and then wrapping again
	// would turn every timed flow's copies into one syscall per datagram. A timer fed by the
	// copy counters costs one atomic store per datagram and changes nothing about the data path.
	var idleTimer *flowIdleTimer
	if udpTimeout > 0 {
		idleTimer = newFlowIdleTimer(conn, udpTimeout)
	}
	destination := bufio.NewPacketConn(remotePacketConn)
	uploadDestination := N.PacketWriter(destination)
	if originalSource, providesOriginal := common.Cast[adapter.PacketOriginalDestinationReader](conn); providesOriginal {
		// The per-datagram guard returned an authorised concrete address and remembers the
		// destination the application actually named. Hand both to an attribution-aware writer so
		// the authorised literal is not mistaken for a literal the client itself sent. The wire
		// destination passed to WritePacket stays the authorised address. The reader can sit under
		// tracker/FakeIP wrappers, hence the Upstream-aware Cast rather than a direct assertion.
		uploadDestination = newOriginalDestinationPacketWriter(destination, originalSource.LastReadOriginalDestination)
	}
	var done atomic.Bool
	uploadPacketWriter, uploadPacketFlow := m.uploadPacketGate(uploadDestination, metadata.TrafficClass)
	// The far side of this flow, which is the connection a transition would have to decide about.
	// Nil when the dial did not go through this manager's dialer, in which case there is nothing to
	// record and the copy behaves exactly as before.
	activity := managedConnStateOf(remoteConn)
	m.launchPacketConnectionCopy(ctx, conn, uploadDestination, false, &done, onClose, uploadPacketWriter, uploadPacketFlow, activity, idleTimer)
	m.launchPacketConnectionCopy(ctx, destination, conn, true, &done, onClose, nil, nil, activity, idleTimer)
}

// uploadPacketGate installs the scheduler gate on the UDP upload direction.
//
// There is no packet equivalent of copyDirect to protect: bufio.CopyPacket has no userspace
// bypass, and the syscall batch writer is reached THROUGH the gate because the gate forwards
// CreatePacketBatchWriter. So no flow is excluded here, and the batch shape is preserved rather
// than degraded.
func (m *ConnectionManager) uploadPacketGate(destination N.PacketWriter, class trafficclass.Class) (N.PacketWriter, *trafficsched.Flow) {
	if m.scheduler == nil {
		return nil, nil
	}
	flow := m.scheduler.NewFlow(class)
	upstream, counters := N.UnwrapCountPacketWriter(destination, nil)
	if len(counters) == 0 {
		// See gateWriter: with no counters to carry, wrapping the destination itself is the only
		// choice that cannot skip a destination-side rewrite. bufio's NAT packet conns are
		// exactly that kind of wrapper - they remap the per-packet destination - and they are not
		// replaceable today, which is a property to depend on rather than to assume.
		return trafficsched.NewPacketGate(destination, flow), flow
	}
	return &counterPreservingPacketWriter{gate: trafficsched.NewPacketGate(upstream, flow), counters: counters}, flow
}

// counterPreservingWriter keeps a destination's write counters visible across a non-replaceable
// gate.
//
// It unwraps to the GATE and not to the pre-gate writer, so one unwrap pass still yields
// destination=gate, counters=funcs: the counters are visible, the gate stays in the write path,
// nothing is counted twice, and the recursion terminates because the writer it returns is the
// non-replaceable gate.
type counterPreservingWriter struct {
	gate     io.Writer
	counters []N.CountFunc
}

func (w *counterPreservingWriter) Write(p []byte) (int, error) {
	return w.gate.Write(p)
}

func (w *counterPreservingWriter) UnwrapWriter() (io.Writer, []N.CountFunc) {
	return w.gate, w.counters
}

type counterPreservingPacketWriter struct {
	gate     N.PacketWriter
	counters []N.CountFunc
}

func (w *counterPreservingPacketWriter) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	return w.gate.WritePacket(buffer, destination)
}

func (w *counterPreservingPacketWriter) UnwrapPacketWriter() (N.PacketWriter, []N.CountFunc) {
	return w.gate, w.counters
}

// # Why the wrapper forwards the batch and geometry capabilities
//
// It exists to keep a destination's write counters visible across a non-replaceable gate, and it is
// installed by `uploadPacketGate` whenever the destination carries counters. Until it forwarded these,
// it silently destroyed the UDP fast path while remaining functionally correct - every datagram still
// arrived, so no functional test noticed. Measured through the production shape:
//
//	inner (batch-capable)   headroom=128  mtu=1400  batchCreator=true
//	bare gate               headroom=256  mtu=1400  batchCreator=true
//	with this wrapper       headroom=0    mtu=0     batchCreator=false
//
// Two separate losses, both here rather than in the gate:
//
//  1. `N.CreatePacketBatchWriter` stops at this wrapper, and route enters the copy engine through
//     `bufio.CopyPacketWithCounters` (conn.go, the packet copy loop) which - unlike `bufio.CopyPacket`
//     and `bufio.CopyWithIncreateBuffer` - does NOT unwrap the destination first. So a batch-capable
//     destination was written one datagram per syscall. On the hottest UDP path in the process, for
//     every dialled session of a direct outbound with a power recorder present.
//  2. The geometry was hidden, so callers stopped reserving the headroom the destination needs and the
//     MTU became invisible - which is what makes owned-datagram / zero-copy sends fall back.

// WritePacketBatch applies the counters per buffer, then hands the whole batch to the destination's own
// batch writer. Counting here rather than wrapping the destination is deliberate: the counters must
// stay attached to the GATE's output, so a gate that drops or delays a datagram is not counted as
// having sent it.
func (w *counterPreservingPacketWriter) WritePacketBatch(buffers []*buf.Buffer, destinations []M.Socksaddr) error {
	batchWriter, created := bufio.CreatePacketBatchWriter(w.gate)
	if !created {
		// The destination cannot batch. Fall back to the per-packet path rather than failing: the
		// capability is the destination's to offer, and losing it must not lose the data.
		for index, buffer := range buffers {
			if err := w.gate.WritePacket(buffer, destinations[index]); err != nil {
				return err
			}
			w.countBuffer(buffer)
		}
		return nil
	}
	// The lengths must be read BEFORE the write: a batch writer takes ownership of the buffers and may
	// release them, so reading `Len()` afterwards would count zero and understate the traffic.
	var scratch packetBatchLengths
	lengths := scratch.int64s(len(buffers))
	for index, buffer := range buffers {
		lengths[index] = int64(buffer.Len())
	}
	if err := batchWriter.WritePacketBatch(buffers, destinations); err != nil {
		return err
	}
	for _, length := range lengths {
		if length > 0 {
			for _, counter := range w.counters {
				counter(length)
			}
		}
	}
	return nil
}

func (w *counterPreservingPacketWriter) CreatePacketBatchWriter() (N.PacketBatchWriter, bool) {
	if _, created := bufio.CreatePacketBatchWriter(w.gate); !created {
		return nil, false
	}
	return w, true
}

func (w *counterPreservingPacketWriter) CreateConnectedPacketBatchWriter() (N.ConnectedPacketBatchWriter, bool) {
	if _, created := bufio.CreateConnectedPacketBatchWriter(w.gate); !created {
		return nil, false
	}
	return &counterPreservingConnectedBatchWriter{w}, true
}

func (w *counterPreservingPacketWriter) WriteConnectedPacketBatch(buffers []*buf.Buffer) error {
	batchWriter, created := bufio.CreateConnectedPacketBatchWriter(w.gate)
	if !created {
		return errConnectedBatchUnsupported
	}
	var scratch packetBatchLengths
	lengths := scratch.int64s(len(buffers))
	for index, buffer := range buffers {
		lengths[index] = int64(buffer.Len())
	}
	if err := batchWriter.WriteConnectedPacketBatch(buffers); err != nil {
		return err
	}
	for _, length := range lengths {
		if length > 0 {
			for _, counter := range w.counters {
				counter(length)
			}
		}
	}
	return nil
}

func (w *counterPreservingPacketWriter) countBuffer(buffer *buf.Buffer) {
	length := int64(buffer.Len())
	if length == 0 {
		return
	}
	for _, counter := range w.counters {
		counter(length)
	}
}

// FrontHeadroom and WriterMTU defer to the gate, which already defers to the destination. Forwarding
// them is what keeps the whole-chain geometry intact for callers that size buffers from it.
func (w *counterPreservingPacketWriter) FrontHeadroom() int {
	return N.CalculateFrontHeadroom(w.gate)
}

func (w *counterPreservingPacketWriter) RearHeadroom() int {
	return N.CalculateRearHeadroom(w.gate)
}

func (w *counterPreservingPacketWriter) WriterMTU() int {
	return N.CalculateMTU(context.Background(), w.gate)
}

// counterPreservingConnectedBatchWriter applies the same counters to the connected-batch form. It is a
// distinct type because the two batch interfaces are distinct, and a destination may offer one without
// the other.
type counterPreservingConnectedBatchWriter struct {
	owner *counterPreservingPacketWriter
}

func (w *counterPreservingConnectedBatchWriter) WriteConnectedPacketBatch(buffers []*buf.Buffer) error {
	return w.owner.WriteConnectedPacketBatch(buffers)
}

// errConnectedBatchUnsupported is returned by the connected-batch write when the destination offers no
// connected batch writer. It is unreachable through the supported path - the interface is only handed
// out by `CreateConnectedPacketBatchWriter`, which checks the same condition first - but returning an
// error rather than silently succeeding matters: a caller that ignored the capability check must not be
// told a batch it never sent arrived.
var errConnectedBatchUnsupported = E.New("route: destination offers no connected packet batch writer")

// packetBatchLengths is per-batch scratch for the lengths a counter needs. A stack array keeps the UDP
// fast path allocation-free in the common case; an oversized batch falls back to the heap rather than
// overrunning, which is the same trade the copy engine's own batch scratch makes.
type packetBatchLengths struct {
	stack [bufio.DefaultPacketReadBatchSize]int64
}

func (s *packetBatchLengths) int64s(n int) []int64 {
	if n <= len(s.stack) {
		return s.stack[:n]
	}
	return make([]int64, n)
}

// connectionCopy runs one direction of a proxied stream.
//
// growthBoundary is optional so the call sites that predate it stay valid: it is the
// seam growthThreshold resolved for THIS direction, and it is handed to the copy engine
// unchanged. The engine owns its release: it asks the seam only at the actual growth
// boundary and runs the returned release exactly once when this copy returns. The
// variadic form keeps a nil seam (no budget) and every test call site working without a
// conditional at the data path.
func (m *ConnectionManager) connectionCopy(ctx context.Context, source net.Conn, destination net.Conn, direction bool, increaseBufferAfter int64, done *atomic.Bool, onClose N.CloseHandlerFunc, copyWriter io.Writer, flow *trafficsched.Flow, teardown *flowTeardown, growth ...growthPlan) {
	owner := m.copyStarted()
	defer m.copyFinished(owner)
	m.connectionCopyOwned(owner, ctx, source, destination, direction, increaseBufferAfter, done, onClose, copyWriter, flow, teardown, growth...)
}

// launchConnectionCopy registers the owner BEFORE the production goroutine is started. A CloseAll
// that races between go and the goroutine's first instruction therefore still sees this owner in
// its detached batch; registration cannot be skipped by scheduling.
func (m *ConnectionManager) launchConnectionCopy(ctx context.Context, source net.Conn, destination net.Conn, direction bool, increaseBufferAfter int64, done *atomic.Bool, onClose N.CloseHandlerFunc, copyWriter io.Writer, flow *trafficsched.Flow, teardown *flowTeardown, growth ...growthPlan) {
	owner, attachable := m.copyStartedFor(managedConnStateFrom(source, destination))
	if !attachable {
		m.copyFinished(owner)
		// CloseAll detached this tracked connection between the two direction launches. This
		// direction was refused, but the one teardown must still run: it closes both sockets and
		// calls onClose exactly once. The already-running direction converges through the same
		// flowTeardown.once when it returns.
		teardown.close(nil)
		return
	}
	if hook := m.copyLaunchHook; hook != nil {
		hook()
	}
	go func() {
		defer m.copyFinished(owner)
		m.connectionCopyOwned(owner, ctx, source, destination, direction, increaseBufferAfter, done, onClose, copyWriter, flow, teardown, growth...)
	}()
}

func (m *ConnectionManager) connectionCopyOwned(owner *copyOwner, ctx context.Context, source net.Conn, destination net.Conn, direction bool, increaseBufferAfter int64, done *atomic.Bool, onClose N.CloseHandlerFunc, copyWriter io.Writer, flow *trafficsched.Flow, teardown *flowTeardown, growth ...growthPlan) {
	if flow != nil {
		// Releasing the flow is what lets a close unblock this goroutine, and what removes it from
		// the scheduler's queues so a torn-down connection cannot hold a lane.
		defer flow.Close()
	}
	if copyWriter == nil {
		copyWriter = destination
	}
	var (
		permit     bufio.IncreaseBufferPermit
		flowGrowth *flowGrowthObservation
	)
	if len(growth) > 0 {
		plan := growth[0]
		switch {
		case plan.seam != nil:
			permit = plan.seam
		case m.growth != nil:
			// Resolved here, with the operands this copy is about to start from: the
			// engine strips counting/replaceable wrappers and then decides whether to
			// vectorise, so the weight must be asked of the same layer it will use.
			weight := func() int { return growthBuffersForDirection(source, copyWriter) }
			if state := managedConnStateFrom(source, destination); state != nil {
				// Same seam and the same weight-resolution point; the wrapper only
				// attributes the granted units to this flow for candidate estimation.
				permit, flowGrowth = m.observeFlowGrowth(owner, state, m.growth, plan, weight)
			} else {
				permit = m.growth.GrowthBoundaryFor(plan.class, plan.geometry, func() int {
					return growthBuffersForDirection(source, copyWriter)
				})
			}
		}
	}
	if flowGrowth != nil {
		defer flowGrowth.finish()
	}
	var bufferObserver *buf.BufferObserver
	if m.copyCapacityObservation.Load() {
		if capacity := m.copyCapacityForOwner(owner); capacity != nil {
			bufferObserver = capacity.observer
		}
	}
	_, err := bufio.CopyWithIncreateBufferPermitObserved(copyWriter, source, increaseBufferAfter, bufio.DefaultBatchSize, permit, bufferObserver)
	if err != nil {
		common.Close(source, destination)
	} else {
		destinationWriter, _ := N.UnwrapCountWriter(destination, nil)
		duplexDst, isDuplex := N.UnwrapWriter(destinationWriter).(N.WriteCloser)
		if isDuplex {
			err = duplexDst.CloseWrite()
			if err != nil {
				common.Close(source, destination)
			}
		} else {
			destination.Close()
		}
	}
	if done.Swap(true) {
		// The second direction to finish owns the teardown. onClose and both closes are one step,
		// once, whichever participant got here first - the two copy directions and the half-close
		// observer all reach this through the same object.
		teardown.close(err)
	} else if !direction && err == nil {
		// The FIRST direction to finish, cleanly, in the upload arm: the peer has said it is done
		// sending and this side will never read it again. Keep watching that peer so a socket that
		// disappears afterwards is noticed instead of held forever. See conn_halfclose.go.
		m.observeHalfClosed(source, teardown)
	}
	if !direction {
		if err == nil {
			m.logger.DebugContext(ctx, "connection upload finished")
		} else if !E.IsClosedOrCanceled(err) {
			m.logger.ErrorContext(ctx, "connection upload closed: ", err)
		} else {
			m.logger.TraceContext(ctx, "connection upload closed")
		}
	} else {
		if err == nil {
			m.logger.DebugContext(ctx, "connection download finished")
		} else if !E.IsClosedOrCanceled(err) {
			m.logger.ErrorContext(ctx, "connection download closed: ", err)
		} else {
			m.logger.TraceContext(ctx, "connection download closed")
		}
	}
}

func (m *ConnectionManager) kickWriteHandshake(ctx context.Context, source net.Conn, destination net.Conn, serverFirst bool, direction bool, done *atomic.Bool, onClose N.CloseHandlerFunc) bool {
	if !N.NeedHandshakeForWrite(destination) {
		return false
	}
	var (
		err          error
		wrotePayload bool
	)
	if serverFirst {
		_ = destination.SetWriteDeadline(time.Now().Add(C.ReadPayloadTimeout))
		_, err = destination.Write(nil)
		_ = destination.SetWriteDeadline(time.Time{})
	} else {
		var cachedBuffer *buf.Buffer
		sourceReader, readCounters := N.UnwrapCountReader(source, nil)
		destinationWriter, writeCounters := N.UnwrapCountWriter(destination, nil)
		if cachedReader, ok := sourceReader.(N.CachedReader); ok {
			cachedBuffer = cachedReader.ReadCached()
		}
		if cachedBuffer != nil {
			wrotePayload = true
			dataLen := cachedBuffer.Len()
			err = deliverCachedBuffer(destinationWriter, cachedBuffer)
			if err == nil {
				for _, counter := range readCounters {
					counter(int64(dataLen))
				}
				for _, counter := range writeCounters {
					counter(int64(dataLen))
				}
			}
		} else {
			_ = destination.SetWriteDeadline(time.Now().Add(C.ReadPayloadTimeout))
			_, err = destinationWriter.Write(nil)
			_ = destination.SetWriteDeadline(time.Time{})
		}
	}
	if err == nil {
		return false
	}
	if !wrotePayload && (E.IsMulti(err, os.ErrInvalid, context.DeadlineExceeded, io.EOF) || E.IsTimeout(err)) {
		return false
	}
	if !done.Swap(true) {
		if onClose != nil {
			onClose(err)
		}
	}
	common.Close(source, destination)
	if !direction {
		m.logger.ErrorContext(ctx, "connection upload handshake: ", err)
	} else {
		m.logger.ErrorContext(ctx, "connection download handshake: ", err)
	}
	return true
}

// writeCachedBuffer delivers a sniffed/cached first payload to the destination.
//
// It reports whether the destination TOOK OWNERSHIP of the buffer.
//
// # Why this is not just destination.Write(buffer.Bytes())
//
// A cached buffer is a pooled *buf.Buffer that already carries the geometry a framing writer needs:
// front headroom, rear headroom and a bounded length. The plain Write([]byte) path throws that away
// -- the writer receives a bare slice and, if it frames in place, has to build a new buffer and
// copy the payload into it. For Naive that is one full payload copy on the FIRST bytes of every
// connection, which is the most expensive place to spend it.
//
// # Why it is a capability test rather than a protocol test
//
// The check is on the destination WRITER, never on a protocol tag or an inbound type, and the
// requirements are the writer's own advertised geometry:
//
//	it must accept buffers (N.ExtendedWriter)
//	the payload must fit its WriterMTU
//	the buffer must already have its FrontHeadroom and RearHeadroom
//
// Any writer meeting those can be handed the buffer directly, whatever protocol it speaks, and any
// writer that does not simply keeps the old path. A Naive special case here would be a second place
// to update the next time a protocol grows the same shape.
//
// # Ownership
//
// Ownership transfers to the writer the moment WriteBuffer is ENTERED, and the error result does
// not change that. The bool therefore reports only whether the buffer was handed to WriteBuffer at
// all, so the caller knows not to release it.
//
// # Why the error return must NOT return false, and what it used to do
//
// An earlier revision returned `err, false` when WriteBuffer failed, on the reasoning that a failed
// write had not consumed the buffer. That is wrong, and it was a double release on the wire.
//
// Every N.ExtendedWriter implementation in sing releases the buffer itself, unconditionally:
//
//	ExtendedWriterWrapper.WriteBuffer:  defer buffer.Release(); return common.Error(w.Write(...))
//	ChunkWriter.WriteBuffer:            defer buffer.Release() on the oversized branch
//	naiveConn.WriteBuffer:              defer buffer.Release()
//	naiveH2Conn.WriteBuffer:            defer buffer.Release()
//
// The release is a defer, so it runs on BOTH the nil and the non-nil return. There is no
// implementation in which a failed WriteBuffer leaves the buffer with the caller, so "the writer
// rejected it, take it back" describes a contract that does not exist.
//
// Returning false made the caller Release a buffer the writer had already released. That is not a
// benign double free: buf.Buffer.Release() zeroes the struct and returns the backing array to the
// pool, so the second Release is a no-op on an already-cleared struct while the ARRAY has already
// been handed to whoever allocates next. The corruption therefore shows up later, in unrelated
// traffic, rather than at this call -- which is exactly why it survived.
//
// Note that the failure paths ABOVE this point (no ExtendedWriter, MTU, headroom) are a different
// case and return false correctly: they never enter WriteBuffer, so they never transfer ownership.
func writeCachedBuffer(destinationWriter io.Writer, cachedBuffer *buf.Buffer) (error, bool) {
	writer := N.UnwrapWriter(destinationWriter)
	extendedWriter, isExtended := writer.(N.ExtendedWriter)
	if !isExtended {
		_, err := destinationWriter.Write(cachedBuffer.Bytes())
		return err, false
	}
	// The buffer must already have the geometry the writer wants. Nothing is resized or relocated
	// to force a fit: moving the payload to gain headroom would be the very copy this avoids, so a
	// buffer that does not fit keeps the plain path.
	//
	// A writer that advertises no MTU or headroom is treated as having none to satisfy, which makes
	// the requirement vacuous and the direct hand-off correct -- the same interpretation sing's own
	// CalculateMTU applies to a plain net.Conn.
	if withMTU, hasMTU := writer.(N.WriterWithMTU); hasMTU {
		if cachedBuffer.Len() > withMTU.WriterMTU() {
			_, err := destinationWriter.Write(cachedBuffer.Bytes())
			return err, false
		}
	}
	if withFrontHeadroom, hasFront := writer.(N.FrontHeadroom); hasFront {
		if cachedBuffer.Start() < withFrontHeadroom.FrontHeadroom() {
			_, err := destinationWriter.Write(cachedBuffer.Bytes())
			return err, false
		}
	}
	if withRearHeadroom, hasRear := writer.(N.RearHeadroom); hasRear {
		if cachedBuffer.FreeLen() < withRearHeadroom.RearHeadroom() {
			_, err := destinationWriter.Write(cachedBuffer.Bytes())
			return err, false
		}
	}
	// From here the buffer is the writer's, whatever WriteBuffer returns. See the Ownership section
	// above: every implementation releases it with a defer, so the error result must NOT be used to
	// decide whether ownership moved.
	return extendedWriter.WriteBuffer(cachedBuffer), true
}

// deliverCachedBuffer writes the cached first payload and settles its ownership.
//
// # Why this is its own function
//
// The ownership rule has two halves: the helper decides WHETHER the writer took the buffer, and the
// caller decides whether to release based on that answer. The second half is the one that is easy
// to get wrong, and it is the one that cannot be checked by observing the buffer: once a writer has
// released it, buf.Buffer.Release() is a silent no-op on the zeroed struct, so an extra caller
// release leaves no trace on the buffer or the pool. A test can only see it by driving the real
// decision, which is why the decision lives here with a name rather than inline in the copy loop.
//
// The rule: release ONLY when the writer never entered WriteBuffer. A writer that entered it owns
// the buffer whatever it returned.
func deliverCachedBuffer(destinationWriter io.Writer, cachedBuffer *buf.Buffer) error {
	err, handedOver := writeCachedBuffer(destinationWriter, cachedBuffer)
	if !handedOver {
		cachedBuffer.Release()
	}
	return err
}

// flowIdleTimer closes a flow's packet connection once no datagram has crossed it for the flow's
// own udp_timeout.
//
// # What it is for
//
// A UDP flow has no close signal: when the application stops, the connection stays open until a
// timeout releases it, and until then it is charged to the traffic table. The timeout is a route
// decision (a rule's udp_timeout, or the protocol default from C.ProtocolTimeouts), so the timer
// that applies it is owned here rather than by the transport underneath - see the comment at the
// construction site in NewPacketConnection for what delegating it measured.
//
// # Why it is not an inactivity goroutine
//
// A datagram only stores a timestamp (one atomic store per datagram, and nothing at all on an idle
// flow); the timer itself is a runtime timer armed with time.AfterFunc, which costs no goroutine
// while it waits. check re-arms itself for the remainder when a datagram arrived after the timer
// was armed, so a fire that races a busy flow cannot close it.
type flowIdleTimer struct {
	conn       N.PacketConn
	timeout    time.Duration
	lastActive atomic.Int64
	timer      *time.Timer
}

func newFlowIdleTimer(conn N.PacketConn, timeout time.Duration) *flowIdleTimer {
	timer := &flowIdleTimer{conn: conn, timeout: timeout}
	timer.lastActive.Store(time.Now().UnixNano())
	timer.timer = time.AfterFunc(timeout, timer.check)
	return timer
}

// check is the timer callback: close the connection only when it really is idle, and otherwise
// wait out the remainder of the timeout.
func (t *flowIdleTimer) check() {
	idle := time.Since(time.Unix(0, t.lastActive.Load()))
	if idle < t.timeout {
		t.timer.Reset(t.timeout - idle)
		return
	}
	_ = t.conn.Close()
}

// count is an N.CountFunc: the packet copy engine calls it once per datagram that reached the far
// side, in either direction, so upload and download both count as activity.
func (t *flowIdleTimer) count(int64) {
	t.lastActive.Store(time.Now().UnixNano())
}

// stop disarms the timer when the flow ends for a reason other than the timeout, so a finished
// flow cannot close a connection that has already been replaced.
func (t *flowIdleTimer) stop() {
	t.timer.Stop()
}

func (m *ConnectionManager) packetConnectionCopy(ctx context.Context, source N.PacketReader, destination N.PacketWriter, direction bool, done *atomic.Bool, onClose N.CloseHandlerFunc, copyWriter N.PacketWriter, flow *trafficsched.Flow, activity *managedConnState, idleTimer *flowIdleTimer) {
	owner := m.copyStarted()
	defer m.copyFinished(owner)
	m.packetConnectionCopyOwned(owner, ctx, source, destination, direction, done, onClose, copyWriter, flow, activity, idleTimer)
}

func (m *ConnectionManager) launchPacketConnectionCopy(ctx context.Context, source N.PacketReader, destination N.PacketWriter, direction bool, done *atomic.Bool, onClose N.CloseHandlerFunc, copyWriter N.PacketWriter, flow *trafficsched.Flow, activity *managedConnState, idleTimer *flowIdleTimer) {
	owner, attachable := m.copyStartedFor(managedConnStateFrom(source, destination))
	if !attachable {
		m.copyFinished(owner)
		// Same rejection path as a stream copy: a refused direction still completes the one
		// existing teardown contract and calls onClose exactly once.
		if !done.Swap(true) {
			if idleTimer != nil {
				idleTimer.stop()
			}
			if onClose != nil {
				onClose(nil)
			}
		}
		common.Close(source, destination)
		return
	}
	if hook := m.copyLaunchHook; hook != nil {
		hook()
	}
	go func() {
		defer m.copyFinished(owner)
		m.packetConnectionCopyOwned(owner, ctx, source, destination, direction, done, onClose, copyWriter, flow, activity, idleTimer)
	}()
}

func (m *ConnectionManager) packetConnectionCopyOwned(owner *copyOwner, ctx context.Context, source N.PacketReader, destination N.PacketWriter, direction bool, done *atomic.Bool, onClose N.CloseHandlerFunc, copyWriter N.PacketWriter, flow *trafficsched.Flow, activity *managedConnState, idleTimer *flowIdleTimer) {
	if flow != nil {
		defer flow.Close()
	}
	if copyWriter == nil {
		copyWriter = destination
	}
	// Packet activity is observed HERE, through the copy engine's own counter arguments, and not by
	// wrapping the connection.
	//
	// A wrapper would have to live in the chain the engine walks, and that chain is hostile to it in
	// both directions: the write-side unwrap peels Upstream()/WriterReplaceable() BEFORE it looks for
	// a counter, so a counter attached to trackedPacketConn is stripped and never seen, while a
	// counter attached on top of it hides the SyscallConn() the UDP splice path needs. Counting at
	// the call site has neither problem - the connection graph is untouched, so batch, splice and
	// offload keep every capability they had, and what is measured is the bytes this loop moved.
	//
	// # Only the RECEIVING direction counts
	//
	// A successful write to a UDP socket proves nothing about the path: the kernel accepts the
	// datagram, returns success, and drops it when the route is gone. Counting uploads therefore kept
	// a black-holed flow "active" for as long as the application kept sending, and the drain - which
	// only reclaims what it can prove idle - never reclaimed it. A datagram READ FROM THE PEER is the
	// one observation that still says the path works, so only the download loop carries the counter.
	//
	// The write counters are deliberately left empty even on the download loop: the same transfer
	// already fired the read counter, and a second observation of one datagram would only add work.
	//
	// # Why the counter is direction-gated here and not on the connection
	//
	// managedConnState is shared by streams and packets, and a stream's write IS evidence: a TCP send
	// buffer fills when the peer stops acknowledging, so a dead path stops producing successful
	// writes on its own. UDP has no such backpressure, which is why the distinction belongs to the
	// packet arm.
	var readCounters, writeCounters []N.CountFunc
	if activity != nil && direction {
		readCounters = []N.CountFunc{activity.countBytes}
	}
	if idleTimer != nil {
		// Both directions are activity for the flow's OWN idle timeout: the drain policy above
		// needs proof that the path still works, while "has this flow been silent" only needs
		// evidence that a datagram crossed it. A client that keeps sending into a black hole is
		// not idle, and its udp_timeout must not expire under it.
		readCounters = append(readCounters, idleTimer.count)
		writeCounters = append(writeCounters, idleTimer.count)
	}
	_, err := bufio.CopyPacketWithCounters(copyWriter, source, source, readCounters, writeCounters)
	if !direction {
		if err == nil {
			m.logger.DebugContext(ctx, "packet upload finished")
		} else if E.IsClosedOrCanceled(err) {
			m.logger.TraceContext(ctx, "packet upload closed")
		} else {
			m.logger.DebugContext(ctx, "packet upload closed: ", err)
		}
	} else {
		if err == nil {
			m.logger.DebugContext(ctx, "packet download finished")
		} else if E.IsClosedOrCanceled(err) {
			m.logger.TraceContext(ctx, "packet download closed")
		} else {
			m.logger.DebugContext(ctx, "packet download closed: ", err)
		}
	}
	if !done.Swap(true) {
		if idleTimer != nil {
			idleTimer.stop()
		}
		if onClose != nil {
			onClose(err)
		}
	}
	common.Close(source, destination)
}

type copyOwner struct {
	batches []*copyOwnerBatch
	// captured is set by the one CloseAll that first detaches this owner. Already-detached
	// owners are never recaptured by later empty closes; their batch record stays bounded.
	captured bool
	state    *managedConnState
	// estimateBytes is this copy direction's current estimated read-buffer footprint. It is
	// guarded by state.copyAccess when state is non-nil (the growth seam, capture and finish all
	// take that lock), so a detach cannot move a half-updated estimate between the two ledgers.
	// A plain read buffer and a granted grown direction are distinct shapes; see
	// estimateFlowCopyBytes for the same accounting the per-flow view uses.
	estimateBytes     int64
	baseEstimateBytes int64
	// detached is set when the tracked state stopped exposing this owner but the copy goroutine
	// is still running. captured is a stronger statement (a CloseAll returned this owner in its
	// credential); an ordinary Close detaches without capturing, and that owner must remain
	// visible to the diagnostic snapshot too.
	detached bool
	// copyCapacity is this direction's generation bucket when the optional buffer-capacity
	// observer is enabled. It holds only scalar atomics and is released after the copy returns
	// and every observed buffer's final Release has succeeded.
	copyCapacity *copyCapacityGeneration
}

type copyOwnerBatch struct {
	total     int
	remaining atomic.Int32
}

func (b *copyOwnerBatch) Total() int     { return b.total }
func (b *copyOwnerBatch) Remaining() int { return int(b.remaining.Load()) }

func (m *ConnectionManager) copyStarted() *copyOwner {
	return m.newCopyOwner(nil)
}

// newCopyOwner registers one real copy owner in the manager ledger. state is nil for the legacy
// un-attached copy entry points; those owners are counted separately rather than silently folded
// into the attached estimate.
func (m *ConnectionManager) newCopyOwner(state *managedConnState) *copyOwner {
	m.copyOwnersAccess.Lock()
	if m.copyOwners == nil {
		m.copyOwners = make(map[*copyOwner]struct{})
	}
	owner := &copyOwner{state: state}
	baseEstimate := int64(buf.BufferSize)
	if state != nil && state.packet {
		baseEstimate = int64(buf.UDPBufferSize)
	}
	owner.baseEstimateBytes = baseEstimate
	owner.estimateBytes = baseEstimate
	m.copyOwners[owner] = struct{}{}
	m.copyOwnersAccess.Unlock()
	m.copyActive.Add(1)
	m.copyDiagnosticsAccess.Lock()
	diagnostics := &m.copyDiagnostics
	diagnostics.active++
	diagnostics.started++
	if state != nil {
		diagnostics.attached++
		diagnostics.attachedEstimate += baseEstimate
	} else {
		diagnostics.unattributed++
		diagnostics.unattributedEstimate += baseEstimate
	}
	diagnostics.recordPeaksLocked()
	m.copyDiagnosticsAccess.Unlock()
	return owner
}

func (m *ConnectionManager) copyFinished(owner *copyOwner) {
	state := owner.state
	// estimateBytes/detached are guarded by state.copyAccess for attached owners (growth
	// updates and Close/CloseAll detach write them there). Do not sample them before taking
	// that lock: the previous pre-lock reads raced with markCopyOwnerDetachedLocked even though
	// the values were read again below. Unattached legacy owners have no state lock, but no
	// detach or growth path mutates them after publication, so read them directly.
	var estimate int64
	var detached bool
	if state != nil {
		// The same lock that capture uses while it appends owner.batches and adds the owner's
		// unit protects this decrement. A copy finishing while capture is still walking later
		// connections therefore cannot lose its decrement to a final whole-count store.
		state.copyAccess.Lock()
		estimate = owner.estimateBytes
		detached = owner.detached
	} else {
		estimate = owner.estimateBytes
		detached = owner.detached
	}
	m.copyOwnersAccess.Lock()
	for _, batch := range owner.batches {
		batch.remaining.Add(-1)
	}
	owner.batches = nil
	delete(m.copyOwners, owner)
	m.copyOwnersAccess.Unlock()
	if state != nil {
		for index, candidate := range state.copyOwners {
			if candidate == owner {
				state.copyOwners = append(state.copyOwners[:index], state.copyOwners[index+1:]...)
				break
			}
		}
		state.copyAccess.Unlock()
	}
	m.copyCompleted.Add(1)
	m.copyActive.Add(-1)
	m.copyDiagnosticsAccess.Lock()
	diagnostics := &m.copyDiagnostics
	diagnostics.active--
	diagnostics.completed++
	switch {
	case state == nil:
		diagnostics.unattributed--
		diagnostics.unattributedEstimate -= estimate
	case detached:
		diagnostics.detached--
		diagnostics.detachedEstimate -= estimate
	default:
		diagnostics.attached--
		diagnostics.attachedEstimate -= estimate
	}
	m.copyDiagnosticsAccess.Unlock()
	m.copyCapacityFinished(owner)
}

// copyStartedFor attaches owner to the actual tracked connection state before the copy goroutine
// is launched. If that connection was already detached, no copy is launched and false is returned.
func (m *ConnectionManager) copyStartedFor(state *managedConnState) (*copyOwner, bool) {
	if state == nil {
		return m.copyStarted(), true
	}
	// The state is the attachment boundary: newCopyOwner publishes the direction as attached
	// with its real shape (packet or stream), and the same state lock capture/detach use decides
	// whether it may be listed. A refused direction leaves through copyFinished, which subtracts
	// its attached estimate; it is never guessed into a flow.
	owner := m.newCopyOwner(state)
	state.copyAccess.Lock()
	if state.detached {
		state.copyAccess.Unlock()
		return owner, false
	}
	state.copyOwners = append(state.copyOwners, owner)
	state.copyAccess.Unlock()
	return owner, true
}

// managedConnStateFrom finds the tracked connection record through either endpoint of a copy.
func managedConnStateFrom(values ...any) *managedConnState {
	for _, value := range values {
		if state := managedConnStateOf(value); state != nil {
			return state
		}
	}
	return nil
}

// captureCopyBatch is called while CloseAll is at the point where its tracked connections have
// been detached. It records the owners that are active then. Owners that began or ended outside
// that instant cannot affect this credential, and the credential retains no connection/buffer.
func (m *ConnectionManager) captureCopyBatch(closers []managedConn) adapter.CopyOwnerBatch {
	batch := m.captureCopyOwners(closers)
	m.copyOwnersAccess.Lock()
	m.lastCopyBatch = batch
	m.copyOwnersAccess.Unlock()
	return batch
}

// captureCopyOwners is the detachment half of captureCopyBatch. A single-flow retirement uses it
// without publishing its batch as CloseAll's "last" credential: that observer belongs to CloseAll
// only, and a later CloseAll must never mistake a per-flow credential for its own.
func (m *ConnectionManager) captureCopyOwners(closers []managedConn) *copyOwnerBatch {
	batch := &copyOwnerBatch{}
	for _, closer := range closers {
		state := closer.reclaimState()
		if state == nil {
			continue
		}
		state.copyAccess.Lock()
		state.detached = true
		m.captureCopyOwnersLocked(state, batch)
		state.copyAccess.Unlock()
	}
	return batch
}

// captureCopyOwnersLocked moves the state's still-attached copy owners into batch. Caller holds
// state.copyAccess, the same lock copyStartedFor and copyFinished use for this attachment.
func (m *ConnectionManager) captureCopyOwnersLocked(state *managedConnState, batch *copyOwnerBatch) {
	for _, owner := range state.copyOwners {
		if !owner.detached {
			// A CloseAll/RetireFlow detach must leave the owner visible as detached while its copy
			// goroutine is still running, exactly like an ordinary Close does.
			m.markCopyOwnerDetachedLocked(owner)
		}
		if owner.captured {
			continue
		}
		owner.captured = true
		// Account the owner before exposing the batch association and never overwrite the
		// shared remaining counter with a whole-count Store: a concurrent copyFinished may
		// already have decremented this same batch while capture is walking later connections.
		batch.total++
		batch.remaining.Add(1)
		owner.batches = append(owner.batches, batch)
	}
	state.copyOwners = nil
}

// LastCloseAllCopyBatch implements adapter.CopyOwnerBatchObserver.
func (m *ConnectionManager) LastCloseAllCopyBatch() adapter.CopyOwnerBatch {
	m.copyOwnersAccess.Lock()
	defer m.copyOwnersAccess.Unlock()
	if m.lastCopyBatch == nil {
		return nil
	}
	return m.lastCopyBatch
}

// CopyDrainStats implements adapter.CopyDrainObserver. CompletedCopies is incremented only after
// a real copy goroutine has returned and unloaded the copy engine and its buffers. It is kept for
// diagnostics; the post-close scheduler uses the per-CloseAll CopyOwnerBatch above.
func (m *ConnectionManager) CopyDrainStats() adapter.CopyDrainStats {
	return adapter.CopyDrainStats{ActiveCopies: int(m.copyActive.Load()), CompletedCopies: m.copyCompleted.Load()}
}

type socketOwner struct {
	access   sync.Mutex
	original io.Closer
	owner    io.Closer
	closed   bool
}

func (o *socketOwner) Attach(closer io.Closer) (io.Closer, bool) {
	o.access.Lock()
	defer o.access.Unlock()
	if o.closed || o.owner != nil {
		return nil, false
	}
	o.owner = closer
	return o.original, true
}

func (o *socketOwner) detach() bool {
	o.access.Lock()
	defer o.access.Unlock()
	o.owner = nil
	return o.closed
}

func (o *socketOwner) close() bool {
	o.access.Lock()
	o.closed = true
	owner := o.owner
	o.access.Unlock()
	if owner == nil {
		return false
	}
	owner.Close()
	return true
}

type trackedConn struct {
	net.Conn
	socketOwner
	// Embedded, not named: promotion is what makes *trackedConn satisfy managedConn, so the
	// lifecycle record has to be part of the value rather than a field hanging off it.
	managedConnState
	manager *ConnectionManager
	element *list.Element[managedConn]
}

// Read and Write exist to observe activity, and are the only reason these two methods are declared:
// everything else is the embedded connection.
//
// A transfer that succeeds is what proves the path still works, so this is exactly the signal the
// drain policy needs, and it is recorded where the bytes already pass rather than by polling a
// socket. The missed case is a spliced connection, whose bytes move between descriptors in the
// kernel and never arrive here; that is why managedConnState treats "never observed" as protected
// rather than idle.
func (c *trackedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.touch()
	}
	return n, err
}

func (c *trackedConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		c.touch()
	}
	return n, err
}

func (c *trackedConn) SyscallConn() (syscall.RawConn, error) {
	syscallConn, isSyscallConn := c.Conn.(syscall.Conn)
	if !isSyscallConn {
		return nil, os.ErrInvalid
	}
	return syscallConn.SyscallConn()
}

func (c *trackedConn) Detach() {
	if c.socketOwner.detach() {
		c.Conn.Close()
	}
}

func (c *trackedConn) Close() error {
	c.managedConnState.detachCopyOwners(c.manager)
	c.manager.access.Lock()
	c.manager.connections.Remove(c.element)
	c.manager.access.Unlock()
	if c.socketOwner.close() {
		return nil
	}
	return c.Conn.Close()
}

func (c *trackedConn) Upstream() any {
	return c.Conn
}

func (c *trackedConn) ReaderReplaceable() bool {
	return true
}

func (c *trackedConn) WriterReplaceable() bool {
	return true
}

type trackedPacketConn struct {
	N.NetPacketConn
	socketOwner
	managedConnState
	manager *ConnectionManager
	element *list.Element[managedConn]
}

func (c *trackedPacketConn) SyscallConn() (syscall.RawConn, error) {
	syscallConn, isSyscallConn := c.NetPacketConn.(syscall.Conn)
	if !isSyscallConn {
		return nil, os.ErrInvalid
	}
	return syscallConn.SyscallConn()
}

func (c *trackedPacketConn) Detach() {
	if c.socketOwner.detach() {
		c.NetPacketConn.Close()
	}
}

func (c *trackedPacketConn) Close() error {
	c.managedConnState.detachCopyOwners(c.manager)
	c.manager.access.Lock()
	c.manager.connections.Remove(c.element)
	c.manager.access.Unlock()
	if c.socketOwner.close() {
		return nil
	}
	return c.NetPacketConn.Close()
}

func (c *trackedPacketConn) Upstream() any {
	return c.NetPacketConn
}

func (c *trackedPacketConn) ReaderReplaceable() bool {
	return true
}

func (c *trackedPacketConn) WriterReplaceable() bool {
	return true
}

var (
	_ tun.SpliceSocket = (*trackedConn)(nil)
	_ tun.SpliceSocket = (*trackedPacketConn)(nil)
)
