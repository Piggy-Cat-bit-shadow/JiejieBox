package oomkiller

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	runtimeDebug "runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/memory"
)

const (
	DraftDirectoryName   = "oom_draft"
	ReportsDirectoryName = "oom_reports"

	timelineFileName = "timeline.jsonl"
	eventsFileName   = "events.jsonl"
	metadataFileName = "metadata.json"
	logFileName      = "go.log"
	lockFileName     = ".lock"
	// A heap dump is stored under the snapshot's own prefix. The old single shared name
	// (legacyHeapDumpFileName below) was overwritten by every later dump in <=0.1.68.
	heapDumpFileSuffix = ".heap.dump"
	// legacyHeapDumpFileName is the one fixed name written by builds <=0.1.68. Reports from
	// those builds keep it and heapDump:true stays valid for them. New reports write only the
	// prefixed name; readers fall back to heap.dump only when heapDumpFile is absent.
	legacyHeapDumpFileName = "heap.dump"
	heapDumpMagic          = "go1.7 heap dump\n"

	normalSampleInterval = time.Minute
	// v0.1.70: record at most one pressure row per regular poll interval. The recorder reuses the
	// existing poll samples (no extra timer); after backoff this can be 8s by design.
	pressureSampleInterval = 2 * time.Second
	denseSampleWindow      = 2 * time.Minute

	pressureSnapshotMinInterval = time.Hour
	resetSnapshotMinInterval    = 10 * time.Minute
	maxAutomaticSnapshots       = 8

	// Heap dumps are kept in the draft until it is promoted. At ~24 MiB each a handful would
	// exceed the report archive budget, so the newest two and at most 56 MiB of dump files are
	// retained. The two 0.1.68 device dumps were 25,368,820 B and 23,157,005 B: together they
	// fit, with room for the rest of the report under the 64 MiB per-directory archive bound.
	maxRetainedHeapDumps     = 2
	maxRetainedHeapDumpBytes = 56 << 20

	// Snapshot profile/auxiliary payload budget for one draft. The full bundle (six pprof
	// profiles, connections.json, configuration copy and runtimeinfo) is charged only to a
	// manual WriteReport. Automatic pressure/reset snapshots use the light bundle instead and
	// stop taking even that once the draft's snapshot-* payload files fill this budget. A0's
	// full snapshot payload was ~623 KB, so 4 MiB leaves room for six manual reports while
	// bounding automatic snapshot evidence if a goroutine profile grows much larger than A0.
	maxSnapshotPayloadBytes = 4 << 20
)

const (
	SnapshotReasonPressure = "pressure"
	SnapshotReasonReset    = "reset"
	SnapshotReasonManual   = "manual"

	resetReasonThreshold = "threshold"

	eventTypeStart    = "start"
	eventTypeStop     = "stop"
	eventTypeReload   = "reload"
	eventTypePressure = "pressure"
	eventTypeState    = "state"
	eventTypeReset    = "reset"
	eventTypeSnapshot = "snapshot"
	eventTypeReport   = "report"
	// eventTypeHeapDumpSkip records a heap dump that would have been taken but was deliberately
	// skipped: the automatic snapshot limits, or the rule that an automatic crisis-reset
	// snapshot must not run a synchronous full heap dump (crisisResetHeapDumpSkipReason).
	// It is additive; older readers ignore it.
	eventTypeHeapDumpSkip = "heapDumpSkip"
	// eventTypeDiagnosticOverflow records loss counts when the bounded urgent-diagnostic queue
	// is full. It is additive and never substitutes for a lost diagnostic fact.
	eventTypeDiagnosticOverflow = "diagnosticOverflow"

	heapDumpResultOK      = "ok"
	heapDumpResultFailed  = "failed"
	heapDumpResultSkipped = "skipped"

	// crisisResetHeapDumpSkipReason marks the full heap dump that the automatic post-reset
	// snapshot no longer takes synchronously: a stop-the-world write of the whole heap inside
	// the single reclaim executor is exactly the diagnostic cost a crisis cannot afford.
	// Manual WriteReport (heapDump=true, forced) remains the way to take a full dump.
	crisisResetHeapDumpSkipReason = "crisis-reset-sync-dump-disabled"

	snapshotPayloadResultFull    = "full"
	snapshotPayloadResultLight   = "light"
	snapshotPayloadResultSkipped = "skipped"

	snapshotPayloadSkipBudget              = "snapshot-payload-budget"
	snapshotPayloadSkipLightCallbackAbsent = "light-snapshot-callback-unavailable"
	snapshotPayloadSkipFullCallbackAbsent  = "full-snapshot-callback-unavailable"
)

type RecorderOptions struct {
	BasePath         string
	Logger           logger.Logger
	AcceptDraft      func(metadataContent []byte) bool
	MetadataCallback func(status ReportStatus) any
	OwnerCallback    func(path string)
	LogCallback      func() []byte
	// SnapshotCallback writes the complete snapshot payload and is used only for manual
	// snapshots (WriteReport), where the operator explicitly asks for all evidence.
	SnapshotCallback func(directory string, prefix string)
	// LightSnapshotCallback writes the bounded automatic snapshot payload (for pressure and
	// reset snapshots). It is deliberately a separate, cheaper callback: when nil, automatic
	// snapshots keep their event/runtime counters but take no profile bundle and record
	// snapshotPayloadSkipReason instead of silently running the full callback.
	LightSnapshotCallback func(directory string, prefix string)
	// OnReportArchived, when non-nil, is called with the exact archive directory produced by a
	// successful draft promotion (Start/Relocate) or a manual WriteReport copy. The embedding
	// package applies its own report-retention policy through this hook; this package does not
	// own archive policy. An absent hook keeps the old behaviour.
	OnReportArchived func(reportPath string)
}

type ReportStatus struct {
	StartedAt  time.Time
	RecordedAt time.Time
	// MemoryLimit is the configured process budget the policy polices against.
	MemoryLimit uint64
	// PeakMemory is the peak PROCESS FOOTPRINT (phys_footprint via memory.Total()), which
	// includes Go heap, stacks, GC metadata and every native allocation. It is NOT the
	// quantity GOMEMLIMIT governs - see ObservedBudget below for that distinction.
	PeakMemory uint64
	// MinAvailable is the lowest available-memory figure observed, when the platform
	// provides one. AvailableKnown reports whether it means anything: on a platform without
	// os_proc_available_memory the value is zero because the API is absent, not because the
	// device was out of memory.
	MinAvailable   uint64
	AvailableKnown bool
	Snapshots      int

	// BudgetObserved reports whether at least one sample was taken with BOTH the footprint and
	// the available-memory figure available at the same instant.
	BudgetObserved bool
	// LatestObservedBudget is the most recent same-instant (usage + available) figure.
	LatestObservedBudget uint64
	// MinObservedBudget and MaxObservedBudget bound the same-instant figures seen.
	//
	// These are observations, not a range the process is guaranteed to stay within. They exist
	// because the budget is only meaningful when both halves describe the SAME moment; see
	// ObservedBudget.
	MinObservedBudget uint64
	MaxObservedBudget uint64
	// Diagnostic queue accounting snapshots the urgent pressure/reset handoff at the time
	// this metadata is rendered. These are additive counters: older report readers ignore
	// them, while a report can distinguish an empty queue from one that lost urgent facts.
	DiagnosticQueueCapacity      int
	DiagnosticQueueDepth         int
	DiagnosticQueueAccepted      uint64
	DiagnosticQueueFinished      uint64
	DiagnosticQueueFailed        uint64
	DiagnosticDroppedPressure    uint64
	DiagnosticDroppedReset       uint64
	DiagnosticDroppedClosed      uint64
	DiagnosticOverflowEvents     uint64
	DiagnosticQueueHighWatermark int
}

