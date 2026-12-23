package box_test

import (
	"context"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
)

// Benchmarks for the M06 host allocation comparison. They isolate the idle-maintenance code itself:
//
//   - no-evidence tick: the per-tick cost when the two evidence counters did not move;
//   - cooldown-suppressed tick: evidence arrives but the low-yield cooldown consumes it without a
//     walk;
//   - evidence attempt: TrimCaches + TrimIdlePools against the real Box owners (the production
//     configuration has the direct outbound, two lazy Trojan outbounds and the HTTP client manager
//     reachable through the shared enumeration).
//
// The benchmark calls the same idleMaintenance.run() the timer callback uses (through the
// _test.go seam), single-threaded, with the interval set far in the future. ns/op, B/op and
// allocs/op therefore measure the maintenance path, not the goroutine scheduler. Evidence is
// replayed by resetting the benchmark's own bookkeeping fields before each iteration; no fake
// timers or fake owners are used, and no memory footprint is reported. Timer wake counts and the
// real 60s cadence are measured separately (TestRealBox...DefaultIntervalWallClock and the
// IdleMaintenanceStats counters).
func newIdleMaintenanceBenchBox(b *testing.B) (*box.Box, adapter.ResidencySnapshot) {
	b.Helper()
	config := `{
  "log": {"disabled": true},
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "trojan", "tag": "lazy-a", "server": "203.0.113.1", "server_port": 443, "password": "p", "tls": {"enabled": true, "insecure": true}},
    {"type": "trojan", "tag": "lazy-b", "server": "203.0.113.1", "server_port": 443, "password": "p", "tls": {"enabled": true, "insecure": true}}
  ],
  "route": {"final": "direct"}
}`
	ctx := include.Context(context.Background())
	options, decodeErr := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	if decodeErr != nil {
		b.Fatalf("decode benchmark config: %v", decodeErr)
	}
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	if newErr != nil {
		b.Fatalf("new benchmark Box: %v", newErr)
	}
	b.Cleanup(func() { _ = instance.Close() })
	instance.SetIdleMaintenanceIntervalForTest(time.Hour)
	if startErr := instance.Start(); startErr != nil {
		b.Fatalf("start benchmark Box: %v", startErr)
	}
	reporter := service.FromContext[adapter.ResidencyReporter](ctx)
	if reporter == nil {
		b.Fatal("the started Box did not publish its residency reporter")
	}
	snapshot := reporter.ResidencySnapshot()
	b.Logf("owner reach if a walk ran: outbounds=%d(releasable %d) endpoints=%d(releasable %d) dnsTransports=%d(releasable %d) httpClients=%d(releasable %d)",
		snapshot.Outbounds.Reachable, snapshot.Outbounds.Releasable,
		snapshot.Endpoints.Reachable, snapshot.Endpoints.Releasable,
		snapshot.DNSTransports.Reachable, snapshot.DNSTransports.Releasable,
		snapshot.HTTPClients.Reachable, snapshot.HTTPClients.Releasable)
	return instance, snapshot
}

func idleBenchmarkOwnerReach(snapshot adapter.ResidencySnapshot) int {
	return snapshot.Outbounds.Reachable + snapshot.Endpoints.Reachable +
		snapshot.DNSTransports.Reachable + snapshot.HTTPClients.Reachable
}

func BenchmarkIdleMaintenanceTickNoEvidence(b *testing.B) {
	instance, _ := newIdleMaintenanceBenchBox(b)
	// No evidence means no owner enumeration: zero owners visited per tick.
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		instance.IdleMaintenanceRunNoEvidenceForTest()
	}
	b.StopTimer()
	b.Logf("no-evidence ticks=%d stats=%+v", b.N, instance.IdleMaintenanceStats())
}

func BenchmarkIdleMaintenanceTickCooldownSuppressed(b *testing.B) {
	instance, _ := newIdleMaintenanceBenchBox(b)
	instance.IdleMaintenanceArmCooldownForTest(time.Hour)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Replay one count-drop evidence event (lastSeenConn one above the real count) while the
		// low-yield cooldown is active. run() must consume it and suppress the walk.
		instance.IdleMaintenanceRunSuppressedEvidenceForTest()
	}
	b.StopTimer()
	b.Logf("cooldown-suppressed ticks=%d stats=%+v", b.N, instance.IdleMaintenanceStats())
}

func BenchmarkIdleMaintenanceTickEvidenceAttempt(b *testing.B) {
	instance, snapshot := newIdleMaintenanceBenchBox(b)
	// Warm-up: the first walk requests the deferred-boundary sweep; later iterations in the steady
	// state are debounced by the owner's MinInterval (30s) and only deliver the boundary request.
	instance.IdleMaintenanceRunEvidenceAttemptForTest()
	time.Sleep(50 * time.Millisecond)
	b.ReportAllocs()
	b.ResetTimer()
	// This is a fixed snapshot of owners reachable in this benchmark configuration, NOT a per-op
	// count of actual visits. Report it after ResetTimer (which clears extra metrics in Go 1.27),
	// and keep its name distinct from an observed access count.
	b.ReportMetric(float64(idleBenchmarkOwnerReach(snapshot)), "snapshot-owner-reach")
	for i := 0; i < b.N; i++ {
		instance.IdleMaintenanceRunEvidenceAttemptForTest()
	}
	b.StopTimer()
	b.Logf("evidence attempts=%d stats=%+v", b.N, instance.IdleMaintenanceStats())
}
