package trusttunnel

// P3-T03: the health_check option's actual effect at the client boundary.
//
// The option is a bool on ClientOptions with no default: disabled unless explicitly enabled. When
// enabled and the reused session has been silent for more than healthCheckThrottle, the next
// demand sends CONNECT _check before its real CONNECT; a recent server receipt (or a recent check)
// suppresses the probe and a successful check refreshes the same receive watermark. Writes and
// activity are the client's own doing and do not make a silent session look alive.

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// recordingAuthoritySession is a scripted sessionConn that answers every CONNECT 200 and records
// the authority of each roundTrip in order (so a _check probe is directly observable).
type recordingAuthoritySession struct {
	access      sync.Mutex
	authorities []string
	aliveOK     atomic.Bool
	closed      atomic.Bool
	roundTrips  atomic.Int32
}

func newRecordingAuthoritySession() *recordingAuthoritySession {
	session := &recordingAuthoritySession{}
	session.aliveOK.Store(true)
	return session
}

func (s *recordingAuthoritySession) roundTrip(_ context.Context, authority string, _ http.Header, _ bool) (*rawStream, error) {
	s.access.Lock()
	s.authorities = append(s.authorities, authority)
	s.access.Unlock()
	s.roundTrips.Add(1)
	return okRawStream(), nil
}

func (s *recordingAuthoritySession) alive() bool  { return s.aliveOK.Load() && !s.closed.Load() }
func (s *recordingAuthoritySession) close() error { s.closed.Store(true); return nil }

func (s *recordingAuthoritySession) recorded() []string {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]string(nil), s.authorities...)
}

func newClientWithHealthCheckSession(t *testing.T, protocol string, healthCheck bool, session *recordingAuthoritySession) *Client {
	t.Helper()
	_, clientTLS := newTestTLS(t)
	client, err := NewClient(ClientOptions{
		Dialer:      &testDialer{},
		Server:      M.ParseSocksaddr("127.0.0.1:1"),
		TLSConfig:   clientTLS,
		Protocol:    protocol,
		HealthCheck: healthCheck,
		Username:    testUsername,
		Password:    testPassword,
		AppName:     "health-check",
	})
	require.NoError(t, err)
	client.dialSession = func(context.Context) (sessionConn, error) { return session, nil }
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func currentClientSession(client *Client) *clientSession {
	client.access.Lock()
	defer client.access.Unlock()
	return client.session
}

func TestHealthCheckSendsProbeOnlyWhenEnabledAndSilent(t *testing.T) {
	for _, protocol := range clientProtocols() {
		for _, enabled := range []bool{false, true} {
			protocol, enabled := protocol, enabled
			name := protocol + "/health_check_off"
			if enabled {
				name = protocol + "/health_check_on"
			}
			t.Run(name, func(t *testing.T) {
				session := newRecordingAuthoritySession()
				client := newClientWithHealthCheckSession(t, protocol, enabled, session)
				ctx := testContext(t)
				target := fallbackDestination.String()

				// A fresh session never sends _check: the CONNECT itself is the first exchange.
				first, err := client.DialContext(ctx, fallbackDestination)
				require.NoError(t, err)
				require.NoError(t, first.Close())
				require.Equal(t, []string{target}, session.recorded())

				// Reused while recent: the throttle suppresses the probe even when enabled.
				second, err := client.DialContext(ctx, fallbackDestination)
				require.NoError(t, err)
				require.NoError(t, second.Close())
				require.Equal(t, []string{target, target}, session.recorded())

				// Age the receive/check watermark beyond the throttle. A recent write/activity is the
				// client's own doing and does not count as proof that the server is alive.
				current := currentClientSession(client)
				require.NotNil(t, current)
				past := time.Now().Add(-2 * healthCheckThrottle).UnixNano()
				client.access.Lock()
				current.received.Store(past)
				current.checked.Store(past)
				current.activity.Store(time.Now().UnixNano())
				client.access.Unlock()
				require.True(t, current.checkDue(), "a silent session with recent local activity is due a check")

				third, err := client.DialContext(ctx, fallbackDestination)
				require.NoError(t, err)
				require.NoError(t, third.Close())
				if enabled {
					require.Equal(t, []string{target, target, AuthorityCheck, target}, session.recorded(),
						"health_check: true did not send CONNECT _check before the silent reused session's CONNECT")
					require.False(t, current.checkDue(), "a successful _check did not refresh the receive watermark")
				} else {
					require.Equal(t, []string{target, target, target}, session.recorded(),
						"health_check off (the default) sent a _check probe")
				}
				require.Same(t, current, currentClientSession(client), "the checked session was replaced")
				require.EqualValues(t, int32(len(session.recorded())), session.roundTrips.Load())
			})
		}
	}
}

// TestHealthCheckRecentReceiptSuppressesProbe is the other side of the throttle: a server receipt
// (not a client write) within healthCheckThrottle is enough to suppress the probe even when the
// check was never sent.
func TestHealthCheckRecentReceiptSuppressesProbe(t *testing.T) {
	session := newRecordingAuthoritySession()
	client := newClientWithHealthCheckSession(t, ProtocolHTTP2, true, session)
	ctx := testContext(t)
	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	current := currentClientSession(client)
	past := time.Now().Add(-2 * healthCheckThrottle).UnixNano()
	client.access.Lock()
	current.checked.Store(past)
	client.access.Unlock()
	// The response to the first CONNECT refreshed received; only checked is old.
	require.False(t, current.checkDue(), "a recent server receipt must suppress the _check probe")

	second, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, second.Close())
	require.Equal(t, []string{fallbackDestination.String(), fallbackDestination.String()}, session.recorded())
}
