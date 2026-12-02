//go:build with_utls

package tls

// The ALPN-retry path must keep ALPS consistent with the ALPN list it is about to offer.
//
// # The defect
//
// On an ALPN retry the client narrows the offered protocol list. The wrapper rewrote only
// `ALPNExtension`, so an `application_settings` (ALPS) extension kept advertising the ORIGINAL set.
// The server then receives two statements about the same handshake that disagree — ALPN says "h2" and
// ALPS says "h2" plus protocols that are no longer offered — which is rejected or mis-negotiated
// rather than ignored.
//
// The rewrite is a pure function so the behaviour can be asserted without a TLS handshake.

import (
	"testing"

	utls "github.com/metacubex/utls"

	"github.com/stretchr/testify/require"
)

func TestALPNRetryNarrowsEveryProtocolList(t *testing.T) {
	alpn := &utls.ALPNExtension{AlpnProtocols: []string{"h2", "http/1.1"}}
	alps := &utls.ApplicationSettingsExtension{SupportedProtocols: []string{"h2", "http/1.1"}}
	alpsNew := &utls.ApplicationSettingsExtensionNew{SupportedProtocols: []string{"h2", "http/1.1"}}
	untouched := &utls.SNIExtension{ServerName: "example.com"}

	filtered := filterALPSAwareExtensions(
		[]utls.TLSExtension{alpn, alps, alpsNew, untouched},
		[]string{"h2"},
	)

	require.Equal(t, []string{"h2"}, alpn.AlpnProtocols, "ALPN must carry the narrowed list")
	require.Equal(t, []string{"h2"}, alps.SupportedProtocols,
		"ALPS must not keep advertising a protocol the retry no longer offers")
	require.Equal(t, []string{"h2"}, alpsNew.SupportedProtocols, "the newer ALPS codepoint behaves the same")
	require.Len(t, filtered, 4, "the unrelated extension must survive untouched")
	require.Same(t, untouched, filtered[3])
}

func TestALPSIsDroppedWhenNoProtocolRemains(t *testing.T) {
	// The retry offers only http/1.1, which carries no application settings: an ALPS extension with an
	// empty protocol list is malformed, so the extension must go entirely.
	alps := &utls.ApplicationSettingsExtension{SupportedProtocols: []string{"h2"}}
	alpsNew := &utls.ApplicationSettingsExtensionNew{SupportedProtocols: []string{"h2"}}
	alpn := &utls.ALPNExtension{AlpnProtocols: []string{"h2"}}

	filtered := filterALPSAwareExtensions(
		[]utls.TLSExtension{alpn, alps, alpsNew},
		[]string{"http/1.1"},
	)

	require.Equal(t, []string{"http/1.1"}, alpn.AlpnProtocols)
	require.Len(t, filtered, 1, "both ALPS extensions must be dropped, leaving only ALPN")
	require.Same(t, alpn, filtered[0])
}