// ObservedBudget is an ADVISORY, instantaneous estimate of the budget the process appears to
// have, from a single sample where both halves were available at the same moment.
//
// # What it is not
//
// It is not a system limit, not a contract, and not cached anywhere. Apple has changed the
// NetworkExtension limit before and may again, and it varies by device, so a value observed on
// one phone at one moment is an observation. Treating it as fixed would make the policy
// silently wrong the moment Apple changes the number.
//
// It exists so a real-device run can report what the process actually appeared to be working
// within, which is the input a future controller would need. No controller reads it: deriving a
// live policy from it would be a guess presented as configuration, and the benchmarks behind
// that decision would be macOS ones.
//
// # Why it is no longer peak + minimum
//
// The previous implementation returned PeakMemory + MinAvailable. Those are two EXTREMA taken
// from different samples, potentially far apart in time, and adding them describes a state the
// process may never have been in.
//
// A concrete example: if the footprint peaked at 90 MB early, then a large allocation was freed
// and available memory later fell to 10 MB while the footprint sat at 30 MB, then peak +
// minimum = 100 MB. But the largest budget actually observed was the moment those two readings
// were simultaneous - 40 MB in that scenario. The old figure overstated the budget by more than
// double, and it was labelled an instantaneous observation.
//
// The value is now computed per sample, where usage and available describe the same instant,
// and three figures are kept so the spread is visible rather than a single invented number.
func (s ReportStatus) ObservedBudget() (uint64, bool) {
	if !s.BudgetObserved {
		return 0, false
	}
	return s.LatestObservedBudget, true
}

type Recorder struct {
	basePath              string
	draftPath             string
	logger                logger.Logger
	acceptDraft           func(metadataContent []byte) bool
	metadataCallback      func(status ReportStatus) any
	ownerCallback         func(path string)
	logCallback           func() []byte
	snapshotCallback      func(directory string, prefix string)
	lightSnapshotCallback func(directory string, prefix string)
	onReportArchived      func(reportPath string)

	access           sync.Mutex
	started          bool
	closed           bool
	draftCreated     bool
	draftLock        *os.File
	reloading        bool
	carriedState     *timerState
	status           ReportStatus
	lastRowAt        time.Time
	lastRowState     pressureState
	hasRow           bool
	denseUntil       time.Time
	previousGCCycles uint64
	metricsSamples   []metrics.Sample
	// extraMetadata holds top-level keys this package contributes to the metadata document, so
	// a subsystem owned here can report without the client's schema having to learn about it.
	extraMetadata map[string]func() any

	snapshotAccess     sync.Mutex
	snapshotSequence   int
	automaticSnapshots int
	lastSnapshotAt     map[string]time.Time
	// heapDumps lists only dumps this recorder successfully wrote, oldest first. Retention
	// never scans for or deletes names outside this list, so unrelated draft files cannot be
	// removed. Both fields are guarded by snapshotAccess.
	heapDumps      []retainedHeapDump
	heapDumpsBytes int64
	// Test overrides; zero selects the production constants above.
	heapDumpMaxCount int
	heapDumpMaxBytes int64
	heapDumpWriter   func(*os.File)
	// Zero selects maxSnapshotPayloadBytes; tests use a tiny budget.
	snapshotPayloadBudgetBytes int64
	// eventWriteHook is a test-only seam immediately before events.jsonl is appended while
	// access is held. It lets a test block a diagnostic worker at the same point as a slow
	// disk write without changing production locking or adding another I/O path.
	eventWriteHook func(path string)

	diagnostics recorderDiagnosticQueue
	// diagnosticSequence is the monotonic urgent-diagnostic ordinal assigned at enqueue before
	// the capacity check; diagnosticBaseTime is the monotonic reference for loss time ranges.
	diagnosticSequence atomic.Uint64
	diagnosticBaseTime time.Time
}

type retainedHeapDump struct {
	name  string
	bytes int64
}

// heapDumpOutcome is the per-attempt cost record snapshot() adds to the event. It is
// additive: heapDump keeps its old meaning (true only on a successful write) and every new
// key is omitted in reports from older builds.
type heapDumpOutcome struct {
	file          string
	bytes         int64
	duration      time.Duration
	result        string
	err           error
	evicted       []string
	evictedBytes  int64
	retainedCount int
	retainedBytes int64
	budgetBytes   int64
	exceeded      bool
}

// snapshotPayloadOutcome is the per-snapshot cost record of the auxiliary snapshot bundle.
type snapshotPayloadOutcome struct {
	result      string
	bytes       int64
	duration    time.Duration
	ran         bool
	skipReason  string
	totalBytes  int64
	budgetBytes int64
	exceeded    bool
}

type timelineRow struct {
	At          string `json:"at"`
	State       string `json:"state"`
	MemoryBytes uint64 `json:"memoryBytes"`
	// AvailableBytes is the platform's available-memory figure AT THIS SAMPLE.
	//
	// AvailableKnown MUST be read alongside it. A bare `availableBytes,omitempty` conflates two
	// different facts: on a platform without os_proc_available_memory the figure is absent
	// because the API does not exist, and a device genuinely at zero available memory would
	// serialise identically. Absent means "not known", and the flag is what says so.
	AvailableBytes uint64 `json:"availableBytes,omitempty"`
	AvailableKnown bool   `json:"availableKnown"`
	// FootprintUnavailable reports that MemoryBytes is NOT a measurement: the platform read failed
	// and the field holds 0 because of that, not because the process occupies nothing.
	//
	// It is omitempty because absence is the unambiguous common case: no key means the footprint was
	// measured, and the flag's presence says the rest of the row must not be read as evidence of
	// headroom. (AvailableKnown cannot use omitempty - there, a known zero is a real reading.) A
	// reader that only understands memoryBytes still sees the row it always saw; one that understands
	// the flag can tell a failed read from an empty process, which no live process can be.
	FootprintUnavailable bool `json:"footprintUnavailable,omitempty"`
	// GoMemoryBytes is /memory/classes/total:bytes - the runtime's total managed memory.
	// It is NOT the figure GOMEMLIMIT constrains; see GoRuntimeManagedBytes.
	GoMemoryBytes   uint64 `json:"goMemoryBytes,omitempty"`
	GoHeapLiveBytes uint64 `json:"goHeapLiveBytes,omitempty"`
	GoStackBytes    uint64 `json:"goStackBytes,omitempty"`
	Goroutines      uint64 `json:"goroutines,omitempty"`
	GCCycles        uint64 `json:"gcCycles,omitempty"`
	Connections     int    `json:"connections,omitempty"`

	// The GOMEMLIMIT view of the process, recorded alongside the Go heap figures rather
	// than replacing them, so old reports keep their meaning.
	//
	// GoRuntimeManagedBytes is the quantity the GOMEMLIMIT contract accounts against:
	// /memory/classes/total:bytes minus /memory/classes/heap/released:bytes. Reporting
	// total alone would overstate what the limit governs, because released memory is no
	// longer charged to the runtime.
	GoRuntimeManagedBytes uint64 `json:"goRuntimeManagedBytes,omitempty"`
	// GoMemoryLimitBytes is the soft limit itself at sample time, so a report shows what
	// the runtime was actually paced against rather than what was configured at startup.
	GoMemoryLimitBytes uint64 `json:"goMemoryLimitBytes,omitempty"`
	// GOGCPercent is the collector target at sample time.
	GOGCPercent uint64 `json:"gogcPercent,omitempty"`
}

