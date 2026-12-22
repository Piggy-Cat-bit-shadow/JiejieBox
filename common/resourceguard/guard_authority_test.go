package resourceguard

import (
	"sync/atomic"
	"testing"
)

func guardAuthorityPublish(t *testing.T, authority *BudgetAuthority, level Level, valid bool) BudgetSnapshot {
	t.Helper()
	snapshot, err := authority.Publish(BudgetPublication{Level: level, Valid: valid})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	return snapshot
}

// TestGuardWithAuthorityReadsSnapshotLevelWithoutAdvance pins the split: Level is the read-only
// snapshot view (no Advance, no shed), while Advance applies the same snapshot's plan exactly
// once per actual level change. The authority version is the ordering guard, so an unchanged
// Critical republished by the next poll must not shed again; the armed/normal demotion has no
// second Guard DemoteAfter dwell because the oomkiller state machine already owns hysteresis.
func TestGuardWithAuthorityReadsSnapshotLevelWithoutAdvance(t *testing.T) {
	authority := NewBudgetAuthority()
	first := guardAuthorityPublish(t, authority, LevelNormal, true)
	config := DefaultNetworkExtensionConfig()
	guard := NewGuardWithAuthority(config, authority)

	if got := guard.Level(); got != LevelNormal {
		t.Fatalf("initial Level=%v, want Normal", got)
	}
	stats := guard.Stats()
	if stats.Level != LevelNormal || stats.Transitions != 0 || stats.BudgetVersion != first.Version ||
		stats.BudgetSampleSeq != first.SampleSeq || !stats.BudgetValid {
		t.Fatalf("initial Stats=%+v; want Normal/0/Version %d/valid", stats, first.Version)
	}
	if stats.Gate.Limit != config.planFor(LevelNormal).limit {
		t.Fatalf("initial Gate.Limit=%d, want normal plan %d", stats.Gate.Limit, config.planFor(LevelNormal).limit)
	}

	var sheds atomic.Int64
	guard.RegisterShed(func() { sheds.Add(1) })

	critical := guardAuthorityPublish(t, authority, LevelCritical, true)
	// Read-only Level sees the new version immediately and without Advance; no shed may run.
	if got := guard.Level(); got != LevelCritical {
		t.Fatalf("Level after authority Critical without Advance=%v, want Critical", got)
	}
	if sheds.Load() != 0 {
		t.Fatalf("Level read ran %d shed hooks; a reader must have no side effect", sheds.Load())
	}
	if snapshot, ok := guard.BudgetSnapshot(); !ok || snapshot.Version != critical.Version || snapshot.Level != LevelCritical {
		t.Fatalf("BudgetSnapshot()=%+v ok=%v; want Critical version %d", snapshot, ok, critical.Version)
	}

	if got := guard.Advance(); got != LevelCritical {
		t.Fatalf("Advance from Critical snapshot=%v, want Critical", got)
	}
	stats = guard.Stats()
	if stats.Level != LevelCritical || stats.Transitions != 1 || stats.BudgetVersion != critical.Version ||
		stats.BudgetSampleSeq != critical.SampleSeq || !stats.BudgetValid {
		t.Fatalf("Stats after Critical Advance=%+v; want Critical/1/version %d/valid", stats, critical.Version)
	}
	if stats.Gate.Limit != config.planFor(LevelCritical).limit || stats.Gate.QueueLimit != config.planFor(LevelCritical).queue {
		t.Fatalf("Critical gate plan wrong: limit=%d queue=%d", stats.Gate.Limit, stats.Gate.QueueLimit)
	}
	if sheds.Load() != 1 {
		t.Fatalf("shed hooks on Critical entry=%d, want 1", sheds.Load())
	}

	// A second Advance at the same snapshot is idempotent.
	if got := guard.Advance(); got != LevelCritical {
		t.Fatalf("second Advance=%v, want Critical", got)
	}
	if stats = guard.Stats(); stats.Transitions != 1 || sheds.Load() != 1 {
		t.Fatalf("second Advance changed transitions=%d or shed=%d", stats.Transitions, sheds.Load())
	}

	// A later poll republishes Critical with a new Version. It is the same applied level, so it
	// must neither count another transition nor run the shed hooks again.
	criticalAgain := guardAuthorityPublish(t, authority, LevelCritical, true)
	if criticalAgain.Version != critical.Version {
		t.Fatalf("same Critical policy publish advanced Version %d -> %d; want unchanged", critical.Version, criticalAgain.Version)
	}
	if criticalAgain.SampleSeq != critical.SampleSeq+1 {
		t.Fatalf("same Critical policy publish SampleSeq=%d, want %d", criticalAgain.SampleSeq, critical.SampleSeq+1)
	}
	if got := guard.Advance(); got != LevelCritical {
		t.Fatalf("Advance with same Critical level=%v, want Critical", got)
	}
	if stats = guard.Stats(); stats.Transitions != 1 || stats.BudgetVersion != criticalAgain.Version ||
		stats.BudgetSampleSeq != criticalAgain.SampleSeq || sheds.Load() != 1 {
		t.Fatalf("republished Critical changed transitions/version/shed: %+v sheds=%d", stats, sheds.Load())
	}

	// A valid Armed publication demotes immediately: no Guard-level DemoteAfter dwell on top of
	// the authority producer's state machine.
	armed := guardAuthorityPublish(t, authority, LevelArmed, true)
	if got := guard.Level(); got != LevelArmed {
		t.Fatalf("Level after Armed snapshot without Advance=%v, want Armed", got)
	}
	if got := guard.Advance(); got != LevelArmed {
		t.Fatalf("Advance from Armed snapshot=%v, want Armed", got)
	}
	stats = guard.Stats()
	if stats.Transitions != 2 || stats.Gate.Limit != config.planFor(LevelArmed).limit || stats.Gate.QueueLimit != config.planFor(LevelArmed).queue {
		t.Fatalf("after Armed: Stats=%+v; want transitions 2 and armed plan", stats)
	}
	if stats.BudgetVersion != armed.Version || stats.BudgetSampleSeq != armed.SampleSeq || !stats.BudgetValid || sheds.Load() != 1 {
		t.Fatalf("after Armed: budget version/valid/shed wrong: %+v sheds=%d", stats, sheds.Load())
	}

	// An invalid publication at the same Armed level keeps the last-safe policy, keeps the
	// authorization Version, advances SampleSeq and turns Valid false. (A conservatively
	// tightening invalid publication does bump Version and move the level; covered separately.)
	invalid := guardAuthorityPublish(t, authority, LevelArmed, false)
	if invalid.Version != armed.Version || invalid.SampleSeq != armed.SampleSeq+1 {
		t.Fatalf("invalid publish Version/SampleSeq=%d/%d, want unchanged %d and SampleSeq %d",
			invalid.Version, invalid.SampleSeq, armed.Version, armed.SampleSeq+1)
	}
	if got := guard.Level(); got != LevelArmed {
		t.Fatalf("Level after invalid Critical publication=%v, want last-safe Armed", got)
	}
	if got := guard.Advance(); got != LevelArmed {
		t.Fatalf("Advance after invalid Critical publication=%v, want last-safe Armed", got)
	}
	stats = guard.Stats()
	if stats.Level != LevelArmed || stats.Transitions != 2 || stats.Gate.Limit != config.planFor(LevelArmed).limit {
		t.Fatalf("invalid publication changed applied plan: %+v", stats)
	}
	if stats.BudgetVersion != invalid.Version || stats.BudgetSampleSeq != invalid.SampleSeq || stats.BudgetValid {
		t.Fatalf("invalid publication Stats budgetVersion=%d valid=%v; want %d/false", stats.BudgetVersion, stats.BudgetValid, invalid.Version)
	}

	// And the existing nextState/normal publication still demotes to Normal.
	normal := guardAuthorityPublish(t, authority, LevelNormal, true)
	if got := guard.Advance(); got != LevelNormal {
		t.Fatalf("Advance from Normal snapshot=%v, want Normal", got)
	}
	stats = guard.Stats()
	if stats.Level != LevelNormal || stats.Transitions != 3 || stats.Gate.Limit != config.planFor(LevelNormal).limit {
		t.Fatalf("after Normal: Stats=%+v; want Normal/3/normal plan", stats)
	}
	if stats.BudgetVersion != normal.Version || stats.BudgetSampleSeq != normal.SampleSeq || !stats.BudgetValid {
		t.Fatalf("after Normal: budget version/valid wrong: %+v", stats)
	}
}

