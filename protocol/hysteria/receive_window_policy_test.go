package hysteria

// M05's last consumer: hysteria v1.
//
// The 02 lane wired the Box's QUIC receive-window policy into TUIC, MASQUE, v2rayquic and
// common/httpclient's HTTP/3 transport, and left hysteria v1 out as a scoped decision. It is the
// same contract and the same shape of construction point: the outbound built its QUICOptions inline
// and only the operator's own windows were filled.
//
// Unlike hysteria2, v1 does NOT present a browser fingerprint. `sing-quic/hysteria/client.go`
// builds its quic.Config from a literal, applies the QUICOptions with qtls.ApplyQUICOptions, and
// never sets ChromeParrot - so both halves of the policy apply: the advertised grants are the ones
// that reach the wire, and the local ceilings are not silently raised by a prototype's transport
// parameters.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	"github.com/sagernet/sing-quic/hysteria"
	"github.com/sagernet/sing/common/byteformats"

	"github.com/stretchr/testify/require"
)

// TestHysteriaOutboundReadsTheBoxReceiveWindowPolicy drives the function the real outbound calls,
// with the policy in the construction context.
func TestHysteriaOutboundReadsTheBoxReceiveWindowPolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)

	quicOptions, err := buildOutboundQUICOptions(ctx, nil, option.HysteriaOutboundOptions{})
	require.NoError(t, err)

	require.Equal(t, windows.InitialStream, quicOptions.InitialStreamReceiveWindow,
		"the advertised stream grant must come from the policy; hysteria v1 has no fingerprint that "+
			"could replace it after the fact")
	require.Equal(t, windows.InitialConnection, quicOptions.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxStream, quicOptions.MaxStreamReceiveWindow)
	require.Equal(t, windows.MaxConnection, quicOptions.MaxConnectionReceiveWindow)
}

// TestHysteriaOutboundKeepsTheLibraryWindowsWithNoPolicy is the compatibility half: a Box without a
// platform budget leaves all four windows at zero, which is how the pinned client's own defaults
// apply.
func TestHysteriaOutboundKeepsTheLibraryWindowsWithNoPolicy(t *testing.T) {
	quicOptions, err := buildOutboundQUICOptions(context.Background(), nil, option.HysteriaOutboundOptions{})
	require.NoError(t, err)
	require.Zero(t, quicOptions.InitialStreamReceiveWindow)
	require.Zero(t, quicOptions.MaxStreamReceiveWindow)
	require.Zero(t, quicOptions.InitialConnectionReceiveWindow)
	require.Zero(t, quicOptions.MaxConnectionReceiveWindow)
}

// TestTheHysteriaPolicyReachesTheQUICConfig is the second half of the chain: the option set the
// outbound builds is applied by the SAME sing-quic applier the pinned hysteria v1 client calls, so
// the numbers above are the numbers that reach quic.Config.
func TestTheHysteriaPolicyReachesTheQUICConfig(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	quicOptions, err := buildOutboundQUICOptions(quicpolicy.NewContext(context.Background(), windows),
		nil, option.HysteriaOutboundOptions{})
	require.NoError(t, err)

	// The pinned client's literal (sing-quic/hysteria/client.go:71-80), reproduced here so the
	// assertion starts from the same base the client does.
	quicConfig := &quic.Config{
		EnableDatagrams:                true,
		InitialStreamReceiveWindow:     hysteria.DefaultStreamReceiveWindow,
		MaxStreamReceiveWindow:         hysteria.DefaultStreamReceiveWindow,
		InitialConnectionReceiveWindow: hysteria.DefaultConnReceiveWindow,
		MaxConnectionReceiveWindow:     hysteria.DefaultConnReceiveWindow,
		MaxIdleTimeout:                 hysteria.DefaultMaxIdleTimeout,
		KeepAlivePeriod:                hysteria.DefaultKeepAlivePeriod,
	}
	qtls.ApplyQUICOptions(quicConfig, quicOptions)

	require.Equal(t, windows.InitialStream, quicConfig.InitialStreamReceiveWindow)
	require.Equal(t, windows.MaxStream, quicConfig.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, quicConfig.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxConnection, quicConfig.MaxConnectionReceiveWindow)
	require.False(t, quicConfig.ChromeParrot,
		"the premise of applying both halves: nothing in the hysteria v1 path pins a browser "+
			"fingerprint")
}

// TestTheLegacyHysteriaWindowStillWins pins the operator's explicit configuration over the policy,
// which is the precedence qtls.ApplyQUICOptions documents: the legacy single-value window is set on
// the QUICOptions struct and therefore wins at the level it names.
func TestTheLegacyHysteriaWindowStillWins(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	var legacyStream byteformats.MemoryBytes
	require.NoError(t, json.Unmarshal([]byte("65536"), &legacyStream))
	quicOptions, err := buildOutboundQUICOptions(quicpolicy.NewContext(context.Background(), windows),
		nil, option.HysteriaOutboundOptions{
			QUICOptions: option.QUICOptions{
				HTTP2Options: option.HTTP2Options{
					StreamReceiveWindow: &legacyStream,
				},
			},
		})
	require.NoError(t, err)
	require.EqualValues(t, 65536, quicOptions.StreamReceiveWindow,
		"the legacy single-value window must be passed through untouched")

	quicConfig := &quic.Config{}
	qtls.ApplyQUICOptions(quicConfig, quicOptions)
	require.EqualValues(t, 65536, quicConfig.MaxStreamReceiveWindow,
		"the operator's explicit window wins over the policy at the level it names")
}
