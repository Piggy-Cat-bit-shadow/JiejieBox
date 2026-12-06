//go:build with_naive_outbound

package naive

// H3-03: what a failed H3->H2 fallback is allowed to say about the node.
//
// The fallback exists because a member that is healthy over TCP can be unreachable over UDP. Its
// failure classification therefore has one hard rule:
//
//	a SINGLE-SIDED H3 failure is not a node failure at all, and when both legs fail, only the
//	HTTP/2 leg - the one the flow would have been carried on - may decide what the failure means.
//
// The tests below pin that rule where it can actually be broken: the two-stage dial. They run
// offline (scripted client, no Cronet library) and they ask the group's own classifiers, so the
// assertion is about the policy that reads the error rather than about an intermediate value.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/cronet-go"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// naiveTestDestination is the one destination every case CONNECTs to.
var naiveTestDestination = M.ParseSocksaddr("example.com:443")

// naiveNode is the dial site the group classifiers ask about. It embeds adapter.Outbound and
// overrides only Type, which is all adapter.DialsDestination reads; it is deliberately NOT
// direct/block, so the fact policy (rather than the structural veto) is what answers.
type naiveNode struct {
	adapter.Outbound
}

func (naiveNode) Type() string { return C.TypeNaive }

// TestH3OnlyFailureIsNotRecordedAsANodeFailure is the guard for the invariant the whole fallback is
// bought for: H3 fails with the strongest UDP-only proof this package can produce, HTTP/2 carries
// the flow, and NOTHING about that H3 failure reaches the group.
//
// # What regression it prevents
//
// It fires if a future edit (a) returns the H3 error alongside the recovered HTTP/2 connection, or
// (b) merges the H3 error into the returned error - for example "report both attempts" applied to
// the success path, or a defer that captures the abandoned attempt. Either one would hand
// {Handshake, Path} to the group for a member that just carried the flow, and PenalizeMemberGlobally
// would demote it: the HealthyMemberDemotedByUDP regression this task is about. The claim is checked
// at the group's own entry points (RetryThisFlow / PenalizeMemberGlobally), not by inspecting an
// intermediate value, and the non-vacuity block proves the H3 leg really does carry that fact.
func TestH3OnlyFailureIsNotRecordedAsANodeFailure(t *testing.T) {
	withFallbackWindow(t, time.Minute)
	client := newScriptedClient()
	// Chromium refused the UDP endpoint: naiveHandshakeFailureFacts maps exactly this to
	// {Handshake, Path}, i.e. the fact that would demote the member if it escaped.
	client.hand[true] = cronet.NetErrorConnectionRefused
	fallback := &h3Fallback{}

	conn, err := dialNaiveWithH3Fallback(context.Background(), client, fallback, nil, logger.NOP(), naiveTestDestination)
	require.NoError(t, err, "a UDP-only failure is not a failure of this flow: HTTP/2 carried it")
	require.NotNil(t, conn)
	require.Equal(t, []bool{true, false}, client.recorded())

	require.False(t, group.RetryThisFlow(err))
	require.False(t, group.PenalizeMemberGlobally(naiveNode{}, err),
		"a member that just answered over HTTP/2 must never be demoted for its UDP leg")

	// The ONLY state the failed attempt changed is the local carrier window, which describes this
	// outbound's next transport choice. It is not health evidence and nothing outside this package
	// reads it.
	require.False(t, fallback.available(time.Now()))

	// Non-vacuity: the same H3 outcome, with no HTTP/2 leg to rescue the flow, really does carry a
	// Path fact - so the assertions above are not true merely because nothing was classified.
	_, h3OnlyErr := dialNaiveTunnelWithQUIC(context.Background(), client, naiveTestDestination, true)
	require.Error(t, h3OnlyErr)
	h3Facts, h3Known := adapter.FailureFactsOf(h3OnlyErr)
	require.True(t, h3Known, "the H3 leg's own error carries a fact when it stands alone")
	require.Equal(t, adapter.PathFailureFacts(adapter.FailureStageHandshake), h3Facts)
}

