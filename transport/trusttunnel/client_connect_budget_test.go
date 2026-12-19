package trusttunnel

// P3-T03: the two CONNECT establishment budgets, observed through the context the carrier's
// roundTrip actually receives.
//
//   - a fresh session (or a reused one whose receive watermark is recent) gives a CONNECT the full
//     connectEstablishBudget (~15 s, the stack's request-phase bound);
//   - a reused session silent past staleWindow gives the stale probe only staleConnectBudget (~3 s)
//     so an idle NAT/sleep death costs seconds, not the caller's whole deadline;
//   - the receive watermark is what counts: a recent Write/activity (the client's own doing) does
//     not refresh it, so the session is still stale.
//
// The numeric values are read from the deadline of the roundTrip context without waiting for the
// timers: the recording session answers immediately and records how much time it was granted.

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

type budgetRecordingSession struct {
	access  sync.Mutex
	budgets []time.Duration
	aliveOK atomic.Bool
	closed  atomic.Bool
}

func newBudgetRecordingSession() *budgetRecordingSession {
	session := &budgetRecordingSession{}
	session.aliveOK.Store(true)
	return session
}

func (s *budgetRecordingSession) roundTrip(ctx context.Context, _ string, _ http.Header, _ bool) (*rawStream, error) {
	remaining := time.Duration(-1)
	if deadline, ok := ctx.Deadline(); ok {
		remaining = time.Until(deadline)
	}
	s.access.Lock()
	s.budgets = append(s.budgets, remaining)
	s.access.Unlock()
	return okRawStream(), nil
}

func (s *budgetRecordingSession) alive() bool  { return s.aliveOK.Load() && !s.closed.Load() }
func (s *budgetRecordingSession) close() error { s.closed.Store(true); return nil }

func (s *budgetRecordingSession) recorded() []time.Duration {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]time.Duration(nil), s.budgets...)
}

func TestConnectEstablishBudgetFreshVersusStale(t *testing.T) {
	require.Equal(t, 15*time.Second, connectEstablishBudget)
	require.Equal(t, 3*time.Second, staleConnectBudget)

	session := newBudgetRecordingSession()
	_, clientTLS := newTestTLS(t)
	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    M.ParseSocksaddr("127.0.0.1:1"),
		TLSConfig: clientTLS,
		Protocol:  ProtocolHTTP2,
		Username:  testUsername,
		Password:  testPassword,
		AppName:   "budget",
	})
	require.NoError(t, err)
	client.dialSession = func(context.Context) (sessionConn, error) { return session, nil }
	t.Cleanup(func() { _ = client.Close() })
	ctx := testContext(t) // 20 s deadline, wider than both budgets

	// 1. A fresh session: the full fresh budget.
	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, first.Close())
	budgets := session.recorded()
	require.Len(t, budgets, 1)
	require.Greater(t, budgets[0], 10*time.Second, "a fresh session's CONNECT was bounded like a stale probe: %v", budgets[0])
	require.LessOrEqual(t, budgets[0], connectEstablishBudget)

	// 2. Reused with a recent receive watermark: still the full fresh budget.
	second, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, second.Close())
	budgets = session.recorded()
	require.Len(t, budgets, 2)
	require.Greater(t, budgets[1], 10*time.Second, "a recently-receiving reused session lost the fresh budget: %v", budgets[1])

	// 3. Reused, receive watermark older than staleWindow, but activity/write watermark recent:
	// activity does not prove the peer is alive, so this is a stale probe with the short budget.
	current := currentClientSession(client)
	require.NotNil(t, current)
	client.access.Lock()
	current.received.Store(time.Now().Add(-client.staleWindow - time.Second).UnixNano())
	current.activity.Store(time.Now().UnixNano())
	client.access.Unlock()
	stale, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, stale.Close())
	budgets = session.recorded()
	require.Len(t, budgets, 3)
	require.Less(t, budgets[2], 5*time.Second, "a stale session got the fresh budget: %v", budgets[2])
	require.Greater(t, budgets[2], staleConnectBudget-time.Second, "the stale probe budget is not ~3 s: %v", budgets[2])
	require.LessOrEqual(t, budgets[2], staleConnectBudget)

	// 4. Once the server has answered again the receive watermark is fresh: the full budget
	// returns even though activity is old.
	client.access.Lock()
	current.activity.Store(time.Now().Add(-time.Hour).UnixNano())
	client.access.Unlock()
	freshAgain, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, freshAgain.Close())
	budgets = session.recorded()
	require.Len(t, budgets, 4)
	require.Greater(t, budgets[3], 10*time.Second, "a server answer did not restore the fresh budget: %v", budgets[3])
}

// TestConnectBudgetLetsACloseCallerDeadlineWin pins the context handoff only: when the caller's
// remaining time is tighter than the budget the roundTrip context is the caller's own (so its
// expiry is classified as the caller's cancellation, not carrier silence, in the separate
// classification tests). Here it checks the granted deadline is the caller's, not 15 s.
func TestConnectBudgetLetsACloseCallerDeadlineWin(t *testing.T) {
	session := newBudgetRecordingSession()
	_, clientTLS := newTestTLS(t)
	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    M.ParseSocksaddr("127.0.0.1:1"),
		TLSConfig: clientTLS,
		Protocol:  ProtocolHTTP2,
		Username:  testUsername,
		Password:  testPassword,
		AppName:   "budget-caller",
	})
	require.NoError(t, err)
	client.dialSession = func(context.Context) (sessionConn, error) { return session, nil }
	t.Cleanup(func() { _ = client.Close() })

	short, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, err := client.DialContext(short, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	budgets := session.recorded()
	require.Len(t, budgets, 1)
	require.LessOrEqual(t, budgets[0], 2*time.Second, "the caller's tighter deadline was extended: %v", budgets[0])
	require.Greater(t, budgets[0], time.Second)
}
