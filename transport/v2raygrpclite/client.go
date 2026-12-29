package v2raygrpclite

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/v2rayhttp"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"golang.org/x/net/http2"
)

var _ adapter.V2RayMultiplexClientTransport = (*Client)(nil)

var defaultClientHeader = http.Header{
	"Content-Type": []string{"application/grpc"},
	"User-Agent":   []string{"grpc-go/1.48.0"},
	"TE":           []string{"trailers"},
}

type Client struct {
	ctx        context.Context
	serverAddr M.Socksaddr
	// transport is the CURRENT generation's transport. It is kept as a field because the pool and
	// this client are always created together; the pool is what owns the retiring.
	transport *http2.Transport
	options   option.V2RayGRPCOptions
	url       *url.URL
	host      string
	closeIdle atomic.Bool
	// pool owns the HTTP/2 generation. See generation.go: it is v2rayhttp's pool, not a copy.
	pool *v2rayhttp.GenerationPool
	// newTransport builds the next generation with the same dialer and TLS configuration.
	newTransport func() *http2.Transport
	// A nil coordinator yields a nil registration and every check is a no-op, which is the previous
	// behaviour for embedders.
	coordinator        *runtimecoord.Coordinator
	registration       *runtimecoord.Registration
	removeRegistration func()
	// closed marks a client whose Close has run. The generation predicate keeps reporting stale
	// afterwards (a closed registration does), so the stream path has to tell "this pool is old" from
	// "this pool is gone" before it installs anything. See retireGeneration.
	closed atomic.Bool
}

func NewClient(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayGRPCOptions, tlsConfig tls.Config) adapter.V2RayClientTransport {
	var host string
	if tlsConfig != nil && tlsConfig.ServerName() != "" {
		host = badhttp.FormatHost(tlsConfig.ServerName())
	} else {
		host = serverAddr.String()
	}
	clientPath, clientRawPath := serviceURLPath(options.ServiceName)
	var tlsDialer tls.Dialer
	if tlsConfig != nil {
		if len(tlsConfig.NextProtos()) == 0 {
			tlsConfig.SetNextProtos([]string{http2.NextProtoTLS})
		}
		tlsDialer = tls.NewDialer(dialer, tlsConfig)
	}
	// newHTTP2 is the generation constructor: the pool rebuilds a generation with the same dialer and
	// TLS configuration, so a retired generation can be replaced without re-reading options. The dial
	// function belongs INSIDE this constructor - a generation built without it would dial the server
	// with the library's default TLS configuration and fail exactly where the previous network was
	// replaced.
	newHTTP2 := func() *http2.Transport {
		transport := &http2.Transport{
			ReadIdleTimeout:    time.Duration(options.IdleTimeout),
			PingTimeout:        time.Duration(options.PingTimeout),
			DisableCompression: true,
		}
		if tlsConfig == nil {
			transport.DialTLSContext = func(ctx context.Context, network, addr string, cfg *tls.STDConfig) (net.Conn, error) {
				return dialer.DialContext(ctx, network, M.ParseSocksaddr(addr))
			}
		} else {
			transport.DialTLSContext = func(ctx context.Context, network, addr string, cfg *tls.STDConfig) (net.Conn, error) {
				return tlsDialer.DialTLSContext(ctx, M.ParseSocksaddr(addr))
			}
		}
		return transport
	}
	client := &Client{
		ctx:          ctx,
		serverAddr:   serverAddr,
		options:      options,
		transport:    newHTTP2(),
		newTransport: newHTTP2,
		// Path and RawPath together are what make the request line the reference's string; see
		// service_name.go for why neither alone can.
		url: &url.URL{
			Scheme:  "https",
			Host:    serverAddr.String(),
			Path:    clientPath,
			RawPath: clientRawPath,
		},
		host: host,
	}
	client.pool = v2rayhttp.NewGenerationPool(client.transport)
	client.coordinator = service.FromContext[*runtimecoord.Coordinator](ctx)
	client.registration, client.removeRegistration = generationRegistration(
		client.coordinator, "v2raygrpclite/"+serverAddr.String())
	return client
}

