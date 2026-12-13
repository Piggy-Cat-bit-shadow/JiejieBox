//go:build with_quic

package http

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// The configuration half of the H3 -> H2 fallback.
//
// `tls.alpn` is the list of protocols THIS client offers. Empty means "derive per version": the
// TCP dialer gets h2 + http/1.1 and the QUIC configuration gets h3. An explicit list is used on
// both sides, so `alpn: ["h3"]` leaves the TCP side with nothing it could negotiate. The client
// keeps that constraint (widening it would change what goes on the wire against an explicit
// configuration) and reports why the fallback cannot exist, instead of surfacing the server's
// no_application_protocol alert from a handshake that could never have succeeded.

func TestTCPFallbackDiagnosticSelection(t *testing.T) {
	cases := []struct {
		name      string
		tls       option.OutboundTLSOptions
		isDefault bool
		want      bool
	}{
		{"empty alpn is derived per version", option.OutboundTLSOptions{Enabled: true}, true, false},
		{"explicit h3 only", option.OutboundTLSOptions{Enabled: true, ALPN: []string{"h3"}}, false, true},
		{"explicit h3 + h2", option.OutboundTLSOptions{Enabled: true, ALPN: []string{"h3", "h2"}}, false, false},
		{"explicit h3 + http/1.1", option.OutboundTLSOptions{Enabled: true, ALPN: []string{"h3", "http/1.1"}}, false, false},
		{"explicit h2 only", option.OutboundTLSOptions{Enabled: true, ALPN: []string{"h2"}}, false, false},
		{"tls disabled", option.OutboundTLSOptions{}, false, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			diagnostic := tcpFallbackDiagnostic(testCase.tls, testCase.isDefault)
			require.Equal(t, testCase.want, diagnostic != "", "diagnostic: %q", diagnostic)
			if testCase.want {
				require.Contains(t, diagnostic, "tls.alpn")
			}
		})
	}
}

// newALPNTestClient goes through the production constructor, so the ALPN defaulting under test is
// the real one and not a re-implementation in the test.
func newALPNTestClient(t *testing.T, alpn []string, outboundDialer *recordingDialer) *Client {
	t.Helper()
	client, err := NewClientWithTLS(context.Background(), logger.NOP(), outboundDialer,
		option.ServerOptions{Server: "127.0.0.1", ServerPort: 1},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true, ALPN: alpn},
		ClientOptions{Version: 3})
	require.NoError(t, err)
	return client
}

// TestH3OnlyALPNReportsTheUnavailableTCPFallback is the finding.
//
// The H3 attempt fails (blackholed UDP) and the client is about to try TCP, where the configured
// ALPN list offers nothing the server can select. Before this change the caller received a TLS
// error from that attempt; the error now names the configuration that makes the fallback
// impossible, and no TCP handshake is started for it.
func TestH3OnlyALPNReportsTheUnavailableTCPFallback(t *testing.T) {
	previous := http3EstablishTimeout
	http3EstablishTimeout = 20 * time.Millisecond
	t.Cleanup(func() { http3EstablishTimeout = previous })

	outboundDialer := &recordingDialer{err: errTestNoConn}
	client := newALPNTestClient(t, []string{"h3"}, outboundDialer)
	client.http3 = &hangingHTTP3Client{}

	_, err := client.DialContext(context.Background(), "tcp", M.ParseSocksaddr("127.0.0.1:443"))
	require.ErrorContains(t, err, "TCP fallback is unavailable")
	require.ErrorContains(t, err, "tls.alpn")
	require.Zero(t, outboundDialer.calls,
		"no TCP handshake may be started when the configuration cannot negotiate one")
}

// TestDerivedALPNStillFallsBack is the positive control: the diagnostic must not fire, and must not
// stop the fallback, for the configuration a normal user has (no explicit tls.alpn).
func TestDerivedALPNStillFallsBack(t *testing.T) {
	previous := http3EstablishTimeout
	http3EstablishTimeout = 20 * time.Millisecond
	t.Cleanup(func() { http3EstablishTimeout = previous })

	outboundDialer := &recordingDialer{err: errTestNoConn}
	client := newALPNTestClient(t, nil, outboundDialer)
	client.http3 = &hangingHTTP3Client{}

	_, err := client.DialContext(context.Background(), "tcp", M.ParseSocksaddr("127.0.0.1:443"))
	require.Error(t, err)
	require.NotContains(t, err.Error(), "TCP fallback is unavailable")
	require.NotZero(t, outboundDialer.calls,
		"an empty tls.alpn must still reach the TCP fallback")
}

