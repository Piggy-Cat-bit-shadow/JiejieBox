package oomkiller

import (
	"sync/atomic"
	"time"
)

// powerReportHooks is the optional, non-blocking observer pair installed by the daemon for the
// active Power Report recorder. The timer only loads the pointer and checks active; callbacks run
// outside t.access and must be cheap producers (they must not invoke an owner, block, or wait for
// a provider). A replacement deactivates the old pair so an invocation already in flight cannot
// target a later recording lifetime.
type powerReportHooks struct {
	pressureChanged func()
	beforeReclaim   func()
	pollObserved    func(PowerReportPollObservation)
	active          atomic.Bool
}

// PowerReportPollObservation is the existing scalar fact set from one applied timer poll.
// It carries no allocation-bearing owner snapshots. The optional observer only copies these
// values into the Power Report recent-basics ring; it never starts sampling, a profile or a
// wake of its own. FootprintValid/ConnectionsValid distinguish an unavailable zero from a
// measured zero; Goroutines is always a real runtime.NumGoroutine read.
type PowerReportPollObservation struct {
	ObservedAt       time.Time
	ObservationSeq   uint64
	FootprintBytes   uint64
	FootprintValid   bool
	Goroutines       int
	Connections      int
	ConnectionsValid bool
}

func (h *powerReportHooks) notifyPressureChanged() {
	if h == nil || !h.active.Load() || h.pressureChanged == nil {
		return
	}
	h.pressureChanged()
}

func (h *powerReportHooks) notifyBeforeReclaim() {
	if h == nil || !h.active.Load() || h.beforeReclaim == nil {
		return
	}
	h.beforeReclaim()
}

func (h *powerReportHooks) notifyPollObserved(observation PowerReportPollObservation) {
	if h == nil || !h.active.Load() || h.pollObserved == nil {
		return
	}
	h.pollObserved(observation)
}

// SetPowerReportHooks installs or removes the optional Power Report observers for this Service.
// pressureChanged is called after a real published pressure-band change, after the timer lock is
// released; beforeReclaim is called on the reclaim executor immediately before a queued action
// starts its real side effects, while releaseAccess is held but t.access is not. An optional
// third callback receives already-collected scalar poll facts outside t.access and before the
// poll's lifecycle barrier releases; it only feeds the existing bounded recent-history ring.
// All callbacks must be non-blocking. Passing nil detaches and deactivates the old pair; repeated
// calls are idempotent. The hook is shared by current and future timers: no timer/goroutine/poll
// is added.
func (s *Service) SetPowerReportHooks(pressureChanged func(), beforeReclaim func(), pollObserved ...func(PowerReportPollObservation)) {
	if s == nil {
		return
	}
	var observed func(PowerReportPollObservation)
	if len(pollObserved) > 0 {
		observed = pollObserved[0]
	}
	var next *powerReportHooks
	if pressureChanged != nil || beforeReclaim != nil || observed != nil {
		next = &powerReportHooks{pressureChanged: pressureChanged, beforeReclaim: beforeReclaim, pollObserved: observed}
		next.active.Store(true)
	}
	previous := s.powerReportHooks.Swap(next)
	if previous != nil {
		previous.active.Store(false)
	}
}

// PowerReportHooksInstalled reports whether optional Power Report observers are currently
// installed. It is read-only and exists so lifecycle tests and diagnostics can verify that
// recording-off/instance-close detaches the hook.
func (s *Service) PowerReportHooksInstalled() bool {
	return s != nil && s.powerReportHooks.Load() != nil
}

func (t *adaptiveTimer) notifyPowerReportPressureChanged() {
	if t == nil || t.powerReport == nil {
		return
	}
	t.powerReport.Load().notifyPressureChanged()
}

func (t *adaptiveTimer) notifyPowerReportBeforeReclaim() {
	if t == nil || t.powerReport == nil {
		return
	}
	t.powerReport.Load().notifyBeforeReclaim()
}

func (t *adaptiveTimer) notifyPowerReportPollObserved(observation PowerReportPollObservation) {
	if t == nil || t.powerReport == nil {
		return
	}
	t.powerReport.Load().notifyPollObserved(observation)
}
