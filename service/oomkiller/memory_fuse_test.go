package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
)

type memoryFuseTestReporter struct {
	available  bool
	bound      uint64
	calls      int
	generation uint64
	footprint  uint64
}

func (r *memoryFuseTestReporter) CanReportIOSMemoryFuse() bool                  { return r.available && r.bound != 0 }
func (r *memoryFuseTestReporter) BindIOSMemoryFuseGeneration(generation uint64) { r.bound = generation }
func (r *memoryFuseTestReporter) ReportIOSMemoryFuse(generation uint64, footprint uint64) bool {
	if !r.available || r.bound == 0 || generation != r.bound {
		return false
	}
	r.calls++
	r.generation = generation
	r.footprint = footprint
	return true
}

func newMemoryFuseTestTimer(mode policyMode) *adaptiveTimer {
	fuse := &adaptiveTimer{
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
	if mode == policyModeNetworkExtension {
		fuse.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
		fuse.memoryFuseGeneration = 7
	}
	return fuse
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
	missing := newMemoryFuseTestTimer(policyModeNetworkExtension)
	missing.memoryFuseReporter = nil
	if missing.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) || missing.memoryFuseClaimed {
		t.Fatal("missing reporter must not claim the terminal fuse")
	}
	for _, usage := range []uint64{iosMemoryFuseThreshold, 47 * mib} {
		fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
		if !fuse.claimIOSMemoryFuse(memorySample{usage: usage}) {
			t.Fatalf("usage=%d did not trigger fuse", usage)
		}
		if !fuse.memoryFuseClaimed || !fuse.reclaimStopped {
			t.Fatalf("usage=%d terminal state not set", usage)
		}
		reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
		if reporter.calls != 1 || reporter.generation != 7 || reporter.footprint != usage {
			t.Fatalf("usage=%d reporter calls=%d generation=%d footprint=%d", usage, reporter.calls, reporter.generation, reporter.footprint)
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
