package group

// RT01's real-protocol half: a real proxy outbound failing its TCP connect must reach THIS package's
// classifiers with its original errno and no structured facts, and the classifiers must then answer
// from the errno exactly as the synthetic table says they do.
//
// The synthetic table (loadbalance_failure_facts_test.go) pins each fact's policy. This case pins the
// other end of the wire: what a real outbound actually hands over today. No protocol outbound wraps its
// dial error with adapter.WrapFailure yet, so the unstructured fallback is the live path - and that is
// what this asserts, rather than assuming it.

import (
	"context"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/trojan"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestARealProxyDialFailureFallsBackToTheErrnoPolicy(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closedPort := uint16(listener.Addr().(*net.TCPAddr).Port)
	require.NoError(t, listener.Close())

	created, err := trojan.NewOutbound(
		context.Background(),
		nil,
		log.NewNOPFactory().NewLogger("rt01-real"),
		"rt01-real",
		option.TrojanOutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: closedPort},
			Password:      "password",
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{Enabled: false},
			},
		},
	)
	require.NoError(t, err)
	dialler := created.(adapter.Outbound)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, dialErr := dialler.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
	require.Error(t, dialErr, "dialling a closed port must fail")
	require.ErrorIs(t, dialErr, syscall.ECONNREFUSED,
		"the protocol must not lose the original errno: %v", dialErr)

	facts, known := adapter.FailureFactsOf(dialErr)
	require.False(t, known, "today a real protocol dial failure carries no structured facts (src: %+v)", facts)

	// The fallback answers, equal to the synthetic ECONNREFUSED row in the fact table.
	require.True(t, RetryThisFlow(dialErr),
		"with no facts, ECONNREFUSED must still be retryable by the errno policy")
	require.True(t, PenalizeMemberGlobally(dialler, dialErr),
		"with no facts, ECONNREFUSED must still penalise the member by the errno policy")
}
