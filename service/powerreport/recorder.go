package powerreport

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime/metrics"
	"runtime/pprof"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service/pause"
)

const (
	DraftDirectoryName   = "power_draft"
	ReportsDirectoryName = "power_reports"

	timelineFileName         = "timeline.jsonl"
	eventsFileName           = "events.jsonl"
	metadataFileName         = "metadata.json"
	logFileName              = "go.log"
	goroutineProfileFileName = "goroutine.pb.gz"

	defaultGateInterval     = 5 * time.Second
	defaultSampleInterval   = time.Minute
	defaultFlushInterval    = 15 * time.Minute
	defaultFallbackInterval = 10 * time.Minute

	// Burst sampling after a memory-relevant event. Five seconds is fast enough to see the step a
	// close-all or a reclaim pass makes, slow enough that a two-minute burst costs 24 samples, and
	// far cheaper than a continuous high-rate series. The cooldown and the hourly cap are what keep
	// an event storm from turning the report into a profiler.
	defaultBurstInterval   = 5 * time.Second
	defaultBurstDuration   = 2 * time.Minute
	defaultBurstCooldown   = 5 * time.Minute
	defaultBurstMaxPerHour = 12

	activityRefreshNano = int64(time.Second)

	// defaultDraftBudgetBytes is the on-disk size at which one draft is sealed. The seal is
	// decided at a flush boundary and runs the normal Close path (final flush, metadata,
	// completion marker, archive), so a report over this threshold is never left as a draft that
	// could grow without bound. A Manager immediately continues with a new report segment.
	// 32 MiB leaves half of the 64 MiB power_reports retention budget for the final
	// sample/metadata/profile/log tail of the sealed report.
	defaultDraftBudgetBytes int64 = 32 << 20

	rowCapacity   = 4096
	eventCapacity = 8192
	// diagnosticEventDrainLimit is the one shared "events full" threshold for the diagnostic
	// queue. Draining stops here so the next primary reclaim event still has a companion slot;
	// the worker and Close use this same threshold to decide when that batch must be flushed.
	diagnosticEventDrainLimit = eventCapacity - 1

	maxDNSDomains      = 512
	maxRowDNSDomains   = 8
	maxProfiles        = 3
	profileMinInterval = 2 * time.Minute
	profileMaxDuration = 10 * time.Second

	// profileSkipReasonMemoryPressureCritical is recorded when a profile opportunity would
	// otherwise start/write but the existing pressure band is Critical. It deliberately does not
	// consume the profile interval/quota: the next opportunity after pressure recovers may run.
	profileSkipReasonMemoryPressureCritical = "memory-pressure-critical"
)

type Options struct {
	BasePath        string
	Logger          logger.Logger
	Metadata        any
	OwnerCallback   func(path string)
	LogCallback     func() []byte
	ProfileCallback func(path string)
	// StartClassification is supplied by the lifecycle owner when the recorder starts:
	// cold-service-start (no live Box instance yet) or mid-session-existing-instance (recording
	// enabled while a Box is already running). Empty becomes "unspecified"; the recorder never
	// guesses cold start from a missing instance.
	StartClassification string
	GateInterval        time.Duration
	SampleInterval      time.Duration
	FlushInterval       time.Duration
	FallbackInterval    time.Duration
	// Burst sampling: after a low-frequency event that changes memory state, sample every
	// BurstInterval for BurstDuration, then stay quiet for BurstCooldown. BurstMaxPerHour bounds
	// the total. Zero values select the defaults.
	BurstInterval   time.Duration
	BurstDuration   time.Duration
	BurstCooldown   time.Duration
	BurstMaxPerHour int
	// ConnectionStats is the tracker's current view, or nil when the caller has no tracker to
	// offer. It is called from the sampling worker; it must not block.
	ConnectionStats func() ConnectionStats
	// DraftBudgetBytes is the on-disk size of one draft at which the worker seals the report.
	// Zero selects the default (32 MiB). The seal is checked after a successful flush; the
	// normal Close path archives the sealed report and Manager continues with a new segment
	// whose metadata names the previous reportId. Tests set a small value.
	DraftBudgetBytes int64
	// OnDraftBudgetSealed is optional. Manager calls it exactly once after a budget-sealed report
	// has been archived successfully: reportPath is the finalized archive directory (the exact
	// just-sealed report, a safe keepPath for retention). The callback runs after Manager locks
	// are released and never on the recording worker. It is not called when the seal Close failed
	// or when an explicit Manager.Close won before the continuation. libbox PowerReportOptions
	// injects the existing power archive retention policy here; the implementation may prune
	// older archives and must not block the recorder. A panic is recovered and logged.
	OnDraftBudgetSealed func(reportPath string)
	// MemoryPressure is optional and reports the existing process pressure band. The recorder
	// reads it at the gates below; a MemoryPressureCritical answer suppresses heavy diagnostic
	// work (a CPU profile start, or the six-profile payload of an automatic budget seal) and
	// records a reason. Normal/Warning/Unknown preserve the old behavior, as does a nil callback
	// (a direct caller with no pressure signal). It is called from the recorder worker/close
	// paths and must be a cheap, non-blocking read.
	MemoryPressure func() MemoryPressure
	// MemoryPressurePush says the producer already calls RecordMemoryPressure on every
	// real band transition (the daemon installs that hook together with recording). The
	// recorder then needs no periodic pressure poll just to discover transitions; its
	// ordinary full-snapshot cadence still uses the latest pushed band. Pull-only callers
	// leave this false and retain the bounded 30-second pressure check.
	MemoryPressurePush bool
	// AuxiliarySnapshot is optional. When set, one dedicated sampler goroutine invokes it; the
	// existing recording worker only waits a bounded 500 ms for a reply and wakes immediately on
	// Close. It must return an immutable value. nil means the feature is absent, not zero.
	AuxiliarySnapshot func() AuxiliaryMemorySnapshot
	// ValidateAuxiliarySnapshot optionally confirms that the returned snapshot still belongs
	// to the live instance. The worker calls it after the sampler returns and before attaching
	// data; a false result records an explicit stale gap, never the old values.
	ValidateAuxiliarySnapshot func(AuxiliaryMemorySnapshot) bool
}

// MemoryPressure is the powerreport-side view of the existing OOM/Guard pressure band. It is not
// a second pressure state machine: libbox maps oomkiller.Service.MemoryPressure() into it.
type MemoryPressure uint8

const (
	MemoryPressureUnknown MemoryPressure = iota
	MemoryPressureNormal
	MemoryPressureWarning
	MemoryPressureCritical
)

type Recorder struct {
	draftPath           string
	logger              logger.Logger
	metadata            any
	ownerCallback       func(path string)
	logCallback         func() []byte
	profileCallback     func(path string)
	startClassification string
	gateNano            int64
	sampleNano          int64
	flushInterval       time.Duration
	fallbackInterval    time.Duration
	baseTime            time.Time

	_                [64]byte
	lastActivity     atomic.Int64
	lastActivityWall atomic.Int64
	_                [64]byte

	wakePending  atomic.Bool
	lastWakeNano atomic.Int64
	lastSampleAt atomic.Int64
	pendingBreak atomic.Pointer[breakRecord]
	notify       chan struct{}

	dnsQueries                atomic.Uint64
	connectionsOpened         atomic.Uint64
	networkPathUpdates        atomic.Uint64
	eventSeq                  atomic.Uint64
	sampleSeq                 atomic.Uint64
	quickFlushRequested       atomic.Bool
	diagnosticAccess          sync.RWMutex
	diagnosticClosed          bool // guarded by diagnosticAccess
	diagnosticDropped         atomic.Uint64
	diagnosticQueueDropped    atomic.Uint64
	diagnosticOverflowDropped atomic.Uint64
	diagnosticAccepted        atomic.Uint64
	diagnosticDrained         atomic.Uint64
	diagnosticClosedDropped   atomic.Uint64
	diagnosticQueue           chan queuedMemoryDiagnostic
	// diagnosticLosses is the additive ledger for diagnostics lost before the event array. Each
	// accumulator has its own leaf mutex and is safe from producer goroutines; it is deliberately
	// not guarded by access (see diagnostics.go).
	diagnosticLosses diagnosticLossLedger

	trafficAccess sync.RWMutex
	traffic       map[trafficKey]*TrafficCounter

	dnsAccess  sync.Mutex
	dnsDomains map[string]uint64

	access      sync.Mutex
	networkType string
	networkPath string
	rows        []timelineRow
	events      []eventRecord
	previous    previousSample
	lastFlushAt time.Time
	started     bool
	closed      bool
	// active is the cheap per-I/O admission gate for callbacks captured while recording was
	// live. It becomes false as soon as Close starts so existing dialer/WireGuard hooks stop
	// doing clock, atomic-counter and Touch work; a later manager generation is a new
	// Recorder and never revives these closures. Guarded by access when set, read atomically
	// by the network hot path.
	active                    atomic.Bool
	metricsSamples            []metrics.Sample
	auxiliarySnapshot         func() AuxiliaryMemorySnapshot
	validateAuxiliarySnapshot func(AuxiliaryMemorySnapshot) bool
	auxRequests               chan chan AuxiliaryMemorySnapshot
	lastDeviceState           deviceState
	deviceStateValid          bool
	profiles                  []profileEntry
	lastProfileAt             time.Time
	profileFile               *os.File
	profileTimer              *time.Timer
	awake                     bool
	wakeAt                    time.Time
	wakeUsage                 systemUsage
	wakeDNSQueries            uint64
	wakeConnections           uint64
	windowRate                float64

	// pendingRecentHistory and recentRing are the bounded recent basic-metric diagnostics. Both
	// are guarded by access; see diagnostics_ring.go for the fixed memory budget and loss rules.
	pendingRecentHistory []recentDiagnosticsBatch
	recentRing           recentSampleRing

	connectionStats     func() ConnectionStats
	lastConnGeneration  string
	lastConnClosed      uint64
	hasConnBaseline     bool
	knownIdleGeneration string
	reportID            string
	processEpochID      string
	periodicSamples     uint64

	burstInterval    time.Duration
	burstDuration    time.Duration
	burstCooldown    time.Duration
	burstMaxPerHour  int
	draftBudgetBytes int64
	// The fields below are guarded by access.
	burstUntil       time.Time
	burstCooldownAt  time.Time
	burstStarts      []time.Time
	burstTriggers    map[string]uint64
	burstsStarted    uint64
	burstsSuppressed uint64
	burstSamples     uint64
	// recordsDropped counts records discarded because a pending buffer hit its cap after a
	// failed write, because an event was refused/evicted at the 8192 hard cap, or because a
	// failed batch could not be rolled back. It is the report's own statement that the series has
	// a hole; recordLosses keeps the additive stream/time/sequence bounds for those losses.
	recordsDropped uint64
	// recordLosses is guarded by access and always agrees with recordsDropped: every drop goes
	// through recordDroppedEventLocked/recordDroppedRowLocked.
	recordLosses recordLossSummary
	// storageBroken records that a rollback failed, so the timeline may now contain a partial line.
	// It is a one-way state for the lifetime of this recording: a later successful flush cannot
	// make the file trustworthy again, so Close refuses to write the completion marker.
	storageBroken    bool
	burstProfileCut  bool
	burstTickPending bool
	// burstPendingProfileStop defers an already-running profile's stop to the worker: stopping it
	// inside armBurstLocked would block the close-all or reclaim caller on pprof's flush.
	burstPendingProfileStop bool
	// Draft budget and continuation state. draftBudgetSealed is set once by the worker before it
	// starts the asynchronous Close that seals this draft; draftBytesAtSeal is rendered in
	// samplingStats. continuationOf/continuationGapMS are set by Manager on a new recorder before
	// Start. onDraftSealed is set by Manager before Start and called after the seal Close returns.
	draftBudgetSealed atomic.Bool
	draftBytesAtSeal  atomic.Int64
	continuationOf    string
	continuationGapMS int64
	onDraftSealed     func(error)
	archivePath       string
	closeDone         chan struct{}
	closeErr          error
	closeCompletedAt  time.Time
	// Heavy-diagnostic admission state, guarded by access. profileSkips counts CPU profile
	// opportunities that passed the existing cadence/burst/quota gates but were skipped because
	// the pressure band was Critical. profilePayloadSkipped records that an automatic budget
	// seal omitted the six-profile payload for the same reason.
	memoryPressure           func() MemoryPressure
	memoryPressurePush       bool
	profileSkips             map[string]uint64
	profilePayloadSkipped    bool
	profilePayloadSkipReason string
	// Tiered full-resource snapshot state, guarded by access. auxiliaryLatest is the immutable
	// result of the last attempt (success or an explicit failure); cached reuse copies its
	// original capturedAt and freshness, never its timestamp. auxiliaryPending survives a bounded
	// wait timeout so a late provider reply can still be attached with its real capture time.
	auxiliaryPending       *auxiliarySnapshotPending
	auxiliaryRequested     bool
	auxiliaryRequest       auxiliarySnapshotRequest
	auxiliaryClosing       bool
	auxiliaryCloseDone     chan struct{}
	auxiliaryLastAttemptAt time.Time
	auxiliaryPressure      MemoryPressure
	auxiliaryPressureKnown bool
	auxiliaryLatest        *capturedAuxiliarySnapshot
	// flushAccess serialises the file writes of one flushed batch. It is never held together with
	// access, so a slow disk cannot block a producer.
	flushAccess sync.Mutex

	done       chan struct{}
	workerDone chan struct{}
	// workerNotifyWakes / workerTimerWakes count actual select causes that ran process().
	// Coalesced notifications that never wake the worker are deliberately not counted. These
	// are additive diagnostics for cost benchmarks and have no scheduling effect.
	workerNotifyWakes atomic.Uint64
	workerTimerWakes  atomic.Uint64
}

