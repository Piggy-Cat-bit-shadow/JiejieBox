package group

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// The failure-fact table.
//
// # What this is and what it is NOT
//
// It is NOT a table that decides policy. §5.2 of the architecture-closure prompt forbids collapsing
// every subsystem onto one enum, and the same errno genuinely means different things in different
// places: EADDRNOTAVAIL to the dual-stack scheduler is evidence about an ADDRESS FAMILY, to the
// load-balance ledger it is explicitly NOT evidence about a member ("the local interface, which every
// member shares"), and to the failover retry it is worth another attempt. All three readings are
// correct for their own question, which is exactly why there is no universal class.
//
// What it does is pin, per fact, the final behaviour of each subsystem that consumes it - retry,
// global member penalty, health, recovery - so that a future change to a shared predicate cannot
// silently move one of them without the others being considered.
//
// # Why the table is written twice
//
// The first half asserts the FACTS (adapter.IsCallerCancellation / IsOwnTeardown /
// IsResourceSuspended). The second half asserts the POLICIES that consume them
// (RetryThisFlow / PenalizeMemberGlobally). A change that made both halves agree by changing the
// expectations would be visible as a large diff here rather than as a one-line silence.

// factRow is one error and the answer each consumer must give for it.
type factRow struct {
	name string
	err  error

	// The facts.
	callerCancellation bool
	ownTeardown        bool
	policySuppression  bool

	// The policies.
	retry  bool
	global bool

	// terminalForTheFlow marks a row that is a REAL failure - neither "not measured" nor unknown -
	// whose correct answer is nevertheless "do not retry the flow and do not blame the member":
	// something on the path answered and then closed. It is a field rather than a list of row names
	// so that the same condition in its second spelling (syscall.ECONNRESET and the Winsock 10054
	// that Windows actually delivers) is covered by adding a row, not by editing an assertion.
	terminalForTheFlow bool
}

