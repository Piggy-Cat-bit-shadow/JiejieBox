package trusttunnel

// T05: the server's runtime contract, checked on the wire instead of in the handler's source.
//
// # Why this file exists
//
// The server's H2 SETTINGS were whatever the toolchain defaulted to. Go 1.27 moved
// `defaultMaxReadFrameSize` to 1 MiB, so the endpoint advertised MAX_FRAME_SIZE=1048576 - a value
// that had already drifted once without a single test noticing, because no test on a push path
// builds `transport/trusttunnel` under a new toolchain. The official endpoint pins its values
// (settings.rs:801-818): 8 MiB connection window, 128 KiB stream window, 1000 streams, 16384 frame,
// 65536 header table. This file pins OUR values to that set with the rationale, so the next
// toolchain bump fails here instead of on the wire.
//
// The second half is error completeness. The official endpoint sends `Content-Length: 0` on every
// bad response (http_codec.rs:121-136) and reports private-network DNS refusals as
// `X-Warning: 310/311` plus `X-Adguard-Vpn-Error: <host>` (http_downstream.rs:463-470). The client
// in this package already parses both (errors.go NewStatusError), but the server never sent them.
// A raw HTTP/2 client decodes the response HEADERS so the assertion is about the fields that leave
// the process, not about a Go header map the net/http server may have rewritten.

import (
	"bytes"
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/stretchr/testify/require"
)

// rawH2Client is one HTTP/2 connection with manual frame I/O: SETTINGS are read and HEADERS are
// encoded/decoded here, so a test observes the wire rather than a transport's interpretation.
type rawH2Client struct {
	conn    net.Conn
	framer  *http2.Framer
	encoder *hpack.Encoder
	header  bytes.Buffer
	decoder *hpack.Decoder
	// settings is the server's SETTINGS frame, captured as it arrived.
	settings map[http2.SettingID]uint32
	// connectionWindow is the increment of the server's connection-level WINDOW_UPDATE.
	connectionWindow uint32
}

func dialRawH2(t *testing.T, server *testServer) *rawH2Client {
	t.Helper()
	tlsConfig := server.client.config.Clone()
	tlsConfig.NextProtos = []string{http2.NextProtoTLS}
	conn, err := tls.Dial("tcp", server.address.String(), tlsConfig)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	if _, err = conn.Write([]byte(http2.ClientPreface)); err != nil {
		t.Fatal(err)
	}
	client := &rawH2Client{
		conn:     conn,
		framer:   http2.NewFramer(conn, conn),
		decoder:  hpack.NewDecoder(4096, nil),
		settings: make(map[http2.SettingID]uint32),
	}
	// ReadMetaHeaders makes ReadFrame return *http2.MetaHeadersFrame with decoded fields; without
	// it the caller only gets the raw HPACK block fragment.
	client.framer.ReadMetaHeaders = client.decoder
	client.encoder = hpack.NewEncoder(&client.header)
	require.NoError(t, client.framer.WriteSettings())
	client.readServerSettings(t)
	return client
}

// readServerSettings consumes frames until the server's SETTINGS and its connection WINDOW_UPDATE
// have been seen. A PING or a WINDOW_UPDATE for a stream is passed over.
func (c *rawH2Client) readServerSettings(t *testing.T) {
	t.Helper()
	sawSettings := false
	sawWindow := false
	for !sawSettings || !sawWindow {
		frame, err := c.framer.ReadFrame()
		require.NoError(t, err)
		switch typed := frame.(type) {
		case *http2.SettingsFrame:
			if typed.IsAck() {
				continue
			}
			typed.ForeachSetting(func(setting http2.Setting) error {
				c.settings[setting.ID] = setting.Val
				return nil
			})
			sawSettings = true
			_ = c.framer.WriteSettingsAck()
		case *http2.WindowUpdateFrame:
			if typed.StreamID == 0 {
				c.connectionWindow = typed.Increment
				sawWindow = true
			}
		}
	}
}

// sendHeaders writes one HEADERS block with END_HEADERS|END_STREAM and returns the stream id.
func (c *rawH2Client) sendHeaders(t *testing.T, streamID uint32, fields ...hpack.HeaderField) {
	t.Helper()
	c.header.Reset()
	for _, field := range fields {
		require.NoError(t, c.encoder.WriteField(field))
	}
	require.NoError(t, c.framer.WriteHeaders(http2.HeadersFrameParam{
		StreamID:      streamID,
		BlockFragment: c.header.Bytes(),
		EndHeaders:    true,
		EndStream:     true,
	}))
}

