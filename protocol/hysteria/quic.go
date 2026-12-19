package hysteria

import (
	"context"

	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	E "github.com/sagernet/sing/common/exceptions"
)

func buildBaseQUICOptions(options option.QUICOptions) qtls.QUICOptions {
	return qtls.QUICOptions{
		IdleTimeout:              options.IdleTimeout.Build(),
		KeepAlivePeriod:          options.KeepAlivePeriod.Build(),
		StreamReceiveWindow:      options.StreamReceiveWindow.Value(),
		ConnectionReceiveWindow:  options.ConnectionReceiveWindow.Value(),
		MaxConcurrentStreams:     options.MaxConcurrentStreams,
		InitialPacketSize:        options.InitialPacketSize,
		InitialPacketSizeCeiling: options.InitialPacketSizeCeiling,
		DisablePathMTUDiscovery:  options.DisablePathMTUDiscovery,
	}
}

// validateQUICBounds is the one place hysteria v1 applies the shared QUIC bounds check.
//
// Every other public carrier of option.QUICOptions runs option.ValidateQUICOptions before it narrows
// the numbers - the HTTP outbound, `http_clients`, transport/http and both MASQUE endpoints. Hysteria
// v1 was the last constructor that did not, and the narrowing here is not benign:
//
//	InitialPacketSizeCeiling  uint16(65536) == 0 removes the cap instead of enforcing it
//	InitialPacketSize         uint16(65536) == 0 makes quic-go fall back to its own size
//	StreamReceiveWindow       int32() clamps anything above MaxInt32 (and a negative JSON value
//	                          already arrived as a huge unsigned one)
//	idle_timeout/keep_alive   a negative duration reaches quic.Config unchanged
//
// A shared check is deliberate: a second derivation here would be a second source of truth for
// values the rest of the tree already agreed on.
func validateQUICBounds(quicOptions option.QUICOptions) error {
	return option.ValidateQUICOptions(quicOptions.HTTP2Options, quicOptions)
}

func buildInboundQUICOptions(options option.HysteriaInboundOptions) (qtls.QUICOptions, error) {
	if err := validateQUICBounds(options.QUICOptions); err != nil {
		return qtls.QUICOptions{}, err
	}
	quicOptions := buildBaseQUICOptions(options.QUICOptions)
	if quicOptions.ConnectionReceiveWindow == 0 {
		quicOptions.ConnectionReceiveWindow = options.ReceiveWindowConn //nolint:staticcheck
	}
	if quicOptions.StreamReceiveWindow == 0 {
		quicOptions.StreamReceiveWindow = options.ReceiveWindowClient //nolint:staticcheck
	}
	if quicOptions.MaxConcurrentStreams == 0 {
		quicOptions.MaxConcurrentStreams = options.MaxConnClient //nolint:staticcheck
	}
	if !quicOptions.DisablePathMTUDiscovery {
		quicOptions.DisablePathMTUDiscovery = options.DisableMTUDiscovery //nolint:staticcheck
	}
	// The inbound is a server, so there is no detour capacity to merge: its operator
	// ceiling is the whole ceiling. Clamp the preference here exactly as the outbound
	// does, so the QUICOptions handed to the service already state the final numbers.
	sizing := dialer.ResolveQUICPacketSizing(quicOptions.InitialPacketSize,
		quicOptions.InitialPacketSizeCeiling, dialer.PathCapacity{}, quicOptions.DisablePathMTUDiscovery)
	quicOptions.InitialPacketSize = sizing.Initial
	quicOptions.InitialPacketSizeCeiling = sizing.Ceiling
	quicOptions.DisablePathMTUDiscovery = sizing.DisablePMTUD
	return quicOptions, nil
}

