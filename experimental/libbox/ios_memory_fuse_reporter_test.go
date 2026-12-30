package libbox

import (
	"fmt"
	"testing"

	tun "github.com/sagernet/sing-tun"
)

type memoryFusePublishedTun struct{ tun.Tun }

type memoryFuseNoopRecorder struct{}

func (memoryFuseNoopRecorder) BindIOSMemoryFuseGeneration(int64)     {}
func (memoryFuseNoopRecorder) ReportIOSMemoryFuse(int64, int64) bool { return true }

type memoryFuseReporterRecorder struct {
	events       []string
	onBind       func(int64)
	rejectReport bool
}

func (r *memoryFuseReporterRecorder) BindIOSMemoryFuseGeneration(generation int64) {
	r.events = append(r.events, fmt.Sprintf("bind:%d", generation))
	if r.onBind != nil {
		r.onBind(generation)
	}
}

func (r *memoryFuseReporterRecorder) ReportIOSMemoryFuse(generation int64, footprintBytes int64) bool {
	r.events = append(r.events, fmt.Sprintf("report:%d:%d", generation, footprintBytes))
	return !r.rejectReport
}

func (r *memoryFuseReporterRecorder) expect(t *testing.T, want ...string) {
	t.Helper()
	if fmt.Sprint(r.events) != fmt.Sprint(want) {
		t.Fatalf("events=%v want=%v", r.events, want)
	}
	r.events = nil
}

func newMemoryFuseTestWrapper() *platformInterfaceWrapper {
	wrapper := &platformInterfaceWrapper{}
	wrapper.tunGeneration.setChanged(wrapper.reconcileIOSMemoryFuseBindingAfterTunnelChange)
	wrapper.tunGeneration.setChangeGuard(wrapper.lockIOSMemoryFuseHostForTunnelChange)
	return wrapper
}

// reportOnlyMemoryFuseReporter models an older generated proxy which exposes
// only the emit method. It must not satisfy the fuse reporter interface.
type reportOnlyMemoryFuseReporter struct{}

func (reportOnlyMemoryFuseReporter) ReportIOSMemoryFuse(int64, int64) bool { return true }

func TestIOSMemoryFuseReporterRequiresBindCapability(t *testing.T) {
	var reportOnly any = reportOnlyMemoryFuseReporter{}
	if _, ok := reportOnly.(IOSMemoryFuseReporter); ok {
		t.Fatal("report-only reporter lacks bind capability and must be rejected")
	}
	wrapper := newMemoryFuseTestWrapper()
	wrapper.tunGeneration.device = &memoryFusePublishedTun{}
	wrapper.tunGeneration.number = 7
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
		t.Fatalf("unbound wrapper generation=%d ok=%v", generation, ok)
	}
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("missing bind-capable reporter was treated as claim-capable")
	}
}

func TestIOSMemoryFuseReporterBindZeroGenerationAndReportOrdering(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	first := &memoryFuseReporterRecorder{}
	replacement := &memoryFuseReporterRecorder{}

	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("missing reporter emitted")
	}
	wrapper.tunGeneration.number = 6
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	first.expect(t)

	server.SetIOSMemoryFuseReporter(first)
	first.expect(t, "bind:0")
	if wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("registration alone must not bind a generation")
	}
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
		t.Fatalf("bind generation=%d ok=%v", generation, ok)
	}
	first.expect(t, "bind:0", "bind:7")
	if !wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("bound reporter is not capable")
	}
	if wrapper.ReportIOSMemoryFuse(6, 48<<20) {
		t.Fatal("stale generation accepted")
	}
	first.expect(t)
	if !wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("live generation rejected")
	}
	first.expect(t, "report:7:50331648")

	server.SetIOSMemoryFuseReporter(replacement)
	first.expect(t, "bind:0")
	replacement.expect(t, "bind:0", "bind:7")
	if !wrapper.ReportIOSMemoryFuse(7, 47<<20) {
		t.Fatal("replacement reporter could not emit current binding")
	}
	replacement.expect(t, "report:7:49283072")
	first.expect(t)

	// A new timer bind always explicitly zeroes before publishing its snapshot.
	wrapper.tunGeneration.number = 8
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 8 {
		t.Fatalf("rebind generation=%d ok=%v", generation, ok)
	}
	replacement.expect(t, "bind:0", "bind:8")
	if wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("old generation accepted after rebind")
	}
	replacement.expect(t)

	// Detach clears the active binding, so restoring requires a fresh Bind.
	server.SetIOSMemoryFuseReporter(nil)
	replacement.expect(t, "bind:0")
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(8, 48<<20) {
		t.Fatal("detached reporter still active")
	}
	server.SetIOSMemoryFuseReporter(first)
	first.expect(t, "bind:0")
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(8, 48<<20) {
		t.Fatal("restored reporter adopted a generation without Bind")
	}
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 8 {
		t.Fatalf("restored bind generation=%d ok=%v", generation, ok)
	}
	first.expect(t, "bind:0", "bind:8")
	if !wrapper.ReportIOSMemoryFuse(8, 46<<20) {
		t.Fatal("restored fresh binding rejected")
	}
	first.expect(t, "report:8:48234496")
}