type eventRecord struct {
	Type        string `json:"t"`
	At          string `json:"at"`
	Policy      string `json:"policy,omitempty"`
	State       string `json:"state,omitempty"`
	Reason      string `json:"reason,omitempty"`
	MemoryBytes uint64 `json:"memoryBytes,omitempty"`
	// AvailableBytes is meaningful only when AvailableKnown is true. See timelineRow.
	AvailableBytes   uint64        `json:"availableBytes,omitempty"`
	AvailableKnown   bool          `json:"availableKnown"`
	MemoryAfterBytes uint64        `json:"memoryAfterBytes,omitempty"`
	MemoryLimit      uint64        `json:"memoryLimit,omitempty"`
	TriggerBytes     uint64        `json:"triggerBytes,omitempty"`
	ArmedBytes       uint64        `json:"armedBytes,omitempty"`
	ResumeBytes      uint64        `json:"resumeBytes,omitempty"`
	ReportOnly       bool          `json:"reportOnly,omitempty"`
	Connections      int           `json:"connections,omitempty"`
	Sequence         int           `json:"seq,omitempty"`
	Prefix           string        `json:"prefix,omitempty"`
	Runtime          *runtimeStats `json:"runtime,omitempty"`
	HeapDump         bool          `json:"heapDump,omitempty"`
	// HeapDumpFile is the successful dump's name, relative to the report directory. It is the
	// name at write time: a later snapshot's heapDumpEvicted may name it after retention removed
	// it, so a reader that needs the bytes should check for those later records.
	HeapDumpFile  string `json:"heapDumpFile,omitempty"`
	HeapDumpBytes int64  `json:"heapDumpBytes,omitempty"`
	// HeapDumpDurationNs is wall time measured with time.Since (monotonic) from creating the
	// temporary file to the end of retention. It includes the runtime's stop-the-world dump and
	// the file writes; it is not CPU time or a device-power measurement.
	// A pointer so a real 0 ns measurement on a fast failed attempt is still serialized; nil
	// (field absent) means this snapshot never requested a dump.
	HeapDumpDurationNs *int64 `json:"heapDumpDurationNs,omitempty"`
	// HeapDumpResult is "ok", "failed" or "skipped"; HeapDumpError / HeapDumpSkipReason carry
	// the cause. heapDump itself stays true only for "ok".
	HeapDumpResult         string   `json:"heapDumpResult,omitempty"`
	HeapDumpError          string   `json:"heapDumpError,omitempty"`
	HeapDumpSkipReason     string   `json:"heapDumpSkipReason,omitempty"`
	HeapDumpEvicted        []string `json:"heapDumpEvicted,omitempty"`
	HeapDumpEvictedBytes   int64    `json:"heapDumpEvictedBytes,omitempty"`
	HeapDumpRetainedCount  int      `json:"heapDumpRetainedCount,omitempty"`
	HeapDumpRetainedBytes  int64    `json:"heapDumpRetainedBytes,omitempty"`
	HeapDumpBudgetBytes    int64    `json:"heapDumpBudgetBytes,omitempty"`
	HeapDumpBudgetExceeded bool     `json:"heapDumpBudgetExceeded,omitempty"`
	// SnapshotPayload* describe the files written by the snapshot callback bundle (pprof,
	// runtimeinfo, connections.json, configuration snapshot). Automatic pressure/reset
	// snapshots use the light bundle; manual WriteReport keeps the full bundle.
	SnapshotPayloadResult         string `json:"snapshotPayloadResult,omitempty"`
	SnapshotPayloadBytes          int64  `json:"snapshotPayloadBytes,omitempty"`
	SnapshotPayloadDurationNs     *int64 `json:"snapshotPayloadDurationNs,omitempty"`
	SnapshotPayloadSkipReason     string `json:"snapshotPayloadSkipReason,omitempty"`
	SnapshotPayloadTotalBytes     int64  `json:"snapshotPayloadTotalBytes,omitempty"`
	SnapshotPayloadBudgetBytes    int64  `json:"snapshotPayloadBudgetBytes,omitempty"`
	SnapshotPayloadBudgetExceeded bool   `json:"snapshotPayloadBudgetExceeded,omitempty"`
	// FootprintUnavailable means the event's memoryBytes is not a measurement. See timelineRow.
	FootprintUnavailable bool `json:"footprintUnavailable,omitempty"`
	// Diagnostic overflow accounting. eventTypeDiagnosticOverflow carries the losses since the
	// previous such event; the total is cumulative for the recorder's lifetime.
	DiagnosticDropped         uint64 `json:"diagnosticDropped,omitempty"`
	DiagnosticDroppedPressure uint64 `json:"diagnosticDroppedPressure,omitempty"`
	DiagnosticDroppedReset    uint64 `json:"diagnosticDroppedReset,omitempty"`
	DiagnosticDroppedClosed   uint64 `json:"diagnosticDroppedClosed,omitempty"`
	DiagnosticDroppedTotal    uint64 `json:"diagnosticDroppedTotal,omitempty"`
	DiagnosticQueueCapacity   int    `json:"diagnosticQueueCapacity,omitempty"`
	// DiagnosticLosses is the per-entry additive loss detail of this overflow event: for each
	// entry (queue-full, closed) the count, pressure/reset class split, inclusive first/last
	// observed time and first/last urgent-diagnostic sequence actually lost.
	DiagnosticLosses []recorderDiagnosticLoss `json:"diagnosticLosses,omitempty"`
	// DiagnosticSeq is the urgent-diagnostic ordinal assigned at enqueue before any capacity
	// check. On an accepted pressure/reset event it shows the gap left by refused jobs; on
	// diagnosticOverflow events the range is in DiagnosticLosses. DiagnosticObservedAt is the
	// enqueue (collection) time, distinct from the write-time `at`.
	DiagnosticSeq        uint64 `json:"diagnosticSeq,omitempty"`
	DiagnosticObservedAt string `json:"diagnosticObservedAt,omitempty"`
}