type breakRecord struct {
	at          time.Time
	idleMS      int64
	wallIdleMS  int64
	afterWake   bool
	sinceWakeMS int64
	direction   Direction
	size        int
	by          *Attribution
}

type previousSample struct {
	at                 time.Time
	usage              systemUsage
	gcSeconds          float64
	gcCycles           uint64
	absoluteTime       int64
	continuousTime     int64
	interfaces         map[string]interfaceCounters
	dnsQueries         uint64
	connectionsOpened  uint64
	networkPathUpdates uint64
	traffic            map[trafficKey]trafficBytes
}

type profileEntry struct {
	rate float64
	path string
}

type profileRequest struct {
	writePath string
	rate      float64
}

func NewRecorder(options Options) *Recorder {
	recorderLogger := options.Logger
	if recorderLogger == nil {
		recorderLogger = logger.NOP()
	}
	gateInterval := options.GateInterval
	if gateInterval == 0 {
		gateInterval = defaultGateInterval
	}
	sampleInterval := options.SampleInterval
	if sampleInterval == 0 {
		sampleInterval = defaultSampleInterval
	}
	flushInterval := options.FlushInterval
	if flushInterval == 0 {
		flushInterval = defaultFlushInterval
	}
	fallbackInterval := options.FallbackInterval
	if fallbackInterval == 0 {
		fallbackInterval = defaultFallbackInterval
	}
	burstInterval := options.BurstInterval
	if burstInterval <= 0 {
		burstInterval = defaultBurstInterval
	}
	burstDuration := options.BurstDuration
	if burstDuration <= 0 {
		burstDuration = defaultBurstDuration
	}
	burstCooldown := options.BurstCooldown
	if burstCooldown <= 0 {
		burstCooldown = defaultBurstCooldown
	}
	burstMaxPerHour := options.BurstMaxPerHour
	if burstMaxPerHour <= 0 {
		burstMaxPerHour = defaultBurstMaxPerHour
	}
	draftBudgetBytes := options.DraftBudgetBytes
	if draftBudgetBytes <= 0 {
		draftBudgetBytes = defaultDraftBudgetBytes
	}
	startClassification := options.StartClassification
	if startClassification != StartClassificationColdServiceStart &&
		startClassification != StartClassificationMidSession {
		startClassification = StartClassificationUnspecified
	}
	return &Recorder{
		draftPath:                 filepath.Join(options.BasePath, DraftDirectoryName),
		logger:                    recorderLogger,
		metadata:                  options.Metadata,
		ownerCallback:             options.OwnerCallback,
		logCallback:               options.LogCallback,
		profileCallback:           options.ProfileCallback,
		startClassification:       startClassification,
		gateNano:                  int64(gateInterval),
		sampleNano:                int64(sampleInterval),
		flushInterval:             flushInterval,
		fallbackInterval:          fallbackInterval,
		burstInterval:             burstInterval,
		burstDuration:             burstDuration,
		burstCooldown:             burstCooldown,
		burstMaxPerHour:           burstMaxPerHour,
		draftBudgetBytes:          draftBudgetBytes,
		pendingRecentHistory:      make([]recentDiagnosticsBatch, 0, diagnosticRingPendingLimit),
		baseTime:                  time.Now(),
		notify:                    make(chan struct{}, 1),
		traffic:                   make(map[trafficKey]*TrafficCounter),
		dnsDomains:                make(map[string]uint64),
		connectionStats:           options.ConnectionStats,
		auxiliarySnapshot:         options.AuxiliarySnapshot,
		validateAuxiliarySnapshot: options.ValidateAuxiliarySnapshot,
		memoryPressure:            options.MemoryPressure,
		memoryPressurePush:        options.MemoryPressurePush,
		auxRequests: func() chan chan AuxiliaryMemorySnapshot {
			if options.AuxiliarySnapshot != nil {
				return make(chan chan AuxiliaryMemorySnapshot, 1)
			}
			return nil
		}(),
		burstTriggers:   make(map[string]uint64),
		profileSkips:    make(map[string]uint64),
		metricsSamples:  newMemoryMetrics(),
		reportID:        diagnosticID("report"),
		processEpochID:  processEpoch(),
		diagnosticQueue: make(chan queuedMemoryDiagnostic, 512),
		done:            make(chan struct{}),
		workerDone:      make(chan struct{}),
	}
}

func (r *Recorder) Start() error {
	r.access.Lock()
	defer r.access.Unlock()
	if r.started {
		return nil
	}
	if err := recoverStaleDraft(filepath.Dir(r.draftPath)); err != nil {
		return err
	}
	err := os.MkdirAll(r.draftPath, 0o777)
	if err != nil {
		return E.Cause(err, "create power report draft directory")
	}
	r.chown(r.draftPath)
	if err = r.writeMetadataLocked(); err != nil {
		return E.Cause(err, "power report: write metadata")
	}
	now := time.Now()
	snapshot := r.readMemorySnapshot(now)
	r.resetPreviousLocked(now, snapshot)
	r.lastSampleAt.Store(int64(now.Sub(r.baseTime)))
	r.lastFlushAt = now
	r.started = true
	r.active.Store(true)
	r.auxiliaryLastAttemptAt = now
	r.auxiliaryPressure = MemoryPressureUnknown
	if r.memoryPressure != nil {
		r.auxiliaryPressure = r.memoryPressure()
	}
	r.auxiliaryPressureKnown = true
	// The startup snapshot was previously used only to seed deltas and then discarded. Keep it
	// as its own real-instant event; it is not a synthesized first periodic row.
	r.recordStartDiagnosticLocked(now, snapshot)
	r.requestAuxiliarySnapshotLocked("startup", now, "", "", "", true)
	r.beginWakeWindowLocked(now)
	r.updateDeviceStateLocked(now)
	if r.auxiliarySnapshot != nil {
		// One sampler only when the optional provider is configured. Close never joins the
		// sampler: an already in-flight call is not queued behind, and a fresh close attempt is
		// bounded by auxiliarySnapshotCloseWait so a blocked platform queue.sync cannot prevent
		// final flush/archive.
		go runAuxiliarySnapshotSampler(r.auxRequests, r.done, r.notify, r.auxiliarySnapshot)
	}
	go r.worker()
	// With a provider, startup's coalesced request makes the worker's first timer
	// immediate; notifying as well leaves a second immediately-ready wake queued. Without
	// a provider that zero-delay path does not exist, so the notification is still needed
	// for the report-start flush and sample.
	if r.auxRequests == nil {
		r.notifyWorker()
	}
	return nil
}

func (r *Recorder) Close() error {
	return r.close(false)
}

