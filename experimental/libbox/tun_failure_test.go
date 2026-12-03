package libbox

// The tunnel-failure delivery contract (T03).
//
// The Go stack reports its first unexpected engine exit to a handler installed in the service
// context; libbox is the layer that decides whether that report belongs to the tunnel the
// platform is running now. These tests pin that decision, not the engine itself (the fork has
// its own tests for the once-per-stack and orderly-close rules):
//
//   - a report is forwarded for the device OpenInterface published, exactly once;
//   - a report from any other device, or from a generation that has already been replaced or
//     invalidated, is dropped;
//   - the platform sees the reason string unchanged;
//   - a platform without a reporter gets the historical behaviour (one warning, no callback);
//   - NewCommandServer installs the context handler, and SetTunFailureReporter is the way a
//     bound client (whose conformance a gomobile type assertion cannot see) attaches it.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/service"
)

// tunFailureTestDevice is a Tun identity used as a generation token. Only its address is ever
// read: the wrapper compares it, it never calls into it, so the embedded nil interface is safe.
type tunFailureTestDevice struct {
	tun.Tun
}

type recordingTunFailureReporter struct {
	access  sync.Mutex
	reasons []string
}

func (r *recordingTunFailureReporter) ReportTunFailure(reason string) {
	r.access.Lock()
	r.reasons = append(r.reasons, reason)
	r.access.Unlock()
}

func (r *recordingTunFailureReporter) snapshot() []string {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]string(nil), r.reasons...)
}

func (r *recordingTunFailureReporter) count() int {
	return len(r.snapshot())
}

// tunFailureTestPlatform is the platform surface NewCommandServer consumes. Embedding the
// interface turns any method the constructor starts calling eagerly into a visible nil-interface
// panic rather than a silent zero value. ReportTunFailure makes it a TunFailureReporter, which
// is the Go-embedder half of the optional contract.
type tunFailureTestPlatform struct {
	PlatformInterface
	reporter *recordingTunFailureReporter
}

func (tunFailureTestPlatform) LocalDNSTransport() LocalDNSTransport { return nil }

func (platform tunFailureTestPlatform) ReportTunFailure(reason string) {
	platform.reporter.ReportTunFailure(reason)
}

type tunFailureTestPlatformWithoutReporter struct {
	PlatformInterface
}

func (tunFailureTestPlatformWithoutReporter) LocalDNSTransport() LocalDNSTransport { return nil }

type tunFailureTestHandler struct {
	CommandServerHandler
}

// newTunFailureWrapper returns a wrapper with no platform behind it. reportTunFailure only reads
// the generation and the reporter, so the embedded nil platform interface is never reached.
func newTunFailureWrapper(t *testing.T) (*platformInterfaceWrapper, *recordingTunFailureReporter) {
	t.Helper()
	wrapper := &platformInterfaceWrapper{}
	reporter := &recordingTunFailureReporter{}
	wrapper.setTunFailureReporter(reporter)
	return wrapper, reporter
}