// outboundPacketSizing is what a proven lower path does to this connection's own QUIC packet.
//
// The three numbers are one decision taken together: the preferred size, the hard ceiling path-MTU
// discovery may not grow past, and whether discovery runs at all. Keeping them in a struct is what
// lets the constructor log the decision and the test assert on the same values the wire gets.
type outboundPacketSizing struct {
	// Initial is the first-flight preference.
	Initial int
	// Ceiling is the hard cap; zero means no cap was proven and the library default applies.
	Ceiling int
	// DisablePMTUD reports whether growth is allowed.
	DisablePMTUD bool
	// Capacity is the lower path's published capacity, for the diagnostic.
	Capacity dialer.PathCapacity
	// Proven reports that Capacity.Known and therefore that Ceiling came from a real path.
	Proven bool
	// ConfiguredInitial is the operator's value before the capacity was applied, so a log line can
	// say what changed rather than only what it became.
	ConfiguredInitial int
}

// outboundPathCapacity applies a proven detour capacity to this outbound's outer QUIC packet.
//
// # Why hysteria v1 needs this
//
// The size of the outer QUIC packet is not the MASQUE-style inner MTU: this connection travels
// INSIDE the `detour` tunnel, so what that tunnel proves is a hard physical capacity. The failure
// mode of ignoring it is the one hysteria2, TUIC and MASQUE already document: quic-go asks for a
// first flight the detour drops, the handshake never completes, and the caller sees "not ready"
// with no cause anywhere. v1 was the last QUIC protocol in this tree that never consulted
// `dialer.DetourPathCapacity`, so the same configuration worked on hysteria2/TUIC and stalled here.
//
// The arithmetic is the shared helper's, deliberately: the IPv4/IPv6 header difference and the
// lower tunnel's own encapsulation framing are one fact for every protocol that puts a UDP
// datagram inside a tunnel, and a second derivation here would be a second source of truth.
//
// ok=false (unknown path) still applies the operator's own ceiling and clamps the preference to
// it; with neither a path nor an operator ceiling the configured values are returned unchanged.
// A proven ceiling below QUIC's 1200-byte minimum is refused rather than clamped, because no
// conforming Initial can be sent over such a path.
func outboundPathCapacity(ctx context.Context, detour string, configuredInitial, configuredCeiling int, userDisablePMTUD bool) (outboundPacketSizing, error) {
	capacity := dialer.DetourPathCapacity(ctx, detour)
	quicPayloadCeiling, hasCeiling := capacity.QuicPayloadCeiling()
	// The PATH is judged, not the operator's preference:
	//
	//	ceiling < 1200   no conforming QUIC Initial fits, whatever was configured
	//	ceiling >= 1200  the path can carry one; ClampToCeiling is then an ordering decision
	//
	// The guard used to test the CLAMPED initial instead. With an operator value in (0, 1200) that
	// quic-go used to raise to 1200, and a detour that proved 1400 bytes, the clamp kept the
	// operator's 1000 and this branch refused the configuration with the PATH's name on it - a
	// rejection that was neither about the path nor about the value that caused it. ValidateQUICOptions
	// now refuses a below-minimum initial where it is declared, so this branch can attribute what it
	// actually observes.
	if hasCeiling && quicPayloadCeiling < dialer.MinimumQUICInitialPacketSize {
		return outboundPacketSizing{}, E.New("hysteria: the lower tunnel (inner MTU ", capacity.InnerMTU,
			", ", capacity.Family.String(),
			") leaves ", quicPayloadCeiling, " bytes of UDP payload, which cannot carry a QUIC Initial ",
			"packet (minimum ", dialer.MinimumQUICInitialPacketSize,
			"). This path cannot carry a standard QUIC handshake; configure a larger tunnel MTU or ",
			"reach this server without this detour")
	}
	resolved := dialer.ResolveQUICPacketSizing(configuredInitial, configuredCeiling, capacity, userDisablePMTUD)
	sizing := outboundPacketSizing{
		Initial:           resolved.Initial,
		Ceiling:           resolved.Ceiling,
		DisablePMTUD:      resolved.DisablePMTUD,
		ConfiguredInitial: configuredInitial,
		Proven:            resolved.Proven,
	}
	if resolved.Proven {
		sizing.Capacity = capacity
	}
	return sizing, nil
}

