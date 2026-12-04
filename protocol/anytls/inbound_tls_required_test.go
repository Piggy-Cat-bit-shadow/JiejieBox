package anytls

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

// AnyTLS is a TLS-carried protocol, in BOTH directions.
//
// # The asymmetry this pins
//
// The outbound refuses a configuration without TLS (`NewOutbound` returns
// `C.ErrTLSRequired`), because sing-anytls's client authenticates by sending the
// password prologue inside the TLS record stream. The inbound had no such check:
// `NewInbound` wrapped the listener in TLS only under
// `options.TLS != nil && options.TLS.Enabled` and otherwise served the plaintext
// AnyTLS framing (QP2-10, `PA:§3`/`PA:405`).
//
// A plaintext AnyTLS inbound cannot be reached by any conforming peer - the
// reference service and this fork's own outbound both require TLS - so the
// configuration is unusable by construction. Worse, it was ACCEPTED at config
// time: `sing-box check` built the box with no diagnostic, and the operator only
// discovered the mismatch on the first client dial.
//
// The fix refuses the configuration while the inbound is built and names the
// field, the same way the VLESS Vision carrier check does (M2-10): a config
// problem must surface at check time with `tls` in the message, not as a
// handshake failure later.

func TestAnyTLSInboundRequiresTLS(t *testing.T) {
	t.Parallel()
	logger := log.NewNOPFactory().Logger()

	for _, testCase := range []struct {
		name    string
		tls     *option.InboundTLSOptions
		message string
	}{
		{
			name:    "tls block absent",
			tls:     nil,
			message: "an anytls inbound with no tls block must be refused at config time",
		},
		{
			name:    "tls block explicitly disabled",
			tls:     &option.InboundTLSOptions{Enabled: false},
			message: "an explicit \"tls\": {\"enabled\": false} is the same plaintext inbound",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewInbound(context.Background(), nil, logger, "anytls", option.AnyTLSInboundOptions{
				InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{TLS: testCase.tls},
			})
			require.Error(t, err, testCase.message)
			require.ErrorContains(t, err, "`tls`",
				"the error must name the field an operator has to fix")
			require.ErrorContains(t, err, "anytls inbound",
				"the error must name the role it applies to")
		})
	}
}

// And the positive control: a real TLS configuration must still construct. Without it a
// "reject everything" regression would pass the test above.
func TestAnyTLSInboundWithTLSCanBeConstructed(t *testing.T) {
	t.Parallel()
	keyPEM, certPEM, err := tls.GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	inbound, err := NewInbound(context.Background(), nil, log.NewNOPFactory().Logger(), "anytls", option.AnyTLSInboundOptions{
		InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
			TLS: &option.InboundTLSOptions{
				Enabled:     true,
				ServerName:  "localhost",
				Certificate: badoption.Listable[string]{string(certPEM)},
				Key:         badoption.Listable[string]{string(keyPEM)},
			},
		},
	})
	require.NoError(t, err, "a TLS-configured anytls inbound must still construct")
	anytlsInbound, isAnyTLSInbound := inbound.(*Inbound)
	require.True(t, isAnyTLSInbound)
	require.NotNil(t, anytlsInbound.tlsConfig,
		"the configured TLS must be attached, or the inbound would serve plaintext")
}
