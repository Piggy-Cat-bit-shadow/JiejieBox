package powerreport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"testing"
	"time"
)

// D21-R same-load cost harness. This file is also overlaid into the read-only 175e9c1
// worktree (go test -overlay) so the old recorder implementation is measured by the same driver.
// It deliberately uses only APIs that exist in both trees. The "report" group drives the legacy
// recorder surface; the current-only "enhanced" group adds diagnostics/auxiliary snapshots in
// d21_cost_enhanced_test.go. "off" runs the same inputs without a recorder.
var (
	d21CostAttribution = &Attribution{
		Inbound: "tun", InboundType: "tun", Network: "wifi",
		Source: "192.0.2.10:40000", Destination: "198.51.100.20:443", Domain: "example.com",
		Protocol: "tcp", Outbound: "proxy", OutboundType: "http",
	}
	d21CostFixedTime = time.Unix(1766000000, 0).UTC()
	d21OffSink       uint64
)

type d21CostPrepared struct {
	recorder *Recorder
	basePath string
}

type d21CostResult struct {
	Group               string  `json:"group"`
	Label               string  `json:"label"`
	Rounds              int     `json:"rounds"`
	GOOS                string  `json:"goos"`
	GOARCH              string  `json:"goarch"`
	GOMAXPROCS          int     `json:"gomaxprocs"`
	WallMS              float64 `json:"wallMs"`
	CPUUserMS           float64 `json:"cpuUserMs"`
	CPUSystemMS         float64 `json:"cpuSystemMs"`
	AllocBytes          uint64  `json:"allocBytes"`
	AllocObjects        uint64  `json:"allocObjects"`
	HeapStartBytes      uint64  `json:"heapStartBytes"`
	HeapLoadedDelta     int64   `json:"heapLoadedDeltaBytes"`
	HeapAfterCloseDelta int64   `json:"heapAfterCloseDeltaBytes"`
	LatencyAvgUS        float64 `json:"latencyAvgUs"`
	LatencyP50US        float64 `json:"latencyP50Us"`
	LatencyP95US        float64 `json:"latencyP95Us"`
	LatencyP99US        float64 `json:"latencyP99Us"`
	LatencyMaxUS        float64 `json:"latencyMaxUs"`
	CloseMS             float64 `json:"closeMs"`
	ReadbackMS          float64 `json:"readbackMs"`
	RecoverMS           float64 `json:"recoverMs"`
	TimelineBytes       int64   `json:"timelineBytes"`
	EventsBytes         int64   `json:"eventsBytes"`
	MetadataBytes       int64   `json:"metadataBytes"`
	TotalArchiveBytes   int64   `json:"totalArchiveBytes"`
	BytesPerRound       float64 `json:"bytesPerRound"`
	RecordsDropped      uint64  `json:"recordsDropped"`
	ProcessWriteBytes   uint64  `json:"processWriteBytes"`
}

func d21CostUS(value time.Duration) float64 { return float64(value) / 1000 }

func d21CostPercentile(sorted []time.Duration, fraction float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := int(float64(len(sorted)-1) * fraction)
	return sorted[index]
}

