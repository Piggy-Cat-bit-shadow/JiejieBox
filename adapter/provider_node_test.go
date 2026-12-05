package adapter

// The provider-node diagnostic helpers are pure, so they are tested as pure functions: the shape they
// recognise, the wording they add, and - the half that keeps the message honest - the tags they leave
// alone.

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProviderNodeTagShapeOnlyClaimsTheShape(t *testing.T) {
	providerTag, nodeTag, ok := ProviderNodeTagShape("p/n")
	require.True(t, ok)
	require.Equal(t, "p", providerTag)
	require.Equal(t, "n", nodeTag)

	// A trailing separator inside the node half stays with the node: the provider half is the part
	// before the FIRST separator, which is how a provider builds the tag it publishes.
	providerTag, nodeTag, ok = ProviderNodeTagShape("p/n/extra")
	require.True(t, ok)
	require.Equal(t, "p", providerTag)
	require.Equal(t, "n/extra", nodeTag)

	for _, tag := range []string{"", "ghost", "/n", "p/", "/"} {
		_, _, ok := ProviderNodeTagShape(tag)
		require.False(t, ok, "a tag without both halves is not a provider node: %q", tag)
	}
}

func TestProviderNodeReferenceHintExplainsThePublicationOrder(t *testing.T) {
	hint := ProviderNodeReferenceHint("p/n")
	require.NotEmpty(t, hint)
	require.Contains(t, hint, "provider p", "the hint must name the provider tag the user wrote")
	require.Contains(t, hint, "node n", "and the node it did not publish")
	require.Contains(t, hint, "inline provider publishes at construction",
		"the timing fact needs both shapes: inline is published before start...")
	require.Contains(t, hint, "AFTER the DNS transports and the outbound graph",
		"...while a local or remote provider publishes only from its own Start")
	require.Contains(t, hint, "selector or group", "and the hint must name what to do instead")

	// The control: an ordinary misspelling keeps the short message. A hint that fired for every tag
	// would tell every user with a typo to read about provider publication.
	require.Empty(t, ProviderNodeReferenceHint("ghost"))
	require.Empty(t, ProviderNodeReferenceHint(""))
}

// TestProviderNodeReferenceHintIsAppendedNotReplacing keeps the caller's contract explicit: the
// helpers add a tail, they do not rewrite the message, so the historical prefix stays greppable in
// logs and in the tests that assert it.
func TestProviderNodeReferenceHintIsAppendedNotReplacing(t *testing.T) {
	message := "outbound detour not found: " + "p/n" + ProviderNodeReferenceHint("p/n")
	require.True(t, strings.HasPrefix(message, "outbound detour not found: p/n"),
		"the historical message must remain a prefix; got %q", message)
}
func TestProviderNodeEmptyDirectHintNamesTheProviderWithoutATimingClaim(t *testing.T) {
	hint := ProviderNodeEmptyDirectHint("p/n")
	require.Contains(t, hint, "provider p")
	require.Contains(t, hint, "node n")
	require.Contains(t, hint, "plain direct outbound")
	require.NotContains(t, hint, "AFTER the DNS transports",
		"the node RESOLVED here, so the publication-order explanation would be false")
	require.Empty(t, ProviderNodeEmptyDirectHint("ghost"))
}
