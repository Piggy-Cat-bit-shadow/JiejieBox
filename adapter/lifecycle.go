package adapter

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/sing-box/common/taskmonitor"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
)

type SimpleLifecycle interface {
	Start() error
	Close() error
}

type StartStage uint8

const (
	StartStateInitialize StartStage = iota
	StartStateStart
	StartStatePostStart
	StartStateStarted
)

var ListStartStages = []StartStage{
	StartStateInitialize,
	StartStateStart,
	StartStatePostStart,
	StartStateStarted,
}

func (s StartStage) String() string {
	switch s {
	case StartStateInitialize:
		return "initialize"
	case StartStateStart:
		return "start"
	case StartStatePostStart:
		return "post-start"
	case StartStateStarted:
		return "finish-start"
	default:
		panic("unknown stage")
	}
}

type Lifecycle interface {
	Start(stage StartStage, scope *Scope) error
}

type LifecycleService interface {
	Name() string
	Lifecycle
}

// scopeState is the Scope's lifecycle state. It exists because Start, Add and Close are called from
// different goroutines and the product relies on the outcome of every interleaving:
//
//   - A component's Start runs OUTSIDE the Scope's lock, so Close can take the cleanup queue and
//     finish while that Start is still running. Anything the component registers afterwards would be
//     appended to a queue nobody walks again, so Add has to know the queue is gone.
//   - Close is exported and, as box.go notes, an embedder may call it from any goroutine while Start
//     is still running - which the daemon deliberately allows. A second Close must therefore join the
//     first instead of reporting SUCCESS for a teardown that has not finished.
type scopeState uint8

const (
	// scopeOpen accepts new cleanups and new starts.
	scopeOpen scopeState = iota
	// scopeClosing has taken the cleanup queue and is running it. New cleanups are released
	// immediately and new starts are refused.
	scopeClosing
	// scopeClosed has finished. closeErr is final.
	scopeClosed
)

type Scope struct {
	ctx    context.Context
	cancel context.CancelFunc
	logger log.ContextLogger

	access   sync.Mutex
	state    scopeState
	cleanups []scopeCleanup
	// closeDone is closed when the drain the first Close started has finished. A later Close waits
	// on it rather than returning before the result is known. It is a channel, not a goroutine: no
	// goroutine is created to wait and none can be abandoned.
	closeDone chan struct{}
	closeErr  error
	children  map[Lifecycle]*Scope
	// closeDiag is the in-progress drain's bounded diagnostic record, or nil when no drain is running.
	// It is created by the close that owns the drain and cleared before this Close returns; every read
	// and write is under access.
	closeDiag *closeDiagnostics
}

// scopeCleanup is one entry in the close queue: the action plus the name the bounded diagnostic
// reports it by. Component cleanups are registered by Scope.Start with the component's name; a bare
// Add is reported as "cleanup", which is honest about what the Scope knows.
type scopeCleanup struct {
	run  func() error
	name string
}

// closeWatchdogTimeout is how long a close drain may run before the bounded diagnostic reports what it
// is stuck on. It mirrors constant.StopTimeout (the same five-second scale the per-component close
// monitor uses) and is a variable only so the tests can shrink it.
var closeWatchdogTimeout = C.StopTimeout

// closeDiagnosticsStackBudget bounds the stack dump the watchdog takes. The dump is all-goroutine,
// which is the only way to see where a cleanup is blocked, and the buffer is what keeps it bounded:
// runtime.Stack truncates to the buffer rather than growing to the process's real stack mass. It is a
// few kilobytes, not the tens of megabytes a full dump can produce in a Network Extension under
// memory pressure - the case the diagnostic exists for is exactly the case that cannot afford one.
const closeDiagnosticsStackBudget = 4 * 1024

// closeCleanupSlowThreshold is when one cleanup's own duration is worth a debug line. It is below the
// watchdog's timeout so a slow-but-finite close still records which stage was slow.
const closeCleanupSlowThreshold = time.Second

