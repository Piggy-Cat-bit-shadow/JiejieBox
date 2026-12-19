//go:build with_quic

package http

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/stretchr/testify/require"
)

// TestRetiredH3GeometryReportCannotArmNewNetworkEpoch is the deterministic regression for the
// interleaving where a late geometry-failure report from an H3 stream on a RETIRED connection lands
// after ResetConnections has started the next network epoch.
//
// The old shape checked "is this still ClientConn X?" and released http3ClientImpl.access BEFORE
// invoking the outer verdict callback. ResetConnections could then take that lock, retire X, bump
// the epoch and clear the H3 verdict, after which the paused old callback ran, took a NEW
// beginHTTP3Attempt sequence number, and armed broken=5s/backoff=5s on the new epoch. The fix runs
// the callback inside the same http3ClientImpl.access critical section that ResetConnection takes,
// so a reset either happens before the report (and the connection check rejects it) or after the
// report (and resetHTTP3Verdict clears what the report recorded) — never in between.
func TestRetiredH3GeometryReportCannotArmNewNetworkEpoch(t *testing.T) {
	server := startOwnedPathServer(t)
	host, portText, err := net.SplitHostPort(server.address)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	httpClient, err := NewClientWithTLS(context.Background(), logger.NOP(), &connectedUDPDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		ClientOptions{Version: 3})
	require.NoError(t, err)
	t.Cleanup(func() { _ = httpClient.Close() })

	openCtx, cancelOpen := context.WithTimeout(context.Background(), 5*time.Second)
	tunnel, tunnelTransport, err := httpClient.OpenTunnelWithInfo(openCtx, "connect-ip", "/")
	cancelOpen()
	require.NoError(t, err)
	require.Equal(t, TunnelTransportHTTP3, tunnelTransport)
	stream, isStream := tunnel.(DatagramStream)
	require.True(t, isStream)
	defer stream.Close()
	reporter, isReporter := stream.(interface{ ReportDatagramGeometryFailure() })
	require.True(t, isReporter)

	impl, isImpl := httpClient.http3.(*http3ClientImpl)
	require.True(t, isImpl)
	startEpoch := httpClient.HTTP3Verdict().NetworkEpoch

	// Pause the old connection's report AFTER its "is this still current?" check but BEFORE the
	// outer verdict callback runs. This is exactly the window the old implementation exposed.
	impl.access.Lock()
	originalHandler := impl.onTunnelGeometryFailure
	require.NotNil(t, originalHandler,
		"NewClient must register the geometry-failure feedback callback in the H3 carrier")
	entered := make(chan struct{})
	release := make(chan struct{})
	impl.onTunnelGeometryFailure = func() {
		close(entered)
		<-release
		originalHandler()
	}
	impl.access.Unlock()

	reportDone := make(chan struct{})
	go func() {
		reporter.ReportDatagramGeometryFailure()
		close(reportDone)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the old connection's geometry report never reached its callback")
	}

	// Start the network transition while the old report is paused. With the lock held across the
	// callback this reset cannot finish yet; the old implementation let it finish immediately and
	// clear the verdict before the report ran.
	resetDone := make(chan struct{})
	go func() {
		httpClient.ResetConnections()
		close(resetDone)
	}()
	select {
	case <-resetDone:
		t.Log("reset completed while old report was paused (old unlocked implementation)")
	case <-time.After(150 * time.Millisecond):
		// Expected with the fix: ResetConnection is waiting for the old report's critical section.
	}
	close(release)
	select {
	case <-resetDone:
	case <-time.After(5 * time.Second):
		t.Fatal("ResetConnections did not finish after the old report was released")
	}
	select {
	case <-reportDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the old connection's geometry report did not finish")
	}

	verdict := httpClient.HTTP3Verdict()
	require.Equal(t, startEpoch+1, verdict.NetworkEpoch)
	require.True(t, verdict.BrokenUntil.IsZero(),
		"a late geometry report from the retired connection must not arm a verdict on the new epoch; brokenUntil=%v backoff=%v",
		verdict.BrokenUntil, verdict.Backoff)
	require.Zero(t, verdict.Backoff,
		"the retired connection's report must not advance the new epoch's backoff ladder")
	require.True(t, httpClient.http3Available(),
		"the stale report must not force the new epoch to skip H3 and take the H2 fallback branch")

	// Restore the production callback and prove the new epoch still works normally: H3 is not
	// skipped (the primary H2-fallback selection is intact), and a genuine report from the NEW
	// connection still arms its own verdict.
	impl.access.Lock()
	impl.onTunnelGeometryFailure = originalHandler
	impl.access.Unlock()

	openCtx2, cancelOpen2 := context.WithTimeout(context.Background(), 5*time.Second)
	tunnel2, transport2, err := httpClient.OpenTunnelWithInfo(openCtx2, "connect-ip", "/")
	cancelOpen2()
	require.NoError(t, err, "the new epoch must still be able to open a fresh H3 connection")
	require.Equal(t, TunnelTransportHTTP3, transport2)
	stream2, isStream2 := tunnel2.(DatagramStream)
	require.True(t, isStream2)
	defer stream2.Close()
	reporter2, isReporter2 := stream2.(interface{ ReportDatagramGeometryFailure() })
	require.True(t, isReporter2)

	reporter2.ReportDatagramGeometryFailure()
	armed := httpClient.HTTP3Verdict()
	require.Equal(t, startEpoch+1, armed.NetworkEpoch)
	require.False(t, armed.BrokenUntil.IsZero(),
		"a genuine geometry failure from the new connection must still arm the carrier verdict")
	require.Positive(t, armed.Backoff)
	require.False(t, httpClient.http3Available(),
		"a genuine new-epoch geometry failure must still make the next setup use the H2 fallback")

	httpClient.ResetConnections()
	cleared := httpClient.HTTP3Verdict()
	require.Equal(t, startEpoch+2, cleared.NetworkEpoch)
	require.True(t, cleared.BrokenUntil.IsZero(),
		"the next network transition must still clear the verdict armed by the new connection")
	require.Zero(t, cleared.Backoff)
}
