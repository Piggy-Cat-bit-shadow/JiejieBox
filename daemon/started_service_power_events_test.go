package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The close-all action must leave an auditable pair of events in the power report: the request and
// the end of the synchronous traversal, correlated by one operation ID, without a tracker to count
// and without an OOM policy to ask.
func TestCloseAllConnectionsRecordsPowerEvents(t *testing.T) {
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	basePath := t.TempDir()
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath:         basePath,
		Logger:           log.NewNOPFactory().Logger(),
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	}))
	service.MustRegister[*powerreport.Manager](ctx, manager)

	started := &StartedService{ctx: ctx}
	started.serviceAccess.Lock()
	started.setInstanceLocked(&Instance{ctx: ctx})
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)

	require.NoError(t, manager.Close())

	eventsPath := newestPowerEventsPath(t, basePath)
	events := readPowerEvents(t, eventsPath)
	var requested, traversal map[string]any
	for _, event := range events {
		switch event["t"] {
		case "close-all-requested":
			requested = event
		case "close-all-traversal":
			traversal = event
		}
	}
	require.NotNil(t, requested, "the request half was not recorded: %v", events)
	require.NotNil(t, traversal, "the traversal half was not recorded: %v", events)

	operationID, _ := requested["operationId"].(string)
	require.NotEmpty(t, operationID)
	require.Equal(t, operationID, traversal["operationId"],
		"both halves must share one operation ID")

	requestedID, _ := requested["eventId"].(float64)
	traversalID, _ := traversal["eventId"].(float64)
	require.Greater(t, traversalID, requestedID, "the traversal must be ordered after the request")

	// No tracker and no OOM service in this fixture: the counts and the acceptance must be absent,
	// never zero.
	require.NotContains(t, requested, "connectionsBefore")
	require.NotContains(t, traversal, "connectionsAfter")
	require.NotContains(t, traversal, "reclaimAccepted")
}

func newestPowerEventsPath(t *testing.T, basePath string) string {
	t.Helper()
	reportsRoot := filepath.Join(basePath, powerreport.ReportsDirectoryName)
	entries, err := os.ReadDir(reportsRoot)
	require.NoError(t, err)
	require.NotEmpty(t, entries, "closing the recorder must archive one report")
	return filepath.Join(reportsRoot, entries[len(entries)-1].Name(), "events.jsonl")
}

func readPowerEvents(t *testing.T, path string) []map[string]any {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	var events []map[string]any
	for _, line := range splitJSONLines(string(content)) {
		var event map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &event))
		events = append(events, event)
	}
	return events
}

func splitJSONLines(content string) []string {
	var lines []string
	start := 0
	for index := 0; index < len(content); index++ {
		if content[index] != '\n' {
			continue
		}
		if index > start {
			lines = append(lines, content[start:index])
		}
		start = index + 1
	}
	if start < len(content) {
		lines = append(lines, content[start:])
	}
	return lines
}
