//go:build with_awg

package wireguard

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// C-3: id/ip/ib used to be validated and then silently dropped in this profile — the masquerade
// generator is not part of this port, so the endpoint came up with no decoy and said nothing. These
// two properties have to hold together: a config that does NOT set the masquerade must render
// exactly as before (with_awg is the default release profile), and a config that DOES set it must
// fail with an error naming the option instead of starting without it.

// TestAWGConfigWithoutMasqueradeRendersUnchanged is the no-regression half, asserted on the exact
// IpcSet text rather than on "no error": every existing with_awg config takes this path, so a change
// to it is a change to the default release profile.
func TestAWGConfigWithoutMasqueradeRendersUnchanged(t *testing.T) {
	lines, err := awgIpcLines(option.AmneziaWGOptions{
		Jc:   4,
		Jmin: 40,
		Jmax: 70,
		S1:   30,
		S2:   40,
		H1:   "114514",
		I1:   "<b 0xf6>",
	})
	require.NoError(t, err)
	require.Equal(t, "\njc=4\njmin=40\njmax=70\ns1=30\ns2=40\nh1=114514\ni1=<b 0xf6>", lines)

	// A plain WireGuard endpoint (no AWG field at all) is untouched too: empty config, no error.
	lines, err = awgIpcLines(option.AmneziaWGOptions{})
	require.NoError(t, err)
	require.Empty(t, lines)
}

// TestAWGMasqueradeOptionsAreRefusedNotIgnored covers all three options on their own and together:
// each one must name itself and the build profile, and none may pass as "rendered nothing".
func TestAWGMasqueradeOptionsAreRefusedNotIgnored(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		options  option.AmneziaWGOptions
		expected []string
		absent   []string
	}{
		{
			name:     "id",
			options:  option.AmneziaWGOptions{Id: "example.com", Jc: 4},
			expected: []string{"`id`"},
			absent:   []string{"`ip`", "`ib`"},
		},
		{
			name:     "ip",
			options:  option.AmneziaWGOptions{Ip: "quic", Jc: 4},
			expected: []string{"`ip`"},
			absent:   []string{"`id`", "`ib`"},
		},
		{
			name:     "ib",
			options:  option.AmneziaWGOptions{Ib: "chrome", Jc: 4},
			expected: []string{"`ib`"},
			absent:   []string{"`id`", "`ip`"},
		},
		{
			name:     "all three",
			options:  option.AmneziaWGOptions{Id: "example.com", Ip: "quic", Ib: "chrome"},
			expected: []string{"`id`", "`ip`", "`ib`"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			lines, err := awgIpcLines(testCase.options)
			require.Error(t, err, "a set masquerade option must not be silently dropped")
			require.Empty(t, lines)
			require.ErrorContains(t, err, "with_awg", "the error must name the build profile")
			require.ErrorContains(t, err, "amneziawg")
			for _, expected := range testCase.expected {
				require.ErrorContains(t, err, expected, "the error must name the option the user set")
			}
			for _, absent := range testCase.absent {
				require.NotContains(t, err.Error(), absent, "the error must not name an option the user did not set")
			}
		})
	}
}

// TestAWGEndpointBuildRefusesMasqueradeOptions is the user-facing half: the check sits in
// awgIpcLines, which NewEndpoint reaches while constructing the endpoint, so `sing-box check` and a
// service start both fail on the config instead of building an endpoint that has no decoy.
func TestAWGEndpointBuildRefusesMasqueradeOptions(t *testing.T) {
	_, err := NewEndpoint(EndpointOptions{
		Context:    pause.WithDefaultManager(context.Background()),
		Logger:     log.NewNOPFactory().Logger(),
		PrivateKey: testPrivateKey,
		AmneziaWG: option.AmneziaWGOptions{
			Id: "example.com",
			Ip: "quic",
			Ib: "chrome",
		},
	})
	require.Error(t, err)
	require.ErrorContains(t, err, "with_awg")
	require.ErrorContains(t, err, "`id`")
	require.ErrorContains(t, err, "`ip`")
	require.ErrorContains(t, err, "`ib`")
}
