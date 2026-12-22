package resourceguard

import (
	"errors"
	"testing"
)

func authorityTestPublishGeneration(t *testing.T, authority *BudgetAuthority, level Level, generation uint64, limits map[BudgetCategory]BudgetLimit, shared map[BudgetUnit]int64) BudgetSnapshot {
	t.Helper()
	snapshot, err := authority.Publish(BudgetPublication{
		Level:      level,
		Valid:      true,
		Generation: generation,
		Limits:     limits,
		Shared:     shared,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	return snapshot
}

// TestBudgetAuthoritySampleSeqIsSeparateFromAuthorizationVersion: repeated identical policy
// publications at a 100 ms poll cadence advance only SampleSeq. They must not make an outstanding
// reservation stale; only a real authorization change (level/limits/shared/generation/Stop)
// advances BudgetVersion.
func TestBudgetAuthoritySampleSeqIsSeparateFromAuthorizationVersion(t *testing.T) {
	const category BudgetCategory = "dns-cache"
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 10},
	}
	base := authorityTestPublish(t, authority, LevelNormal, limits, nil)
	if base.Version != 1 || base.SampleSeq != 1 {
		t.Fatalf("base Version/SampleSeq=%d/%d, want 1/1", base.Version, base.SampleSeq)
	}
	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 6})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if ticket.Version() != base.Version {
		t.Fatalf("ticket Version=%d, want %d", ticket.Version(), base.Version)
	}

	firstSame := authorityTestPublish(t, authority, LevelNormal, limits, nil)
	secondSame := authorityTestPublish(t, authority, LevelNormal, limits, nil)
	if firstSame.Version != base.Version || secondSame.Version != base.Version {
		t.Fatalf("identical policy publishes advanced Version: base=%d first=%d second=%d",
			base.Version, firstSame.Version, secondSame.Version)
	}
	if firstSame.SampleSeq != base.SampleSeq+1 || secondSame.SampleSeq != base.SampleSeq+2 {
		t.Fatalf("SampleSeq after identical publishes=%d/%d, want %d/%d",
			firstSame.SampleSeq, secondSame.SampleSeq, base.SampleSeq+1, base.SampleSeq+2)
	}
	if !firstSame.Valid || !secondSame.Valid {
		t.Fatal("a valid identical publish must leave Valid true")
	}

	// The reservation made before both identical publications is still fresh.
	receipt, err := ticket.Commit(6)
	if err != nil {
		t.Fatalf("Commit after identical policy publishes: %v", err)
	}
	if receipt.Charged != 6 || receipt.Returned != 0 || receipt.State != BudgetTicketCommitted {
		t.Fatalf("Commit receipt=%+v; want Charged 6, Returned 0, Committed", receipt)
	}
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}

	// Each authorization-changing axis advances Version.
	changedLevel := authorityTestPublish(t, authority, LevelArmed, limits, nil)
	if changedLevel.Version != base.Version+1 {
		t.Fatalf("level change Version=%d, want %d", changedLevel.Version, base.Version+1)
	}
	changedLimit := authorityTestPublish(t, authority, LevelArmed, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 9},
	}, nil)
	if changedLimit.Version != changedLevel.Version+1 {
		t.Fatalf("limit change Version=%d, want %d", changedLimit.Version, changedLevel.Version+1)
	}
	changedShared := authorityTestPublish(t, authority, LevelArmed, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 9},
	}, map[BudgetUnit]int64{BudgetUnitByte: 5})
	if changedShared.Version != changedLimit.Version+1 {
		t.Fatalf("shared change Version=%d, want %d", changedShared.Version, changedLimit.Version+1)
	}
	if changedShared.SampleSeq != secondSame.SampleSeq+3 {
		t.Fatalf("SampleSeq after three changes=%d, want %d", changedShared.SampleSeq, secondSame.SampleSeq+3)
	}
}

