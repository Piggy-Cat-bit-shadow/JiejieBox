package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/service/powerreport"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	dcPowerReportUserID       = "dc-power-report-user"
	dcPreviewMarkerKey        = "_powerReportPreview"
	dcPowerReportStatusName   = "report.status.json"
	dcPowerReportCompleteName = "report.complete"
)

func dcPowerReportService(t *testing.T) (context.Context, string, string, *desktopService) {
	t.Helper()
	ownerTestWorkingDirectory(t, dcPowerReportUserID)
	userPath := userWorkingDirectory(dcPowerReportUserID)
	require.NoError(t, os.MkdirAll(userPath, 0o700))
	return contextWithPeer(dcPowerReportUserID), userPath,
		filepath.Join(userPath, powerReportsDirectoryName), &desktopService{daemon: &Daemon{}}
}

func dcWritePowerReport(t *testing.T, reportPath string, complete bool, timeline string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(reportPath, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(reportPath, metadataFileName),
		[]byte(`{"startedAt":"2026-12-25T10:00:00Z"}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportPath, powerTimelineFileName), []byte(timeline), 0o600))
	if complete {
		require.NoError(t, os.WriteFile(filepath.Join(reportPath, powerReportCompletionMarkerFileName),
			[]byte("2026-12-25T10:05:00Z"), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(reportPath, ownerMarkerFileName),
		[]byte(dcPowerReportUserID+"\n"), 0o600))
}

func dcFindReportFile(t *testing.T, content *OOMReportContent, name string) *OOMReportFile {
	t.Helper()
	for _, file := range content.Files {
		if file.Name == name {
			return file
		}
	}
	t.Fatalf("report preview has no %q file; files=%v", name, dcReportFileNames(content.Files))
	return nil
}

func dcReportFileNames(files []*OOMReportFile) []string {
	result := make([]string, 0, len(files))
	for _, file := range files {
		result = append(result, file.Name)
	}
	return result
}

func dcReadZipFiles(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	files := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		stream, openErr := file.Open()
		require.NoError(t, openErr)
		content, readErr := io.ReadAll(stream)
		require.NoError(t, readErr)
		require.NoError(t, stream.Close())
		files[file.Name] = content
	}
	return files
}

func dcDecodeStatus(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var status map[string]any
	require.NoError(t, json.Unmarshal(content, &status))
	return status
}

func dcPreviewMarker(t *testing.T, content []byte) map[string]any {
	t.Helper()
	for _, line := range bytes.Split(content, []byte("\n")) {
		if !bytes.Contains(line, []byte(`"`+dcPreviewMarkerKey+`"`)) {
			continue
		}
		var document map[string]any
		require.NoError(t, json.Unmarshal(line, &document))
		marker, ok := document[dcPreviewMarkerKey].(map[string]any)
		require.True(t, ok, "the preview marker must be a structured object: %s", line)
		return marker
	}
	t.Fatalf("preview has no explicit %q truncation marker", dcPreviewMarkerKey)
	return nil
}

func TestDCPowerReportPreviewRetainsHeadAndTailWithExplicitTruncation(t *testing.T) {
	ctx, _, reportsPath, service := dcPowerReportService(t)
	first := `{"t":"2026-12-25T10:00:00Z","marker":"first-visible-baseline"}` + "\n"
	last := `{"t":"2026-12-25T10:05:00Z","marker":"last-visible-event"}` + "\n"
	var timeline strings.Builder
	timeline.WriteString(first)
	for index := 0; timeline.Len() < int(powerReportFileContentLimit)+4096; index++ {
		fmt.Fprintf(&timeline, `{"marker":"filler-%05d","pad":"%s"}`+"\n", index, strings.Repeat("x", 96))
	}
	timeline.WriteString(last)
	totalBytes := timeline.Len()
	require.Greater(t, totalBytes, int(powerReportFileContentLimit))
	reportName := "2026-12-25T10-00-00"
	dcWritePowerReport(t, filepath.Join(reportsPath, reportName), true, timeline.String())

	content, err := service.ReadPowerReport(ctx, &OOMReportRequest{Name: reportName})
	require.NoError(t, err)
	preview := dcFindReportFile(t, content, powerTimelineFileName).Content
	t.Run("bounded", func(t *testing.T) {
		require.LessOrEqual(t, len(preview), int(powerReportFileContentLimit),
			"an explicitly marked preview must remain bounded by the 1 MiB limit")
	})
	t.Run("keeps-startup-head", func(t *testing.T) {
		require.True(t, bytes.Contains(preview, []byte("first-visible-baseline")),
			"the preview dropped the startup baseline at the head of timeline.jsonl")
	})
	t.Run("keeps-newest-tail", func(t *testing.T) {
		require.True(t, bytes.Contains(preview, []byte("last-visible-event")),
			"the preview lost the newest tail event")
	})
	t.Run("complete-json-records", func(t *testing.T) {
		for lineNumber, line := range bytes.Split(preview, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			var row map[string]any
			require.NoErrorf(t, json.Unmarshal(line, &row),
				"preview line %d is not a complete JSON record: %q", lineNumber+1, line)
		}
	})
	t.Run("explicit-marker", func(t *testing.T) {
		marker := dcPreviewMarker(t, preview)
		require.Equal(t, true, marker["truncated"])
		require.EqualValues(t, totalBytes, marker["totalBytes"])
		require.Greater(t, marker["omittedBytes"], float64(0))
		require.Greater(t, marker["headBytes"], float64(0))
		require.Greater(t, marker["tailBytes"], float64(0))
	})
}

func TestDCPowerReportExposesQuarantinedIncompleteDraft(t *testing.T) {
	ctx, userPath, _, service := dcPowerReportService(t)
	draftPath := filepath.Join(userPath, powerreport.DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, metadataFileName),
		[]byte(`{"startedAt":"2026-12-25T10:00:00Z"}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, powerTimelineFileName),
		[]byte("{\"marker\":\"unfinished-pre-crash-tail\"}\n"), 0o600))

	require.NoError(t, powerreport.RecoverStaleDraft(userPath))
	quarantinedName := ""
	entries, err := os.ReadDir(userPath)
	require.NoError(t, err)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "power_draft.incomplete-") {
			quarantinedName = entry.Name()
			break
		}
	}
	require.NotEmpty(t, quarantinedName, "the incomplete draft was not quarantined: %v", entries)

	list, err := service.ListPowerReports(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	require.Len(t, list.Reports, 1, "the quarantined incomplete draft is invisible in the Desktop report list")
	require.Equal(t, quarantinedName, list.Reports[0].Name)

	content, err := service.ReadPowerReport(ctx, &OOMReportRequest{Name: quarantinedName})
	require.NoError(t, err, "the quarantined incomplete draft cannot be previewed")
	statusFile := dcFindReportFile(t, content, dcPowerReportStatusName)
	status := dcDecodeStatus(t, statusFile.Content)
	require.Equal(t, false, status["complete"])
	require.Equal(t, false, status["hasCompletionMarker"])
	timeline := dcFindReportFile(t, content, powerTimelineFileName)
	require.Contains(t, string(timeline.Content), "unfinished-pre-crash-tail")
	for _, file := range content.Files {
		require.NotEqual(t, powerReportCompletionMarkerFileName, file.Name,
			"a quarantined draft must not present report.complete as evidence")
	}

	archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{Name: quarantinedName})
	require.NoError(t, err, "the quarantined incomplete draft cannot be exported")
	zipFiles := dcReadZipFiles(t, archive.Data)
	require.Contains(t, zipFiles, quarantinedName+"/"+dcPowerReportStatusName)
	status = dcDecodeStatus(t, zipFiles[quarantinedName+"/"+dcPowerReportStatusName])
	require.Equal(t, false, status["complete"])
	require.Contains(t, zipFiles, quarantinedName+"/"+powerTimelineFileName)
	require.NotContains(t, zipFiles, quarantinedName+"/"+powerReportCompletionMarkerFileName)

	_, err = service.DeletePowerReport(ctx, &OOMReportRequest{Name: quarantinedName})
	require.NoError(t, err, "the quarantined incomplete draft cannot be deleted through the report API")
	_, statErr := os.Stat(filepath.Join(userPath, quarantinedName))
	require.True(t, os.IsNotExist(statErr), "the deleted quarantined draft still exists")
}

