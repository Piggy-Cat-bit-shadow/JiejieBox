package rule

import (
	"context"
	"runtime"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing/service"
)

type RuleSetUpdater struct {
	ctx      context.Context
	cancel   context.CancelFunc
	ruleSets []*RemoteRuleSet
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

func NewRuleSetUpdater(ctx context.Context, ruleSets []adapter.RuleSet) *RuleSetUpdater {
	var remoteRuleSets []*RemoteRuleSet
	for _, ruleSet := range ruleSets {
		remoteRuleSet, isRemote := ruleSet.(*RemoteRuleSet)
		if isRemote {
			remoteRuleSets = append(remoteRuleSets, remoteRuleSet)
		}
	}
	if len(remoteRuleSets) == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	return &RuleSetUpdater{
		ctx:           ctx,
		cancel:        cancel,
		ruleSets:      remoteRuleSets,
		powerGovernor: service.FromContext[*power.Governor](ctx),
		done:          make(chan struct{}),
	}
}

func (u *RuleSetUpdater) Start() {
	u.gate.Lock()
	if u.closed || u.started {
		u.gate.Unlock()
		return
	}
	u.started = true
	u.gate.Unlock()
	go func() {
		defer close(u.done)
		u.loopUpdate()
	}()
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
func (u *RuleSetUpdater) Close() error {
	u.gate.Lock()
	u.closed = true
	started := u.started
	u.gate.Unlock()
	u.cancel()
	if started {
		<-u.done
	}
	return nil
}

func (u *RuleSetUpdater) loopUpdate() {
	nextUpdates := make([]time.Time, len(u.ruleSets))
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
			ruleSet.updateOnce()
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