// close is Close with one internal distinction: a budget seal is automatic diagnostic work, so
// its six-profile bundle is skipped when the existing pressure band is Critical. An explicit
// Close is the operator's request and keeps the full manual bundle.
func (r *Recorder) close(sealAtBudget bool) error {
	r.access.Lock()
	if !r.started {
		r.access.Unlock()
		return nil
	}
	if r.closed {
		// A second Close must not report success while the first one is still writing the final
		// batch/metadata or is sealing a draft for the budget. Wait for its result and return the
		// same outcome instead of racing the archive on disk.
		done := r.closeDone
		r.access.Unlock()
		if done == nil {
			return nil
		}
		<-done
		return r.closeErr
	}
	// Stop stale callbacks before any bounded wait or final I/O. A connection or WireGuard
	// bind created while recording was live keeps this Recorder pointer; without this gate
	// it would continue counting and calling Touch after the user turns Power Report off.
	r.active.Store(false)
	var closeAuxiliaryDone chan struct{}
	if r.auxRequests != nil && r.auxiliaryPending == nil && !r.draftBudgetSealed.Load() {
		// Best effort: give a fast provider the chance to supply a genuinely fresh close reading.
		// The wait below is bounded. An already in-flight call is never queued behind for Close;
		// the cached immutable result with its original capturedAt/freshness remains the fallback.
		closeAuxiliaryDone = make(chan struct{})
		r.auxiliaryCloseDone = closeAuxiliaryDone
		r.auxiliaryClosing = true
		r.requestAuxiliarySnapshotLocked("close", time.Now(), "", "", "", true)
	}
	r.closed = true
	r.closeDone = make(chan struct{})
	// Fence all diagnostic producers before the worker stops. A producer that already holds the
	// read gate completes its send first; nobody can report acceptance after this write gate.
	r.diagnosticAccess.Lock()
	r.diagnosticClosed = true
	r.diagnosticAccess.Unlock()
	r.access.Unlock()
	if closeAuxiliaryDone != nil {
		// requestAuxiliarySnapshotLocked only marks the coalesced request. Close is the
		// caller responsible for waking the existing worker to serve its fresh capture.
		r.notifyWorker()
		timer := time.NewTimer(auxiliarySnapshotCloseWait)
		select {
		case <-closeAuxiliaryDone:
		case <-timer.C:
		}
		timer.Stop()
		r.access.Lock()
		if r.auxiliaryCloseDone == closeAuxiliaryDone {
			r.auxiliaryCloseDone = nil
		}
		r.auxiliaryClosing = false
		r.access.Unlock()
	}
	close(r.done)
	<-r.workerDone
	now := time.Now()
	r.access.Lock()
	var preFlushErr error
	for {
		r.drainQueuedDiagnosticsLocked(true)
		if len(r.diagnosticQueue) == 0 || !r.diagnosticBatchFlushDueLocked() {
			break
		}
		// The event array is hard-capped at eventCapacity. Flush this batch outside access,
		// then return to drain accepted items that were left in the queue by the cap.
		r.access.Unlock()
		err := r.flush(now)
		r.access.Lock()
		if err != nil {
			preFlushErr = err
			r.dropQueuedDiagnosticsLocked()
			break
		}
	}
	if len(r.diagnosticQueue) > 0 {
		// The loop above must consume every accepted item. Keep the completion invariant even if
		// a future change breaks that contract: account the leftovers as loss and refuse to mark
		// a report complete with accepted diagnostics still pending.
		r.dropQueuedDiagnosticsLocked()
		preFlushErr = errors.Join(preFlushErr, E.New("power report: diagnostics queue not empty after final drain"))
	}
	now = time.Now()
	profileFile, profileTimer := r.detachProfileLocked()
	r.consumeBreakLocked()
	r.sampleLocked(now)
	r.captureRecentHistoryLocked(now, "report-close")
	pendingDiagnosticsAtClose := len(r.diagnosticQueue) > 0 || r.samplingStatsDocument().DiagnosticsPending > 0
	r.access.Unlock()
	if profileFile != nil {
		finishProfileStop(profileFile, profileTimer)
	}
	var closeErrors []error
	// The final flush runs outside access for the same reason every other one does: a Close is not
	// allowed to make a producer wait on the disk.
	flushErr := r.flush(now)
	if preFlushErr != nil {
		closeErrors = append(closeErrors, preFlushErr)
	}
	if flushErr != nil {
		closeErrors = append(closeErrors, flushErr)
	}
	var pendingDiagnosticsErr error
	if pendingDiagnosticsAtClose {
		pendingDiagnosticsErr = E.New("power report: accepted diagnostics still pending at close; recording incomplete")
		closeErrors = append(closeErrors, pendingDiagnosticsErr)
	}
	// Render the final document under the lock (it reads the burst counters), write it outside.
	r.access.Lock()
	metadataContent, metadataErr := r.metadataDocumentLocked()
	r.access.Unlock()
	if metadataErr != nil {
		closeErrors = append(closeErrors, E.Cause(metadataErr, "power report: render metadata"))
	} else if err := r.writeMetadataFile(metadataContent); err != nil {
		metadataErr = err
		closeErrors = append(closeErrors, E.Cause(err, "power report: write metadata"))
	}
	// An automatic budget seal is the one place a report used to write the six-profile bundle
	// unconditionally. Recheck the existing pressure band at this actual work point: a Critical
	// band skips the bundle and records why in samplingStats. The metadata is re-rendered so the
	// archive says the profiles were skipped; timeline/events/final flush and the ordinary
	// completion-marker checks are unchanged. Explicit Close keeps the full manual bundle (the
	// operator asked for it); CPU profile starts are still gated at the actual start for both.
	if sealAtBudget {
		r.access.Lock()
		if r.memoryPressure != nil && r.memoryPressure() == MemoryPressureCritical {
			r.profilePayloadSkipped = true
			r.profilePayloadSkipReason = profileSkipReasonMemoryPressureCritical
		}
		profilePayloadSkipped := r.profilePayloadSkipped
		if profilePayloadSkipped && metadataErr == nil {
			rendered, renderErr := r.metadataDocumentLocked()
			r.access.Unlock()
			if renderErr != nil {
				metadataErr = renderErr
				closeErrors = append(closeErrors, E.Cause(renderErr, "power report: render degraded metadata"))
			} else if err := r.writeMetadataFile(rendered); err != nil {
				metadataErr = err
				closeErrors = append(closeErrors, E.Cause(err, "power report: write degraded metadata"))
			}
		} else {
			r.access.Unlock()
		}
		if !profilePayloadSkipped {
			r.writeProfiles()
		}
	} else {
		r.writeProfiles()
	}
	r.writeLog()
	r.access.Lock()
	storageBroken := r.storageBroken
	r.access.Unlock()
	archivedPath := ""
	if flushErr != nil || metadataErr != nil || storageBroken || pendingDiagnosticsErr != nil {
		// Archiving a recording whose tail or document could not be written would publish an
		// incomplete report under a name that says it is complete. No completion marker means the
		// next Start quarantines this draft instead of archiving it. storageBroken covers the case
		// where THIS flush succeeded after an earlier rollback failed: the file may still hold a
		// partial line from that earlier batch.
		closeErrors = append(closeErrors, E.New("power report: recording incomplete; draft kept and not archived"))
	} else if err := r.writeCompletionMarker(); err != nil {
		// The draft is complete but the proof could not be written; Start will quarantine it.
		closeErrors = append(closeErrors, E.Cause(err, "power report: write completion marker"))
	} else if path, err := finalizeDraftPath(r.draftPath); err != nil {
		// The marker is on disk: the next Start archives this complete draft.
		closeErrors = append(closeErrors, err)
	} else {
		archivedPath = path
	}
	result := errors.Join(closeErrors...)
	r.access.Lock()
	r.closeErr = result
	r.closeCompletedAt = time.Now()
	if archivedPath != "" {
		r.archivePath = archivedPath
	}
	close(r.closeDone)
	r.access.Unlock()
	return result
}

func (r *Recorder) writeLog() {
	if r.logCallback == nil {
		return
	}
	content := r.logCallback()
	if len(content) == 0 {
		return
	}
	logPath := filepath.Join(r.draftPath, logFileName)
	err := os.WriteFile(logPath, content, 0o666)
	if err != nil {
		return
	}
	r.chown(logPath)
}

// Touch reports one I/O activity: one read or write call, or one batched receive or send
// syscall on paths that batch packets. size is the size of the first packet of the activity
// and characterizes what ended an idle period; it is not accumulated. Volume totals come from
// the sampled interface counters instead.
// Touch returns whether this Recorder was active for the call. Call sites which also
// maintain traffic counters use that result to skip their atomics once recording stopped;
// connections alive at that moment retain this Recorder pointer until they finish.
func (r *Recorder) Touch(direction Direction, size int, by *Attribution) bool {
	if r == nil || !r.active.Load() {
		return false
	}
	now := time.Now()
	nowNano := int64(now.Sub(r.baseTime))
	if r.wakePending.Load() && r.wakePending.CompareAndSwap(true, false) {
		record := r.newBreakRecord(now, nowNano, direction, size, by)
		record.afterWake = true
		record.sinceWakeMS = (nowNano - r.lastWakeNano.Load()) / int64(time.Millisecond)
		r.pendingBreak.Store(record)
		r.notifyWorker()
		return true
	}
	lastNano := r.lastActivity.Load()
	if nowNano-lastNano < activityRefreshNano {
		return true
	}
	// One goroutine owns this refresh. The old unconditional Swap let every goroutine
	// arriving after a one-second gap allocate and overwrite the break independently.
	if !r.lastActivity.CompareAndSwap(lastNano, nowNano) {
		return true
	}
	previousWall := r.lastActivityWall.Swap(now.UnixNano())
	idleMS := (nowNano - lastNano) / int64(time.Millisecond)
	gateDue := lastNano != 0 && idleMS >= r.gateNano/int64(time.Millisecond)
	sampleDue := nowNano-r.lastSampleAt.Load() >= r.sampleNano
	if !gateDue && !sampleDue {
		// The refresh is all this call needed. Do not construct a breakRecord the caller
		// would immediately discard (continuous but sub-second traffic hit this every 1s).
		return true
	}
	record := &breakRecord{
		at: now, direction: direction, size: size, by: by,
	}
	if lastNano != 0 {
		record.idleMS = idleMS
		record.wallIdleMS = (now.UnixNano() - previousWall) / int64(time.Millisecond)
	}
	if gateDue {
		r.pendingBreak.Store(record)
		r.notifyWorker()
	} else if sampleDue {
		r.notifyWorker()
	}
	return true
}