// closeDiagnostics is the bounded record of one drain in progress.
//
// # What it records, and what it is not
//
// It records the drain's total and completed cleanup count, the name of the cleanup currently
// running, and when the drain started. That is enough for the watchdog to name the owner/stage and
// say how much is still pending. It is a DIAGNOSTIC, not a lifecycle state: it cannot cancel, skip or
// reorder a cleanup, and nothing reads it to decide anything. The Scope's state machine remains the
// only authority.
type closeDiagnostics struct {
	started   time.Time
	total     int
	completed int
	current   string
	timer     *time.Timer
	// reported makes the watchdog one-shot: a drain that never finishes must not produce a warning
	// per timeout interval.
	reported bool
}

func NewScope(ctx context.Context, logger log.ContextLogger) *Scope {
	ctx, cancel := context.WithCancel(ctx)
	return &Scope{
		ctx:    ctx,
		cancel: cancel,
		logger: logger,
	}
}

func (s *Scope) Context() context.Context {
	return s.ctx
}

// Add hands a cleanup to the Scope.
//
// While the Scope is open the cleanup is queued and runs when Close drains the queue in reverse
// registration order.
//
// Once the Scope has begun closing the queue has been taken and nothing will walk it again, so the
// cleanup runs HERE, on the caller's goroutine, before Add returns. Dropping it would leak the
// resource it owns permanently and without a diagnostic - and the case is reachable rather than
// theoretical: box.go allows Close to run while Start is still in flight, and every dynamic
// sub-scope in this tree (the DNS resolvers of openvpn/openconnect/tailscale, the systemd-resolved
// and DHCP server scopes) starts transports into a scope that another goroutine may be replacing.
//
// The cleanup is never run while the lock is held: it is an external Close and may take locks of its
// own, which is a reentrancy the original code was careful to avoid as well.
func (s *Scope) Add(cleanup func() error) {
	s.add("cleanup", cleanup)
}

// AddNamed is Add with a name for the bounded close diagnostic, so a drain that is stuck reports the
// owner it is stuck on instead of the generic "cleanup". The name has no lifecycle meaning: ordering
// is still registration order, reversed on close, and the error and cancellation rules are Add's.
func (s *Scope) AddNamed(name string, cleanup func() error) {
	s.add(name, cleanup)
}

// childScope returns the nested Scope that owns one component started through Start, creating it and
// its reverse-order close cleanup on first use.
//
// The map is allocated here rather than in NewScope: a Scope that starts no component - a dynamic
// sub-scope that only carries cleanups, which is the common shape outside the Box root - never pays
// for it. MEASURED in adapter/lifecycle_group_floor_test.go; the empty map is a pointer field, but
// make(map[Lifecycle]*Scope) is one hmap allocation that no compiler folds away.
func (s *Scope) childScope(name string, component Lifecycle) (*Scope, error) {
	s.access.Lock()
	defer s.access.Unlock()
	err := s.ctx.Err()
	if err != nil {
		return nil, err
	}
	child, loaded := s.children[component]
	if !loaded {
		if s.children == nil {
			s.children = make(map[Lifecycle]*Scope)
		}
		child = NewScope(s.ctx, s.logger)
		s.children[component] = child
		s.cleanups = append(s.cleanups, scopeCleanup{name: "close " + name, run: func() error {
			return closeComponentScope(s.logger, name, child)
		}})
	}
	return child, nil
}

