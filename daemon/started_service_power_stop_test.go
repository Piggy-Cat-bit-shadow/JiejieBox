package daemon

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func startPowerReportForTest(t *testing.T, ctx context.Context) (string, *powerreport.Manager) {
	t.Helper()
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
	return basePath, manager
}

// StopPowerReport archives the running recording and leaves the rest of the service alone: the
// tunnel is not touched, and the archived report is readable before the call returns.
func TestStopPowerReportArchivesWhileTheTunnelKeepsRunning(t *testing.T) {
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	basePath, manager := startPowerReportForTest(t, ctx)
	started := &StartedService{ctx: ctx}

	_, err := started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)

	// The archive exists and carries the v2 document.
	reportsRoot := filepath.Join(basePath, powerreport.ReportsDirectoryName)
	entries, err := os.ReadDir(reportsRoot)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	_, err = os.Stat(filepath.Join(reportsRoot, entries[0].Name(), "metadata.json"))
	require.NoError(t, err)

	// A stopped recorder is a different state from a failed stop: the second call must say so.
	_, err = started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.Error(t, err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.Nil(t, manager.Recorder())
}

// No power service at all is a capability question, not a failure of the tunnel.
func TestStopPowerReportWithoutAServiceIsUnavailable(t *testing.T) {
	ctx := service.ContextWithRegistry(context.Background(), service.NewRegistry())
	started := &StartedService{ctx: ctx}
	_, err := started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.Error(t, err)
	require.Equal(t, codes.Unavailable, status.Code(err))
}

// A service built without a context (unit fixtures) must answer, not panic.
func TestStopPowerReportWithoutContextIsUnavailable(t *testing.T) {
	started := &StartedService{}
	_, err := started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.Error(t, err)
	require.Equal(t, codes.Unavailable, status.Code(err))
}
