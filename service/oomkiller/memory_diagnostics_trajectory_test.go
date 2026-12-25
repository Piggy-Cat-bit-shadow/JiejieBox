package oomkiller

// D17 trajectory equivalence: the optional diagnostics feed must only observe. The same
// deterministic host scenario (45 -> 41 -> 46 MiB, 5 connections, real DNS cache holder) is
// replayed with diagnostics off and on; every decision, the real action count and the DNS
// ledger bytes must match at each step.

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func runMemoryDirectorTrajectory(t *testing.T, diagnostics bool) []string {
	t.Helper()
	host := newMemoryDirectorHostFixture(t, 120)
	if diagnostics {
		host.adaptiveTimer.diagnostics.Store(newMemoryDiagnosticObserver(nil))
	}
	var trace []string
	snapshot := func(label string) {
		decision := host.report(t).LastDecision
		trace = append(trace, fmt.Sprintf("%s|%s|%s|%s|%d|%d",
			label, decision.Kind, decision.Reason, decision.Action.CandidateID,
			host.actions(), host.router.MemoryCacheStats().UsedBytes))
	}

	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 1)
	snapshot("45")
	host.pollStable()
	snapshot("45-repeat")

	host.advance(31 * time.Second)
	host.setUsage(41)
	host.pollStable()
	waitForReclaimActions(t, host.adaptiveTimer, host.observer, host.clock, 2)
	snapshot("41")
	host.pollStable()
	snapshot("41-repeat")

	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	snapshot("46")
	host.waitDirectorExecuted(t)
	host.pollStable()
	snapshot("receipt")
	host.waitDirectorExecuted(t)
	host.pollStable()
	snapshot("final")
	return trace
}

func TestMemoryDiagnosticsDoNotChangeTheRealDirectorTrajectory(t *testing.T) {
	without := runMemoryDirectorTrajectory(t, false)
	with := runMemoryDirectorTrajectory(t, true)
	require.Equal(t, without, with, "diagnostics must not alter decisions, action counts or DNS ledger bytes")
	require.NotEmpty(t, without)
}