func (c *Client) DialContext(ctx context.Context) (net.Conn, error) {
	// The hand-out is where "this pool belongs to a previous network" must be answered: the listener
	// phase has not run yet, and http2.Transport would otherwise reuse a connection whose path just
	// ended. Retiring the transport removes the whole previous generation from new streams;
	// connections that still carry a stream finish on the path they started on.
	if c.generationStale() {
		c.retireGeneration()
	}
	// The generation this stream is being built FOR. A creation that started before a network change
	// and finished after it produced a result bound to the path that just ended; publishing it as
	// current would hand every later demand a stream the audit called stale.
	startGeneration := c.currentGeneration()

	pipeInReader, pipeInWriter := io.Pipe()
	requestCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	request := &http.Request{
		Method: http.MethodPost,
		Body:   pipeInReader,
		URL:    c.url,
		Header: defaultClientHeader,
		Host:   c.host,
	}
	conn := newLateGunConn(pipeInWriter, cancel)
	keepSession := adapter.KeepSessionFromContext(ctx)
	// The generation is pinned for the whole stream and released EXACTLY once: the error paths below
	// release it as soon as the attempt ends, and the conn's own close releases it for a stream that
	// was published. The once guard is what keeps a late close from decrementing it twice.
	generation := c.pool.Begin()
	var generationOnce sync.Once
	releaseGeneration := func() {
		generationOnce.Do(func() { c.pool.Finish(generation) })
	}
	conn.onClose = func() {
		releaseGeneration()
		if c.closeIdle.Load() && !keepSession {
			c.CloseIdleConnections()
		}
	}
	handshakeTimeout := C.TCPTimeout
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline {
		handshakeTimeout = time.Until(deadline)
	}
	var handshakeTimedOut atomic.Bool
	handshakeTimer := time.AfterFunc(handshakeTimeout, func() {
		handshakeTimedOut.Store(true)
		cancel()
	})
	// gRPC servers send the response headers together with the first message, so RoundTrip
	// returning does not mark the stream as established; the request headers being written does.
	request = request.WithContext(httptrace.WithClientTrace(requestCtx, &httptrace.ClientTrace{
		WroteHeaders: func() {
			handshakeTimer.Stop()
		},
	}))
	go func() {
		response, err := generation.Transport().RoundTrip(request)
		handshakeTimer.Stop()
		if err != nil {
			releaseGeneration()
			if handshakeTimedOut.Load() {
				err = os.ErrDeadlineExceeded
			}
			// The request body is this pipe. RoundTrip has returned, so nobody will read it again;
			// leaving it open keeps the stream, and the goroutine copying from it, alive on every
			// failed dial. Upstream closes it in 61c433762 on the same two branches the HTTP/2
			// transport has; this fork also has the stale-generation branch below.
			pipeInReader.CloseWithError(err)
			conn.setup(nil, err)
		} else if response.StatusCode != 200 {
			response.Body.Close()
			releaseGeneration()
			err = E.New("v2ray-grpc: unexpected status: ", response.Status)
			pipeInReader.CloseWithError(err)
			conn.setup(nil, err)
		} else if !c.acknowledgeGenerationIfCurrent(startGeneration) {
			// The result belongs to a generation that ended while it was in flight, or the network
			// moved between the check and the acknowledgement. Discard it: acknowledging it would
			// claim the pool is current on evidence from the old network.
			response.Body.Close()
			releaseGeneration()
			staleErr := staleGenerationError{}
			pipeInReader.CloseWithError(staleErr)
			conn.setup(nil, staleErr)
		} else {
			conn.setup(response.Body, nil)
		}
	}()
	return conn, nil
}

func (c *Client) MultiplexEnabled() bool {
	return true
}

func (c *Client) SetKeepIdleConnections(keep bool) {
	c.closeIdle.Store(!keep)
	if !keep {
		c.CloseIdleConnections()
	}
}

func (c *Client) CloseIdleConnections() {
	if c.pool != nil {
		c.pool.CloseIdle()
		return
	}
	if c.transport != nil {
		c.transport.CloseIdleConnections()
	}
}

// Reset is the network-change action, and it is deliberately NOT Close: Close unregisters the
// generation, and a closed registration reads as stale forever, so every later dial would replace
// the pool again (see v2rayhttp.Client.Reset for the full reasoning and the coordinator lines). The
// gRPC-lite pool is v2rayhttp's GenerationPool, so the reset is the same one call.
func (c *Client) Reset() error {
	if c.pool == nil {
		if c.transport != nil {
			v2rayhttp.ResetTransport(c.transport)
		}
		return nil
	}
	if c.newTransport == nil {
		return nil
	}
	c.pool.Retire(c.newTransport())
	return nil
}

func (c *Client) Close() error {
	// First, before anything is released: a stream that reads this client must see that it is gone.
	c.closed.Store(true)
	if c.pool != nil {
		c.pool.CloseAll()
	} else if c.transport != nil {
		v2rayhttp.ResetTransport(c.transport)
	}
	// Unregister last: a torn-down pool must never be reached by a later generation sweep.
	if c.removeRegistration != nil {
		c.removeRegistration()
		c.removeRegistration = nil
	}
	return nil
}
