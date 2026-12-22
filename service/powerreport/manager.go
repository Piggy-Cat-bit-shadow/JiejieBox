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
