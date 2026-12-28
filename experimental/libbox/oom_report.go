//go:build darwin || linux || windows

package libbox

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/libbox/internal/oomprofile"
	"github.com/sagernet/sing-box/experimental/libbox/internal/runtimeinfo"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing/common/byteformats"
	F "github.com/sagernet/sing/common/format"
)

var oomReportProfiles = []string{
	"allocs",
	"block",
	"goroutine",
	"heap",
	"mutex",
	"threadcreate",
}

// oomReportLightProfiles is the automatic pressure/reset snapshot bundle. The goroutine profile
// plus runtimeinfo answer "what was running and how much runtime memory was in play" without
// the six-profile bundle, the connections dump or the configuration copy; those stay in the
// full bundle that only a manual WriteReport takes.
var oomReportLightProfiles = []string{"goroutine"}

type oomReportMetadata struct {
	reportMetadata
	RecordedAt  string `json:"recordedAt"`
	MemoryLimit string `json:"memoryLimit,omitempty"`
	MemoryUsage string `json:"memoryUsage"`
	// AvailableMemory is formatted only when AvailableKnown is true. The two are written
	// together so a reader cannot mistake an absent value for a measured zero.
	AvailableMemory string `json:"availableMemory,omitempty"`
	// AvailableKnown distinguishes "the platform does not report available memory" from "the
	// device was measured at zero available". Without it a report cannot tell a platform
	// without the API from a device that was genuinely out of memory.
	AvailableKnown bool `json:"availableKnown"`
	// ObservedBudget is the advisory same-instant budget, when one was observed. It is omitted
	// rather than written as zero when no same-instant sample exists.
	ObservedBudget string `json:"observedBudget,omitempty"`
	Snapshots      int    `json:"snapshots,omitempty,string"`
}

func OOMRecorderOptions(startedService *daemon.StartedService) oomkiller.RecorderOptions {
	return oomkiller.RecorderOptions{
		BasePath:    sWorkingPath,
		Logger:      log.StdLogger(),
		AcceptDraft: acceptOOMDraft,
		MetadataCallback: func(status oomkiller.ReportStatus) any {
			metadata := oomReportMetadata{
				reportMetadata: baseReportMetadata(),
				RecordedAt:     status.RecordedAt.UTC().Format(time.RFC3339),
				MemoryUsage:    byteformats.FormatMemoryBytes(status.PeakMemory),
				Snapshots:      status.Snapshots,
			}
			metadata.StartedAt = status.StartedAt.UTC().Format(time.RFC3339)
			if status.MemoryLimit > 0 {
				metadata.MemoryLimit = byteformats.FormatMemoryBytes(status.MemoryLimit)
			}
			metadata.AvailableKnown = status.AvailableKnown
			if status.AvailableKnown {
				metadata.AvailableMemory = byteformats.FormatMemoryBytes(status.MinAvailable)
			}
			// Only a same-instant observation is reported. Extrema from different samples are
			// deliberately not combined; see ReportStatus.ObservedBudget.
			if budget, ok := status.ObservedBudget(); ok {
				metadata.ObservedBudget = byteformats.FormatMemoryBytes(budget)
			}
			return metadata
		},
		OwnerCallback: chownReport,
		LogCallback: func() []byte {
			return formatLogEntries(startedService.SavedLog())
		},
		SnapshotCallback: func(directory string, prefix string) {
			writeOOMSnapshot(startedService, directory, prefix, true)
		},
		LightSnapshotCallback: func(directory string, prefix string) {
			writeOOMSnapshot(startedService, directory, prefix, false)
		},
		// Every OOM archive this recorder produces is handed to the same retention policy as the
		// promote entry points, with the exact archive as keepPath: the Start/Relocate draft
		// promotion and the manual WriteReport copy. A just-written oversized report survives.
		OnReportArchived: func(reportPath string) {
			pruneReports(filepath.Dir(reportPath), reportPath, time.Now().UTC())
		},
	}
}

// writeOOMSnapshot writes one snapshot payload. Automatic pressure/reset snapshots use the light
// set (goroutine profile + runtimeinfo); the full set (all six profiles, runtimeinfo, config copy
// and the connections dump) is reserved for manual WriteReport. The Recorder budgets the on-disk
// snapshot-* payload and reports degradation/skips in the snapshot event.
func writeOOMSnapshot(startedService *daemon.StartedService, directory string, prefix string, full bool) {
	profiles := oomReportLightProfiles
	if full {
		profiles = oomReportProfiles
	}
	for _, name := range profiles {
		writeOOMProfile(filepath.Join(directory, prefix+"."+name+".pb"), name)
	}
	runtimeInfoPath := filepath.Join(directory, prefix+".runtime.json")
	err := runtimeinfo.WriteFile(runtimeInfoPath)
	if err == nil {
		chownReport(runtimeInfoPath)
	}
	if !full {
		return
	}
	copyConfigSnapshot(directory)
	content := oomConnectionsContent(startedService)
	if content != nil {
		writeReportFile(directory, prefix+".connections.json", content)
	}
}