// TestBudgetAuthorityInvalidPublicationDoesNotStaleReservation: an invalid observation at the
// same Level keeps the last-safe authorization policy and advances only SampleSeq/Valid=false.
// A reservation spanning such an observation commits normally; a following valid identical
// publication also leaves it fresh. (A tightening invalid Level is covered separately.)
func TestBudgetAuthorityInvalidPublicationDoesNotStaleReservation(t *testing.T) {
	const category BudgetCategory = "dns-cache"
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 10},
	}
	base := authorityTestPublish(t, authority, LevelNormal, limits, nil)
	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 6})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}

	invalid, err := authority.Publish(BudgetPublication{
		Level:      LevelNormal,
		Valid:      false,
		Generation: 9,
		Limits: map[BudgetCategory]BudgetLimit{
			category: {Unit: BudgetUnitByte, Cap: 9999},
		},
		Shared: map[BudgetUnit]int64{BudgetUnitByte: 9999},
	})
	if err != nil {
		t.Fatalf("invalid Publish: %v", err)
	}
	if invalid.Version != base.Version {
		t.Fatalf("invalid publish changed authorization Version from %d to %d", base.Version, invalid.Version)
	}
	if invalid.SampleSeq != base.SampleSeq+1 || invalid.Valid {
		t.Fatalf("invalid publish SampleSeq/Valid=%d/%v, want %d/false", invalid.SampleSeq, invalid.Valid, base.SampleSeq+1)
	}
	if invalid.Level != base.Level || invalid.Limits[category] != base.Limits[category] ||
		invalid.Generation != base.Generation || invalid.GenerationActive != base.GenerationActive {
		t.Fatalf("invalid publish changed last-safe policy: %+v; want %+v", invalid, base)
	}
	if ticket.Version() != base.Version {
		t.Fatalf("ticket Version=%d, want unchanged %d", ticket.Version(), base.Version)
	}

	validAgain := authorityTestPublish(t, authority, LevelNormal, limits, nil)
	if validAgain.Version != base.Version {
		t.Fatalf("valid identical publish after invalid advanced Version to %d, want %d", validAgain.Version, base.Version)
	}
	if validAgain.SampleSeq != invalid.SampleSeq+1 || !validAgain.Valid {
		t.Fatalf("valid-after-invalid SampleSeq/Valid=%d/%v, want %d/true", validAgain.SampleSeq, validAgain.Valid, invalid.SampleSeq+1)
	}
	if receipt, err := ticket.Commit(6); err != nil {
		t.Fatalf("Commit after invalid+safe publish was made stale: %v", err)
	} else if receipt.Charged != 6 || receipt.State != BudgetTicketCommitted {
		t.Fatalf("Commit after invalid+safe receipt=%+v", receipt)
	}
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 0 || stats.Reserved != 0 {
		t.Fatalf("ledger after Release=%+v; want zero", stats)
	}
}