func (r *Recorder) newBreakRecord(now time.Time, nowNano int64, direction Direction, size int, by *Attribution) *breakRecord {
	previousNano := r.lastActivity.Swap(nowNano)
	previousWall := r.lastActivityWall.Swap(now.UnixNano())
	record := &breakRecord{
		at:        now,
		direction: direction,
		size:      size,
		by:        by,
	}
	if previousNano != 0 {
		record.idleMS = (nowNano - previousNano) / int64(time.Millisecond)
		record.wallIdleMS = (now.UnixNano() - previousWall) / int64(time.Millisecond)
	}
	return record
}

func (r *Recorder) CountDNSQuery(domain string) {
	r.dnsQueries.Add(1)
	if domain == "" {
		return
	}
	r.dnsAccess.Lock()
	count, found := r.dnsDomains[domain]
	if found || len(r.dnsDomains) < maxDNSDomains {
		r.dnsDomains[domain] = count + 1
	}
	r.dnsAccess.Unlock()
}

func (r *Recorder) RecordPauseEvent(event int) {
	switch event {
	case pause.EventDevicePaused:
		r.recordPlatformEvent(eventTypeDevicePause)
	case pause.EventDeviceWake:
		r.recordPlatformEvent(eventTypeDeviceWake)
	case pause.EventNetworkPause:
		r.recordPlatformEvent(eventTypeNetworkPause)
	case pause.EventNetworkWake:
		r.recordPlatformEvent(eventTypeNetworkWake)
	}
}

func (r *Recorder) RecordScreenState(on bool) {
	if on {
		r.recordPlatformEvent(eventTypeScreenOn)
	} else {
		r.recordPlatformEvent(eventTypeScreenOff)
	}
}

func (r *Recorder) RecordLockState(locked bool) {
	if locked {
		r.recordPlatformEvent(eventTypeDeviceLock)
	} else {
		r.recordPlatformEvent(eventTypeDeviceUnlock)
	}
}

func (r *Recorder) CountConnectionOpened() {
	r.connectionsOpened.Add(1)
}

// attachConnectionStatsLocked records the tracker's current view.
//
// The closed total is cumulative for ONE instance. A reload replaces the generation, and a
// difference across generations would be a fabricated number, so the first sample of a new
// generation records no delta and only re-baselines. "No tracker" is recorded as absent, not zero.
func (r *Recorder) attachConnectionStatsLocked(row *timelineRow) {
	if r.connectionStats == nil {
		return
	}
	stats := r.connectionStats()
	if !stats.Available {
		// The tracker is between instances, or was not read at all. Close the baseline: leaving it
		// open would make the next available sample report every closure of the unobserved gap as
		// if it happened in one window.
		r.hasConnBaseline = false
		return
	}
	row.ConnectionGeneration = stats.Generation
	active := stats.Active
	row.TrackedActiveConnections = &active
	if r.hasConnBaseline && r.lastConnGeneration == stats.Generation && stats.Closed >= r.lastConnClosed {
		closed := stats.Closed - r.lastConnClosed
		row.TrackedConnectionsClosed = &closed
	}
	r.lastConnGeneration = stats.Generation
	r.lastConnClosed = stats.Closed
	r.hasConnBaseline = true
}

// The service log prefixes each line with whole monotonic seconds since createdAt, so a
// line at [N] sits at logBaseMonoMS + N*1000 on the monoMS axis of events and timeline rows.
func (r *Recorder) RecordServiceStart(createdAt time.Time, reload bool) {
	now := time.Now()
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	event := r.newEvent(eventTypeService, now)
	event.LogBaseMonoMS = int64(createdAt.Sub(r.baseTime) / time.Millisecond)
	event.Reload = reload
	r.attachCachedAuxiliarySnapshotLocked(&event, now)
	r.appendEventLocked(event)
	r.captureRecentHistoryLocked(now, "service-start")
	r.requestAuxiliarySnapshotLocked("service-start", now, "", "", "", true)
	r.access.Unlock()
	r.notifyWorker()
}

// RecordCloseAllRequested is the first synchronous half of the explicit close-all action: the
// control plane accepted the request and is about to walk the managers.
//
// The event is appended under the recorder lock and the write itself happens on the worker, so a
// close-all traversal never waits for disk. A nil connectionsBefore means the caller could not read
// a count, which is different from zero.
func (r *Recorder) RecordCloseAllRequested(operationID string, connectionsBefore *int) {
	r.recordCloseAllEvent(eventTypeCloseAllRequested, operationID, connectionsBefore, nil, 0, nil)
}

// RecordCloseAllTraversal is the second synchronous half: both manager walks returned. The
// duration is the traversal time, not the asynchronous reclaim.
func (r *Recorder) RecordCloseAllTraversal(operationID string, connectionsAfter *int, duration time.Duration, reclaimAccepted *bool) {
	r.recordCloseAllEvent(eventTypeCloseAllTraversal, operationID, nil, connectionsAfter, duration, reclaimAccepted)
}

func (r *Recorder) recordCloseAllEvent(eventType string, operationID string, connectionsBefore, connectionsAfter *int, duration time.Duration, reclaimAccepted *bool) {
	now := time.Now()
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	event := r.newEvent(eventType, now)
	event.OperationID = operationID
	event.ConnectionsBefore = connectionsBefore
	event.ConnectionsAfter = connectionsAfter
	event.DurationMS = duration.Milliseconds()
	event.ReclaimAccepted = reclaimAccepted
	r.attachCachedAuxiliarySnapshotLocked(&event, now)
	r.appendEventLocked(event)
	if eventType == eventTypeCloseAllTraversal {
		// The old traversal event stays exactly the same; this real reading sits beside it so a
		// consumer no longer has to mistake the next periodic row for the action-end snapshot.
		r.appendObservationLocked(time.Now(), "after-close-all-traversal", "powerreport.recorder.RecordCloseAllTraversal", "", "", operationID, 0, true)
	}
	r.captureRecentHistoryLocked(now, eventType)
	r.requestAuxiliarySnapshotLocked(eventType, now, "", operationID, "", true)
	r.armBurstLocked("close-all", now)
	r.access.Unlock()
	r.notifyWorker()
}

// RecordReclaim forwards one completed action from the memory reclaim executor. It is the
// executor's measurement, not a second one: the kind, stage and bytes are copied verbatim.
// operationID is non-empty only when a control-plane operation asked for the pass; a merged
// request set carries the last click's identity, so it is "one of the operations that asked".
func (r *Recorder) RecordReclaim(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string) {
	r.RecordReclaimWithIdentity(kind, stage, at, beforeBytes, afterBytes, gainBytes, lowYield, cooldownUntil, operationID, "", "")
}

// RecordReclaimWithIdentity is the additive form used by the memory-director flow retirement.
// actionID/source are optional; when empty the event is byte-for-byte the old reclaim shape.
func (r *Recorder) RecordReclaimWithIdentity(kind string, stage string, at time.Time, beforeBytes uint64, afterBytes uint64, gainBytes uint64, lowYield bool, cooldownUntil time.Time, operationID string, actionID string, source string) {
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	event := r.newEvent(eventTypeReclaim, at)
	event.Kind = kind
	event.Stage = stage
	event.OperationID = operationID
	event.ActionID = actionID
	event.Source = source
	event.BeforeBytes = beforeBytes
	event.AfterBytes = afterBytes
	event.GainBytes = gainBytes
	event.LowYield = lowYield
	if !cooldownUntil.IsZero() {
		event.CooldownUntil = cooldownUntil.UTC().Format(time.RFC3339)
	}
	r.attachCachedAuxiliarySnapshotLocked(&event, time.Now())
	r.appendEventLocked(event)
	r.requestAuxiliarySnapshotLocked("reclaim:"+kind, at, actionID, operationID, "", true)
	// Capture a fresh reading adjacent to the executor's credited before/after record. This is
	// an observation, never a new reclaim decision, GC call or sampling-timer change. Critical
	// completions request an early worker flush; normal ones follow the existing burst cadence.
	observationGeneration := ""
	if r.connectionStats != nil {
		if stats := r.connectionStats(); stats.Available {
			observationGeneration = stats.Generation
		}
	}
	r.appendObservationLocked(time.Now(), "after-reclaim", "powerreport.recorder.RecordReclaimWithIdentity", observationGeneration, actionID, operationID, 0, kind == "crisis" || kind == "post-close" || actionID != "")
	r.captureRecentHistoryLocked(time.Now(), "reclaim")
	r.armBurstLocked("reclaim", time.Now())
	r.access.Unlock()
	r.notifyWorker()
}

func (r *Recorder) RecordDeviceSleep() {
	now := time.Now()
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	r.wakePending.Store(false)
	profileFile, profileTimer := r.detachProfileLocked()
	event := r.newEvent(eventTypeSleep, now)
	if r.awake {
		event.Window = r.endWakeWindowLocked(now)
	}
	r.appendEventLocked(event)
	r.captureRecentHistoryLocked(now, "device-sleep")
	r.access.Unlock()
	if profileFile != nil {
		finishProfileStop(profileFile, profileTimer)
	}
	r.notifyWorker()
}

func (r *Recorder) RecordDeviceWake() {
	now := time.Now()
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	r.appendEventLocked(r.newEvent(eventTypeWake, now))
	r.captureRecentHistoryLocked(now, "device-wake")
	var request *profileRequest
	if !r.awake {
		r.beginWakeWindowLocked(now)
		r.lastWakeNano.Store(int64(now.Sub(r.baseTime)))
		r.wakePending.Store(true)
		request = r.requestProfileLocked(now, r.windowRate)
		r.windowRate = 0
	}
	r.access.Unlock()
	if request != nil {
		r.startProfile(request)
	}
	r.notifyWorker()
}

