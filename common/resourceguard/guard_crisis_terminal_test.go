package resourceguard

import (
	"sync/atomic"
	"testing"
)

func TestGuardAuthorityCrisisTerminalCancelsImmediateAndDeferredCleanup(t *testing.T) {
	newGuard := func(t *testing.T, hooks *atomic.Int32) (*BudgetAuthority, *Guard) {
		t.Helper()
		authority := NewBudgetAuthority()
		guardAuthorityPublish(t, authority, LevelNormal, true)
		guard := NewGuardWithAuthority(DefaultNetworkExtensionConfig(), authority)
		guard.RegisterShed(func() { hooks.Add(1) })
		return authority, guard
	}

	t.Run("terminal before delayed Advance suppresses armed cover", func(t *testing.T) {
		var hooks atomic.Int32
		authority, guard := newGuard(t, &hooks)
		guard.BeginAuthorityCrisisCoverage()
		guardAuthorityPublish(t, authority, LevelCritical, false)
		guard.CancelAuthorityCrisisCoverage()
		if got := guard.Advance(); got != LevelCritical {
			t.Fatalf("Advance=%v want Critical", got)
		}
		if hooks.Load() != 0 {
			t.Fatalf("cancelled armed edge ran %d cleanup hooks", hooks.Load())
		}
		if stats := guard.Stats(); stats.Transitions != 1 || stats.Level != LevelCritical {
			t.Fatalf("coverage state did not complete normally: %+v", stats)
		}
	})

	t.Run("terminal after deferred Advance suppresses Finish false", func(t *testing.T) {
		var hooks atomic.Int32
		authority, guard := newGuard(t, &hooks)
		guard.BeginAuthorityCrisisCoverage()
		guardAuthorityPublish(t, authority, LevelCritical, false)
		guard.Advance() // consumes armed cover and defers cleanup
		if hooks.Load() != 0 {
			t.Fatalf("deferred edge ran cleanup early: %d", hooks.Load())
		}
		guard.CancelAuthorityCrisisCoverage()
		guard.FinishAuthorityCrisisCoverage(false)
		guard.FinishAuthorityCrisisCoverage(false)
		if hooks.Load() != 0 {
			t.Fatalf("terminal deferred finish ran %d cleanup hooks", hooks.Load())
		}
		if claimRelease, ok := guard.ReclaimClaim().TryClaim(); !ok {
			t.Fatal("terminal cancellation leaked shared reclaim claim")
		} else {
			claimRelease()
		}
	})

	t.Run("normal uncovered completion still runs exactly once", func(t *testing.T) {
		var hooks atomic.Int32
		authority, guard := newGuard(t, &hooks)
		guard.BeginAuthorityCrisisCoverage()
		guardAuthorityPublish(t, authority, LevelCritical, false)
		guard.Advance()
		guard.FinishAuthorityCrisisCoverage(false)
		guard.FinishAuthorityCrisisCoverage(false)
		if hooks.Load() != 1 {
			t.Fatalf("normal uncovered cleanup hooks=%d want exactly1", hooks.Load())
		}
	})

	t.Run("terminal during first hook stops later not-yet-started hooks", func(t *testing.T) {
		var first, second atomic.Int32
		authority := NewBudgetAuthority()
		guardAuthorityPublish(t, authority, LevelNormal, true)
		guard := NewGuardWithAuthority(DefaultNetworkExtensionConfig(), authority)
		guard.RegisterShed(func() {
			first.Add(1)
			guard.CancelAuthorityCrisisCoverage()
		})
		guard.RegisterShed(func() { second.Add(1) })
		guard.BeginAuthorityCrisisCoverage()
		guardAuthorityPublish(t, authority, LevelCritical, false)
		guard.Advance()
		guard.FinishAuthorityCrisisCoverage(false)
		if first.Load() != 1 || second.Load() != 0 {
			t.Fatalf("in-flight first=%d later second=%d; want1/0", first.Load(), second.Load())
		}
	})
}
