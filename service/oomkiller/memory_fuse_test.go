package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
)

func newMemoryFuseTestTimer(mode policyMode) *adaptiveTimer {
	return &adaptiveTimer{
		timerConfig: timerConfig{
			policyMode:         mode,
			memoryLimit:        DefaultAppleNetworkExtensionMemoryLimit,
			minInterval:        100 * time.Millisecond,
			maxInterval:        8 * time.Second,
			regularMinInterval: 2 * time.Second,
			regularMaxInterval: 8 * time.Second,
		},
		timer: time.NewTimer(time.Hour),
	}
}

func TestIOSMemoryFuseThresholdAndIrreversibility(t *testing.T) {
	const mib = uint64(1024 * 1024)
	if iosMemoryFuseThreshold != 46*mib {
		t.Fatalf("fuse threshold=%d want %d", iosMemoryFuseThreshold, 46*mib)
	}
	if (newMemoryFuseTestTimer(policyModeMemoryLimit)).claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) {
		t.Fatal("non-iOS memory_limit policy must not trigger iOS fuse")
	}
	if (newMemoryFuseTestTimer(policyModeNetworkExtension)).claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold - 1}) {
		t.Fatal("one byte below threshold triggered fuse")
	}
	if (newMemoryFuseTestTimer(policyModeNetworkExtension)).claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold, footprintUnavailable: true}) {
		t.Fatal("invalid footprint sample triggered fuse")
	}
	for _, usage := range []uint64{iosMemoryFuseThreshold, 47 * mib} {
		fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
		if !fuse.claimIOSMemoryFuse(memorySample{usage: usage}) {
			t.Fatalf("usage=%d did not trigger fuse", usage)
		}
		if !fuse.memoryFuseClaimed || !fuse.reclaimStopped {
			t.Fatalf("usage=%d terminal state not set", usage)
		}
		// A later low or invalid sample cannot clear the claim.
		if !fuse.claimIOSMemoryFuse(memorySample{usage: 1}) || !fuse.claimIOSMemoryFuse(memorySample{footprintUnavailable: true}) {
			t.Fatalf("usage=%d fuse did not remain terminal", usage)
		}
		if !fuse.memoryFuseClaimed || !fuse.reclaimStopped {
			t.Fatalf("usage=%d terminal state cleared", usage)
		}
	}
}

func TestIOSMemoryFusePressureAndPendingQueue(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.pressureInFlight = true
	fuse.pressureCallbacks.Add(1)
	fuse.pendingReclaim = &reclaimRequest{kind: reclaimPressure}
	s := &Service{logger: log.NewNOPFactory().Logger()}
	s.adaptiveTimer.Store(fuse)
	s.handleMemoryPressure(memorySample{usage: iosMemoryFuseThreshold})
	if !fuse.memoryFuseClaimed || !fuse.reclaimStopped || fuse.pendingReclaim != nil || fuse.pressureInFlight {
		t.Fatalf("pressure fuse state claimed=%v stopped=%v pending=%v pressureInFlight=%v", fuse.memoryFuseClaimed, fuse.reclaimStopped, fuse.pendingReclaim, fuse.pressureInFlight)
	}
	waitDone := make(chan struct{})
	go func() { fuse.pressureCallbacks.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("pending pressure token was not released")
	}
}

func TestIOSMemoryFuseTriggeredCadenceAndRestore(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.state = pressureStateTriggered
	if got := fuse.intervalForStateConsumingUrgent(false); got != 100*time.Millisecond {
		t.Fatalf("iOS NE Triggered interval=%s want100ms", got)
	}
	fuse.state = pressureStateArmed
	if got := fuse.intervalForStateConsumingUrgent(false); got != 2*time.Second {
		t.Fatalf("restored cadence=%s want regular floor2s", got)
	}
	other := newMemoryFuseTestTimer(policyModeMemoryLimit)
	other.state = pressureStateTriggered
	if got := other.intervalForStateConsumingUrgent(false); got == 100*time.Millisecond {
		t.Fatal("non-iOS policy acquired iOS Triggered fast cadence")
	}
}
