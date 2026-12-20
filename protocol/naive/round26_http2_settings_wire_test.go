package naive

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// Round26 protocol audit: the HTTP2Options must change the SETTINGS the server
// actually puts on the wire, over TLS (the ALPN h2 path the Naive client uses)
// and over h2c prior knowledge.
//
// A unit assertion on inbound.http2Server() is not enough: after the Go 1.24+
// net/http migration an http.Server with Protocols.SetHTTP2(true) installs its
// own built-in HTTP/2 server and never reaches the x/net/http2.Server passed to
// h2c.NewHandler. This test opens a real socket, performs the TLS/h2c
// handshake, and reads the server's first SETTINGS frame and connection
// WINDOW_UPDATE.

func round26StartInbound(t *testing.T, useTLS bool, h2Options option.HTTP2Options, masquerade ...*option.Hysteria2Masquerade) (uint16, string) {
	t.Helper()
	directory := t.TempDir()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	certificatePath := filepath.Join(directory, "cert.pem")
	keyPath := filepath.Join(directory, "key.pem")
	require.NoError(t, os.WriteFile(certificatePath, certPEM, 0o600))
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))

	options := option.NaiveInboundOptions{
		ListenOptions: option.ListenOptions{
			Listen:     common.Ptr(badoption.Addr(netip.AddrFrom4([4]byte{127, 0, 0, 1}))),
			ListenPort: 0,
		},
		Network:      "tcp",
		Users:        []auth.User{{Username: "round26", Password: "round26-password"}},
		HTTP2Options: h2Options,
	}
	if len(masquerade) > 0 {
		options.Masquerade = masquerade[0]
	}
	if useTLS {
		options.InboundTLSOptionsContainer = option.InboundTLSOptionsContainer{
			TLS: &option.InboundTLSOptions{
				Enabled:     true,
				ServerName:  "localhost",
				Certificate: []string{string(certPEM)},
				Key:         badoption.Listable[string]{string(keyPEM)},
			},
		}
	}
	created, err := NewInbound(context.Background(), nil, log.NewNOPFactory().NewLogger("round26-naive"), "round26-naive-in", options)
	require.NoError(t, err)
	naiveInbound, ok := created.(*Inbound)
	require.True(t, ok)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().NewLogger("round26-naive-scope"))
	require.NoError(t, naiveInbound.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	tcpListener := naiveInbound.listener.TCPListener()
	require.NotNil(t, tcpListener)
	port := uint16(tcpListener.Addr().(*net.TCPAddr).Port)
	return port, string(certPEM)
}

func round26ReadServerSettings(t *testing.T, conn net.Conn) (map[http2.SettingID]uint32, uint32) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err := conn.Write([]byte(http2.ClientPreface))
	require.NoError(t, err)
	framer := http2.NewFramer(conn, conn)
	require.NoError(t, framer.WriteSettings())

	settings := make(map[http2.SettingID]uint32)
	var connectionWindowIncrement uint32
	sawSettings := false
	for !sawSettings || connectionWindowIncrement == 0 {
		frame, readErr := framer.ReadFrame()
		require.NoError(t, readErr)
		switch typed := frame.(type) {
		case *http2.SettingsFrame:
			if typed.IsAck() {
				continue
			}
			sawSettings = true
			require.NoError(t, typed.ForeachSetting(func(setting http2.Setting) error {
				settings[setting.ID] = setting.Val
				return nil
			}))
		case *http2.WindowUpdateFrame:
			if typed.StreamID == 0 {
				connectionWindowIncrement = typed.Increment
			}
		case *http2.GoAwayFrame:
			t.Fatalf("server sent GOAWAY before its opening settings: %v", typed.ErrCode)
		}
	}
	return settings, connectionWindowIncrement
}

func TestRound26HTTP2SettingsReachWire(t *testing.T) {
	const (
		wantStreamWindow = uint32(64 << 10)
		wantConnWindow   = uint32(4 << 20)
		wantMaxStreams   = uint32(7)
	)
	for _, testCase := range []struct {
		name   string
		useTLS bool
	}{
		{"tls-alpn-h2", true},
		{"h2c-prior-knowledge", false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			port, _ := round26StartInbound(t, testCase.useTLS, option.HTTP2Options{
				MaxConcurrentStreams:    int(wantMaxStreams),
				StreamReceiveWindow:     memBytes(t, int64(wantStreamWindow)),
				ConnectionReceiveWindow: memBytes(t, int64(wantConnWindow)),
			})
			address := fmt.Sprintf("127.0.0.1:%d", port)
			var conn net.Conn
			var err error
			if testCase.useTLS {
				tlsConn, tlsErr := tls.Dial("tcp", address, &tls.Config{
					InsecureSkipVerify: true,
					NextProtos:         []string{"h2"},
				})
				require.NoError(t, tlsErr)
				require.Equal(t, "h2", tlsConn.ConnectionState().NegotiatedProtocol)
				conn = tlsConn
			} else {
				conn, err = net.Dial("tcp", address)
				require.NoError(t, err)
			}
			defer conn.Close()

			settings, connectionWindowIncrement := round26ReadServerSettings(t, conn)
			gotMaxStreams := settings[http2.SettingMaxConcurrentStreams]
			gotStreamWindow := settings[http2.SettingInitialWindowSize]
			gotConnWindow := uint32(65535) + connectionWindowIncrement
			t.Logf("observed settings: max_concurrent_streams=%d initial_window_size=%d connection_window=%d",
				gotMaxStreams, gotStreamWindow, gotConnWindow)
			require.Equal(t, wantMaxStreams, gotMaxStreams,
				"max_concurrent_streams configured but not advertised in the live server SETTINGS")
			require.Equal(t, wantStreamWindow, gotStreamWindow,
				"stream_receive_window configured but not advertised in the live server SETTINGS")
			require.Equal(t, wantConnWindow, gotConnWindow,
				"connection_receive_window configured but the live server's opening connection window is the library default")
		})
	}
}

// An unconfigured inbound must keep the same upstream defaults after the hook is
// installed. These are the values the unfixed server was observed to advertise;
// registration must not silently change them.
func TestRound26HTTP2UnsetDefaultsUnchanged(t *testing.T) {
	port, _ := round26StartInbound(t, true, option.HTTP2Options{})
	conn, err := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port), &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	})
	require.NoError(t, err)
	defer conn.Close()
	require.Equal(t, "h2", conn.ConnectionState().NegotiatedProtocol)
	settings, increment := round26ReadServerSettings(t, conn)
	require.EqualValues(t, 250, settings[http2.SettingMaxConcurrentStreams])
	require.EqualValues(t, 1<<20, settings[http2.SettingInitialWindowSize])
	require.EqualValues(t, 1<<20, uint32(65535)+increment)
}
