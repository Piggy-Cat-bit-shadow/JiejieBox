package httpclient

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http2"
)

var errHTTP2Fallback = E.New("fallback to HTTP/1.1")

// h2FallbackRetryInterval bounds how long an authority is remembered as HTTP/1.1-only.
//
// The marking exists because an ALPN that did not become h2 will not become h2 on the next request
// either, and re-paying the probe on every request would be waste. But the ALPN a server offers can
// change - a fleet rollout, a load balancer moving this client to an HTTP/2-capable node, a config
// fix - and without a bound the fallback would be permanent for the life of the process, which is
// the "HTTP/1.1 forever after one bad node" failure this constant prevents. The interval is a
// retry cadence, not a claim about how quickly a fleet converges.
const h2FallbackRetryInterval = 10 * time.Minute

type http2FallbackTransport struct {
	h2Transport    *http2.Transport
	h1Transport    *http1Transport
	fallbackAccess sync.RWMutex
	// closed fences new work without holding a lock across a dial. Close only sets the
	// flag and closes idle connections; an in-flight dial may finish, but no RoundTrip or
	// HTTP/1 downgrade that observes the flag may start another leg.
	closed atomic.Bool
	// fallbackAuthority records WHICH authorities fell back and WHEN, so the marking can expire.
	fallbackAuthority map[string]time.Time
}

// closeOnceRequestBody makes the fallback's own release path and a transport's error-path
// release idempotent at the underlying body. The HTTP/2 transport can close a request body while
// returning an error (notably for a rejected dial), so ownership here is "exactly one Close",
// not "exactly one caller".
type closeOnceRequestBody struct {
	io.ReadCloser
	once sync.Once
	err  error
}

func (b *closeOnceRequestBody) Close() error {
	b.once.Do(func() {
		b.err = b.ReadCloser.Close()
	})
	return b.err
}

func wrapCloseOnceBody(request *http.Request) {
	if request.Body == nil || request.Body == http.NoBody {
		return
	}
	if _, wrapped := request.Body.(*closeOnceRequestBody); wrapped {
		return
	}
	request.Body = &closeOnceRequestBody{ReadCloser: request.Body}
}

func newHTTP2FallbackTransport(rawDialer N.Dialer, baseTLSConfig tls.Config, options option.HTTP2Options) (*http2FallbackTransport, error) {
	result := &http2FallbackTransport{
		fallbackAuthority: make(map[string]time.Time),
	}
	gatedDialer := closeAwareDialer{Dialer: rawDialer, closed: &result.closed}
	h1 := newHTTP1Transport(gatedDialer, baseTLSConfig)
	h2Transport, err := ConfigureHTTP2Transport(options)
	if err != nil {
		return nil, err
	}
	h2Transport.DialTLSContext = func(ctx context.Context, network, addr string, _ *stdTLS.Config) (net.Conn, error) {
		return dialTLS(ctx, gatedDialer, baseTLSConfig, M.ParseSocksaddr(addr), []string{http2.NextProtoTLS, "http/1.1"}, http2.NextProtoTLS)
	}
	result.h2Transport = h2Transport
	result.h1Transport = h1
	return result, nil
}

// closeAwareDialer refuses a new local leg once its owner transport has been closed. Close never
// waits for this dialer: an already-entered DialContext may finish, while every later call observes
// the flag and returns without opening a socket.
type closeAwareDialer struct {
	N.Dialer
	closed *atomic.Bool
}

func (d closeAwareDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if d.closed.Load() {
		return nil, errTransportClosed
	}
	return d.Dialer.DialContext(ctx, network, destination)
}

func (t *http2FallbackTransport) isH2Fallback(authority string) bool {
	if authority == "" {
		return false
	}
	t.fallbackAccess.RLock()
	markedAt, found := t.fallbackAuthority[authority]
	t.fallbackAccess.RUnlock()
	if !found {
		return false
	}
	if time.Since(markedAt) < h2FallbackRetryInterval {
		return true
	}
	// Expired: forget it and let the next request probe HTTP/2 again. The delete is what keeps the
	// map bounded; an entry that is never read again is a bounded leak of one timestamp, not a
	// permanent verdict.
	t.fallbackAccess.Lock()
	if current, stillFound := t.fallbackAuthority[authority]; stillFound && current.Equal(markedAt) {
		delete(t.fallbackAuthority, authority)
	}
	t.fallbackAccess.Unlock()
	return false
}

func (t *http2FallbackTransport) markH2Fallback(authority string) {
	if authority == "" {
		return
	}
	t.fallbackAccess.Lock()
	t.fallbackAuthority[authority] = time.Now()
	t.fallbackAccess.Unlock()
}

func (t *http2FallbackTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return t.roundTrip(request, true)
}

func (t *http2FallbackTransport) roundTrip(request *http.Request, allowHTTP1Fallback bool) (*http.Response, error) {
	wrapCloseOnceBody(request)
	if t.closed.Load() {
		closeRequestBody(request)
		return nil, errTransportClosed
	}
	if request.URL.Scheme != "https" || requestRequiresHTTP1(request) {
		if t.closed.Load() {
			closeRequestBody(request)
			return nil, errTransportClosed
		}
		return t.h1Transport.RoundTrip(request)
	}
	authority := requestAuthority(request)
	if t.isH2Fallback(authority) {
		if t.closed.Load() {
			closeRequestBody(request)
			return nil, errTransportClosed
		}
		if !allowHTTP1Fallback {
			return nil, errHTTP2Fallback
		}
		return t.h1Transport.RoundTrip(request)
	}
	response, err := t.h2Transport.RoundTrip(request)
	if err == nil {
		return response, nil
	}
	if !errors.Is(err, errHTTP2Fallback) || !allowHTTP1Fallback {
		closeRequestBody(request)
		return nil, err
	}
	if t.closed.Load() {
		// RoundTrip may or may not have reached its body release yet; the close-once wrapper makes
		// this release exactly one underlying Close.
		closeRequestBody(request)
		return nil, E.Errors(err, errTransportClosed)
	}
	t.markH2Fallback(authority)
	// errHTTP2Fallback is produced by this file's own dialer when the ALPN did not become h2;
	// RoundTrip has already released the original body on its error path. Rebuilding through
	// GetBody gives HTTP/1 its own body; GetBody is caller code, so a failure is an error rather
	// than a panic.
	cloned, cloneErr := cloneRequestForRetry(request)
	if cloneErr != nil {
		// No transport received a request for the HTTP/1.1 leg. The HTTP/2 dial
		// rejected the ALPN before opening a stream, so the original body was
		// neither consumed nor closed; RoundTripper still owns it on this error.
		closeRequestBody(request)
		return nil, E.Errors(err, cloneErr)
	}
	if cloned.Body != request.Body {
		closeRequestBody(request)
	}
	if t.closed.Load() {
		closeRequestBody(cloned)
		return nil, E.Errors(err, errTransportClosed)
	}
	return t.h1Transport.RoundTrip(cloned)
}

func (t *http2FallbackTransport) CloseIdleConnections() {
	t.h1Transport.CloseIdleConnections()
	t.h2Transport.CloseIdleConnections()
}

func (t *http2FallbackTransport) Close() error {
	t.closed.Store(true)
	t.CloseIdleConnections()
	return nil
}
