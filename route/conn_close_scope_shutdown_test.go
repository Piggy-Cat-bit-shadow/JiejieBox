package route

import (
	"context"
	"testing"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// A tunnel stop goes through the SCOPE, and the scope must run the full shutdown.
//
// # The defect this pins
//
// `ConnectionManager.Start` registered `CloseAll` with the scope, while the shutdown summaries and the pending
// half-close settlement live in `Close`. So the only teardown a real tunnel ever performs closed the flows and
// then reported nothing about them - and a device run whose log carried no `half-closed flows:` line could not be
// told apart from one where the observation never armed. The existing shutdown test called `manager.Close()`
// directly, which is exactly the entry point production does not use, so it passed while the gap was open.
//
// This test drives the same production path: register through Start, then close the SCOPE.

func TestTheScopeShutdownRunsTheFullConnectionManagerClose(t *testing.T) {
	captured := &stallLog{}
	manager := NewConnectionManager(captured.logger())
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().Logger())

	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))

	// A flow taken under observation and never settled: the shutdown has to settle it, or the summary reports
	// it as pending forever. armedPending is the state a flow is in between its FIN and its verdict.
	manager.halfCloseDiag.access.Lock()
	manager.halfCloseDiag.observed = 1
	manager.halfCloseDiag.access.Unlock()

	require.NoError(t, scope.Close())

	require.Contains(t, captured.dump(), "half-closed flows: 1 observed",
		"closing the scope must run the manager's full Close, which is where the summary is written")
}

// The summary has to reach the log when every flow was SKIPPED, not only when one was observed.
//
// A tunnel whose flows are all unarmable prints "skipped N" with "observed 0", and that line is the only thing
// that tells an operator the mechanism never armed - without it, a run with traffic and a run without look the
// same.
func TestTheShutdownSummaryReportsSkippedFlowsToo(t *testing.T) {
	captured := &stallLog{}
	manager := NewConnectionManager(captured.logger())

	manager.halfCloseDiag.access.Lock()
	manager.halfCloseDiag.skippedUnarmable.Store(3)
	manager.halfCloseDiag.access.Unlock()

	require.NoError(t, manager.Close())

	line := captured.dump()
	require.Contains(t, line, "half-closed flows: 0 observed", "the summary must be written for a skipped-only run")
	require.Contains(t, line, "skipped 3 (no probe capability 3", "and it must name why the flows were skipped")
}

// Close is idempotent: the scope drain and an explicit teardown can both reach it, and a second run would settle
// already-settled observations and print the summary twice - which reads as two tunnel lifetimes.
func TestClosingTwicePrintsTheSummaryOnce(t *testing.T) {
	captured := &stallLog{}
	manager := NewConnectionManager(captured.logger())

	manager.halfCloseDiag.access.Lock()
	manager.halfCloseDiag.observed = 2
	manager.halfCloseDiag.released = 2
	manager.halfCloseDiag.access.Unlock()

	require.NoError(t, manager.Close())
	require.NoError(t, manager.Close())

	require.Equal(t, 1, strings.Count(captured.dump(), "half-closed flows:"),
		"a second close must not write a second summary")
}


var _ = time.Second
