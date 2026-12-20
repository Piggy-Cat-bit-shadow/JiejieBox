package group

// RT01's real-protocol half: a real proxy outbound failing its TCP connect must reach THIS package's
// classifiers with its original errno and no structured facts, and the classifiers must then answer
// from the errno exactly as the synthetic table says they do.
//
// The synthetic table (loadbalance_failure_facts_test.go) pins each fact's policy. This case pins the
// other end of the wire for ONE path: the Trojan outbound does not attach adapter.FailureFacts to its
// dial errors, so for Trojan the unstructured errno fallback is what runs. That is a statement about
// Trojan only - Mieru, Naive and TrustTunnel do attach facts in production, and the structured side is
// covered by their own cases (transport/trusttunnel/failure_facts.go).

import (
	"context"
	"net"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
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
	require.ErrorIs(t, dialErr, platformConnectionRefusedErrno(),
		"the protocol must not lose the original errno: %v", dialErr)
	require.True(t, dialer.ErroredWith(dialErr, dialer.PeerAnsweredErrnos...),
		"the real refusal must match the shared POSIX/Winsock errno classifier: %v", dialErr)
	require.False(t, dialer.ErroredWith(dialErr, dialer.ResetErrnos...),
		"a refusal is not a reset: %v", dialErr)

	facts, known := adapter.FailureFactsOf(dialErr)
	require.False(t, known,
		"the Trojan outbound attaches no structured facts to a dial error, so this path reaches the group "+
			"unstructured (source facts: %+v)", facts)

	// The fallback answers, equal to the synthetic ECONNREFUSED row in the fact table.
	require.True(t, RetryThisFlow(dialErr),
		"with no facts, ECONNREFUSED must still be retryable by the errno policy")
	require.True(t, PenalizeMemberGlobally(dialler, dialErr),
		"with no facts, ECONNREFUSED must still penalise the member by the errno policy")
}

// Windows' net package wraps the raw ConnectEx errno (WSAECONNREFUSED = 10061),
// while syscall.ECONNREFUSED carries the synthetic application-defined bit and
// never equals that value. Use the spelling the platform's dialer actually
// returns; the shared dialer classifier (asserted above) is what production
// policy must rely on.
func platformConnectionRefusedErrno() syscall.Errno {
	if runtime.GOOS == "windows" {
		return syscall.Errno(10061)
	}
	return syscall.ECONNREFUSED
}
