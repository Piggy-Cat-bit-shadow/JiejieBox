package resourceguard

// NEGATIVE CONTROLS (mutation notes; these are intentionally NOT committed as failing tests):
//
//  1. In BudgetAuthority.Reserve, move the capacity arithmetic outside the authority mutex
//     (snapshot `used`/`reserved` into locals, unlock, then write), or drop `account.reserved`
//     from the `outstanding` sum. Either mutation makes two callers both succeed and
//     TestBudgetAuthorityConcurrentReserveNeverOverIssues fail (it repeats 1000 rounds and also
//     fails under -race). Restoring the single-lock check with reserved included turns it green.
//  2. In BudgetTicket.Commit remove `if t.version != authority.snapshot.Version` (do not refund).
//     TestBudgetAuthorityStaleCommitIsRejectedAndRefunded then fails because the stale ticket is
//     charged. Skipping only the refund leaves Used/Reserved non-zero and also fails.
//  3. In BudgetAuthority.Publish clamp `account.used` to the new cap to make the book look
//     balanced, or zero the excess. TestBudgetAuthorityLowerCapKeepsUsedAndCreatesDebt fails on
//     Used==8 (it must stay 8) / Debt==3 / new Reserve refused.
//  4. In BudgetAuthority.Reserve's Borrow branch omit the Shared pool check (only check the
//     category's own Borrow). TestBudgetAuthoritySharedPoolCannotBeBorrowedTwice then sees both
//     categories succeed while `Shared[Byte]` is only 10.
//  5. In BudgetAuthority.Stats sum every category into Units[BudgetUnitByte].Used regardless of
//     Unit (or let Publish change a category's Unit). TestBudgetAuthorityUnitsNeverMix fails.
//
// The test file itself only asserts the correct behaviour. The mutations above are the explicit
// red controls a reviewer can apply one at a time; each has a named failing test.

import (
	"errors"
	"sync"
	"testing"
)

func authorityTestPublish(t *testing.T, authority *BudgetAuthority, level Level, limits map[BudgetCategory]BudgetLimit, shared map[BudgetUnit]int64) BudgetSnapshot {
	t.Helper()
	snapshot, err := authority.Publish(BudgetPublication{
		Level:  level,
		Valid:  true,
		Limits: limits,
		Shared: shared,
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	return snapshot
}

func TestBudgetAuthorityConcurrentReserveNeverOverIssues(t *testing.T) {
	const category BudgetCategory = BudgetCategoryDNSCache
	authority := NewBudgetAuthority()
	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 100},
	}, nil)

	type reserveResult struct {
		ticket *BudgetTicket
		err    error
	}

	const rounds = 1000
	for round := 0; round < rounds; round++ {
		start := make(chan struct{})
		results := make(chan reserveResult, 2)
		var wait sync.WaitGroup
		wait.Add(2)
		for worker := 0; worker < 2; worker++ {
			go func() {
				defer wait.Done()
				<-start
				ticket, err := authority.Reserve(BudgetRequest{
					Category: category,
					Amount:   60,
					Owner:    "concurrency-test",
				})
				results <- reserveResult{ticket: ticket, err: err}
			}()
		}
		close(start)
		first := <-results
		second := <-results
		wait.Wait()

		var winner *BudgetTicket
		losers := 0
		for _, result := range []reserveResult{first, second} {
			if result.ticket != nil {
				if winner != nil {
					t.Fatalf("round %d: two reservations of 60 were both granted against Cap 100", round)
				}
				winner = result.ticket
				if result.err != nil {
					t.Fatalf("round %d: a ticket was returned together with error %v", round, result.err)
				}
				continue
			}
			if !errors.Is(result.err, ErrBudgetExhausted) {
				t.Fatalf("round %d: loser error = %v, want ErrBudgetExhausted", round, result.err)
			}
			losers++
		}
		if winner == nil || losers != 1 {
			t.Fatalf("round %d: winner=%v losers=%d, want exactly one winner and one loser", round, winner != nil, losers)
		}

		stats := authority.Stats()
		categoryStats := stats.Categories[category]
		if categoryStats.Used != 0 || categoryStats.Reserved != 60 {
			t.Fatalf("round %d: ledger Used=%d Reserved=%d after two competing reservations; want 0/60",
				round, categoryStats.Used, categoryStats.Reserved)
		}
		if total := categoryStats.Used + categoryStats.Reserved; total > 100 {
			t.Fatalf("round %d: used+reserved=%d exceeds Cap 100", round, total)
		}
		if unit := stats.Units[BudgetUnitByte]; unit.Used != 0 || unit.Reserved != 60 {
			t.Fatalf("round %d: byte aggregate Used=%d Reserved=%d; want 0/60", round, unit.Used, unit.Reserved)
		}

		receipt, err := winner.Commit(60)
		if err != nil {
			t.Fatalf("round %d: commit: %v", round, err)
		}
		if receipt.Charged != 60 || receipt.Returned != 0 {
			t.Fatalf("round %d: commit receipt = %+v", round, receipt)
		}
		if stats := authority.Stats(); stats.Categories[category].Used != 60 || stats.Categories[category].Reserved != 0 {
			t.Fatalf("round %d: ledger after commit = %+v", round, stats.Categories[category])
		}
		if _, err := winner.Release(); err != nil {
			t.Fatalf("round %d: release: %v", round, err)
		}
		if stats := authority.Stats(); stats.Categories[category].Used != 0 || stats.Categories[category].Reserved != 0 {
			t.Fatalf("round %d: ledger after release = %+v", round, stats.Categories[category])
		}
	}

	stats := authority.Stats()
	categoryStats := stats.Categories[category]
	if categoryStats.Granted != rounds || categoryStats.Refused != rounds {
		t.Fatalf("after %d rounds: Granted=%d Refused=%d; want %d/%d",
			rounds, categoryStats.Granted, categoryStats.Refused, rounds, rounds)
	}
	if categoryStats.Peak != 60 {
		t.Fatalf("Peak=%d; want 60 (one 60-byte reservation, never two)", categoryStats.Peak)
	}
}

