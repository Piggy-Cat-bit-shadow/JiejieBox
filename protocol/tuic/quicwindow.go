package tuic

import (
	"context"

	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
)

// outboundQUICOptions is the QUIC option set this outbound hands to the pinned TUIC client,
// including the Box's receive-window policy when the construction context carries one.
//
// # Why both halves of the policy apply here
//
// hysteria2 is the one protocol whose handshake transport parameters are NOT its own: with
// ChromeParrot on, quic-go replaces both advertised initial windows with the browser prototype's
// values after every other setting, so writing a grant there would look applied and not be. TUIC
// never sets that field - nothing in its path can, because the pinned client builds its own config
// (sing-quic's tuic/client.go) and never mentions it - so TUIC's grants ARE the wire's grants. The
// ceiling half is local either way.
//
// # Why this is a named function
//
// The option set used to be a literal inside the client-construction closure, which put it out of
// reach of any assertion: a test could only reproduce the literal, and reproducing it would pass
// even if the constructor stopped applying the policy. The outbound now calls this function, and
// `TestTUICOutboundReadsTheBoxReceiveWindowPolicy` drives it with the policy in the context. The
// path-ceiling fields keep their exact previous values.
func outboundQUICOptions(ctx context.Context, options option.TUICOutboundOptions, effectiveInitialPacketSize, hardCeiling int, disablePMTUD bool) qtls.QUICOptions {
	quicOptions := qtls.QUICOptions{
		IdleTimeout:              options.IdleTimeout.Build(),
		KeepAlivePeriod:          options.KeepAlivePeriod.Build(),
		StreamReceiveWindow:      options.StreamReceiveWindow.Value(),
		ConnectionReceiveWindow:  options.ConnectionReceiveWindow.Value(),
		MaxConcurrentStreams:     options.MaxConcurrentStreams,
		InitialPacketSize:        effectiveInitialPacketSize,
		InitialPacketSizeCeiling: hardCeiling,
		DisablePathMTUDiscovery:  disablePMTUD,
	}
	if windows, hasPolicy := quicpolicy.FromContext(ctx); hasPolicy {
		windows.ApplyToQUICOptions(&quicOptions, true)
	}
	return quicOptions
}