func d21MeasureCost(t *testing.T, group, label string, rounds int, prepare func() d21CostPrepared, step func(*Recorder, int)) d21CostResult {
	t.Helper()
	runtime.GC()
	runtime.GC()
	var heapBefore runtime.MemStats
	runtime.ReadMemStats(&heapBefore)
	prepared := prepare()
	runtime.GC()
	var start runtime.MemStats
	runtime.ReadMemStats(&start)
	usageBefore := readSystemUsage()
	latencies := make([]time.Duration, rounds)
	wallStart := time.Now()
	for round := 0; round < rounds; round++ {
		roundStart := time.Now()
		step(prepared.recorder, round)
		latencies[round] = time.Since(roundStart)
	}
	wall := time.Since(wallStart)
	usageAfter := readSystemUsage()
	var end runtime.MemStats
	runtime.ReadMemStats(&end)
	runtime.GC()
	var loaded runtime.MemStats
	runtime.ReadMemStats(&loaded)

	result := d21CostResult{
		Group: group, Label: label, Rounds: rounds,
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, GOMAXPROCS: runtime.GOMAXPROCS(0),
		WallMS:          float64(wall) / float64(time.Millisecond),
		HeapStartBytes:  start.HeapAlloc,
		HeapLoadedDelta: int64(loaded.HeapAlloc) - int64(start.HeapAlloc),
		AllocBytes:      end.TotalAlloc - start.TotalAlloc, AllocObjects: end.Mallocs - start.Mallocs,
	}
	if usageBefore.valid && usageAfter.valid {
		// readSystemUsage userTime/systemTime are nanoseconds (see systemUsage and the row
		// CPU deltas, which divide the same fields by time.Millisecond).
		result.CPUUserMS = float64(usageAfter.userTime-usageBefore.userTime) / float64(time.Millisecond)
		result.CPUSystemMS = float64(usageAfter.systemTime-usageBefore.systemTime) / float64(time.Millisecond)
		result.ProcessWriteBytes = usageAfter.diskBytesWritten - usageBefore.diskBytesWritten
	}
	if rounds > 0 {
		result.LatencyAvgUS = float64(wall) / float64(rounds) / 1000
	}
	sorted := append([]time.Duration(nil), latencies...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	result.LatencyP50US = d21CostUS(d21CostPercentile(sorted, 0.50))
	result.LatencyP95US = d21CostUS(d21CostPercentile(sorted, 0.95))
	result.LatencyP99US = d21CostUS(d21CostPercentile(sorted, 0.99))
	result.LatencyMaxUS = d21CostUS(d21CostPercentile(sorted, 1))
	_ = heapBefore

	if prepared.recorder != nil {
		closeStart := time.Now()
		if err := prepared.recorder.Close(); err != nil {
			t.Fatalf("%s: Close: %v", group, err)
		}
		result.CloseMS = float64(time.Since(closeStart)) / float64(time.Millisecond)
		result.RecordsDropped = prepared.recorder.samplingStatsDocument().RecordsDropped
		runtime.GC()
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		result.HeapAfterCloseDelta = int64(after.HeapAlloc) - int64(start.HeapAlloc)

		archives, err := os.ReadDir(filepath.Join(prepared.basePath, ReportsDirectoryName))
		if err != nil || len(archives) != 1 {
			t.Fatalf("%s: expected one archive, got %v err=%v", group, archives, err)
		}
		archivePath := filepath.Join(prepared.basePath, ReportsDirectoryName, archives[0].Name())
		entries, err := os.ReadDir(archivePath)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			result.TotalArchiveBytes += info.Size()
			switch entry.Name() {
			case timelineFileName:
				result.TimelineBytes = info.Size()
			case eventsFileName:
				result.EventsBytes = info.Size()
			case metadataFileName:
				result.MetadataBytes = info.Size()
			}
		}

		readbackStart := time.Now()
		for _, name := range []string{timelineFileName, eventsFileName, metadataFileName} {
			if _, err = os.ReadFile(filepath.Join(archivePath, name)); err != nil {
				t.Fatalf("%s: readback %s: %v", group, name, err)
			}
		}
		result.ReadbackMS = float64(time.Since(readbackStart)) / float64(time.Millisecond)

		// Put the complete draft back and time the real startup recovery that archives it.
		draftPath := filepath.Join(prepared.basePath, DraftDirectoryName)
		if err = os.Rename(archivePath, draftPath); err != nil {
			t.Fatalf("%s: re-stage complete draft: %v", group, err)
		}
		recoverStart := time.Now()
		if err = RecoverStaleDraft(prepared.basePath); err != nil {
			t.Fatalf("%s: RecoverStaleDraft: %v", group, err)
		}
		result.RecoverMS = float64(time.Since(recoverStart)) / float64(time.Millisecond)
		if rounds > 0 {
			result.BytesPerRound = float64(result.TotalArchiveBytes) / float64(rounds)
		}
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("D21_COST %s", encoded)
	return result
}

// d21LegacyStep is the same action load for both trees and for the off control. It uses only
// legacy recorder APIs. Every 512 rounds it flushes a real batch so the in-memory event cap is not
// part of the cost comparison; every 8th round takes one real sample.
func d21LegacyStep(recorder *Recorder, round int) {
	before := 100 + round%5
	after := before - 3
	accepted := round%2 == 0
	if recorder == nil {
		d21OffSink += uint64(before + after + len(d21CostAttribution.Domain))
		return
	}
	recorder.RecordScreenState(round%2 == 0)
	recorder.RecordLockState(round%3 == 0)
	if round%2 == 0 {
		recorder.UpdateNetworkType("wifi")
		recorder.UpdateNetworkPath("wifi/eth0")
	} else {
		recorder.UpdateNetworkType("cellular")
		recorder.UpdateNetworkPath("cellular/rmnet0")
	}
	recorder.RecordServiceStart(d21CostFixedTime, round%2 == 0)
	recorder.RecordCloseAllRequested("d21-cost", &before)
	recorder.RecordCloseAllTraversal("d21-cost", &after, time.Millisecond, &accepted)
	recorder.RecordReclaimWithIdentity("pressure", "trim", time.Now(), 64<<20, 60<<20, 4<<20, false, time.Time{}, "d21-cost", "d21-action", "d21-cost")
	recorder.CountDNSQuery("example.com")
	recorder.CountConnectionOpened()
	recorder.Touch(DirectionOutbound, 1200, d21CostAttribution)
	if round%8 == 0 {
		recorder.access.Lock()
		_ = recorder.sampleLocked(time.Now())
		recorder.access.Unlock()
	}
	if round%512 == 511 {
		_ = recorder.flush(time.Now())
	}
}

func d21CostRounds(t *testing.T) int {
	t.Helper()
	rounds := 4000
	if raw := os.Getenv("D21_COST_ROUNDS"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			t.Fatalf("D21_COST_ROUNDS=%q is not a positive integer", raw)
		}
		rounds = parsed
	}
	return rounds
}