func (r *Recorder) beginWakeWindowLocked(now time.Time) {
	r.awake = true
	r.wakeAt = now
	r.wakeUsage = readSystemUsage()
	r.wakeDNSQueries = r.dnsQueries.Load()
	r.wakeConnections = r.connectionsOpened.Load()
}

func (r *Recorder) endWakeWindowLocked(now time.Time) *wakeWindow {
	r.awake = false
	usage := readSystemUsage()
	window := &wakeWindow{
		AwakeMS:           int64(now.Sub(r.wakeAt) / time.Millisecond),
		DNSQueries:        r.dnsQueries.Load() - r.wakeDNSQueries,
		ConnectionsOpened: r.connectionsOpened.Load() - r.wakeConnections,
	}
	if usage.valid && r.wakeUsage.valid {
		window.CPUUserMS = (usage.userTime - r.wakeUsage.userTime) / int64(time.Millisecond)
		window.CPUSystemMS = (usage.systemTime - r.wakeUsage.systemTime) / int64(time.Millisecond)
		window.EnergyNanojoules = usage.energyNanojoules - r.wakeUsage.energyNanojoules
		window.PackageIdleWakeups = usage.packageIdleWakeups - r.wakeUsage.packageIdleWakeups
		window.InterruptWakeups = usage.interruptWakeups - r.wakeUsage.interruptWakeups
	}
	r.windowRate = profileRate(window.EnergyNanojoules, window.CPUUserMS+window.CPUSystemMS, now.Sub(r.wakeAt))
	return window
}

func (r *Recorder) recordPlatformEvent(eventType string) {
	now := time.Now()
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	r.appendEventLocked(r.newEvent(eventType, now))
	r.access.Unlock()
	r.notifyWorker()
}

func (r *Recorder) UpdateNetworkType(networkType string) {
	now := time.Now()
	r.access.Lock()
	if r.closed || r.networkType == networkType {
		r.access.Unlock()
		return
	}
	r.networkType = networkType
	event := r.newEvent(eventTypeNetwork, now)
	event.NetworkType = networkType
	r.appendEventLocked(event)
	r.access.Unlock()
	r.notifyWorker()
}

func (r *Recorder) UpdateNetworkPath(description string) {
	r.networkPathUpdates.Add(1)
	now := time.Now()
	r.access.Lock()
	if r.closed || r.networkPath == description {
		r.access.Unlock()
		return
	}
	r.networkPath = description
	event := r.newEvent(eventTypePath, now)
	event.NetworkPath = description
	r.appendEventLocked(event)
	r.access.Unlock()
	r.notifyWorker()
}

func (r *Recorder) newEvent(eventType string, now time.Time) eventRecord {
	return eventRecord{
		Type:    eventType,
		At:      now.UTC().Format(time.RFC3339),
		MonoMS:  int64(now.Sub(r.baseTime) / time.Millisecond),
		EventID: r.eventSeq.Add(1),
	}
}

func (r *Recorder) notifyWorker() {
	select {
	case r.notify <- struct{}{}:
	default:
	}
}

func (r *Recorder) worker() {
	defer close(r.workerDone)
	timer := time.NewTimer(r.workerWakeDelay())
	defer timer.Stop()
	for {
		select {
		case <-r.done:
			return
		case <-r.notify:
			r.workerNotifyWakes.Add(1)
		case <-timer.C:
			r.workerTimerWakes.Add(1)
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		r.process()
		timer.Reset(r.workerWakeDelay())
	}
}

func (r *Recorder) process() {
	if r.draftBudgetSealed.Load() {
		// The seal goroutine is closing this report. Do not add another sample or flush while it
		// runs: the worker will be released by done and the existing Close path finishes the seal.
		return
	}
	r.drainQueuedDiagnostics()
	candidateNow := time.Now()
	auxiliary := r.captureAuxiliaryIfDue(candidateNow)
	now := time.Now()
	r.access.Lock()
	if !r.started || r.closed {
		r.access.Unlock()
		return
	}
	r.consumeBreakLocked()
	var request *profileRequest
	nowNano := int64(now.Sub(r.baseTime))
	burstActive := r.inBurstLocked(now)
	interval := r.sampleNano
	if burstActive {
		interval = int64(r.burstInterval)
	}
	if nowNano-r.lastSampleAt.Load() >= interval {
		r.lastSampleAt.Store(nowNano)
		request = r.sampleLockedWithAuxiliary(now, auxiliary)
		if burstActive {
			r.burstSamples++
			r.scheduleBurstTickLocked()
		}
	} else if burstActive {
		// The window is open but this sample is not due yet: wake again at the burst cadence.
		r.scheduleBurstTickLocked()
	}
	if !r.burstUntil.IsZero() && !now.Before(r.burstUntil) {
		r.endBurstLocked(now)
	}
	urgentFlush := r.quickFlushRequested.Swap(false)
	flushDue := urgentFlush || now.Sub(r.lastFlushAt) >= r.flushInterval || len(r.rows) >= rowCapacity || r.diagnosticBatchFlushDueLocked()
	stopProfile := r.burstPendingProfileStop
	if stopProfile {
		r.burstPendingProfileStop = false
	}
	r.access.Unlock()
	if stopProfile {
		r.stopProfileForBurst()
	}
	if request != nil {
		r.startProfile(request)
	}
	if flushDue {
		if err := r.flush(now); err != nil {
			r.logger.Error(err)
		} else {
			if len(r.diagnosticQueue) > 0 {
				// Accepted items remained queued only because the event array reached its hard
				// cap. The batch is now detached; wake the same worker for the next batch,
				// without any new timer or goroutine.
				r.notifyWorker()
			}
			// The only place this draft grew is a completed flush. Checking here keeps the
			// directory walk off the producer path while still bounding one draft before the
			// next segment starts.
			r.checkDraftBudget()
		}
	}
}

// draftDiskBytes is the on-disk size of the regular files of the current draft. It is consulted
// only after a successful flush, never per event, so its directory walk stays off the producer
// path. A missing/unreadable directory contributes zero (the following flush reports the error).
func (r *Recorder) draftDiskBytes() int64 {
	entries, err := os.ReadDir(r.draftPath)
	if err != nil {
		return 0
	}
	var total int64
	for _, entry := range entries {
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}
		total += info.Size()
	}
	return total
}

// checkDraftBudget seals this draft at the configured threshold by running the normal Close path
// in a goroutine (the worker must keep running long enough for Close to join it). That archive is
// complete only if the ordinary Close checks pass; otherwise the draft is left for the usual
// quarantine recovery, so a failed seal never fabricates report.complete. Manager sets
// onDraftSealed to start the next report segment with a new reportId and continuationOf.
func (r *Recorder) checkDraftBudget() {
	if r.draftBudgetSealed.Load() {
		return
	}
	bytes := r.draftDiskBytes()
	if bytes < r.draftBudgetBytes {
		return
	}
	if !r.draftBudgetSealed.CompareAndSwap(false, true) {
		return
	}
	r.draftBytesAtSeal.Store(bytes)
	go func() {
		err := r.close(true)
		if r.onDraftSealed != nil {
			r.onDraftSealed(err)
		}
	}()
}

// drainQueuedDiagnostics runs on the existing worker before it takes access for sampling. It
// never creates a goroutine or timer and adds no wake-ups of its own.
func (r *Recorder) drainQueuedDiagnostics() {
	r.access.Lock()
	if r.started && !r.closed {
		r.drainQueuedDiagnosticsLocked(false)
	}
	r.access.Unlock()
}

// stopProfileForBurst stops a profile that was already running when the burst opened. It records
// the truncation on the worker, never on the triggering caller.
func (r *Recorder) stopProfileForBurst() {
	r.access.Lock()
	file, timer := r.detachProfileLocked()
	if file == nil {
		r.access.Unlock()
		return
	}
	r.burstProfileCut = true
	r.access.Unlock()
	finishProfileStop(file, timer)
}

func (r *Recorder) consumeBreakLocked() {
	record := r.pendingBreak.Swap(nil)
	if record == nil {
		return
	}
	event := r.newEvent(eventTypeBreak, record.at)
	event.IdleMS = record.idleMS
	event.WallIdleMS = record.wallIdleMS
	event.AfterWake = record.afterWake
	event.SinceWakeMS = record.sinceWakeMS
	event.Direction = record.direction.String()
	event.Size = record.size
	event.NetworkType = r.networkType
	event.By = record.by
	r.appendEventLocked(event)
}

func (r *Recorder) resetPreviousLocked(now time.Time, snapshot *memorySnapshotV2) {
	r.previous = previousSample{
		at:                 now,
		usage:              readSystemUsage(),
		gcSeconds:          snapshot.gcSeconds,
		gcCycles:           snapshot.gcCycles,
		interfaces:         readInterfaceCounters(),
		dnsQueries:         r.dnsQueries.Load(),
		connectionsOpened:  r.connectionsOpened.Load(),
		networkPathUpdates: r.networkPathUpdates.Load(),
		traffic:            r.snapshotTrafficLocked(),
	}
	r.previous.absoluteTime, r.previous.continuousTime = readClocks()
}

func (r *Recorder) sampleLocked(now time.Time) *profileRequest {
	return r.sampleLockedWithAuxiliary(now, nil)
}