// TestAHangingH3DialIsBoundedToHalfTheCallerBudget is the counter-example for the H3 budget, at the layer the change
// lives in.
//
// The defect: a QUIC handshake that never completes consumes the caller's whole deadline, so the TCP fallback the caller
// configured has no time left to run. The bound is inside the HTTP/3 client's own dial, so the test drives that dial with
// a connector that never returns and a 300 ms caller deadline: the dial must come back at about half of it.
func TestAHangingH3DialIsBoundedToHalfTheCallerBudget(t *testing.T) {
	client := &http3ClientImpl{
		fallbackAvailable: true,
		connectCandidate: func(ctx context.Context, address netip.Addr) (net.Conn, *quic.Conn, error) {
			<-ctx.Done()
			return nil, nil, ctx.Err()
		},
	}

	const budget = 300 * time.Millisecond
	deadlineContext, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	started := time.Now()
	_, _, err := client.dialConn(deadlineContext, 0)
	elapsed := time.Since(started)

	require.Error(t, err)
	require.Less(t, elapsed, budget,
		"the H3 dial must end before the caller's deadline (elapsed %v)", elapsed.Round(time.Millisecond))
	require.Greater(t, elapsed, budget/4,
		"the dial must be bounded to half the budget, not cancelled immediately (elapsed %v)", elapsed.Round(time.Millisecond))
	t.Logf("hanging H3 dial under a %v budget returned after %v", budget, elapsed.Round(time.Millisecond))
}

// TestALongBudgetKeepsTheExistingH3Window is R74's first boundary: halving the window itself would break a configuration
// that was working. With a 10 s caller budget and a 3 s establish window, the attempt must end at the window (3 s), not at
// 1.5 s.
func TestALongBudgetKeepsTheExistingH3Window(t *testing.T) {
	previous := http3EstablishTimeout
	http3EstablishTimeout = 3 * time.Second
	t.Cleanup(func() { http3EstablishTimeout = previous })

	client := &http3ClientImpl{
		fallbackAvailable: true,
		connectCandidate: func(ctx context.Context, address netip.Addr) (net.Conn, *quic.Conn, error) {
			<-ctx.Done()
			return nil, nil, ctx.Err()
		},
	}

	deadlineContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	started := time.Now()
	_, _, err := client.dialConn(deadlineContext, 0)
	elapsed := time.Since(started)
	require.Error(t, err)
	require.Greater(t, elapsed, 2*time.Second,
		"the existing 3 s window must not be halved by the fallback reserve (elapsed %v)", elapsed.Round(time.Millisecond))
	require.Less(t, elapsed, 5*time.Second, "the attempt must not run past its own window (elapsed %v)",
		elapsed.Round(time.Millisecond))
	t.Logf("10 s budget with a 3 s window returned after %v", elapsed.Round(time.Millisecond))
}

// TestAnH3OnlyClientReservesNothing is R74's second boundary: with `tls.alpn=["h3"]` no fallback exists, so shortening the
// QUIC attempt only makes a working configuration fail sooner.
func TestAnH3OnlyClientReservesNothing(t *testing.T) {
	previous := http3EstablishTimeout
	http3EstablishTimeout = time.Hour
	t.Cleanup(func() { http3EstablishTimeout = previous })

	client := &http3ClientImpl{
		fallbackAvailable: false,
		connectCandidate: func(ctx context.Context, address netip.Addr) (net.Conn, *quic.Conn, error) {
			<-ctx.Done()
			return nil, nil, ctx.Err()
		},
	}

	const budget = 300 * time.Millisecond
	deadlineContext, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	started := time.Now()
	_, _, err := client.dialConn(deadlineContext, 0)
	elapsed := time.Since(started)
	require.Error(t, err)
	require.Greater(t, elapsed, budget/2,
		"an h3-only client must be allowed to use the whole budget (elapsed %v)", elapsed.Round(time.Millisecond))
	t.Logf("h3-only client under a %v budget returned after %v", budget, elapsed.Round(time.Millisecond))
}
