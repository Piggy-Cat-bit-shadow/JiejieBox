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

// Identity failures are not transport verdicts (round-07 audit, finding B-01).
//
// The fixture serves a self-signed certificate and the client verifies it, so the QUIC handshake
// ends in a certificate rejection. That says nothing about whether HTTP/3 works here - the same
// endpoint over TCP would reject the client identically - so it must neither arm the broken ladder
// nor start a downgrade. The caller still gets an error; it just gets the true one.
//
// The probe used to pin the opposite (the error WAS ErrHTTP3Unavailable, the window WAS armed, the
// TCP leg WAS dialled), which is why it is flipped here rather than deleted.

func TestIdentityFailureIsNotAnH3TransportVerdict(t *testing.T) {
	server := startEchoTunnelServer(t, nil)
	tcp := &recordingDialer{err: errors.New("tcp leg reached")}
	// Insecure=false against the stand's self-signed certificate: verification must fail.
	client := newBAuditClient(t, server.address, "example.test", false, tcp)
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("target.example:443"))
	require.Error(t, err)
	t.Logf("caller-visible error: %v", err)

	// The raw attempt error is what the classifier sees BEFORE the fallback replaces it.
	rawConn, rawErr := client.http3.(*http3ClientImpl).acquire(ctx)
	if rawConn != nil {
		_ = rawConn.CloseWithError(0, "")
	}
	t.Logf("raw H3 attempt error: %v (ErrHTTP3Unavailable=%v)", rawErr, errors.Is(rawErr, ErrHTTP3Unavailable))
	// The caller still fails - an identity failure may never be downgraded away - but the failure
	// is reported as what it is, not as "HTTP/3 unavailable".
	require.NotErrorIs(t, rawErr, ErrHTTP3Unavailable,
		"a certificate rejection must not be reported as a transport verdict: it would arm the "+
			"broken ladder and postpone the next legitimate HTTP/3 attempt")
	require.Zero(t, client.http3Broken.Load(),
		"an identity failure must not arm the transport broken window")
	require.Zero(t, tcp.calls,
		"an identity failure must not start the TCP fallback: the peer would reject it identically")
	// No CONNECT may ever be answered: the handshake never completed.
	conns, tunnels := server.counts()
	require.Zero(t, tunnels, "identity failure must not produce a tunnel")
	_ = conns
}
