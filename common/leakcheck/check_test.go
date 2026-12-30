package leakcheck

import (
	"bytes"
	"sync"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

// A close that never returns must not stay silent: WatchClose reports the shutdown timeout
// itself, with the stacks captured at the deadline, before Finish can be reached.
func TestWatchCloseReportsBoundedTimeout(t *testing.T) {
	t.Parallel()
	reported := make(chan Result, 1)
	check := new(Check)
	check.Start(func() func(Result) {
		return func(result Result) {
			reported <- result
		}
	})
	configuration := []byte(`{"marker":"closing-document"}`)
	check.Configuration = configuration

	started := time.Now()
	stop := check.WatchClose()
	defer stop()

	select {
	case result := <-reported:
		if result.Reason != ReasonCloseTimeout {
			t.Fatalf("reason = %q, want %q", result.Reason, ReasonCloseTimeout)
		}
		if result.Session == 0 || result.StartedAt.IsZero() || result.ClosingAt.IsZero() || result.CheckedAt.IsZero() {
			t.Fatalf("incomplete timeout identity: %+v", result)
		}
		if result.CheckedAt.Sub(result.ClosingAt) < time.Second {
			t.Fatalf("reported after %v, before the bounded close wait", result.CheckedAt.Sub(result.ClosingAt))
		}
		if !bytes.Equal(result.Configuration, configuration) {
			t.Fatalf("configuration = %q, want %q", result.Configuration, configuration)
		}
		if !bytes.Contains(result.Stacks, []byte("TestWatchCloseReportsBoundedTimeout")) {
			t.Fatalf("timeout stacks do not identify the blocked test goroutine:\n%s", result.Stacks)
		}
		if result.LeakedGoroutines != 0 {
			t.Fatalf("close timeout was mislabeled as %d leaked goroutines", result.LeakedGoroutines)
		}
		if elapsed := time.Since(started); elapsed > C.StopTimeout+2*time.Second {
			t.Fatalf("timeout report took %v", elapsed)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("WatchClose did not report a blocked close after its bounded wait")
	}
	select {
	case extra := <-reported:
		t.Fatalf("WatchClose reported more than once: %+v", extra)
	default:
	}
}

func newCloseTestCheck(t *testing.T, capacity int) (*Check, <-chan Result) {
	t.Helper()
	reported := make(chan Result, capacity)
	check := new(Check)
	check.Start(func() func(Result) {
		return func(result Result) {
			reported <- result
		}
	})
	return check, reported
}

func currentObservation(t *testing.T, check *Check) *closeObservation {
	t.Helper()
	check.mu.Lock()
	defer check.mu.Unlock()
	if check.watch == nil {
		t.Fatal("no active close observation")
	}
	return check.watch
}

type observationState struct {
	active    int
	fired     bool
	cancelled bool
	hasTimer  bool
	current   bool
	session   uint64
}

func observationSnapshot(check *Check, observation *closeObservation) observationState {
	check.mu.Lock()
	defer check.mu.Unlock()
	return observationState{
		active:    observation.active,
		fired:     observation.fired,
		cancelled: observation.cancelled,
		hasTimer:  observation.timer != nil,
		current:   check.watch == observation,
		session:   check.session,
	}
}

// fireCloseForTest drives the exact deadline transition after disarming the real timer, so
// ordering and duplicate assertions below do not depend on wall-clock scheduling.
func fireCloseForTest(t *testing.T, check *Check, observation *closeObservation) {
	t.Helper()
	check.mu.Lock()
	if observation.timer != nil {
		observation.timer.Stop()
		observation.timer = nil
	}
	check.mu.Unlock()
	check.closeTimeout(observation)
}

func requireNoReport(t *testing.T, reported <-chan Result) {
	t.Helper()
	select {
	case result := <-reported:
		t.Fatalf("unexpected report: %+v", result)
	case <-time.After(25 * time.Millisecond):
	}
}

// Either entry order is possible: outer Close and the service's inner teardown use different
// locks. In both orders the inner holder may finish first, but the outer holder must keep the
// observation and its timer alive until it is the last claim released.
func TestWatchCloseOverlapKeepsOuterObservation(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		outerFirst bool
	}{
		{name: "inner-first"},
		{name: "outer-first", outerFirst: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			check, reported := newCloseTestCheck(t, 2)
			var inner, outer func()
			if testCase.outerFirst {
				outer = check.WatchClose()
				inner = check.WatchClose()
			} else {
				inner = check.WatchClose()
				outer = check.WatchClose()
			}
			observation := currentObservation(t, check)
			if state := observationSnapshot(check, observation); state.active != 2 || !state.hasTimer || state.fired {
				t.Fatalf("two holders did not share one armed observation: %+v", state)
			}
			inner()
			if state := observationSnapshot(check, observation); state.active != 1 || !state.hasTimer || state.fired || !state.current {
				t.Fatalf("inner completion stopped the outer observation: %+v", state)
			}
			requireNoReport(t, reported)

			// The outer holder remains blocked past the deadline: it must still report.
			fireCloseForTest(t, check, observation)
			result := <-reported
			if result.Reason != ReasonCloseTimeout || result.Session != observation.session {
				t.Fatalf("outer timeout report = %+v", result)
			}
			if state := observationSnapshot(check, observation); !state.fired || state.active != 1 {
				t.Fatalf("timeout did not preserve outer holder state: %+v", state)
			}
			outer()
			if state := observationSnapshot(check, observation); state.active != 0 || !state.fired {
				t.Fatalf("outer release lost fired state: %+v", state)
			}
			requireNoReport(t, reported)
		})
	}
}