type runtimeStats struct {
	HeapAlloc    uint64 `json:"heapAlloc"`
	HeapObjects  uint64 `json:"heapObjects"`
	HeapInuse    uint64 `json:"heapInuse"`
	HeapIdle     uint64 `json:"heapIdle"`
	HeapReleased uint64 `json:"heapReleased"`
	HeapSys      uint64 `json:"heapSys"`
	StackInuse   uint64 `json:"stackInuse"`
	StackSys     uint64 `json:"stackSys"`
	Sys          uint64 `json:"sys"`
	TotalAlloc   uint64 `json:"totalAlloc"`
	NumGC        uint32 `json:"numGC"`
	NumGoroutine int    `json:"numGoroutine"`
	NextGC       uint64 `json:"nextGC"`
	LastGC       string `json:"lastGC,omitempty"`
}

func NewRecorder(options RecorderOptions) *Recorder {
	recorderLogger := options.Logger
	if recorderLogger == nil {
		recorderLogger = logger.NOP()
	}
	recorder := &Recorder{
		basePath:              options.BasePath,
		draftPath:             filepath.Join(options.BasePath, DraftDirectoryName),
		logger:                recorderLogger,
		acceptDraft:           options.AcceptDraft,
		metadataCallback:      options.MetadataCallback,
		ownerCallback:         options.OwnerCallback,
		logCallback:           options.LogCallback,
		snapshotCallback:      options.SnapshotCallback,
		lightSnapshotCallback: options.LightSnapshotCallback,
		onReportArchived:      options.OnReportArchived,
		metricsSamples: []metrics.Sample{
			{Name: "/memory/classes/total:bytes"},
			{Name: "/gc/heap/live:bytes"},
			{Name: "/memory/classes/heap/stacks:bytes"},
			{Name: "/sched/goroutines:goroutines"},
			{Name: "/gc/cycles/total:gc-cycles"},
			// Runtime-managed memory per the GOMEMLIMIT contract is
			// total - heap/released. Recording the two inputs lets a reader derive it and
			// see the accounting rather than taking one number on trust.
			{Name: "/memory/classes/heap/released:bytes"},
			{Name: "/gc/gomemlimit:bytes"},
			{Name: "/gc/gogc:percent"},
		},
		lastSnapshotAt:     make(map[string]time.Time),
		diagnosticBaseTime: time.Now(),
	}
	recorder.initDiagnosticQueue()
	return recorder
}

func (r *Recorder) Start() {
	r.access.Lock()
	defer r.access.Unlock()
	if r.started {
		return
	}
	if reportPath := PromoteDraft(r.basePath, r.acceptDraft); reportPath != "" && r.onReportArchived != nil {
		r.onReportArchived(reportPath)
	}
	r.started = true
	r.status.StartedAt = time.Now()
}

func (r *Recorder) Close() error {
	// Stop accepting diagnostic handoffs, then wait for every accepted fact to drain (and
	// every unrecorded overflow count to be written) before taking the snapshot/access locks
	// and removing the draft. A worker blocked on its own disk/provider call therefore cannot
	// be abandoned, and a late enqueue is counted as closed rather than touching a dead draft.
	r.stopDiagnostics()
	r.snapshotAccess.Lock()
	defer r.snapshotAccess.Unlock()
	r.access.Lock()
	defer r.access.Unlock()
	if !r.started || r.closed {
		return nil
	}
	r.closed = true
	if !r.draftCreated {
		return nil
	}
	r.releaseDraftLocked()
	return os.RemoveAll(r.draftPath)
}

func (r *Recorder) Relocate(basePath string) {
	// Accepted facts still describe the old draft. Let them finish before resetting the
	// recorder state and moving the path, so the handoff cannot split one reset across two
	// directories or let an old path job race the reset below.
	r.flushDiagnostics()
	r.snapshotAccess.Lock()
	defer r.snapshotAccess.Unlock()
	r.access.Lock()
	defer r.access.Unlock()
	if basePath == r.basePath {
		return
	}
	if r.draftCreated {
		r.releaseDraftLocked()
		os.RemoveAll(r.draftPath)
		r.draftCreated = false
	}
	r.basePath = basePath
	r.draftPath = filepath.Join(basePath, DraftDirectoryName)
	r.carriedState = nil
	r.hasRow = false
	r.denseUntil = time.Time{}
	r.previousGCCycles = 0
	r.snapshotSequence = 0
	r.automaticSnapshots = 0
	r.lastSnapshotAt = make(map[string]time.Time)
	r.heapDumps = nil
	r.heapDumpsBytes = 0
	r.status = ReportStatus{StartedAt: time.Now()}
	if r.started && !r.closed {
		if reportPath := PromoteDraft(basePath, r.acceptDraft); reportPath != "" && r.onReportArchived != nil {
			r.onReportArchived(reportPath)
		}
	}
}

func (r *Recorder) releaseDraftLocked() {
	if r.draftLock == nil {
		return
	}
	os.Remove(r.draftLock.Name())
	unlockDraft(r.draftLock)
	r.draftLock = nil
}

func (r *Recorder) WriteReport() error {
	// A manual report is a completeness boundary: drain accepted pressure/reset facts first
	// so the exported copy includes them. This happens outside the snapshot lock, so a
	// concurrent automatic worker cannot hold up the drain behind it.
	r.flushDiagnostics()
	sample := sampleFromTotal(memory.Total())
	if memory.AvailableAvailable() {
		sample.availableKnown = true
		sample.available = memory.Available()
	}
	err := r.snapshot(SnapshotReasonManual, sample, true, true)
	if err != nil {
		return E.Cause(err, "write snapshot")
	}
	r.access.Lock()
	defer r.access.Unlock()
	reportsDir := filepath.Join(r.basePath, ReportsDirectoryName)
	err = os.MkdirAll(reportsDir, 0o777)
	if err != nil {
		return E.Cause(err, "create reports directory")
	}
	r.chown(reportsDir)
	destPath, err := nextAvailableReportPath(reportsDir, time.Now().UTC())
	if err != nil {
		return err
	}
	r.appendEventLocked(eventRecord{
		Type:                 eventTypeReport,
		MemoryBytes:          sample.usage,
		AvailableBytes:       sample.available,
		AvailableKnown:       sample.availableKnown,
		FootprintUnavailable: sample.footprintUnavailable,
	})
	err = copyDirectory(r.draftPath, destPath)
	if err != nil {
		os.RemoveAll(destPath)
		return E.Cause(err, "copy draft to ", destPath)
	}
	r.chownTree(destPath)
	if r.onReportArchived != nil {
		r.onReportArchived(destPath)
	}
	return nil
}

func (r *Recorder) BeginReload() {
	r.access.Lock()
	defer r.access.Unlock()
	r.reloading = true
}

func (r *Recorder) EndReload() {
	r.access.Lock()
	defer r.access.Unlock()
	if !r.reloading {
		return
	}
	r.reloading = false
	if r.carriedState != nil {
		r.carriedState = nil
		r.appendEventLocked(eventRecord{Type: eventTypeStop})
	}
}