// TestH3FallbackDualFailureKeepsBothReasonsAndOnlyTheH2Fact is the dual-failure contract:
//
//	both reasons are recorded (the caller and the log need them),
//	the fact is the HTTP/2 leg's (the UDP attempt may not decide it),
//	and the H3 leg's errno is not readable either (so the errno table cannot demote either).
//
// It is the red case this change closes: before it, the H3 reason was dropped entirely on the
// fallback path, so the H2 retry's failure was reported as if the H3 attempt had never run.
func TestH3FallbackDualFailureKeepsBothReasonsAndOnlyTheH2Fact(t *testing.T) {
	withFallbackWindow(t, time.Minute)
	client := newScriptedClient()
	client.hand[true] = cronet.NetErrorConnectionRefused               // Path proof on the UDP leg
	client.hand[false] = errors.New("unexpected response status: 407") // Proxy proof on the TCP leg
	fallback := &h3Fallback{}

	_, err := dialNaiveWithH3Fallback(context.Background(), client, fallback, nil, logger.NOP(), naiveTestDestination)
	require.Error(t, err)
	require.Contains(t, err.Error(), cronet.NetErrorConnectionRefused.Error(),
		"the HTTP/3 reason must be recorded, not dropped")
	require.Contains(t, err.Error(), "407", "and the HTTP/2 reason is the one that decided the flow")

	facts, known := adapter.FailureFactsOf(err)
	require.True(t, known)
	require.Equal(t, adapter.FailureFacts{
		Stage:  adapter.FailureStageHandshake,
		Origin: adapter.FailureOriginProxy,
	}, facts, "the fact belongs to the leg the flow would have used, never to the UDP attempt")

	require.NotErrorIs(t, err, syscall.ECONNREFUSED,
		"a UDP refusal must not enter the errno table as this member's endpoint refusing")
	require.False(t, group.PenalizeMemberGlobally(naiveNode{}, err),
		"a rejected credential plus a dead UDP endpoint is not a broken first hop")
	require.True(t, group.RetryThisFlow(err),
		"a proxy-credential refusal is retryable on another member")
}

// expiringProbeClient answers the H3 attempt only when its own budget ends - the ambiguous
// outcome - and fails the HTTP/2 retry with a 407.
type expiringProbeClient struct {
	access  sync.Mutex
	choices []bool
}

func (c *expiringProbeClient) DialEarly(ctx context.Context, destination M.Socksaddr) (cronet.NaiveConn, error) {
	return c.DialEarlyWithQUIC(ctx, destination, true)
}

func (c *expiringProbeClient) DialEarlyWithQUIC(_ context.Context, _ M.Socksaddr, forceQUIC bool) (cronet.NaiveConn, error) {
	c.access.Lock()
	c.choices = append(c.choices, forceQUIC)
	c.access.Unlock()
	if forceQUIC {
		return &probeBlockingConn{closed: &atomic.Bool{}}, nil
	}
	return &fakeNaiveConn{handshakeErr: errors.New("unexpected response status: 407")}, nil
}

// TestH3FallbackProbeExpiryDualFailureDoesNotLeakADeadline pins the second half of the ownership
// rule: an H3 probe budget that expired inside OUR OWN bound must not reach the group as
// context.DeadlineExceeded.
//
// # What regression it prevents
//
// RetryThisFlow treats a deadline as a path timeout, and PenalizeMemberGlobally's isTimeoutFailure
// reads the same value. If the abandoned H3 attempt were in the chain (E.Errors instead of a text
// cause), an ambiguous H3 budget plus an HTTP/2 answer of "407" would be read as a path timeout -
// a self-inflicted deadline reported as evidence about the member.
func TestH3FallbackProbeExpiryDualFailureDoesNotLeakADeadline(t *testing.T) {
	withProbeBudget(t, 20*time.Millisecond)
	withFallbackWindow(t, time.Minute)
	client := &expiringProbeClient{}
	fallback := &h3Fallback{}

	_, err := dialNaiveWithH3Fallback(context.Background(), client, fallback, nil, logger.NOP(), naiveTestDestination)
	require.Error(t, err)
	require.Equal(t, []bool{true, false}, client.choices)
	require.Contains(t, err.Error(), "context deadline exceeded",
		"the abandoned attempt's reason is recorded")
	require.Contains(t, err.Error(), "407")
	require.NotErrorIs(t, err, context.DeadlineExceeded,
		"our own probe budget must not be readable as a path timeout")

	facts, known := adapter.FailureFactsOf(err)
	require.True(t, known)
	require.Equal(t, adapter.FailureOriginProxy, facts.Origin)
	require.True(t, group.RetryThisFlow(err))
	require.False(t, group.PenalizeMemberGlobally(naiveNode{}, err))
	require.True(t, fallback.available(time.Now()),
		"an expired probe is ambiguous and must not arm the window")
}

// TestNaiveH3FallbackFailureTheH2LegOwnsTheChain is the rule at the unit level, including the
// nil-handling the two call sites rely on.
func TestNaiveH3FallbackFailureTheH2LegOwnsTheChain(t *testing.T) {
	h3Err := adapter.WrapFailure(cronet.NetErrorConnectionRefused,
		adapter.PathFailureFacts(adapter.FailureStageHandshake))
	h2Err := errors.New("naive CONNECT handshake: unexpected response status: 407")

	combined := naiveH3FallbackFailure(h3Err, h2Err)
	require.ErrorIs(t, combined, h2Err, "the HTTP/2 error is the error")
	require.Contains(t, combined.Error(), h3Err.Error(), "the HTTP/3 reason is recorded as text")
	require.NotErrorIs(t, combined, cronet.NetErrorConnectionRefused,
		"the composed error must not expose the UDP attempt to errors.Is/As")
	_, known := adapter.FailureFactsOf(combined)
	require.False(t, known, "nor may the UDP attempt's fact survive the composition")

	require.Nil(t, naiveH3FallbackFailure(h3Err, nil), "an HTTP/2 success is not a failure")
	require.ErrorIs(t, naiveH3FallbackFailure(nil, h2Err), h2Err)
}
