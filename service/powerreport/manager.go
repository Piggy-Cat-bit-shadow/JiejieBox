package powerreport

import (
	"sync"
	"sync/atomic"
	"time"
)

type Manager struct {
	access   sync.Mutex
	recorder atomic.Pointer[Recorder]
	// options is the last successfully started configuration (guarded by access). A draft sealed
	// at its budget is followed by a fresh recorder using these options, a new reportId and an
	// explicit continuationOf link to the sealed report.
	options Options
	// recordingStateListeners is the per-instance wiring that follows the settings switch. The
	// switch calls Start/Close without rebuilding the Box, so a recorder going from nil to
	// non-nil (or back) must also attach or detach the oomkiller observer and reclaim sink the
	// daemon wired at instance construction. Guarded by access; listeners are called without it.
	recordingStateListeners []recordingStateListener
	// recorderClosePreparers are leaf callbacks for per-recorder producers which keep data
	// outside the recorder until a finalization boundary (for example the oomkiller
	// diagnostics observer's open aggregate). They run before the active recorder is hidden
	// and closed, while Manager.Recorder() still names it, so their sink can enqueue the
	// final events. These callbacks must not call Manager.Start/Close or add/remove
	// listeners: Manager.access is held across them. State listeners still run after the
	// recorder is closed, as before.
	recorderClosePreparers []recordingStateListener
	nextListenerID         uint64
}

type recordingStateListener struct {
	id uint64
	fn func()
}

func NewManager() *Manager {
	return &Manager{}
}

// AddRecordingStateListener registers fn to be called after recording starts, stops, or moves
// to a replacement recorder (a draft-budget continuation). The callback runs with the manager
// lock released and receives no argument: it must re-read Recorder(), because two transitions
// can be delivered back to back. It returns a function that removes the listener. The callback
// may use lock-free accessors such as Recorder() but must not call Start/Close or add listeners.
func (m *Manager) AddRecordingStateListener(fn func()) (remove func()) {
	if fn == nil {
		return func() {}
	}
	m.access.Lock()
	m.nextListenerID++
	id := m.nextListenerID
	m.recordingStateListeners = append(m.recordingStateListeners, recordingStateListener{id: id, fn: fn})
	m.access.Unlock()
	return func() {
		m.access.Lock()
		for index := range m.recordingStateListeners {
			if m.recordingStateListeners[index].id == id {
				m.recordingStateListeners = append(m.recordingStateListeners[:index], m.recordingStateListeners[index+1:]...)
				break
			}
		}
		m.access.Unlock()
	}
}

// AddRecorderClosePreparer registers fn to run while the active recorder is still installed
// and Manager.Close owns the stop transition. It is the narrow seam for a producer with a
// trailing in-memory aggregate: fn seals/flushes it to the still-live recorder, then Close
// hides the recorder, closes it, and only afterwards notifies state listeners. A prepared
// callback must be bounded and leaf-only; it must not call Manager.Start/Close or modify
// listeners (Manager.access is held), wait for a platform provider, or perform I/O. It may
// use Recorder() and forward non-blocking records to that recorder. Returns a removal func.
func (m *Manager) AddRecorderClosePreparer(fn func()) (remove func()) {
	if fn == nil {
		return func() {}
	}
	m.access.Lock()
	m.nextListenerID++
	id := m.nextListenerID
	m.recorderClosePreparers = append(m.recorderClosePreparers, recordingStateListener{id: id, fn: fn})
	m.access.Unlock()
	return func() {
		m.access.Lock()
		for index := range m.recorderClosePreparers {
			if m.recorderClosePreparers[index].id == id {
				m.recorderClosePreparers = append(m.recorderClosePreparers[:index], m.recorderClosePreparers[index+1:]...)
				break
			}
		}
		m.access.Unlock()
	}
}

func (m *Manager) recorderClosePreparersLocked() []func() {
	if len(m.recorderClosePreparers) == 0 {
		return nil
	}
	preparers := make([]func(), 0, len(m.recorderClosePreparers))
	for _, preparer := range m.recorderClosePreparers {
		preparers = append(preparers, preparer.fn)
	}
	return preparers
}

// recordingStateListenersLocked snapshots the callbacks so they can run after the lock is
// released. Caller holds access.
func (m *Manager) recordingStateListenersLocked() []func() {
	if len(m.recordingStateListeners) == 0 {
		return nil
	}
	listeners := make([]func(), 0, len(m.recordingStateListeners))
	for _, listener := range m.recordingStateListeners {
		listeners = append(listeners, listener.fn)
	}
	return listeners
}

