package libbox

import "testing"

type memoryFuseReporterRecorder struct {
	calls      int
	generation int64
	footprint  int64
}

func (r *memoryFuseReporterRecorder) ReportIOSMemoryFuse(generation int64, footprintBytes int64) {
	r.calls++
	r.generation = generation
	r.footprint = footprintBytes
}

func TestIOSMemoryFuseReporterRegistrationGenerationAndLifecycle(t *testing.T) {
	wrapper := &platformInterfaceWrapper{}
	server := &CommandServer{platformWrapper: wrapper}
	first := &memoryFuseReporterRecorder{}

	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(7, 48<<20) {
		t.Fatal("missing reporter must not be report-capable or emit")
	}
	server.SetIOSMemoryFuseReporter(first)
	if wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("reporter without a bound OOM generation must not be capable")
	}
	wrapper.BindIOSMemoryFuseGeneration(7)
	if !wrapper.CanReportIOSMemoryFuse() {
		t.Fatal("explicitly registered reporter with bound generation is not capable")
	}
	if wrapper.ReportIOSMemoryFuse(6, 48<<20) {
		t.Fatal("stale generation was accepted")
	}
	if first.calls != 0 {
		t.Fatal("stale generation reached host")
	}
	if !wrapper.ReportIOSMemoryFuse(7, 48<<20) || first.calls != 1 || first.generation != 7 || first.footprint != 48<<20 {
		t.Fatalf("live emit failed: calls=%d generation=%d footprint=%d", first.calls, first.generation, first.footprint)
	}

	replacement := &memoryFuseReporterRecorder{}
	server.SetIOSMemoryFuseReporter(replacement)
	if !wrapper.ReportIOSMemoryFuse(7, 47<<20) || replacement.calls != 1 || first.calls != 1 || replacement.generation != 7 || replacement.footprint != 47<<20 {
		t.Fatal("replacement reporter was not used live")
	}
	wrapper.BindIOSMemoryFuseGeneration(8)
	if wrapper.ReportIOSMemoryFuse(7, 48<<20) || replacement.calls != 1 {
		t.Fatal("old generation still emitted after rebind")
	}
	server.SetIOSMemoryFuseReporter(nil)
	if wrapper.CanReportIOSMemoryFuse() || wrapper.ReportIOSMemoryFuse(8, 48<<20) {
		t.Fatal("detached reporter still reported")
	}
	server.SetIOSMemoryFuseReporter(first)
	if !wrapper.ReportIOSMemoryFuse(8, 46<<20) || first.calls != 2 || first.generation != 8 || first.footprint != 46<<20 {
		t.Fatal("restored reporter did not receive current generation")
	}
}
