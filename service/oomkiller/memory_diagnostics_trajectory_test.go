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
	// Every accepted poll consumes the pending director receipts into its decision. Wait until
	// the action selected by THIS poll has produced its receipt before sampling the asynchronous
	// DNS ledger. Without that, a second trim could complete before one arm's snapshot and after
	// the other's (seen under -race), making the same deterministic scenario compare different
	// moments. The receipt is appended only after the real owner trim returned.
	waitForDirectorReceipt := func() {
		t.Helper()
		require.Eventually(t, func() bool {
			return host.adaptiveTimer.executorIdle() && host.directorReceiptCount() > 0
		}, 5*time.Second, time.Millisecond, "the selected director action must produce a new receipt")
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
	waitForDirectorReceipt()
	snapshot("46")
	host.pollStable()
	waitForDirectorReceipt()
	snapshot("receipt")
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
