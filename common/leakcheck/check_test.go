package leakcheck

import (
	"bytes"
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
