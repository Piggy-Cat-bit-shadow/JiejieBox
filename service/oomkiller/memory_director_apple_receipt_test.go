package oomkiller

// M16 Apple-policy stale-receipt regressions. A receiver may apply v1 and then delay returning
// its outcome while a newer poll confirms v2. Late success or failure from v1 must neither lower
// DeliveredVersion nor replace the newer receipt; an unchanged poll must not issue v3. Old
// instance/generation dispatches and old-generation echoes are rejected before touching state.

import (
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

type memoryDirectorAppleLateLink struct {
	*memoryDirectorApplePolicyTestLink
	blockVersion     uint64
	applyBeforeBlock bool
	entered          chan struct{}
	release          chan struct{}
	enterOnce        sync.Once
	releaseOnce      sync.Once
}

func newMemoryDirectorAppleLateLink(version uint64, applyBeforeBlock bool) *memoryDirectorAppleLateLink {
	return &memoryDirectorAppleLateLink{
		memoryDirectorApplePolicyTestLink: newMemoryDirectorApplePolicyTestLink(),
		blockVersion:                      version,
		applyBeforeBlock:                  applyBeforeBlock,
		entered:                           make(chan struct{}),
		release:                           make(chan struct{}),
	}
}

func (l *memoryDirectorAppleLateLink) unblock() {
	l.releaseOnce.Do(func() { close(l.release) })
}

func (l *memoryDirectorAppleLateLink) ApplyPacketFlowMemoryPolicy(request adapter.PacketFlowMemoryPolicyRequest) adapter.PacketFlowMemoryApplyOutcome {
	if request.Version != l.blockVersion {
		return l.memoryDirectorApplePolicyTestLink.ApplyPacketFlowMemoryPolicy(request)
	}
	if !l.applyBeforeBlock {
		l.enterOnce.Do(func() { close(l.entered) })
		<-l.release
		// Now v1 reaches the receiver after v2 was applied; the real test link refuses it as
		// staleVersion. This is a realistic late failure receipt.
		return l.memoryDirectorApplePolicyTestLink.ApplyPacketFlowMemoryPolicy(request)
	}
	// Apply v1 first (receiver state becomes v1), then delay returning the success outcome.
	result := l.memoryDirectorApplePolicyTestLink.ApplyPacketFlowMemoryPolicy(request)
	l.enterOnce.Do(func() { close(l.entered) })
	<-l.release
	return result
}

func waitAppleLateEntered(t *testing.T, link *memoryDirectorAppleLateLink) {
	t.Helper()
	select {
	case <-link.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the delayed Apple policy dispatch never reached the receiver")
	}
}

// TestMemoryDirectorApplePolicyLateSuccessCannotRegressConfirmedVersion is the M16 probe.
func TestMemoryDirectorApplePolicyLateSuccessCannotRegressConfirmedVersion(t *testing.T) {
	fixture := newZeroIdleFixture(t, 45)
	timer := fixture.adaptiveTimer
	link := newMemoryDirectorAppleLateLink(1, true)
	timer.configureMemoryDirectorApplePolicy(link)
	t.Cleanup(func() {
		link.unblock()
		timer.stop()
	})

	firstDone := make(chan struct{})
	go func() {
		timer.poll()
		close(firstDone)
	}()
	waitAppleLateEntered(t, link)

	// v1 has been applied at the receiver but its return is held. A lower sample confirms v2.
	fixture.setUsage(33)
	fixture.poll()
	beforeRelease := memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(2), beforeRelease.ApplePolicy.Version)
	require.Equal(t, uint64(2), beforeRelease.ApplePolicy.DeliveredVersion)
	require.NotNil(t, beforeRelease.ApplePolicy.LastOutcome)
	require.Equal(t, uint64(2), beforeRelease.ApplePolicy.LastOutcome.PolicyVersion)
	require.True(t, beforeRelease.ApplePolicy.LastOutcome.Accepted)
	require.True(t, beforeRelease.ApplePolicy.LastOutcome.Applied)
	calls, _ := link.calls()
	require.Len(t, calls, 2)

	link.unblock()
	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the delayed v1 poll did not return after releasing the receiver")
	}
	late := memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(2), late.ApplePolicy.DeliveredVersion,
		"a late v1 success must not lower the confirmed v2 DeliveredVersion")
	require.NotNil(t, late.ApplePolicy.LastOutcome)
	require.Equal(t, uint64(2), late.ApplePolicy.LastOutcome.PolicyVersion,
		"a late v1 success must not replace the newer v2 receipt")
	require.True(t, late.ApplePolicy.LastOutcome.Accepted)

	// The unchanged poll must see DeliveredVersion == Version and issue no v3.
	timer.poll()
	calls, _ = link.calls()
	require.Len(t, calls, 2, "the late v1 return must not trigger a needless v3 apply")
}

