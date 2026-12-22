package resourceguard

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestGuardWithAuthorityInstallsPlanBeforePublishingVersion deterministically pauses the
// authority Advance between installing the new gate plan and publishing appliedVersion. A
// concurrent AcquireFor must not slip through the old plan/old-version fast path: it blocks on
// guard.access until the plan and version are one published state. A mutation that stores
// appliedVersion before setPlan makes the hook-time check (Version still old) and the blocked
// Acquire assertion fail.
func TestGuardWithAuthorityInstallsPlanBeforePublishingVersion(t *testing.T) {
	authority := NewBudgetAuthority()
	config := Config{Limit: 8, Queue: 8, Wait: time.Second}
	guard := NewGuardWithAuthority(config, authority)
	if got := guard.Advance(); got != LevelNormal {
		t.Fatalf("initial Advance=%v, want Normal", got)
	}
	if _, err := authority.Publish(BudgetPublication{Level: LevelCritical, Valid: true}); err != nil {
		t.Fatalf("Publish Critical: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	guard.authorityAfterPlanTestHook = func() {
		close(entered)
		<-release
	}
	advanceDone := make(chan Level, 1)
	go func() { advanceDone <- guard.Advance() }()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Advance never reached the plan-installed test hook")
	}

	// We are inside guard.access after gate.setPlan(Critical) and before the version commit.
	if version := guard.appliedVersion.Load(); version != 0 {
		t.Fatalf("appliedVersion=%d while paused after plan install, want old 0 (version must be published last)", version)
	}
	if limit := guard.gate.Stats().Limit; limit != config.planFor(LevelCritical).limit {
		t.Fatalf("gate.Limit=%d at hook, want Critical plan %d", limit, config.planFor(LevelCritical).limit)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	acquired := make(chan error, 1)
	go func() {
		permit, err := guard.AcquireFor(ctx, ClassNormal, "")
		if permit != nil {
			permit.Release()
		}
		acquired <- err
	}()
	select {
	case err := <-acquired:
		t.Fatalf("AcquireFor escaped while the plan update was half-published (err=%v)", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	if got := <-advanceDone; got != LevelCritical {
		t.Fatalf("Advance returned %v, want Critical", got)
	}
	guard.authorityAfterPlanTestHook = nil
	select {
	case err := <-acquired:
		if err != nil {
			t.Fatalf("AcquireFor after plan/version publish: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("AcquireFor did not finish after the plan/version publish")
	}
	if stats := guard.Stats(); stats.Transitions != 1 || stats.Gate.Limit != config.planFor(LevelCritical).limit {
		t.Fatalf("post-Advance Stats=%+v; want one transition and Critical gate plan", stats)
	}
}

// TestGuardWithAuthorityQueuedWaiterRevalidatesGeneration: a caller queued under generation 1
// must not receive a permit after the authority switches to generation 2, even though the plan
// shape (limit 1) is unchanged. Gate hands the slot over under its existing FIFO policy; the
// authority-backed acquire loop re-reads the snapshot before returning the permit, releases it
// and reports ErrBudgetGeneration. A fresh generation-2 caller then succeeds normally.
func TestGuardWithAuthorityQueuedWaiterRevalidatesGeneration(t *testing.T) {
	authority := NewBudgetAuthority()
	if _, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: true, Generation: 1}); err != nil {
		t.Fatalf("Publish generation 1: %v", err)
	}
	config := Config{Limit: 1, Queue: 1, Wait: 5 * time.Second}
	guard := NewGuardWithAuthority(config, authority)

	first, err := guard.AcquireFor(context.Background(), ClassNormal, "")
	if err != nil {
		t.Fatalf("first AcquireFor: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		permit *Permit
		err    error
	}
	queued := make(chan result, 1)
	go func() {
		permit, err := guard.AcquireFor(ctx, ClassNormal, "")
		queued <- result{permit: permit, err: err}
	}()
	deadline := time.Now().Add(2 * time.Second)
	for guard.gate.Stats().Waiters != 1 {
		if time.Now().After(deadline) {
			t.Fatal("second AcquireFor never queued at the Limit 1 gate")
		}
		time.Sleep(time.Millisecond)
	}

	if _, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: true, Generation: 2}); err != nil {
		t.Fatalf("Publish generation 2: %v", err)
	}
	guard.Advance() // same level, so the gate plan stays Limit 1; appliedVersion moves to gen2's version
	first.Release()

	var got result
	select {
	case got = <-queued:
	case <-time.After(3 * time.Second):
		t.Fatal("queued AcquireFor did not complete after the slot was released")
	}
	if got.permit != nil || !errors.Is(got.err, ErrBudgetGeneration) {
		t.Fatalf("queued old-generation acquire permit=%v err=%v; want nil/ErrBudgetGeneration", got.permit, got.err)
	}
	if stats := guard.gate.Stats(); stats.Inflight != 0 || stats.Waiters != 0 {
		t.Fatalf("gate after old-generation rejection: Inflight=%d Waiters=%d; want 0/0", stats.Inflight, stats.Waiters)
	}

	fresh, err := guard.AcquireFor(context.Background(), ClassNormal, "")
	if err != nil {
		t.Fatalf("fresh generation-2 AcquireFor: %v", err)
	}
	if fresh == nil {
		t.Fatal("fresh generation-2 AcquireFor returned a nil permit without error")
	}
	fresh.Release()
	if stats := guard.gate.Stats(); stats.Inflight != 0 {
		t.Fatalf("gate Inflight after fresh Release=%d, want 0", stats.Inflight)
	}
}

// TestGuardWithAuthorityStoppedGenerationRefusesAcquire: after Stop, the last-safe Level remains
// readable as history but no new AcquireFor may succeed; old holders still Release. Stop is
// terminal: a later valid publication cannot reopen this authority or guard; a fresh authority +
// guard is the explicit new lifecycle.
func TestGuardWithAuthorityStoppedGenerationRefusesAcquire(t *testing.T) {
	authority := NewBudgetAuthority()
	if _, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: true, Generation: 4}); err != nil {
		t.Fatalf("Publish generation 4: %v", err)
	}
	guard := NewGuardWithAuthority(Config{Limit: 2, Queue: 1, Wait: time.Second}, authority)
	held, err := guard.AcquireFor(context.Background(), ClassNormal, "")
	if err != nil {
		t.Fatalf("Acquire before Stop: %v", err)
	}

	authority.Stop()
	guard.Advance()
	if got := guard.Level(); got != LevelNormal {
		t.Fatalf("last-safe Level after Stop=%v, want Normal history", got)
	}
	if _, err := guard.AcquireFor(context.Background(), ClassNormal, ""); !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Acquire after Stop error=%v, want ErrBudgetGeneration", err)
	}
	held.Release()
	if stats := guard.gate.Stats(); stats.Inflight != 0 {
		t.Fatalf("Inflight after Release after Stop=%d, want 0", stats.Inflight)
	}
	if stats := guard.Stats(); stats.BudgetGenerationActive {
		t.Fatal("GuardStats still reports GenerationActive after Stop")
	}

	// A valid publication after Stop cannot reopen the old authority/guard.
	if _, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: true, Generation: 5}); err != nil {
		t.Fatalf("Publish reopened generation 5: %v", err)
	}
	guard.Advance()
	if stats := guard.Stats(); stats.BudgetGenerationActive {
		t.Fatal("post-Stop Publish reactivated admission in GuardStats")
	}
	if _, err := guard.AcquireFor(context.Background(), ClassNormal, ""); !errors.Is(err, ErrBudgetGeneration) {
		t.Fatalf("Acquire after post-Stop Publish error=%v, want ErrBudgetGeneration", err)
	}

	// The explicit new lifecycle is a new authority bound to a new guard.
	freshAuthority := NewBudgetAuthority()
	if _, err := freshAuthority.Publish(BudgetPublication{Level: LevelNormal, Valid: true, Generation: 6}); err != nil {
		t.Fatalf("Publish fresh authority generation 6: %v", err)
	}
	freshGuard := NewGuardWithAuthority(Config{Limit: 2, Queue: 1, Wait: time.Second}, freshAuthority)
	fresh, err := freshGuard.AcquireFor(context.Background(), ClassNormal, "")
	if err != nil {
		t.Fatalf("Acquire in fresh lifecycle: %v", err)
	}
	fresh.Release()
}