// TestTunFailureGenerationOnceAndLateDrop is the whole rule in one sequence: one report per
// generation, none for a device that is not the current one, none for a replaced generation, and
// none after invalidation.
func TestTunFailureGenerationOnceAndLateDrop(t *testing.T) {
	wrapper, reporter := newTunFailureWrapper(t)
	first := &tunFailureTestDevice{}
	replacement := &tunFailureTestDevice{}
	stranger := &tunFailureTestDevice{}

	firstGeneration := wrapper.tunGeneration.publish(first)
	wrapper.reportTunFailure(first, errors.New("go: engine read: input/output error"))
	if got := reporter.snapshot(); len(got) != 1 || got[0] != "go: engine read: input/output error" {
		t.Fatalf("the current generation did not report once with the reason unchanged: %q", got)
	}

	// The second report of the same generation.
	wrapper.reportTunFailure(first, errors.New("second engine of the same stack"))
	// A report for a device the platform never published: another Go stack in the same process
	// (WireGuard, the device transport) inherits the handler and carries its own MemoryTun.
	wrapper.reportTunFailure(stranger, errors.New("not this tunnel"))
	if got := reporter.count(); got != 1 {
		t.Fatalf("%d reports reached the platform, want 1 (duplicate and foreign device must be dropped)", got)
	}

	// A replacement publishes a new generation; the old device is a late token.
	secondGeneration := wrapper.tunGeneration.publish(replacement)
	if secondGeneration <= firstGeneration {
		t.Fatalf("generation numbers are not increasing: %d after %d", secondGeneration, firstGeneration)
	}
	wrapper.reportTunFailure(first, errors.New("late report from the replaced stack"))
	if got := reporter.count(); got != 1 {
		t.Fatalf("%d reports reached the platform, want 1 (the replaced generation must be dropped)", got)
	}
	wrapper.reportTunFailure(replacement, errors.New("go: engine wait: bad file descriptor"))
	if got := reporter.count(); got != 2 {
		t.Fatalf("%d reports reached the platform, want 2 (the replacement reports once)", got)
	}

	// Invalidation is what a stop or a configuration apply does before the stack is closed; a
	// report racing that shutdown must not cancel a tunnel that is already going away.
	wrapper.tunGeneration.invalidate()
	wrapper.reportTunFailure(replacement, errors.New("report racing the stop"))
	if got := reporter.count(); got != 2 {
		t.Fatalf("%d reports reached the platform, want 2 (a report after invalidation must be dropped)", got)
	}

	// Invalidation before any publish is safe and the next publish starts clean.
	wrapper.tunGeneration.invalidate()
	third := &tunFailureTestDevice{}
	generation := wrapper.tunGeneration.publish(third)
	wrapper.reportTunFailure(third, errors.New("generation after an empty invalidation"))
	if got := reporter.count(); got != 3 {
		t.Fatalf("%d reports reached the platform, want 3 (a new generation after invalidation reports)", got)
	}
	if generation <= secondGeneration {
		t.Fatalf("generation numbers are not increasing across invalidation: %d after %d", generation, secondGeneration)
	}
}

// TestTunFailureConcurrentReportsConverge gives one generation many concurrent reporters. The
// platform must see exactly one call: the claim is the generation's once, regardless of how many
// engines or goroutines reach it.
func TestTunFailureConcurrentReportsConverge(t *testing.T) {
	wrapper, _ := newTunFailureWrapper(t)
	device := &tunFailureTestDevice{}
	wrapper.tunGeneration.publish(device)

	var calls atomic.Int32
	reporterConcurrent := &countingTunFailureReporter{calls: &calls}
	wrapper.setTunFailureReporter(reporterConcurrent)
	var waitGroup sync.WaitGroup
	start := make(chan struct{})
	for range 32 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			wrapper.reportTunFailure(device, errors.New("concurrent failure"))
		}()
	}
	close(start)
	waitGroup.Wait()
	if got := calls.Load(); got != 1 {
		t.Fatalf("%d concurrent reports reached the platform, want 1", got)
	}
}

type countingTunFailureReporter struct {
	calls *atomic.Int32
}

func (r *countingTunFailureReporter) ReportTunFailure(string) { r.calls.Add(1) }

// TestTunFailureWithoutReporterIsSilent pins the pre-existing behaviour for a platform that has
// not opted in: the report is dropped to a log line instead of being forwarded. The notification
// is consumed either way, so a later attach cannot replay it.
func TestTunFailureWithoutReporterIsSilent(t *testing.T) {
	wrapper := &platformInterfaceWrapper{}
	device := &tunFailureTestDevice{}
	wrapper.tunGeneration.publish(device)
	// No reporter: must not panic and must not invent one.
	wrapper.reportTunFailure(device, errors.New("no reporter attached"))
	if _, claim := wrapper.tunGeneration.claim(device); claim != tunnelGenerationAlreadyReported {
		t.Fatalf("the generation did not consume the notification: %v", claim)
	}
}

