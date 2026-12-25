package rule

import (
	"context"
	"errors"
	"maps"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/sagernet/fswatch"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing-box/common/resourceguard"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

type RuleSetUpdater struct {
	ctx      context.Context
	cancel   context.CancelFunc
	logger   logger.Logger
	ruleSets []*RemoteRuleSet
	// localRuleSets are the file-backed local rule-sets whose files this updater watches. They are
	// folded into one fswatch watcher (upstream 581e45ebc): a per-set watcher costs a platform handle
	// and a goroutine each, and the reload decision is identical for all of them.
	//
	// The list is emptied by startWatcher - the watch map owns them from then on, keyed by path, and
	// keeping a second reference would only invite a later start to filter them twice.
	localRuleSets []*LocalRuleSet
	// watcher is the single watcher for every local rule-set above, or nil when none of them is
	// referenced at start time (there is then nothing to keep fresh) or when watching failed.
	watcher *fswatch.Watcher
	// powerGovernor is the fork's sleep authority, or nil when none was installed. RemoteRuleSet has
	// carried an unused pauseManager field since before this - the intent to defer these refreshes was
	// there and the wiring never was.
	powerGovernor *power.Governor
	// done is closed when loopUpdate returns. Close cancels the context and then waits for it, so a
	// refresh that is already running finishes before Close returns. Without the wait, a refresh can
	// still be publishing its artifact while the caller removes the directory it writes into - the
	// shape that failed a macOS run as "TempDir RemoveAll cleanup: directory not empty".
	done chan struct{}
	// gate makes the start/close pair well defined. Router registers Close at StartStateStart but only
	// calls Start at StartStatePostStart, so a rollback between the two closes an updater whose loop
	// never ran: waiting for done there would block forever, because only Start's goroutine closes it.
	// closed also makes start-after-close a no-op instead of a goroutine nobody will join.
	gate    sync.Mutex
	closed  bool
	started bool
}

// ruleSetUpdaterStartWatcherHook is a test seam at the exact window where Start has published
// started=true but has not installed the shared watcher yet. Production leaves it nil.
var ruleSetUpdaterStartWatcherHook func()

// NewRuleSetUpdater builds the updater for the rule-sets a router owns.
//
// The logger is the optional LAST parameter rather than upstream's second one, so every existing
// two-argument caller (the w8measure fixtures and the lifecycle tests) keeps working unchanged. It
// is the logger the shared file watcher needs - fswatch's own diagnostics and the errors of creating
// or starting it; a caller that does not supply one gets a NOP logger and watching still works.
func NewRuleSetUpdater(ctx context.Context, ruleSets []adapter.RuleSet, optionalLogger ...logger.Logger) *RuleSetUpdater {
	var (
		remoteRuleSets []*RemoteRuleSet
		localRuleSets  []*LocalRuleSet
	)
	for _, ruleSet := range ruleSets {
		switch typedRuleSet := ruleSet.(type) {
		case *RemoteRuleSet:
			remoteRuleSets = append(remoteRuleSets, typedRuleSet)
		case *LocalRuleSet:
			if typedRuleSet.path != "" {
				localRuleSets = append(localRuleSets, typedRuleSet)
			}
		}
	}
	if len(remoteRuleSets) == 0 && len(localRuleSets) == 0 {
		return nil
	}
	var updaterLogger logger.Logger = logger.NOP()
	if len(optionalLogger) > 0 && optionalLogger[0] != nil {
		updaterLogger = optionalLogger[0]
	}
	ctx, cancel := context.WithCancel(ctx)
	return &RuleSetUpdater{
		ctx:           ctx,
		cancel:        cancel,
		logger:        updaterLogger,
		ruleSets:      remoteRuleSets,
		localRuleSets: localRuleSets,
		powerGovernor: service.FromContext[*power.Governor](ctx),
		done:          make(chan struct{}),
	}
}

// Start opens the shared watcher and starts the refresh loop.
//
// The watcher is opened first and synchronously: a rollback that follows a Start is entitled to a
// watcher in place to close, and a local rule-set whose file changes immediately after startup must
// not be missed.
func (u *RuleSetUpdater) Start() {
	u.gate.Lock()
	if u.closed || u.started {
		u.gate.Unlock()
		return
	}
	u.started = true
	if hook := ruleSetUpdaterStartWatcherHook; hook != nil {
		hook()
	}
	u.startWatcher()
	u.gate.Unlock()
	go func() {
		defer close(u.done)
		u.loopUpdate()
	}()
}

func (u *RuleSetUpdater) startWatcher() {
	watchedRuleSets := make(map[string][]*LocalRuleSet)
	for _, ruleSet := range u.localRuleSets {
		if ruleSet.refs.Load() > 0 {
			watchedRuleSets[ruleSet.path] = append(watchedRuleSets[ruleSet.path], ruleSet)
		}
	}
	u.localRuleSets = nil
	if len(watchedRuleSets) == 0 {
		return
	}
	watcher, err := fswatch.NewWatcher(fswatch.Options{
		Path: slices.Collect(maps.Keys(watchedRuleSets)),
		Callback: func(path string) {
			for _, ruleSet := range watchedRuleSets[path] {
				ruleSet.updateOnce()
			}
		},
		Logger: u.logger,
	})
	if err != nil {
		u.logger.Error(E.Cause(err, "create rule-set file watcher"))
		return
	}
	err = watcher.Start()
	if err != nil {
		_ = watcher.Close()
		u.logger.Error(E.Cause(err, "watch rule-set files"))
		return
	}
	u.watcher = watcher
}

// Close stops the loop and WAITS for it when the loop was started.
//
// Cancelling alone only tells the loop not to start another refresh; one already running keeps
// running (updateOnce fetches with the rule-set's own context), and it may still be writing the
// artifact when the caller tears down the directory it writes into. Waiting makes Close a barrier
// the caller can rely on.
//
// An updater that never started is closed without waiting: done is closed by Start's goroutine, and
// the Router registers Close one stage before it calls Start, so a rollback in between must not
// block. Start after Close is ignored, which is the same rule the rest of this type follows.
//
// The shared watcher is closed here as well, and before the wait: it is the only part of this type
// that can call back into a rule-set after Close, and its error is the one this method returns.
func (u *RuleSetUpdater) Close() error {
	u.gate.Lock()
	u.closed = true
	started := u.started
	watcher := u.watcher
	u.gate.Unlock()
	u.cancel()
	// Guarded rather than common.Close(common.PtrOrNil(...)): a typed nil would reach fswatch's
	// Close as a non-nil io.Closer and dereference a nil receiver.
	var watcherErr error
	if watcher != nil {
		watcherErr = watcher.Close()
	}
	if started {
		<-u.done
	}
	return watcherErr
}

func (u *RuleSetUpdater) loopUpdate() {
	// A configuration with only local rule-sets has no refresh loop: the shared watcher keeps them
	// fresh and waiting for "the next update time" of an empty list would index a zero-length slice.
	// The goroutine still runs to completion so Close's barrier (done) is closed for every Start.
	if len(u.ruleSets) == 0 {
		return
	}
	nextUpdates := make([]time.Time, len(u.ruleSets))
	// Consecutive BuildGate deferrals per rule-set. Reset as soon as one refresh gets past the
	// gate, so a successful refresh or an ordinary failure keeps update_interval unchanged.
	deferredAttempts := make([]int, len(u.ruleSets))
	for i, ruleSet := range u.ruleSets {
		nextUpdates[i] = ruleSet.lastUpdateTime().Add(ruleSet.updateInterval)
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	// The first pass loads every rule set, and is deliberately NOT deferred: routing needs the rules
	// before the tunnel is usable, and the device is awake at that point by definition. Only the
	// periodic refreshes that follow are deferrable.
	initial := true
	for {
		select {
		case <-u.ctx.Done():
			return
		case <-timer.C:
		}
		// A cancel that lands while the timer is already due makes BOTH cases ready, and select
		// chooses between ready cases at random. Without this second check, half of those races
		// start one more full refresh - a network fetch bounded by remoteRuleSetHTTPTimeout, which
		// Close() then waits for because it is the barrier. Checking again makes "cancelled" win
		// every time instead of half of them, so Close waits for the refresh that was already in
		// flight (the thing the barrier exists for) and not for one this loop started after it.
		if u.ctx.Err() != nil {
			return
		}
		if !initial && u.powerGovernor != nil {
			// A refresh that cannot be deferred would wake a sleeping device to fetch rules it will not
			// use until it wakes anyway. Waiting costs nothing: the rules are stale by at most one
			// pause, and the fetch happens the moment there is somebody to use it.
			if !u.powerGovernor.WaitProviderRefresh(u.ctx) {
				return
			}
		}
		initial = false
		now := time.Now()
		var updated bool
		for i, ruleSet := range u.ruleSets {
			if now.Before(nextUpdates[i]) {
				continue
			}
			err := ruleSet.updateOnce()
			if errors.Is(err, buildgate.ErrDeferred) {
				// BuildGate refused before downloading. Retry the same refresh after a bounded,
				// jittered backoff instead of losing it for the full update_interval; the retry
				// will take the gate again and keep the version that is currently serving.
				deferredAttempts[i]++
				nextUpdates[i] = time.Now().Add(resourceguard.DeferredRetryDelay(ruleSet.updateInterval, deferredAttempts[i]))
				continue
			}
			deferredAttempts[i] = 0
			// Measured from when this refresh FINISHED, not from the `now` taken before it.
			// Scheduling from the start makes any refresh that outlasts update_interval due
			// immediately, which turns the interval into 0 for a slow server: back-to-back
			// fetches, one runtime.GC() each, and a permanently ready timer that widens the
			// cancel race above. update_interval is a floor between refreshes.
			nextUpdates[i] = time.Now().Add(ruleSet.updateInterval)
			updated = true
		}
		if updated {
			runtime.GC()
		}
		timer.Reset(waitUntilNext(nextUpdates))
	}
}

func waitUntilNext(nextUpdates []time.Time) time.Duration {
	next := nextUpdates[0]
	for _, nextUpdate := range nextUpdates[1:] {
		if nextUpdate.Before(next) {
			next = nextUpdate
		}
	}
	wait := time.Until(next)
	if wait < 0 {
		return 0
	}
	return wait
}