func (r *Recorder) instanceStarted(config timerConfig, thresholds pressureThresholds) *timerState {
	r.access.Lock()
	defer r.access.Unlock()
	r.status.MemoryLimit = config.memoryLimit
	eventType := eventTypeStart
	var carriedState *timerState
	if r.reloading {
		r.reloading = false
		carriedState = r.carriedState
		r.carriedState = nil
		if carriedState != nil {
			eventType = eventTypeReload
		}
	}
	r.appendEventLocked(eventRecord{
		Type:         eventType,
		Policy:       config.policyMode.String(),
		MemoryLimit:  config.memoryLimit,
		TriggerBytes: thresholds.trigger,
		ArmedBytes:   thresholds.armed,
		ResumeBytes:  thresholds.resume,
		ReportOnly:   config.killerDisabled,
	})
	return carriedState
}

func (r *Recorder) instanceStopped(state timerState) {
	r.access.Lock()
	defer r.access.Unlock()
	if r.reloading {
		r.carriedState = &state
		return
	}
	r.appendEventLocked(eventRecord{Type: eventTypeStop})
}

func (r *Recorder) sample(sample memorySample, state pressureState, connections int) {
	now := time.Now()
	r.access.Lock()
	defer r.access.Unlock()
	if r.closed {
		return
	}
	r.observeLocked(sample)
	if r.hasRow && state == r.lastRowState {
		interval := normalSampleInterval
		// v0.1.70: Armed/Triggered rows follow the real pressure poll sequence (2s -> 4s -> 8s).
		// A finite dense window must not silently drop subsequent pressure rows back to the
		// 60s Normal cadence. Event rows remain immediate and no independent timer is added.
		if state != pressureStateNormal || now.Before(r.denseUntil) {
			interval = pressureSampleInterval
		}
		if now.Sub(r.lastRowAt) < interval {
			return
		}
	}
	err := r.ensureDraftLocked()
	if err != nil {
		return
	}
	metrics.Read(r.metricsSamples)
	gcCycles := r.metricsSamples[4].Value.Uint64()
	runtimeTotal := r.metricsSamples[0].Value.Uint64()
	heapReleased := r.metricsSamples[5].Value.Uint64()
	row := timelineRow{
		At:                   now.UTC().Format(time.RFC3339),
		State:                state.String(),
		MemoryBytes:          sample.usage,
		AvailableBytes:       sample.available,
		AvailableKnown:       sample.availableKnown,
		FootprintUnavailable: sample.footprintUnavailable,
		GoMemoryBytes:        runtimeTotal,
		GoHeapLiveBytes:      r.metricsSamples[1].Value.Uint64(),
		GoStackBytes:         r.metricsSamples[2].Value.Uint64(),
		Goroutines:           r.metricsSamples[3].Value.Uint64(),
		Connections:          connections,
		// GOMEMLIMIT accounting: total minus released. Saturating, because a runtime
		// could in principle report released > total transiently and an underflow would
		// wrap to an enormous number that reads as a catastrophic event.
		GoRuntimeManagedBytes: subtractFloor(runtimeTotal, heapReleased),
		GoMemoryLimitBytes:    r.metricsSamples[6].Value.Uint64(),
		GOGCPercent:           r.metricsSamples[7].Value.Uint64(),
	}
	if r.hasRow {
		row.GCCycles = gcCycles - r.previousGCCycles
	}
	r.previousGCCycles = gcCycles
	r.hasRow = true
	r.lastRowAt = now
	r.lastRowState = state
	timelinePath := filepath.Join(r.draftPath, timelineFileName)
	err = appendRecord(timelinePath, row)
	if err != nil {
		r.logger.Error(E.Cause(err, "OOM report: write timeline"))
		return
	}
	r.chown(timelinePath)
}