// TestNewCommandServerInstallsTunFailureHandler drives the product constructor: the context the
// server keeps must carry a handler that reaches the platform wrapper, and a Go embedder that
// implements TunFailureReporter must be attached without an extra call.
func TestNewCommandServerInstallsTunFailureHandler(t *testing.T) {
	reporter := &recordingTunFailureReporter{}
	platform := tunFailureTestPlatform{reporter: reporter}
	server, err := NewCommandServer(tunFailureTestHandler{}, platform)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)

	handler, loaded := tun.TunFailureHandlerFromContext(server.ctx)
	if !loaded || handler == nil {
		t.Fatal("NewCommandServer did not install the T03 engine-failure handler in the service context")
	}
	// daemon.newInstance derives the Box context with service.ExtendContext, which is a
	// context.WithValue child: the handler must survive that one derivation the product always
	// performs, or the TUN inbound's StackOptions.Context would never see it.
	derived, derivedLoaded := tun.TunFailureHandlerFromContext(service.ExtendContext(server.ctx))
	if !derivedLoaded || derived == nil {
		t.Fatal("the engine-failure handler did not survive the daemon's ExtendContext derivation")
	}
	device := &tunFailureTestDevice{}
	server.platformWrapper.tunGeneration.publish(device)

	derived(device, errors.New("go: engine read: device detached"))
	if got := reporter.snapshot(); len(got) != 1 || got[0] != "go: engine read: device detached" {
		t.Fatalf("the installed handler did not reach the platform reporter: %q", got)
	}
	handler(device, errors.New("duplicate"))
	if got := reporter.count(); got != 1 {
		t.Fatalf("%d reports reached the platform, want 1", got)
	}

	// CloseService is the ordered stop path: invalidating there makes a report that races the
	// shutdown a late report.
	if err = server.CloseService(); err != nil {
		t.Fatalf("CloseService: %v", err)
	}
	handler(device, errors.New("report after CloseService"))
	if got := reporter.count(); got != 1 {
		t.Fatalf("%d reports reached the platform, want 1 (a report after the stop must be dropped)", got)
	}
}

// TestSetTunFailureReporterIsTheBoundClientPath is the shape phase 04 uses: the platform object
// does NOT implement the optional interface as a Go value (gomobile's per-interface proxy hides
// that), so the client hands the reporter over explicitly after constructing the server.
func TestSetTunFailureReporterIsTheBoundClientPath(t *testing.T) {
	server, err := NewCommandServer(tunFailureTestHandler{}, tunFailureTestPlatformWithoutReporter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	handler, loaded := tun.TunFailureHandlerFromContext(server.ctx)
	if !loaded {
		t.Fatal("no engine-failure handler installed")
	}
	device := &tunFailureTestDevice{}
	server.platformWrapper.tunGeneration.publish(device)

	// Before the client attaches it, the report is dropped (the old behaviour).
	handler(device, errors.New("before attach"))
	reporter := &recordingTunFailureReporter{}
	server.SetTunFailureReporter(reporter)
	// The generation already reported its one allowed notification when it was dropped, so a
	// new tunnel generation is what a client sees after the attach in production. Publish one
	// here to keep the assertion about the attach path itself.
	replacement := &tunFailureTestDevice{}
	server.platformWrapper.tunGeneration.publish(replacement)
	handler(replacement, errors.New("after attach"))
	if got := reporter.snapshot(); len(got) != 1 || got[0] != "after attach" {
		t.Fatalf("the explicitly attached reporter was not used: %q", got)
	}
}

// TestTunFailureGenerationClaim pins the token primitive on its own, including the nil device
// and the "never published" state.
func TestTunFailureGenerationClaim(t *testing.T) {
	var generation tunnelGeneration
	device := &tunFailureTestDevice{}
	if _, claim := generation.claim(device); claim != tunnelGenerationNotCurrent {
		t.Fatalf("an uninitialised generation claimed a report: %v", claim)
	}
	generation.publish(device)
	if _, claim := generation.claim(nil); claim != tunnelGenerationNotCurrent {
		t.Fatalf("a nil device claimed a report: %v", claim)
	}
	if _, claim := generation.claim(device); claim != tunnelGenerationClaimed {
		t.Fatalf("the published device did not claim the first report: %v", claim)
	}
	if _, claim := generation.claim(device); claim != tunnelGenerationAlreadyReported {
		t.Fatalf("the same generation claimed a second report: %v", claim)
	}
	generation.invalidate()
	if _, claim := generation.claim(device); claim != tunnelGenerationNotCurrent {
		t.Fatalf("an invalidated generation claimed a report: %v", claim)
	}
	generation.publish(device)
	if _, claim := generation.claim(device); claim != tunnelGenerationClaimed {
		t.Fatalf("the same device after a re-publish is a new generation and must claim: %v", claim)
	}
}

// The context helper is part of the product wiring; keep its nil-context contract explicit.
func TestTunFailureHandlerContextNil(t *testing.T) {
	if _, loaded := tun.TunFailureHandlerFromContext(context.Background()); loaded {
		t.Fatal("a bare context reported a handler")
	}
}