func notifyRecordingStateListeners(listeners []func()) {
	for _, listener := range listeners {
		listener()
	}
}

func (m *Manager) Start(options Options) error {
	m.access.Lock()
	if m.recorder.Load() != nil {
		m.access.Unlock()
		return nil
	}
	err := m.startLocked(options, "", 0)
	var listeners []func()
	if err == nil {
		listeners = m.recordingStateListenersLocked()
	}
	m.access.Unlock()
	notifyRecordingStateListeners(listeners)
	return err
}

// startLocked creates and starts a recorder. Caller holds access. The Manager is the only owner
// of the onDraftSealed callback: a direct Recorder has no continuation policy and simply stops
// after it archives a budget-sealed draft.
func (m *Manager) startLocked(options Options, continuationOf string, continuationGapMS int64) error {
	recorder := NewRecorder(options)
	recorder.continuationOf = continuationOf
	recorder.continuationGapMS = continuationGapMS
	recorder.onDraftSealed = func(err error) { m.continueAfterDraftBudget(recorder, err) }
	err := recorder.Start()
	if err != nil {
		return err
	}
	m.options = options
	m.recorder.Store(recorder)
	return nil
}

// continueAfterDraftBudget runs after the seal's Close has returned. If the Manager still owns
// that sealed recorder it starts the next segment; a concurrent user Close (which swapped the
// pointer to nil) or another Start wins and no continuation is created. A failed seal is not
// hidden: the recorder is detached and the error is logged, so the incomplete draft is left to
// the ordinary recovery quarantine instead of starting an endless retry loop.
//
// The optional retention callback is invoked outside Manager locks, on this seal goroutine
// (never on the recording worker). It receives the exact archived path, which is not "newest by
// mtime": OOM promotion names from draft mtime and rotated power segments can share a second.
// A panic in the callback is recovered and logged so retention can never stop recording.
// Recording-state listeners are also snapshotted under the lock and notified after unlocking;
// they re-read Recorder() and therefore see the newly installed continuation (or nil on stop).
func (m *Manager) continueAfterDraftBudget(sealed *Recorder, sealErr error) {
	archivePath, retention, listeners, startErr := m.continueAfterDraftBudgetLocked(sealed, sealErr)
	if startErr != nil {
		sealed.logger.Error("power report: start continuation segment: ", startErr)
	}
	notifyRecordingStateListeners(listeners)
	if archivePath == "" || retention == nil {
		return
	}
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				sealed.logger.Error("power report: archive retention callback panic: ", recovered)
			}
		}()
		retention(archivePath)
	}()
}

func (m *Manager) continueAfterDraftBudgetLocked(sealed *Recorder, sealErr error) (archivePath string, retention func(string), listeners []func(), startErr error) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.recorder.Load() != sealed {
		return "", nil, nil, nil
	}
	if sealErr != nil {
		m.recorder.Store(nil)
		sealed.logger.Error("power report: draft budget seal failed; recording stopped: ", sealErr)
		return "", nil, m.recordingStateListenersLocked(), nil
	}
	options := m.options
	// A continuation begins while the service is already running; it is not a cold start.
	options.StartClassification = StartClassificationMidSession
	gapMS := time.Since(sealed.closeCompletedAt).Milliseconds()
	archivePath = sealed.archivePath
	retention = options.OnDraftBudgetSealed
	startErr = m.startLocked(options, sealed.reportID, gapMS)
	if startErr != nil {
		m.recorder.Store(nil)
	}
	return archivePath, retention, m.recordingStateListenersLocked(), startErr
}

func (m *Manager) Close() error {
	m.access.Lock()
	recorder := m.recorder.Load()
	if recorder == nil {
		m.access.Unlock()
		return nil
	}
	// This replaces the former notify-before-close order. A state listener re-enters the
	// daemon's powerReportAccess wiring, while a sample can hold serviceAccess and wait for
	// that same wiring; notifying it first introduced a lock cycle. The leaf preparers only
	// finalize producers into the still-installed recorder and never acquire those locks.
	for _, prepare := range m.recorderClosePreparersLocked() {
		prepare()
	}
	m.recorder.Store(nil)
	listeners := m.recordingStateListenersLocked()
	m.access.Unlock()
	err := recorder.Close()
	notifyRecordingStateListeners(listeners)
	return err
}

func (m *Manager) Recorder() *Recorder {
	return m.recorder.Load()
}

