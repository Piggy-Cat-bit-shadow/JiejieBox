package dialer

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// ResolveQUICPacketSizing is the one composition rule the three sing-quic
// protocols use. The operator's initial_packet_size_ceiling used to be omitted
// on a direct hysteria2/TUIC dial (only the detour result was forwarded), and a
// detour plus an operator ceiling let the path value alone decide. These rows
// pin both directions and the PMTUD independence.
func TestResolveQUICPacketSizingMatrix(t *testing.T) {
	masque1280 := PathCapacity{InnerMTU: 1280, Known: true}
	masque1500 := PathCapacity{InnerMTU: 1500, Known: true}
	wg1408 := PathCapacity{InnerMTU: 1408, Family: IPFamilyIPv4, EncapsulatedOverhead: 32, Known: true}

	cases := []struct {
		name        string
		initial     int
		ceiling     int
		capacity    PathCapacity
		userDisable bool
		wantInitial int
		wantCeiling int
		wantDisable bool
	}{
		{name: "direct default: zero stays zero", wantInitial: 0, wantCeiling: 0},
		{name: "direct preference only", initial: 1400, wantInitial: 1400, wantCeiling: 0},
		{name: "direct operator ceiling supplies the preference", ceiling: 1232, wantInitial: 1232, wantCeiling: 1232},
		{name: "direct operator ceiling keeps a lower preference", initial: 1200, ceiling: 1232, wantInitial: 1200, wantCeiling: 1232},
		{name: "direct operator ceiling clamps a higher preference", initial: 1400, ceiling: 1232, wantInitial: 1232, wantCeiling: 1232},
		{name: "direct operator ceiling keeps a higher explicit ceiling", initial: 1232, ceiling: 1300, wantInitial: 1232, wantCeiling: 1300},
		{name: "direct user PMTUD policy is kept and does not invent a ceiling", initial: 1400, userDisable: true, wantInitial: 1400, wantCeiling: 0, wantDisable: true},
		{name: "direct operator ceiling does not change the user PMTUD policy", initial: 1400, ceiling: 1232, userDisable: false, wantInitial: 1232, wantCeiling: 1232, wantDisable: false},
		{name: "direct operator ceiling and user PMTUD policy coexist", initial: 1400, ceiling: 1232, userDisable: true, wantInitial: 1232, wantCeiling: 1232, wantDisable: true},
		{name: "detour ceiling supplies the preference", capacity: masque1280, wantInitial: 1232, wantCeiling: 1232, wantDisable: true},
		{name: "detour ceiling clamps the preference", initial: 1400, capacity: masque1280, wantInitial: 1232, wantCeiling: 1232, wantDisable: true},
		{name: "detour keeps a lower preference", initial: 1200, capacity: masque1500, wantInitial: 1200, wantCeiling: 1452, wantDisable: true},
		{name: "detour IPv4 accounting", capacity: wg1408, wantInitial: 1348, wantCeiling: 1348, wantDisable: true},
		{name: "operator ceiling is stricter than the detour", initial: 1400, ceiling: 1232, capacity: masque1500, wantInitial: 1232, wantCeiling: 1232, wantDisable: true},
		{name: "detour ceiling is stricter than the operator", initial: 1400, ceiling: 1300, capacity: masque1280, wantInitial: 1232, wantCeiling: 1232, wantDisable: true},
		{name: "operator ceiling above the detour does not relax it", initial: 0, ceiling: 1400, capacity: masque1280, wantInitial: 1232, wantCeiling: 1232, wantDisable: true},
		{name: "both ceilings with user PMTUD policy", initial: 1452, ceiling: 1300, capacity: masque1500, userDisable: true, wantInitial: 1300, wantCeiling: 1300, wantDisable: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			resolved := ResolveQUICPacketSizing(testCase.initial, testCase.ceiling, testCase.capacity, testCase.userDisable)
			require.Equal(t, testCase.wantInitial, resolved.Initial)
			require.Equal(t, testCase.wantCeiling, resolved.Ceiling)
			require.Equal(t, testCase.wantDisable, resolved.DisablePMTUD)
			require.Equal(t, testCase.initial, resolved.ConfiguredInitial)
			if resolved.Ceiling != 0 {
				require.LessOrEqual(t, resolved.Initial, resolved.Ceiling,
					"the preference is always clamped to the final ceiling")
			}
		})
	}
}

// An operator ceiling below QUIC's 1200-byte minimum is rejected by the option
// validation in the protocols before this function is called; this checks the
// composition does not silently raise it either (it would be an invalid input).
func TestResolveQUICPacketSizingNeverRaisesBelowMinimumCeiling(t *testing.T) {
	resolved := ResolveQUICPacketSizing(1400, 1199, PathCapacity{}, false)
	require.Equal(t, 1199, resolved.Ceiling)
	require.Equal(t, 1199, resolved.Initial)
	require.False(t, resolved.DisablePMTUD)
}