func TestBudgetAuthorityStaleCommitIsRejectedAndRefunded(t *testing.T) {
	const category BudgetCategory = "dns-cache"
	authority := NewBudgetAuthority()
	first := authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 10},
	}, nil)
	if first.Version != 1 {
		t.Fatalf("first Version=%d, want 1", first.Version)
	}
	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 6, Owner: "stale-test"})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if ticket.Version() != first.Version {
		t.Fatalf("ticket Version=%d, want %d", ticket.Version(), first.Version)
	}

	second := authorityTestPublish(t, authority, LevelArmed, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 10},
	}, nil)
	if second.Version != first.Version+1 {
		t.Fatalf("second Version=%d, want %d", second.Version, first.Version+1)
	}

	receipt, err := ticket.Commit(6)
	if !errors.Is(err, ErrBudgetStale) {
		t.Fatalf("stale Commit error=%v, want ErrBudgetStale", err)
	}
	if receipt.Charged != 0 || receipt.Returned != 6 || receipt.Held != 0 || receipt.State != BudgetTicketClosed {
		t.Fatalf("stale Commit receipt = %+v; want Charged 0, Returned 6, Held 0, Closed", receipt)
	}
	if state := ticket.State(); state != BudgetTicketClosed {
		t.Fatalf("stale ticket state=%v, want closed", state)
	}
	stats := authority.Stats()
	categoryStats := stats.Categories[category]
	if categoryStats.Used != 0 || categoryStats.Reserved != 0 || categoryStats.Debt != 0 {
		t.Fatalf("after stale Commit: Used=%d Reserved=%d Debt=%d; want all zero",
			categoryStats.Used, categoryStats.Reserved, categoryStats.Debt)
	}
	if categoryStats.StaleRejects != 1 {
		t.Fatalf("StaleRejects=%d, want 1", categoryStats.StaleRejects)
	}
	if stats.Units[BudgetUnitByte].Reserved != 0 {
		t.Fatalf("byte aggregate Reserved=%d after stale Commit, want 0", stats.Units[BudgetUnitByte].Reserved)
	}

	// The ticket was closed by the stale rejection; neither another Commit nor Release can refund it again.
	if _, err := ticket.Commit(6); !errors.Is(err, ErrBudgetTicketInactive) {
		t.Fatalf("Commit after stale close error=%v, want ErrBudgetTicketInactive", err)
	}
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release after stale close: %v", err)
	}
	if after := authority.Stats(); after.Categories[category].Used != 0 || after.Categories[category].Reserved != 0 {
		t.Fatalf("ledger changed after the closed ticket was committed/released again: %+v", after.Categories[category])
	}

	// A reservation made at the current version still works normally.
	current, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4, Owner: "current"})
	if err != nil {
		t.Fatalf("Reserve at current version: %v", err)
	}
	if _, err := current.Commit(4); err != nil {
		t.Fatalf("Commit at current version: %v", err)
	}
	if _, err := current.Release(); err != nil {
		t.Fatalf("Release at current version: %v", err)
	}
}