// closeComponentScope closes one component's Scope the way the ownership tree has always closed it:
// with the elapsed trace, the per-component close monitor and the "close <name>" error context.
//
// It exists so the two owners of a component scope share ONE implementation: Scope.Start, whose
// per-component Scope is a nested child reached from the parent's cleanup queue, and LifecycleGroup,
// which owns the component's Scope directly and therefore has no parent-side cleanup to carry this.
// Extracting it is what makes collapsing the nested layer possible without dropping the diagnostics.
func closeComponentScope(logger log.ContextLogger, name string, scope *Scope) error {
	done := LogElapsed(logger, "close ", name)
	monitor := taskmonitor.New(logger, C.StopTimeout)
	monitor.Start("close ", name)
	closeErr := scope.Close()
	monitor.Finish()
	done()
	if closeErr != nil {
		return E.Cause(closeErr, "close ", name)
	}
	return nil
}

// add is Add with a name for the bounded close diagnostic. The public Add has no name because the
// Scope cannot invent one; the component path below does know the component.
func (s *Scope) add(name string, cleanup func() error) {
	s.access.Lock()
	if s.state == scopeOpen {
		s.cleanups = append(s.cleanups, scopeCleanup{run: cleanup, name: name})
		s.access.Unlock()
		return
	}
	s.access.Unlock()
	err := cleanup()
	if err != nil && s.logger != nil {
		s.logger.Error("cleanup registered after close: ", err)
	}
}

func (s *Scope) Start(name string, component Lifecycle, stage StartStage) error {
	child, err := s.childScope(name, component)
	if err != nil {
		return err
	}
	return child.startOwned(name, component, stage)
}

// startOwned runs one Start stage of a component against a Scope that is ALREADY that component's own
// Scope, without creating a nested child for it.
//
// It is the piece Scope.Start and LifecycleGroup.Start share. The component sees its own Scope, the
// monitor/elapsed trace and the "<stage> <name>" error context are identical, and the post-start
// cancellation check is the same rule on the same context: a component whose Scope was cancelled
// while it started must not report success.
//
// What it does NOT do is create a Scope. That is deliberate - a public Start that called this and also
// built a child would nest one more scope per stage, which is the opposite of the convergence - so the
// caller decides which Scope the component owns:
//
//   - Scope.Start builds a nested child and gives that to the component, which keeps the child's
//     Close reachable only through the parent's cleanup queue (the reverse-order tree shape).
//   - LifecycleGroup.Start hands the component the Scope the GROUP owns for it, because the group
//     already has an independent per-component Scope with its own close entry point (Remove).
func (s *Scope) startOwned(name string, component Lifecycle, stage StartStage) error {
	if ctxErr := s.ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	done := LogElapsed(s.logger, stage, " ", name)
	monitor := taskmonitor.New(s.logger, C.StartTimeout)
	monitor.Start(stage, " ", name)
	err := component.Start(stage, s)
	monitor.Finish()
	done()
	if err != nil {
		return E.Cause(err, stage, " ", name)
	}
	// The component must not report success for a Scope that was cancelled while it was starting.
	//
	// Close does not wait for an in-flight Start, because nothing bounds how long a component's
	// Start may take. Whatever that component registered has already been released - Add on a
	// closing Scope runs the cleanup immediately - so a nil return here would tell the caller a live
	// component exists when none does, and the caller would go on to use it.
	if ctxErr := s.ctx.Err(); ctxErr != nil {
		return E.Cause(ctxErr, stage, " ", name)
	}
	return nil
}

