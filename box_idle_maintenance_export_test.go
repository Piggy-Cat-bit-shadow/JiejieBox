package box

import "time"

// SetIdleMaintenanceIntervalForTest shrinks the evidence poll's cadence for a real-Box test.
// It is a _test.go symbol: production has no configuration entry and uses the default one minute.
// Call it before Start.
func (s *Box) SetIdleMaintenanceIntervalForTest(interval time.Duration) {
	s.idleMaintenanceInterval = interval
}
