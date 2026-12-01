package quicpolicy

import (
	"testing"

	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

// The observable contract of the log line: the values printed as "effective" are the ones the
// connection runs with, not a second copy of the policy.
//
// The first case is the default iOS Network Extension deployment: hysteria2 presents the browser
// fingerprint unless `disable_chrome_parrot` is set, so the policy's grants never reach the wire
// (the connection advertises Chrome's 6 MiB / 15 MiB) and its 8 MiB / 20 MiB ceilings are exactly
// the hysteria2 defaults. The policy therefore changes no number at all, and this test is what makes
// that a stated fact instead of an inference from three packages' source.
func TestEffectiveWindowsDefaultPolicyChangesNothingUnderTheFingerprint(t *testing.T) {
	windows := DefaultNetworkExtensionReceiveWindows()

	// How protocol/hysteria2/outbound.go fills its options: ceilings always, grants only when the
	// handshake parameters are the outbound's own (i.e. with the fingerprint off).
	fingerprinted := qtls.QUICOptions{}
	windows.ApplyCeilings(&fingerprinted)
	effective := EffectiveWindows(fingerprinted, true)
	require.Equal(t, uint64(6<<20), effective.InitialStream, "the fingerprint's own initial stream window")
	require.Equal(t, uint64(15<<20), effective.InitialConnection, "the fingerprint's own initial connection window")
	require.Equal(t, uint64(8<<20), effective.MaxStream, "the policy's 8 MiB is also the hysteria2 default")
	require.Equal(t, uint64(20<<20), effective.MaxConnection, "the policy's 20 MiB is also the hysteria2 default")
	require.False(t, effective.CeilingsRaised)

	own := qtls.QUICOptions{}
	windows.ApplyCeilings(&own)
	windows.ApplyGrants(&own)
	effective = EffectiveWindows(own, false)
	require.Equal(t, uint64(1<<20), effective.InitialStream, "without the fingerprint the policy's grant is the one dialed")
	require.Equal(t, uint64(12<<20), effective.InitialConnection)
	require.Equal(t, uint64(8<<20), effective.MaxStream)
	require.Equal(t, uint64(20<<20), effective.MaxConnection)
	require.False(t, effective.CeilingsRaised)
}

// "A ceiling is always safe" was the claim this replaces: a ceiling below the window it bounds does
// not produce a smaller window, it produces no change, because both layers raise it. This is the
// case the old comment said could not happen.
func TestEffectiveWindowsRaisesACeilingThatSitsBelowTheStartingPoint(t *testing.T) {
	// Below the fingerprint's 6/15 starting point: the ceiling lands at 8 MiB anyway, because it is
	// raised to the window the connection starts from, not to the 4 MiB that was configured.
	options := qtls.QUICOptions{}
	ReceiveWindows{MaxStream: 4 << 20, MaxConnection: 20 << 20}.ApplyCeilings(&options)
	effective := EffectiveWindows(options, true)
	require.Equal(t, uint64(8<<20), effective.MaxStream,
		"a 4 MiB ceiling under a Chrome-parroting connection is raised to the 8 MiB window it bounds")
	require.Equal(t, uint64(20<<20), effective.MaxConnection, "a ceiling above the start is left alone")
	require.True(t, effective.CeilingsRaised, "the report must say the configured ceiling did not take effect")

	// The same raise, from sing-quic's ApplyQUICOptions rather than quic-go's parrot branch: a
	// ceiling below the grant it bounds cannot survive, because the grant is already advertised.
	options = qtls.QUICOptions{}
	raised := ReceiveWindows{InitialStream: 12 << 20, MaxStream: 4 << 20}
	raised.ApplyCeilings(&options)
	raised.ApplyGrants(&options)
	effective = EffectiveWindows(options, false)
	require.Equal(t, uint64(12<<20), effective.MaxStream, "the ceiling cannot sit below the 12 MiB grant")
	require.True(t, effective.CeilingsRaised)
}

// EffectiveWindows must read the real application path, not a model of it: the legacy single-value
// window winning over the split fields is ApplyQUICOptions' contract, so observing it here proves
// that function ran instead of being re-derived.
func TestEffectiveWindowsGoesThroughApplyQUICOptions(t *testing.T) {
	options := qtls.QUICOptions{
		StreamReceiveWindow:            3 << 20,
		InitialStreamReceiveWindow:     1 << 20,
		MaxStreamReceiveWindow:         2 << 20,
		ConnectionReceiveWindow:        9 << 20,
		InitialConnectionReceiveWindow: 1 << 20,
		MaxConnectionReceiveWindow:     2 << 20,
	}
	effective := EffectiveWindows(options, false)
	require.Equal(t, uint64(3<<20), effective.InitialStream, "the legacy single value wins over the split initial field")
	require.Equal(t, uint64(3<<20), effective.MaxStream)
	require.Equal(t, uint64(9<<20), effective.InitialConnection)
	require.Equal(t, uint64(9<<20), effective.MaxConnection)
}

// The log line is the only place an operator sees this, so it must name all four windows and say
// when a ceiling did not take effect.
func TestEffectiveStringNamesEveryWindowAndTheRaise(t *testing.T) {
	unraised := EffectiveWindows(qtls.QUICOptions{}, true).String()
	for _, expected := range []string{"initial stream", "initial connection", "maximum stream", "maximum connection"} {
		require.Contains(t, unraised, expected)
	}
	require.NotContains(t, unraised, "raised")

	raised := EffectiveWindows(qtls.QUICOptions{MaxStreamReceiveWindow: 4 << 20}, true).String()
	require.Contains(t, raised, "raised", "an operator must be able to see that the ceiling was overruled")
}
