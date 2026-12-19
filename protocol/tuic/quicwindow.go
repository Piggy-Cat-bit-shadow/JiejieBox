package tuic

import (
	"context"

	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	E "github.com/sagernet/sing/common/exceptions"
)

// validateQUICBounds is TUIC's operator-option admission. The constructor
// receives QUICOptions without JSON decoding, so the numeric bounds shared by
// every carrier of option.QUICOptions must be checked before this package
// narrows or composes them (65536 would wrap to zero in quic-go's uint16
// fields; negative durations/stream limits would be ignored).
func validateQUICBounds(quicOptions option.QUICOptions) error {
	return option.ValidateQUICOptions(quicOptions.HTTP2Options, quicOptions)
}

// buildInboundQUICOptions validates and converts the server-side options. A
// listener has no detour capacity to merge, so the operator ceiling is the
// whole ceiling; the preference is clamped to it here exactly as on the
// outbound.
func buildInboundQUICOptions(options option.TUICInboundOptions) (qtls.QUICOptions, error) {
	if err := validateQUICBounds(options.QUICOptions); err != nil {
		return qtls.QUICOptions{}, err
	}
	sizing := dialer.ResolveQUICPacketSizing(options.InitialPacketSize,
		options.InitialPacketSizeCeiling, dialer.PathCapacity{}, options.DisablePathMTUDiscovery)
	return qtls.QUICOptions{
		IdleTimeout:              options.IdleTimeout.Build(),
		KeepAlivePeriod:          options.KeepAlivePeriod.Build(),
		StreamReceiveWindow:      options.StreamReceiveWindow.Value(),
		ConnectionReceiveWindow:  options.ConnectionReceiveWindow.Value(),
		MaxConcurrentStreams:     options.MaxConcurrentStreams,
		InitialPacketSize:        sizing.Initial,
		InitialPacketSizeCeiling: sizing.Ceiling,
		DisablePathMTUDiscovery:  sizing.DisablePMTUD,
	}, nil
}

// buildOutboundQUICOptions validates, resolves the outer QUIC packet sizing
// (operator ceiling plus any proven detour capacity) and applies the Box's
// receive-window policy.
//
// TUIC owns its handshake transport parameters: nothing in its path can set
// ChromeParrot, so BOTH halves of the policy apply here - the advertised grants
// and the local ceilings. The legacy single-value windows keep their precedence
// in qtls.ApplyQUICOptions.
//
// The operator's initial_packet_size_ceiling used to be read only as the detour
// result, so a direct dial lost it and a detour plus an operator ceiling let
// the detour value alone decide. dialer.ResolveQUICPacketSizing states the
// shared rule once for hysteria, hysteria2 and TUIC.
func buildOutboundQUICOptions(ctx context.Context, logger log.ContextLogger, options option.TUICOutboundOptions) (qtls.QUICOptions, error) {
	if err := validateQUICBounds(options.QUICOptions); err != nil {
		return qtls.QUICOptions{}, err
	}
	pathCapacity := dialer.DetourPathCapacity(ctx, options.DialerOptions.Detour)
	quicPayloadCeiling, hasCeiling := pathCapacity.QuicPayloadCeiling()
	// A ceiling below the QUIC minimum is a configuration-level impossibility, not a value to clamp:
	// an Initial packet cannot be smaller than 1200 (RFC 9000 section 14.1), so there is no safe number
	// to send. The same refusal, with the same wording, is what hysteria2 already does - the two
	// protocols share the helper, so they must share the boundary too.
	if hasCeiling && quicPayloadCeiling < dialer.MinimumQUICInitialPacketSize {
		return qtls.QUICOptions{}, E.New("tuic: the lower tunnel (inner MTU ", pathCapacity.InnerMTU,
			", ", pathCapacity.Family.String(),
			") leaves ", quicPayloadCeiling, " bytes of UDP payload, which cannot carry a QUIC Initial ",
			"packet (minimum ", dialer.MinimumQUICInitialPacketSize,
			"). This path cannot carry a standard QUIC handshake; configure a larger tunnel MTU or ",
			"reach this server without this detour")
	}
	sizing := dialer.ResolveQUICPacketSizing(options.InitialPacketSize,
		options.InitialPacketSizeCeiling, pathCapacity, options.DisablePathMTUDiscovery)
	if logger != nil && sizing.Proven {
		if options.InitialPacketSizeCeiling == 0 || int(quicPayloadCeiling) <= options.InitialPacketSizeCeiling {
			if dialer.CeilingSuppliesTheSize(options.InitialPacketSize, sizing.Initial, quicPayloadCeiling) {
				logger.Info("path capacity: inner MTU ", pathCapacity.InnerMTU,
					" proves ", quicPayloadCeiling,
					" bytes of QUIC payload, which is used because no initial_packet_size was configured")
			} else if sizing.Initial != options.InitialPacketSize {
				logger.Info("path capacity: inner MTU ", pathCapacity.InnerMTU,
					" caps the QUIC payload at ", quicPayloadCeiling,
					", so initial_packet_size ",
					options.InitialPacketSize, " becomes ", sizing.Initial)
			}
		} else {
			logger.Info("path capacity: inner MTU ", pathCapacity.InnerMTU,
				" proves ", quicPayloadCeiling, " bytes of QUIC payload; operator ceiling ",
				options.InitialPacketSizeCeiling, " is stricter and becomes ", sizing.Ceiling,
				", initial_packet_size ", options.InitialPacketSize, " becomes ", sizing.Initial)
		}
	}
	quicOptions := qtls.QUICOptions{
		IdleTimeout:              options.IdleTimeout.Build(),
		KeepAlivePeriod:          options.KeepAlivePeriod.Build(),
		StreamReceiveWindow:      options.StreamReceiveWindow.Value(),
		ConnectionReceiveWindow:  options.ConnectionReceiveWindow.Value(),
		MaxConcurrentStreams:     options.MaxConcurrentStreams,
		InitialPacketSize:        sizing.Initial,
		InitialPacketSizeCeiling: sizing.Ceiling,
		DisablePathMTUDiscovery:  sizing.DisablePMTUD,
	}
	if windows, hasPolicy := quicpolicy.FromContext(ctx); hasPolicy {
		windows.ApplyToQUICOptions(&quicOptions, true)
	}
	return quicOptions, nil
}
