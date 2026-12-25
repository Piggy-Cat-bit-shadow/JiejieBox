package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// D21-R: boxdd reads and exports without holding the recorder lock. A real Manager/Recorder Close
// (including its file finalization, metadata and delayed profile write) therefore overlaps the
// report list, preview and export paths. The completed archive and the quarantined incomplete
// draft must stay readable with their true states and byte-exact contents throughout the close,
// and the report the recorder then archives must itself export as a complete readable ZIP.
func TestDCPowerReportCloseConcurrentWithReadAndExport(t *testing.T) {
	ctx, userPath, reportsPath, service := dcPowerReportService(t)
	oldName := "2026-12-25T09-00-00"
	oldTimeline := "{\"marker\":\"old-complete-head\"}\n{\"marker\":\"old-complete-tail\"}\n"
	dcWritePowerReport(t, filepath.Join(reportsPath, oldName), true, oldTimeline)
	quarantineName := "power_draft.incomplete-20261225T090500"
	quarantineTimeline := "{\"marker\":\"quarantine-prefix\"}\n"
	dcWritePowerReport(t, filepath.Join(userPath, quarantineName), false, quarantineTimeline)

	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath:         userPath,
		SampleInterval:   2 * time.Millisecond,
		FlushInterval:    5 * time.Millisecond,
		FallbackInterval: 5 * time.Millisecond,
		GateInterval:     time.Hour,
		// The production callback writes profiles at Close. A short deliberate delay makes the
		// finalization window large enough that the readers really overlap it.
		ProfileCallback: func(path string) {
			time.Sleep(150 * time.Millisecond)
		},
	}))
	require.True(t, manager.RecordMemoryCheckpoint(powerreport.MemoryCheckpoint{
		Name: "close-concurrent-checkpoint", ActionID: "close-concurrent-action", Generation: "close-concurrent-generation", Urgent: true,
	}))
	require.True(t, manager.EnqueueMemoryDiagnostic(powerreport.MemoryDiagnosticEvent{
		Kind: "oom.reclaim", ActionID: "close-concurrent-action", Generation: "close-concurrent-generation",
		Payload: map[string]any{"marker": "close-concurrent-diagnostic"}, Urgent: true,
	}))
	require.Eventually(t, func() bool {
		_, err := service.ListPowerReports(ctx, &emptypb.Empty{})
		return err == nil
	}, 3*time.Second, 5*time.Millisecond)

	closeResult := make(chan error, 1)
	go func() { closeResult <- manager.Close() }()
	newArchived := ""
	reads, exports, lists := 0, 0, 0
	deadline := time.Now().Add(15 * time.Second)
	for {
		select {
		case err := <-closeResult:
			require.NoError(t, err)
			goto closed
		default:
		}
		require.True(t, time.Now().Before(deadline), "the concurrent reader did not finish within the deadline")
		list, err := service.ListPowerReports(ctx, &emptypb.Empty{})
		require.NoError(t, err, "listing reports must not fail while a recorder closes")
		lists++
		listed := make(map[string]bool, len(list.Reports))
		for _, report := range list.Reports {
			listed[report.Name] = true
			if report.Name != oldName && report.Name != quarantineName {
				newArchived = report.Name
			}
		}
		require.True(t, listed[oldName], "the completed archive disappeared during Close")
		require.True(t, listed[quarantineName], "the quarantined incomplete draft disappeared during Close")

		for _, name := range []string{oldName, quarantineName} {
			content, err := service.ReadPowerReport(ctx, &OOMReportRequest{Name: name})
			require.NoErrorf(t, err, "preview of %s failed while a recorder closed", name)
			reads++
			if name == quarantineName {
				status := dcDecodeStatus(t, dcFindReportFile(t, content, dcPowerReportStatusName).Content)
				require.Equal(t, false, status["complete"], "the quarantined draft must keep its incomplete state during Close")
				require.Equal(t, "incompleteDraft", status["state"])
				require.Contains(t, string(dcFindReportFile(t, content, powerTimelineFileName).Content), "quarantine-prefix")
			} else {
				require.Equal(t, oldTimeline, string(dcFindReportFile(t, content, powerTimelineFileName).Content))
			}
			archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{Name: name, Encrypt: false})
			require.NoErrorf(t, err, "export of %s failed while a recorder closed", name)
			zipFiles := dcReadZipFiles(t, archive.Data)
			exports++
			if name == quarantineName {
				require.Equal(t, quarantineTimeline, string(zipFiles[quarantineName+"/"+powerTimelineFileName]))
				require.NotContains(t, zipFiles, quarantineName+"/"+powerReportCompletionMarkerFileName)
				status := dcDecodeStatus(t, zipFiles[quarantineName+"/"+dcPowerReportStatusName])
				require.Equal(t, false, status["complete"])
			} else {
				require.Equal(t, oldTimeline, string(zipFiles[oldName+"/"+powerTimelineFileName]))
				require.Contains(t, zipFiles, oldName+"/"+powerReportCompletionMarkerFileName)
			}
		}
	}
closed:
	finalList, err := service.ListPowerReports(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	for _, report := range finalList.Reports {
		if report.Name != oldName && report.Name != quarantineName {
			newArchived = report.Name
		}
	}
	require.NotEmpty(t, newArchived, "the list must expose the newly archived report after Close")
	require.Greater(t, reads, 0, "the reader must actually have previewed during Close")
	require.Greater(t, exports, 0, "the reader must actually have exported during Close")
	t.Logf("readers ran during Close: %d previews, %d exports, %d lists", reads, exports, lists)

	content, err := service.ReadPowerReport(ctx, &OOMReportRequest{Name: newArchived})
	require.NoError(t, err)
	require.NotNil(t, dcFindReportFile(t, content, powerTimelineFileName))
	require.NotNil(t, dcFindReportFile(t, content, metadataFileName))
	archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{Name: newArchived, Encrypt: false})
	require.NoError(t, err)
	zipFiles := dcReadZipFiles(t, archive.Data)
	require.Contains(t, zipFiles, newArchived+"/"+powerReportCompletionMarkerFileName)
	require.Contains(t, zipFiles, newArchived+"/"+powerTimelineFileName)
	require.NotContains(t, zipFiles, newArchived+"/"+powerReportStatusFileName,
		"a complete archive must not get an incomplete annotation")
	events := string(zipFiles[newArchived+"/"+powerEventsFileName])
	require.Contains(t, events, "close-concurrent-checkpoint")
	require.Contains(t, events, "close-concurrent-diagnostic")
	require.Contains(t, events, "report-start")
}
