package powerreport

import (
	"fmt"
	"runtime/metrics"
	"time"

	"github.com/sagernet/sing/common/memory"
)

// The per-sample memory account, version 2.
//
// # Why the old fields are not enough
//
// The v1 timeline carried three numbers: the process total (Darwin: phys_footprint),
// /memory/classes/total and /gc/heap/live. That is enough to see THAT something changed and not
// enough to say WHAT. The three fail in three different ways on their own:
//
//   - /memory/classes/total is every byte the runtime has mapped, including pages already
//     returned to the OS. It can exceed the process footprint, so "footprint - total" is not a
//     native figure and can be negative.
//   - /gc/heap/live is the live heap at the LAST completed collection. Allocation after that
//     collection is not in it, so it is neither the current heap nor an upper bound.
//   - phys_footprint is the whole process. Its difference from any Go number mixes Go classes,
//     native memory and page-table effects.
//
// v2 therefore records the Go classes separately, keeps total and live unchanged for continuity,
// and records HOW each half was read. A reader can then see the Go account move between classes
// and the process account move beside it, without either being presented as the other's原因.
//
// # What is deliberately absent
//
// There is no nativeBytes field. On iOS nothing has been verified that splits the Darwin
// footprint into Go and non-Go parts, and a derived number would be read as a measurement. The
// unexplained difference stays unexplained in the report; an offline analysis can compute it and
// say so.
const (
	memoryStatusOK          = "ok"
	memoryStatusPartial     = "partial"
	memoryStatusUnavailable = "unavailable"

	// memorySkewLimit is the widest window in which one sample's readings still count as
	// simultaneous for analysis. Beyond it the sample keeps its values and says so.
	memorySkewLimit = time.Second
)

// Metric indices. The first five are the v1 set and must keep their order: the v1 delta
// arithmetic reads them by index in resetPreviousLocked.
const (
	metricGCSeconds = iota
	metricGoroutines
	metricGCCycles
	metricTotal
	metricLive
	metricObjects
	metricFree
	metricReleased
	metricUnused
	metricStacks
	metricOSStacks
	metricMCacheInuse
	metricMCacheFree
	metricMSpanInuse
	metricMSpanFree
	metricMetadataOther
	metricOther
	metricProfilingBuckets
	metricCount
)

// memoryMetricNames is one list for the reader and for the schema test, so a renamed metric is a
// compile-time edit here rather than a silently missing JSON key.
var memoryMetricNames = [metricCount]string{
	"/cpu/classes/gc/total:cpu-seconds",
	"/sched/goroutines:goroutines",
	"/gc/cycles/total:gc-cycles",
	"/memory/classes/total:bytes",
	"/gc/heap/live:bytes",
	"/memory/classes/heap/objects:bytes",
	"/memory/classes/heap/free:bytes",
	"/memory/classes/heap/released:bytes",
	"/memory/classes/heap/unused:bytes",
	"/memory/classes/heap/stacks:bytes",
	"/memory/classes/os-stacks:bytes",
	"/memory/classes/metadata/mcache/inuse:bytes",
	"/memory/classes/metadata/mcache/free:bytes",
	"/memory/classes/metadata/mspan/inuse:bytes",
	"/memory/classes/metadata/mspan/free:bytes",
	"/memory/classes/metadata/other:bytes",
	"/memory/classes/other:bytes",
	"/memory/classes/profiling/buckets:bytes",
}

func newMemoryMetrics() []metrics.Sample {
	samples := make([]metrics.Sample, metricCount)
	for index, name := range memoryMetricNames {
		samples[index].Name = name
	}
	return samples
}