func (r *Recorder) recordPressure(job recorderDiagnosticJob) {
	sample := job.before
	r.access.Lock()
	defer r.access.Unlock()
	r.observeLocked(sample)
	r.denseUntil = time.Now().Add(denseSampleWindow)
	r.appendEventLocked(eventRecord{
		Type:                 eventTypePressure,
		MemoryBytes:          sample.usage,
		AvailableBytes:       sample.available,
		AvailableKnown:       sample.availableKnown,
		FootprintUnavailable: sample.footprintUnavailable,
		DiagnosticSeq:        job.sequence,
		DiagnosticObservedAt: job.observedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (r *Recorder) recordStateChange(state pressureState, sample memorySample) {
	r.access.Lock()
	defer r.access.Unlock()
	r.observeLocked(sample)
	r.denseUntil = time.Now().Add(denseSampleWindow)
	r.appendEventLocked(eventRecord{
		Type:                 eventTypeState,
		State:                state.String(),
		MemoryBytes:          sample.usage,
		AvailableBytes:       sample.available,
		AvailableKnown:       sample.availableKnown,
		FootprintUnavailable: sample.footprintUnavailable,
	})
}

func (r *Recorder) appendResetEventLocked(job recorderDiagnosticJob) {
	r.observeLocked(job.before)
	r.denseUntil = time.Now().Add(denseSampleWindow)
	r.appendEventLocked(eventRecord{
		Type:                 eventTypeReset,
		Reason:               job.reason,
		MemoryBytes:          job.before.usage,
		AvailableBytes:       job.before.available,
		AvailableKnown:       job.before.availableKnown,
		FootprintUnavailable: job.before.footprintUnavailable,
		MemoryAfterBytes:     job.after.usage,
		Connections:          job.connections,
		ReportOnly:           job.reportOnly,
		DiagnosticSeq:        job.sequence,
		DiagnosticObservedAt: job.observedAt.UTC().Format(time.RFC3339Nano),
	})
}

func (r *Recorder) snapshot(reason string, sample memorySample, heapDump bool, force bool) error {
	r.snapshotAccess.Lock()
	defer r.snapshotAccess.Unlock()
	now := time.Now()
	if !force {
		if r.automaticSnapshots >= maxAutomaticSnapshots {
			r.recordHeapDumpSkip(reason, heapDump, "automatic-snapshot-cap")
			return nil
		}
		var minInterval time.Duration
		switch reason {
		case SnapshotReasonPressure:
			minInterval = pressureSnapshotMinInterval
		case SnapshotReasonReset:
			minInterval = resetSnapshotMinInterval
		}
		lastAt, found := r.lastSnapshotAt[reason]
		if found && now.Sub(lastAt) < minInterval {
			r.recordHeapDumpSkip(reason, heapDump, "min-interval")
			return nil
		}
	}
	r.access.Lock()
	if r.closed {
		r.access.Unlock()
		return E.New("OOM recorder closed")
	}
	err := r.ensureDraftLocked()
	r.access.Unlock()
	if err != nil {
		return err
	}
	r.snapshotSequence++
	sequence := r.snapshotSequence
	if !force {
		r.automaticSnapshots++
	}
	r.lastSnapshotAt[reason] = now
	prefix := "snapshot-" + strconv.Itoa(sequence) + "-" + reason
	payload := r.runSnapshotPayload(reason, prefix)
	var dump heapDumpOutcome
	if heapDump {
		dump = r.writeHeapDump(prefix)
	}
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	stats := &runtimeStats{
		HeapAlloc:    memStats.HeapAlloc,
		HeapObjects:  memStats.HeapObjects,
		HeapInuse:    memStats.HeapInuse,
		HeapIdle:     memStats.HeapIdle,
		HeapReleased: memStats.HeapReleased,
		HeapSys:      memStats.HeapSys,
		StackInuse:   memStats.StackInuse,
		StackSys:     memStats.StackSys,
		Sys:          memStats.Sys,
		TotalAlloc:   memStats.TotalAlloc,
		NumGC:        memStats.NumGC,
		NumGoroutine: runtime.NumGoroutine(),
		NextGC:       memStats.NextGC,
	}
	if memStats.LastGC > 0 {
		stats.LastGC = time.Unix(0, int64(memStats.LastGC)).UTC().Format(time.RFC3339)
	}
	r.access.Lock()
	defer r.access.Unlock()
	r.status.Snapshots = sequence
	r.observeLocked(sample)
	r.writeLogLocked()
	event := eventRecord{
		Type:                 eventTypeSnapshot,
		Reason:               reason,
		Sequence:             sequence,
		Prefix:               prefix,
		MemoryBytes:          sample.usage,
		AvailableBytes:       sample.available,
		AvailableKnown:       sample.availableKnown,
		FootprintUnavailable: sample.footprintUnavailable,
		Runtime:              stats,
		HeapDump:             heapDump && dump.result == heapDumpResultOK,
	}
	if heapDump {
		event.HeapDumpResult = dump.result
		if dump.result == heapDumpResultOK {
			event.HeapDumpFile = dump.file
		}
		event.HeapDumpBytes = dump.bytes
		durationNs := dump.duration.Nanoseconds()
		event.HeapDumpDurationNs = &durationNs
		if dump.err != nil {
			event.HeapDumpError = dump.err.Error()
		}
		event.HeapDumpEvicted = dump.evicted
		event.HeapDumpEvictedBytes = dump.evictedBytes
		event.HeapDumpRetainedCount = dump.retainedCount
		event.HeapDumpRetainedBytes = dump.retainedBytes
		event.HeapDumpBudgetBytes = dump.budgetBytes
		event.HeapDumpBudgetExceeded = dump.exceeded
	}
	if payload.result != "" {
		event.SnapshotPayloadResult = payload.result
		event.SnapshotPayloadBytes = payload.bytes
		if payload.ran {
			durationNs := payload.duration.Nanoseconds()
			event.SnapshotPayloadDurationNs = &durationNs
		}
		event.SnapshotPayloadSkipReason = payload.skipReason
		event.SnapshotPayloadTotalBytes = payload.totalBytes
		event.SnapshotPayloadBudgetBytes = payload.budgetBytes
		event.SnapshotPayloadBudgetExceeded = payload.exceeded
	}
	r.appendEventLocked(event)
	return nil
}

func (r *Recorder) snapshotPayloadBudgetLimit() int64 {
	if r.snapshotPayloadBudgetBytes > 0 {
		return r.snapshotPayloadBudgetBytes
	}
	return maxSnapshotPayloadBytes
}

// snapshotPayloadBytesInDraft sums the snapshot-* files actually on disk, excluding heap dumps
// (which have their own retention budget). Reading the directory makes the budget follow real
// bytes after a draft directory was lost/recreated and charges manual snapshot payloads too.
func (r *Recorder) snapshotPayloadBytesInDraft() int64 {
	entries, err := os.ReadDir(r.draftPath)
	if err != nil {
		return 0
	}
	var total int64
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "snapshot-") || strings.HasSuffix(name, heapDumpFileSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		total += info.Size()
	}
	return total
}

func snapshotPayloadFilesBytes(draftPath string, prefix string) int64 {
	entries, err := os.ReadDir(draftPath)
	if err != nil {
		return 0
	}
	prefixWithDot := prefix + "."
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), prefixWithDot) {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		total += info.Size()
	}
	return total
}

// runSnapshotPayload applies the snapshot bundle budget. Manual snapshots (WriteReport) get the
// full callback and are never refused by the automatic budget; pressure/reset snapshots get only
// the light callback, and no callback at all once the draft's snapshot-* payload has reached the
// byte budget. Every outcome is reported with the actual measured bytes/duration and a truthful
// skip reason rather than silently dropping files.
func (r *Recorder) runSnapshotPayload(reason string, prefix string) snapshotPayloadOutcome {
	if r.snapshotCallback == nil && r.lightSnapshotCallback == nil {
		return snapshotPayloadOutcome{}
	}
	full := reason == SnapshotReasonManual
	budget := r.snapshotPayloadBudgetLimit()
	total := r.snapshotPayloadBytesInDraft()
	out := snapshotPayloadOutcome{totalBytes: total, budgetBytes: budget, exceeded: total > budget}
	callback := r.lightSnapshotCallback
	if full {
		callback = r.snapshotCallback
	}
	if callback == nil {
		out.result = snapshotPayloadResultSkipped
		if full {
			out.skipReason = snapshotPayloadSkipFullCallbackAbsent
		} else {
			out.skipReason = snapshotPayloadSkipLightCallbackAbsent
		}
		return out
	}
	if !full && total >= budget {
		out.result = snapshotPayloadResultSkipped
		out.skipReason = snapshotPayloadSkipBudget
		return out
	}
	started := time.Now()
	callback(r.draftPath, prefix)
	out.duration = time.Since(started)
	out.ran = true
	out.bytes = snapshotPayloadFilesBytes(r.draftPath, prefix)
	total = r.snapshotPayloadBytesInDraft()
	out.totalBytes = total
	out.exceeded = total > budget
	if full {
		out.result = snapshotPayloadResultFull
	} else {
		out.result = snapshotPayloadResultLight
	}
	return out
}

// recordHeapDumpSkip makes a suppressed heap-dump attempt visible. It records only when heapDump
// (the would-be dump decision) is true: inside snapshot() when an automatic limit rejects a
// requested dump, and from the crisis reset call site when the full dump is intentionally not
// taken synchronously. Snapshots that never asked for a dump do not produce this event.
func (r *Recorder) recordHeapDumpSkip(reason string, heapDump bool, skipReason string) {
	if !heapDump {
		return
	}
	r.access.Lock()
	defer r.access.Unlock()
	r.appendHeapDumpSkipLocked(reason, skipReason)
}

func (r *Recorder) appendHeapDumpSkipLocked(reason string, skipReason string) {
	r.appendEventLocked(eventRecord{
		Type:               eventTypeHeapDumpSkip,
		Reason:             reason,
		HeapDumpResult:     heapDumpResultSkipped,
		HeapDumpSkipReason: skipReason,
	})
}

