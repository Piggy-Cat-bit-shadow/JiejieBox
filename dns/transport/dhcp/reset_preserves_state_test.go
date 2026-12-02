package dhcp

// A network change must not throw away DHCP servers that are still valid.
//
// # The defect
//
// `Reset` - what a default-interface change triggers - cleared the saved state unconditionally, so
// every network change forced a full DHCP re-fetch. The servers do not become wrong because the
// interface came up in a different order; only their connections are stale.
//
// Shutdown is now a separate `close()`: it releases the state, because after shutdown there is
// nothing left to keep it for. That split is what makes "preserve on reset" safe.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"

	mDNS "github.com/miekg/dns"

	"github.com/stretchr/testify/require"
)

// resetRecorder is the minimum adapter.DNSTransport: enough to observe whether Reset was called.
type resetRecorder struct {
	resets int
}

func (r *resetRecorder) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (r *resetRecorder) Type() string                                   { return "stub" }
func (r *resetRecorder) Tag() string                                    { return "stub" }
func (r *resetRecorder) Dependencies() []string                         { return nil }
func (r *resetRecorder) Reset()                                         { r.resets++ }
func (r *resetRecorder) Exchange(context.Context, *mDNS.Msg) (*mDNS.Msg, error) {
	return nil, nil
}
func (r *resetRecorder) ExchangeAsync(context.Context, *mDNS.Msg, func(*mDNS.Msg, error)) {}

func TestResetKeepsAValidStateAndRenewsItsConnections(t *testing.T) {
	recorder := &resetRecorder{}
	state := &transportState{updatedAt: time.Now(), serverTransports: []adapter.DNSTransport{recorder}}
	transport := &Transport{}
	transport.savedState.Store(state)

	transport.Reset()

	require.Same(t, state, transport.savedState.Load(),
		"a valid state must survive a network change; clearing it forced a full re-fetch per change")
	require.Equal(t, 1, recorder.resets,
		"the server transports must be asked for fresh connections, since only their connections are stale")
}

func TestResetDoesNotKeepAStateWhoseLastFetchFailed(t *testing.T) {
	recorder := &resetRecorder{}
	state := &transportState{
		updatedAt:        time.Now(),
		lastError:        E.New("previous fetch failed"),
		serverTransports: []adapter.DNSTransport{recorder},
	}
	transport := &Transport{}
	transport.savedState.Store(state)

	// Hold the refresh lock for the whole call: this test is about which branch Reset chooses, and a
	// zero-value Transport has no lifecycle context, so letting the forced refresh start would only
	// exercise the fetch instead. With the lock held, startRefresh0 returns at TryLock.
	transport.refreshAccess.Lock()
	transport.Reset()
	transport.refreshAccess.Unlock()

	require.Equal(t, 0, recorder.resets,
		"a state whose last fetch failed is not worth renewing; it must be re-fetched instead")
	require.Same(t, state, transport.savedState.Load(),
		"Reset no longer clears the state at all - clearing is close()'s job")
}

func TestCloseReleasesTheState(t *testing.T) {
	transport := &Transport{}
	transport.savedState.Store(&transportState{updatedAt: time.Now()})

	require.NoError(t, transport.close())
	require.Nil(t, transport.savedState.Load(),
		"after shutdown there is nothing to keep the state for")
}

func TestShouldRefreshDistinguishesAFailedFetchFromAFreshOne(t *testing.T) {
	now := time.Now()

	require.True(t, shouldRefresh(nil), "no state at all always needs a fetch")

	require.False(t, shouldRefresh(&transportState{updatedAt: now}),
		"fresh successful state needs nothing")
	require.True(t, shouldRefresh(&transportState{updatedAt: now.Add(-C.DHCPTTL - time.Second)}),
		"successful state older than the TTL is replaced")

	require.False(t, shouldRefresh(&transportState{updatedAt: now, lastError: E.New("x")}),
		"a failure keeps its backoff window")
	require.True(t, shouldRefresh(&transportState{
		updatedAt: now.Add(-C.DHCPTimeout - time.Second),
		lastError: E.New("x"),
	}), "a failure older than the retry timeout is worth retrying, well before the TTL")
}
