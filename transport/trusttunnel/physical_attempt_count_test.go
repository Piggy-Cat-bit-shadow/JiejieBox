//go:build with_trusttunnel && with_quic

package trusttunnel

// H3-05, the half that was missing: how many times the client PHYSICALLY dials QUIC.
//
// The budget chain was already pinned - `TestFallbackBoundsTheHTTP3AttemptAndStillOpensHTTP2` proves the
// attempt is bounded, `TestFallbackHonoursAShorterCreationDeadline` proves the caller's remaining time
// caps it. Neither says how many attempts actually leave the socket, and "bounded" and "one" are not
// the same claim: a retry inside the window, or a second demand while the verdict is open, would keep
// both tests green while multiplying the cost the fallback exists to avoid.
//
// QUICDialHook is the production seam that observes exactly that (`Begin` per attempt), so the count
// here is the client's own. The window shape under test:
//
//  1. black-holed UDP: the first demand pays exactly ONE attempt and lands on HTTP/2;
//  2. a second demand inside the cooldown pays ZERO - the verdict is open;
//  3. after the cooldown with UDP restored, exactly ONE more attempt, which succeeds.

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// countingDialAttempts is shared by every attempt so the test can assert a total, not a per-attempt fact.
type countingDialAttempts struct {
	mutex sync.Mutex
	begun int
}

func (a *countingDialAttempts) count() int {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	return a.begun
}

func (a *countingDialAttempts) begin(ctx context.Context) QUICDialAttempt {
	a.mutex.Lock()
	a.begun++
	a.mutex.Unlock()
	return &countingDialAttempt{ctx: ctx}
}

type countingDialAttempt struct {
	ctx context.Context
}

func (a *countingDialAttempt) Context() context.Context { return a.ctx }
func (a *countingDialAttempt) Dialed(net.Conn)          {}
func (a *countingDialAttempt) Done(error) bool          { return false }

// countingQUICDialHook records one count per attempt the client begins.
type countingQUICDialHook struct {
	attempts *countingDialAttempts
}

func (h *countingQUICDialHook) Begin(ctx context.Context) QUICDialAttempt {
	return h.attempts.begin(ctx)
}

func TestThePhysicalHTTP3AttemptCountIsOnePerCordonWindow(t *testing.T) {
	node := startDualProtocolTestServer(t)
	relay := startTestRelay(t, node.address) // blackhole is armed at start
	attempts := &countingDialAttempts{}

	client, err := NewClient(ClientOptions{
		Dialer:       relay,
		Server:       relay.addr,
		TLSConfig:    node.client.Clone(),
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		QUICDialHook: &countingQUICDialHook{attempts: attempts},
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "physical-attempt-count",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	// The budget stays at the shipped figure: the point is that a real QUIC attempt is paid for.
	client.h3Budget = relayBlackholeBudget
	cooldown := 400 * time.Millisecond
	client.h3Cooldown = cooldown

	ctx := testContext(t)
	echo := startEchoServer(t)

	// 1. The first demand pays ONE attempt, loses it, and is served over HTTP/2.
	first, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	require.Equal(t, 1, attempts.count(), "one demand must cost exactly one physical HTTP/3 attempt")
	require.True(t, fallbackSessionOf(client), "the payload session is the fallback's HTTP/2 one")
	echoRoundTrip(t, first, 4096)
	require.NoError(t, first.Close())

	// 2. Inside the cooldown a new demand must not dial QUIC at all: the verdict is already open.
	client.RetireSuspect()
	before := attempts.count()
	second, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	require.Equal(t, before, attempts.count(),
		"a demand inside the cooldown must not add a physical HTTP/3 attempt")
	echoRoundTrip(t, second, 4096)
	require.NoError(t, second.Close())

	// 3. After the cooldown with the UDP path restored, exactly one more attempt - and it wins.
	relay.setBlackhole(false)
	time.Sleep(cooldown + 150*time.Millisecond)
	before = attempts.count()
	third, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	require.Equal(t, before+1, attempts.count(),
		"recovery must cost exactly one more physical HTTP/3 attempt, not a retry loop")
	require.True(t, http3SessionOf(client), "the recovered session is a real HTTP/3 one")
	echoRoundTrip(t, third, 4096)
	require.NoError(t, third.Close())
}
