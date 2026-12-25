package oomkiller

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

var memoryDirectorGateBenchmarkResult bool

// newMemoryDirectorGateTestTimer is the minimal timer the gate reads. It is enough for every
// gate branch: no scheduler, poll, owner or diagnostics observer is involved.
func newMemoryDirectorGateTestTimer(now time.Time) *adaptiveTimer {
	timer := &adaptiveTimer{lastRelease: now.Add(-time.Hour)}
	timer.policyMode = policyModeNetworkExtension
	timer.idleCooldownUntil = now.Add(2 * time.Minute)
	return timer
}

type memoryDirectorGateCase struct {
	name      string
	state     pressureState
	triggered bool
	allowCont bool
	prepare   func(*adaptiveTimer)
	want      bool
}

func memoryDirectorGateAllocationCases(now time.Time) []memoryDirectorGateCase {
	return []memoryDirectorGateCase{
		{name: "armed-allowed", state: pressureStateArmed, want: true},
		{name: "normal-blocked", state: pressureStateNormal},
		{name: "policy-limit", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.policyMode = policyModeMemoryLimit
		}},
		{name: "trigger-edge", state: pressureStateTriggered, triggered: true},
		{name: "queue-busy", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.pendingReclaim = &reclaimRequest{}
		}},
		{name: "other-inflight", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.crisisInFlight = true
		}},
		{name: "post-close", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.postCloseRequested = true
		}},
		{name: "release-interval", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.lastRelease = now
		}},
		{name: "cooldown-block", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.memoryDirectorCrisisCompleted = true
			timer.memoryDirectorCrisisBaselineValid = true
			timer.memoryDirectorCrisisCooldownUntil = now.Add(time.Minute)
		}},
		{name: "allow", state: pressureStateTriggered, want: true},
		{name: "allow-cooldown-rebound", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.memoryDirectorCrisisCompleted = true
			timer.memoryDirectorCrisisBaselineValid = true
			timer.memoryDirectorCrisisRebound = true
			timer.memoryDirectorCrisisCooldownUntil = now.Add(time.Minute)
		}, want: true},
	}
}

// BenchmarkMemoryDirectorGateWithoutDiagnostics is the off-state cost of the ONE candidate-offer
// gate. With diagnostics off the callers pass attempt == nil on every poll (including the lazy
// detail precheck that may call it twice); the gate must then be pure predicates with no detail
// text built. Sub-benchmarks cover the normal early blocker and every later/allow path so a
// regression that reintroduces an eager fmt/time formatting in any branch is visible.
func BenchmarkMemoryDirectorGateWithoutDiagnostics(b *testing.B) {
	now := time.Unix(1700000000, 0).UTC()
	for _, testCase := range memoryDirectorGateAllocationCases(now) {
		b.Run(testCase.name, func(b *testing.B) {
			timer := newMemoryDirectorGateTestTimer(now)
			if testCase.prepare != nil {
				testCase.prepare(timer)
			}
			if allowed := timer.memoryDirectorGateEvaluateLocked(testCase.state, testCase.triggered, now, testCase.allowCont, nil); allowed != testCase.want {
				b.Fatalf("gate result = %t, want %t", allowed, testCase.want)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				memoryDirectorGateBenchmarkResult = timer.memoryDirectorGateEvaluateLocked(testCase.state, testCase.triggered, now, testCase.allowCont, nil)
			}
		})
	}
}

