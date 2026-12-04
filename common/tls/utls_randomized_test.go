//go:build with_utls

package tls

// R04: `utls.fingerprint: randomized` must be a per-connection draw that is fit for REALITY.
//
// # The defect
//
// The randomized ClientHelloID's seed was drawn once in `init`, so every connection in the process
// sent the same generated ClientHello. Together with the dependency's own weights - ALPN 0.7, and
// random key share groups 0.5 - one unlucky process dropped either the ALPN list or the
// X25519MLKEM768 share for the whole process: a REALITY reference at or after Xray v26.9.8 derives
// the auth key from that share and answers a greeting without it with the camouflage site, and the
// camouflage request itself is an HTTP/2 request that needs an ALPN. The failure was a
// process-wide, restart-to-fix coin flip.
//
// The test measures both halves on the SAME ClientHelloID value the client stores, which is what
// every connection copies: the greetings must differ (the seed is per connection) and each of them
// must carry the hybrid share and an ALPN list.

import (
	"encoding/binary"
	"net"
	"strconv"
	"strings"
	"testing"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

// randomizedTestConnections is the number of greetings the shape test draws. With a process-wide
// seed every draw is identical, so the first two are already decisive; twenty gives the
// per-connection draw enough room that a fixed spec cannot pass by luck.
const randomizedTestConnections = 20

// buildGreetingForClientHelloID builds the ClientHello a preset produces, without any I/O.
func buildGreetingForClientHelloID(t *testing.T, id utls.ClientHelloID) *utls.UConn {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	uConn := utls.UClient(clientConn, &utls.Config{
		ServerName:         "www.example.com",
		InsecureSkipVerify: true,
	}, id)
	require.NoError(t, uConn.BuildHandshakeState())
	return uConn
}

// greetingShape is everything about a generated ClientHello that a per-connection seed decides,
// with the random and key-share BYTES left out so two draws of the same spec do not look
// different.
func greetingShape(uConn *utls.UConn) string {
	var builder strings.Builder
	for _, extension := range uConn.Extensions {
		message := make([]byte, extension.Len())
		if _, err := extension.Read(message); err != nil || len(message) < 2 {
			builder.WriteString("unknown,")
			continue
		}
		builder.WriteString(strconv.Itoa(int(binary.BigEndian.Uint16(message))))
		builder.WriteByte(',')
	}
	for _, extension := range uConn.Extensions {
		switch extension := extension.(type) {
		case *utls.ALPNExtension:
			builder.WriteString("alpn=" + strings.Join(extension.AlpnProtocols, "|") + ";")
		case *utls.KeyShareExtension:
			for _, share := range extension.KeyShares {
				builder.WriteString("share=" + strconv.Itoa(int(share.Group)) + ";")
			}
		case *utls.SupportedCurvesExtension:
			for _, curve := range extension.Curves {
				builder.WriteString("curve=" + strconv.Itoa(int(curve)) + ";")
			}
		}
	}
	return builder.String()
}

// greetingALPN returns the protocols the greeting advertises.
func greetingALPN(uConn *utls.UConn) []string {
	for _, extension := range uConn.Extensions {
		alpn, isALPN := extension.(*utls.ALPNExtension)
		if !isALPN {
			continue
		}
		return alpn.AlpnProtocols
	}
	return nil
}

// greetingCarriesHybrid reports whether the greeting's key_share extension offers
// X25519MLKEM768.
func greetingCarriesHybrid(uConn *utls.UConn) bool {
	for _, extension := range uConn.Extensions {
		shares, isShares := extension.(*utls.KeyShareExtension)
		if !isShares {
			continue
		}
		for _, share := range shares.KeyShares {
			if share.Group == utls.X25519MLKEM768 {
				return true
			}
		}
	}
	return false
}

// TestRandomizedRealityGreetingIsDrawnPerConnectionAndFitsReality is the regression guard.
func TestRandomizedRealityGreetingIsDrawnPerConnectionAndFitsReality(t *testing.T) {
	t.Parallel()

	id, err := uTLSClientHelloID("randomized")
	require.NoError(t, err)
	require.Nil(t, id.Seed,
		"the seed must be drawn per connection; a seed stored in the table is a process-wide draw")

	shapes := make(map[string]bool, randomizedTestConnections)
	for connection := 0; connection < randomizedTestConnections; connection++ {
		greeting := buildGreetingForClientHelloID(t, id)
		shapes[greetingShape(greeting)] = true
		require.True(t, greetingCarriesHybrid(greeting),
			"connection %d: a randomized REALITY greeting must carry X25519MLKEM768, or a "+
				"reference at or after Xray v26.9.8 answers it with the camouflage site", connection)
		require.NotEmpty(t, greetingALPN(greeting),
			"connection %d: a randomized greeting must carry ALPN, or the camouflage fallback's "+
				"HTTP/2 request has nothing to negotiate", connection)
	}
	require.Greater(t, len(shapes), 1,
		"all %d connections built the same ClientHello: the randomized spec is still decided once "+
			"per process, not once per connection", randomizedTestConnections)
}
