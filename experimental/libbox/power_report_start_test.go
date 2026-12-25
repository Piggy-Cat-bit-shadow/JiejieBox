package libbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/stretchr/testify/require"
)

// The production options builder must classify a recorder started through
// PowerReportOptions from the live StartedService. This uses a real Box built by
// StartOrReloadService (not a fabricated Instance) and archives its report-start checkpoint.
func TestPowerReportOptionsRecordsMidSessionStartFromLiveInstance(t *testing.T) {
	started, _ := newPlatformEventsTestService(t, platformEventsConfig)
	require.NotNil(t, started.Instance(), "the service is already running before the report is enabled")
	options := PowerReportOptions(started)
	require.Equal(t, powerreport.StartClassificationMidSession, options.StartClassification)
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(options))
	t.Cleanup(func() { _ = manager.Close() })
	require.NoError(t, manager.Close())

	archives, err := os.ReadDir(filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	events, err := os.ReadFile(filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName, archives[0].Name(), "events.jsonl"))
	require.NoError(t, err)
	require.Contains(t, string(events), `"checkpoint":"report-start"`)
	require.Contains(t, string(events), `"startClassification":"mid-session-existing-instance"`)
	require.False(t, strings.Contains(string(events), `"startClassification":"cold-service-start"`))
}
