package powerreport

import (
	"sync"
	"sync/atomic"
	"time"
)

type Manager struct {
	access   sync.Mutex
	recorder atomic.Pointer[Recorder]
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
	recorder := NewRecorder(options)
	err := recorder.Start()
	if err != nil {
		return err
	}
	m.recorder.Store(recorder)
	return nil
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