func (r *Recorder) sampleLockedWithAuxiliary(now time.Time, auxiliary *capturedAuxiliarySnapshot) *profileRequest {
	previous := r.previous
	snapshot := r.readMemorySnapshot(now)
	usedAuxiliary := auxiliary
	if usedAuxiliary == nil && r.auxiliaryLatest != nil {
		cached := *r.auxiliaryLatest
		cached.reused = true
		usedAuxiliary = &cached
	}
	mode := "regular"
	expectedInterval := r.sampleNano
	if r.closed {
		mode = "close"
		expectedInterval = 0
	} else if r.inBurstLocked(now) {
		mode = "burst"
		expectedInterval = int64(r.burstInterval)
	}
	window := now.Sub(previous.at)
	diagnostic := &sampleDiagnosticRecord{
		Version:            MemoryDiagnosticsVersion,
		ReportID:           r.reportID,
		ProcessEpoch:       r.processEpochID,
		SampleSeq:          snapshot.SampleSeq,
		Mode:               mode,
		WindowStartMonoMS:  int64(previous.at.Sub(r.baseTime) / time.Millisecond),
		WindowEndMonoMS:    int64(now.Sub(r.baseTime) / time.Millisecond),
		WindowSpanMS:       window.Milliseconds(),
		ExpectedIntervalMS: expectedInterval / int64(time.Millisecond),
		FirstPeriodic:      r.periodicSamples == 0,
	}
	if expectedInterval > 0 && window > time.Duration(expectedInterval) {
		diagnostic.GapMS = (window - time.Duration(expectedInterval)).Milliseconds()
	}
	r.periodicSamples++
	r.resetPreviousLocked(now, snapshot)
	current := &r.previous
	row := timelineRow{
		From:               previous.at.UTC().Format(time.RFC3339),
		To:                 now.UTC().Format(time.RFC3339),
		MonoMS:             int64(now.Sub(r.baseTime) / time.Millisecond),
		AwakeMS:            int64(now.Sub(previous.at) / time.Millisecond),
		CPUGCMS:            int64((current.gcSeconds - previous.gcSeconds) * 1000),
		Goroutines:         snapshot.goroutines,
		GCCycles:           current.gcCycles - previous.gcCycles,
		GoMemoryBytes:      snapshot.legacyGoTotal(),
		GoHeapLiveBytes:    snapshot.legacyGoLive(),
		DNSQueries:         current.dnsQueries - previous.dnsQueries,
		DNSDomains:         r.collectDNSDomains(),
		ConnectionsOpened:  current.connectionsOpened - previous.connectionsOpened,
		Traffic:            trafficDeltas(current.traffic, previous.traffic),
		NetworkType:        r.networkType,
		NetworkPathUpdates: current.networkPathUpdates - previous.networkPathUpdates,
		MemoryV2:           snapshot,
		MemoryDiagnostics:  diagnostic,
		ResourceSnapshot:   r.resourceSnapshotRecord(snapshot.SampleSeq, now, usedAuxiliary),
	}
	row.MemoryBytes = snapshot.legacyFootprint()
	r.attachConnectionStatsLocked(&row)
	if row.TrackedActiveConnections != nil && *row.TrackedActiveConnections == 0 &&
		row.ConnectionGeneration != "" && r.knownIdleGeneration != row.ConnectionGeneration {
		r.knownIdleGeneration = row.ConnectionGeneration
		r.appendObservationLocked(now, "first-known-idle", "powerreport.recorder.firstKnownIdle",
			row.ConnectionGeneration, "", "", snapshot.SampleSeq, true)
	}
	usageValid := current.usage.valid && previous.usage.valid
	if usageValid {
		row.CPUUserMS = (current.usage.userTime - previous.usage.userTime) / int64(time.Millisecond)
		row.CPUSystemMS = (current.usage.systemTime - previous.usage.systemTime) / int64(time.Millisecond)
		row.CPUPerformanceMS = (current.usage.performanceUserTime - previous.usage.performanceUserTime +
			current.usage.performanceSystemTime - previous.usage.performanceSystemTime) / int64(time.Millisecond)
		row.PackageIdleWakeups = current.usage.packageIdleWakeups - previous.usage.packageIdleWakeups
		row.InterruptWakeups = current.usage.interruptWakeups - previous.usage.interruptWakeups
		row.EnergyNanojoules = current.usage.energyNanojoules - previous.usage.energyNanojoules
		row.PerformanceEnergyNanojoules = current.usage.performanceEnergyNanojoules - previous.usage.performanceEnergyNanojoules
		row.DiskBytesWritten = current.usage.diskBytesWritten - previous.usage.diskBytesWritten
		qos := qosBreakdown{
			DefaultMS:         (current.usage.qosDefaultTime - previous.usage.qosDefaultTime) / int64(time.Millisecond),
			MaintenanceMS:     (current.usage.qosMaintenanceTime - previous.usage.qosMaintenanceTime) / int64(time.Millisecond),
			BackgroundMS:      (current.usage.qosBackgroundTime - previous.usage.qosBackgroundTime) / int64(time.Millisecond),
			UtilityMS:         (current.usage.qosUtilityTime - previous.usage.qosUtilityTime) / int64(time.Millisecond),
			LegacyMS:          (current.usage.qosLegacyTime - previous.usage.qosLegacyTime) / int64(time.Millisecond),
			UserInitiatedMS:   (current.usage.qosUserInitiatedTime - previous.usage.qosUserInitiatedTime) / int64(time.Millisecond),
			UserInteractiveMS: (current.usage.qosUserInteractiveTime - previous.usage.qosUserInteractiveTime) / int64(time.Millisecond),
		}
		if qos != (qosBreakdown{}) {
			row.QoSMS = &qos
		}
	}
	if current.absoluteTime != 0 && previous.absoluteTime != 0 && current.absoluteTime >= previous.absoluteTime {
		sleptNano := (current.continuousTime - previous.continuousTime) - (current.absoluteTime - previous.absoluteTime)
		wallNano := now.UnixNano() - previous.at.UnixNano()
		if sleptNano > wallNano {
			sleptNano = wallNano
		}
		if sleptNano > 0 {
			row.SleptMS = sleptNano / int64(time.Millisecond)
		}
	}
	if len(current.interfaces) > 0 && len(previous.interfaces) > 0 {
		interfacePackets := make(map[string]uint64)
		interfaceBytes := make(map[string]uint64)
		for name, counters := range current.interfaces {
			previousCounters, found := previous.interfaces[name]
			if !found {
				continue
			}
			packets := counters.inPackets - previousCounters.inPackets + counters.outPackets - previousCounters.outPackets
			if packets > 0 {
				interfacePackets[name] = packets
			}
			bytesDelta := counters.inBytes - previousCounters.inBytes + counters.outBytes - previousCounters.outBytes
			if bytesDelta > 0 {
				interfaceBytes[name] = bytesDelta
			}
		}
		if len(interfacePackets) > 0 {
			row.InterfacePackets = interfacePackets
		}
		if len(interfaceBytes) > 0 {
			row.InterfaceBytes = interfaceBytes
		}
	}
	r.updateDeviceStateLocked(now)
	r.recordRecentBasicSampleLocked(now, snapshot, &row, usageValid)
	r.rows = append(r.rows, row)
	return r.requestProfileLocked(now, profileRate(row.EnergyNanojoules, row.CPUUserMS+row.CPUSystemMS, now.Sub(previous.at)))
}

func (r *Recorder) collectDNSDomains() map[string]uint64 {
	r.dnsAccess.Lock()
	defer r.dnsAccess.Unlock()
	if len(r.dnsDomains) == 0 {
		return nil
	}
	type domainCount struct {
		domain string
		count  uint64
	}
	counts := make([]domainCount, 0, len(r.dnsDomains))
	for domain, count := range r.dnsDomains {
		counts = append(counts, domainCount{domain, count})
	}
	clear(r.dnsDomains)
	slices.SortFunc(counts, func(a domainCount, b domainCount) int {
		return cmp.Compare(b.count, a.count)
	})
	if len(counts) > maxRowDNSDomains {
		counts = counts[:maxRowDNSDomains]
	}
	result := make(map[string]uint64, len(counts))
	for _, entry := range counts {
		result[entry.domain] = entry.count
	}
	return result
}

func trafficDeltas(current map[trafficKey]trafficBytes, previous map[trafficKey]trafficBytes) trafficBreakdown {
	var result trafficBreakdown
	for key, currentBytes := range current {
		previousBytes := previous[key]
		delta := trafficDelta{
			In:    currentBytes.inBytes - previousBytes.inBytes,
			Out:   currentBytes.outBytes - previousBytes.outBytes,
			Dials: currentBytes.dials - previousBytes.dials,
		}
		if delta == (trafficDelta{}) {
			continue
		}
		if result == nil {
			result = make(trafficBreakdown)
		}
		byTag := result[key.kind]
		if byTag == nil {
			byTag = make(map[string]*trafficDelta)
			result[key.kind] = byTag
		}
		byTag[key.tag] = &delta
	}
	return result
}

func (r *Recorder) updateDeviceStateLocked(now time.Time) {
	state, loaded := readDeviceState()
	if !loaded {
		return
	}
	if r.deviceStateValid && r.lastDeviceState == state {
		return
	}
	r.lastDeviceState = state
	r.deviceStateValid = true
	event := r.newEvent(eventTypeDevice, now)
	event.Device = &state
	r.appendEventLocked(event)
}

func profileRate(energyNanojoules uint64, cpuMS int64, duration time.Duration) float64 {
	if duration <= 0 {
		return 0
	}
	work := float64(energyNanojoules)
	if work == 0 {
		work = float64(cpuMS)
	}
	return work / duration.Seconds()
}

func (r *Recorder) requestProfileLocked(now time.Time, rate float64) *profileRequest {
	eligible, skipReason := r.profileEligibleLocked(now, rate)
	if !eligible {
		if skipReason != "" {
			r.recordProfileSkipLocked(skipReason)
		}
		return nil
	}
	return &profileRequest{
		writePath: filepath.Join(r.draftPath, "cpu-"+now.UTC().Format("150405")+".pb"),
		rate:      rate,
	}
}

// profileEligibleLocked is the single profile gate: closed, an active profile, an open burst, a
// zero rate, the bounded candidate list, the cadence and finally the existing pressure band. It
// does not reserve anything; the request is only a candidate and startProfile re-runs this gate
// immediately before the actual pprof.StartCPUProfile. A Critical pressure answer returns a
// non-empty skip reason, and skipping consumes neither the interval nor a profile slot so the
// next normal-pressure opportunity can run.
func (r *Recorder) profileEligibleLocked(now time.Time, rate float64) (bool, string) {
	if r.closed || r.profileFile != nil {
		return false, ""
	}
	// A profile started during a burst would measure the burst's own sampling, and it costs far
	// more than the sample it would accompany. Bursts are for the memory step, not for profiling.
	if r.inBurstLocked(now) {
		return false, ""
	}
	if rate == 0 {
		return false, ""
	}
	if len(r.profiles) >= maxProfiles {
		lowestIndex := 0
		for index := 1; index < len(r.profiles); index++ {
			if r.profiles[index].rate < r.profiles[lowestIndex].rate {
				lowestIndex = index
			}
		}
		if rate <= r.profiles[lowestIndex].rate {
			return false, ""
		}
	}
	if !r.lastProfileAt.IsZero() && now.Sub(r.lastProfileAt) < profileMinInterval {
		return false, ""
	}
	if r.memoryPressure != nil && r.memoryPressure() == MemoryPressureCritical {
		return false, profileSkipReasonMemoryPressureCritical
	}
	return true, ""
}

