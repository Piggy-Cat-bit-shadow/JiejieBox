package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/sagernet/sing-box/experimental/desktop"
	"github.com/sagernet/sing-box/service/powerreport"

	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	powerReportsDirectoryName = "power_reports"
	powerTimelineFileName     = "timeline.jsonl"
	powerEventsFileName       = "events.jsonl"

	powerReportFileContentLimit = 1024 * 1024

	// powerReportCompletionMarkerFileName mirrors service/powerreport's
	// completionMarkerFileName ("report.complete"). It is a recorder completeness proof, not a
	// profile: the UI must not show it as an unreadable extra file.
	powerReportCompletionMarkerFileName = "report.complete"

	// powerReportStatusFileName is a preview/export annotation generated for an incomplete
	// archive or a quarantined draft. It is never written into the live archive or into a
	// powerreport draft, and it is not a replacement completeness proof.
	powerReportStatusFileName = "report.status.json"
)

type powerReportStatusDocument struct {
	Name                string `json:"name"`
	Complete            bool   `json:"complete"`
	HasCompletionMarker bool   `json:"hasCompletionMarker"`
	InQuarantine        bool   `json:"inQuarantine"`
	State               string `json:"state"`
	Message             string `json:"message,omitempty"`
}

type powerReportPreviewMarker struct {
	Truncated     bool   `json:"truncated"`
	LimitBytes    int64  `json:"limitBytes"`
	TotalBytes    int64  `json:"totalBytes"`
	HeadBytes     int    `json:"headBytes"`
	TailStartByte int64  `json:"tailStartByte"`
	TailBytes     int    `json:"tailBytes"`
	OmittedBytes  int64  `json:"omittedBytes"`
	Message       string `json:"message"`
}

// File order follows the client convention:
// sing-box-for-apple Library/Shared/PowerReportManager.swift (availableFiles).
var powerReportLeadingFileOrder = []string{metadataFileName, configSnapshotFileName, powerTimelineFileName, powerEventsFileName, goLogFileName}

func (s *desktopService) ListPowerReports(ctx context.Context, empty *emptypb.Empty) (*OOMReportList, error) {
	reportsDirectory, userID, err := s.daemon.reportCaller(ctx, powerReportsDirectoryName)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(reportsDirectory)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		entries = nil
	}
	reports := make([]*OOMReportEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || powerreport.IsQuarantinedDraftName(entry.Name()) {
			continue
		}
		fullPath := filepath.Join(reportsDirectory, entry.Name())
		if !reportOwnedBy(fullPath, userID) {
			continue
		}
		reports = append(reports, &OOMReportEntry{
			Name:       entry.Name(),
			RecordedAt: desktop.ReadReportInfo(os.DirFS(fullPath), "startedAt").Timestamp,
			IsRead:     reportIsRead(fullPath),
		})
	}
	quarantinedEntries, err := os.ReadDir(filepath.Dir(reportsDirectory))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range quarantinedEntries {
		if !entry.IsDir() || !powerreport.IsQuarantinedDraftName(entry.Name()) {
			continue
		}
		fullPath := filepath.Join(filepath.Dir(reportsDirectory), entry.Name())
		reports = append(reports, &OOMReportEntry{
			Name:       entry.Name(),
			RecordedAt: desktop.ReadReportInfo(os.DirFS(fullPath), "startedAt").Timestamp,
			IsRead:     reportIsRead(fullPath),
		})
	}
	sort.Slice(reports, func(i, j int) bool {
		if reports[i].RecordedAt != reports[j].RecordedAt {
			return reports[i].RecordedAt > reports[j].RecordedAt
		}
		return reports[i].Name > reports[j].Name
	})
	return &OOMReportList{Reports: reports}, nil
}

