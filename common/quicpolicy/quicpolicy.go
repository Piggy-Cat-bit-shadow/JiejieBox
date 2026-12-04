// Package quicpolicy carries the QUIC receive-window policy a Box decides for its own outbounds.
//
// # Why a policy and not a constant
//
// The four receive windows of a QUIC connection are not one number. Two of them are flow-control
// credit the receiver ADVERTISES in the handshake, and they bound how much a peer may hold in
// flight against an application that is not reading; the other two are local auto-tuning ceilings
// that are never sent anywhere. A device with a tens-of-MiB budget cares about the first pair and
// about nothing else, while a desktop with memory to spare wants the larger windows and the
// throughput they buy.
//
// So the choice is made once, by the owner of the platform budget, and read from the construction
// context by the protocols that build QUIC connections. It is an immutable value, not a setter:
// two Boxes in one process each carry their own, and a Box with no policy keeps every default.
//
// # What this policy cannot do, and must not pretend to
//
// The hysteria2 client impersonates a browser. When that fingerprint is on (it is on by default),
// quic-go replaces the ADVERTISED initial windows with the pinned prototype's own transport
// parameters - `quic-go/config.go`'s populateConfig does it after every other setting, including
// the caller's. Lowering the grant there would either be silently discarded or, worse, would be
// honoured and change the very fingerprint the option exists to present.
//
// ApplyCeilings and ApplyGrants are therefore separate calls, and a protocol that knows its
// handshake parameters are not its own applies only the ceilings. Setting a grant that is
// guaranteed to be replaced is the same mistake as a ceiling encoded inside
// `disable_path_mtu_discovery`: the setting looks applied and is not.
//
// The ceilings are not the unconditionally-safe half the word suggests either: both the protocol
// layer (sing-quic) and quic-go raise a ceiling to the window it bounds, so a ceiling below the
// starting point is a setting that looks applied and is not - the same failure one level down. See
// ApplyCeilings for the two call sites, and EffectiveWindows for the function that reports where a
// policy actually landed.
package quicpolicy

import (
	"context"

	"github.com/sagernet/quic-go"
	qtls "github.com/sagernet/sing-quic"
	"github.com/sagernet/sing-quic/hysteria"
	"github.com/sagernet/sing/common/byteformats"
	"github.com/sagernet/sing/service"
)

// ReceiveWindows is one decision about the four receive windows, in bytes.
//
// Zero means "say nothing about this window", so a partially filled policy is a policy that only
// touches the windows it names.
type ReceiveWindows struct {
	// InitialStream and InitialConnection are the flow-control credit advertised in the handshake.
	// They bound the bytes a peer can hold in flight for an application that has stopped reading.
	InitialStream     uint64
	InitialConnection uint64
	// MaxStream and MaxConnection are the local auto-tuning ceilings. They are never advertised,
	// so lowering them cannot change a handshake fingerprint.
	MaxStream     uint64
	MaxConnection uint64
}

// DefaultNetworkExtensionReceiveWindows is the receive-window policy for an iOS Network Extension.
//
// # Where the numbers come from
//
// They are the reference policy of the project this work is derived from (ProjectClash/Clash
// `adb4c459dc48`, Hysteria2 defaults): initial stream 1 MiB, initial connection 12 MiB, maximum
// stream 8 MiB, maximum connection 20 MiB. The two maximums match what this fork's Hysteria2 client
// already uses, so the change is entirely in the grant: an extension with a 50 MiB budget cannot
// afford 8 MiB of advertised credit per stream plus 20 MiB per connection for flows whose reader is
// paused.
//
// # What they are not
//
// These are FLOW-CONTROL windows, not allocated memory. A window that is never filled costs
// nothing; what it bounds is how much the peer may put in flight. They are not a measurement of
// received bytes and must not be reported as one.
//
// They are also not a claim about the default hysteria2 configuration, which presents a browser
// fingerprint and therefore advertises that browser's transport parameters instead. See the package
// comment: the grant only exists for a connection whose handshake parameters this project owns.
func DefaultNetworkExtensionReceiveWindows() ReceiveWindows {
	return ReceiveWindows{
		InitialStream:     1 << 20,
		InitialConnection: 12 << 20,
		MaxStream:         8 << 20,
		MaxConnection:     20 << 20,
	}
}