// Close releases everything the Scope owns and marks it closed.
//
// It is safe to call concurrently and repeatedly. The first caller cancels the context, takes the
// cleanup queue and runs it in reverse registration order; every later caller waits for that drain
// and returns its result. That is what makes two concurrent Closes agree: a closer that returned
// early would report SUCCESS for a teardown that had not happened and might still fail, leaving the
// caller unable to tell a clean close from a broken one.
//
// # The completion boundary
//
// Close waits for the drain, and for nothing else. When it returns, every cleanup that was in the
// queue has run and closeErr is final. It does NOT wait for a Start that is already running and has
// not reached Add yet, because nothing bounds how long a component's Start may take and waiting for
// one would make Close unbounded. The return of Close therefore must NOT be read as "every in-flight
// Start has terminated":
//
//   - a component still inside Start when Close returns carries on running, and can acquire - and
//     then release - resources after Close returned;
//   - the cleanup such a component registers afterwards runs synchronously inside Add, on that
//     caller's goroutine. That is what stops those resources from leaking permanently, but it
//     happens AFTER Close returned, so it is not part of the teardown Close reported;
//   - if that late cleanup returns an error, Add logs it and does nothing else. The error is not
//     folded into the closeErr that was already returned, and closeErr is final, so a later Close
//     does not pick it up either. Only the log records it.
//
// A panic inside a cleanup is recovered PER cleanup, not at the top of the drain. It is logged with
// the cleanup's position and name, converted into the same "panic during close: ..." error Box.Close
// used to report, aggregated with every other cleanup's error, and the drain CONTINUES: one broken
// cleanup must not leave the remaining resources - the Box's catalog store among them - unreleased.
// Recovering here rather than letting the panic reach Box.Close is what keeps the post-scope close
// work reachable; the outward "panic during close" wording is unchanged. The scope still reaches
// scopeClosed and closeErr is final, so a repeated Close reports the same aggregate instead of
// parking.
//
// A Start that was in flight is told the Scope is gone through its own context and must report
// failure rather than success; see Scope.Start.
//
// The wait is bounded by the drain itself and creates no goroutine, so there is nothing to abandon if
// a cleanup blocks. Close is NOT reentrant from a cleanup running on the SAME Scope: such a call
// would be waiting for the drain it is itself inside. Closing a nested Scope from a parent's cleanup
// is the supported direction and is what every dynamic sub-scope in this tree does.
// expectedCloseOutcomes is the explicit accept list for Scope.Close. These are the outcomes that
// mean "the thing being closed was already closed, or the work was told to stop", and only these:
// the library predicates that used to stand in for this list (E.IsClosed, E.IsCanceled) also match
// EPIPE, ECONNRESET, ENOTCONN and context.DeadlineExceeded, and those are teardown failures a caller
// must be able to act on.
var expectedCloseOutcomes = []error{
	io.EOF,
	net.ErrClosed,
	os.ErrClosed,
	io.ErrClosedPipe,
	http.ErrServerClosed,
	context.Canceled,
}

func isExpectedCloseOutcome(err error) bool {
	for _, outcome := range expectedCloseOutcomes {
		if errors.Is(err, outcome) {
			return true
		}
	}
	return false
}