func TestIOSMemoryFuseReporterPublicationInvalidationAndLiveReannounce(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.number = 700
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 701 {
		t.Fatalf("publish bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:701")

	// A live apply reuses the generation. The host deliberately unbound at
	// attempt start; success must re-send zero and the same bound generation.
	wrapper.suspendIOSMemoryFuseBinding()
	recorder.expect(t, "bind:0")
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(701, 48<<20) {
		t.Fatal("claim remained enabled while host was suspended for apply")
	}
	if !wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("live apply did not restore current active binding")
	}
	// The terminal event queued while suspended is acknowledged immediately
	// after the same generation is rebound, before reannounce returns.
	recorder.expect(t, "bind:0", "bind:701", "report:701:50331648")
	if !wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("same-generation live rebind was not report-capable")
	}

	// A participating replacement first unbinds the old host and forgets the
	// old timer identity. Reports carrying it cannot reach the new binding.
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t, "bind:0")
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(701, 48<<20) {
		t.Fatal("old binding accepted after replacement publication")
	}
	recorder.expect(t)
	if wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("reannounce restored a stale timer binding")
	}
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 702 {
		t.Fatalf("replacement bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:702")
	if wrapper.ReportIOSMemoryFuse(701, 48<<20) {
		t.Fatal("old generation accepted for replacement")
	}
	recorder.expect(t)
	if !wrapper.ReportIOSMemoryFuse(702, 48<<20) {
		t.Fatal("replacement generation rejected")
	}
	recorder.expect(t, "report:702:50331648")

	// Invalidation and closing the service also unbind, and no binding exists
	// until a subsequent successful Bind snapshots another published tunnel.
	wrapper.tunGeneration.invalidate()
	recorder.expect(t, "bind:0")
	if wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("invalidated generation remained capable")
	}
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); ok || generation != 0 {
		t.Fatalf("bind without published tunnel generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t)
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	wrapper.tunGeneration.invalidateDevice(wrapper.tunGeneration.publishedDevice())
	recorder.expect(t)
}

func TestIOSMemoryFuseReporterLateAttachmentAfterReannounce(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 1 {
		t.Fatalf("bind without reporter generation=%d ok=%v", generation, ok)
	}
	if wrapper.HasIOSMemoryFuseReporter() {
		t.Fatal("published TUN/generation snapshot without reporter was treated as installed capability")
	}
	if wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("reannounce reported a binding without a reporter")
	}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0", "bind:1")
	if !wrapper.HasIOSMemoryFuseReporter() || !wrapper.CanReportIOSMemoryFuse() || !wrapper.ReportIOSMemoryFuse(1, 48<<20) {
		t.Fatal("late attachment lost the still-active timer binding")
	}
	recorder.expect(t, "report:1:50331648")
}

