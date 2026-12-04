//go:build with_utls

package tls

// R04: `tls.alpn` on a REALITY outbound must reach the ClientHello or be refused.
//
// The old code read `uConfig.NextProtos` AFTER uTLS had already overwritten it with the preset's
// list and wrote that value back into the preset's own ALPN extension - a loop with no effect that
// made the option look honoured. The independent probe recorded in the P1 evidence measured a
// configured `alpn: [h3]` arriving on the wire as the preset's `[h2 http/1.1]`.
//
// The configuration is not refused here because it CAN be honoured: the REALITY server forwards the
// client's ClientHello to the camouflage target, so the protocols the user configures are the ones
// the target sees and selects from - the same contract the plain uTLS path implements through its
// ALPN wrapper.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

func TestRealityHonoursTheConfiguredALPN(t *testing.T) {
	t.Parallel()

	clientOptions := newRealityTestClientOptions(t, realityTestServerName)
	clientOptions.ALPN = badoption.Listable[string]{"h3"}
	created, err := NewRealityClient(context.Background(), log.NewNOPFactory().NewLogger("tls"), realityTestServerName, clientOptions)
	require.NoError(t, err)
	client, isReality := created.(*RealityClientConfig)
	require.True(t, isReality)

	greeting := greetOnAPipe(t, client)
	parsed, err := parseRealityClientHello(greeting)
	require.NoError(t, err)
	require.Equal(t, []string{"h3"}, parsed.alpn,
		"the configured tls.alpn must be what the greeting advertises; the preset's list is what "+
			"the old code wrote back into it")
}

// TestRealityWithoutALPNKeepsThePresetList is the other direction: an absent option must not become
// an empty or altered ALPN list, because the preset's own [h2, http/1.1] is what the camouflage
// target and the tunnel expect.
func TestRealityWithoutALPNKeepsThePresetList(t *testing.T) {
	t.Parallel()

	clientOptions := newRealityTestClientOptions(t, realityTestServerName)
	created, err := NewRealityClient(context.Background(), log.NewNOPFactory().NewLogger("tls"), realityTestServerName, clientOptions)
	require.NoError(t, err)
	client, isReality := created.(*RealityClientConfig)
	require.True(t, isReality)

	greeting := greetOnAPipe(t, client)
	parsed, err := parseRealityClientHello(greeting)
	require.NoError(t, err)
	require.Equal(t, []string{"h2", "http/1.1"}, parsed.alpn,
		"with no configured alpn the fingerprint's own list must be sent unchanged")
}
