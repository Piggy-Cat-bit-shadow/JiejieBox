package oomkiller

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// A real published band change must call the observer immediately after the poll released
// t.access (never from inside Service.MemoryPressure(), which the recorder calls under its own
// lock). Repeating the same band is not a new transition.
func TestPowerReportPressureHookRunsOutsideTimerLockAndOnlyOnBandChanges(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	var calls atomic.Int32
	var observedBand atomic.Uint32
	var lockWasFree atomic.Bool
	service.SetPowerReportHooks(func() {
		calls.Add(1)
		observedBand.Store(uint32(service.MemoryPressure()))
		if timer.access.TryLock() {
			lockWasFree.Store(true)
			timer.access.Unlock()
		}
	}, nil)
	require.True(t, service.PowerReportHooksInstalled())

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	require.Zero(t, calls.Load(), "the first Normal poll is not a band change")

	timer.sampleFunc = func() memorySample { return idleSample(33) }
	timer.poll()
	require.EqualValues(t, 1, calls.Load())
	require.Equal(t, tun.MemoryPressureWarning, service.MemoryPressure())
	require.Equal(t, uint32(tun.MemoryPressureWarning), observedBand.Load())
	require.True(t, lockWasFree.Load(), "the hook must not run while the timer lock is held")

	timer.poll()
	require.EqualValues(t, 1, calls.Load(), "an unchanged Armed band must not notify again")

	timer.sampleFunc = func() memorySample { return idleSample(20) }
	timer.poll()
	require.EqualValues(t, 2, calls.Load())
	require.Equal(t, uint32(tun.MemoryPressureNone), observedBand.Load())

	service.SetPowerReportHooks(nil, nil)
	require.False(t, service.PowerReportHooksInstalled())
	timer.sampleFunc = func() memorySample { return idleSample(33) }
	timer.poll()
	require.EqualValues(t, 2, calls.Load(), "a detached observer must not receive later transitions")
}

// The non-poll Critical publisher (pressure reclaim / crisis) is the other writer of the real
// pressure band and must notify too, after releasing t.access.
func TestPowerReportPressureHookCoversReclaimCriticalPublication(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	timer.freeOSMemory = func() {}
	var calls atomic.Int32
	var observedBand atomic.Uint32
	var lockWasFree atomic.Bool
	called := make(chan struct{}, 1)
	service.SetPowerReportHooks(func() {
		calls.Add(1)
		observedBand.Store(uint32(service.MemoryPressure()))
		if timer.access.TryLock() {
			lockWasFree.Store(true)
			timer.access.Unlock()
		}
		select {
		case called <- struct{}{}:
		default:
		}
	}, nil)

	timer.notifyPressure()
	select {
	case <-called:
	case <-time.After(3 * time.Second):
		t.Fatal("the critical-pressure reclaim did not notify the Power Report observer")
	}
	require.Eventually(t, timer.executorIdle, 3*time.Second, time.Millisecond)
	require.Equal(t, tun.MemoryPressureCritical, service.MemoryPressure())
	require.EqualValues(t, 1, calls.Load())
	require.Equal(t, uint32(tun.MemoryPressureCritical), observedBand.Load())
	require.True(t, lockWasFree.Load())
}

// beforeReclaim is called on the actual executor path before any owner/GC side effect. It runs
// outside t.access, and a slow owner layer observes the hook first; no provider is invoked here.
func TestPowerReportBeforeReclaimHookPrecedesReclaimSideEffect(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	var order atomic.Int64
	var beforeCalls atomic.Int32
	var beforePosition atomic.Int64
	var trimPosition atomic.Int64
	var lockWasFree atomic.Bool
	timer.lastUsage = 35 * 1024 * 1024
	timer.lastConnections = 10
	timer.lastGoroutines = runtime.NumGoroutine()
	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	timer.trimMemory = func(context.Context) {
		trimPosition.Store(order.Add(1))
	}
	timer.freeOSMemory = func() {}
	service.SetPowerReportHooks(nil, func() {
		beforeCalls.Add(1)
		beforePosition.Store(order.Add(1))
		if timer.access.TryLock() {
			lockWasFree.Store(true)
			timer.access.Unlock()
		}
	})

	timer.releaseIdleMemory(idleSample(33), 10)
	require.EqualValues(t, 1, beforeCalls.Load())
	require.Greater(t, trimPosition.Load(), int64(0), "the idle reclaim must still execute its trim")
	require.Less(t, beforePosition.Load(), trimPosition.Load(),
		"the before-reclaim request must run before the first owner side effect")
	require.True(t, lockWasFree.Load())
}

