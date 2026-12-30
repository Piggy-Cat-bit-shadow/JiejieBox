package resourceguard

import "testing"

func TestBudgetAuthorityStopWithoutSnapshotIsTerminalAndIdempotent(t *testing.T) {
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		"growth": {Unit: BudgetUnitCount, Cap: 10},
	}
	active, err := authority.Publish(BudgetPublication{
		Level: LevelNormal, Valid: true, Generation: 7, Limits: limits,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	committed, err := authority.Reserve(BudgetRequest{Category: "growth", Amount: 4, Epoch: 7})
	if err != nil {
		t.Fatalf("Reserve committed: %v", err)
	}
	if _, err := committed.Commit(4); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	pending, err := authority.Reserve(BudgetRequest{Category: "growth", Amount: 3, Epoch: 7})
	if err != nil {
		t.Fatalf("Reserve pending: %v", err)
	}

	authority.StopWithoutSnapshot()
	stopped := authority.Snapshot()
	if stopped.GenerationActive || stopped.Version != active.Version+1 {
		t.Fatalf("no-snapshot stop=%+v active=%+v", stopped, active)
	}
	if stopped.Level != active.Level || stopped.Valid != active.Valid ||
		stopped.SampleSeq != active.SampleSeq || stopped.Generation != active.Generation ||
		len(stopped.Limits) != len(active.Limits) || len(stopped.Shared) != len(active.Shared) {
		t.Fatalf("no-snapshot stop changed last-safe history: stopped=%+v active=%+v", stopped, active)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: "growth", Amount: 1, Epoch: 7}); err == nil {
		t.Fatal("Reserve succeeded after no-snapshot stop")
	}
	if receipt, err := pending.Commit(3); err == nil || receipt.Returned != 3 {
		t.Fatalf("pending Commit after no-snapshot stop receipt=%+v err=%v", receipt, err)
	}
	// Interoperation with legacy Stop remains idempotent: no second Version bump
	// and no cloned-map history change.
	if again := authority.Stop(); again.Version != stopped.Version || again.GenerationActive {
		t.Fatalf("Stop after no-snapshot stop=%+v want version=%d inactive", again, stopped.Version)
	}
	var nilAuthority *BudgetAuthority
	nilAuthority.StopWithoutSnapshot() // nil-safe like Stop
}