// The forwarding methods below exist so a caller that holds the manager (the daemon's control
// plane, the reclaim executor's sink) does not have to re-read the recorder on every event, and so
// "recording is off" is a single nil check rather than a race with Start/Close.

func (m *Manager) RecordCloseAllRequested(operationID string, connectionsBefore *int) {
	if recorder := m.Recorder(); recorder != nil {
		recorder.RecordCloseAllRequested(operationID, connectionsBefore)
	}
}

func (m *Manager) RecordCloseAllTraversal(operationID string, connectionsAfter *int, duration time.Duration, reclaimAccepted *bool) {
	if recorder := m.Recorder(); recorder != nil {
		recorder.RecordCloseAllTraversal(operationID, connectionsAfter, duration, reclaimAccepted)
	}
}

func (m *Manager) RecordReclaim(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string) {
	if recorder := m.Recorder(); recorder != nil {
		recorder.RecordReclaim(kind, stage, at, beforeBytes, afterBytes, gainBytes, lowYield, cooldownUntil, operationID)
	}
}

// RecordReclaimWithIdentity forwards the additive memory-director identity form to the active
// recorder. The old RecordReclaim path above is unchanged.
func (m *Manager) RecordReclaimWithIdentity(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string, actionID string, source string) {
	if recorder := m.Recorder(); recorder != nil {
		recorder.RecordReclaimWithIdentity(kind, stage, at, beforeBytes, afterBytes, gainBytes, lowYield, cooldownUntil, operationID, actionID, source)
	}
}

// RecordMemoryDiagnostic forwards a producer-side additive diagnostic fact. It is a no-op
// while recording is off; the producer never needs to own a recorder or a goroutine.
func (m *Manager) RecordMemoryDiagnostic(event MemoryDiagnosticEvent) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RecordMemoryDiagnostic(event)
	}
	return false
}

// EnqueueMemoryDiagnostic is the non-blocking form for scheduler/reclaim-path producers. It never
// waits for the recorder access lock; bounded queue overflow is counted in samplingStats.
func (m *Manager) EnqueueMemoryDiagnostic(event MemoryDiagnosticEvent) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.EnqueueMemoryDiagnostic(event)
	}
	return false
}

// RecordDiagnosticLoss forwards one producer-reported upstream loss range to the active
// recorder's out-of-band loss ledger. It consumes no diagnostic queue slot and never needs a
// later accepted event; false means recording is off or the report was refused/closed.
func (m *Manager) RecordDiagnosticLoss(report DiagnosticLossReport) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RecordDiagnosticLoss(report)
	}
	return false
}

// RecordMemoryObservation takes a real-instant snapshot without changing periodic sampling.
func (m *Manager) RecordMemoryObservation(observation MemoryObservation) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RecordMemoryObservation(observation)
	}
	return false
}

// RecordMemoryCheckpoint names a real reachable edge (report-start is captured by Recorder.Start
// itself; callers add box/tunnel/idle/reclaim/rebound checkpoints they actually observed).
func (m *Manager) RecordMemoryCheckpoint(checkpoint MemoryCheckpoint) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RecordMemoryCheckpoint(checkpoint)
	}
	return false
}

// RecordMemoryPressure forwards a pressure-band transition so the active recorder can request
// an immediate full resource snapshot. Repeating the current band is a no-op; this never waits
// for the optional provider.
func (m *Manager) RecordMemoryPressure(pressure MemoryPressure) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RecordMemoryPressure(pressure)
	}
	return false
}

// RequestResourceSnapshot requests an immediate coalesced full resource capture on the active
// recorder. It is non-blocking and safe for action/reclaim producers that need a pre-action edge.
func (m *Manager) RequestResourceSnapshot(reason string) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RequestResourceSnapshot(reason)
	}
	return false
}

// RecordPollObservation forwards the OOM timer's already-measured scalar poll facts to the
// active recorder's fixed recent-history ring. It never requests a full snapshot, profile or
// worker wake; when recording is off it is a single nil Recorder check and returns false.
func (m *Manager) RecordPollObservation(observationSeq uint64, observedAt time.Time, footprintBytes uint64, footprintValid bool, goroutines uint64, connectionsActive int64, connectionsValid bool) bool {
	if recorder := m.Recorder(); recorder != nil {
		return recorder.RecordPollObservation(observationSeq, observedAt, footprintBytes, footprintValid, goroutines, connectionsActive, connectionsValid)
	}
	return false
}
