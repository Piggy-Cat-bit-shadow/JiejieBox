package adapter

import (
	"context"
	"encoding/binary"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	singlogger "github.com/sagernet/sing/common/logger"
	"github.com/stretchr/testify/require"
)

func tunMemoryGateTestFrame() []byte {
	frame := make([]byte, 28+64)
	frame[0] = 0x45
	binary.BigEndian.PutUint16(frame[2:], uint16(len(frame)))
	frame[8] = 64
	frame[9] = 17
	copy(frame[12:16], []byte{203, 0, 113, 7})
	copy(frame[16:20], []byte{203, 0, 113, 8})
	binary.BigEndian.PutUint16(frame[20:], 40000)
	binary.BigEndian.PutUint16(frame[22:], 40001)
	binary.BigEndian.PutUint16(frame[24:], uint16(8+64))
	return frame
}

// TestTUNMemoryOwnerCriticalGateHoldsRealReadPoolUntilPressureLeaves drives the real sing-tun
// Go engine over its MemoryTun path: a Critical-pressure owner trim freezes the read-growth gate
// in the same engine directive, busy post-trim traffic is still read but cannot grow the batch
// limit back while frozen, and releasing the gate lets new traffic restore the pool.
func TestTUNMemoryOwnerCriticalGateHoldsRealReadPoolUntilPressureLeaves(t *testing.T) {
	device := tun.NewMemoryTun(tun.MemoryTunOptions{MTU: 1500})
	stack, err := tun.NewGo(tun.StackOptions{
		Context:    context.Background(),
		Tun:        device,
		TunOptions: tun.Options{MTU: 1500},
		Logger:     singlogger.NOP(),
	})
	require.NoError(t, err)
	require.NoError(t, stack.Start())
	t.Cleanup(func() {
		_ = stack.Close()
		_ = device.Close()
	})

	writePackets := func(count int) {
		packets := make([][]byte, count)
		for index := range packets {
			packets[index] = tunMemoryGateTestFrame()
		}
		_, writeErr := device.WritePackets(packets)
		require.NoError(t, writeErr)
	}

	// One real handed-buffer read makes the owner observe a live Go engine.
	writePackets(8)
	require.Eventually(t, func() bool { return stack.TUNMemorySnapshot().HandedReadBuffers > 0 },
		3*time.Second, time.Millisecond, "the real MemoryTun stack did not read the warm-up packets")

	owner := NewTUNMemoryOwnerHandle(stack)
	observation := owner.TUNMemoryObservation()
	require.True(t, observation.Available)
	permit := TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 901, AuthorityVersion: 1, Level: 2, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	result := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.True(t, result.Receipt.Executed)
	floor := result.Receipt.ReadBatchLimitAfter
	ceiling := observation.Snapshot.ReadBatchCeiling
	require.Greater(t, floor, 0)
	require.Less(t, floor, ceiling)
	require.Equal(t, floor, stack.TUNMemorySnapshot().ReadBatchLimit)
	require.True(t, stack.TUNMemorySnapshot().FreezeReadGrowth,
		"the Critical-pressure trim must close the real engine's read-growth gate")
	require.Zero(t, stack.TUNMemorySnapshot().HandedReadBuffers)

	// Busy post-trim traffic is still read (it is not dropped or blocked), but the frozen gate
	// caps the next window at the floor instead of growing the batch limit back.
	writePackets(8)
	require.Eventually(t, func() bool { return stack.TUNMemorySnapshot().HandedReadBuffers > 0 },
		3*time.Second, time.Millisecond, "post-trim traffic must still be read while the gate is closed")
	require.Never(t, func() bool { return stack.TUNMemorySnapshot().ReadBatchLimit != floor },
		1500*time.Millisecond, 20*time.Millisecond, "the frozen window raised ReadBatchLimit")

	require.NoError(t, owner.SetTUNMemoryPressureGate(false, observation.Generation))
	require.False(t, stack.TUNMemorySnapshot().FreezeReadGrowth)

	deadline := time.Now().Add(5 * time.Second)
	for stack.TUNMemorySnapshot().ReadBatchLimit < ceiling && time.Now().Before(deadline) {
		writePackets(4)
		time.Sleep(25 * time.Millisecond)
	}
	require.Equal(t, ceiling, stack.TUNMemorySnapshot().ReadBatchLimit,
		"after the gate opens, new traffic must be able to restore the read pool")
}