func (r *Recorder) lowestProfileIndexLocked() int {
	if len(r.profiles) < maxProfiles {
		return -1
	}
	lowestIndex := 0
	for index := 1; index < len(r.profiles); index++ {
		if r.profiles[index].rate < r.profiles[lowestIndex].rate {
			lowestIndex = index
		}
	}
	return lowestIndex
}

func (r *Recorder) recordProfileSkipLocked(reason string) {
	if reason == "" {
		return
	}
	if r.profileSkips == nil {
		r.profileSkips = make(map[string]uint64)
	}
	r.profileSkips[reason]++
}

func (r *Recorder) startProfile(request *profileRequest) {
	if request == nil {
		return
	}
	now := time.Now()
	r.access.Lock()
	eligible, skipReason := r.profileEligibleLocked(now, request.rate)
	if !eligible {
		if skipReason != "" {
			r.recordProfileSkipLocked(skipReason)
		}
		r.access.Unlock()
		return
	}
	r.access.Unlock()

	file, err := os.OpenFile(request.writePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return
	}
	r.chown(request.writePath)
	now = time.Now()
	r.access.Lock()
	// The request was built before this lock was taken; a burst, another profile or a pressure
	// change can have happened in between. Re-run the whole gate at the actual start point. A
	// profile that starts inside a burst would measure the burst's own sampling, which is exactly
	// what the burst is for, so it must be refused here and not only where it was requested.
	eligible, skipReason = r.profileEligibleLocked(now, request.rate)
	if !eligible {
		if skipReason != "" {
			r.recordProfileSkipLocked(skipReason)
		}
		r.access.Unlock()
		file.Close()
		os.Remove(request.writePath)
		return
	}
	lowestIndex := r.lowestProfileIndexLocked()
	err = pprof.StartCPUProfile(file)
	if err != nil {
		r.access.Unlock()
		file.Close()
		os.Remove(request.writePath)
		return
	}
	oldPath := ""
	if lowestIndex >= 0 {
		oldPath = r.profiles[lowestIndex].path
		r.profiles = slices.Delete(r.profiles, lowestIndex, lowestIndex+1)
	}
	r.profiles = append(r.profiles, profileEntry{rate: request.rate, path: request.writePath})
	r.lastProfileAt = now
	r.profileFile = file
	r.profileTimer = time.AfterFunc(profileMaxDuration, r.stopProfile)
	r.access.Unlock()
	if oldPath != "" {
		os.Remove(oldPath)
	}
}

func (r *Recorder) stopProfile() {
	r.access.Lock()
	file, timer := r.detachProfileLocked()
	r.access.Unlock()
	if file == nil {
		return
	}
	finishProfileStop(file, timer)
}

func (r *Recorder) stopProfileLocked() {
	file, timer := r.detachProfileLocked()
	if file == nil {
		return
	}
	finishProfileStop(file, timer)
}

// detachProfileLocked removes the running profile from the recorder so the slow part (pprof's
// flush and the file close) can run without the producer lock.
func (r *Recorder) detachProfileLocked() (*os.File, *time.Timer) {
	if r.profileFile == nil {
		return nil, nil
	}
	file := r.profileFile
	timer := r.profileTimer
	r.profileFile = nil
	r.profileTimer = nil
	return file, timer
}

// finishProfileStop stops the CPU profile and closes its file. It never runs under access: pprof's
// stop flushes the samples, and a close-all or reclaim producer must not wait on that.
func finishProfileStop(file *os.File, timer *time.Timer) {
	if timer != nil {
		timer.Stop()
	}
	pprof.StopCPUProfile()
	file.Close()
}

func (r *Recorder) chown(path string) {
	if r.ownerCallback != nil {
		r.ownerCallback(path)
	}
}

// takeFlushBatchLocked detaches the pending records so the write can happen without the lock every
// producer needs. Both slices are handed over; the recorder starts empty ones.
func (r *Recorder) takeFlushBatchLocked(now time.Time) ([]timelineRow, []eventRecord) {
	rows := r.rows
	events := r.events
	r.rows = nil
	r.events = nil
	r.lastFlushAt = now
	return rows, events
}

// recordDroppedEventLocked accounts one discarded event and extends the inclusive bounds of the
// event ids and monotonic times actually lost. Caller holds access.
func (r *Recorder) recordDroppedEventLocked(event eventRecord) {
	dropped := &r.recordLosses
	if dropped.Events == 0 {
		dropped.EventIDMin, dropped.EventIDMax = event.EventID, event.EventID
		dropped.EventMonoMSMin, dropped.EventMonoMSMax = event.MonoMS, event.MonoMS
	} else {
		if event.EventID < dropped.EventIDMin {
			dropped.EventIDMin = event.EventID
		}
		if event.EventID > dropped.EventIDMax {
			dropped.EventIDMax = event.EventID
		}
		if event.MonoMS < dropped.EventMonoMSMin {
			dropped.EventMonoMSMin = event.MonoMS
		}
		if event.MonoMS > dropped.EventMonoMSMax {
			dropped.EventMonoMSMax = event.MonoMS
		}
	}
	dropped.Events++
	r.recordsDropped++
	// Additive class breakdown: eventId/time bounds alone cannot say whether the discarded
	// records were critical diagnostics or ordinary noise, especially when critical events
	// survived inside the same eventId range.
	if event.Type != "" {
		if dropped.EventTypes == nil {
			dropped.EventTypes = make(map[string]uint64, 4)
		}
		dropped.EventTypes[event.Type]++
	}
	diagnostic := event.Diagnostic
	if diagnostic == nil {
		return
	}
	detail := dropped.Diagnostic
	if detail == nil {
		detail = &recordLossDiagnostic{}
		dropped.Diagnostic = detail
	}
	detail.Events++
	if detail.Events == 1 {
		detail.ObservedAtMin, detail.ObservedAtMax = diagnostic.ObservedAt, diagnostic.ObservedAt
		detail.ObservedMonoMSMin, detail.ObservedMonoMSMax = diagnostic.ObservedMonoMS, diagnostic.ObservedMonoMS
	} else {
		if diagnostic.ObservedMonoMS < detail.ObservedMonoMSMin {
			detail.ObservedMonoMSMin = diagnostic.ObservedMonoMS
			detail.ObservedAtMin = diagnostic.ObservedAt
		}
		if diagnostic.ObservedMonoMS > detail.ObservedMonoMSMax {
			detail.ObservedMonoMSMax = diagnostic.ObservedMonoMS
			detail.ObservedAtMax = diagnostic.ObservedAt
		}
	}
	if diagnostic.ObservationSeq != 0 {
		if detail.ObservationSeqKnown == 0 {
			detail.ObservationSeqMin, detail.ObservationSeqMax = diagnostic.ObservationSeq, diagnostic.ObservationSeq
		} else {
			if diagnostic.ObservationSeq < detail.ObservationSeqMin {
				detail.ObservationSeqMin = diagnostic.ObservationSeq
			}
			if diagnostic.ObservationSeq > detail.ObservationSeqMax {
				detail.ObservationSeqMax = diagnostic.ObservationSeq
			}
		}
		detail.ObservationSeqKnown++
	}
	if detail.Classes == nil {
		detail.Classes = make(map[string]uint64, diagnosticLossClassCount)
	}
	detail.Classes[diagnosticLossClassNames[diagnosticLossClassForEventRecord(event)]]++
}

// recordDroppedRowLocked accounts one discarded timeline row and extends the inclusive bounds of
// the row times and sample sequences actually lost. Caller holds access.
func (r *Recorder) recordDroppedRowLocked(row timelineRow) {
	dropped := &r.recordLosses
	var sampleSeq uint64
	if row.MemoryDiagnostics != nil {
		sampleSeq = row.MemoryDiagnostics.SampleSeq
	}
	if dropped.TimelineRows == 0 {
		dropped.TimelineMonoMSMin, dropped.TimelineMonoMSMax = row.MonoMS, row.MonoMS
		dropped.TimelineSampleSeqMin, dropped.TimelineSampleSeqMax = sampleSeq, sampleSeq
	} else {
		if row.MonoMS < dropped.TimelineMonoMSMin {
			dropped.TimelineMonoMSMin = row.MonoMS
		}
		if row.MonoMS > dropped.TimelineMonoMSMax {
			dropped.TimelineMonoMSMax = row.MonoMS
		}
		if sampleSeq < dropped.TimelineSampleSeqMin {
			dropped.TimelineSampleSeqMin = sampleSeq
		}
		if sampleSeq > dropped.TimelineSampleSeqMax {
			dropped.TimelineSampleSeqMax = sampleSeq
		}
	}
	dropped.TimelineRows++
	r.recordsDropped++
}