// writeHeapDump writes one snapshot's dump under <prefix>.heap.dump.
//
// The caller holds snapshotAccess. The write goes through a dot-prefixed temporary file that is
// renamed only after the file is closed and validated, so a failed attempt cannot destroy or
// half-replace a successful dump. Retention never removes the just-written dump.
func (r *Recorder) writeHeapDump(prefix string) heapDumpOutcome {
	started := time.Now()
	out := heapDumpOutcome{
		file:          prefix + heapDumpFileSuffix,
		retainedCount: len(r.heapDumps),
		retainedBytes: r.heapDumpsBytes,
		budgetBytes:   r.heapDumpRetentionBytes(),
	}
	finish := func() heapDumpOutcome {
		out.duration = time.Since(started)
		return out
	}
	fail := func(err error) heapDumpOutcome {
		out.result = heapDumpResultFailed
		out.err = err
		out.file = ""
		out.bytes = 0
		return finish()
	}

	name := prefix + heapDumpFileSuffix
	dumpPath := filepath.Join(r.draftPath, name)
	// A leading dot keeps a leftover from a killed process out of copyDirectory (it skips dot
	// files); the old heap.dump.tmp name was eligible to be copied into a report.
	tempPath := filepath.Join(r.draftPath, "."+name+".tmp")
	file, err := os.OpenFile(tempPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		r.logger.Error(E.Cause(err, "OOM report: create heap dump"))
		return fail(err)
	}
	writer := r.heapDumpWriter
	if writer == nil {
		writer = func(file *os.File) { runtimeDebug.WriteHeapDump(file.Fd()) }
	}
	writer(file)
	if err = file.Close(); err != nil {
		os.Remove(tempPath)
		r.logger.Error(E.Cause(err, "OOM report: close heap dump"))
		return fail(err)
	}
	// WriteHeapDump discards the runtime's write(2) errors, so an ENOSPC short write still
	// returns normally, and Close does not necessarily report it either. The header and the
	// terminal EOF tag catch an empty or truncated file before it can replace a good dump.
	if err = validateHeapDumpFile(tempPath); err != nil {
		os.Remove(tempPath)
		r.logger.Error(E.Cause(err, "OOM report: invalid heap dump"))
		return fail(err)
	}
	info, err := os.Stat(tempPath)
	if err != nil {
		os.Remove(tempPath)
		r.logger.Error(E.Cause(err, "OOM report: stat heap dump"))
		return fail(err)
	}
	if err = os.Rename(tempPath, dumpPath); err != nil {
		os.Remove(tempPath)
		r.logger.Error(E.Cause(err, "OOM report: rename heap dump"))
		return fail(err)
	}
	r.chown(dumpPath)

	out.result = heapDumpResultOK
	out.bytes = info.Size()
	out.file = name
	r.heapDumps = append(r.heapDumps, retainedHeapDump{name: name, bytes: out.bytes})
	r.heapDumpsBytes += out.bytes
	maxCount := r.heapDumpRetentionCount()
	maxBytes := r.heapDumpRetentionBytes()
	out.evicted, out.evictedBytes = r.pruneHeapDumpsLocked(name, maxCount, maxBytes)
	out.retainedCount = len(r.heapDumps)
	out.retainedBytes = r.heapDumpsBytes
	out.budgetBytes = maxBytes
	out.exceeded = out.retainedCount > maxCount || out.retainedBytes > maxBytes
	if out.exceeded {
		r.logger.Warn("OOM report: heap dump retention exceeded: kept ", out.retainedCount,
			" dumps, ", out.retainedBytes, " bytes (budget ", maxBytes, " bytes, max ", maxCount,
			"); the newest dump is never evicted")
	}
	return finish()
}

// pruneHeapDumpsLocked removes the oldest successful dumps until the retained set fits the count
// and byte bounds. The just-written dump named keep is never removed: retaining the current
// evidence is more important than meeting the cap, and the snapshot event records the overage.
// The candidate list is this recorder's own successful writes, so no unrelated draft file is
// ever considered for deletion.
func (r *Recorder) pruneHeapDumpsLocked(keep string, maxCount int, maxBytes int64) (evicted []string, evictedBytes int64) {
	// Reconcile against the files actually present before enforcing the budget. A draft
	// directory that was lost and recreated must not leave ghost entries that make the
	// retained count/bytes claim evidence that no longer exists. Counting the stat size also
	// keeps the budget tied to the real on-disk file bytes.
	live := r.heapDumps[:0]
	var liveBytes int64
	for _, entry := range r.heapDumps {
		info, err := os.Stat(filepath.Join(r.draftPath, entry.name))
		if err != nil || info.IsDir() {
			continue
		}
		entry.bytes = info.Size()
		live = append(live, entry)
		liveBytes += entry.bytes
	}
	r.heapDumps = live
	r.heapDumpsBytes = liveBytes

	for len(r.heapDumps) > 0 && (len(r.heapDumps) > maxCount || r.heapDumpsBytes > maxBytes) {
		index := 0
		if r.heapDumps[index].name == keep {
			index = 1
		}
		if index >= len(r.heapDumps) {
			break
		}
		entry := r.heapDumps[index]
		err := os.Remove(filepath.Join(r.draftPath, entry.name))
		if err != nil && !os.IsNotExist(err) {
			r.logger.Error(E.Cause(err, "OOM report: evict heap dump ", entry.name))
			break
		}
		r.heapDumps = append(r.heapDumps[:index], r.heapDumps[index+1:]...)
		r.heapDumpsBytes -= entry.bytes
		evicted = append(evicted, entry.name)
		evictedBytes += entry.bytes
		r.logger.Info("OOM report: evicted heap dump ", entry.name, " (", entry.bytes, " bytes) to stay within heap dump retention")
	}
	return evicted, evictedBytes
}

func (r *Recorder) heapDumpRetentionCount() int {
	if r.heapDumpMaxCount > 0 {
		return r.heapDumpMaxCount
	}
	return maxRetainedHeapDumps
}

func (r *Recorder) heapDumpRetentionBytes() int64 {
	if r.heapDumpMaxBytes > 0 {
		return r.heapDumpMaxBytes
	}
	return maxRetainedHeapDumpBytes
}

// validateHeapDumpFile is a cheap completeness check for a legacy text heap dump. The Go runtime
// ignores write errors while dumping, so this turns an empty or short file into a visible failed
// attempt. It is a header plus one-byte EOF-tail check, not a structural parse: a mid-file short
// write that still reaches the terminal EOF byte cannot be proven absent from this check alone.
func validateHeapDumpFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() < int64(len(heapDumpMagic)+1) {
		return E.New("heap dump too short: ", info.Size(), " bytes")
	}
	header := make([]byte, len(heapDumpMagic))
	if _, err = io.ReadFull(file, header); err != nil {
		return E.Cause(err, "read heap dump header")
	}
	if string(header) != heapDumpMagic {
		return E.New("heap dump has unexpected header")
	}
	last := make([]byte, 1)
	if _, err = file.ReadAt(last, info.Size()-1); err != nil {
		return E.Cause(err, "read heap dump tail")
	}
	if last[0] != 0 {
		return E.New("heap dump is missing its terminal EOF tag")
	}
	return nil
}