func TestBudgetAuthorityPartialCommitReturnsDifference(t *testing.T) {
	const category BudgetCategory = "growth"
	authority := NewBudgetAuthority()
	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 10},
	}, nil)

	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 8, Owner: "partial"})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	receipt, err := ticket.Commit(3)
	if err != nil {
		t.Fatalf("Commit(3): %v", err)
	}
	if receipt.Charged != 3 || receipt.Returned != 5 || receipt.Held != 3 || receipt.State != BudgetTicketCommitted {
		t.Fatalf("Commit(3) receipt = %+v; want Charged 3 Returned 5 Held 3 Committed", receipt)
	}
	stats := authority.Stats()
	categoryStats := stats.Categories[category]
	if categoryStats.Used != 3 || categoryStats.Reserved != 0 || categoryStats.Peak != 8 {
		t.Fatalf("after Commit(3): Used=%d Reserved=%d Peak=%d; want 3/0/8",
			categoryStats.Used, categoryStats.Reserved, categoryStats.Peak)
	}
	if unit := stats.Units[BudgetUnitCount]; unit.Used != 3 || unit.Reserved != 0 {
		t.Fatalf("count aggregate after Commit(3): Used=%d Reserved=%d; want 3/0", unit.Used, unit.Reserved)
	}
	if ticket.State() != BudgetTicketCommitted {
		t.Fatalf("ticket state=%v, want committed", ticket.State())
	}
	if ticket.Reserved() != 0 || ticket.Held() != 3 {
		t.Fatalf("ticket Reserved=%d Held=%d, want 0/3", ticket.Reserved(), ticket.Held())
	}

	// A second Commit is not another charge and does not steal anything.
	if _, err := ticket.Commit(2); !errors.Is(err, ErrBudgetTicketInactive) {
		t.Fatalf("second Commit error=%v, want ErrBudgetTicketInactive", err)
	}
	if again := authority.Stats().Categories[category]; again.Used != 3 || again.Reserved != 0 {
		t.Fatalf("ledger changed after second Commit: %+v", again)
	}

	// Commit(actual) outside [0, reserved] is refused without changing the reservation.
	over, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4, Owner: "over"})
	if err != nil {
		t.Fatalf("Reserve for over-commit: %v", err)
	}
	if _, err := over.Commit(5); !errors.Is(err, ErrBudgetInvalidAmount) {
		t.Fatalf("Commit(5) on reserved 4 error=%v, want ErrBudgetInvalidAmount", err)
	}
	before := authority.Stats().Categories[category]
	if before.Used != 3 || before.Reserved != 4 {
		t.Fatalf("failed over-commit changed ledger: Used=%d Reserved=%d; want 3/4", before.Used, before.Reserved)
	}
	if over.State() != BudgetTicketReserved {
		t.Fatalf("failed over-commit changed ticket state=%v", over.State())
	}
	if _, err := over.Cancel(); err != nil {
		t.Fatalf("Cancel over-commit ticket: %v", err)
	}

	if released, err := ticket.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	} else if released.Returned != 3 || released.Held != 0 || released.State != BudgetTicketClosed {
		t.Fatalf("Release receipt = %+v; want Returned 3 Held 0 Closed", released)
	}
	if after := authority.Stats().Categories[category]; after.Used != 0 || after.Reserved != 0 {
		t.Fatalf("after Release: Used=%d Reserved=%d; want zero", after.Used, after.Reserved)
	}
}