func (s *desktopService) ReadPowerReport(ctx context.Context, request *OOMReportRequest) (*OOMReportContent, error) {
	reportsDirectory, userID, err := s.daemon.reportCaller(ctx, powerReportsDirectoryName)
	if err != nil {
		return nil, err
	}
	fullPath, err := powerReportPathForUser(reportsDirectory, request.Name, userID)
	if err != nil {
		return nil, err
	}
	statusContent, hasStatus, err := powerReportStatusFor(fullPath, request.Name)
	if err != nil {
		return nil, err
	}
	files := make([]*OOMReportFile, 0, len(powerReportLeadingFileOrder)+1)
	if hasStatus {
		files = append(files, &OOMReportFile{
			Name:    powerReportStatusFileName,
			Content: statusContent,
		})
	}
	for _, fileName := range powerReportLeadingFileOrder {
		content, readError := readPowerReportPreview(filepath.Join(fullPath, fileName), powerReportFileContentLimit)
		if readError != nil {
			if os.IsNotExist(readError) {
				continue
			}
			return nil, readError
		}
		files = append(files, &OOMReportFile{
			Name:    fileName,
			Content: content,
		})
	}
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, err
	}
	profileNames := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !isPowerReportProfileFile(name) {
			continue
		}
		profileNames = append(profileNames, name)
	}
	sort.Strings(profileNames)
	for _, name := range profileNames {
		files = append(files, &OOMReportFile{
			Name:      name,
			IsProfile: true,
		})
	}
	return &OOMReportContent{Files: files}, nil
}

// isPowerReportProfileFile says whether a regular file in an archived report is one of the
// profile attachments the reader should list. The leading text files have their own listing, and
// the completeness marker is recorder metadata rather than a profile.
func isPowerReportProfileFile(name string) bool {
	if strings.HasPrefix(name, ".") || name == powerReportCompletionMarkerFileName {
		return false
	}
	return !slices.Contains(powerReportLeadingFileOrder, name)
}

func powerReportPathForUser(reportsDirectory string, name string, userID string) (string, error) {
	if !powerreport.IsQuarantinedDraftName(name) {
		return reportPathForUser(reportsDirectory, name, userID)
	}
	// Recovery keeps quarantined drafts beside power_reports, inside the authenticated user's
	// working directory and outside the canonical archive namespace. They have no .owner marker
	// because they never reached the archive, but the authenticated per-user parent is their
	// ownership boundary. reportPath performs the local-name and directory checks.
	fullPath, err := reportPath(filepath.Dir(reportsDirectory), name)
	if err != nil {
		return "", err
	}
	return fullPath, nil
}

func powerReportHasCompletionMarker(fullPath string) bool {
	info, err := os.Stat(filepath.Join(fullPath, powerReportCompletionMarkerFileName))
	return err == nil && info.Mode().IsRegular()
}

// powerReportStatusFor derives the annotation from the actual completion marker, not from the
// directory name or its location. A canonical power_reports directory missing the marker is
// also reported as incomplete, and a quarantined draft is never presented as a complete report
// merely because some files survived. Complete canonical archives need no extra annotation.
func powerReportStatusFor(fullPath string, name string) ([]byte, bool, error) {
	complete := powerReportHasCompletionMarker(fullPath)
	quarantined := powerreport.IsQuarantinedDraftName(name)
	if complete && !quarantined {
		return nil, false, nil
	}
	document := powerReportStatusDocument{
		Name:                name,
		Complete:            complete,
		HasCompletionMarker: complete,
		InQuarantine:        quarantined,
	}
	switch {
	case quarantined && !complete:
		document.State = "incompleteDraft"
		document.Message = "recording is incomplete: no report.complete marker; preserved data is a trusted prefix only"
	case quarantined:
		document.State = "unarchivedComplete"
		document.Message = "recording is complete but its canonical archive could not be created"
	default:
		document.State = "missingCompletionMarker"
		document.Message = "report directory has no report.complete marker"
	}
	content, err := json.Marshal(document)
	if err != nil {
		return nil, false, err
	}
	return append(content, '\n'), true, nil
}