// TestBudgetAuthorityGenerationChangeRefusesOldTicketsAndAllowsReturn: request Epoch is enforced.
// A generation change advances Version, refuses new and uncommitted old-generation tickets, but
// an old committed holder can still Release exactly what it held.
func TestBudgetAuthorityGenerationChangeRefusesOldTicketsAndAllowsReturn(t *testing.T) {
	const category BudgetCategory = "growth"
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 10},
	}
	gen1 := authorityTestPublishGeneration(t, authority, LevelNormal, 1, limits, nil)
	if gen1.Generation != 1 || !gen1.GenerationActive {
		t.Fatalf("gen1 snapshot=%+v; want active Generation 1", gen1)
	}

	// A zero-epoch caller cannot reserve into a non-zero active generation.
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1}); !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Reserve with old/zero Epoch error=%v, want ErrBudgetGeneration", err)
	}

	committed, err := authority.Reserve(BudgetRequest{Category: category, Amount: 3, Epoch: 1})
	if err != nil {
		t.Fatalf("Reserve committed gen1 ticket: %v", err)
	}
	if _, err := committed.Commit(3); err != nil {
		t.Fatalf("Commit gen1 ticket: %v", err)
	}
	pending, err := authority.Reserve(BudgetRequest{Category: category, Amount: 2, Epoch: 1})
	if err != nil {
		t.Fatalf("Reserve pending gen1 ticket: %v", err)
	}

	gen2 := authorityTestPublishGeneration(t, authority, LevelNormal, 2, limits, nil)
	if gen2.Generation != 2 || gen2.Version != gen1.Version+1 || !gen2.GenerationActive {
		t.Fatalf("gen2 snapshot=%+v; want active Generation 2 and Version %d", gen2, gen1.Version+1)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1, Epoch: 1}); !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Reserve with old generation error=%v, want ErrBudgetGeneration", err)
	}
	receipt, err := pending.Commit(2)
	if !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Commit pending old-generation ticket error=%v, want ErrBudgetGeneration", err)
	}
	if receipt.Charged != 0 || receipt.Returned != 2 || receipt.State != BudgetTicketClosed {
		t.Fatalf("old-generation Commit receipt=%+v; want refund 2 and closed", receipt)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 3 || stats.Reserved != 0 {
		t.Fatalf("after old-generation Commit: Used=%d Reserved=%d; want 3/0", stats.Used, stats.Reserved)
	}

	// New generation can reserve; old committed holder can still return its 3.
	fresh, err := authority.Reserve(BudgetRequest{Category: category, Amount: 2, Epoch: 2})
	if err != nil {
		t.Fatalf("Reserve new-generation ticket: %v", err)
	}
	if _, err := fresh.Commit(2); err != nil {
		t.Fatalf("Commit new-generation ticket: %v", err)
	}
	if _, err := fresh.Release(); err != nil {
		t.Fatalf("Release new-generation ticket: %v", err)
	}
	oldRelease, err := committed.Release()
	if err != nil {
		t.Fatalf("old committed ticket Release after generation change: %v", err)
	}
	if oldRelease.Returned != 3 || oldRelease.State != BudgetTicketClosed {
		t.Fatalf("old committed Release receipt=%+v; want Returned 3 closed", oldRelease)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 0 || stats.Reserved != 0 {
		t.Fatalf("after old holder Release: Used=%d Reserved=%d; want 0/0", stats.Used, stats.Reserved)
	}
	if stats := authority.Stats().Categories[category]; stats.GenerationRejects < 2 {
		t.Fatalf("GenerationRejects=%d, want at least the old-generation Reserve and Commit", stats.GenerationRejects)
	}
}

// TestBudgetAuthorityLimitAndSharedChangesStaleReservation: a real authorization change in
// Limits or Shared advances Version and makes an outstanding reservation stale (whole refund).
// This is the contrast with the identical-policy SampleSeq-only publishes above.
func TestBudgetAuthorityLimitAndSharedChangesStaleReservation(t *testing.T) {
	const category BudgetCategory = "dns-cache"
	authority := NewBudgetAuthority()
	base := authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 10},
	}, nil)
	first, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4})
	if err != nil {
		t.Fatalf("Reserve before limit change: %v", err)
	}
	lowerLimit := authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 9},
	}, nil)
	if lowerLimit.Version != base.Version+1 {
		t.Fatalf("limit change Version=%d, want %d", lowerLimit.Version, base.Version+1)
	}
	if receipt, err := first.Commit(4); !errors.Is(err, ErrBudgetStale) ||
		receipt.Returned != 4 || receipt.Charged != 0 || receipt.State != BudgetTicketClosed {
		t.Fatalf("Commit after limit change receipt=%+v err=%v; want stale refund 4 closed", receipt, err)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 0 || stats.Reserved != 0 {
		t.Fatalf("after limit-stale Commit: Used=%d Reserved=%d; want 0/0", stats.Used, stats.Reserved)
	}

	second, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4})
	if err != nil {
		t.Fatalf("Reserve before shared change: %v", err)
	}
	changedShared := authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 9},
	}, map[BudgetUnit]int64{BudgetUnitByte: 5})
	if changedShared.Version != lowerLimit.Version+1 {
		t.Fatalf("shared change Version=%d, want %d", changedShared.Version, lowerLimit.Version+1)
	}
	if receipt, err := second.Commit(4); !errors.Is(err, ErrBudgetStale) || receipt.Returned != 4 {
		t.Fatalf("Commit after shared change receipt=%+v err=%v; want stale refund 4", receipt, err)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 0 || stats.Reserved != 0 {
		t.Fatalf("after shared-stale Commit: Used=%d Reserved=%d; want 0/0", stats.Used, stats.Reserved)
	}
}