// memorySnapshotV2 is one sample's memory account.
//
// Every numeric field is a pointer so that "measured zero" and "not measured" stay different
// values in the JSON: a released class can legitimately be 0 and must be written as 0, while a
// metric this Go version does not publish must be absent and named in GoUnsupported.
type memorySnapshotV2 struct {
	SampleID string `json:"sampleId"`
	// ReadStartMS is when this snapshot started, on the recorder's monotonic axis.
	ReadStartMS int64 `json:"readStartMS"`
	// SkewMS is the span from the first read to the last read of this snapshot.
	SkewMS int64 `json:"skewMs"`
	// SkewExceeded marks a snapshot wider than memorySkewLimit. The values are kept; analysis
	// must treat the two accounts as adjacent rather than simultaneous.
	SkewExceeded bool `json:"skewExceeded,omitempty"`

	GoStatus      string      `json:"goStatus"`
	GoUnsupported []string    `json:"goUnsupported,omitempty"`
	Go            *goMemoryV2 `json:"go,omitempty"`

	// ProcessStatus describes the platform read behind Process.
	ProcessStatus string           `json:"processStatus"`
	Process       *processMemoryV2 `json:"process,omitempty"`

	// Unexported: the delta arithmetic in the recorder needs two values that are not part of
	// the v2 contract on their own (they are already visible through the legacy fields).
	gcSeconds  float64
	gcCycles   uint64
	goroutines uint64
}

// goMemoryV2 is the Go runtime's own account. The classes are the ones runtime/metrics
// publishes; each is a separate value rather than a sum, because their parent/child relation
// (objects is part of total, released is inside total, and so on) is exactly what a reader must
// not add twice.
type goMemoryV2 struct {
	Objects          *uint64 `json:"objects,omitempty"`
	Free             *uint64 `json:"free,omitempty"`
	Released         *uint64 `json:"released,omitempty"`
	Unused           *uint64 `json:"unused,omitempty"`
	Stacks           *uint64 `json:"stacks,omitempty"`
	OSStacks         *uint64 `json:"osStacks,omitempty"`
	MCacheInuse      *uint64 `json:"mcacheInuse,omitempty"`
	MCacheFree       *uint64 `json:"mcacheFree,omitempty"`
	MSpanInuse       *uint64 `json:"mspanInuse,omitempty"`
	MSpanFree        *uint64 `json:"mspanFree,omitempty"`
	MetadataOther    *uint64 `json:"metadataOther,omitempty"`
	Other            *uint64 `json:"other,omitempty"`
	ProfilingBuckets *uint64 `json:"profilingBuckets,omitempty"`
	Total            *uint64 `json:"total,omitempty"`
	Live             *uint64 `json:"live,omitempty"`
}

// processMemoryV2 is the platform's own process figure. On Darwin Footprint is
// task_vm_info.phys_footprint, the number jetsam charges; on other platforms it is whatever
// sing/common/memory reports, which is why the field is named for the measurement and not for
// a platform.
type processMemoryV2 struct {
	Footprint *uint64 `json:"footprint,omitempty"`
}