func TestPowerReportHooksInheritFutureTimerAndDoNotRunAfterStop(t *testing.T) {
	service := newNetworkExtensionLifecycleService(t, "oomkiller-power-hook-lifecycle")
	var calls atomic.Int32
	service.SetPowerReportHooks(func() { calls.Add(1) }, nil)
	require.True(t, service.PowerReportHooksInstalled())
	require.NoError(t, service.startTimer())
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	t.Cleanup(func() {
		service.SetPowerReportHooks(nil, nil)
		service.stopTimer()
	})
	timer.freeOSMemory = func() {}
	timer.sampleFunc = func() memorySample { return idleSample(33) }
	timer.poll()
	require.EqualValues(t, 1, calls.Load(), "a timer started after installation must inherit the hooks")

	service.stopTimer()
	beforeStop := calls.Load()
	timer.poll()
	require.EqualValues(t, beforeStop, calls.Load(), "a stopped timer must not publish to the observer")
	service.SetPowerReportHooks(nil, nil)
	require.False(t, service.PowerReportHooksInstalled())
}

// End-to-end wiring in miniature: the oomkiller pressure hook calls the active real Manager and
// the recorder's auxiliary provider runs immediately, without waiting for its 30-second watchdog.
func TestPowerReportPressureHookImmediatelyReachesRealManagerRecorder(t *testing.T) {
	service, timer := newAuthorityPollService(t)
	t.Cleanup(service.stopTimer)
	var auxiliaryCalls atomic.Int32
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: t.TempDir(), SampleInterval: time.Hour, FallbackInterval: time.Hour, FlushInterval: time.Hour,
		MemoryPressure: func() powerreport.MemoryPressure {
			switch service.MemoryPressure() {
			case tun.MemoryPressureCritical:
				return powerreport.MemoryPressureCritical
			case tun.MemoryPressureWarning:
				return powerreport.MemoryPressureWarning
			case tun.MemoryPressureNone:
				return powerreport.MemoryPressureNormal
			default:
				return powerreport.MemoryPressureUnknown
			}
		},
		AuxiliarySnapshot: func() powerreport.AuxiliaryMemorySnapshot {
			auxiliaryCalls.Add(1)
			return powerreport.AuxiliaryMemorySnapshot{
				Provider: "oomkiller.integration.fake", ObservedAt: time.Now(),
				Data: map[string]any{"observed": true},
			}
		},
	}))
	t.Cleanup(func() { _ = manager.Close() })
	require.Eventually(t, func() bool { return auxiliaryCalls.Load() >= 1 },
		2*time.Second, 5*time.Millisecond, "startup capture must finish before the transition assertion")

	service.SetPowerReportHooks(
		func() {
			manager.RecordMemoryPressure(daemonLikePowerReportPressure(service.MemoryPressure()))
		},
		func() { manager.RequestResourceSnapshot("before-reclaim") },
	)
	beforeTransition := auxiliaryCalls.Load()
	timer.sampleFunc = func() memorySample { return idleSample(33) }
	timer.poll()
	require.Equal(t, tun.MemoryPressureWarning, service.MemoryPressure())
	require.Eventually(t, func() bool { return auxiliaryCalls.Load() > beforeTransition },
		2*time.Second, 5*time.Millisecond,
		"the pressure transition must trigger the recorder provider immediately, not at the 30s watchdog")
}

func daemonLikePowerReportPressure(pressure tun.MemoryPressure) powerreport.MemoryPressure {
	switch pressure {
	case tun.MemoryPressureCritical:
		return powerreport.MemoryPressureCritical
	case tun.MemoryPressureWarning:
		return powerreport.MemoryPressureWarning
	case tun.MemoryPressureNone:
		return powerreport.MemoryPressureNormal
	default:
		return powerreport.MemoryPressureUnknown
	}
}