// TestMemoryDirectorApplePolicyLateFailureCannotOverwriteConfirmedReceipt holds v1 at the
// receiver entry; v2 is confirmed while v1 is pending, then releasing v1 makes the receiver
// refuse it as staleVersion. That late failure must not overwrite the v2 accepted outcome.
func TestMemoryDirectorApplePolicyLateFailureCannotOverwriteConfirmedReceipt(t *testing.T) {
	fixture := newZeroIdleFixture(t, 45)
	timer := fixture.adaptiveTimer
	link := newMemoryDirectorAppleLateLink(1, false)
	timer.configureMemoryDirectorApplePolicy(link)
	t.Cleanup(func() {
		link.unblock()
		timer.stop()
	})

	firstDone := make(chan struct{})
	go func() {
		timer.poll()
		close(firstDone)
	}()
	waitAppleLateEntered(t, link)

	fixture.setUsage(33)
	fixture.poll()
	beforeRelease := memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(2), beforeRelease.ApplePolicy.Version)
	require.Equal(t, uint64(2), beforeRelease.ApplePolicy.DeliveredVersion)
	require.NotNil(t, beforeRelease.ApplePolicy.LastOutcome)
	require.Equal(t, uint64(2), beforeRelease.ApplePolicy.LastOutcome.PolicyVersion)
	require.Equal(t, "applied", beforeRelease.ApplePolicy.LastOutcome.Reason)

	link.unblock()
	select {
	case <-firstDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the delayed v1 poll did not return after releasing the receiver")
	}
	late := memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(2), late.ApplePolicy.DeliveredVersion,
		"a late v1 failure must not lower the confirmed v2 DeliveredVersion")
	require.NotNil(t, late.ApplePolicy.LastOutcome)
	require.Equal(t, uint64(2), late.ApplePolicy.LastOutcome.PolicyVersion,
		"a late v1 failure must not erase the higher-version accepted receipt")
	require.True(t, late.ApplePolicy.LastOutcome.Accepted)
	require.Equal(t, "applied", late.ApplePolicy.LastOutcome.Reason)

	timer.poll()
	calls, _ := link.calls()
	require.Len(t, calls, 2, "v2 + v1 (late refusal); the unchanged poll must not add v3")
	for _, call := range calls {
		require.LessOrEqual(t, call.Version, uint64(2), "no v3 may be issued after late v1 failure")
	}
}

// TestMemoryDirectorApplePolicyNewInstanceRejectsOldDispatch verifies the Go-side instance
// boundary in addition to the receiver's own stale-generation refusal: a dispatch carrying an
// old timer InstanceID/generation cannot be sent or recorded through the new timer.
func TestMemoryDirectorApplePolicyNewInstanceRejectsOldDispatch(t *testing.T) {
	firstFixture := newZeroIdleFixture(t, 45)
	firstLink := newMemoryDirectorApplePolicyTestLink()
	firstTimer := firstFixture.adaptiveTimer
	firstTimer.configureMemoryDirectorApplePolicy(firstLink)
	t.Cleanup(func() { firstTimer.stop() })
	firstFixture.poll()
	firstCalls, _ := firstLink.calls()
	require.Len(t, firstCalls, 1)
	oldDispatch := &memoryDirectorApplePolicyDispatch{
		Link:                firstLink,
		Request:             firstCalls[0],
		InstanceID:          firstTimer.memoryDirectorInstanceID,
		LifecycleGeneration: firstTimer.memoryDirectorLifecycleGeneration,
	}

	secondFixture := newZeroIdleFixture(t, 45)
	secondLink := newMemoryDirectorApplePolicyTestLink()
	secondTimer := secondFixture.adaptiveTimer
	secondTimer.configureMemoryDirectorApplePolicy(secondLink)
	t.Cleanup(func() { secondTimer.stop() })
	secondFixture.poll()
	secondCalls, _ := secondLink.calls()
	require.Len(t, secondCalls, 1)
	before := memoryDirectorApplePolicyTestReport(t, secondTimer)
	require.Equal(t, uint64(1), before.ApplePolicy.DeliveredVersion)

	// Old instance/generation dispatch: the new timer must not send it or record its receipt.
	secondTimer.deliverMemoryDirectorApplePolicy(oldDispatch)
	after := memoryDirectorApplePolicyTestReport(t, secondTimer)
	oldCalls, _ := firstLink.calls()
	newCalls, _ := secondLink.calls()
	require.Len(t, oldCalls, 1, "the old instance's receiver must not be called by the new timer")
	require.Len(t, newCalls, 1, "an old-instance dispatch must not reach the new receiver")
	require.Equal(t, before.ApplePolicy.DeliveredVersion, after.ApplePolicy.DeliveredVersion)
	require.Equal(t, before.ApplePolicy.LastOutcome.PolicyVersion, after.ApplePolicy.LastOutcome.PolicyVersion)

	// A malformed/old-generation success echo for the CURRENT new request is also ignored by
	// the Go adjudicator: it cannot mark the new policy delivered even though Accepted=true.
	forged := &forgedApplePolicyOutcomeLink{
		memoryDirectorApplePolicyTestLink: newMemoryDirectorApplePolicyTestLink(),
		oldGeneration:                     oldDispatch.Request.Generation,
	}
	thirdFixture := newZeroIdleFixture(t, 45)
	thirdTimer := thirdFixture.adaptiveTimer
	thirdTimer.configureMemoryDirectorApplePolicy(forged)
	t.Cleanup(func() { thirdTimer.stop() })
	thirdFixture.poll()
	thirdReport := memoryDirectorApplePolicyTestReport(t, thirdTimer)
	require.Equal(t, uint64(1), thirdReport.ApplePolicy.Version)
	require.Zero(t, thirdReport.ApplePolicy.DeliveredVersion,
		"an old-generation Accepted outcome cannot confirm the new generation")
	require.Nil(t, thirdReport.ApplePolicy.LastOutcome)
}

type forgedApplePolicyOutcomeLink struct {
	*memoryDirectorApplePolicyTestLink
	oldGeneration uint64
}

func (l *forgedApplePolicyOutcomeLink) ApplyPacketFlowMemoryPolicy(request adapter.PacketFlowMemoryPolicyRequest) adapter.PacketFlowMemoryApplyOutcome {
	outcome := l.memoryDirectorApplePolicyTestLink.ApplyPacketFlowMemoryPolicy(request)
	outcome.PolicyGeneration = l.oldGeneration
	return outcome
}