func TestBudgetAuthorityCancelAndReleaseAreIdempotent(t *testing.T) {
	const category BudgetCategory = "growth"
	authority := NewBudgetAuthority()
	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 10},
	}, nil)

	// Cancel a reservation; repeating Cancel and then Release never refund a second time.
	cancelled, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4})
	if err != nil {
		t.Fatalf("Reserve for Cancel: %v", err)
	}
	receipt, err := cancelled.Cancel()
	if err != nil || receipt.Returned != 4 || receipt.State != BudgetTicketClosed {
		t.Fatalf("first Cancel receipt=%+v err=%v; want Returned 4 Closed", receipt, err)
	}
	for i := 0; i < 2; i++ {
		again, err := cancelled.Cancel()
		if err != nil || again.Returned != 0 {
			t.Fatalf("repeat Cancel #%d = %+v err=%v; want zero/nil", i, again, err)
		}
		released, err := cancelled.Release()
		if err != nil || released.Returned != 0 {
			t.Fatalf("Release after Cancel #%d = %+v err=%v; want zero/nil", i, released, err)
		}
		cancelledState := authority.Stats().Categories[category]
		if cancelledState.Used != 0 || cancelledState.Reserved != 0 {
			t.Fatalf("double Cancel/Release refunded the ledger: Used=%d Reserved=%d",
				cancelledState.Used, cancelledState.Reserved)
		}
	}

	// Commit then attempt Cancel (refused, no ledger change), then double Release.
	committed, err := authority.Reserve(BudgetRequest{Category: category, Amount: 5})
	if err != nil {
		t.Fatalf("Reserve for Commit: %v", err)
	}
	if _, err := committed.Commit(5); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := committed.Cancel(); !errors.Is(err, ErrBudgetTicketState) {
		t.Fatalf("Cancel after Commit error=%v, want ErrBudgetTicketState", err)
	}
	if stats := authority.Stats().Categories[category]; stats.Used != 5 || stats.Reserved != 0 {
		t.Fatalf("Cancel after Commit changed ledger: Used=%d Reserved=%d", stats.Used, stats.Reserved)
	}
	releaseOne, err := committed.Release()
	if err != nil || releaseOne.Returned != 5 {
		t.Fatalf("first Release = %+v err=%v; want Returned 5", releaseOne, err)
	}
	for i := 0; i < 2; i++ {
		again, err := committed.Release()
		if err != nil || again.Returned != 0 {
			t.Fatalf("repeat Release #%d = %+v err=%v; want zero/nil", i, again, err)
		}
		if stats := authority.Stats().Categories[category]; stats.Used != 0 || stats.Reserved != 0 {
			t.Fatalf("double Release refunded the ledger: Used=%d Reserved=%d", stats.Used, stats.Reserved)
		}
	}

	// Release is also the failure-return spelling for a ticket that was never committed.
	failed, err := authority.Reserve(BudgetRequest{Category: category, Amount: 3})
	if err != nil {
		t.Fatalf("Reserve for failed return: %v", err)
	}
	if receipt, err := failed.Release(); err != nil || receipt.Returned != 3 {
		t.Fatalf("Release before Commit = %+v err=%v; want Returned 3", receipt, err)
	}
	if receipt, err := failed.Release(); err != nil || receipt.Returned != 0 {
		t.Fatalf("repeat Release before Commit = %+v err=%v; want zero/nil", receipt, err)
	}
	final := authority.Stats().Categories[category]
	if final.Used != 0 || final.Reserved != 0 || final.Debt != 0 {
		t.Fatalf("final ledger not empty: %+v", final)
	}
	if final.Granted != 3 {
		t.Fatalf("Granted=%d, want 3", final.Granted)
	}
}

