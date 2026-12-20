package masque

import (
	"net/netip"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAuditR26TemplateWildcardUsesVerifiedErratum8444 checks the wire form produced
// from the default CONNECT-IP template. RFC 9484's examples printed a bare "*"; the
// verified technical erratum 8444 (2025-06-02) requires the wildcard target and
// ipproto values to be percent-encoded as %2A. The server-side matcher is intentionally
// lenient, so a round trip through our own Match cannot detect this on its own.
func TestAuditR26TemplateWildcardUsesVerifiedErratum8444(t *testing.T) {
	template, err := ParseTemplate(DefaultPath)
	require.NoError(t, err)
	require.Equal(t, "/.well-known/masque/ip/%2A/%2A/", template.Expand(),
		"RFC 9484 verified erratum 8444 requires the wildcard values to be percent-encoded")

	queryTemplate, err := ParseTemplate("/masque?target={target}&ipproto={ipproto}")
	require.NoError(t, err)
	require.Equal(t, "/masque?target=%2A&ipproto=%2A", queryTemplate.Expand(),
		"the same wire rule applies when the wildcard variables are query parameters")

	// The expanded path must still denote the wildcard scope at a conforming server.
	parsed, err := url.Parse("https://proxy.example" + template.Expand())
	require.NoError(t, err)
	scope, matched, matchErr := template.Match(parsed)
	require.NoError(t, matchErr)
	require.True(t, matched)
	require.Empty(t, scope.Domain)
	require.False(t, scope.Prefix.IsValid())
	require.Zero(t, scope.Protocol)
}

// TestAuditR26TemplateKeepsExplicitVariables checks that the erratum fix is limited
// to the wildcard literal and does not alter an explicitly configured template.
func TestAuditR26TemplateKeepsExplicitVariables(t *testing.T) {
	template, err := ParseTemplate("/vpn/{target}/{ipproto}/")
	require.NoError(t, err)
	require.Equal(t, "/vpn/%2A/%2A/", template.Expand())

	parsed, err := url.Parse("/vpn/198.18.0.0%2F24/17/")
	require.NoError(t, err)
	scope, matched, matchErr := template.Match(parsed)
	require.NoError(t, matchErr)
	require.True(t, matched)
	require.Equal(t, netip.MustParsePrefix("198.18.0.0/24"), scope.Prefix)
	require.Equal(t, uint8(17), scope.Protocol)
}
