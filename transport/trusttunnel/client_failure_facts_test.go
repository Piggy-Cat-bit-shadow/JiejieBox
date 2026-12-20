package trusttunnel

// H3-03: what a failed TrustTunnel dial is allowed to say about the node.
//
// These tests drive the two fallback legs through the client's own seams (no handshake, no native
// library) and then ask the same adapter.FailureFactsOf the group classifiers ask. What they pin:
//
//   - a dual failure records BOTH reasons - the HTTP/3 reason the fallback was started for, and the
//     HTTP/2 answer that ended the flow;
//   - the fact that reaches the group is the HTTP/2 leg's, because the HTTP/3 leg of a fallback is
//     always a transport-class failure and a UDP failure is not evidence about the member;
//   - a SINGLE-SIDED HTTP/3 failure never surfaces as an error at all, so it cannot demote a member
//     that HTTP/2 served;
//   - the rows this package proves (endpoint identity, refused credentials, the endpoint's own
//     target-side warnings) and the rows it deliberately leaves unproven.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// warningStatus builds the answer the official endpoint sends when its own dial to the destination
// failed: a refusal carrying X-Warning.
func warningStatus(status int, warning string) *StatusError {
	return NewStatusError(status, http.Header{headerWarning: []string{warning}})
}

// TestFallbackDualFailureKeepsBothReasonsAndTheHTTP2Fact is the dual-failure contract.
//
// RED before this change: the aggregate carried no adapter.FailureFacts at all, so the group had to
// fall back to the errno table for a CONNECT that arrived as a 407 - and for the HTTP/3 leg's raw
// UDP error, which is exactly what must not be read as this member's path failing.
func TestFallbackDualFailureKeepsBothReasonsAndTheHTTP2Fact(t *testing.T) {
	h3Failure := errors.New("quic handshake: udp unreachable")
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			return nil, h3Failure
		},
		func(context.Context) (sessionConn, error) {
			return nil, NewStatusError(http.StatusProxyAuthRequired, http.Header{})
		},
	)

	err := dialFallback(t, context.Background(), client)
	require.ErrorContains(t, err, "udp unreachable", "the reason HTTP/2 was tried")
	require.ErrorContains(t, err, "407", "and the answer the fallback got")
	require.NotErrorIs(t, err, h3Failure,
		"the UDP attempt is a reason, not a cause: it must not be reachable from the caller's error")

	facts, known := adapter.FailureFactsOf(err)
	require.True(t, known, "a refused credential must reach the group as a fact")
	require.Equal(t, adapter.FailureFacts{
		Stage:  adapter.FailureStageHandshake,
		Origin: adapter.FailureOriginProxy,
	}, facts, "the endpoint rejected the credentials: never the target, never the path")
}

// TestFallbackFailureGivesTheChainToTheHTTP2Leg is the rule at the unit level, including the errno
// hole it closes: the HTTP/3 leg's connected-UDP ECONNREFUSED must not reach dialer.ErroredWith,
// where the group would read it as this member's endpoint refusing.
func TestFallbackFailureGivesTheChainToTheHTTP2Leg(t *testing.T) {
	h3Err := E.Cause(syscall.ECONNREFUSED, "trusttunnel: QUIC dial")
	h2Err := NewStatusError(http.StatusProxyAuthRequired, http.Header{})

	combined := fallbackFailure(h3Err, h2Err)
	require.ErrorIs(t, combined, h2Err, "the HTTP/2 error is the error")
	require.Contains(t, combined.Error(), "QUIC dial", "the HTTP/3 reason is recorded as text")
	require.NotErrorIs(t, combined, syscall.ECONNREFUSED,
		"a UDP refusal must not enter the errno table as this member's endpoint refusing")
	require.Equal(t, adapter.FailureFacts{
		Stage:  adapter.FailureStageHandshake,
		Origin: adapter.FailureOriginProxy,
	}, dialFailureFacts(combined))

	// The target-side verdict of the fallback leg survives the same composition.
	targetCombined := fallbackFailure(h3Err, warningStatus(http.StatusBadGateway, "301 - Remote host is unreachable"))
	require.Equal(t, adapter.TargetFailureFacts(), dialFailureFacts(targetCombined))

	require.Nil(t, fallbackFailure(h3Err, nil), "a working fallback is not a failure")
	require.ErrorIs(t, fallbackFailure(nil, h2Err), h2Err)
}