func writeRuntimeSnapshot(directory string, prefix string) {
	for _, name := range oomReportProfiles {
		writeOOMProfile(filepath.Join(directory, prefix+name+".pb"), name)
	}
	runtimeInfoPath := filepath.Join(directory, prefix+"runtime.json")
	err := runtimeinfo.WriteFile(runtimeInfoPath)
	if err == nil {
		chownReport(runtimeInfoPath)
	}
}

func acceptOOMDraft(metadataContent []byte) bool {
	var draftMetadata reportMetadata
	err := json.Unmarshal(metadataContent, &draftMetadata)
	if err != nil {
		return false
	}
	return draftMetadata.AppVersion == sAppVersion && draftMetadata.AppMarketingVersion == sAppMarketingVersion
}

type oomConnectionsInfo struct {
	UploadTotal       string              `json:"uploadTotal,omitempty"`
	DownloadTotal     string              `json:"downloadTotal,omitempty"`
	Connections       []oomConnectionInfo `json:"connections"`
	ClosedConnections []oomConnectionInfo `json:"closedConnections,omitempty"`
}

type oomConnectionInfo struct {
	ID           string   `json:"id"`
	CreatedAt    string   `json:"createdAt"`
	ClosedAt     string   `json:"closedAt,omitempty"`
	Inbound      string   `json:"inbound,omitempty"`
	Network      string   `json:"network,omitempty"`
	Source       string   `json:"source,omitempty"`
	Destination  string   `json:"destination,omitempty"`
	Host         string   `json:"host,omitempty"`
	User         string   `json:"user,omitempty"`
	Process      string   `json:"process,omitempty"`
	Rule         string   `json:"rule,omitempty"`
	Chain        []string `json:"chain,omitempty"`
	Outbound     string   `json:"outbound,omitempty"`
	OutboundType string   `json:"outboundType,omitempty"`
	Upload       string   `json:"upload,omitempty"`
	Download     string   `json:"download,omitempty"`
}

func oomConnectionsContent(startedService *daemon.StartedService) []byte {
	instance := startedService.Instance()
	if instance == nil {
		return nil
	}
	trafficManager := instance.TrafficManager()
	if trafficManager == nil {
		return nil
	}
	connections := trafficManager.Connections()
	sort.Slice(connections, func(i, j int) bool {
		return connections[i].CreatedAt.Before(connections[j].CreatedAt)
	})
	uploadTotal, downloadTotal := trafficManager.Total()
	info := oomConnectionsInfo{
		UploadTotal:       byteformats.FormatBytes(uint64(uploadTotal)),
		DownloadTotal:     byteformats.FormatBytes(uint64(downloadTotal)),
		Connections:       buildOOMConnections(connections),
		ClosedConnections: buildOOMConnections(trafficManager.ClosedConnections()),
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return nil
	}
	return data
}

func buildOOMConnections(connections []*trafficcontrol.TrackerMetadata) []oomConnectionInfo {
	result := make([]oomConnectionInfo, 0, len(connections))
	for _, connection := range connections {
		result = append(result, buildOOMConnection(connection))
	}
	return result
}

