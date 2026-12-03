//go:build with_naive_outbound

package naive

import (
	"context"
	"testing"

	"github.com/sagernet/cronet-go"
	"github.com/stretchr/testify/require"
)

// Tests that guard the cronet-go dependency itself.
//
// The macOS Naive outbound's padding codec lives in cronet-go, not in this
// repository, so nothing here can fix it by editing local files - but a test CAN
// detect that the pinned revision has regressed. Without this, a future `go get -u`
// or a dropped replace directive would silently restore the old segmentation, and
// the failure would only appear as stream corruption against a real server.

// TestPinnedCronetCodecHasSafeFrameGeometry is the regression guard for the
// dependency.
//
// The bug it detects: cronet-go's client codec chunked the payload at 65535 and then
// appended a 3-byte header plus up to 255 bytes of padding, emitting frames of up to
// 65793 bytes against the reference ceiling of 65536, and advertised
// writerMTU 65535 (geometry 3 + 65535 + 255 = 65793). Measured against the unfixed
// revision, one 65535-byte write produced a 65723-byte frame.
//
// This test asserts the properties from the outside, using only cronet-go's exported
// surface where possible, so it keeps working as long as the codec is reachable.
func TestPinnedCronetCodecHasSafeFrameGeometry(t *testing.T) {
	t.Parallel()

	// The reserved-header policy must exist and behave case-insensitively. Its
	// absence means the pin points at a revision predating the fix.
	require.True(t, cronet.IsReservedNaiveHeader("Padding"),
		"the pinned cronet-go must expose the reserved-header policy; if this fails, "+
			"the replace directive is missing or points at an unfixed revision")
	require.True(t, cronet.IsReservedNaiveHeader("padding"),
		"reserved-header matching must be case-insensitive")
	require.True(t, cronet.IsReservedNaiveHeader("-connect-authority"))
	require.False(t, cronet.IsReservedNaiveHeader("X-Test"),
		"ordinary headers must not be treated as reserved")
	require.NoError(t, cronet.ValidateExtraHeaders(map[string]string{"X-Test": "abc"}))
	require.Error(t, cronet.ValidateExtraHeaders(map[string]string{"Padding": ""}),
		`extra_headers {"Padding": ""} must be rejected: it desynchronises the framing`)

	// The geometry the pinned codec advertises must fit the reference ceiling:
	//
	//	frontHeadroom + WriterMTU + RearHeadroom == 65536
	//
	// These numbers come FROM the pinned dependency, not from constants restated here. The previous
	// version of this block computed 65536-3-255 and asserted it was 65278, which is true in any
	// revision and could never fail - it was pinning arithmetic in this file, not the codec. A
	// NaiveConn cannot be built without a live Cronet stream, but the three geometry methods are
	// exported on the type and are computed from the module's framing constants, so the value is
	// readable from a NaiveConn constructed without one.
	//
	// The unfixed codec advertised 3 + 65535 + 255 = 65793; the guard must fail on it again if a
	// future pin brings it back.
	geometry, ok := cronet.NewNaiveConn(context.Background(), nil, nil).(interface {
		FrontHeadroom() int
		RearHeadroom() int
		WriterMTU() int
	})
	require.True(t, ok, "the pinned cronet-go must keep the codec geometry readable on its NaiveConn")
	const maxFrameSize = 65536
	frontHeadroom := geometry.FrontHeadroom()
	writerMTU := geometry.WriterMTU()
	rearHeadroom := geometry.RearHeadroom()
	require.Equal(t, maxFrameSize, frontHeadroom+writerMTU+rearHeadroom,
		"the pinned codec must advertise a geometry that fits the reference frame ceiling; "+
			"front=%d writerMTU=%d rear=%d", frontHeadroom, writerMTU, rearHeadroom)
	require.Equal(t, 3, frontHeadroom, "the frame header is 3 bytes")
	require.Equal(t, 255, rearHeadroom, "the padding window is 0..255 bytes")
	require.LessOrEqual(t, writerMTU, maxFrameSize-frontHeadroom-rearHeadroom,
		"writerMTU must leave room for its own header and the maximum padding")

	// ValidateExtraHeaders must be wired into the constructor, not merely exported.
	// NewNaiveClient needs the native library to get past checkLibrary, but the
	// header check runs BEFORE it, which is what makes this observable without a
	// runtime.
	_, err := cronet.NewNaiveClient(cronet.NaiveClientOptions{
		ExtraHeaders: map[string]string{"Padding": ""},
	})
	require.Error(t, err,
		"NewNaiveClient must reject a reserved extra header before doing anything else")
	require.Contains(t, err.Error(), "Padding",
		"the rejection must name the offending header; got: %v", err)
}

// TestReservedHeaderPolicyIsTheSameInBothDirections ties the sing-box validator to
// cronet-go's, so the two cannot drift.
func TestReservedHeaderPolicyIsTheSameInBothDirections(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"Padding", "padding", "PADDING",
		"Proxy-Authorization", "proxy-authorization",
		"-connect-authority", "-CONNECT-AUTHORITY",
		"-force-quic", "-network-isolation-key",
	} {
		require.True(t, cronet.IsReservedNaiveHeader(name), "%q must be reserved", name)
		require.Error(t, validateReservedExtraHeaders(map[string][]string{name: {"x"}}),
			"sing-box must also reject %q", name)
	}
	for _, name := range []string{"X-Test", "User-Agent", "Padding-Extra", "pad"} {
		require.False(t, cronet.IsReservedNaiveHeader(name), "%q must not be reserved", name)
		require.NoError(t, validateReservedExtraHeaders(map[string][]string{name: {"x"}}),
			"sing-box must also accept %q", name)
	}
}