// TestFallbackDualFailureFactComesFromTheHTTP2Leg is the same dual failure with a target-side answer
// on the HTTP/2 leg. It pins the priority: the HTTP/3 branch is walked FIRST (E.Errors order) and
// must contribute no fact, so the HTTP/2 leg's Target verdict is the one found.
func TestFallbackDualFailureFactComesFromTheHTTP2Leg(t *testing.T) {
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			return nil, errors.New("quic handshake: udp unreachable")
		},
		func(context.Context) (sessionConn, error) {
			return nil, warningStatus(http.StatusBadGateway, "301 - Remote host is unreachable")
		},
	)

	err := dialFallback(t, context.Background(), client)
	require.ErrorContains(t, err, "udp unreachable")
	require.ErrorContains(t, err, "Remote host is unreachable")

	facts, known := adapter.FailureFactsOf(err)
	require.True(t, known)
	require.Equal(t, adapter.TargetFailureFacts(), facts,
		"the endpoint answered and reported the destination unreachable: the carrier worked")
}

// TestSingleSidedHTTP3FailureCarriesNoFact is the guard for the case the fallback exists for.
//
// # What regression it prevents
//
// It fires if a future edit attaches a fact to the HTTP/3 leg's establishment error, or returns that
// error alongside the recovered HTTP/2 session. A UDP failure would then reach
// PenalizeMemberGlobally as a Path fact and demote a member that just carried the flow - the
// HealthyMemberDemotedByUDP regression. The non-vacuity block proves the classifier really does have
// an opinion about the H3 error (none), rather than the assertions being trivially true.
func TestSingleSidedHTTP3FailureCarriesNoFact(t *testing.T) {
	h3 := errors.New("quic handshake: udp unreachable")
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { return nil, h3 },
		func(context.Context) (sessionConn, error) { return newFakeSession(), nil },
	)

	require.NoError(t, dialFallback(t, context.Background(), client),
		"HTTP/2 carried the flow, so the fallback's failure is not a failure of this flow")

	require.False(t, dialFailureFacts(h3).Known(),
		"a UDP establishment failure is not a fact about the member")
	require.False(t, dialFailureFacts(adapter.WrapFailure(h3, adapter.PathFailureFacts(adapter.FailureStageDial))).Known(),
		"not even if a lower layer marked it as a path failure: this package must not promote it")
}

// TestDialFailureFactsTable is the classification matrix: every row is an outcome this client can
// really return, and the rows the package refuses to guess are stated as such.
func TestDialFailureFactsTable(t *testing.T) {
	proxyHandshake := adapter.FailureFacts{
		Stage:  adapter.FailureStageHandshake,
		Origin: adapter.FailureOriginProxy,
	}
	testCases := []struct {
		name  string
		err   error
		want  adapter.FailureFacts
		known bool
	}{
		{
			name:  "407 is a credential refusal",
			err:   NewStatusError(http.StatusProxyAuthRequired, http.Header{}),
			want:  proxyHandshake,
			known: true,
		},
		{
			name:  "the protocol's authentication error code is the same verdict",
			err:   E.Cause1(ErrAuthenticationRequired, errors.New("goaway: authentication required")),
			want:  proxyHandshake,
			known: true,
		},
		{
			name:  "a certificate verdict belongs to the endpoint",
			err:   &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}},
			want:  proxyHandshake,
			known: true,
		},
		{
			name:  "a hostname verdict belongs to the endpoint",
			err:   x509.HostnameError{Host: "example.com"},
			want:  proxyHandshake,
			known: true,
		},
		{
			name:  "X-Warning 301 is the endpoint's statement about the destination",
			err:   warningStatus(http.StatusBadGateway, "301 - Remote host is unreachable"),
			want:  adapter.TargetFailureFacts(),
			known: true,
		},
		{
			name:  "X-Warning 310 is a target-side DNS policy verdict",
			err:   warningStatus(http.StatusBadGateway, "310 - DNS: resolved address in non-routable network"),
			want:  adapter.TargetFailureFacts(),
			known: true,
		},
		{
			name:  "X-Warning 311 is a target-side DNS policy verdict",
			err:   warningStatus(http.StatusBadGateway, "311 - DNS: resolved address in loopback"),
			want:  adapter.TargetFailureFacts(),
			known: true,
		},
		{
			// The endpoint's dial timing out is not proof about this member's path, and the group's
			// penalty path already refuses to demote on a timeout.
			name: "X-Warning 302 stays unknown",
			err:  warningStatus(http.StatusBadGateway, "302 - Connection timed out"),
		},
		{
			// Something answered, but the endpoint's target policy and the destination are
			// indistinguishable here; guessing Target or Proxy would be a wrong verdict either way.
			name: "a non-authentication status stays unknown",
			err:  NewStatusError(http.StatusForbidden, http.Header{}),
		},
		{
			name: "a QUIC/UDP carrier failure stays unknown",
			err:  errors.New("quic handshake: udp unreachable"),
		},
		{
			name: "a caller cancellation stays unknown",
			err:  context.Canceled,
		},
		{
			name: "this process tearing the session down stays unknown",
			err:  net.ErrClosed,
		},
		{
			name: "a stream that answered and closed stays unknown",
			err:  io.EOF,
		},
		{
			name: "nil is nothing",
			err:  nil,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			facts := dialFailureFacts(testCase.err)
			require.Equal(t, testCase.known, facts.Known(), "known=%v for %v", facts.Known(), testCase.err)
			if testCase.known {
				require.Equal(t, testCase.want, facts)
			}
		})
	}
}