// ApplyCeilings writes only the maximum windows.
//
// A ceiling is local - no handshake carries it and no fingerprint depends on it - but it is NOT
// unconditionally honoured, and until this comment said "always safe" that was the wrong
// description of it. Two layers raise a ceiling above the window it bounds, both unconditionally
// from the caller's point of view:
//
//   - `sing-quic/quic.go:113-114` (ApplyQUICOptions, which every protocol calls) ends with
//     max(MaxStreamReceiveWindow, InitialStreamReceiveWindow) and the connection pair, so a
//     ceiling below the initial window is raised to that window for every caller;
//   - `quic-go/config.go:122-124` (populateConfig, ChromeParrot branch) replaces both initial
//     windows with the prototype's and then raises each ceiling to them:
//     max(maxStreamReceiveWindow, initialStreamReceiveWindow).
//
// So a ceiling below the window's starting point does not take effect; it is silently raised to
// it. A Chrome-parroting connection starts at 6 MiB stream / 15 MiB connection
// (`quic-go/chrome_parrot.go:14-15`), which means a policy asking for less than 6/15 gets 6/15 -
// the setting looks applied and is not. EffectiveWindows reports where a policy actually landed,
// and this is why a caller should log that rather than the policy.
//
// A zero field leaves the caller's value alone, and a legacy single-value window
// (`StreamReceiveWindow`, `ConnectionReceiveWindow`) still wins when the protocol sets one, because
// that is the operator's explicit configuration.
func (w ReceiveWindows) ApplyCeilings(options *qtls.QUICOptions) {
	if options == nil {
		return
	}
	if w.MaxStream != 0 {
		options.MaxStreamReceiveWindow = w.MaxStream
	}
	if w.MaxConnection != 0 {
		options.MaxConnectionReceiveWindow = w.MaxConnection
	}
}

// ApplyGrants writes only the advertised initial windows.
//
// The caller must have established that ITS handshake transport parameters are the ones that reach
// the peer. A protocol that pins a fingerprint - hysteria2 with ChromeParrot on - must not call
// this: `quic-go/config.go` replaces both initial windows with the prototype's values after every
// other setting, so the grant would look applied and not be.
func (w ReceiveWindows) ApplyGrants(options *qtls.QUICOptions) {
	if options == nil {
		return
	}
	if w.InitialStream != 0 {
		options.InitialStreamReceiveWindow = w.InitialStream
	}
	if w.InitialConnection != 0 {
		options.InitialConnectionReceiveWindow = w.InitialConnection
	}
}

// ApplyToQUICOptions writes the policy into the option set a protocol hands to sing-quic's
// ApplyQUICOptions.
//
// It is the two existing halves in one call, because every consumer but hysteria2 either owns its
// handshake parameters or has none. handshakeOwnedByProtocol=false applies only the ceilings and is
// the hysteria2-with-ChromeParrot case; a caller that passes true gets both, which is what the
// callers with no fingerprint (TUIC, and any future sing-quic protocol) need.
//
// The legacy single-value windows still win: ApplyQUICOptions gives them precedence when the
// protocol sets one, exactly as documented on ApplyCeilings.
func (w ReceiveWindows) ApplyToQUICOptions(options *qtls.QUICOptions, handshakeOwnedByProtocol bool) bool {
	if options == nil {
		return false
	}
	w.ApplyCeilings(options)
	if !handshakeOwnedByProtocol {
		return false
	}
	w.ApplyGrants(options)
	return true
}

