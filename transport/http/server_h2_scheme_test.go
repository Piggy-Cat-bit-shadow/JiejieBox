package http

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/stretchr/testify/require"
)

type proxySchemeTestConn struct {
	reader *bytes.Reader
}

func (c *proxySchemeTestConn) Read(p []byte) (int, error)  { return c.reader.Read(p) }
func (c *proxySchemeTestConn) Write(p []byte) (int, error) { return len(p), nil }
func (c *proxySchemeTestConn) Close() error                { return nil }
func (c *proxySchemeTestConn) LocalAddr() net.Addr         { return nil }
func (c *proxySchemeTestConn) RemoteAddr() net.Addr        { return nil }
func (c *proxySchemeTestConn) SetDeadline(time.Time) error { return nil }
func (c *proxySchemeTestConn) SetReadDeadline(time.Time) error {
	return nil
}
func (c *proxySchemeTestConn) SetWriteDeadline(time.Time) error {
	return nil
}

func buildHTTP2ProxyRequest(t *testing.T, fields ...hpack.HeaderField) []byte {
	t.Helper()
	var output bytes.Buffer
	output.WriteString(http2.ClientPreface)
	var headerBlock bytes.Buffer
	encoder := hpack.NewEncoder(&headerBlock)
	for _, field := range fields {
		require.NoError(t, encoder.WriteField(field))
	}
	framer := http2.NewFramer(&output, nil)
	require.NoError(t, framer.WriteHeaders(http2.HeadersFrameParam{
		StreamID:      1,
		BlockFragment: headerBlock.Bytes(),
		EndHeaders:    true,
		EndStream:     true,
	}))
	return output.Bytes()
}

func TestHTTP2ProxyConnRestoresTheForwardedScheme(t *testing.T) {
	input := buildHTTP2ProxyRequest(t,
		hpack.HeaderField{Name: ":method", Value: http.MethodGet},
		hpack.HeaderField{Name: ":scheme", Value: "http"},
		hpack.HeaderField{Name: ":path", Value: "/"},
		hpack.HeaderField{Name: ":authority", Value: "example.test"},
	)
	conn := newHTTP2ProxyConn(&proxySchemeTestConn{reader: bytes.NewReader(input)})
	output, err := io.ReadAll(conn)
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(output, []byte(http2.ClientPreface)))

	framer := http2.NewFramer(&bytes.Buffer{}, bytes.NewReader(output[len(http2.ClientPreface):]))
	var block []byte
	fields := make(map[string]string)
	var decoder *hpack.Decoder
	decoder = hpack.NewDecoder(4096, func(field hpack.HeaderField) {
		fields[field.Name] = field.Value
	})
	for {
		frame, readErr := framer.ReadFrame()
		require.NoError(t, readErr)
		switch typed := frame.(type) {
		case *http2.HeadersFrame:
			require.False(t, typed.HeadersEnded(), "the proxy scheme continues the request header block")
			block = append(block, typed.HeaderBlockFragment()...)
		case *http2.ContinuationFrame:
			block = append(block, typed.HeaderBlockFragment()...)
			require.True(t, typed.HeadersEnded())
			_, writeErr := decoder.Write(block)
			require.NoError(t, writeErr)
			require.NoError(t, decoder.Close())
			goto decoded
		default:
			require.FailNowf(t, "unexpected frame", "expected HEADERS/CONTINUATION, got %T", frame)
		}
	}
decoded:
	require.Equal(t, "GET", fields[":method"])
	require.Equal(t, "/", fields[":path"])
	require.Equal(t, "http", fields["proxy-scheme"], "the proxy scheme is carried to the handler")
}

func TestHTTP2ProxyConnLeavesConnectFramesUntouched(t *testing.T) {
	input := buildHTTP2ProxyRequest(t,
		hpack.HeaderField{Name: ":method", Value: http.MethodConnect},
		hpack.HeaderField{Name: ":scheme", Value: "https"},
		hpack.HeaderField{Name: ":authority", Value: "example.test:443"},
		hpack.HeaderField{Name: ":path", Value: "/"},
	)
	conn := newHTTP2ProxyConn(&proxySchemeTestConn{reader: bytes.NewReader(input)})
	output, err := io.ReadAll(conn)
	require.NoError(t, err)
	require.Equal(t, input, output, "a CONNECT request is not an ordinary forward request")
}

func TestTakeHTTP2SchemeStripsOnlyTheLastProxyScheme(t *testing.T) {
	header := http.Header{"Proxy-Scheme": {"http", "https"}}
	require.Equal(t, "https", takeHTTP2Scheme(header))
	require.Equal(t, []string{"http"}, header["Proxy-Scheme"])

	header = http.Header{"Proxy-Scheme": {"https"}}
	require.Equal(t, "https", takeHTTP2Scheme(header))
	_, present := header["Proxy-Scheme"]
	require.False(t, present)
	require.Empty(t, takeHTTP2Scheme(http.Header{}))
}
