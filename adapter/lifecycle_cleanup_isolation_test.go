package adapter

// A cleanup that panics must not abort the rest of the close drain.
//
// # The defect this pins
//
// The drain loop called each cleanup directly. A panic unwound through the loop, so every cleanup
// later in reverse-registration order was skipped, `closeErr`/`scopeClosed` were never published,
// and the panic reached Box.Close - which recovered it into "panic during close" only AFTER the
// scope had already stopped. The resource owned by a later cleanup (the Box's catalog store is the
// concrete one) was therefore never released, and the error that explained the panic was all the
// caller ever saw.
//
// # The shape after the fix
//
// Each cleanup is isolated: one panic is recovered, recorded with its position and name, converted
// into the same "panic during close: ..." error Box.Close used to report, and aggregated with the
// other cleanups' errors. The drain finishes, the scope becomes scopeClosed, and a later cleanup
// still runs.

import (
	"context"
	"sync"
	"testing"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/stretchr/testify/require"
)

// TestCleanupPanicIsIsolatedAndAggregated is the red-to-green case: a panicking cleanup, a
// later cleanup that records whether it ran, and a cleanup that returns an error. Before the fix
// the drain stopped at the panic; after it, all three run in reverse registration order and the
// panic and the error are both visible in the result.
func TestCleanupPanicIsIsolatedAndAggregated(t *testing.T) {
	logger := &lateCleanupLogger{}
	scope := NewScope(context.Background(), logger)

	var (
		access sync.Mutex
		order  []string
	)
	record := func(name string) {
		access.Lock()
		order = append(order, name)
		access.Unlock()
	}
	cleanupError := E.New("the erroring cleanup failed")

	// Forward registration order, so the drain runs these in reverse: panic, error, then the
	// cleanup that must prove the drain kept going.
	scope.AddNamed("close later", func() error {
		record("close later")
		return nil
	})
	scope.AddNamed("close erroring", func() error {
		record("close erroring")
		return cleanupError
	})
	scope.AddNamed("close panicking", func() error {
		record("close panicking")
		panic("cleanup exploded")
	})

	closeErr := scope.Close()
	require.Error(t, closeErr)
	require.ErrorContains(t, closeErr, "panic during close: cleanup exploded",
		"the panic must stay visible in the close result")
	require.ErrorIs(t, closeErr, cleanupError,
		"a cleanup error after the panic must still be aggregated, not swallowed")

	require.Equal(t, []string{"close panicking", "close erroring", "close later"}, order,
		"every cleanup must run exactly once, in reverse registration order, despite the panic")

	// The panic must be recorded, not only returned: the log line names the drain position and the
	// registered cleanup, which is what makes a field report of a partially broken close actionable.
	require.Contains(t, logger.captured(),
		"cleanup 1/3 (close panicking) panicked during close: cleanup exploded",
		"the recovered panic was not logged with its position and cleanup name")

	// closeErr is final and the scope is closed: a repeated Close returns the same aggregate and
	// must not re-run the queue.
	secondErr := scope.Close()
	require.ErrorContains(t, secondErr, "panic during close: cleanup exploded")
	require.ErrorIs(t, secondErr, cleanupError)
	require.Equal(t, []string{"close panicking", "close erroring", "close later"}, order,
		"a repeated Close re-ran the cleanup queue")
}