func TestD21CostHarness(t *testing.T) {
	group := os.Getenv("D21_COST_GROUP")
	if group == "" {
		t.Skip("set D21_COST_GROUP=off|report (see D/D21-R/RETURN.md for the command)")
	}
	label := os.Getenv("D21_COST_LABEL")
	if label == "" {
		label = group
	}
	rounds := d21CostRounds(t)
	switch group {
	case "off":
		d21MeasureCost(t, "off", label, rounds, func() d21CostPrepared { return d21CostPrepared{} }, d21LegacyStep)
	case "report":
		prepared := func() d21CostPrepared {
			basePath := t.TempDir()
			recorder := NewRecorder(Options{
				BasePath:         basePath,
				GateInterval:     time.Hour,
				SampleInterval:   time.Hour,
				FlushInterval:    time.Hour,
				FallbackInterval: time.Hour,
			})
			if err := recorder.Start(); err != nil {
				t.Fatal(err)
			}
			// Let any Start-time worker wakeup (the current tree's urgent report-start flush)
			// settle before the measured section. The old tree does not write Start events, so
			// preparation must not depend on a file existing in both versions.
			time.Sleep(50 * time.Millisecond)
			return d21CostPrepared{recorder: recorder, basePath: basePath}
		}
		d21MeasureCost(t, "report", label, rounds, prepared, d21LegacyStep)
	default:
		t.Fatalf("unknown D21_COST_GROUP=%q (expected off|report; enhanced lives in the current tree)", group)
	}
	fmt.Printf("D21_COST_LABEL %s\n", label)
}