func (r *Recorder) observeLocked(sample memorySample) {
	if sample.usage > r.status.PeakMemory {
		r.status.PeakMemory = sample.usage
	}
	if sample.availableKnown && (!r.status.AvailableKnown || sample.available < r.status.MinAvailable) {
		r.status.AvailableKnown = true
		r.status.MinAvailable = sample.available
	}

	// The budget is computed HERE, where usage and available describe the same instant, and
	// never by combining extrema from different samples. See ObservedBudget.
	//
	// An unavailable footprint contributes no observed budget: its zero is the absence of a
	// measurement, not a process that uses no memory. Adding that zero to a real available figure
	// would invent the most optimistic budget in the report out of the least informed sample.
	if sample.availableKnown && !sample.footprintUnavailable {
		observed := sample.usage + sample.available
		if !r.status.BudgetObserved {
			r.status.BudgetObserved = true
			r.status.LatestObservedBudget = observed
			r.status.MinObservedBudget = observed
			r.status.MaxObservedBudget = observed
			return
		}
		r.status.LatestObservedBudget = observed
		if observed < r.status.MinObservedBudget {
			r.status.MinObservedBudget = observed
		}
		if observed > r.status.MaxObservedBudget {
			r.status.MaxObservedBudget = observed
		}
	}
}

func (r *Recorder) ensureDraftLocked() error {
	if r.draftCreated {
		_, err := os.Stat(r.draftPath)
		if err == nil {
			return nil
		}
		r.logger.Error("OOM report: draft directory lost, recreating")
		r.releaseDraftLocked()
		r.draftCreated = false
		r.hasRow = false
	}
	if !r.started {
		return E.New("OOM recorder not started")
	}
	if r.closed {
		return E.New("OOM recorder closed")
	}
	err := os.MkdirAll(r.draftPath, 0o777)
	if err != nil {
		r.logger.Error(E.Cause(err, "OOM report: create draft directory"))
		return E.Cause(err, "create draft directory ", r.draftPath)
	}
	r.chown(r.draftPath)
	lockPath := filepath.Join(r.draftPath, lockFileName)
	r.draftLock, err = lockDraft(lockPath)
	if err != nil {
		return E.Cause(err, "lock draft directory ", r.draftPath)
	}
	r.chown(lockPath)
	r.draftCreated = true
	r.writeMetadataLocked()
	return nil
}

func (r *Recorder) appendEventLocked(event eventRecord) {
	if r.closed {
		return
	}
	err := r.ensureDraftLocked()
	if err != nil {
		return
	}
	event.At = time.Now().UTC().Format(time.RFC3339)
	eventsPath := filepath.Join(r.draftPath, eventsFileName)
	if r.eventWriteHook != nil {
		r.eventWriteHook(eventsPath)
	}
	err = appendRecord(eventsPath, event)
	if err != nil {
		r.logger.Error(E.Cause(err, "OOM report: write events"))
	} else {
		r.chown(eventsPath)
	}
	r.writeMetadataLocked()
}

func (r *Recorder) writeMetadataLocked() {
	if r.metadataCallback == nil {
		return
	}
	r.status.RecordedAt = time.Now()
	status := r.status
	stats := r.DiagnosticQueueStats()
	status.DiagnosticQueueCapacity = stats.QueueCapacity
	status.DiagnosticQueueDepth = stats.QueueDepth
	status.DiagnosticQueueAccepted = stats.Accepted
	status.DiagnosticQueueFinished = stats.Finished
	status.DiagnosticQueueFailed = stats.Failed
	status.DiagnosticDroppedPressure = stats.DroppedPressure
	status.DiagnosticDroppedReset = stats.DroppedReset
	status.DiagnosticDroppedClosed = stats.DroppedClosed
	status.DiagnosticOverflowEvents = stats.OverflowEvents
	status.DiagnosticQueueHighWatermark = stats.HighWatermark
	content, err := json.Marshal(r.metadataCallback(status))
	if err != nil {
		return
	}
	content = r.mergeExtraMetadata(content)
	r.writeFile(filepath.Join(r.draftPath, metadataFileName), content)
}

// SetExtraMetadata adds one top-level object to the written metadata, produced lazily.
//
// # Why this exists instead of another field in the callback
//
// The metadata document is built by the client (experimental/libbox), which does not and should
// not know about the admission guard: its contract is the report schema the app reads. The
// guard's counters are owned by this package, so this package contributes them, and the client's
// schema is left alone. A consumer that does not know the key ignores it, which is what makes
// this additive rather than a schema change.
//
// The value is produced at write time, not at registration time, so the numbers describe the
// state at the moment the report snapshot was taken rather than at service construction.
func (r *Recorder) SetExtraMetadata(key string, value func() any) {
	if r == nil || key == "" || value == nil {
		return
	}
	r.access.Lock()
	if r.extraMetadata == nil {
		r.extraMetadata = make(map[string]func() any)
	}
	r.extraMetadata[key] = value
	r.access.Unlock()
}

// mergeExtraMetadata splices the registered keys into a JSON object.
//
// # Why it re-encodes instead of wrapping
//
// Wrapping would change the document's shape - every existing key would move one level down -
// and the app and acceptOOMDraft() both read that shape. Splicing keeps every existing key where
// it was and adds siblings, so an older reader sees exactly the document it saw before.
//
// A callback document that is not a JSON object (or does not parse) is returned unchanged: a
// reporting extra must never be able to destroy the report it was added to.
func (r *Recorder) mergeExtraMetadata(content []byte) []byte {
	if len(r.extraMetadata) == 0 {
		return content
	}
	var document map[string]any
	if err := json.Unmarshal(content, &document); err != nil || document == nil {
		return content
	}
	added := false
	for key, value := range r.extraMetadata {
		produced := value()
		if produced == nil {
			continue
		}
		document[key] = produced
		added = true
	}
	if !added {
		return content
	}
	merged, err := json.Marshal(document)
	if err != nil {
		return content
	}
	return merged
}

func (r *Recorder) writeLogLocked() {
	if r.logCallback == nil {
		return
	}
	content := r.logCallback()
	if len(content) == 0 {
		return
	}
	r.writeFile(filepath.Join(r.draftPath, logFileName), content)
}

func (r *Recorder) writeFile(path string, content []byte) {
	err := os.WriteFile(path, content, 0o666)
	if err != nil {
		r.logger.Error(E.Cause(err, "OOM report: write ", filepath.Base(path)))
		return
	}
	r.chown(path)
}

func (r *Recorder) chown(path string) {
	if r.ownerCallback != nil {
		r.ownerCallback(path)
	}
}

func (r *Recorder) chownTree(directory string) {
	r.chown(directory)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		r.chown(filepath.Join(directory, entry.Name()))
	}
}

// subtractFloor returns a - b, or 0 when b exceeds a.
//
// An unsigned underflow here would produce a near-2^64 value that a reader would take for
// a catastrophic allocation event, which is worse than reporting zero.
func subtractFloor(a uint64, b uint64) uint64 {
	if b > a {
		return 0
	}
	return a - b
}

func appendRecord(path string, record any) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return err
	}
	defer file.Close()
	return json.NewEncoder(file).Encode(record)
}