func TestDCPowerReportStatusIsDerivedFromCompletionMarker(t *testing.T) {
	ctx, _, reportsPath, service := dcPowerReportService(t)
	reportName := "2026-12-25T10-10-00"
	dcWritePowerReport(t, filepath.Join(reportsPath, reportName), false, "{\"marker\":\"missing-marker\"}\n")

	content, err := service.ReadPowerReport(ctx, &OOMReportRequest{Name: reportName})
	require.NoError(t, err)
	statusFile := dcFindReportFile(t, content, dcPowerReportStatusName)
	status := dcDecodeStatus(t, statusFile.Content)
	require.Equal(t, false, status["complete"],
		"a report directory without report.complete was presented as complete just because its name is in power_reports")
	require.Equal(t, false, status["hasCompletionMarker"])

	archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{Name: reportName})
	require.NoError(t, err)
	zipFiles := dcReadZipFiles(t, archive.Data)
	require.Contains(t, zipFiles, reportName+"/"+dcPowerReportStatusName)
	require.NotContains(t, zipFiles, reportName+"/"+powerReportCompletionMarkerFileName)
}

func TestDCPowerReportExposesUnarchivedCompleteDraft(t *testing.T) {
	ctx, userPath, _, service := dcPowerReportService(t)
	unarchivedName := "power_draft.unarchived-20261225T102000"
	dcWritePowerReport(t, filepath.Join(userPath, unarchivedName), true, "{\"marker\":\"complete-but-unarchived\"}\n")

	list, err := service.ListPowerReports(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	require.Len(t, list.Reports, 1)
	require.Equal(t, unarchivedName, list.Reports[0].Name)

	content, err := service.ReadPowerReport(ctx, &OOMReportRequest{Name: unarchivedName})
	require.NoError(t, err)
	status := dcDecodeStatus(t, dcFindReportFile(t, content, dcPowerReportStatusName).Content)
	require.Equal(t, true, status["complete"])
	require.Equal(t, true, status["hasCompletionMarker"])
	require.Equal(t, "unarchivedComplete", status["state"])

	archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{Name: unarchivedName})
	require.NoError(t, err)
	zipFiles := dcReadZipFiles(t, archive.Data)
	require.Contains(t, zipFiles, unarchivedName+"/"+powerReportCompletionMarkerFileName)
	require.Contains(t, zipFiles, unarchivedName+"/"+dcPowerReportStatusName)
	require.NotContains(t, zipFiles, unarchivedName+"/"+ownerMarkerFileName)
}

