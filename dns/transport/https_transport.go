package transport

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/tls"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
)

var (
	errFallback = E.New("fallback to HTTP/1.1")
	// errFallbackALPNMismatch is the guard for the second half of the fallback: the HTTP/1.1
	// client may only send an HTTP/1.1 request over a connection that did NOT negotiate h2. It is
	// reachable when the HTTP/1.1 dial keeps the configured ALPN list (an explicit tls.alpn that
	// includes h2), because rewriting that list would silently change the user's configuration.
	errFallbackALPNMismatch = E.New("HTTP/1.1 fallback negotiated h2; refusing to send an HTTP/1.1 request over an HTTP/2 connection")
	// ErrHTTP1FallbackNotAdvertised is returned instead of dialling when the transport's ALPN list
	// does not include http/1.1. The fallback may never offer a protocol outside the set its caller
	// permitted, so a list such as the h2-only one a MASQUE assignment advertises cannot be widened
	// to HTTP/1.1 for a second attempt: the transport reports the refusal instead. Callers can
	// distinguish it from a transport failure with errors.Is.
	ErrHTTP1FallbackNotAdvertised = E.New("HTTP/1.1 fallback is not permitted because the transport's ALPN list does not include http/1.1")
)

type HTTPSTransportWrapper struct {
	http2Transport *http2.Transport
	httpTransport  *http.Transport
	// fallback is this wrapper's protocol memory: it starts from the transport's configured mode
	// (plain HTTP is permanently HTTP/1.1) and latches when a TLS handshake made for h2 does not
	// negotiate h2. It is owned by the wrapper, not shared with HTTPSTransport, so rebuilding the
	// wrapper after a Reset is what forgets a transient mismatch and allows one new probe. Within
	// one wrapper the latch holds for every query, so a server without h2 is not renegotiated per
	// query.
	fallback atomic.Bool
	// http1Dialer is the dialer the HTTP/1.1 client uses. It differs from the h2 dialer whenever
	// the ALPN list is transport-owned (no explicit tls.alpn): that dialer offers only http/1.1,
	// so a retry that reaches an h2-capable backend cannot negotiate h2 and then receive an
	// HTTP/1.1 request. When the list is user-owned, it is the same dialer and DialTLSContext
	// refuses an h2 connection instead.
	http1Dialer N.Dialer
	// http1Refusal is non-nil when the transport's ALPN list forbids HTTP/1.1 altogether. The
	// fallback is then refused with this error rather than dialled with a widened list.
	http1Refusal error
	connAccess   sync.Mutex
	connections  map[*httpsTrackedConn]struct{}
	closed       bool
}

func NewHTTPSTransportWrapper(dialer N.Dialer, serverAddr M.Socksaddr, fallback bool) *HTTPSTransportWrapper {
	return newHTTPSTransportWrapper(dialer, dialer, serverAddr, fallback, nil)
}

func newHTTPSTransportWrapper(dialer N.Dialer, http1Dialer N.Dialer, serverAddr M.Socksaddr, fallback bool, http1Refusal error) *HTTPSTransportWrapper {
	if http1Dialer == nil {
		http1Dialer = dialer
	}
	wrapper := &HTTPSTransportWrapper{
		http1Dialer:  http1Dialer,
		http1Refusal: http1Refusal,
		connections:  make(map[*httpsTrackedConn]struct{}),
	}
	wrapper.fallback.Store(fallback)
	wrapper.http2Transport = &http2.Transport{
		DialTLSContext: func(ctx context.Context, _, _ string, _ *tls.STDConfig) (net.Conn, error) {
			resultConn, err := dialer.DialContext(ctx, N.NetworkTCP, serverAddr)
			if err != nil {
				if resultConn != nil {
					_ = resultConn.Close()
				}
				return nil, err
			}
			if tlsConn, isTLSConn := resultConn.(tls.Conn); isTLSConn {
				state := tlsConn.ConnectionState()
				if state.NegotiatedProtocol != http2.NextProtoTLS {
					tlsConn.Close()
					wrapper.fallback.Store(true)
					return nil, errFallback
				}
			}
			return wrapper.trackConn(ctx, resultConn)
		},
	}
	wrapper.httpTransport = &http.Transport{
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			resultConn, err := wrapper.http1Dialer.DialContext(ctx, N.NetworkTCP, serverAddr)
			if err != nil {
				if resultConn != nil {
					_ = resultConn.Close()
				}
				return nil, err
			}
			return wrapper.trackConn(ctx, resultConn)
		},
		DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			resultConn, err := wrapper.http1Dialer.DialContext(ctx, N.NetworkTCP, serverAddr)
			if err != nil {
				if resultConn != nil {
					_ = resultConn.Close()
				}
				return nil, err
			}
			// The HTTP/1.1 client writes an HTTP/1.1 request. A connection that negotiated h2
			// would carry HTTP/2 frames, and the exchange would die with a malformed response
			// instead of the real conflict. This is reachable only when the ALPN list is
			// user-owned and could not be narrowed for the fallback dial.
			if tlsConn, isTLSConn := resultConn.(tls.Conn); isTLSConn {
				state := tlsConn.ConnectionState()
				if state.NegotiatedProtocol == http2.NextProtoTLS {
					tlsConn.Close()
					return nil, errFallbackALPNMismatch
				}
			}
			return wrapper.trackConn(ctx, resultConn)
		},
	}
	return wrapper
}

