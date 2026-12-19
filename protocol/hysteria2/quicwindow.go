package hysteria2

import (
	"context"

	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	E "github.com/sagernet/sing/common/exceptions"
)

// applyReceiveWindowPolicy writes the box's QUIC receive-window policy into the options this
// outbound will dial with, and reports whether the ADVERTISED grants reached them.
//
// The two halves are not interchangeable, and this function exists so that the difference is in one
// place instead of being re-derived by every caller:
//
//   - the maximum windows are local auto-tuning ceilings, never advertised, so they are always
//     applied;
//   - the initial windows are flow-control credit carried in the handshake. They belong to this
//     outbound only when it is not presenting a browser fingerprint: with ChromeParrot on,
//     quic-go's populateConfig overwrites both of them with the prototype's transport parameters
//     AFTER every other setting, so a grant written here would be discarded without a trace. The
//     caller passes handshakeOwnedByProtocol=false in that case and the grant is not written at
//     all, which is the difference between "not applied" and "applied and silently replaced".
//
// A legacy single-value window (stream_receive_window / connection_receive_window) still wins over
// both halves: qtls.ApplyQUICOptions gives it precedence when it is non-zero, because that is the
// operator's explicit configuration.
func applyReceiveWindowPolicy(options *qtls.QUICOptions, windows quicpolicy.ReceiveWindows, handshakeOwnedByProtocol bool) bool {
	windows.ApplyCeilings(options)
	if !handshakeOwnedByProtocol {
		return false
	}
	windows.ApplyGrants(options)
	return true
}

// validateQUICBounds is the operator-option admission for hysteria2. The
// constructor-supplied QUICOptions bypass JSON decoding, so the numeric bounds
// shared by every carrier of option.QUICOptions must be checked before this
// package narrows or composes them.
func validateQUICBounds(quicOptions option.QUICOptions) error {
	return option.ValidateQUICOptions(quicOptions.HTTP2Options, quicOptions)
}

// buildInboundQUICOptions validates and converts the server-side options. A
// listener has no detour capacity to merge, so the operator ceiling is the
// whole ceiling; the preference is clamped to it here exactly as on the
// outbound.
func buildInboundQUICOptions(options option.Hysteria2InboundOptions) (qtls.QUICOptions, error) {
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
// receive-window policy. It is the one function NewOutbound calls, so the
// operator's ceiling cannot be dropped on a direct dial and a detour plus an
// operator ceiling take the smaller of the two.
func buildOutboundQUICOptions(ctx context.Context, logger log.ContextLogger, options option.Hysteria2OutboundOptions) (qtls.QUICOptions, error) {
	if err := validateQUICBounds(options.QUICOptions); err != nil {
		return qtls.QUICOptions{}, err
	}
	pathCapacity := dialer.DetourPathCapacity(ctx, options.DialerOptions.Detour)
	quicPayloadCeiling, hasCeiling := pathCapacity.QuicPayloadCeiling()
	// A ceiling below the QUIC minimum is a configuration-level impossibility, not a value to clamp:
	// an Initial packet cannot be smaller than 1200, so there is no safe number to send.
	if hasCeiling && quicPayloadCeiling < dialer.MinimumQUICInitialPacketSize {
		return qtls.QUICOptions{}, E.New("hysteria2: the lower tunnel (inner MTU ", pathCapacity.InnerMTU,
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
		grantsApplied := applyReceiveWindowPolicy(&quicOptions, windows, options.DisableChromeParrot)
		grantState := "owned by the browser fingerprint"
		if grantsApplied {
			grantState = "applied"
		}
		if logger != nil {
			logger.Info("QUIC receive windows: policy ", windows.String(), ", initial grants ", grantState,
				", effective ", quicpolicy.EffectiveWindows(quicOptions, !options.DisableChromeParrot).String())
		}
	}
	return quicOptions, nil
}
