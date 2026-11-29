package httpclient

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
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
	// fallbackAuthority records WHICH authorities fell back and WHEN, so the marking can expire.
	fallbackAuthority map[string]time.Time
}

func newHTTP2FallbackTransport(rawDialer N.Dialer, baseTLSConfig tls.Config, options option.HTTP2Options) (*http2FallbackTransport, error) {
	h1 := newHTTP1Transport(rawDialer, baseTLSConfig)
	h2Transport, err := ConfigureHTTP2Transport(options)
	if err != nil {
		return nil, err
	}
	h2Transport.DialTLSContext = func(ctx context.Context, network, addr string, _ *stdTLS.Config) (net.Conn, error) {
		return dialTLS(ctx, rawDialer, baseTLSConfig, M.ParseSocksaddr(addr), []string{http2.NextProtoTLS, "http/1.1"}, http2.NextProtoTLS)
	}
	return &http2FallbackTransport{
		h2Transport:       h2Transport,
		h1Transport:       h1,
		fallbackAuthority: make(map[string]time.Time),
	}, nil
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
	if request.URL.Scheme != "https" || requestRequiresHTTP1(request) {
		return t.h1Transport.RoundTrip(request)
	}
	authority := requestAuthority(request)
	if t.isH2Fallback(authority) {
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
		return nil, err
	}
	t.markH2Fallback(authority)
	// errHTTP2Fallback is produced by this file's own dialer when the ALPN did not become h2, so
	// the request was never written and the body is still intact. GetBody may still fail - it is
	// caller code - and that must be an error rather than a panic.
	cloned, cloneErr := cloneRequestForRetry(request)
	if cloneErr != nil {
		return nil, E.Errors(err, cloneErr)
	}
	if cloned.Body != request.Body {
		// A fresh body was built, so the original one has no reader left. It was never read (the
		// ALPN mismatch happens before the request is written), and closing it is the transport's
		// normal duty.
		closeRequestBody(request)
	}
	return t.h1Transport.RoundTrip(cloned)
}

func (t *http2FallbackTransport) CloseIdleConnections() {
	t.h1Transport.CloseIdleConnections()
	t.h2Transport.CloseIdleConnections()
}

func (t *http2FallbackTransport) Close() error {
	t.CloseIdleConnections()
	return nil
}