func buildOOMConnection(connection *trafficcontrol.TrackerMetadata) oomConnectionInfo {
	metadata := connection.Metadata
	var inbound string
	if metadata.Inbound != "" {
		inbound = metadata.InboundType + "/" + metadata.Inbound
	} else {
		inbound = metadata.InboundType
	}
	var process string
	if processInfo := metadata.ProcessInfo; processInfo != nil {
		if len(processInfo.ProcessPaths) > 0 {
			process = processInfo.ProcessPaths[0]
		} else if len(processInfo.PackageNames) > 0 {
			process = processInfo.PackageNames[0]
		}
		if process == "" {
			if processInfo.UserId != -1 {
				process = F.ToString(processInfo.UserId)
			}
		} else if processInfo.UserName != "" {
			process = F.ToString(process, " (", processInfo.UserName, ")")
		} else if processInfo.UserId != -1 {
			process = F.ToString(process, " (", processInfo.UserId, ")")
		}
	}
	var rule string
	if connection.Rule != nil {
		rule = F.ToString(connection.Rule, " => ", connection.Rule.Action())
	} else {
		rule = "final"
	}
	info := oomConnectionInfo{
		ID:           connection.ID.String(),
		CreatedAt:    connection.CreatedAt.UTC().Format(time.RFC3339),
		Inbound:      inbound,
		Network:      metadata.Network,
		Source:       metadata.Source.String(),
		Destination:  metadata.Destination.String(),
		Host:         metadata.Domain,
		User:         metadata.User,
		Process:      process,
		Rule:         rule,
		Chain:        connection.Chain,
		Outbound:     connection.Outbound,
		OutboundType: connection.OutboundType,
		Upload:       byteformats.FormatBytes(uint64(connection.Upload.Load())),
		Download:     byteformats.FormatBytes(uint64(connection.Download.Load())),
	}
	if !connection.ClosedAt.IsZero() {
		info.ClosedAt = connection.ClosedAt.UTC().Format(time.RFC3339)
	}
	return info
}

func formatLogEntries(entries []*log.Entry) []byte {
	if len(entries) == 0 {
		return nil
	}
	var buffer bytes.Buffer
	for _, entry := range entries {
		writeWithoutColors(&buffer, entry.Message)
		buffer.WriteByte('\n')
	}
	return buffer.Bytes()
}

func writeWithoutColors(buffer *bytes.Buffer, message string) {
	start := 0
	for index := 0; index < len(message); {
		if message[index] != '\x1b' || index+1 >= len(message) || message[index+1] != '[' {
			index++
			continue
		}
		end := index + 2
		for end < len(message) && message[end] != 'm' {
			end++
		}
		if end >= len(message) {
			break
		}
		buffer.WriteString(message[start:index])
		index = end + 1
		start = index
	}
	buffer.WriteString(message[start:])
}

// oomProfileDisabledNotice fires once per process when a report is written into a build whose linked
// runtime startup policy disabled heap sampling.
//
// The shipped Apple policy now links `memprofilerate=0`, so `heap` and `allocs` are written and are
// ALWAYS EMPTY. That is a deliberate trade, not a bug, and the one place it must not be silent is the
// moment a post-mortem is produced: a reader who opens an empty heap profile has to be able to find
// out why, without knowing which GODEBUG the framework was linked with.
var oomProfileDisabledNotice sync.Once

func writeOOMProfile(filePath string, name string) {
	if runtime.MemProfileRate == 0 {
		oomProfileDisabledNotice.Do(func() {
			log.StdLogger().Warn("heap sampling is disabled at process start (linked runtime startup policy), " +
				"so the OOM report's heap and allocs profiles are empty by design; a diagnostic build with " +
				"memprofilerate=inherit records them")
		})
	}
	err := oomprofile.WriteFile(filePath, name)
	if err != nil {
		return
	}
	chownReport(filePath)
}

func PromoteOOMDraft() {
	reportsPath := filepath.Join(sWorkingPath, oomkiller.ReportsDirectoryName)
	before := reportDirectoryNames(reportsPath)
	oomkiller.PromoteDraft(sWorkingPath, acceptOOMDraft)
	pruneOOMReportsAfterPromotion(reportsPath, before)
}

func PromoteOOMDraftAt(workingPath string) {
	reportsPath := filepath.Join(workingPath, oomkiller.ReportsDirectoryName)
	before := reportDirectoryNames(reportsPath)
	oomkiller.PromoteDraft(workingPath, acceptOOMDraft)
	// OOM reports carry a heap dump and six pprof profiles, so this is the archive where the
	// size bound does the real work. The just-promoted report is protected explicitly, not by
	// mtime: its directory name (and mtime) comes from the draft, so another older archive can
	// be newer by clock. The draft directory is untouched - it is live state, not an archive.
	pruneOOMReportsAfterPromotion(reportsPath, before)
}

// pruneOOMReportsAfterPromotion passes the just-promoted archive as keepPath. It may be over the
// soft 64 MiB directory budget on its own (retained heap dumps/profiles), and the size loop would
// otherwise delete it after removing the older candidates. When no promotion happened the newest
// archive is kept instead; the other report types keep their previous callers/policy.
func pruneOOMReportsAfterPromotion(reportsPath string, before map[string]struct{}) {
	keepPath := newReportPath(reportsPath, before)
	if keepPath == "" {
		keepPath = newestReportPath(reportsPath)
	}
	pruneReports(reportsPath, keepPath, time.Now().UTC())
}