func factTable() []factRow {
	wrapped := fmt.Errorf("dial tcp 10.0.0.1:443: %w", syscall.ECONNREFUSED)
	joinedCancelled := errors.Join(errors.New("attempt 1"), context.Canceled)
	joinedClosed := errors.Join(errors.New("attempt 1"), net.ErrClosed)
	joinedSuspended := errors.Join(errors.New("attempt 1"), adapter.ErrResourceSuspended)
	return []factRow{
		// --- the three "the measurement never happened" conditions -----------------------------
		{name: "context.Canceled", err: context.Canceled, callerCancellation: true},
		{name: "net.ErrClosed", err: net.ErrClosed, ownTeardown: true},
		{name: "ErrResourceSuspended", err: adapter.ErrResourceSuspended, policySuppression: true},
		{name: "wrapped context.Canceled", err: fmt.Errorf("open connection: %w", context.Canceled), callerCancellation: true},
		{name: "multierror carrying context.Canceled", err: joinedCancelled, callerCancellation: true},
		{name: "multierror carrying net.ErrClosed", err: joinedClosed, ownTeardown: true},
		{name: "multierror carrying the suspended sentinel", err: joinedSuspended, policySuppression: true},

		// --- retryable path conditions ----------------------------------------------------------
		{name: "context.DeadlineExceeded", err: context.DeadlineExceeded, retry: true},
		{name: "os.ErrDeadlineExceeded", err: os.ErrDeadlineExceeded, retry: true},
		{name: "EHOSTUNREACH", err: syscall.EHOSTUNREACH, retry: true, global: true},
		{name: "ENETUNREACH", err: syscall.ENETUNREACH, retry: true, global: true},
		// The local interface is shared by every member, so the failover retry uses it but the
		// ledger must not blame the member for it. This is the divergence that proves a single
		// universal class cannot exist.
		{name: "EADDRNOTAVAIL", err: syscall.EADDRNOTAVAIL, retry: true},
		{name: "ENETDOWN", err: syscall.ENETDOWN, retry: true},
		{name: "ETIMEDOUT", err: syscall.ETIMEDOUT, retry: true},
		{name: "ECONNREFUSED", err: syscall.ECONNREFUSED, retry: true, global: true},
		{name: "wrapped ECONNREFUSED", err: wrapped, retry: true, global: true},

		// --- the SAME conditions in the spelling Windows actually delivers -----------------------
		//
		// These rows are the reason this defect survived review, and they are not hypothetical. Go's
		// syscall package on Windows defines ENETUNREACH as 0x20000043 - 67 with the application-defined
		// bit set - while the Winsock error for the same condition is 10051, and net/fd_windows.go wraps
		// the raw ConnectEx errno with no translation. So on Windows a real "network unreachable" is
		// syscall.Errno(10051) and NEVER syscall.ENETUNREACH: every errors.Is comparison against the
		// POSIX constant was dead, and a kernel-unreachable path did not retry on another member while a
		// refused member was never demoted.
		//
		// The rows above could not catch that, because they inject the very constants the classifier
		// compared - and on Windows those two are the same number, so both sides agreed on a value
		// production never produces. A table that only ever feeds a classifier its own constants is a
		// test of the table.
		//
		// The numbers are written out rather than aliased so that a "cleanup" which deletes the Winsock
		// arm has to delete these rows to do it. They are the values from
		// https://learn.microsoft.com/en-us/windows/win32/winsock/windows-sockets-error-codes-2 and are
		// the same ones common/dialer/windows_socket_errors.go names.
		{name: "WSAENETUNREACH (10051)", err: syscall.Errno(10051), retry: true, global: true},
		{name: "WSAEHOSTUNREACH (10065)", err: syscall.Errno(10065), retry: true, global: true},
		{name: "WSAECONNREFUSED (10061)", err: syscall.Errno(10061), retry: true, global: true},
		{name: "WSAETIMEDOUT (10060)", err: syscall.Errno(10060), retry: true},
		// Retried but NOT blamed on the member: the local interface is shared by every member, which is
		// the same divergence the POSIX rows above document.
		{name: "WSAEADDRNOTAVAIL (10049)", err: syscall.Errno(10049), retry: true},
		{name: "WSAENETDOWN (10050)", err: syscall.Errno(10050), retry: true},
		// Wrapped and joined, because the standard library wraps these and a multi-error is how the
		// failover path actually combines attempt failures.
		{name: "wrapped WSAENETUNREACH", err: fmt.Errorf("dial tcp 10.0.0.1:443: %w", syscall.Errno(10051)), retry: true, global: true},
		{name: "joined WSAECONNREFUSED", err: errors.Join(errors.New("attempt 1"), syscall.Errno(10061)), retry: true, global: true},

		// --- measured and bad, but not evidence about the path ----------------------------------
		{name: "ECONNRESET", err: syscall.ECONNRESET, terminalForTheFlow: true},
		{name: "WSAECONNRESET (10054)", err: syscall.Errno(10054), terminalForTheFlow: true},
		{name: "io.EOF", err: io.EOF, terminalForTheFlow: true},

		// --- structured facts, when the protocol can prove them ---------------------------------
		// A valid SOCKS target reply is not a path failure even though its
		// wire error (ECONNREFUSED for a target refusal) would otherwise look
		// like one.
		{name: "target fact on ECONNREFUSED", err: adapter.WrapFailure(syscall.ECONNREFUSED, adapter.TargetFailureFacts()), terminalForTheFlow: true},
		// A first-hop dial/handshake failure is retryable and does implicate
		// this member's own path.
		{name: "path dial fact on deadline", err: adapter.WrapFailure(context.DeadlineExceeded, adapter.PathFailureFacts(adapter.FailureStageDial)), retry: true},
		{name: "path dial fact on ECONNREFUSED", err: adapter.WrapFailure(syscall.ECONNREFUSED, adapter.PathFailureFacts(adapter.FailureStageDial)), retry: true, global: true},
		// A proxy handshake failure is worth another member, but is not proof
		// this member's network is down.
		{name: "proxy handshake fact", err: adapter.WrapFailure(errors.New("proxy handshake rejected"), adapter.FailureFacts{Stage: adapter.FailureStageHandshake, Origin: adapter.FailureOriginProxy}), retry: true, terminalForTheFlow: true},
		{name: "caller fact on cancellation", err: adapter.WrapFailure(context.Canceled, adapter.FailureFacts{Stage: adapter.FailureStageDial, Origin: adapter.FailureOriginCaller}), callerCancellation: true},
		// A Local origin fact is this process's own problem (DNS policy,
		// permission, configuration). Both policies stay neutral, and like a
		// target fact it is a real failure that is neither "not measured" nor
		// the member's path.
		{
			name:               "local fact on DNS error",
			err:                adapter.WrapFailure(&net.DNSError{Err: "no such host", Name: "example.com"}, adapter.FailureFacts{Stage: adapter.FailureStageDial, Origin: adapter.FailureOriginLocal}),
			terminalForTheFlow: true,
		},
		{name: "path fact on cancellation", err: adapter.WrapFailure(context.Canceled, adapter.PathFailureFacts(adapter.FailureStageHandshake)), callerCancellation: true},
		{name: "path fact on own teardown", err: adapter.WrapFailure(net.ErrClosed, adapter.PathFailureFacts(adapter.FailureStageHandshake)), ownTeardown: true},
		{name: "data-stage path fact on EOF", err: adapter.WrapFailure(io.EOF, adapter.FailureFacts{Stage: adapter.FailureStageData, Origin: adapter.FailureOriginPath}), terminalForTheFlow: true},

		// --- not understood at all: every consumer must be conservative -------------------------
		{name: "nil", err: nil},
		{name: "unknown error", err: errors.New("something nobody has classified")},
	}
}

