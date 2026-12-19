package trusttunnel

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing/common/baderror"
	E "github.com/sagernet/sing/common/exceptions"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"

	"golang.org/x/net/http2"
)

func (c *Client) connectHTTP2(ctx context.Context) (sessionConn, error) {
	conn, err := c.dialer.DialContext(ctx, N.NetworkTCP, c.server)
	if err != nil {
		return nil, E.Cause(err, "dial tcp")
	}
	// With quic_fallback_to_h2 the client keeps the HTTP/2 leg's own ALPN: this is a real HTTP/2
	// connection to the same node, and offering h3 here would both invite a protocol the server may
	// pick and, worse, reuse a configuration the HTTP/3 leg is concurrently handshaking with.
	tlsConfig := c.tlsConfig
	if c.tlsConfigH2 != nil {
		tlsConfig = c.tlsConfigH2
	}
	// Record this real entry through the shared diagnose renderer. The handshake
	// itself stays exactly where it was (sing's client), so this seam adds the
	// stage without changing how the connection is made.
	handshakeStarted := time.Now()
	tlsConn, err := aTLS.ClientHandshake(ctx, conn, tlsConfig)
	boxTLS.RecordTLSHandshakeStage(ctx, "trusttunnel HTTP/2", handshakeStarted, err)
	if err != nil {
		conn.Close()
		return nil, E.Cause(err, "TLS handshake")
	}
	if negotiated := tlsConn.ConnectionState().NegotiatedProtocol; negotiated != http2.NextProtoTLS {
		tlsConn.Close()
		return nil, E.New("server negotiated ALPN ", strconv.Quote(negotiated), ", expected h2")
	}
	// NewClientConn writes the preface and waits for the server's SETTINGS with no context of its
	// own. A peer that completes TLS and then goes silent would therefore hold the creation (and the
	// single-flight offer behind it) forever. The creation's deadline is applied to the connection
	// for the handshake only, and cleared once the session is established so the CONNECT streams
	// keep their own lifetimes.
	hadDeadline := false
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		hadDeadline = true
		if err = tlsConn.SetDeadline(deadline); err != nil {
			tlsConn.Close()
			return nil, E.Cause(err, "set HTTP/2 handshake deadline")
		}
	}
	transport, err := newHTTP2Transport()
	if err != nil {
		tlsConn.Close()
		return nil, err
	}
	clientConn, err := transport.NewClientConn(tlsConn)
	if err != nil {
		tlsConn.Close()
		return nil, E.Cause(err, "HTTP/2 handshake")
	}
	if hadDeadline {
		if err = tlsConn.SetDeadline(time.Time{}); err != nil {
			clientConn.Close()
			return nil, E.Cause(err, "clear HTTP/2 handshake deadline")
		}
	}
	return &http2Session{conn: clientConn}, nil
}

// Chrome's HTTP/2 connection preface: SETTINGS 1:65536;2:0;4:6291456;6:262144
// and a connection WINDOW_UPDATE of 15663105.
const (
	chromeHeaderTableSize   = 65536
	chromeStreamWindow      = 6291456
	chromeConnectionWindow  = 15663105
	chromeMaxHeaderListSize = 262144
	// chromeMaxFrameSize is Chrome's MAX_FRAME_SIZE, which is the protocol default (RFC 9113 §6.5.2
	// minimum). It is set EXPLICITLY because the toolchain no longer defaults to it: Go 1.27's
	// net/http carries `defaultMaxReadFrameSize = 1 << 20` and advertises it on every HTTP/2
	// connection, so an unset MaxReadFrameSize put 1048576 in this preface and the session stopped
	// looking like Chrome's - the one property this transport's camouflage depends on.
	//
	// MEASURED when the toolchain moved: the pin test in client_http2_test.go failed with
	// `[MAX_FRAME_SIZE = 1048576]` against an expected `16384`, and nothing on a push path ran it,
	// because a toolchain bump changes no path under transport/trusttunnel/**.
	chromeMaxFrameSize = 16384
)