func TestBudgetAuthorityLowerCapKeepsUsedAndCreatesDebt(t *testing.T) {
	const category BudgetCategory = "growth"
	authority := NewBudgetAuthority()
	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 10},
	}, nil)
	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 8})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if _, err := ticket.Commit(8); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	// Publish a lower cap. Used must NOT be truncated: the truth is 8 while the cap is 5.
	lowered := authorityTestPublish(t, authority, LevelCritical, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 5},
	}, nil)
	if lowered.Level != LevelCritical {
		t.Fatalf("published Level=%v, want Critical", lowered.Level)
	}
	stats := authority.Stats()
	categoryStats := stats.Categories[category]
	if categoryStats.Cap != 5 || categoryStats.Used != 8 || categoryStats.Debt != 3 || categoryStats.Reserved != 0 {
		t.Fatalf("after lowering cap: Cap=%d Used=%d Debt=%d Reserved=%d; want 5/8/3/0",
			categoryStats.Cap, categoryStats.Used, categoryStats.Debt, categoryStats.Reserved)
	}
	if ticket.Revoked() {
		t.Fatal("a normal (non-Borrow) committed ticket was force-revoked by a cap decrease")
	}
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1}); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("new Reserve with debt error=%v, want ErrBudgetExhausted", err)
	}
	if afterRefusal := authority.Stats().Categories[category]; afterRefusal.Reserved != 0 || afterRefusal.Used != 8 {
		t.Fatalf("refused Reserve changed ledger: %+v", afterRefusal)
	}

	// Releasing part of the holding lowers debt; another 1 is still refused while 6 > 5.
	shrunk, err := ticket.Shrink(2)
	if err != nil {
		t.Fatalf("Shrink(2): %v", err)
	}
	if shrunk.Returned != 2 || shrunk.Held != 6 || shrunk.State != BudgetTicketCommitted {
		t.Fatalf("Shrink(2) receipt = %+v; want Returned 2 Held 6 Committed", shrunk)
	}
	afterShrink := authority.Stats().Categories[category]
	if afterShrink.Used != 6 || afterShrink.Debt != 1 {
		t.Fatalf("after Shrink(2): Used=%d Debt=%d; want 6/1", afterShrink.Used, afterShrink.Debt)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1}); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("new Reserve while still in debt error=%v, want ErrBudgetExhausted", err)
	}

	// Full release clears the debt; only now does a new reservation fit under the new cap.
	released, err := ticket.Release()
	if err != nil {
		t.Fatalf("Release: %v", err)
	}
	if released.Returned != 6 || released.Held != 0 {
		t.Fatalf("Release receipt = %+v; want Returned 6 Held 0", released)
	}
	cleared := authority.Stats().Categories[category]
	if cleared.Used != 0 || cleared.Debt != 0 || cleared.Reserved != 0 {
		t.Fatalf("after release: Used=%d Debt=%d Reserved=%d; want all zero", cleared.Used, cleared.Debt, cleared.Reserved)
	}
	replacement, err := authority.Reserve(BudgetRequest{Category: category, Amount: 5})
	if err != nil {
		t.Fatalf("Reserve at the reduced Cap after release: %v", err)
	}
	if _, err := replacement.Release(); err != nil {
		t.Fatalf("Release replacement: %v", err)
	}
}

func TestBudgetAuthoritySharedPoolCannotBeBorrowedTwice(t *testing.T) {
	const (
		categoryA BudgetCategory = "borrower-a"
		categoryB BudgetCategory = "borrower-b"
	)
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		categoryA: {Unit: BudgetUnitByte, Cap: 0, Borrow: 10},
		categoryB: {Unit: BudgetUnitByte, Cap: 0, Borrow: 10},
	}
	authorityTestPublish(t, authority, LevelNormal, limits, map[BudgetUnit]int64{BudgetUnitByte: 10})

	first, err := authority.Reserve(BudgetRequest{Category: categoryA, Amount: 10, Borrow: true, Owner: "a"})
	if err != nil {
		t.Fatalf("first borrow: %v", err)
	}
	// The whole shared pool is promised to A; B cannot also borrow it.
	if _, err := authority.Reserve(BudgetRequest{Category: categoryB, Amount: 1, Borrow: true, Owner: "b"}); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("second category borrow error=%v, want ErrBudgetExhausted", err)
	}
	stats := authority.Stats()
	if stats.Categories[categoryA].Reserved != 10 || stats.Categories[categoryB].Reserved != 0 {
		t.Fatalf("reserved after first borrow: A=%d B=%d; want 10/0",
			stats.Categories[categoryA].Reserved, stats.Categories[categoryB].Reserved)
	}
	if unit := stats.Units[BudgetUnitByte]; unit.SharedLimit != 10 || unit.SharedBorrowed != 10 ||
		unit.SharedAvailable != 0 || unit.SharedDebt != 0 || unit.Borrowed != 10 {
		t.Fatalf("shared unit stats after first borrow: %+v; want Limit 10 Borrowed 10 Available 0 Debt 0", unit)
	}

	if receipt, err := first.Commit(10); err != nil {
		t.Fatalf("Commit borrowed amount: %v", err)
	} else if receipt.Charged != 10 || receipt.Returned != 0 {
		t.Fatalf("borrow Commit receipt = %+v", receipt)
	}
	afterCommit := authority.Stats().Units[BudgetUnitByte]
	if afterCommit.SharedBorrowed != 10 || afterCommit.Used != 10 || afterCommit.Borrowed != 10 {
		t.Fatalf("after borrowing Commit: %+v; want SharedBorrowed/Used/Borrowed all 10", afterCommit)
	}

	if _, err := first.Release(); err != nil {
		t.Fatalf("Release borrowed amount: %v", err)
	}
	if unit := authority.Stats().Units[BudgetUnitByte]; unit.SharedBorrowed != 0 || unit.SharedAvailable != 10 || unit.Borrowed != 0 {
		t.Fatalf("after borrow Release: %+v; want SharedBorrowed 0 SharedAvailable 10 Borrowed 0", unit)
	}
	second, err := authority.Reserve(BudgetRequest{Category: categoryB, Amount: 10, Borrow: true, Owner: "b"})
	if err != nil {
		t.Fatalf("B cannot borrow the returned shared amount: %v", err)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: categoryA, Amount: 1, Borrow: true, Owner: "a"}); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("A borrowed shared amount a second time while B holds it: error=%v, want ErrBudgetExhausted", err)
	}
	if _, err := second.Release(); err != nil {
		t.Fatalf("Release B: %v", err)
	}
}