// ApplyToQUICConfig writes the policy into a quic.Config a caller has ALREADY built from its own
// option set.
//
// # Why a second applier exists
//
// The HTTP/3 construction points (MASQUE, the http outbound, common/httpclient, and v2rayquic's
// hand-built config) do not go through sing-quic's QUICOptions: they build a quic.Config directly,
// so the QUICOptions half cannot reach them. This is the same four numbers applied one level lower.
//
// # The two exceptions
//
//   - legacyStream / legacyConnection report that the OPERATOR configured a single-value
//     stream_receive_window / connection_receive_window. That is an explicit configuration for
//     that level, so the policy leaves it alone - the same precedence qtls.ApplyQUICOptions gives,
//     kept at this level because this caller never passes through it.
//   - There is no fingerprint flag. Every consumer of this method owns its handshake parameters;
//     hysteria2 is the one protocol that does not, and it uses ApplyToQUICOptions instead.
//
// A level the policy says nothing about is not touched at all: the normalisation below
// (ceiling raised to the initial window) is a property of the numbers the policy wrote, and a
// caller-constructed config the policy is silent about must stay exactly as it was.
func (w ReceiveWindows) ApplyToQUICConfig(config *quic.Config, legacyStream, legacyConnection bool) bool {
	if config == nil {
		return false
	}
	applied := false
	if !legacyStream && (w.MaxStream != 0 || w.InitialStream != 0) {
		if w.MaxStream != 0 {
			config.MaxStreamReceiveWindow = w.MaxStream
		}
		if w.InitialStream != 0 {
			config.InitialStreamReceiveWindow = w.InitialStream
		}
		// The same monotone normalisation sing-quic and quic-go apply: a ceiling below the window
		// it bounds is raised to it, because the initial window is advertised and cannot be
		// lowered after the handshake.
		config.MaxStreamReceiveWindow = max(config.MaxStreamReceiveWindow, config.InitialStreamReceiveWindow)
		applied = true
	}
	if !legacyConnection && (w.MaxConnection != 0 || w.InitialConnection != 0) {
		if w.MaxConnection != 0 {
			config.MaxConnectionReceiveWindow = w.MaxConnection
		}
		if w.InitialConnection != 0 {
			config.InitialConnectionReceiveWindow = w.InitialConnection
		}
		config.MaxConnectionReceiveWindow = max(config.MaxConnectionReceiveWindow, config.InitialConnectionReceiveWindow)
		applied = true
	}
	return applied
}

// The two windows a Chrome-parroting connection advertises, and therefore the floor its auto-tuning
// ceilings are raised to.
//
// quic-go pins them privately (`quic-go/chrome_parrot.go:14-15`: chromeInitialMaxStreamData =
// 6291456, chromeInitialMaxData = 15728640) and exports no accessor, so they are repeated here for
// the report in EffectiveWindows. They are what a peer sees for any connection using the browser
// fingerprint - hysteria2's default - which is why a policy that lowers the initial windows there
// reaches nothing.
const (
	chromeInitialMaxStreamData = 6 << 20
	chromeInitialMaxData       = 15 << 20
)

// Effective is the four receive windows a connection will actually run with, as opposed to the four
// a policy asked for.
//
// It exists because those are not the same numbers, and the default iOS Network Extension
// deployment is the case where they differ most: with the browser fingerprint on, the policy's
// grants never leave the process and its ceilings are the hysteria2 defaults.
type Effective struct {
	InitialStream     uint64
	InitialConnection uint64
	MaxStream         uint64
	MaxConnection     uint64
	// CeilingsRaised reports that at least one maximum ended up above the value the caller
	// configured, because both normalisation layers raise a ceiling to the window it starts from.
	// It is the observable difference between "the policy set this ceiling" and "the policy asked
	// and was overruled".
	CeilingsRaised bool
}

