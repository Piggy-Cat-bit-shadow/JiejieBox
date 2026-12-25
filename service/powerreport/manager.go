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
}

func NewManager() *Manager {
	return &Manager{}
}

func (m *Manager) Start(options Options) error {
	m.access.Lock()
	defer m.access.Unlock()
	if m.recorder.Load() != nil {
		return nil
	}
	return m.startLocked(options, "", 0)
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
func (m *Manager) continueAfterDraftBudget(sealed *Recorder, sealErr error) {
	archivePath, retention, startErr := m.continueAfterDraftBudgetLocked(sealed, sealErr)
	if startErr != nil {
		sealed.logger.Error("power report: start continuation segment: ", startErr)
	}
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

func (m *Manager) continueAfterDraftBudgetLocked(sealed *Recorder, sealErr error) (string, func(string), error) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.recorder.Load() != sealed {
		return "", nil, nil
	}
	if sealErr != nil {
		m.recorder.Store(nil)
		sealed.logger.Error("power report: draft budget seal failed; recording stopped: ", sealErr)
		return "", nil, nil
	}
	options := m.options
	// A continuation begins while the service is already running; it is not a cold start.
	options.StartClassification = StartClassificationMidSession
	gapMS := time.Since(sealed.closeCompletedAt).Milliseconds()
	archivePath := sealed.archivePath
	retention := options.OnDraftBudgetSealed
	startErr := m.startLocked(options, sealed.reportID, gapMS)
	if startErr != nil {
		m.recorder.Store(nil)
	}
	return archivePath, retention, startErr
}

func (m *Manager) Close() error {
	m.access.Lock()
	defer m.access.Unlock()
	recorder := m.recorder.Swap(nil)
	if recorder == nil {
		return nil
	}
	return recorder.Close()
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
