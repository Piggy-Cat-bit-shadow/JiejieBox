package box

import "time"

// SetIdleMaintenanceIntervalForTest shrinks the evidence poll's cadence for a real-Box test.
// It is a _test.go symbol: production has no configuration entry and uses the default one minute.
// Call it before Start.
func (s *Box) SetIdleMaintenanceIntervalForTest(interval time.Duration) {
	s.idleMaintenanceInterval = interval
}

// The following are benchmark-only seams. They invoke the same idleMaintenance.run() the timer
// callback uses, with the same real Box and real owners; only the benchmark's own evidence
// bookkeeping is replayed so allocations can be attributed without generating traffic.

func (s *Box) IdleMaintenanceRunNoEvidenceForTest() {
	s.idleMaintenance.Load().run()
}

func (s *Box) IdleMaintenanceRunEvidenceAttemptForTest() {
	maintenance := s.idleMaintenance.Load()
	maintenance.access.Lock()
	maintenance.lastSeenConn = s.connection.Count() + 1
	maintenance.cooldownUntil = time.Time{}
	maintenance.lowYieldStreak = 0
	maintenance.access.Unlock()
	maintenance.run()
}

func (s *Box) IdleMaintenanceArmCooldownForTest(remaining time.Duration) {
	maintenance := s.idleMaintenance.Load()
	maintenance.access.Lock()
	maintenance.lowYieldStreak = 1
	maintenance.cooldownUntil = time.Now().Add(remaining)
	maintenance.access.Unlock()
}

func (s *Box) IdleMaintenanceRunSuppressedEvidenceForTest() {
	maintenance := s.idleMaintenance.Load()
	maintenance.access.Lock()
	maintenance.lastSeenConn = s.connection.Count() + 1
	maintenance.access.Unlock()
	maintenance.run()
}