// readMemorySnapshot takes one bounded near-simultaneous snapshot.
//
// The order is fixed: runtime metrics first (one batched read), then the platform call. The
// span between the first and last read is recorded, and a span over memorySkewLimit is marked
// rather than hidden. The caller holds the recorder lock, as it does for every other sample.
func (r *Recorder) readMemorySnapshot(now time.Time) *memorySnapshotV2 {
	start := time.Now()
	snapshot := &memorySnapshotV2{
		ReadStartMS: start.Sub(r.baseTime).Milliseconds(),
		SampleID:    fmt.Sprintf("s%d", start.Sub(r.baseTime).Milliseconds()),
	}
	metrics.Read(r.metricsSamples)

	snapshot.gcSeconds = metricFloat(r.metricsSamples[metricGCSeconds])
	snapshot.gcCycles = metricUint(r.metricsSamples[metricGCCycles])
	snapshot.goroutines = metricUint(r.metricsSamples[metricGoroutines])

	goAccount := &goMemoryV2{}
	unsupported := make([]string, 0, 2)
	assign := func(index int, target **uint64) {
		value, ok := readMetricUint(r.metricsSamples[index])
		if ok {
			*target = value
			return
		}
		unsupported = append(unsupported, memoryMetricNames[index])
	}
	assign(metricObjects, &goAccount.Objects)
	assign(metricFree, &goAccount.Free)
	assign(metricReleased, &goAccount.Released)
	assign(metricUnused, &goAccount.Unused)
	assign(metricStacks, &goAccount.Stacks)
	assign(metricOSStacks, &goAccount.OSStacks)
	assign(metricMCacheInuse, &goAccount.MCacheInuse)
	assign(metricMCacheFree, &goAccount.MCacheFree)
	assign(metricMSpanInuse, &goAccount.MSpanInuse)
	assign(metricMSpanFree, &goAccount.MSpanFree)
	assign(metricMetadataOther, &goAccount.MetadataOther)
	assign(metricOther, &goAccount.Other)
	assign(metricProfilingBuckets, &goAccount.ProfilingBuckets)
	assign(metricTotal, &goAccount.Total)
	assign(metricLive, &goAccount.Live)

	snapshot.GoStatus = goStatusFor(goAccount, unsupported)
	if len(unsupported) > 0 {
		snapshot.GoUnsupported = unsupported
	}
	if snapshot.GoStatus != memoryStatusUnavailable {
		snapshot.Go = goAccount
	}

	if memory.TotalAvailable() {
		if footprint := memory.Total(); footprint > 0 {
			snapshot.Process = &processMemoryV2{Footprint: uint64Ptr(footprint)}
			snapshot.ProcessStatus = memoryStatusOK
		}
	}
	if snapshot.ProcessStatus == "" {
		snapshot.ProcessStatus = memoryStatusUnavailable
	}

	end := time.Now()
	snapshot.SkewMS = end.Sub(start).Milliseconds()
	snapshot.SkewExceeded = end.Sub(start) > memorySkewLimit
	return snapshot
}

// goStatusFor classifies the account from what was actually read.
//
// The five v1 metrics are not memory classes, so "how many of the 18 names failed" is the wrong
// threshold: an account with a missing class but a valid total is still usable and must say
// partial, and an account with neither total nor live has no account at all.
func goStatusFor(account *goMemoryV2, unsupported []string) string {
	switch {
	case len(unsupported) == 0:
		return memoryStatusOK
	case account.Total != nil || account.Live != nil:
		return memoryStatusPartial
	default:
		return memoryStatusUnavailable
	}
}

// readMetricUint returns the value and whether this build published the metric as a uint64.
//
// A metric whose name this toolchain does not know reads back as ValueKind KindBad, which must
// not be coerced to 0: 0 is a real released-bytes value.
func readMetricUint(sample metrics.Sample) (*uint64, bool) {
	if sample.Value.Kind() != metrics.KindUint64 {
		return nil, false
	}
	value := sample.Value.Uint64()
	return &value, true
}

func metricUint(sample metrics.Sample) uint64 {
	if sample.Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return sample.Value.Uint64()
}

func metricFloat(sample metrics.Sample) float64 {
	if sample.Value.Kind() != metrics.KindFloat64 {
		return 0
	}
	return sample.Value.Float64()
}

func uint64Ptr(value uint64) *uint64 {
	return &value
}

// legacyGoTotal and legacyGoLive read the v1 fields from the same snapshot, so the two accounts
// are never taken at different instants.
func (s *memorySnapshotV2) legacyGoTotal() uint64 {
	if s.Go == nil || s.Go.Total == nil {
		return 0
	}
	return *s.Go.Total
}

func (s *memorySnapshotV2) legacyGoLive() uint64 {
	if s.Go == nil || s.Go.Live == nil {
		return 0
	}
	return *s.Go.Live
}

func (s *memorySnapshotV2) legacyFootprint() uint64 {
	if s.Process == nil || s.Process.Footprint == nil {
		return 0
	}
	return *s.Process.Footprint
}
