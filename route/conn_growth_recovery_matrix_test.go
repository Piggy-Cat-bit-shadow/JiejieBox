package route

import (
	"bytes"
	"fmt"
	"io"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

// TestGrowthRefusedUnderPressureCanRecoverInsideTheSameCopy covers the recovery half at the
// real route copy seam: a grown-buffer admission is refused while Critical, the copy stays alive
// on the small buffer, pressure returns to Normal, and the SAME direction re-asks at its next
// bounded growth milestone and actually receives a grown ReadWaiter geometry. The permit then
// returns when that copy ends; no second flow or retry goroutine is involved.
func TestGrowthRefusedUnderPressureRecoveryInsideTheSameCopy(t *testing.T) {
	var level atomic.Uint32
	level.Store(uint32(resourceguard.LevelCritical))
	budget := resourceguard.NewGrowthBudget(resourceguard.DefaultGrowthConfig(), func() resourceguard.Level {
		return resourceguard.Level(level.Load())
	})
	fixture := newQuietRelayFixture(t, budget, 0, true)
	conn := newRelayProbePair(t, true)
	fixture.start(t, conn, "growth-recovery.example")

	const payloadSize = 4 << 20
	payload := bytes.Repeat([]byte{0x4A}, payloadSize)
	written := make(chan error, 1)
	go func() {
		n, err := conn.app.Write(payload)
		if err == nil && n != len(payload) {
			err = io.ErrShortWrite
		}
		written <- err
	}()
	drained := make(chan error, 1)
	go func() {
		buffer := make([]byte, 64<<10)
		total := 0
		for total < payloadSize {
			n, err := conn.peer.Read(buffer)
			if !bytes.Equal(buffer[:n], payload[total:total+n]) {
				drained <- fmt.Errorf("payload mismatch at %d", total)
				return
			}
			total += n
			if err != nil {
				drained <- fmt.Errorf("after %d bytes: %w", total, err)
				return
			}
			// Pace the draining end so the copy remains alive across the recovery milestone.
			time.Sleep(time.Millisecond)
		}
		drained <- nil
	}()

	require.Eventually(t, func() bool { return budget.Stats().Refused >= 1 },
		30*time.Second, time.Millisecond, "Critical never refused the first growth attempt")
	require.False(t, conn.inbound.grownReads(), "Critical must keep the direction on the small buffer")

	// Recovery while the copy is still in flight. Its next milestone asks again through the
	// same production copy loop and GrowthBoundary seam.
	level.Store(uint32(resourceguard.LevelNormal))
	select {
	case err := <-written:
		require.NoError(t, err, "the writer ended while the copy was under pressure")
	case <-time.After(30 * time.Second):
		t.Fatal("the paced writer never finished after recovery")
	}
	select {
	case err := <-drained:
		require.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the drain never finished after recovery")
	}
	require.True(t, conn.inbound.grownReads(),
		"the same direction must grow after pressure returns and it re-asks at the next milestone")
	require.Equal(t, 1, budget.Stats().InUse, "grown direction owns its permit before EOF")
	// The upload copy is still waiting for more input. Give it EOF through the real TCP
	// half-close so it returns and executes its normal growth-permit release path.
	require.NoError(t, conn.app.(interface{ CloseWrite() error }).CloseWrite())
	require.Eventually(t, func() bool { return budget.Stats().InUse == 0 },
		30*time.Second, time.Millisecond, "the recovered direction did not return its growth permit")
	stats := budget.Stats()
	require.GreaterOrEqual(t, stats.Refused, uint64(1))
	require.GreaterOrEqual(t, stats.Granted, uint64(1))
	require.Zero(t, stats.DoubleReleases)
	require.Equal(t, stats.Granted, stats.Released)
	require.NoError(t, conn.peer.SetReadDeadline(time.Now().Add(time.Second)))
	_, err := conn.peer.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
}