func (s *Scope) Close() error {
	s.access.Lock()
	switch s.state {
	case scopeClosed:
		err := s.closeErr
		s.access.Unlock()
		return err
	case scopeClosing:
		done := s.closeDone
		s.access.Unlock()
		<-done
		s.access.Lock()
		err := s.closeErr
		s.access.Unlock()
		return err
	}
	s.state = scopeClosing
	s.cancel()
	cleanups := s.cleanups
	s.cleanups = nil
	s.children = nil
	s.closeDone = make(chan struct{})
	done := s.closeDone
	s.startCloseDiagnosticsLocked(len(cleanups))
	s.access.Unlock()
	// The drain must publish its completion even if something outside the per-cleanup recovery
	// panics.
	//
	// `close(done)` used to be a plain statement at the end of this function, and a cleanup that
	// panicked skipped it: the scope stayed in `scopeClosing` forever, so the FIRST Close unwound
	// through the panic while every LATER Close parked on `<-done` with nothing left to close it.
	// Cleanup panics are now recovered one at a time by runCleanup, so the ordinary path cannot reach
	// here panicking; this defer stays as the backstop for a panic from the aggregation or reporting
	// around the drain, and still guarantees that a waiter is released.
	//
	// Deferred here, before the drain, so it covers a panic from any cleanup and from the reporting
	// around them. It is registered BEFORE stopCloseDiagnostics, so LIFO runs close(done) LAST: the
	// watchdog is disarmed first and a waiter woken on done therefore cannot race a still-armed
	// watchdog. (The C-6 commit message originally stated the reverse order; the defer order is the
	// behaviour and is what the test exercises.)
	defer close(done)
	// The watchdog is a diagnostic, never a second lifecycle: it cannot skip, cancel or reorder a
	// cleanup, and the drain below is the same code it was before. The stop is deferred so a cleanup
	// that panics cannot leave a timer behind, which is the leak this project refuses in any timer.
	defer s.stopCloseDiagnostics()
	// Expand each cleanup's result before judging it.
	//
	// A single cleanup can return an aggregate. Judging that aggregate as a unit would discard a
	// real failure merely because a closed or cancelled error travelled with it, which is the one
	// way a filter this narrow is able to hide a fault.
	var (
		cleanupErrors []error
		err           error
	)
	for position, cleanup := range slices.Backward(cleanups) {
		s.setCloseStage(cleanup.name)
		started := time.Now()
		cleanupErr := s.runCleanup(cleanup, len(cleanups)-position, len(cleanups))
		s.finishCloseStage(cleanup.name, time.Since(started))
		cleanupErrors = append(cleanupErrors, E.Expand(cleanupErr)...)
	}
	for _, cleanupErr := range cleanupErrors {
		if cleanupErr == nil {
			continue
		}
		// Scope.Close is a DECLARED close context. A resource that is already gone, or a context
		// that was cancelled, reports the expected outcome of closing rather than a failure of it.
		//
		// The accept list is EXPLICIT and narrower than the library predicates it replaces. The
		// previous test was `E.IsClosed(cleanupErr) || E.IsCanceled(cleanupErr)`, and both are
		// coarse classes, not close outcomes: sing's IsClosed also matches EPIPE, ECONNRESET and
		// ENOTCONN, and IsCanceled also matches context.DeadlineExceeded. A cleanup that failed to
		// flush or hand over its state commonly reports one of those, so the old test silently
		// dropped real teardown failures - a deadline that expired during close is the close
		// failing, not the caller cancelling. Only these six outcomes are expected here; everything
		// else reaches the caller.
		if isExpectedCloseOutcome(cleanupErr) {
			// Removing an error from the RESULT is a decision about what the caller can act on, not
			// a reason to lose the observation: the record of what the close saw is what makes a
			// double release or an unexpected cancellation visible at all.
			if s.logger != nil {
				s.logger.Debug("cleanup observed during close: ", cleanupErr)
			}
			continue
		}
		err = E.Errors(err, cleanupErr)
	}
	s.access.Lock()
	s.closeErr = err
	s.state = scopeClosed
	s.access.Unlock()
	return err
}

// runCleanup runs one cleanup behind its own recovery boundary.
//
// The drain must not be aborted by one cleanup: a panic here used to unwind through the remaining
// queue, skip the state/closeErr publication, and leave the resources of every later cleanup held
// forever (the Box's catalog store is the concrete case). Recovering per cleanup keeps the ordering
// rule - reverse registration order, each exactly once - while making one broken owner a reported
// error rather than an unclosed process.
//
// The panic is logged with the drain position and the registered name, then converted into the same
// "panic during close: ..." text Box.Close has always reported, so the outward contract does not
// become silent. It is returned as an ordinary error and aggregated with the other cleanups by the
// caller, which keeps the existing E.Errors semantics.
func (s *Scope) runCleanup(cleanup scopeCleanup, position, total int) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if s.logger != nil {
				s.logger.Error("cleanup ", position, "/", total, " (", cleanup.name, ") panicked during close: ", recovered)
			}
			err = E.New("panic during close: ", recovered)
		}
	}()
	return cleanup.run()
}