func TestIOSMemoryFuseReporterPublishCallbackDoesNotUnbindSuccessor(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.number = 10
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 11 {
		t.Fatalf("initial bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:11")

	entered := make(chan struct{})
	release := make(chan struct{})
	wrapper.tunGeneration.setChanged(func() {
		close(entered)
		<-release
		wrapper.reconcileIOSMemoryFuseBindingAfterTunnelChange()
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	}()
	<-entered
	// Publication has advanced to generation 12, but its wrapper notification
	// is deliberately delayed. A new timer Bind wins that race.
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 12 {
		t.Fatalf("successor bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:12")
	close(release)
	<-done
	// The delayed old notification must reconcile, not unbind successor 12.
	recorder.expect(t)
	if !wrapper.CanReportIOSMemoryFuse() || !wrapper.ReportIOSMemoryFuse(12, 48<<20) {
		t.Fatal("delayed publication notification unbound the valid successor")
	}
	recorder.expect(t, "report:12:50331648")
}

func TestIOSMemoryFuseReporterBindSnapshotOldThenPublishLeavesUnbound(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.number = 6
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
		t.Fatalf("initial bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:7")

	entered := make(chan struct{})
	release := make(chan struct{})
	blocked := false
	recorder.onBind = func(generation int64) {
		if generation == 0 && !blocked {
			blocked = true
			close(entered)
			<-release
		}
	}
	publishAttempt := make(chan struct{}, 1)
	wrapper.tunGeneration.setChangeGuard(func() func() {
		select {
		case publishAttempt <- struct{}{}:
		default:
		}
		return wrapper.lockIOSMemoryFuseHostForTunnelChange()
	})
	type bindResult struct {
		generation uint64
		ok         bool
	}
	bindDone := make(chan bindResult, 1)
	go func() {
		generation, ok := wrapper.BindIOSMemoryFuseGeneration()
		bindDone <- bindResult{generation: generation, ok: ok}
	}()
	<-entered // Bind has snapshotted old 7 and is delivering bind(0).

	publishDone := make(chan struct{})
	go func() {
		defer close(publishDone)
		wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	}()
	<-publishAttempt // Publish is waiting on the same serialization as Bind.
	wrapper.tunGeneration.access.Lock()
	stillOld := wrapper.tunGeneration.number == 7
	wrapper.tunGeneration.access.Unlock()
	if !stillOld {
		t.Fatal("publication changed the generation while Bind's host callback held the guard")
	}
	close(release)
	bind := <-bindDone
	if !bind.ok || bind.generation != 7 {
		t.Fatalf("old snapshot bind generation=%d ok=%v", bind.generation, bind.ok)
	}
	<-publishDone

	// Bind(old) linearized before replacement publication; the replacement
	// then clears the old binding and unbinds it. The completed old snapshot
	// must not resurrect adaptation to the successor.
	recorder.expect(t, "bind:0", "bind:7", "bind:0")
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("old snapshot remained report-capable after replacement")
	}
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 8 {
		t.Fatalf("successor bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:8")
	if !wrapper.CanReportIOSMemoryFuse() || !wrapper.ReportIOSMemoryFuse(8, 48<<20) {
		t.Fatal("successor generation was not report-capable")
	}
	recorder.expect(t, "report:8:50331648")
}

func TestIOSMemoryFuseReporterRetainedReannounceUsesConcurrentSuccessor(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.number = 6
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
		t.Fatalf("initial bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:7")

	// An apply suspended old7. While it is in flight, a concurrent successor
	// publishes and its new timer binds 8. A failed-retained reannounce must
	// restore the current successor binding, never the stale old snapshot.
	wrapper.suspendIOSMemoryFuseBinding()
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 8 {
		t.Fatalf("successor bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:8")
	if !wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("retained reannounce did not restore the concurrent successor")
	}
	recorder.expect(t, "bind:0", "bind:8")
	if wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("stale old snapshot accepted after successor bind")
	}
	recorder.expect(t)
	if !wrapper.CanReportIOSMemoryFuse() || !wrapper.ReportIOSMemoryFuse(8, 48<<20) {
		t.Fatal("successor was not report-capable after retained reannounce")
	}
	recorder.expect(t, "report:8:50331648")
}

func TestIOSMemoryFuseTerminalSurvivesClaimToSuspendAndRetainedReannounce(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.number = 6
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
		t.Fatalf("bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:7")

	// CanReport was true; an apply suspends the binding before the terminal
	// Report reaches the wrapper. The event must be retained without a host
	// report, then delivered once after the retained reannouncement.
	wrapper.suspendIOSMemoryFuseBinding()
	recorder.expect(t, "bind:0")
	if wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("suspended binding falsely acknowledged terminal delivery")
	}
	recorder.expect(t)
	wrapper.iosMemoryFuseAccess.Lock()
	pending := wrapper.iosMemoryFusePending
	pendingValid := wrapper.iosMemoryFusePendingValid
	wrapper.iosMemoryFuseAccess.Unlock()
	if !pendingValid || pending.generation != 7 || pending.footprint != 48<<20 {
		t.Fatalf("terminal event not retained across suspension: valid=%v event=%+v", pendingValid, pending)
	}
	if !wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("retained reannounce did not restore binding")
	}
	recorder.expect(t, "bind:0", "bind:7", "report:7:50331648")
	wrapper.iosMemoryFuseAccess.Lock()
	pendingValid = wrapper.iosMemoryFusePendingValid
	wrapper.iosMemoryFuseAccess.Unlock()
	if pendingValid {
		t.Fatalf("acknowledged terminal event still pending: %+v", wrapper.iosMemoryFusePending)
	}
	if !wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("retained reannounce did not restore capability")
	}
}

func TestIOSMemoryFuseTerminalSwiftPreUnbindRejectionRetriesOnRetainedApply(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	server := &CommandServer{platformWrapper: wrapper}
	recorder := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(recorder)
	recorder.expect(t, "bind:0")
	wrapper.tunGeneration.number = 6
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	recorder.expect(t)
	if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
		t.Fatalf("bind generation=%d ok=%v", generation, ok)
	}
	recorder.expect(t, "bind:0", "bind:7")

	// Swift deliberately unbound its terminal gate before Go learned about
	// apply. The void-era bridge would have counted this as delivered; the
	// acknowledgement says rejected and preserves the event.
	recorder.rejectReport = true
	if wrapper.ReportIOSMemoryFuse(7, 47<<20) {
		t.Fatal("host rejection was treated as terminal acknowledgement")
	}
	recorder.expect(t, "report:7:49283072") // rejected attempt, not an acknowledged delivery
	recorder.rejectReport = false
	wrapper.suspendIOSMemoryFuseBinding()
	recorder.expect(t, "bind:0")
	if !wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("retained apply did not rebind")
	}
	recorder.expect(t, "bind:0", "bind:7", "report:7:49283072")
	// A further reannounce must not duplicate the acknowledged terminal event.
	if !wrapper.reannounceIOSMemoryFuseBinding() {
		t.Fatal("second retained reannounce failed")
	}
	recorder.expect(t, "bind:0", "bind:7")
}

