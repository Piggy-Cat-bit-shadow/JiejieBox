package trusttunnel

// F2 follow-up: the client bound is in bytes, not runes or valid UTF-8. The official endpoint
// accepts at most 65434 - 2*len(appName) payload bytes for the app name it receives; anything over
// 255 bytes is not a legal app name at all. These tests pin construction, frame encoding, and both
// PacketConn write entry points at the exact boundary for empty, multibyte, invalid-UTF-8 and
// maximum-length names. The server decoder keeps the wider protocol bound and is tested separately.

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func TestClientAppNameIsBoundedInBytes(t *testing.T) {
	validNames := []string{
		"",
		"r26-audit",
		"é",
		strings.Repeat("é", 127),   // 254 bytes, not 127
		string([]byte{0xff, 0xfe}), // invalid UTF-8, still two bytes
		strings.Repeat("a", MaxAppNameSize),
	}
	for _, appName := range validNames {
		limit := MaxClientPayloadSize(appName)
		require.Equal(t, 65434-2*len(appName), limit, "appName %q has %d bytes", appName, len(appName))
		payload := bytes.Repeat([]byte{byte(len(appName))}, limit)
		frame := encodeClient(t, M.ParseSocksaddr("1.1.1.1:1"), M.ParseSocksaddr("2.2.2.2:2"), appName, payload)
		reader := frameReader{reader: bytes.NewReader(frame)}
		_, _, decoded, err := reader.ReadClientFrame()
		require.NoError(t, err)
		require.Equal(t, limit, decoded.Len())
		decoded.Release()

		over := buf.NewSize(ClientFrameHeadroom(appName) + limit + 1)
		over.Advance(ClientFrameHeadroom(appName))
		over.Extend(limit + 1)
		require.ErrorIs(t, EncodeClientFrame(over, M.Socksaddr{}, M.ParseSocksaddr("1.1.1.1:1"), appName), errFrameTooLarge)
		over.Release()
	}

	for _, appName := range []string{strings.Repeat("a", MaxAppNameSize+1), strings.Repeat("é", MaxAppNameSize/2+1)} {
		require.Greater(t, len(appName), MaxAppNameSize, "byte length, not rune count, is the limit")
		require.Equal(t, 0, MaxClientPayloadSize(appName))

		// EncodeClientFrame refuses before reading the payload length.
		over := buf.NewSize(ClientFrameHeadroom(appName) + 1)
		over.Advance(ClientFrameHeadroom(appName))
		over.Extend(1)
		require.Error(t, EncodeClientFrame(over, M.Socksaddr{}, M.ParseSocksaddr("1.1.1.1:1"), appName))
		over.Release()

		// NewClient refuses at construction for both ASCII and multibyte overlong names.
		serverTLS, clientTLS := newTestTLS(t)
		_ = serverTLS
		_, err := NewClient(ClientOptions{
			Dialer:    &testDialer{},
			Server:    M.ParseSocksaddr("127.0.0.1:1"),
			TLSConfig: clientTLS,
			Username:  testUsername,
			Password:  testPassword,
			AppName:   appName,
		})
		require.Error(t, err)
		require.ErrorContains(t, err, "application name longer than")
	}
}

func TestPacketConnPayloadBoundaryForAppNames(t *testing.T) {
	appNames := []string{
		"r26-audit",
		"é",
		strings.Repeat("é", 64), // 128 bytes
		strings.Repeat("a", MaxAppNameSize),
	}
	destination := M.ParseSocksaddr("127.0.0.1:20000")
	for _, appName := range appNames {
		appName := appName
		t.Run(strings.ReplaceAll(strings.ToValidUTF8(appName, "?"), "\"", "'"), func(t *testing.T) {
			server := startTestServer(t, ProtocolHTTP2)
			client := server.newClient(t, ProtocolHTTP2, testPassword, &testDialer{}, func(options *ClientOptions) {
				options.AppName = appName
			})
			packetConn, err := client.ListenPacket(testContext(t))
			require.NoError(t, err)
			defer packetConn.Close()

			limit := MaxClientPayloadSize(appName)
			payload := bytes.Repeat([]byte{byte(len(appName))}, limit)

			// WriteTo accepts exactly the limit.
			n, err := packetConn.WriteTo(payload, destination.UDPAddr())
			require.NoError(t, err)
			require.Equal(t, limit, n)
			reply := buf.NewSize(MaxPayloadSize)
			source, err := packetConn.ReadPacket(reply)
			require.NoError(t, err)
			require.Equal(t, destination, source)
			require.Equal(t, limit, reply.Len())
			require.Equal(t, payload, reply.Bytes())
			reply.Release()

			// WritePacket (the owned-buffer entry point) accepts the same limit.
			buffer := buf.NewSize(packetConn.FrontHeadroom() + limit)
			buffer.Advance(packetConn.FrontHeadroom())
			buffer.Extend(limit)
			require.NoError(t, packetConn.WritePacket(buffer, destination))
			reply = buf.NewSize(MaxPayloadSize)
			source, err = packetConn.ReadPacket(reply)
			require.NoError(t, err)
			require.Equal(t, destination, source)
			require.Equal(t, limit, reply.Len())
			reply.Release()

			// Both write entry points reject limit+1 locally and leave the stream usable.
			_, err = packetConn.WriteTo(make([]byte, limit+1), destination.UDPAddr())
			require.ErrorIs(t, err, errFrameTooLarge)
			over := buf.NewSize(packetConn.FrontHeadroom() + limit + 1)
			over.Advance(packetConn.FrontHeadroom())
			over.Extend(limit + 1)
			require.ErrorIs(t, packetConn.WritePacket(over, destination), errFrameTooLarge)

			_, err = packetConn.WriteTo([]byte("still-usable"), destination.UDPAddr())
			require.NoError(t, err)
			small := buf.NewSize(64)
			source, err = packetConn.ReadPacket(small)
			require.NoError(t, err)
			require.Equal(t, destination, source)
			require.Equal(t, "still-usable", string(small.Bytes()))
			small.Release()
		})
	}
}
