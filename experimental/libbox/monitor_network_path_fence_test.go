package libbox

// A closed monitor must not keep writing the shared power-report network path.
//
// The default interface and the power-report network path are both process-shared state owned by
// whichever monitor is current. Close already fences UpdateDefaultInterface, but UpdateNetworkPath
// used the same monitor with no closed check: a callback that was already in the platform's
// callback path when a reload closed this monitor could overwrite the path the live monitor just
// published. The recorder outlives the per-Box monitor because it belongs to the CommandServer.

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func TestAClosedMonitorCannotOverwriteThePowerReportNetworkPath(t *testing.T) {
	basePath := t.TempDir()
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath:         basePath,
		Logger:           logger.NOP(),
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	}))

	wrapper := &platformInterfaceWrapper{powerManager: manager}
	live := &platformDefaultInterfaceMonitor{
		platformInterfaceWrapper: wrapper,
		logger:                   logger.NOP(),
	}
	stale := &platformDefaultInterfaceMonitor{
		platformInterfaceWrapper: wrapper,
		logger:                   logger.NOP(),
	}

	live.UpdateNetworkPath("path-live")

	// The shape Close uses before the platform teardown runs.
	stale.defaultInterfaceAccess.Lock()
	stale.closed = true
	stale.defaultInterfaceAccess.Unlock()

	// A late platform callback for the closed monitor.
	stale.UpdateNetworkPath("path-stale")

	require.NoError(t, manager.Close())

	reports, err := os.ReadDir(filepath.Join(basePath, powerreport.ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, reports, 1, "the completed report must be archived exactly once")
	events, err := os.ReadFile(filepath.Join(
		basePath, powerreport.ReportsDirectoryName, reports[0].Name(), "events.jsonl"))
	require.NoError(t, err)
	content := string(events)
	require.Contains(t, content, "path-live", "the live monitor's report event must be present")
	require.NotContains(t, content, "path-stale",
		"a late callback from a closed monitor must not write the shared recorder")
}

type monitorRacePlatform struct {
	PlatformInterface
}

func (p *monitorRacePlatform) GetInterfaces() ([]NetworkInterface, error) {
	return []NetworkInterface{{
		Index:     3,
		Name:      "wlan0",
		Addresses: []string{"192.0.2.2/24"},
	}}, nil
}

// The shared flags are read by NetworkInterfaces under defaultInterfaceAccess. A delivery must
// write them under the same lock and behind the closed fence, or it races with the reader and a
// Close can land between the entry check and the shared recorder/flag writes.
func TestPlatformMonitorFlagsRaceFreeWithNetworkInterfaces(t *testing.T) {
	manager := &orderingNetworkManager{finder: &staticInterfaceFinder{interfaces: []control.Interface{
		{Index: 3, Name: "wlan0"},
	}}}
	wrapper := &platformInterfaceWrapper{
		iif:            &monitorRacePlatform{},
		networkManager: manager,
	}
	monitor := &platformDefaultInterfaceMonitor{
		platformInterfaceWrapper: wrapper,
		logger:                   logger.NOP(),
	}

	const iterations = 500
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)
	errs := make(chan error, 1)
	go func() {
		defer waitGroup.Done()
		for index := 0; index < iterations; index++ {
			monitor.UpdateDefaultInterface("", -1, index%2 == 0, index%3 == 0)
		}
	}()
	go func() {
		defer waitGroup.Done()
		for index := 0; index < iterations; index++ {
			if _, err := wrapper.NetworkInterfaces(); err != nil {
				select {
				case errs <- err:
				default:
				}
				return
			}
		}
	}()
	waitGroup.Wait()
	select {
	case err := <-errs:
		require.NoError(t, err)
	default:
	}
}