func TestBudgetAuthorityLoweredSharedRevokesBorrowAndKeepsDebt(t *testing.T) {
	const category BudgetCategory = "borrower"
	authority := NewBudgetAuthority()
	limits := map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 0, Borrow: 10},
	}
	authorityTestPublish(t, authority, LevelNormal, limits, map[BudgetUnit]int64{BudgetUnitByte: 10})
	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 10, Borrow: true})
	if err != nil {
		t.Fatalf("Reserve borrow: %v", err)
	}
	if _, err := ticket.Commit(10); err != nil {
		t.Fatalf("Commit borrow: %v", err)
	}

	// Lower the shared pool below the already-outstanding borrow. Nothing is rewritten: the debt is
	// visible and the ticket is asked (cooperatively) to return the excess.
	authorityTestPublish(t, authority, LevelCritical, limits, map[BudgetUnit]int64{BudgetUnitByte: 4})
	if !ticket.Revoked() {
		t.Fatal("outstanding borrow was not marked Revoked after the shared pool fell below it")
	}
	stats := authority.Stats()
	if unit := stats.Units[BudgetUnitByte]; unit.SharedLimit != 4 || unit.SharedBorrowed != 10 ||
		unit.SharedDebt != 6 || unit.SharedAvailable != 0 || unit.Used != 10 {
		t.Fatalf("after shared reduction: %+v; want limit 4 borrowed 10 debt 6 available 0 used 10", unit)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1, Borrow: true}); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("new borrow while shared debt exists error=%v, want ErrBudgetExhausted", err)
	}

	// Shrink to the new shared limit clears SharedDebt but the flag stays sticky for the owner.
	if receipt, err := ticket.Shrink(6); err != nil {
		t.Fatalf("Shrink to new shared limit: %v", err)
	} else if receipt.Held != 4 || receipt.Returned != 6 {
		t.Fatalf("Shrink receipt = %+v; want Held 4 Returned 6", receipt)
	}
	if after := authority.Stats().Units[BudgetUnitByte]; after.SharedDebt != 0 || after.SharedBorrowed != 4 || after.Used != 4 {
		t.Fatalf("after Shrink: %+v; want SharedDebt 0 SharedBorrowed 4 Used 4", after)
	}
	if !ticket.Revoked() {
		t.Fatal("Revoked cleared itself before the ticket was closed; the owner's safe-point check would be lost")
	}
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release remainder: %v", err)
	}
	if after := authority.Stats().Units[BudgetUnitByte]; after.Used != 0 || after.SharedBorrowed != 0 || after.SharedAvailable != 4 {
		t.Fatalf("after Release: %+v; want Used 0 SharedBorrowed 0 SharedAvailable 4", after)
	}
}