// fitEventRecords applies appendEventLocked's capacity policy to a chronological stream:
// admitted is the older prefix already in the buffer, arriving is replayed in order. At the hard
// cap a critical arriving record displaces the OLDEST ordinary record, an ordinary arrival is
// refused, and a critical arrival is refused only when every slot already holds a critical
// record. Retained records keep their original relative order and never exceed capacity.
//
// It is used for reinserting a rolled-back batch ahead of records accumulated during that write.
// Running the same policy over the combined stream is what appendEventLocked would have done if
// the batch had never left the buffer; keeping only a prefix of the combined slice instead would
// discard old critical evidence before newer ordinary noise.
func fitEventRecords(admitted, arriving []eventRecord, capacity int) (retained, dropped []eventRecord) {
	if capacity <= 0 {
		dropped = make([]eventRecord, 0, len(admitted)+len(arriving))
		dropped = append(dropped, admitted...)
		dropped = append(dropped, arriving...)
		return nil, dropped
	}
	if len(admitted) > capacity {
		// Defensive only: admitted was already capped when it was detached. If a caller violates
		// that invariant, gate it from empty before considering the newer arrivals.
		var excess []eventRecord
		admitted, excess = fitEventRecords(nil, admitted, capacity)
		dropped = append(dropped, excess...)
	}
	if len(admitted)+len(arriving) <= capacity {
		retained = make([]eventRecord, 0, len(admitted)+len(arriving))
		retained = append(retained, admitted...)
		retained = append(retained, arriving...)
		return retained, dropped
	}

	// Fill the free slots from the oldest arrivals. Anything left arrives while the buffer is full.
	merged := make([]eventRecord, 0, capacity)
	merged = append(merged, admitted...)
	fill := capacity - len(merged)
	if fill > len(arriving) {
		fill = len(arriving)
	}
	merged = append(merged, arriving[:fill]...)
	remaining := arriving[fill:]

	// Each remaining critical takes the oldest ordinary slot until none is left; only then is a
	// critical refused. Remaining ordinary records are always refused at the hard cap. Removing
	// the oldest ordinary in one pass is equivalent to repeated appendEventLocked evictions and
	// keeps rollback O(len(admitted)+len(arriving)).
	evictions := 0
	for index := range remaining {
		if isCriticalEvent(remaining[index]) {
			evictions++
		}
	}
	ordinary := 0
	for index := range merged {
		if !isCriticalEvent(merged[index]) {
			ordinary++
		}
	}
	if evictions > ordinary {
		evictions = ordinary
	}
	retained = make([]eventRecord, 0, capacity)
	toEvict := evictions
	for index := range merged {
		if toEvict > 0 && !isCriticalEvent(merged[index]) {
			dropped = append(dropped, merged[index])
			toEvict--
			continue
		}
		retained = append(retained, merged[index])
	}
	acceptedCriticals := evictions
	for index := range remaining {
		event := remaining[index]
		if acceptedCriticals > 0 && isCriticalEvent(event) {
			retained = append(retained, event)
			acceptedCriticals--
			continue
		}
		dropped = append(dropped, event)
	}
	return retained, dropped
}

// restoreFailedEventBatchLocked reinserts an older rolled-back batch ahead of the newer records
// that accumulated while the write was in flight. Both order and priority come from the same
// policy as normal append, and every actual loss is accounted. Caller holds access.
func (r *Recorder) restoreFailedEventBatchLocked(old []eventRecord) {
	if len(old) == 0 {
		return
	}
	retained, dropped := fitEventRecords(old, r.events, eventCapacity)
	r.events = retained
	for _, event := range dropped {
		r.recordDroppedEventLocked(event)
	}
}

// flush writes one detached batch outside access.
//
// # Why the write is outside the lock
//
// The same mutex guards event appends, and a close-all or a reclaim callback appends an event. A
// disk write inside that lock made the control plane wait on storage. The batch is detached under
// the lock (a slice assignment), written with only flushAccess held, and a failed write is put back
// at the FRONT of the pending records because it is older than anything appended meanwhile.
func (r *Recorder) flush(now time.Time) error {
	r.access.Lock()
	rows, events := r.takeFlushBatchLocked(now)
	recentHistory := r.takeRecentHistoryBatchesLocked()
	r.access.Unlock()
	if len(rows) == 0 && len(events) == 0 && len(recentHistory) == 0 {
		return nil
	}
	r.flushAccess.Lock()
	defer r.flushAccess.Unlock()
	var flushErrors []error
	var droppedRows []timelineRow
	var droppedEvents []eventRecord
	var droppedRecentHistory []recentDiagnosticsBatch
	recentHistoryCount := 0
	for _, batch := range recentHistory {
		recentHistoryCount += len(batch.Samples)
	}
	recentHistoryWritten := 0
	rollbackFailed := false
	timelinePath := filepath.Join(r.draftPath, timelineFileName)
	rowsStart, rowsExisted, statErr := fileSize(timelinePath)
	if statErr != nil {
		// The file state is unknown, so neither a write nor a rollback can be judged safe. Leave the
		// batch pending and report; nothing is written this round.
		r.logger.Error(E.Cause(statErr, "power report: stat timeline"))
		flushErrors = append(flushErrors, statErr)
	} else if _, err := appendRecords(r, timelinePath, rows); err != nil {
		r.logger.Error(E.Cause(err, "power report: write timeline"))
		flushErrors = append(flushErrors, err)
		// Roll back to the batch's start and replay the WHOLE batch. Appending only the unwritten
		// tail can duplicate records after a short write, and leaves a partial line in place.
		if rollbackErr := rollbackAppend(timelinePath, rowsStart, rowsExisted); rollbackErr != nil {
			// Without a rollback a replay would corrupt or duplicate the file. Drop the batch,
			// count it, and mark the recording broken for its whole lifetime: a later successful
			// flush cannot prove the old partial line is gone.
			r.logger.Error(E.Cause(rollbackErr, "power report: rollback timeline"))
			flushErrors = append(flushErrors, rollbackErr)
			droppedRows = rows
			rows = nil
			rollbackFailed = true
		}
	} else {
		rows = nil
	}
	eventsPath := filepath.Join(r.draftPath, eventsFileName)
	eventsStart, eventsExisted, statErr := fileSize(eventsPath)
	if statErr != nil {
		r.logger.Error(E.Cause(statErr, "power report: stat events"))
		flushErrors = append(flushErrors, statErr)
	} else if _, err := appendRecords(r, eventsPath, events); err != nil {
		r.logger.Error(E.Cause(err, "power report: write events"))
		flushErrors = append(flushErrors, err)
		if rollbackErr := rollbackAppend(eventsPath, eventsStart, eventsExisted); rollbackErr != nil {
			r.logger.Error(E.Cause(rollbackErr, "power report: rollback events"))
			flushErrors = append(flushErrors, rollbackErr)
			droppedEvents = events
			events = nil
			rollbackFailed = true
		}
	} else {
		events = nil
	}
	if len(recentHistory) > 0 {
		recentPath := filepath.Join(r.draftPath, diagnosticRingFileName)
		recentStart, recentExisted, statErr := fileSize(recentPath)
		if statErr != nil {
			r.logger.Error(E.Cause(statErr, "power report: stat diagnostics ring"))
			flushErrors = append(flushErrors, statErr)
		} else if _, err := appendRecords(r, recentPath, recentHistory); err != nil {
			r.logger.Error(E.Cause(err, "power report: write diagnostics ring"))
			flushErrors = append(flushErrors, err)
			if rollbackErr := rollbackAppend(recentPath, recentStart, recentExisted); rollbackErr != nil {
				r.logger.Error(E.Cause(rollbackErr, "power report: rollback diagnostics ring"))
				flushErrors = append(flushErrors, rollbackErr)
				droppedRecentHistory = recentHistory
				recentHistory = nil
				rollbackFailed = true
			}
		} else {
			recentHistoryWritten = recentHistoryCount
			recentHistory = nil
		}
	}
	if len(rows) > 0 || len(events) > 0 || len(recentHistory) > 0 ||
		len(droppedRows) > 0 || len(droppedEvents) > 0 || len(droppedRecentHistory) > 0 || rollbackFailed {
		r.access.Lock()
		if rollbackFailed {
			r.storageBroken = true
		}
		for _, row := range droppedRows {
			r.recordDroppedRowLocked(row)
		}
		for _, event := range droppedEvents {
			r.recordDroppedEventLocked(event)
		}
		for _, batch := range droppedRecentHistory {
			r.recordDroppedRecentSamplesLocked(batch.Samples)
		}
		if len(rows) > 0 {
			r.rows = append(rows, r.rows...)
			if dropped := len(r.rows) - rowCapacity; dropped > 0 {
				for _, row := range r.rows[:dropped] {
					r.recordDroppedRowLocked(row)
				}
				clear(r.rows[:dropped])
				r.rows = r.rows[dropped:]
			}
		}
		if len(events) > 0 {
			r.restoreFailedEventBatchLocked(events)
		}
		if len(recentHistory) > 0 {
			r.restoreFailedRecentHistoryLocked(recentHistory)
		}
		r.access.Unlock()
	}
	if recentHistoryWritten > 0 {
		r.access.Lock()
		r.recentRing.written += uint64(recentHistoryWritten)
		r.access.Unlock()
	}
	if len(flushErrors) == 0 {
		return nil
	}
	return errors.Join(flushErrors...)
}

// fileSize reports the current size and whether the file existed, which is the truncation point a
// failed batch is rolled back to. A stat error other than "not exist" is returned: treating it as
// "the file was not there" would let a rollback delete a file whose state is unknown.
func fileSize(path string) (int64, bool, error) {
	info, err := os.Stat(path)
	if err == nil {
		return info.Size(), true, nil
	}
	if os.IsNotExist(err) {
		return 0, false, nil
	}
	return 0, false, err
}

// rollbackAppend restores the file to the state it had before the failed batch. A file this batch
// created is removed; an existing one is truncated back to its start size.
func rollbackAppend(path string, size int64, existed bool) error {
	if !existed {
		err := os.Remove(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return os.Truncate(path, size)
}

// appendRecords writes records and returns how many were fully written. The count is what lets a
// failed batch be retried from the first UNWRITTEN record instead of being rewritten whole, which
// would duplicate the records that did reach the file.
func appendRecords[T any](r *Recorder, path string, records []T) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	r.chown(path)
	// A flush can carry thousands of rows/events. Encoding each record straight into the
	// file issues one write syscall per record (up to 4096 + 8192 opens' worth of writes);
	// buffering keeps the same JSON bytes and rollback boundary while making the write a
	// bounded number of syscalls. The file is still opened in append mode and no fsync is
	// introduced. Flush errors are returned before success so the batch is rolled back.
	writer := bufio.NewWriterSize(file, 64<<10)
	encoder := json.NewEncoder(writer)
	for index, record := range records {
		err = encoder.Encode(record)
		if err != nil {
			return index, err
		}
	}
	if err = writer.Flush(); err != nil {
		return 0, err
	}
	return len(records), nil
}

func (r *Recorder) writeProfiles() {
	if r.profileCallback != nil {
		r.profileCallback(r.draftPath)
		return
	}
	profilePath := filepath.Join(r.draftPath, goroutineProfileFileName)
	file, err := os.OpenFile(profilePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return
	}
	defer file.Close()
	r.chown(profilePath)
	pprof.Lookup("goroutine").WriteTo(file, 0)
}
