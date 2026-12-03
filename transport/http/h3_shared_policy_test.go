//go:build with_quic

package http

// The proxy tunnel and the generic HTTP client must remember an HTTP/3 failure for the same time.
//
// M2-06: this client's ladder started at 5s and capped at 5m, the generic client's started at 5m
// and capped at 48h. They observe the same authority, so one server restart pinned one consumer to
// HTTP/2 for five seconds and the other for two days. The rungs now come from the shared policy in
// common/httpclient; these assertions keep the alias from drifting back into local numbers.

import (
	"testing"
	"time"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/httpclient"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

func TestH3LadderRungsAreTheSharedPolicy(t *testing.T) {
	require.Equal(t, httpclient.H3BackoffInitial, time.Duration(http3BrokenBackoffInitial))
	require.Equal(t, httpclient.H3BackoffMax, time.Duration(http3BrokenBackoffMax))
}

// TestGracefulShutdownSentinelIsClassifiedByTheSharedPredicate pins the M2-05 link on this side:
// retryGoAwayOnce wraps the quic-go sentinel, so the predicate the dial path's ladder branch uses
// sees the same event the generic client does.
func TestGracefulShutdownSentinelIsClassifiedByTheSharedPredicate(t *testing.T) {
	require.True(t, httpclient.IsH3GracefulShutdown(E.Cause1(errHTTP3GracefulShutdown, http3.ErrNoMoreStreams)))
	require.True(t, httpclient.IsH3GracefulShutdown(http3.ErrNoMoreStreams))
}
