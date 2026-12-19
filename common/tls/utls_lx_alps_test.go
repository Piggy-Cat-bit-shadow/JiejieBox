//go:build with_utls

package tls

import (
	"context"
	"encoding/binary"
	"net"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

func rawClientHelloExtensionTypes(t *testing.T, raw []byte) []uint16 {
	t.Helper()
	offset := 0
	if len(raw) >= 4 && raw[0] == 1 {
		length := int(raw[1])<<16 | int(raw[2])<<8 | int(raw[3])
		require.GreaterOrEqual(t, len(raw), 4+length)
		offset = 4
	}
	remaining := func() int { return len(raw) - offset }
	require.GreaterOrEqual(t, remaining(), 34)
	offset += 2 + 32 // legacy_version + random
	require.GreaterOrEqual(t, remaining(), 1)
	offset += 1 + int(raw[offset]) // session_id
	require.GreaterOrEqual(t, remaining(), 2)
	offset += 2 + int(binary.BigEndian.Uint16(raw[offset:])) // cipher_suites
	require.GreaterOrEqual(t, remaining(), 1)
	offset += 1 + int(raw[offset]) // compression_methods
	if remaining() == 0 {
		return nil
	}
	require.GreaterOrEqual(t, remaining(), 2)
	extensionLength := int(binary.BigEndian.Uint16(raw[offset:]))
	offset += 2
	end := offset + extensionLength
	require.Equal(t, len(raw), end, "ClientHello must end with its extension block")

	var types []uint16
	for offset < end {
		require.GreaterOrEqual(t, end-offset, 4)
		extensionType := binary.BigEndian.Uint16(raw[offset:])
		length := int(binary.BigEndian.Uint16(raw[offset+2:]))
		offset += 4
		require.LessOrEqual(t, offset+length, end)
		types = append(types, extensionType)
		offset += length
	}
	require.Equal(t, end, offset)
	return types
}

// A Chrome preset carries ALPS application_settings for h2. Restricting ALPN
// to http/1.1 through lxUTLSConn must rewrite the actual built ClientHello so
// no extension still advertises h2, not just mutate the ALPN extension object.
func TestLXApplyALPNFiltersALPSInBuiltClientHello(t *testing.T) {
	config, err := newUTLSClient(context.Background(), log.NewNOPFactory().Logger(), "example.com:443", option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.com",
		Insecure:   true,
		ALPN:       []string{"http/1.1"},
		UTLS: &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: "chrome",
		},
	}, false)
	require.NoError(t, err)
	rawConn, peer := net.Pipe()
	t.Cleanup(func() {
		_ = rawConn.Close()
		_ = peer.Close()
	})
	wrapped, err := config.Client(rawConn)
	require.NoError(t, err)
	lx, ok := wrapped.(*lxUTLSConn)
	require.True(t, ok, "uTLS client must use the one-shot release wrapper")

	// Precondition: the unmodified preset really contains an ALPS extension.
	require.NoError(t, lx.UConn.BuildHandshakeState())
	require.NotNil(t, lx.UConn.HandshakeState.Hello)
	before := rawClientHelloExtensionTypes(t, lx.UConn.HandshakeState.Hello.Raw)
	require.True(t, slices.Contains(before, uint16(17513)) || slices.Contains(before, uint16(17613)),
		"fixture did not contain the Chrome ALPS extension; types=%v", before)

	require.NoError(t, lxApplyALPN(lx.UConn, lx.nextProtos))
	after := rawClientHelloExtensionTypes(t, lx.UConn.HandshakeState.Hello.Raw)
	require.False(t, slices.Contains(after, uint16(17513)), "raw ClientHello still offers ALPS h2 via codepoint 17513: %v", after)
	require.False(t, slices.Contains(after, uint16(17613)), "raw ClientHello still offers ALPS h2 via codepoint 17613: %v", after)

	var alpn *utls.ALPNExtension
	for _, extension := range lx.UConn.Extensions {
		if current, ok := extension.(*utls.ALPNExtension); ok {
			alpn = current
		}
	}
	require.NotNil(t, alpn)
	require.Equal(t, []string{"http/1.1"}, alpn.AlpnProtocols)
}