func TestGuardWithAuthorityAdoptsSnapshotAndLegacyGuardHasNoBudgetSnapshot(t *testing.T) {
	authority := NewBudgetAuthority()
	initial := guardAuthorityPublish(t, authority, LevelCritical, true)
	guard := NewGuardWithAuthority(DefaultNetworkExtensionConfig(), authority)
	if got := guard.Level(); got != LevelCritical {
		t.Fatalf("constructed guard Level=%v, want the authority snapshot's Critical", got)
	}
	stats := guard.Stats()
	if stats.Level != LevelCritical || stats.Gate.Limit != DefaultNetworkExtensionConfig().planFor(LevelCritical).limit ||
		stats.BudgetVersion != initial.Version || !stats.BudgetValid {
		t.Fatalf("constructed guard Stats=%+v; want adopted Critical plan/version", stats)
	}
	// The constructor adopted the snapshot, so this Advance is a no-op for transitions.
	if got := guard.Advance(); got != LevelCritical {
		t.Fatalf("Advance after construction=%v, want Critical", got)
	}
	if stats = guard.Stats(); stats.Transitions != 0 {
		t.Fatalf("constructor adoption caused a transition: %d", stats.Transitions)
	}

	legacy := NewGuard(DefaultNetworkExtensionConfig(), nil)
	if snapshot, ok := legacy.BudgetSnapshot(); ok || snapshot.Version != 0 {
		t.Fatalf("legacy guard exposed a budget snapshot: ok=%v snapshot=%+v", ok, snapshot)
	}
	fallback := NewGuardWithAuthority(DefaultNetworkExtensionConfig(), nil)
	if fallback.Level() != LevelNormal {
		t.Fatalf("nil-authority fallback Level=%v, want Normal", fallback.Level())
	}
}