func TestFinishAndTimeoutInterleavings(t *testing.T) {
	t.Run("finish-before-timeout-keeps-active-observation", func(t *testing.T) {
		check, reported := newCloseTestCheck(t, 2)
		stop := check.WatchClose()
		observation := currentObservation(t, check)
		check.Finish(ReasonStop)
		if state := observationSnapshot(check, observation); state.active != 1 || !state.hasTimer || state.fired || state.current || state.session != 0 {
			t.Fatalf("Finish disarmed active observation: %+v", state)
		}
		fireCloseForTest(t, check, observation)
		if result := <-reported; result.Reason != ReasonCloseTimeout {
			t.Fatalf("report after Finish = %+v", result)
		}
		stop()
		requireNoReport(t, reported)
	})

	t.Run("timeout-before-finish-is-not-duplicated", func(t *testing.T) {
		check, reported := newCloseTestCheck(t, 2)
		stop := check.WatchClose()
		observation := currentObservation(t, check)
		fireCloseForTest(t, check, observation)
		if result := <-reported; result.Reason != ReasonCloseTimeout {
			t.Fatalf("report = %+v", result)
		}
		check.Finish(ReasonStop)
		check.closeTimeout(observation)
		stop()
		requireNoReport(t, reported)
	})
}

func TestOldCloseClaimCannotClearNewSession(t *testing.T) {
	check, firstReported := newCloseTestCheck(t, 2)
	oldStop := check.WatchClose()
	oldObservation := currentObservation(t, check)
	check.Finish(ReasonStop)

	// A new session starts before the old holder's stop closure runs.
	second := make(chan Result, 2)
	check.Start(func() func(Result) {
		return func(result Result) { second <- result }
	})
	newStop := check.WatchClose()
	newObservation := currentObservation(t, check)
	if newObservation == oldObservation {
		t.Fatal("new session reused the old close token")
	}
	oldStop()
	if state := observationSnapshot(check, oldObservation); state.active != 0 || state.hasTimer || state.fired {
		t.Fatalf("old claim remained active after its own release: %+v", state)
	}
	if state := observationSnapshot(check, newObservation); state.active != 1 || !state.hasTimer || state.fired || !state.current || state.session == oldObservation.session {
		t.Fatalf("old release modified the new session observation: %+v", state)
	}
	fireCloseForTest(t, check, newObservation)
	if result := <-second; result.Reason != ReasonCloseTimeout || result.Session != newObservation.session {
		t.Fatalf("new session report = %+v", result)
	}
	newStop()
	requireNoReport(t, firstReported)
	requireNoReport(t, second)
}

func TestWatchCloseConcurrentHoldersProduceOneTimeout(t *testing.T) {
	check, reported := newCloseTestCheck(t, 32)
	const holders = 32
	stops := make([]func(), holders)
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := range stops {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-start
			stops[index] = check.WatchClose()
		}(index)
	}
	close(start)
	group.Wait()
	observation := currentObservation(t, check)
	if state := observationSnapshot(check, observation); state.active != holders || !state.hasTimer || state.fired {
		t.Fatalf("concurrent claims not reference-counted: %+v", state)
	}
	// Disarm the real timer, then race the deadline entry itself. Only one callback may report.
	check.mu.Lock()
	observation.timer.Stop()
	observation.timer = nil
	check.mu.Unlock()
	var fires sync.WaitGroup
	for range 8 {
		fires.Add(1)
		go func() {
			defer fires.Done()
			check.closeTimeout(observation)
		}()
	}
	fires.Wait()
	if result := <-reported; result.Reason != ReasonCloseTimeout {
		t.Fatalf("concurrent timeout report = %+v", result)
	}
	for _, stop := range stops {
		group.Add(1)
		go func(stop func()) {
			defer group.Done()
			stop()
		}(stop)
	}
	group.Wait()
	if state := observationSnapshot(check, observation); state.active != 0 || !state.fired || !state.current {
		t.Fatalf("fired observation did not latch after last release: %+v", state)
	}
	late := check.WatchClose()
	late()
	if state := observationSnapshot(check, observation); state.active != 0 {
		t.Fatalf("late WatchClose joined a fired observation: %+v", state)
	}
	requireNoReport(t, reported)
}