func TestBudgetAuthorityInvalidPublicationTightensLevelWithoutWideningPolicy(t *testing.T) {
	const category BudgetCategory = "dns-cache"
	authority := NewBudgetAuthority()
	initial := authority.Snapshot()
	if initial.Version != 0 || initial.SampleSeq != 0 || initial.Valid || initial.Level != LevelNormal || !initial.GenerationActive {
		t.Fatalf("initial snapshot=%+v; want Version 0 SampleSeq 0 Valid false Normal active", initial)
	}

	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 10},
	}, map[BudgetUnit]int64{BudgetUnitByte: 5})
	armed := authorityTestPublish(t, authority, LevelArmed, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitByte, Cap: 4},
	}, map[BudgetUnit]int64{BudgetUnitByte: 2})
	if armed.Version != 2 || armed.Level != LevelArmed || armed.Limits[category].Cap != 4 {
		t.Fatalf("armed publication=%+v; want Version 2 Armed Cap 4", armed)
	}

	// Invalid observation: its Critical Level is a conservative tightening from Armed and is
	// adopted with one authorization Version bump. The huge caps and the new generation it also
	// carries must not take effect: the previous Limits/Shared are the last-safe policy (an
	// invalid publication cannot widen a cap or move the active generation).
	invalid, err := authority.Publish(BudgetPublication{
		Level:      LevelCritical,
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
	if invalid.Version != armed.Version+1 {
		t.Fatalf("invalid tightening Version=%d, want %d", invalid.Version, armed.Version+1)
	}
	if invalid.SampleSeq != armed.SampleSeq+1 {
		t.Fatalf("invalid SampleSeq=%d, want %d", invalid.SampleSeq, armed.SampleSeq+1)
	}
	if invalid.Valid {
		t.Fatal("invalid publication reports Valid true")
	}
	if invalid.Generation != armed.Generation || invalid.GenerationActive != armed.GenerationActive {
		t.Fatalf("invalid publication changed generation: %+v; want %+v", invalid, armed)
	}
	if invalid.Level != LevelCritical {
		t.Fatalf("invalid publication Level=%v; want conservatively tightened Critical", invalid.Level)
	}
	if invalid.Limits[category] != armed.Limits[category] {
		t.Fatalf("invalid publication widened Limits: %+v; want last-safe %+v", invalid.Limits[category], armed.Limits[category])
	}
	if invalid.Shared[BudgetUnitByte] != 2 {
		t.Fatalf("invalid publication changed Shared to %d; want last-safe 2", invalid.Shared[BudgetUnitByte])
	}

	// Last-safe caps remain usable; the skipped huge cap is not usable; reservations are at the new version.
	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 4})
	if err != nil {
		t.Fatalf("Reserve at last-safe cap: %v", err)
	}
	if ticket.Version() != invalid.Version {
		t.Fatalf("ticket Version=%d, want invalid publication's version %d", ticket.Version(), invalid.Version)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: category, Amount: 1}); !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("Reserve above last-safe cap error=%v, want ErrBudgetExhausted", err)
	}
	if _, err := ticket.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
}

func TestBudgetAuthorityUnitsNeverMix(t *testing.T) {
	const (
		categoryDNS      BudgetCategory = "dns-cache"
		categoryGrowth   BudgetCategory = "growth"
		categoryGeometry BudgetCategory = "growth-geometry"
		categoryUnknown  BudgetCategory = "unknown-side"
	)
	authority := NewBudgetAuthority()
	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		categoryDNS:      {Unit: BudgetUnitByte, Cap: 100},
		categoryGrowth:   {Unit: BudgetUnitCount, Cap: 10},
		categoryGeometry: {Unit: BudgetUnitCount, Cap: 10},
		categoryUnknown:  {Unit: BudgetUnitUnknown, Cap: 5},
	}, nil)

	commit := func(category BudgetCategory, amount int64) {
		t.Helper()
		ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: amount})
		if err != nil {
			t.Fatalf("Reserve(%s,%d): %v", category, amount, err)
		}
		if _, err := ticket.Commit(amount); err != nil {
			t.Fatalf("Commit(%s,%d): %v", category, amount, err)
		}
	}
	commit(categoryDNS, 30)
	commit(categoryGrowth, 4)
	commit(categoryGeometry, 2)
	commit(categoryUnknown, 1)

	stats := authority.Stats()
	if stats.Units[BudgetUnitByte].Used != 30 {
		t.Fatalf("byte Used=%d; count/geometry/unknown must not be added to bytes (want 30)", stats.Units[BudgetUnitByte].Used)
	}
	if stats.Units[BudgetUnitCount].Used != 6 {
		t.Fatalf("count Used=%d; want growth 4 + geometry 2 = 6", stats.Units[BudgetUnitCount].Used)
	}
	if stats.Units[BudgetUnitUnknown].Used != 1 {
		t.Fatalf("unknown Used=%d; want 1", stats.Units[BudgetUnitUnknown].Used)
	}
	if stats.Categories[categoryDNS].Used != 30 || stats.Categories[categoryGrowth].Used != 4 ||
		stats.Categories[categoryGeometry].Used != 2 || stats.Categories[categoryUnknown].Used != 1 {
		t.Fatalf("per-category usage wrong: %+v", stats.Categories)
	}

	// Changing a category's unit after it has an account would reinterpret its history: refused,
	// with neither version nor snapshot changing.
	before := authority.Snapshot()
	if _, err := authority.Publish(BudgetPublication{
		Level: LevelNormal,
		Valid: true,
		Limits: map[BudgetCategory]BudgetLimit{
			categoryDNS:      {Unit: BudgetUnitCount, Cap: 100},
			categoryGrowth:   {Unit: BudgetUnitCount, Cap: 10},
			categoryGeometry: {Unit: BudgetUnitCount, Cap: 10},
			categoryUnknown:  {Unit: BudgetUnitUnknown, Cap: 5},
		},
	}); !errors.Is(err, ErrBudgetUnitMismatch) {
		t.Fatalf("unit-changing Publish error=%v, want ErrBudgetUnitMismatch", err)
	}
	after := authority.Snapshot()
	if after.Version != before.Version || after.Limits[categoryDNS].Unit != BudgetUnitByte {
		t.Fatalf("rejected Publish changed snapshot: before=%+v after=%+v", before, after)
	}
	if got := authority.Stats().Units[BudgetUnitByte].Used; got != 30 {
		t.Fatalf("byte Used after rejected Publish=%d, want 30", got)
	}

	// An unpublished category is refused, not guessed into any unit (especially not bytes).
	beforeStats := authority.Stats()
	if _, err := authority.Reserve(BudgetRequest{Category: "never-published", Amount: 1}); !errors.Is(err, ErrBudgetUnknownCategory) {
		t.Fatalf("unknown category error=%v, want ErrBudgetUnknownCategory", err)
	}
	if _, err := authority.Reserve(BudgetRequest{Category: "never-published", Amount: 1, Borrow: true}); !errors.Is(err, ErrBudgetUnknownCategory) {
		t.Fatalf("unknown category borrow error=%v, want ErrBudgetUnknownCategory", err)
	}
	if afterStats := authority.Stats(); afterStats.Units[BudgetUnitByte].Used != beforeStats.Units[BudgetUnitByte].Used {
		t.Fatalf("unknown category changed byte Used from %d to %d",
			beforeStats.Units[BudgetUnitByte].Used, afterStats.Units[BudgetUnitByte].Used)
	}

	// Snapshot copies are safe to mutate: the authority's own copy is unchanged.
	leaked := authority.Snapshot()
	leaked.Limits[categoryDNS] = BudgetLimit{Unit: BudgetUnitByte, Cap: 1}
	leaked.Shared[BudgetUnitByte] = 1
	if fresh := authority.Snapshot(); fresh.Limits[categoryDNS].Cap != 100 || fresh.Shared[BudgetUnitByte] != 0 {
		t.Fatalf("mutating Snapshot copy changed the authority: %+v %+v", fresh.Limits[categoryDNS], fresh.Shared)
	}
}