// newHTTP2Transport returns the transport whose ClientConn is the session.
//
// The preface follows Chrome as far as x/net/http2 allows without a fork. The
// values are Chrome's: HEADER_TABLE_SIZE 65536, ENABLE_PUSH 0,
// INITIAL_WINDOW_SIZE 6291456, MAX_HEADER_LIST_SIZE 262144, connection
// WINDOW_UPDATE 15663105. What stays Go's: the order of the settings
// (2,4,5,6,1 instead of 1,2,4,6) and the HEADER_TABLE_SIZE defaulting path.
// MAX_FRAME_SIZE is Chrome's too, but only because it is pinned below since
// Go 1.27 defaulted it to 1 MiB (see chromeMaxFrameSize). The windows are
// reachable only through net/http's HTTP2Config, hence
// ConfigureTransports; the http.Transport itself never dials. With Go 1.27
// x/net/http2 wraps net/http's implementation; TestHTTP2Preface pins the
// result.
func newHTTP2Transport() (*http2.Transport, error) {
	transport, err := http2.ConfigureTransports(&http.Transport{
		HTTP2: &http.HTTP2Config{
			MaxReceiveBufferPerStream:     chromeStreamWindow,
			MaxReceiveBufferPerConnection: chromeConnectionWindow,
			// The preface is the camouflage, so every parameter in it is part of the contract,
			// including the one the toolchain would otherwise choose for us.
			MaxReadFrameSize: chromeMaxFrameSize,
		},
	})
	if err != nil {
		return nil, E.Cause(err, "configure HTTP/2 transport")
	}
	transport.DisableCompression = true
	transport.AllowHTTP = false
	transport.MaxHeaderListSize = chromeMaxHeaderListSize
	transport.MaxDecoderHeaderTableSize = chromeHeaderTableSize
	// One ClientConn is the whole session; the transport's pool is bypassed.
	// Strict: at the server's stream limit a CONNECT waits for a free slot,
	// bounded by its context. Without it the ClientConn reports itself unusable
	// at the limit, which is how the pool decides to open a second connection.
	transport.StrictMaxConcurrentStreams = true
	// No PING: an idle session sends nothing.
	transport.ReadIdleTimeout = 0
	return transport, nil
}

type http2Session struct {
	conn *http2.ClientConn
}

func (s *http2Session) roundTrip(ctx context.Context, authority string, header http.Header, withBody bool) (*rawStream, error) {
	// The stream outlives ctx: ctx only bounds the wait for the answer.
	requestCtx, cancel := context.WithCancel(context.Background())
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: authority},
		Host:   authority,
		Header: header,
	}
	var pipeWriter *io.PipeWriter
	if withBody {
		var pipeReader *io.PipeReader
		pipeReader, pipeWriter = io.Pipe()
		request.Body = pipeReader
	}
	request = request.WithContext(requestCtx)
	stop := context.AfterFunc(ctx, cancel)
	response, err := s.conn.RoundTrip(request)
	if !stop() {
		if err == nil {
			response.Body.Close()
		}
		err = ctx.Err()
	}
	if err != nil {
		cancel()
		if pipeWriter != nil {
			pipeWriter.Close()
		}
		return nil, err
	}
	stream := &rawStream{
		response: response,
		reader:   response.Body,
		closeFunc: func() {
			if pipeWriter != nil {
				pipeWriter.Close()
			}
			response.Body.Close()
			cancel()
		},
		wrapError: baderror.WrapH2,
	}
	if pipeWriter != nil {
		stream.writer = pipeWriter
		// Closing the request body's writer is the HTTP/2 END_STREAM: FIN to the server, while
		// response.Body stays readable for the answer.
		stream.closeWriteFunc = func() {
			pipeWriter.Close()
		}
	}
	return stream, nil
}

func (s *http2Session) alive() bool {
	state := s.conn.State()
	return !state.Closed && !state.Closing
}

// gracefullyClosing reports an HTTP/2 connection that received GOAWAY: it refuses new streams but
// the streams it already accepted may still complete (RFC 9113 §6.8). alive() answers "can take a
// new CONNECT"; this answers "may the streams still attached finish".
func (s *http2Session) gracefullyClosing() bool {
	state := s.conn.State()
	return state.Closing && !state.Closed
}

func (s *http2Session) close() error {
	return s.conn.Close()
}