// TestMemoryDirectorGateWithoutDiagnosticsDoesNotAllocate pins the hot path: every gate branch
// with attempt == nil (diagnostics off) must be allocation-free. The condition() closure skipped
// its append before the fix, but Go evaluates its detail argument first, so every branch still
// allocated policyMode/state strings, fmt.Sprintf buffers and time formatting results.
func TestMemoryDirectorGateWithoutDiagnosticsDoesNotAllocate(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	for _, testCase := range memoryDirectorGateAllocationCases(now) {
		t.Run(testCase.name, func(t *testing.T) {
			timer := newMemoryDirectorGateTestTimer(now)
			if testCase.prepare != nil {
				testCase.prepare(timer)
			}
			allocs := testing.AllocsPerRun(1000, func() {
				allowed := timer.memoryDirectorGateEvaluateLocked(testCase.state, testCase.triggered, now, testCase.allowCont, nil)
				if allowed != testCase.want {
					t.Fatalf("gate result = %t, want %t", allowed, testCase.want)
				}
			})
			require.Zero(t, allocs, "diagnostics-off gate must not allocate in branch %q", testCase.name)
		})
	}
}

// TestMemoryDirectorGateDiagnosticsOnKeepsConditionTextAndOrder pins the recording path against
// the pre-fix golden text (diagoff-gate-golden-before.log): the same condition names, order,
// Evaluated/Blocked pattern, blocked-by and exact details for every branch. Moving the detail
// construction under record == true must not change what diagnostics report.
func TestMemoryDirectorGateDiagnosticsOnKeepsConditionTextAndOrder(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()

	t.Run("allow-all-details", func(t *testing.T) {
		timer := newMemoryDirectorGateTestTimer(now)
		var attempt MemoryDiagnosticGateAttempt
		require.True(t, timer.memoryDirectorGateEvaluateLocked(pressureStateTriggered, false, now, false, &attempt))
		require.True(t, attempt.Allowed)
		require.Empty(t, attempt.BlockedBy)
		require.Len(t, attempt.Conditions, len(memoryDirectorGateConditionNames))
		wantDetails := []string{
			"policyMode=network_extension",
			"state=triggered",
			"triggered=false",
			"pendingReclaim=false inFlightReclaim=none",
			"crisis=false pressure=false idle=false postClose=false",
			"requested=false resume=false lateObservations=0",
			"elapsed=1h0m0s required=1s",
			"crisisCooldownUntil=0001-01-01T00:00:00Z remaining=-2562047h47m16.854775808s (no active crisis cooldown; exception not evaluated); legacyIdleCooldownUntil=2023-11-14T22:15:20Z legacyIdleCooldownIgnored=true",
		}
		for index, condition := range attempt.Conditions {
			require.Equal(t, memoryDirectorGateConditionNames[index], condition.Name)
			require.True(t, condition.Evaluated)
			require.False(t, condition.Blocked)
			require.Equal(t, wantDetails[index], condition.Detail)
		}
	})

	blocked := []struct {
		name      string
		state     pressureState
		triggered bool
		prepare   func(*adaptiveTimer)
		detail    string
	}{
		{name: "policy-block", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.policyMode = policyModeMemoryLimit
		}, detail: "policyMode=memory_limit"},
		{name: "state-normal", state: pressureStateNormal, detail: "state=normal"},
		{name: "trigger-edge", state: pressureStateTriggered, triggered: true, detail: "triggered=true (this poll is the Triggered edge; the crisis pass owns it)"},
		{name: "queue-busy", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.pendingReclaim = &reclaimRequest{}
			timer.inFlightReclaim = reclaimIdle
		}, detail: "pendingReclaim=true inFlightReclaim=idle"},
		{name: "other-inflight", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.crisisInFlight = true
			timer.pressureInFlight = true
			timer.idleInFlight = true
			timer.postCloseInFlight = true
		}, detail: "crisis=true pressure=true idle=true postClose=true"},
		{name: "post-close", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.postCloseRequested = true
			timer.postCloseResume = &postCloseContinuation{}
			timer.postCloseLateObservations = make([]postCloseLateObservation, 2)
		}, detail: "requested=true resume=true lateObservations=2"},
		{name: "release-interval", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.lastRelease = now.Add(-100 * time.Millisecond)
		}, detail: "elapsed=100ms required=1s"},
		{name: "cooldown-block", state: pressureStateTriggered, prepare: func(timer *adaptiveTimer) {
			timer.memoryDirectorCrisisCompleted = true
			timer.memoryDirectorCrisisBaselineValid = true
			timer.memoryDirectorCrisisCooldownUntil = now.Add(time.Minute)
		}, detail: "crisisCooldownUntil=2023-11-14T22:14:20Z remaining=1m0s crisisCooldownActive=true crisisRebound=false allowReceiptContinuation=false receiptContinuation=false legacyIdleCooldownUntil=2023-11-14T22:15:20Z legacyIdleCooldownIgnored=true"},
	}
	for _, testCase := range blocked {
		t.Run(testCase.name, func(t *testing.T) {
			timer := newMemoryDirectorGateTestTimer(now)
			if testCase.prepare != nil {
				testCase.prepare(timer)
			}
			var attempt MemoryDiagnosticGateAttempt
			require.False(t, timer.memoryDirectorGateEvaluateLocked(testCase.state, testCase.triggered, now, false, &attempt))
			require.False(t, attempt.Allowed)
			require.NotEmpty(t, attempt.BlockedBy)
			require.Len(t, attempt.Conditions, len(memoryDirectorGateConditionNames))
			blockedIndex := -1
			for index, condition := range attempt.Conditions {
				if condition.Name == attempt.BlockedBy {
					blockedIndex = index
					break
				}
			}
			require.NotEqual(t, -1, blockedIndex)
			require.Equal(t, memoryDirectorGateConditionNames[blockedIndex], attempt.BlockedBy)
			require.True(t, attempt.Conditions[blockedIndex].Evaluated)
			require.True(t, attempt.Conditions[blockedIndex].Blocked)
			require.Equal(t, testCase.detail, attempt.Conditions[blockedIndex].Detail)
			requireAfterBlockerNotEvaluated(t, attempt.Conditions, blockedIndex)
			// The nil-attempt form must return the same decision as the recording form.
			require.False(t, timer.memoryDirectorGateEvaluateLocked(testCase.state, testCase.triggered, now, false, nil))
		})
	}

	t.Run("cooldown-rebound-and-receipt", func(t *testing.T) {
		for _, continuation := range []bool{false, true} {
			timer := newMemoryDirectorGateTestTimer(now)
			timer.memoryDirectorCrisisCompleted = true
			timer.memoryDirectorCrisisBaselineValid = true
			timer.memoryDirectorCrisisRebound = !continuation
			timer.memoryDirectorCrisisCooldownUntil = now.Add(time.Minute)
			var attempt MemoryDiagnosticGateAttempt
			require.True(t, timer.memoryDirectorGateEvaluateLocked(pressureStateTriggered, false, now, continuation, &attempt))
			require.True(t, attempt.Allowed)
			require.True(t, attempt.CooldownExceptionChecked)
			require.True(t, attempt.SameCrisisCooldown)
			require.Equal(t, !continuation, attempt.CrisisRebound)
			require.Equal(t, continuation, attempt.ReceiptContinuation)
			last := attempt.Conditions[len(attempt.Conditions)-1]
			require.Equal(t, "idle-cooldown-elapsed-or-exception", last.Name)
			require.True(t, last.Evaluated)
			require.False(t, last.Blocked)
			if continuation {
				require.Equal(t, "crisisCooldownUntil=2023-11-14T22:14:20Z remaining=1m0s crisisCooldownActive=true crisisRebound=false allowReceiptContinuation=true receiptContinuation=true legacyIdleCooldownUntil=2023-11-14T22:15:20Z legacyIdleCooldownIgnored=true", last.Detail)
			} else {
				require.Equal(t, "crisisCooldownUntil=2023-11-14T22:14:20Z remaining=1m0s crisisCooldownActive=true crisisRebound=true allowReceiptContinuation=false receiptContinuation=false legacyIdleCooldownUntil=2023-11-14T22:15:20Z legacyIdleCooldownIgnored=true", last.Detail)
			}
		}
	})
}
