package trusttunnel

// H3-08: holder / offer / multi-generation drain under pressure.
//
// The existing cases prove the state machine one move at a time (residency_test) and prove that Close
// releases active streams (owner_stress_test). Neither shows that repeated generation boundaries under
// CONCURRENT demands leave nothing behind: a session retired while streams are attached must drain to
// zero, demands that race a boundary must either win the new generation or fail cleanly - never hang -
// and the session count must follow the number of generations, not the number of demands.
//
// The counters asserted here are the transport's own residency ledger, so this is not a second opinion
// about the state: Draining is incremented where a session is detached and decremented where its close
// body runs; Terminated is the lifetime release count.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGenerationsDrainUnderConcurrentDemands(t *testing.T) {
	const (
		demanders   = 8
		generations = 8
	)

	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			var created atomic.Int64
			client := newSharedOfferClient(t, protocol, func(context.Context) (sessionConn, error) {
				created.Add(1)
				return newFakeSession(), nil
			})
			ctx := testContext(t)

			// Workers dial continuously while the test retires generations, so demands really do race
			// boundaries instead of finishing before the first one.
			stop := make(chan struct{})
			var (
				demandersDone sync.WaitGroup
				openedAccess  sync.Mutex
				opened        []*streamConn
				dialled       atomic.Int64
				failed        atomic.Int64
			)
			for worker := 0; worker < demanders; worker++ {
				demandersDone.Add(1)
				go func() {
					defer demandersDone.Done()
					for {
						select {
						case <-stop:
							return
						default:
						}
						conn, err := client.DialContext(ctx, holdDestination())
						if err != nil {
							// A demand may lose a boundary. It must not hang, and it must not leak a
							// half-open stream; the retirement path closes what it detached.
							failed.Add(1)
							continue
						}
						dialled.Add(1)
						openedAccess.Lock()
						opened = append(opened, conn.(*streamConn))
						openedAccess.Unlock()
					}
				}()
			}

			// Sample the drain WHILE the generations are being retired: asserting only the final zero
			// would pass even if the retirement never incremented the draining count (a session that is
			// simply released looks the same at the end). The review measured exactly that with
			// noteRetired removed, so the live sample is the discriminating half of this case.
			var observedDraining uint64
			for generation := 0; generation < generations; generation++ {
				time.Sleep(3 * time.Millisecond)
				client.RetireSuspect()
				if draining := client.ResidencyLedger().Draining; draining > observedDraining {
					observedDraining = draining
				}
			}
			close(stop)
			demandersDone.Wait()
			require.Greater(t, observedDraining, uint64(0),
				"a retired generation that still carries streams must be counted as draining while it runs")

			openedAccess.Lock()
			for _, conn := range opened {
				_ = conn.Close()
			}
			openedAccess.Unlock()
			client.RetireSuspect()

			require.Eventually(t, func() bool {
				ledger := client.ResidencyLedger()
				return ledger.Draining == 0 && ledger.Live() == 0
			}, 5*time.Second, 10*time.Millisecond,
				"every generation must drain to zero once its streams close: %+v", client.ResidencyLedger())

			ledger := client.ResidencyLedger()
			require.True(t, ledger.Answered)
			require.True(t, ledger.Exact)
			require.Zero(t, ledger.Active)
			require.Zero(t, ledger.Idle)
			require.Zero(t, ledger.Draining)
			require.GreaterOrEqual(t, dialled.Load(), int64(1), "the storm must have opened streams")

			// The session count follows the GENERATIONS (one per retired boundary, plus the final one),
			// not the number of demands. A leak here is a session per demand - the shape a holder bug
			// produces under pressure.
			require.GreaterOrEqual(t, created.Load(), int64(2),
				"retiring %d generations must have replaced the session at least once", generations)
			require.LessOrEqual(t, created.Load(), int64(generations+3),
				"one session per generation, not one per demand: created=%d dialled=%d",
				created.Load(), dialled.Load())
			require.GreaterOrEqual(t, ledger.Terminated, uint64(created.Load()),
				"every created session is released exactly once: terminated=%d created=%d",
				ledger.Terminated, created.Load())

			t.Logf("%s: dialled=%d failed=%d created=%d terminated=%d draining=0",
				protocol, dialled.Load(), failed.Load(), created.Load(), ledger.Terminated)
		})
	}
}