func TestDCPowerReportDeleteAllIncludesQuarantinedDrafts(t *testing.T) {
	ctx, userPath, reportsPath, service := dcPowerReportService(t)
	completeName := "2026-12-25T10-00-00"
	dcWritePowerReport(t, filepath.Join(reportsPath, completeName), true, "{}\n")
	quarantinedName := "power_draft.incomplete-20261225T100000"
	dcWritePowerReport(t, filepath.Join(userPath, quarantinedName), false, "{}\n")

	_, err := service.DeleteAllPowerReports(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(reportsPath, completeName))
	require.True(t, os.IsNotExist(statErr), "the complete archived report was not deleted")
	_, statErr = os.Stat(filepath.Join(userPath, quarantinedName))
	require.True(t, os.IsNotExist(statErr), "Delete All left the quarantined incomplete draft behind")
}

func TestDCPowerReportExportHonorsPrivacyAndReadsBackFullZip(t *testing.T) {
	ctx, _, reportsPath, service := dcPowerReportService(t)
	reportName := "2026-12-25T10-20-00"
	reportPath := filepath.Join(reportsPath, reportName)
	timeline := "{\"marker\":\"start\"}\n" + strings.Repeat("{\"marker\":\"filler\"}\n", 1000) +
		"{\"marker\":\"end\"}\n"
	dcWritePowerReport(t, reportPath, true, timeline)
	configurationPath := filepath.Join(reportPath, configSnapshotFileName)
	logPath := filepath.Join(reportPath, goLogFileName)
	require.NoError(t, os.WriteFile(configurationPath, []byte(`{"password":"DC_CONFIG_SECRET"}`), 0o600))
	require.NoError(t, os.WriteFile(logPath, []byte("DC_LOG_SECRET\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(reportPath, readMarkerFileName), nil, 0o600))
	// Removal failures must not turn an opt-out into a silent disclosure. Read-only files in the
	// source archive are a controlled filesystem fault for the filter.
	require.NoError(t, os.Chmod(configurationPath, 0o444))
	require.NoError(t, os.Chmod(logPath, 0o444))
	t.Cleanup(func() {
		_ = os.Chmod(configurationPath, 0o600)
		_ = os.Chmod(logPath, 0o600)
	})

	archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{
		Name: reportName, WithConfiguration: false, WithLog: false, Encrypt: false,
	})
	require.NoError(t, err)
	files := dcReadZipFiles(t, archive.Data)
	require.NotContains(t, files, reportName+"/"+configSnapshotFileName)
	require.NotContains(t, files, reportName+"/"+goLogFileName)
	require.NotContains(t, files, reportName+"/"+ownerMarkerFileName)
	require.NotContains(t, files, reportName+"/"+readMarkerFileName)
	require.Contains(t, files, reportName+"/"+powerReportCompletionMarkerFileName)
	for name, data := range files {
		require.NotContains(t, string(data), "DC_CONFIG_SECRET", "configuration secret leaked in %s", name)
		require.NotContains(t, string(data), "DC_LOG_SECRET", "log secret leaked in %s", name)
	}
	require.Equal(t, timeline, string(files[reportName+"/"+powerTimelineFileName]),
		"the export must contain the complete timeline, not the bounded preview")

	withAll, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{
		Name: reportName, WithConfiguration: true, WithLog: true, Encrypt: false,
	})
	require.NoError(t, err)
	files = dcReadZipFiles(t, withAll.Data)
	require.Equal(t, `{"password":"DC_CONFIG_SECRET"}`, string(files[reportName+"/"+configSnapshotFileName]))
	require.Equal(t, "DC_LOG_SECRET\n", string(files[reportName+"/"+goLogFileName]))
}

func TestDCPowerReportLargeExportIsCompleteReadableZip(t *testing.T) {
	ctx, _, reportsPath, service := dcPowerReportService(t)
	reportName := "2026-12-25T10-30-00"
	reportPath := filepath.Join(reportsPath, reportName)
	dcWritePowerReport(t, reportPath, true, "{\"marker\":\"large-head\"}\n{\"marker\":\"large-tail\"}\n")
	payload := make([]byte, 6*1024*1024)
	_, err := rand.Read(payload)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(reportPath, "goroutine.pb"), payload, 0o600))
	archive, err := service.ExportPowerReport(ctx, &OOMReportExportRequest{Name: reportName})
	require.NoError(t, err)
	require.Greater(t, len(archive.Data), 6*1024*1024,
		"the incompressible large attachment must survive the archive round trip")
	files := dcReadZipFiles(t, archive.Data)
	require.Equal(t, payload, files[reportName+"/goroutine.pb"])
	require.Equal(t, "{\"marker\":\"large-head\"}\n{\"marker\":\"large-tail\"}\n",
		string(files[reportName+"/"+powerTimelineFileName]))
	require.Contains(t, files, reportName+"/"+powerReportCompletionMarkerFileName)
}
