package trusttunnel

// The standard-library alert branch of fallbackEligible is a whole-TYPE rule, and the comment on the
// function now says so. This test pins the complete set rather than one representative code, because
// the defect being fixed here was a comment that promised a code-level classification the code never
// had: an earlier reading ("handshake_failure can be specific to HTTP/3, so retry over h2") is only
// true for the QUIC representation - a remote alert arrives as a CRYPTO_ERROR and is classified by
// quicTLSLayerError - while a tls.AlertError at this point was produced by this process's own TLS
// stack, which the HTTP/2 leg runs again.
//
// Every alert is therefore a refusal of this handshake, not evidence about the node's UDP path.

import (
	"crypto/tls"
	"testing"

	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

func TestFallbackEligibilityTreatsEveryAlertAsARefusal(t *testing.T) {
	for code := 0; code <= 255; code++ {
		alert := tls.AlertError(code)
		require.False(t, fallbackEligible(alert),
			"tls.AlertError(%d) must not be read as a UDP-path verdict", code)
		require.False(t, fallbackEligible(E.Cause(alert, "QUIC handshake")),
			"a wrapped tls.AlertError(%d) must not be read as a UDP-path verdict either", code)
	}
}

// The identity verdicts keep their own meaning even when they arrive wrapped, which is how the QUIC
// handshake code returns them; the classification must not depend on the wrapper.
func TestFallbackEligibilityKeepsIdentityVerdictsDistinct(t *testing.T) {
	identity := &tls.CertificateVerificationError{Err: tls.AlertError(42)}
	require.False(t, fallbackEligible(identity))
	require.False(t, fallbackEligible(E.Cause(identity, "QUIC handshake")))
}
