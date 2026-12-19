//go:build with_quic

package tuic

// M05, TUIC's half.
//
// TUIC was the second consumer the Box policy never reached: the outbound built its QUICOptions
// inline and only the path-capacity fields were filled. Unlike hysteria2, TUIC owns its handshake
// transport parameters (nothing in its path can set ChromeParrot), so BOTH halves of the policy
// apply - the advertised grants and the local ceilings.

import (
	"context"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

// TestTUICOutboundReadsTheBoxReceiveWindowPolicy drives the function the real outbound calls, with
// the policy in the construction context.
func TestTUICOutboundReadsTheBoxReceiveWindowPolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)

	quicOptions, err := buildOutboundQUICOptions(ctx, nil, option.TUICOutboundOptions{
		QUICOptions: option.QUICOptions{
			InitialPacketSize:        1232,
			InitialPacketSizeCeiling: 1232,
			DisablePathMTUDiscovery:  true,
		},
	})
	require.NoError(t, err)

	require.Equal(t, windows.InitialStream, quicOptions.InitialStreamReceiveWindow,
		"the advertised stream grant must come from the policy; TUIC has no fingerprint that could "+
			"replace it after the fact")
	require.Equal(t, windows.InitialConnection, quicOptions.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxStream, quicOptions.MaxStreamReceiveWindow)
	require.Equal(t, windows.MaxConnection, quicOptions.MaxConnectionReceiveWindow)

	// The path-capacity fields are a different statement and must keep their values.
	require.Equal(t, 1232, quicOptions.InitialPacketSize)
	require.Equal(t, 1232, quicOptions.InitialPacketSizeCeiling)
	require.True(t, quicOptions.DisablePathMTUDiscovery)
}

// TestTUICOutboundKeepsTheLibraryWindowsWithNoPolicy is the compatibility half: a Box without a
// platform budget leaves all four windows at zero, which is how the pinned client's own defaults
// apply.
func TestTUICOutboundKeepsTheLibraryWindowsWithNoPolicy(t *testing.T) {
	quicOptions, err := buildOutboundQUICOptions(context.Background(), nil, option.TUICOutboundOptions{})
	require.NoError(t, err)
	require.Zero(t, quicOptions.InitialStreamReceiveWindow)
	require.Zero(t, quicOptions.MaxStreamReceiveWindow)
	require.Zero(t, quicOptions.InitialConnectionReceiveWindow)
	require.Zero(t, quicOptions.MaxConnectionReceiveWindow)
}

// TestTheTUICPolicyReachesTheQUICConfig is the second half of the chain: the option set the
// outbound builds is applied by the SAME sing-quic applier the pinned TUIC client calls, so the
// numbers above are the numbers that reach quic.Config.
func TestTheTUICPolicyReachesTheQUICConfig(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	quicOptions, err := buildOutboundQUICOptions(quicpolicy.NewContext(context.Background(), windows),
		nil, option.TUICOutboundOptions{})
	require.NoError(t, err)

	quicConfig := &quic.Config{EnableDatagrams: true}
	qtls.ApplyQUICOptions(quicConfig, quicOptions)

	require.Equal(t, windows.InitialStream, quicConfig.InitialStreamReceiveWindow)
	require.Equal(t, windows.MaxStream, quicConfig.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, quicConfig.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxConnection, quicConfig.MaxConnectionReceiveWindow)
	require.False(t, quicConfig.ChromeParrot,
		"the premise of applying both halves: nothing in the TUIC path pins a browser fingerprint")
}