func TestIOSMemoryFuseTerminalPendingRejectedByReplacementOrStop(t *testing.T) {
	setup := func(t *testing.T) (*platformInterfaceWrapper, *memoryFuseReporterRecorder) {
		t.Helper()
		wrapper := newMemoryFuseTestWrapper()
		server := &CommandServer{platformWrapper: wrapper}
		recorder := &memoryFuseReporterRecorder{}
		server.SetIOSMemoryFuseReporter(recorder)
		recorder.expect(t, "bind:0")
		wrapper.tunGeneration.number = 6
		wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
		recorder.expect(t)
		if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 7 {
			t.Fatalf("bind generation=%d ok=%v", generation, ok)
		}
		recorder.expect(t, "bind:0", "bind:7")
		recorder.rejectReport = true
		if wrapper.ReportIOSMemoryFuse(7, 48<<20) {
			t.Fatal("pre-unbound report falsely acknowledged")
		}
		recorder.expect(t, "report:7:50331648")
		recorder.rejectReport = false
		return wrapper, recorder
	}

	t.Run("publish successor takeover", func(t *testing.T) {
		wrapper, recorder := setup(t)
		wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
		recorder.expect(t, "bind:0") // old host unbound; pending old discarded
		if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); !ok || generation != 8 {
			t.Fatalf("successor bind generation=%d ok=%v", generation, ok)
		}
		recorder.expect(t, "bind:0", "bind:8")
		if !wrapper.reannounceIOSMemoryFuseBinding() {
			t.Fatal("successor binding not restorable")
		}
		recorder.expect(t, "bind:0", "bind:8") // no report of old terminal
		if wrapper.ReportIOSMemoryFuse(7, 48<<20) {
			t.Fatal("old generation accepted for successor")
		}
		recorder.expect(t)
	})

	t.Run("invalidate stop", func(t *testing.T) {
		wrapper, recorder := setup(t)
		wrapper.tunGeneration.invalidate()
		recorder.expect(t, "bind:0")
		if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(7, 48<<20) {
			t.Fatal("invalidated tunnel retained fuse capability/event")
		}
		recorder.expect(t)
		if generation, ok := wrapper.BindIOSMemoryFuseGeneration(); ok || generation != 0 {
			t.Fatalf("invalid tunnel bind generation=%d ok=%v", generation, ok)
		}
		if wrapper.reannounceIOSMemoryFuseBinding() {
			t.Fatal("invalidated tunnel reannounced")
		}
		recorder.expect(t)
	})
}

func TestIOSMemoryFuseReportUsesPreallocatedPendingSlot(t *testing.T) {
	wrapper := newMemoryFuseTestWrapper()
	wrapper.tunGeneration.publish(&memoryFusePublishedTun{})
	wrapper.setIOSMemoryFuseReporter(memoryFuseNoopRecorder{})
	generation, ok := wrapper.BindIOSMemoryFuseGeneration()
	if !ok || generation != 1 {
		t.Fatalf("bind generation=%d ok=%v", generation, ok)
	}
	var acknowledged bool
	immediate := testing.AllocsPerRun(200, func() {
		acknowledged = wrapper.ReportIOSMemoryFuse(generation, 48<<20)
	})
	if !acknowledged || immediate != 0 {
		t.Fatalf("immediate ACK acknowledged=%v allocs=%v want true/0", acknowledged, immediate)
	}
	wrapper.suspendIOSMemoryFuseBinding()
	var pending bool
	queued := testing.AllocsPerRun(200, func() {
		pending = wrapper.ReportIOSMemoryFuse(generation, 48<<20)
	})
	if pending || queued != 0 {
		t.Fatalf("suspended pending store delivered=%v allocs=%v want false/0", pending, queued)
	}
	wrapper.iosMemoryFuseAccess.Lock()
	valid := wrapper.iosMemoryFusePendingValid
	footprint := wrapper.iosMemoryFusePending.footprint
	wrapper.iosMemoryFuseAccess.Unlock()
	if !valid || footprint != 48<<20 {
		t.Fatalf("preallocated pending slot valid=%v footprint=%d", valid, footprint)
	}
}