// buildOutboundQUICOptions is the QUIC option set the hysteria v1 outbound hands to the pinned
// client, including the detour capacity and the Box's receive-window policy when the construction
// context carries them.
//
// # Why both halves of the window policy apply here
//
// hysteria2 is the protocol whose handshake transport parameters are not its own (ChromeParrot
// replaces both advertised initial windows after every other setting). Hysteria v1 has no such
// fingerprint: `sing-quic/hysteria/client.go` builds its `quic.Config` from a literal, calls
// `qtls.ApplyQUICOptions`, and never sets ChromeParrot, so the grants written here ARE the numbers
// advertised on the wire. The ceilings are local either way.
//
// # Why this is a named function
//
// The option set used to be a literal in the client constructor, which put it out of reach of any
// assertion: a test could only reproduce the literal, and reproducing it would still pass if the
// constructor stopped applying the policy. The outbound calls this function, and the tests drive it
// with the policy and with a detour in the context, exactly like TUIC's `outboundQUICOptions`.
//
// A legacy single-value `stream_receive_window` / `connection_receive_window` keeps its existing
// precedence: `qtls.ApplyQUICOptions` applies it over both halves, because that is the operator's
// explicit configuration.
func buildOutboundQUICOptions(ctx context.Context, logger log.ContextLogger, options option.HysteriaOutboundOptions) (qtls.QUICOptions, error) {
	// The shared validator owns every numeric bound of the option set, including the ceiling's lower
	// end that used to be checked by hand here. It runs before the legacy fallbacks and before the
	// detour capacity, so an unrepresentable OPERATOR value is reported as such rather than being
	// changed by this layer first. See validateQUICBounds for the narrowing each field undergoes.
	if err := validateQUICBounds(options.QUICOptions); err != nil {
		return qtls.QUICOptions{}, err
	}
	quicOptions := buildBaseQUICOptions(options.QUICOptions)
	if quicOptions.ConnectionReceiveWindow == 0 {
		quicOptions.ConnectionReceiveWindow = options.ReceiveWindowConn //nolint:staticcheck
	}
	if quicOptions.StreamReceiveWindow == 0 {
		quicOptions.StreamReceiveWindow = options.ReceiveWindow //nolint:staticcheck
	}
	if !quicOptions.DisablePathMTUDiscovery {
		quicOptions.DisablePathMTUDiscovery = options.DisableMTUDiscovery //nolint:staticcheck
	}
	// The base builder is shared with the inbound, so the ceiling field is read here: the outbound is
	// the side that owns an outer QUIC connection to a server it reaches through a detour.
	sizing, err := outboundPathCapacity(ctx, options.DialerOptions.Detour,
		quicOptions.InitialPacketSize, options.InitialPacketSizeCeiling,
		quicOptions.DisablePathMTUDiscovery)
	if err != nil {
		return qtls.QUICOptions{}, err
	}
	quicOptions.InitialPacketSize = sizing.Initial
	quicOptions.InitialPacketSizeCeiling = sizing.Ceiling
	quicOptions.DisablePathMTUDiscovery = sizing.DisablePMTUD
	if sizing.Proven {
		if logger != nil {
			logger.Info("path capacity: inner MTU ", sizing.Capacity.InnerMTU,
				" proves ", sizing.Ceiling, " bytes for this connection's own QUIC packet; "+
					"initial_packet_size ", sizing.ConfiguredInitial, " becomes ", sizing.Initial)
		}
	}
	if windows, hasPolicy := quicpolicy.FromContext(ctx); hasPolicy {
		windows.ApplyToQUICOptions(&quicOptions, true)
	}
	return quicOptions, nil
}