// readResponseHeaders decodes the response HEADERS of streamID into a field map and waits until the
// stream ends. A flushed bad response may send END_STREAM on a separate empty DATA frame rather than
// on the HEADERS frame, so both shapes are accepted; what is asserted is that the fields arrived and
// no body followed.
func (c *rawH2Client) readResponseHeaders(t *testing.T, streamID uint32) map[string]string {
	t.Helper()
	fields := make(map[string]string)
	sawHeaders := false
	for {
		frame, err := c.framer.ReadFrame()
		require.NoError(t, err)
		switch typed := frame.(type) {
		case *http2.MetaHeadersFrame:
			if typed.StreamID != streamID {
				continue
			}
			for _, field := range typed.Fields {
				fields[field.Name] = field.Value
			}
			sawHeaders = true
			if typed.StreamEnded() {
				return fields
			}
		case *http2.DataFrame:
			if typed.StreamID != streamID {
				continue
			}
			if len(typed.Data()) > 0 {
				t.Fatalf("an error response carried a body: %q", typed.Data())
			}
			if typed.StreamEnded() {
				require.True(t, sawHeaders, "the stream ended before any response headers arrived")
				return fields
			}
		case *http2.RSTStreamFrame:
			if typed.StreamID == streamID {
				t.Fatalf("the server reset the stream instead of answering: %v", typed.ErrCode)
			}
		case *http2.GoAwayFrame:
			t.Fatalf("the server sent GOAWAY: %v", typed.ErrCode)
		}
	}
}

func basicProxyAuthorization() hpack.HeaderField {
	// HTTP/2 field names are lowercase; the canonical Go spelling would be a PROTOCOL_ERROR.
	return hpack.HeaderField{Name: strings.ToLower(headerProxyAuthorization), Value: BasicAuthorization(testUsername, testPassword)}
}

// TestServerHTTP2SettingsArePinned reads the server's SETTINGS off a real TLS+HTTP/2 connection.
//
// The expected values are the official endpoint's defaults (settings.rs:801-818), which are also
// Chrome's for the stream window and stream count:
//   - INITIAL_WINDOW_SIZE 128 KiB: the official `initial_stream_window_size`;
//   - MAX_FRAME_SIZE 16384: the official `max_frame_size` (Firefox's constant), and the HTTP/2
//     spec minimum - the toolchain's 1 MiB default is not a TrustTunnel value;
//   - HEADER_TABLE_SIZE 65536: the official `header_table_size`;
//   - MAX_HEADER_LIST_SIZE 65536: the official endpoint uses `header_table_size` as its header
//     list bound (`http2_codec.rs`: max_header_list_size(header_table_size));
//   - MAX_CONCURRENT_STREAMS 1000: the official `max_concurrent_streams` and the existing constant;
//   - connection WINDOW_UPDATE = 8 MiB - 65535: the official `initial_connection_window_size`.
//
// Matching the official endpoint here is a deliberate choice over the Chrome disguise: this is the
// SERVER half, a TrustTunnel client never presents a browser fingerprint to it, and the values
// bound the memory a client may park in this process's flow-control buffers.
func TestServerHTTP2SettingsArePinned(t *testing.T) {
	server := startTestServer(t, ProtocolHTTP2)
	client := dialRawH2(t, server)

	require.EqualValues(t, 128<<10, client.settings[http2.SettingInitialWindowSize],
		"INITIAL_WINDOW_SIZE must be the official endpoint's 128 KiB stream window")
	require.EqualValues(t, 16384, client.settings[http2.SettingMaxFrameSize],
		"MAX_FRAME_SIZE must be 16384; a toolchain default is not a TrustTunnel value")
	require.EqualValues(t, 65536, client.settings[http2.SettingHeaderTableSize],
		"HEADER_TABLE_SIZE must be the official endpoint's 65536")
	require.EqualValues(t, 65536, client.settings[http2.SettingMaxHeaderListSize],
		"MAX_HEADER_LIST_SIZE must be the official endpoint's 64 KiB header bound")
	require.EqualValues(t, serverMaxConcurrentStreams, client.settings[http2.SettingMaxConcurrentStreams])
	require.EqualValues(t, (8<<20)-65535, client.connectionWindow,
		"the connection flow-control window must be the official endpoint's 8 MiB")

	t.Logf("MEASURED server SETTINGS: initial_window=%d max_frame=%d header_table=%d max_streams=%d connection_window=%d",
		client.settings[http2.SettingInitialWindowSize],
		client.settings[http2.SettingMaxFrameSize],
		client.settings[http2.SettingHeaderTableSize],
		client.settings[http2.SettingMaxConcurrentStreams],
		client.connectionWindow+65535,
	)
}

