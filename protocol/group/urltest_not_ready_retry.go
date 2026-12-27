package group

// R2-54 K2-K6: bounded re-probes of a URLTest member whose actual probe
// returned adapter.ErrEndpointNotReady. The book is scheduling state only:
// K1 classification stays on the returned error chain, never on live state.

import (
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing/common"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// notReadyRecheckSteps are the three absolute offsets from the refusing probe's
// start. A var only so tests can shorten the wait; production never changes it.
var notReadyRecheckSteps = [...]time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second}

// notReadyObservation is one typed refusal carried out of an owned health round.
type notReadyObservation struct {
	member            adapter.Outbound
	probeTag          string
	startedAt         time.Time
	networkGeneration uint64
	networkKnown      bool
}

type notReadyRetry struct {
	key               string
	member            adapter.Outbound
	probeTag          string
	startedAt         time.Time
	step              int
	networkGeneration uint64
	networkKnown      bool
}

func (r *notReadyRetry) due() time.Time {
	return r.startedAt.Add(notReadyRecheckSteps[r.step])
}

type notReadyRetryBook struct {
	access  sync.Mutex
	retries map[string]*notReadyRetry
	working bool
	changed chan struct{}
}

func (b *notReadyRetryBook) signalLocked() {
	if b.changed == nil {
		return
	}
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

func (g *URLTestGroup) clearNotReadyRetries() {
	book := &g.notReadyRetryBook
	book.access.Lock()
	book.retries = nil
	book.signalLocked()
	book.access.Unlock()
}

func (g *URLTestGroup) currentNetworkResetGeneration() (uint64, bool) {
	if g == nil || g.ctx == nil {
		return 0, false
	}
	manager := service.FromContext[adapter.NetworkManager](g.ctx)
	if manager == nil {
		return 0, false
	}
	counter, isCounter := manager.(adapter.NetworkResetCounter)
	if !isCounter {
		return 0, false
	}
	return counter.NetworkResetGeneration(), true
}

func (g *URLTestGroup) hasCurrentMember(key string) bool {
	for _, member := range g.outbounds {
		if member != nil && nodeIdentity(member) == key {
			return true
		}
	}
	return false
}

func (g *URLTestGroup) newerHealthExists(probeTag string, startedAt time.Time) bool {
	if g.history == nil || probeTag == "" {
		return false
	}
	history := g.history.LoadURLTestHistoryFor(probeTag, g.scope)
	return history != nil && history.Time.After(startedAt)
}

// noteNotReadyOutcomes consumes one finished health round. Success or a genuine
// other failure ends an existing series; a typed refusal in an ordinary round
// starts one only when that member has none. A recheck never starts a series.
func (g *URLTestGroup) noteNotReadyOutcomes(publications map[string]roundPublication, observations []notReadyObservation, recheck bool) {
	book := &g.notReadyRetryBook
	start := false
	changed := false
	book.access.Lock()
	for key, retry := range book.retries {
		switch publications[retry.member.Tag()] {
		case roundPublishedSuccess, roundPublishedFailure:
			delete(book.retries, key)
			changed = true
		}
	}
	if !recheck {
		for _, observation := range observations {
			member := observation.member
			if member == nil {
				continue
			}
			if _, isGroup := member.(adapter.OutboundGroup); isGroup {
				continue // nested group attribution remains an explicit limit
			}
			key := nodeIdentity(member)
			if !g.hasCurrentMember(key) {
				continue
			}
			if observation.networkKnown {
				if current, known := g.currentNetworkResetGeneration(); known && current != observation.networkGeneration {
					continue
				}
			}
			if existing, exists := book.retries[key]; exists {
				// One series per member, but a series belongs to the network
				// generation that produced it. A refusal from the same known
				// generation keeps the original absolute 5/15/30s schedule. A
				// validated newer generation replaces the stale entry so the
				// old timer cannot later discard the new refusal. Without a
				// known incoming generation there is no proof of replacement.
				if !observation.networkKnown ||
					(existing.networkKnown && existing.networkGeneration == observation.networkGeneration) {
					continue
				}
			}
			if g.newerHealthExists(observation.probeTag, observation.startedAt) {
				continue
			}
			if book.retries == nil {
				book.retries = make(map[string]*notReadyRetry)
			}
			book.retries[key] = &notReadyRetry{
				key:               key,
				member:            member,
				probeTag:          observation.probeTag,
				startedAt:         observation.startedAt,
				networkGeneration: observation.networkGeneration,
				networkKnown:      observation.networkKnown,
			}
			changed = true
		}
	}
	if changed {
		book.signalLocked()
	}
	if len(book.retries) > 0 && !book.working {
		book.working = true
		book.changed = make(chan struct{}, 1)
		start = true
	}
	book.access.Unlock()
	if start {
		go g.notReadyRetryLoop()
	}
}

// collectDueNotReady returns the due members in configuration order, removing
// series that must end without a probe. It also performs K6's stale-generation
// check lazily, so no new network-change callback or scheduler is needed.
func (g *URLTestGroup) collectDueNotReady(now time.Time) []*notReadyRetry {
	book := &g.notReadyRetryBook
	book.access.Lock()
	defer book.access.Unlock()
	if g.ctx.Err() != nil {
		book.retries = nil
		return nil
	}
	paused := g.pause != nil && (g.pause.IsDevicePaused() || g.pause.IsNetworkPaused())
	allowed := g.backgroundRoundAllowed()
	dueByKey := make(map[string]*notReadyRetry)
	currentGeneration, generationKnown := g.currentNetworkResetGeneration()
	for key, retry := range book.retries {
		if retry.step >= len(notReadyRecheckSteps) {
			delete(book.retries, key)
			continue
		}
		if retry.due().After(now) {
			continue
		}
		drop := paused || !allowed ||
			!g.hasCurrentMember(key) ||
			g.newerHealthExists(retry.probeTag, retry.startedAt) ||
			retry.member == nil
		if !drop && retry.networkKnown && generationKnown && currentGeneration != retry.networkGeneration {
			drop = true
		}
		if !drop {
			if networks := retry.member.Network(); len(networks) > 0 && !common.Contains(networks, N.NetworkTCP) {
				drop = true
			}
		}
		if drop {
			delete(book.retries, key)
			continue
		}
		dueByKey[key] = retry
	}
	if len(dueByKey) == 0 {
		return nil
	}
	ordered := make([]*notReadyRetry, 0, len(dueByKey))
	for _, member := range g.outbounds {
		if member == nil {
			continue
		}
		if retry := dueByKey[nodeIdentity(member)]; retry != nil {
			ordered = append(ordered, retry)
		}
	}
	return ordered
}

// finishDueNotReady advances the absolute 5/15/30s ladder for a completed
// recheck. Overdue steps are merged into this one attempt; a closed/cancelled
// or otherwise unfinished recheck consumes nothing.
func (g *URLTestGroup) finishDueNotReady(due []*notReadyRetry, completed bool, now time.Time) {
	book := &g.notReadyRetryBook
	book.access.Lock()
	changed := false
	for _, observed := range due {
		current, exists := book.retries[observed.key]
		if !exists || current != observed {
			continue
		}
		if !completed || g.ctx.Err() != nil {
			delete(book.retries, observed.key)
			changed = true
			continue
		}
		if current.networkKnown {
			if generation, known := g.currentNetworkResetGeneration(); known && generation != current.networkGeneration {
				delete(book.retries, observed.key)
				changed = true
				continue
			}
		}
		if g.newerHealthExists(current.probeTag, current.startedAt) {
			delete(book.retries, observed.key)
			changed = true
			continue
		}
		for current.step < len(notReadyRecheckSteps) && !current.due().After(now) {
			current.step++
		}
		if current.step >= len(notReadyRecheckSteps) {
			delete(book.retries, observed.key)
			changed = true
		}
	}
	if changed {
		book.signalLocked()
	}
	book.access.Unlock()
}

// runDueNotReadyRound is the worker's one restricted round. It already owns
// g.checking. It never changes forced-round counters or activity timestamps.
func (g *URLTestGroup) runDueNotReadyRound(due []*notReadyRetry) bool {
	defer g.checking.Store(false)
	if g.ctx.Err() != nil {
		return false
	}
	ctx, cancelOperation, err := g.operationContext(g.ctx)
	if err != nil {
		return false
	}
	defer cancelOperation()
	ctx = runtimecoord.MeasurementContext(ctx, false)
	members := make([]adapter.Outbound, 0, len(due))
	for _, retry := range due {
		members = append(members, retry.member)
	}
	_, err = g.runHealthRoundMode(ctx, false, members, true)
	return err == nil
}

// retryDue is a test seam, not a production sampling or scheduling hook.
func (g *URLTestGroup) retryDue() int {
	book := &g.notReadyRetryBook
	book.access.Lock()
	defer book.access.Unlock()
	return len(book.retries)
}

// notReadyRetryLoop is this group's ONE timer worker. It exists only while a
// series exists, uses the group's own context for cancellation, and exits as
// soon as the last series ends (or the group closes).
func (g *URLTestGroup) notReadyRetryLoop() {
	book := &g.notReadyRetryBook
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		book.access.Lock()
		if g.ctx.Err() != nil || len(book.retries) == 0 {
			if g.ctx.Err() != nil {
				book.retries = nil
			}
			book.working = false
			book.changed = nil
			book.access.Unlock()
			return
		}
		var next time.Time
		for _, retry := range book.retries {
			if retry.step >= len(notReadyRecheckSteps) {
				continue
			}
			if due := retry.due(); next.IsZero() || due.Before(next) {
				next = due
			}
		}
		changed := book.changed
		book.access.Unlock()

		if wait := time.Until(next); next.IsZero() || wait > 0 {
			if next.IsZero() {
				wait = time.Hour
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(wait)
			select {
			case <-timer.C:
			case <-changed:
				continue
			case <-g.ctx.Done():
				continue
			}
		}
		if !g.checking.CompareAndSwap(false, true) {
			// Another round is in flight. Leave the due entries pending so all
			// that become overdue during that run merge into our next attempt.
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(time.Millisecond)
			select {
			case <-timer.C:
			case <-g.ctx.Done():
			}
			continue
		}
		now := time.Now()
		due := g.collectDueNotReady(now)
		if len(due) == 0 {
			g.checking.Store(false)
			continue
		}
		completed := g.runDueNotReadyRound(due)
		g.finishDueNotReady(due, completed, time.Now())
	}
}