func (h *HTTPSTransportWrapper) RoundTrip(request *http.Request) (*http.Response, error) {
	// The connections this wrapper hands to net/http (and to http2) carry the chain they were
	// dialled on. net/http does not call the dialer when it REUSES one, so the only place the
	// exchange can learn that path is where net/http says which connection it is using. Without
	// this the event fell back to `reused-connection-untracked` for a chain that was known.
	request = request.WithContext(withDialPathReplayTrace(request.Context()))
	if h.fallback.Load() {
		return h.roundTripHTTP1(request)
	}
	response, err := h.http2Transport.RoundTrip(request)
	if err != nil {
		if errors.Is(err, errFallback) {
			return h.roundTripHTTP1(request)
		}
		return nil, err
	}
	return response, nil
}

// roundTripHTTP1 runs the fallback half, or refuses it when the transport's ALPN list never
// permitted HTTP/1.1. Refusing before the dial is what keeps the second ClientHello inside the
// advertised set.
func (h *HTTPSTransportWrapper) roundTripHTTP1(request *http.Request) (*http.Response, error) {
	if h.http1Refusal != nil {
		return nil, h.http1Refusal
	}
	return h.httpTransport.RoundTrip(request)
}

// withDialPathReplayTrace publishes the chain of whichever pooled connection serves this request.
//
// A connection that carries no chain leaves the exchange's own reason in place: it was established
// before anything was recording, and claiming an empty path would be worse than saying so.
func withDialPathReplayTrace(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			adapter.ReplayDialPathFromConnection(ctx, info.Conn)
		},
	})
}

func (h *HTTPSTransportWrapper) trackConn(dialCtx context.Context, conn net.Conn) (net.Conn, error) {
	trackedConn := &httpsTrackedConn{
		Conn:     conn,
		wrapper:  h,
		dialPath: adapter.DialPathFromContext(dialCtx).Snapshot(),
	}
	h.connAccess.Lock()
	if h.closed {
		h.connAccess.Unlock()
		conn.Close()
		return nil, net.ErrClosed
	}
	h.connections[trackedConn] = struct{}{}
	h.connAccess.Unlock()
	return trackedConn, nil
}

func (h *HTTPSTransportWrapper) Close() {
	h.connAccess.Lock()
	if h.closed {
		h.connAccess.Unlock()
		return
	}
	h.closed = true
	connections := make([]*httpsTrackedConn, 0, len(h.connections))
	for trackedConn := range h.connections {
		connections = append(connections, trackedConn)
	}
	h.connections = nil
	h.connAccess.Unlock()
	for _, trackedConn := range connections {
		trackedConn.Conn.Close()
	}
	h.CloseIdleConnections()
}

func (h *HTTPSTransportWrapper) CloseIdleConnections() {
	h.http2Transport.CloseIdleConnections()
	h.httpTransport.CloseIdleConnections()
}

type httpsTrackedConn struct {
	net.Conn
	wrapper *HTTPSTransportWrapper
	// dialPath is the chain this connection was established on. It travels with the connection
	// because the connection outlives the exchange that dialled it, and it is what a later exchange
	// reusing this socket publishes as its own path.
	dialPath []adapter.DialPathStep
}

// DialPathSteps implements adapter.DialPathCarrier. A connection dialled with no recorder installed
// carries no steps, which is what keeps the exchange's reason `reused-connection-untracked`.
func (c *httpsTrackedConn) DialPathSteps() []adapter.DialPathStep {
	return c.dialPath
}

func (c *httpsTrackedConn) Close() error {
	c.wrapper.connAccess.Lock()
	delete(c.wrapper.connections, c)
	c.wrapper.connAccess.Unlock()
	return c.Conn.Close()
}