func TestBudgetAuthorityInvalidPolicyAndRemovalAreRefused(t *testing.T) {
	const category BudgetCategory = "growth"
	authority := NewBudgetAuthority()
	authorityTestPublish(t, authority, LevelNormal, map[BudgetCategory]BudgetLimit{
		category: {Unit: BudgetUnitCount, Cap: 10},
	}, nil)
	if _, err := authority.Publish(BudgetPublication{
		Valid: true,
		Limits: map[BudgetCategory]BudgetLimit{
			category: {Unit: BudgetUnitCount, Floor: 11, Cap: 10},
		},
	}); !errors.Is(err, ErrBudgetInvalidPolicy) {
		t.Fatalf("Floor > Cap Publish error=%v, want ErrBudgetInvalidPolicy", err)
	}
	if _, err := authority.Publish(BudgetPublication{
		Valid: true,
		Limits: map[BudgetCategory]BudgetLimit{
			category: {Unit: BudgetUnitCount, Cap: -1},
		},
	}); !errors.Is(err, ErrBudgetInvalidPolicy) {
		t.Fatalf("negative Cap Publish error=%v, want ErrBudgetInvalidPolicy", err)
	}

	ticket, err := authority.Reserve(BudgetRequest{Category: category, Amount: 3})
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if _, err := ticket.Commit(3); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := authority.Publish(BudgetPublication{
		Valid:  true,
		Limits: map[BudgetCategory]BudgetLimit{},
	}); !errors.Is(err, ErrBudgetCategoryInUse) {
		t.Fatalf("removing an in-use category error=%v, want ErrBudgetCategoryInUse", err)
	}
	if state := authority.Stats().Categories[category]; state.Used != 3 {
		t.Fatalf("rejected removal changed ledger: Used=%d", state.Used)
	}
	if _, err := ticket.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := authority.Publish(BudgetPublication{
		Valid:  true,
		Limits: map[BudgetCategory]BudgetLimit{},
	}); err != nil {
		t.Fatalf("removing a drained category should be allowed: %v", err)
	}
}
