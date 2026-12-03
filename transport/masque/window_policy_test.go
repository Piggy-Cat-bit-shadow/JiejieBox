//go:build with_quic

package masque

import (
	"testing"

	"github.com/sagernet/sing-box/common/httpclient"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/byteformats"

	"github.com/stretchr/testify/require"
)

func masqueMemoryBytes(t *testing.T, literal string) *byteformats.MemoryBytes {
	t.Helper()
	var memory byteformats.MemoryBytes
	require.NoError(t, memory.UnmarshalJSON([]byte(literal)))
	return &memory
}

// TestTheMasqueDataPlaneInstallsThePinnedQUICReceiveWindows closes the one gap the window half of
// B3-03 had: quic_single_slow_stream_test.go proves what the PINNED quic-go does with explicit
// receive windows, but nothing asserted that the MASQUE data plane's own options reach those
// fields. The chain is protocol/masque HTTP3Options -> transport/http's HTTP/3 client
// (client_h3.go: newHTTP3Client calls httpclient.NewQUICConfig) -> the pinned quic-go
// quic.Config receive-window fields. This test pins the middle of that chain, which is the part
// the kernel owns; the pin owns the enforcement.
//
// The four fields are fork additions to quic.Config (upstream quic-go has no knob there), so a pin
// that renamed or dropped one would otherwise surface only as a window the operator did not ask
// for.
func TestTheMasqueDataPlaneInstallsThePinnedQUICReceiveWindows(t *testing.T) {
	streamWindow := masqueMemoryBytes(t, "8388608")      // 8 MiB
	connectionWindow := masqueMemoryBytes(t, "20971520") // 20 MiB
	config := httpclient.NewQUICConfig(option.QUICOptions{HTTP2Options: option.HTTP2Options{
		StreamReceiveWindow:     streamWindow,
		ConnectionReceiveWindow: connectionWindow,
	}})

	require.Equal(t, uint64(8388608), config.InitialStreamReceiveWindow,
		"the stream receive window the operator configured must be the initial stream window")
	require.Equal(t, uint64(8388608), config.MaxStreamReceiveWindow,
		"a configured stream window must not be allowed to grow past itself")
	require.Equal(t, uint64(20971520), config.InitialConnectionReceiveWindow,
		"the connection receive window the operator configured must be the initial connection window")
	require.Equal(t, uint64(20971520), config.MaxConnectionReceiveWindow,
		"a configured connection window must not be allowed to grow past itself")

	// An operator who configured no window must inherit the PINNED library's policy, not a kernel
	// default: the pinned quic-go substitutes its protocol defaults for zero fields, and the
	// saturation test above is what proves those defaults are actually enforced. A kernel default
	// written here would silently replace the pin's window policy for every MASQUE tunnel.
	unset := httpclient.NewQUICConfig(option.QUICOptions{})
	require.Zero(t, unset.InitialStreamReceiveWindow,
		"an unset stream window must stay zero so the pinned quic-go's default applies")
	require.Zero(t, unset.MaxStreamReceiveWindow,
		"an unset stream window must stay zero so the pinned quic-go's default applies")
	require.Zero(t, unset.InitialConnectionReceiveWindow,
		"an unset connection window must stay zero so the pinned quic-go's default applies")
	require.Zero(t, unset.MaxConnectionReceiveWindow,
		"an unset connection window must stay zero so the pinned quic-go's default applies")
}
