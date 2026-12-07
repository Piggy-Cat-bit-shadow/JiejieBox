//go:build with_trusttunnel

package trusttunnel

// The endpoint answers a CONNECT with a status plus an advisory X-Warning. Which one classifies
// the failure matters, because group failover and URLTest consume the fact:
//
//   - an explicit authentication status (407) is the endpoint's own statement about the
//     CREDENTIALS, and the node is misconfigured for this user - a proxy-side handshake failure;
//   - X-Warning 301/310/311 is the endpoint's statement that the DESTINATION was unusable - a
//     target-side failure.
//
// The warning is advisory and the status is not, so the status has to win. Before this, the
// warning was tested first, and a valid 407 that also carried a 301 warning was recorded as a
// target failure - which would demote a healthy node for a credential problem.

import (
	"net/http"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestAnExplicitAuthenticationStatusOutranksAnAdvisoryWarning(t *testing.T) {
	contradictory := &StatusError{StatusCode: http.StatusProxyAuthRequired, Warning: WarningHostUnreachable}
	facts := dialFailureFacts(contradictory)
	require.Equal(t, adapter.FailureStageHandshake, facts.Stage,
		"a 407 is a credential refusal: the stage is the proxy handshake, not the target")
	require.Equal(t, adapter.FailureOriginProxy, facts.Origin)

	// The advisory-only case keeps its target classification: without a status that speaks about
	// authentication, the warning is the only statement the endpoint made.
	targetOnly := &StatusError{StatusCode: http.StatusBadGateway, Warning: WarningHostUnreachable}
	targetFacts := dialFailureFacts(targetOnly)
	require.Equal(t, adapter.FailureStageTarget, targetFacts.Stage)
	require.Equal(t, adapter.FailureOriginTarget, targetFacts.Origin)
}