// TestFailureFactsAreClassifiedByBehaviour is the fact half.
func TestFailureFactsAreClassifiedByBehaviour(t *testing.T) {
	for _, row := range factTable() {
		t.Run(row.name, func(t *testing.T) {
			require.Equal(t, row.callerCancellation, adapter.IsCallerCancellation(row.err),
				"IsCallerCancellation(%v)", row.err)
			require.Equal(t, row.ownTeardown, adapter.IsOwnTeardown(row.err),
				"IsOwnTeardown(%v)", row.err)
			require.Equal(t, row.policySuppression, adapter.IsResourceSuspended(row.err),
				"IsResourceSuspended(%v)", row.err)
			// The three facts are disjoint by construction. An error that satisfied two of them
			// would make "which subsystem ended this?" unanswerable, which is the collapse this
			// whole file exists to prevent.
			satisfied := 0
			for _, fact := range []bool{row.callerCancellation, row.ownTeardown, row.policySuppression} {
				if fact {
					satisfied++
				}
			}
			require.LessOrEqual(t, satisfied, 1, "the facts are not disjoint for %v", row.err)
		})
	}
}

// TestFailureFactsDriveEachPolicyWithItsOwnAnswer is the policy half.
//
// The two policies are asserted separately, and a row may legitimately disagree between them - that
// disagreement is the point of §5.2 and is what the table documents rather than removes.
func TestFailureFactsDriveEachPolicyWithItsOwnAnswer(t *testing.T) {
	member := &penaltyTestMember{tag: "node", outboundType: "vless"}
	for _, row := range factTable() {
		t.Run(row.name, func(t *testing.T) {
			require.Equal(t, row.retry, RetryThisFlow(row.err),
				"RetryThisFlow(%v): the flow-level decision changed", row.err)
			require.Equal(t, row.global, PenalizeMemberGlobally(member, row.err),
				"PenalizeMemberGlobally(%v): the member-level decision changed", row.err)
		})
	}
}

// TestTheFactsCoverTheWholeCancellationFamily is the property the other two halves are checked
// against: every row that is "not a fact about the node" is recognised as one of the three, and every
// row that IS a fact about the node is recognised as none of them.
//
// It is the assertion that would fail if a new sentinel were added without being classified, which is
// how a cancellation quietly becomes a node failure again.
func TestTheFactsCoverTheWholeCancellationFamily(t *testing.T) {
	for _, row := range factTable() {
		notMeasured := adapter.IsCallerCancellation(row.err) ||
			adapter.IsOwnTeardown(row.err) ||
			adapter.IsResourceSuspended(row.err)
		// A nil error is "no failure", not "not measured"; the unknown error is deliberately
		// unclassified and must be treated as a real failure by the health layer's default branch.
		isNoFailure := row.err == nil
		isUnknown := row.name == "unknown error"
		if isNoFailure || isUnknown {
			require.False(t, notMeasured, "%s must not be classified as 'not measured'", row.name)
			continue
		}
		require.Equal(t, !(row.retry || row.global || row.terminalForTheFlow),
			notMeasured, "%s: the cancellation family and the path-failure family disagree", row.name)
	}
}

// penaltyTestMember is the minimum adapter.Outbound PenalizeMemberGlobally needs: a tag and a type,
// because the member's KIND is what decides whether an errno describes the destination or the member's
// own first hop.
type penaltyTestMember struct {
	adapter.Outbound
	tag          string
	outboundType string
}

func (m *penaltyTestMember) Type() string { return m.outboundType }
func (m *penaltyTestMember) Tag() string  { return m.tag }

// TestADestinationDialIsNeverBlamedOnTheMember pins the one structural input the penalty classifier
// has. It is here rather than in the table because it is a property of the MEMBER, not of the error:
// the same errno must produce two different answers for a direct member and a proxying one, and that
// pair is the clearest statement of why §5.2 forbids a universal class.
func TestADestinationDialIsNeverBlamedOnTheMember(t *testing.T) {
	proxying := &penaltyTestMember{tag: "proxy", outboundType: "vless"}
	direct := &penaltyTestMember{tag: "direct", outboundType: "direct"}
	block := &penaltyTestMember{tag: "block", outboundType: "block"}

	for _, err := range []error{syscall.ECONNREFUSED, syscall.EHOSTUNREACH, syscall.ENETUNREACH} {
		require.True(t, PenalizeMemberGlobally(proxying, err),
			"a proxying member's first hop refused: %v", err)
		require.False(t, PenalizeMemberGlobally(direct, err),
			"a direct member's refusal describes the DESTINATION, not the member: %v", err)
		require.False(t, PenalizeMemberGlobally(block, err),
			"a block member's refusal describes the rule, not a member: %v", err)
	}
}

// TestADestinationDialVetoesEvenAPathFact pins the order of the two structural answers: a direct
// dial site has no member endpoint for a Path fact to describe, so the destination-dial veto runs
// before the fact policy. Without this, a future protocol that attached a Path fact to a direct
// dial would bring the nested-direct-leaf bug back through the fact door.
func TestADestinationDialVetoesEvenAPathFact(t *testing.T) {
	direct := &penaltyTestMember{tag: "direct", outboundType: "direct"}
	pathFact := adapter.WrapFailure(syscall.ECONNREFUSED, adapter.PathFailureFacts(adapter.FailureStageDial))
	require.False(t, PenalizeMemberGlobally(direct, pathFact),
		"a direct dial is the destination connection; its dial site is not a member endpoint")
}