// EffectiveWindows reports what a hysteria2 dial with these options will actually run with.
//
// It is hysteria2-specific by construction - step 2 below is that client's base config - and that
// is deliberate: the policy has exactly one consumer today, and a generic version would have to
// take the base as a parameter, which is the kind of extra seam that hides the difference it exists
// to report. A second protocol must state its own base rather than reuse this base silently.
//
// The input is the options struct the outbound hands to quic-go - after ApplyCeilings/ApplyGrants
// have written into it - not the policy, so the numbers are read from the same values that reach
// the wire rather than re-derived from the policy. Three things sit between the policy and the
// wire, and this function reproduces them in this order:
//
//  1. The base config the hysteria2 client builds (`sing-quic/hysteria2/client.go:92-103`): the
//     hysteria protocol defaults, 8 MiB stream / 20 MiB connection, for BOTH the initial and the
//     maximum window. They are imported, not copied.
//  2. sing-quic's ApplyQUICOptions (`sing-quic/quic.go:84-114`), which is RUN and not
//     reimplemented: it gives a legacy single-value window precedence over the split fields and
//     raises each ceiling to its initial window.
//  3. quic-go's populateConfig, mirrored for the ChromeParrot branch only
//     (`quic-go/config.go:109-125`): both initial windows are replaced with the prototype's 6/15 MiB
//     and each ceiling is raised to them. A mirror, because the function is unexported and the
//     constants are private; the numbers are the same ones it uses.
//
// Outside the ChromeParrot branch populateConfig only fills fields that are zero, and the base above
// fills all four, so nothing there can change these values.
func EffectiveWindows(options qtls.QUICOptions, chromeParrot bool) Effective {
	// Step 1: the hysteria2 client's starting point, then step 2, the real sing-quic pass.
	config := quic.Config{
		InitialStreamReceiveWindow:     hysteria.DefaultStreamReceiveWindow,
		MaxStreamReceiveWindow:         hysteria.DefaultStreamReceiveWindow,
		InitialConnectionReceiveWindow: hysteria.DefaultConnReceiveWindow,
		MaxConnectionReceiveWindow:     hysteria.DefaultConnReceiveWindow,
		ChromeParrot:                   chromeParrot,
	}
	qtls.ApplyQUICOptions(&config, options)

	// What the caller configured, for the "was it raised" report: the legacy single value wins
	// here exactly as it does in ApplyQUICOptions.
	writtenMaxStream := options.MaxStreamReceiveWindow
	if options.StreamReceiveWindow != 0 {
		writtenMaxStream = options.StreamReceiveWindow
	}
	writtenMaxConnection := options.MaxConnectionReceiveWindow
	if options.ConnectionReceiveWindow != 0 {
		writtenMaxConnection = options.ConnectionReceiveWindow
	}

	if chromeParrot {
		// quic-go/config.go:117-118 and :123-124.
		config.InitialStreamReceiveWindow = chromeInitialMaxStreamData
		config.InitialConnectionReceiveWindow = chromeInitialMaxData
		config.MaxStreamReceiveWindow = max(config.MaxStreamReceiveWindow, config.InitialStreamReceiveWindow)
		config.MaxConnectionReceiveWindow = max(config.MaxConnectionReceiveWindow, config.InitialConnectionReceiveWindow)
	}

	return Effective{
		InitialStream:     config.InitialStreamReceiveWindow,
		InitialConnection: config.InitialConnectionReceiveWindow,
		MaxStream:         config.MaxStreamReceiveWindow,
		MaxConnection:     config.MaxConnectionReceiveWindow,
		CeilingsRaised: (writtenMaxStream != 0 && config.MaxStreamReceiveWindow > writtenMaxStream) ||
			(writtenMaxConnection != 0 && config.MaxConnectionReceiveWindow > writtenMaxConnection),
	}
}

// String renders the effective windows the same way ReceiveWindows.String renders the policy, so
// the two can sit next to each other in one log line and be compared, plus the one fact a reader
// cannot see from four numbers: whether the ceilings are above what was configured.
func (e Effective) String() string {
	rendered := "initial stream " + byteformats.FormatMemoryBytes(e.InitialStream) +
		", initial connection " + byteformats.FormatMemoryBytes(e.InitialConnection) +
		", maximum stream " + byteformats.FormatMemoryBytes(e.MaxStream) +
		", maximum connection " + byteformats.FormatMemoryBytes(e.MaxConnection)
	if e.CeilingsRaised {
		rendered += " (ceilings raised above the configured maximums)"
	}
	return rendered
}

// FromContext returns the policy the owning Box installed, if any.
//
// The second result distinguishes "no policy" from "a policy that says nothing": every window of
// the zero value is a window the policy does not name, and a protocol that treated absence as an
// empty policy would still be correct - but a caller that wants to log which policy was chosen has
// to be able to tell the two apart.
func FromContext(ctx context.Context) (ReceiveWindows, bool) {
	windows := service.FromContext[*ReceiveWindows](ctx)
	if windows == nil {
		return ReceiveWindows{}, false
	}
	return *windows, true
}

// NewContext registers a policy in a context, for the owner and for tests that build a box by hand.
func NewContext(ctx context.Context, windows ReceiveWindows) context.Context {
	copied := windows
	return service.ContextWith(ctx, &copied)
}

// String renders the policy for the one place a reader looks for it: the outbound's own log line,
// which says which windows a connection will ask for instead of leaving it to be inferred from a
// configuration file that may not have mentioned them at all.
func (w ReceiveWindows) String() string {
	return "initial stream " + byteformats.FormatMemoryBytes(w.InitialStream) +
		", initial connection " + byteformats.FormatMemoryBytes(w.InitialConnection) +
		", maximum stream " + byteformats.FormatMemoryBytes(w.MaxStream) +
		", maximum connection " + byteformats.FormatMemoryBytes(w.MaxConnection)
}
