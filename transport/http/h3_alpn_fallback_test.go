//go:build with_quic

package http

import (
	"context"
	"errors"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// The ALPN half of the fallback contract (round-07 audit, finding B-02).
//
// Two things here are correct and were briefly lost when the audit's defect-asserting probes were
// pruned from the repository: an ALPN answer that does not include h3 must still fall back rather
// than fail, and it must not be folded into the extended-CONNECT capability. The defect that probe
// also recorded - the ALPN answer being charged to the transient broken ladder, so every cycle
// re-pays up to 3 s - stays in the report as an open P2.

func TestAnALPNMismatchStillFallsBackAndSaysNothingAboutExtendedConnect(t *testing.T) {
	address, _ := startMismatchedALPNH3Server(t)
	tcp := &recordingDialer{err: errors.New("tcp leg reached")}
	client := newBAuditClient(t, address, "example.test", true, tcp)
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("target.example:443"))
	require.Error(t, err)
	t.Logf("caller-visible error: %v; broken=%v tcp.calls=%d", err, client.http3Broken.Load(), tcp.calls)

	// Desired behaviour, and the reason this probe is kept: an ALPN answer that does not include h3
	// still has to be survivable - the request goes to the HTTP/2 leg.
	require.Positive(t, tcp.calls,
		"an ALPN mismatch must still fall back: the peer may simply not speak this client's h3")
	// And it is not evidence about the CONNECT extension: that is a separate capability, remembered
	// separately, and an ALPN answer must never be folded into it.
	require.False(t, client.http3ExtendedConnectUnsupported.Load(),
		"an ALPN answer says nothing about extended CONNECT support")
}