// TestErrorResponsesCarryContentLengthAndDNSHeaders pins the fields the official endpoint sends and
// this server used to omit. Every case is one production branch of ServeHTTP or ServerConn.Fail.
func TestErrorResponsesCarryContentLengthAndDNSHeaders(t *testing.T) {
	testCases := []struct {
		name string
		// handler, when set, replaces the forwarding test handler so Fail can be driven directly.
		handler      Handler
		send         func(t *testing.T, client *rawH2Client)
		status       int
		warning      string
		adguardError string
	}{
		{
			name:    "non-CONNECT is 404",
			send:    sendGET,
			status:  http.StatusNotFound,
			warning: "",
		},
		{
			name: "missing credentials is 407",
			send: func(t *testing.T, client *rawH2Client) {
				client.sendHeaders(t, 1,
					hpack.HeaderField{Name: ":method", Value: http.MethodConnect},
					hpack.HeaderField{Name: ":authority", Value: "example.com:443"},
				)
			},
			status:       http.StatusProxyAuthRequired,
			adguardError: "",
		},
		{
			name: "bad authority is 400",
			send: func(t *testing.T, client *rawH2Client) {
				client.sendHeaders(t, 1,
					hpack.HeaderField{Name: ":method", Value: http.MethodConnect},
					hpack.HeaderField{Name: ":authority", Value: "no-port-here"},
					basicProxyAuthorization(),
				)
			},
			status: http.StatusBadRequest,
		},
		{
			name: "_icmp is 404",
			send: func(t *testing.T, client *rawH2Client) {
				client.sendHeaders(t, 1,
					hpack.HeaderField{Name: ":method", Value: http.MethodConnect},
					hpack.HeaderField{Name: ":authority", Value: AuthorityICMP},
					basicProxyAuthorization(),
				)
			},
			status: http.StatusNotFound,
		},
		{
			name:    "loopback refusal is 311",
			handler: &failImmediatelyHandler{cause: ErrDNSLoopback},
			send: func(t *testing.T, client *rawH2Client) {
				client.sendHeaders(t, 1,
					hpack.HeaderField{Name: ":method", Value: http.MethodConnect},
					hpack.HeaderField{Name: ":authority", Value: "loopback.example:443"},
					basicProxyAuthorization(),
				)
			},
			status:       http.StatusBadGateway,
			warning:      "311 - DNS: resolved address in loopback",
			adguardError: "loopback.example",
		},
		{
			name:    "non-routable refusal is 310",
			handler: &failImmediatelyHandler{cause: ErrDNSNonRoutable},
			send: func(t *testing.T, client *rawH2Client) {
				client.sendHeaders(t, 1,
					hpack.HeaderField{Name: ":method", Value: http.MethodConnect},
					hpack.HeaderField{Name: ":authority", Value: "private.example:443"},
					basicProxyAuthorization(),
				)
			},
			status:       http.StatusBadGateway,
			warning:      "310 - DNS: resolved address in non-routable network",
			adguardError: "private.example",
		},
	}
	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			var server *testServer
			if testCase.handler != nil {
				server = startTestService(t, ProtocolHTTP2, testCase.handler, UDPLimits{})
			} else {
				server = startTestServer(t, ProtocolHTTP2)
			}
			client := dialRawH2(t, server)
			testCase.send(t, client)
			fields := client.readResponseHeaders(t, 1)
			status := fields[":status"]
			require.Equal(t, strconv.Itoa(testCase.status), status)
			require.Equal(t, "0", fields["content-length"],
				"bad responses must carry Content-Length: 0 like the official endpoint")
			if testCase.warning == "" {
				require.Empty(t, fields["x-warning"])
			} else {
				require.Equal(t, testCase.warning, fields["x-warning"])
				require.Equal(t, testCase.adguardError, fields["x-adguard-vpn-error"],
					"the DNS refusal must name the host, as X-Adguard-Vpn-Error does")
			}
		})
	}
}

func sendGET(t *testing.T, client *rawH2Client) {
	t.Helper()
	client.sendHeaders(t, 1,
		hpack.HeaderField{Name: ":method", Value: http.MethodGet},
		hpack.HeaderField{Name: ":scheme", Value: "https"},
		hpack.HeaderField{Name: ":path", Value: "/"},
		hpack.HeaderField{Name: ":authority", Value: "example.com"},
	)
}

// TestTheRealClientConsumesDNSRefusals closes the error-completeness loop end to end: the server
// branch above emits 310/311, and the package's own client must turn that answer into a StatusError
// carrying the code, its text and the refused host - which is what a caller (and the user-facing
// diagnostic) reads. errors_test.go pins the parser; this pins the production pair.
func TestTheRealClientConsumesDNSRefusals(t *testing.T) {
	testCases := []struct {
		name    string
		cause   error
		warning int
		text    string
	}{
		{name: "loopback", cause: ErrDNSLoopback, warning: WarningDNSLoopback, text: warningTextDNSLoopback},
		{name: "non-routable", cause: ErrDNSNonRoutable, warning: WarningDNSNonRoutable, text: warningTextDNSNonRoutable},
	}
	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			server := startTestService(t, ProtocolHTTP2, &failImmediatelyHandler{cause: testCase.cause}, UDPLimits{})
			client := server.newClient(t, ProtocolHTTP2, testPassword, &testDialer{}, nil)
			_, err := client.DialContext(testContext(t), M.ParseSocksaddr("refused.example:443"))
			require.Error(t, err)
			var statusError *StatusError
			require.ErrorAs(t, err, &statusError)
			require.Equal(t, http.StatusBadGateway, statusError.StatusCode)
			require.Equal(t, testCase.warning, statusError.Warning)
			require.Equal(t, testCase.text, statusError.WarningText)
			require.Equal(t, "refused.example", statusError.Host,
				"the client must receive the refused host from X-Adguard-Vpn-Error")
		})
	}
}

// failImmediatelyHandler answers every CONNECT with the supplied dial error.
type failImmediatelyHandler struct {
	cause error
}

func (h *failImmediatelyHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	conn.Fail(h.cause)
}

func (h *failImmediatelyHandler) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata Metadata) {
	conn.Close()
}