// 403/404/405 are configurable endpoint authentication-failure statuses: the client must refuse
// and drop the session exactly as it does for 407 (refusesSession), but they are NOT the explicit
// authentication verdict used for failure attribution. That stays reserved for 407 and the
// protocol's auth error code; a bare configurable status remains an unknown refusal (no fact).
func TestConfigurableAuthStatusStrategy(t *testing.T) {
	proxyHandshake := adapter.FailureFacts{
		Stage:  adapter.FailureStageHandshake,
		Origin: adapter.FailureOriginProxy,
	}
	for _, code := range []int{http.StatusForbidden, http.StatusNotFound, http.StatusMethodNotAllowed} {
		statusError := NewStatusError(code, http.Header{})
		require.True(t, statusError.refusesSession(), "%d must drop the session", code)
		require.False(t, errors.Is(statusError, ErrAuthenticationRequired),
			"%d is a configurable refusal, not the explicit authentication verdict", code)
		wrapped := E.Cause(statusError, "dial")
		require.False(t, IsAuthenticationRequired(wrapped))
		require.False(t, retryable(wrapped), "%d is a terminal answer for this flow", code)
		require.False(t, dialFailureFacts(wrapped).Known(),
			"%d is an unknown refusal strategy, not a credential fact", code)
	}

	explicit := NewStatusError(http.StatusProxyAuthRequired, http.Header{})
	require.True(t, explicit.refusesSession())
	require.True(t, errors.Is(explicit, ErrAuthenticationRequired))
	require.True(t, IsAuthenticationRequired(E.Cause(explicit, "dial")))
	require.Equal(t, proxyHandshake, dialFailureFacts(explicit))
}

// TestAttachDialFailureFactsKeepsTheErrorChain proves the fact never replaces what the caller and the
// existing errno policy read.
func TestAttachDialFailureFactsKeepsTheErrorChain(t *testing.T) {
	refused := E.Cause(syscall.ECONNREFUSED, "trusttunnel: open session to ", M.ParseSocksaddr("127.0.0.1:1"))
	wrapped := attachDialFailureFacts(refused)
	require.ErrorIs(t, wrapped, syscall.ECONNREFUSED, "the chain must survive")
	_, known := adapter.FailureFactsOf(wrapped)
	require.False(t, known, "an unproven failure gets no fact")

	unreachable := warningStatus(http.StatusBadGateway, "301 - Remote host is unreachable")
	withFact := attachDialFailureFacts(unreachable)
	var statusError *StatusError
	require.ErrorAs(t, withFact, &statusError, "the typed error must still be reachable")
	require.Equal(t, http.StatusBadGateway, statusError.StatusCode)
	require.Nil(t, attachDialFailureFacts(nil))
}
