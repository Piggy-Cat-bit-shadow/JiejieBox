package oomkiller

import (
	"sync/atomic"
)

// powerReportHooks is the optional, non-blocking observer pair installed by the daemon for the
// active Power Report recorder. The timer only loads the pointer and checks active; callbacks run
// outside t.access and must be cheap producers (they must not invoke an owner, block, or wait for
// a provider). A replacement deactivates the old pair so an invocation already in flight cannot
// target a later recording lifetime.
type powerReportHooks struct {
	pressureChanged func()
	beforeReclaim   func()
	active          atomic.Bool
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

// SetPowerReportHooks installs or removes the optional Power Report observers for this Service.
// pressureChanged is called after a real published pressure-band change, after the timer lock is
// released; beforeReclaim is called on the reclaim executor immediately before a queued action
// starts its real side effects, while releaseAccess is held but t.access is not. Both callbacks
// must be non-blocking. Passing nil for both detaches them and deactivates the old pair; repeated
// calls are idempotent. The hook is shared by the Service's current and future adaptive timers, so
// no timer/goroutine/poll is added.
func (s *Service) SetPowerReportHooks(pressureChanged func(), beforeReclaim func()) {
	if s == nil {
		return
	}
	var next *powerReportHooks
	if pressureChanged != nil || beforeReclaim != nil {
		next = &powerReportHooks{pressureChanged: pressureChanged, beforeReclaim: beforeReclaim}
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