// TestBudgetAuthorityStopRefusesNewTicketsAndAllowsReturn: Stop keeps the last-safe snapshot as
// history but closes admission for its generation permanently. The old committed holder returns
// normally; an old still-reserved ticket cannot commit and gets its reservation back. A later
// valid Publish only records diagnostics (SampleSeq/Valid) and cannot reopen this authority;
// starting a new lifecycle requires a fresh BudgetAuthority.
func TestBudgetAuthorityStopRefusesNewTicketsAndAllowsReturn(t *testing.T) {
	const category BudgetCategory = "growth"
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 10},
	}
	active := authorityTestPublishGeneration(t, authority, LevelNormal, 7, limits, nil)
	committed, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4, Epoch: 7})
	if err != nil {
		t.Fatalf("Reserve committed: %v", err)
	}
	if _, err := committed.Commit(4); err != nil {
		t.Fatalf("Commit committed: %v", err)
	}
	pending, err := authority.Reserve(BudgetRequest{Category: category, Amount: 3, Epoch: 7})
	if err != nil {
		t.Fatalf("Reserve pending: %v", err)
	}
	pendingReturn, err := authority.Reserve(BudgetRequest{Category: category, Amount: 2, Epoch: 7})
	if err != nil {
		t.Fatalf("Reserve second pending: %v", err)
	}

	stopped := authority.Stop()
	if stopped.GenerationActive {
		t.Fatal("Stop left GenerationActive true")
	}
	if stopped.Version != active.Version+1 {
		t.Fatalf("Stop Version=%d, want %d", stopped.Version, active.Version+1)
	}
	if stopped.Level != active.Level || stopped.Valid != active.Valid ||
		stopped.SampleSeq != active.SampleSeq || stopped.Generation != active.Generation {
		t.Fatalf("Stop changed last-safe history: %+v; want Level/Valid/SampleSeq/Generation %+v", stopped, active)
	}
	if second := authority.Stop(); second.Version != stopped.Version || second.GenerationActive {
		t.Fatalf("Stop is not idempotent: second=%+v", second)
	}

	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1, Epoch: 7}); !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Reserve after Stop error=%v, want ErrBudgetGeneration", err)
	}
	receipt, err := pending.Commit(3)
	if !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Commit pending ticket after Stop error=%v, want ErrBudgetGeneration", err)
	}
	if receipt.Returned != 3 || receipt.Charged != 0 || receipt.State != BudgetTicketClosed {
		t.Fatalf("pending Commit after Stop receipt=%+v; want refund 3 closed", receipt)
	}
	if receipt, err := pendingReturn.Release(); err != nil {
		t.Fatalf("still-reserved old ticket Release after Stop: %v", err)
	} else if receipt.Returned != 2 || receipt.State != BudgetTicketClosed {
		t.Fatalf("still-reserved Release after Stop receipt=%+v; want Returned 2 closed", receipt)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 4 || stats.Reserved != 0 {
		t.Fatalf("after Stop/pending commit: Used=%d Reserved=%d; want 4/0", stats.Used, stats.Reserved)
	}

	oldRelease, err := committed.Release()
	if err != nil {
		t.Fatalf("old committed holder Release after Stop: %v", err)
	}
	if oldRelease.Returned != 4 || oldRelease.State != BudgetTicketClosed {
		t.Fatalf("old committed Release after Stop receipt=%+v; want Returned 4 closed", oldRelease)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 0 || stats.Reserved != 0 {
		t.Fatalf("after old holder return: Used=%d Reserved=%d; want 0/0", stats.Used, stats.Reserved)
	}

	if !authority.Stopped() || !authority.Stats().Stopped {
		t.Fatal("Stop did not leave the terminal stopped latch")
	}

	// Stop is terminal: a later valid Publication from the same old lifecycle (even with the
	// same zero-compatible generation and limits) must not reopen it. It may record diagnostics
	// (SampleSeq/Valid) only; Version and the last-safe policy stay frozen and Reserve still fails.
	afterStopPublish := authorityTestPublishGeneration(t, authority, LevelNormal, 7, limits, nil)
	if afterStopPublish.GenerationActive {
		t.Fatal("a valid Publish reopened an authority after Stop")
	}
	if afterStopPublish.Version != stopped.Version || afterStopPublish.SampleSeq != stopped.SampleSeq+1 || !afterStopPublish.Valid {
		t.Fatalf("post-Stop Publish snapshot=%+v; want frozen Version %d, SampleSeq %d, Valid true", afterStopPublish, stopped.Version, stopped.SampleSeq+1)
	}
	if afterStopPublish.Level != stopped.Level || afterStopPublish.Limits[category] != stopped.Limits[category] ||
		afterStopPublish.Generation != stopped.Generation {
		t.Fatalf("post-Stop Publish changed last-safe policy: %+v; want %+v", afterStopPublish, stopped)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1, Epoch: 7}); !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Reserve after post-Stop Publish error=%v, want ErrBudgetGeneration", err)
	}
	// A second Stop remains a no-op.
	if again := authority.Stop(); again.Version != stopped.Version || again.GenerationActive {
		t.Fatalf("second Stop changed terminal authority: %+v", again)
	}

	// A new lifecycle is an explicit new object, not a flag an old Service can flip.
	freshAuthority := NewBudgetAuthority()
	reopened := authorityTestPublishGeneration(t, freshAuthority, LevelNormal, 8, limits, nil)
	if !reopened.GenerationActive || reopened.Level != LevelNormal {
		t.Fatalf("fresh authority snapshot=%+v; want active Normal lifecycle", reopened)
	}
	ticket, err := freshAuthority.Reserve(BudgetRequest{Category: category, Amount: 1, Epoch: 8})
	if err != nil {
		t.Fatalf("Reserve in fresh lifecycle: %v", err)
	}
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release in fresh lifecycle: %v", err)
	}
}
