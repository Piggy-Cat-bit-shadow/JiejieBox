//go:build darwin || linux || windows

package libbox

import (
	"path/filepath"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/service"
)

type powerReportMetadata struct {
	reportMetadata
	StartedAt string `json:"startedAt"`
}

// powerReportMemoryPressure maps the one existing OOM/Guard pressure band into the recorder's
// small enum. It resolves the StartedService's CURRENT instance on every call: a reload replaces
// the OOM Service, and a captured old Service could remain at its last-safe Critical forever.
// No live instance/service (cold start before a Box exists, or a direct caller without one)
// maps to Unknown, which preserves the pre-guard behavior; the recorder never invents a band.
func powerReportMemoryPressure(startedService *daemon.StartedService) func() powerreport.MemoryPressure {
	return func() powerreport.MemoryPressure {
		if startedService == nil {
			return powerreport.MemoryPressureUnknown
		}
		instance := startedService.Instance()
		if instance == nil {
			return powerreport.MemoryPressureUnknown
		}
		ctx := instance.Context()
		if ctx == nil {
			return powerreport.MemoryPressureUnknown
		}
		oomService := service.FromContext[*oomkiller.Service](ctx)
		if oomService == nil {
			return powerreport.MemoryPressureUnknown
		}
		return mapPowerReportMemoryPressure(oomService.MemoryPressure())
	}
}

// mapPowerReportMemoryPressure is the one band mapping; it is not a second policy. Only Critical
// suppresses heavy diagnostic work in the recorder; Warning/Normal keep the old behavior.
func mapPowerReportMemoryPressure(pressure tun.MemoryPressure) powerreport.MemoryPressure {
	switch pressure {
	case tun.MemoryPressureCritical:
		return powerreport.MemoryPressureCritical
	case tun.MemoryPressureWarning:
		return powerreport.MemoryPressureWarning
	case tun.MemoryPressureNone:
		return powerreport.MemoryPressureNormal
	default:
		return powerreport.MemoryPressureUnknown
	}
}

func PowerReportOptions(startedService *daemon.StartedService) powerreport.Options {
	// powerreport promotes its draft to power_reports/<timestamp> when the recorder closes, so
	// the archive grows by one directory per recorded session and there is no promote hook in
	// this package to hang retention on. Pruning here, once per recorder start, bounds it across
	// restarts instead; like the OOM archive it is the total-size bound that matters, because a
	// report embeds six pprof profiles. The draft directory is never touched.
	reportsPath := filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName)
	// Keep the newest power archive: a single long recording may exceed the soft 64 MiB
	// directory budget after its finalization tail. The other report types keep the empty
	// keepPath policy. Without this, the size loop could remove the only report that just came
	// from a long recording.
	pruneReports(reportsPath, newestReportPath(reportsPath), time.Now().UTC())
	metadata := powerReportMetadata{
		reportMetadata: baseReportMetadata(),
		StartedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	return powerreport.Options{
		BasePath:            sWorkingPath,
		Logger:              log.StdLogger(),
		Metadata:            metadata,
		OwnerCallback:       chownReport,
		StartClassification: startedService.PowerReportStartClassification(),
		// Each budget-sealed power segment triggers the same power archive retention policy as
		// the start-time call, with the exact just-sealed archive as keepPath. Manager invokes
		// this outside its locks after the seal Close succeeded; the callback may prune older
		// segments (count/age/size) while continuous recording keeps the directory bounded.
		OnDraftBudgetSealed: func(reportPath string) {
			pruneReports(reportsPath, reportPath, time.Now().UTC())
		},
		// The tracker view is read through the captured instance, so a reload cannot mix the
		// counts of two boxes, and the generation travels with the numbers.
		ConnectionStats: startedService.ConnectionStats,
		// The existing OOM/Guard pressure band is the only new admission signal. Critical skips
		// a CPU profile start and the six-profile bundle of an automatic budget seal; a manual
		// Close keeps the full bundle, and a later normal band lets the next opportunity run.
		MemoryPressure: powerReportMemoryPressure(startedService),
		// The daemon installs its push hook on recording-on and reports every real band
		// transition through Manager.RecordMemoryPressure. Avoid a redundant 30-second
		// polling wakeup in that mode; pull-only embedders keep the polling bound.
		MemoryPressurePush: true,
		// Optional owner/platform view is read by the recorder's one optional sampler goroutine,
		// with a bounded worker wait and a post-read generation check. Absence is explicit.
		AuxiliarySnapshot:         startedService.MemoryResourceSnapshot,
		ValidateAuxiliarySnapshot: startedService.AuxiliarySnapshotStillCurrent,
		LogCallback: func() []byte {
			return formatLogEntries(startedService.SavedLog())
		},
		ProfileCallback: func(path string) {
			for _, name := range oomReportProfiles {
				writeOOMProfile(filepath.Join(path, name+".pb"), name)
			}
		},
	}
}

// DiscardPowerReportDraft keeps its exported name for the client's startup call, but it no longer
// deletes the draft. A draft exists only because a previous session failed to archive or exited
// mid-recording, and it is the only copy of that data; the call now archives a complete draft and
// quarantines an incomplete one. Deleting it here was destroying the evidence before the recorder's
// own recovery could see it.
func DiscardPowerReportDraft() {
	if err := powerreport.RecoverStaleDraft(sWorkingPath); err != nil {
		log.StdLogger().Warn("power report: recover stale draft: ", err)
	}
}