// startCloseDiagnosticsLocked arms the bounded slow-close report for a drain of total cleanups.
// Caller must hold s.access. A drain with nothing to run, or a Scope with no logger, needs no timer.
func (s *Scope) startCloseDiagnosticsLocked(total int) {
	if total == 0 || s.logger == nil {
		return
	}
	diagnostics := &closeDiagnostics{
		started: time.Now(),
		total:   total,
		current: "starting",
	}
	s.closeDiag = diagnostics
	diagnostics.timer = time.AfterFunc(closeWatchdogTimeout, s.reportSlowClose)
}

// setCloseStage records which cleanup the drain is running so the watchdog can name the owner/stage
// it is blocked on. It never holds the lock across the cleanup.
func (s *Scope) setCloseStage(name string) {
	s.access.Lock()
	if diagnostics := s.closeDiag; diagnostics != nil {
		diagnostics.current = name
	}
	s.access.Unlock()
}

// finishCloseStage records one completed cleanup. A cleanup that took longer than the slow threshold
// gets its own debug line even when the whole drain finished inside the watchdog window, which is
// what makes a slow-but-finite stage visible without a timeout.
func (s *Scope) finishCloseStage(name string, elapsed time.Duration) {
	s.access.Lock()
	if diagnostics := s.closeDiag; diagnostics != nil {
		diagnostics.completed++
		diagnostics.current = ""
	}
	s.access.Unlock()
	if elapsed >= closeCleanupSlowThreshold && s.logger != nil {
		s.logger.Debug("close ", name, " took ", elapsed.Round(time.Millisecond))
	}
}

// reportSlowClose is the watchdog: it describes a drain that is still running after
// closeWatchdogTimeout, then never speaks again for that drain.
//
// # Why a warning and not an action
//
// A cleanup that blocks blocks the drain by construction - Scope.Close runs the queue synchronously
// and nothing bounds how long one cleanup may take. Abandoning the goroutine, cancelling the cleanup
// or forcing the drain forward would all report a teardown that did not happen, which is the one
// outcome the completion boundary forbids. The report is therefore the whole product: who, what
// stage, how much is done and pending, and a bounded stack to show where it is stuck.
//
// The stack is all-goroutine because the blocked cleanup is not this goroutine - runtime.Stack from
// here can only see its own. The buffer bounds it; runtime.Stack truncates into the provided slice
// rather than growing to the process's real stack mass.
func (s *Scope) reportSlowClose() {
	s.access.Lock()
	diagnostics := s.closeDiag
	if diagnostics == nil || s.state != scopeClosing || diagnostics.reported {
		s.access.Unlock()
		return
	}
	diagnostics.reported = true
	completed := diagnostics.completed
	total := diagnostics.total
	current := diagnostics.current
	elapsed := time.Since(diagnostics.started)
	s.access.Unlock()

	s.logger.Warn("close is still running after ", elapsed.Round(time.Millisecond),
		": ", completed, "/", total, " cleanups completed, ", total-completed, " pending, current: ", current)
	buffer := make([]byte, closeDiagnosticsStackBudget)
	written := runtime.Stack(buffer, true)
	s.logger.Warn("close stack, bounded to ", closeDiagnosticsStackBudget, " bytes:\n", string(buffer[:written]))
}

// stopCloseDiagnostics disarms the watchdog and clears the record. It is deferred from Close so a
// cleanup that panics cannot leave the timer behind; a callback that already started finds a nil
// record and stays silent.
func (s *Scope) stopCloseDiagnostics() {
	s.access.Lock()
	diagnostics := s.closeDiag
	s.closeDiag = nil
	s.access.Unlock()
	if diagnostics != nil && diagnostics.timer != nil {
		diagnostics.timer.Stop()
	}
}

func LogElapsed(logger log.ContextLogger, description ...any) func() {
	prefix := F.ToString(description...)
	startTime := time.Now()
	timer := time.AfterFunc(time.Second, func() {
		logger.Trace(prefix, "...")
	})
	return func() {
		if timer.Stop() {
			return
		}
		logger.Trace(prefix, " completed (", F.Seconds(time.Since(startTime).Seconds()), "s)")
	}
}