// readPowerReportPreview returns a bounded, explicitly truncated preview. For a large JSONL
// file it keeps complete lines from the beginning (including the startup baseline) and complete
// lines from the end (including the latest events), with an explicit JSON marker object between
// them. If the file fits, its bytes are returned unchanged. The full export reads the original
// file again; a preview never writes to the report.
func readPowerReportPreview(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	if info.Size() <= limit {
		return io.ReadAll(io.LimitReader(file, limit))
	}
	totalBytes := info.Size()
	headBudget := limit / 4
	head := make([]byte, headBudget)
	if _, err = io.ReadFull(file, head); err != nil {
		return nil, err
	}
	if newline := bytes.LastIndexByte(head, '\n'); newline >= 0 {
		head = head[:newline+1]
	} else {
		head = nil
	}
	// Reserve room for the structured marker. The omitted amount is always explicit, so this is
	// a bounded window, never a claim that the complete file was shown.
	tailBudget := limit - int64(len(head)) - 1024
	if tailBudget <= 0 || tailBudget > totalBytes {
		return nil, os.ErrInvalid
	}
	tailStart := totalBytes - tailBudget
	if _, err = file.Seek(tailStart, io.SeekStart); err != nil {
		return nil, err
	}
	tail := make([]byte, tailBudget)
	if _, err = io.ReadFull(file, tail); err != nil {
		return nil, err
	}
	if tailStart > 0 {
		if newline := bytes.IndexByte(tail, '\n'); newline >= 0 {
			tailStart += int64(newline + 1)
			tail = tail[newline+1:]
		} else {
			tailStart = totalBytes
			tail = nil
		}
	}
	marker := powerReportPreviewMarker{
		Truncated:     true,
		LimitBytes:    limit,
		TotalBytes:    totalBytes,
		HeadBytes:     len(head),
		TailStartByte: tailStart,
		TailBytes:     len(tail),
		OmittedBytes:  totalBytes - int64(len(head)) - int64(len(tail)),
		Message:       "preview truncated: startup head and latest tail only; export the report for the complete file",
	}
	markerLine, err := json.Marshal(struct {
		Marker powerReportPreviewMarker `json:"_powerReportPreview"`
	}{Marker: marker})
	if err != nil {
		return nil, err
	}
	markerLine = append(markerLine, '\n')
	if int64(len(head)+len(markerLine)+len(tail)) > limit {
		return nil, os.ErrInvalid
	}
	content := make([]byte, 0, len(head)+len(markerLine)+len(tail))
	content = append(content, head...)
	content = append(content, markerLine...)
	content = append(content, tail...)
	return content, nil
}

func (s *desktopService) MarkPowerReportRead(ctx context.Context, request *OOMReportRequest) (*emptypb.Empty, error) {
	reportsDirectory, userID, err := s.daemon.reportCaller(ctx, powerReportsDirectoryName)
	if err != nil {
		return nil, err
	}
	fullPath, err := powerReportPathForUser(reportsDirectory, request.Name, userID)
	if err != nil {
		return nil, err
	}
	err = os.WriteFile(filepath.Join(fullPath, readMarkerFileName), nil, 0o600)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *desktopService) ExportPowerReport(ctx context.Context, request *OOMReportExportRequest) (*CrashReportArchive, error) {
	reportsDirectory, userID, err := s.daemon.reportCaller(ctx, powerReportsDirectoryName)
	if err != nil {
		return nil, err
	}
	fullPath, err := powerReportPathForUser(reportsDirectory, request.Name, userID)
	if err != nil {
		return nil, err
	}
	statusContent, hasStatus, err := powerReportStatusFor(fullPath, request.Name)
	if err != nil {
		return nil, err
	}
	var extraFiles map[string][]byte
	if hasStatus {
		extraFiles = map[string][]byte{powerReportStatusFileName: statusContent}
	}
	return exportReportArchiveAt(reportsDirectory, fullPath, request.Name,
		request.WithConfiguration, request.WithLog, request.Encrypt, extraFiles)
}

func (s *desktopService) DeletePowerReport(ctx context.Context, request *OOMReportRequest) (*emptypb.Empty, error) {
	reportsDirectory, userID, err := s.daemon.reportCaller(ctx, powerReportsDirectoryName)
	if err != nil {
		return nil, err
	}
	fullPath, err := powerReportPathForUser(reportsDirectory, request.Name, userID)
	if err != nil {
		return nil, err
	}
	err = os.RemoveAll(fullPath)
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

func (s *desktopService) DeleteAllPowerReports(ctx context.Context, empty *emptypb.Empty) (*emptypb.Empty, error) {
	reportsDirectory, userID, err := s.daemon.reportCaller(ctx, powerReportsDirectoryName)
	if err != nil {
		return nil, err
	}
	err = deleteReportsForUser(reportsDirectory, userID)
	if err != nil {
		return nil, err
	}
	err = deleteQuarantinedPowerReports(filepath.Dir(reportsDirectory))
	if err != nil {
		return nil, err
	}
	return &emptypb.Empty{}, nil
}

// deleteQuarantinedPowerReports is reachable only for the authenticated user's working
// directory, which already bounds ownership. It deliberately does not touch power_draft: an
// active or not-yet-recovered draft is evidence and is owned by recorder recovery.
func deleteQuarantinedPowerReports(userDirectory string) error {
	entries, err := os.ReadDir(userDirectory)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !powerreport.IsQuarantinedDraftName(entry.Name()) {
			continue
		}
		if err = os.RemoveAll(filepath.Join(userDirectory, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}
