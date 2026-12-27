package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/pipe"

	"golang.org/x/net/http2"
)

var errHTTP2DialSuperseded = E.New("the network changed while the HTTP/2 connection was being dialled")

// http2DialGate is the per-generation single flight that serialises HTTP/2 dials.
//
// It is a channel rather than a sync.Mutex because the wait must honour the WAITER's context: a
// tunnel setup with a 3 s window must not spend it queued behind somebody else's 15 s handshake.
// A mutex cannot be abandoned, so the setup would overrun its own window and the caller would be
// gone long before it returned.
//
// The generation is part of the gate so a NEW network never waits at a retired one: the old dial
// belongs to the network being left and is going to be discarded anyway.
type http2DialGate struct {
	generation uint64
	done       chan struct{}
}

// acquireHTTP2DialSlot takes the dial slot for this generation.
//
// A slot left behind by an OLDER generation never blocks this call: the older dial is being
// abandoned (its result will be refused by publishHTTP2Conn), so this generation replaces the slot
// and dials now. A slot from a NEWER generation means this call is stale and reports superseded.
// Each release only clears the slot while it is still its own, so the retired dial cannot clear the
// new generation's slot when it finally returns.
func (c *Client) acquireHTTP2DialSlot(ctx context.Context, generation uint64) (func(), error) {
	newSlot := func() func() {
		gate := &http2DialGate{generation: generation, done: make(chan struct{})}
		c.http2DialGate = gate
		return func() {
			c.http2GateAccess.Lock()
			if c.http2DialGate == gate {
				c.http2DialGate = nil
			}
			close(gate.done)
			c.http2GateAccess.Unlock()
		}
	}
	for {
		c.http2GateAccess.Lock()
		gate := c.http2DialGate
		if gate == nil {
			release := newSlot()
			c.http2GateAccess.Unlock()
			return release, nil
		}
		if gate.generation != generation {
			if gate.generation > generation {
				c.http2GateAccess.Unlock()
				return nil, errHTTP2DialSuperseded
			}
			release := newSlot()
			c.http2GateAccess.Unlock()
			return release, nil
		}
		waiting := gate.done
		c.http2GateAccess.Unlock()
		select {
		case <-waiting:
			// The dial finished; go around and try to take the slot, or use its connection.
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *Client) acquireHTTP2(ctx context.Context) (*http2ClientConn, net.Conn, error) {
	if c.closed.Load() {
		return nil, nil, net.ErrClosed
	}
	if clientConn, conn, reserved := c.reserveHTTP2Conn(); reserved {
		return clientConn, conn, nil
	}
	// One dial at a time - but NOT while holding the pool lock, and not across generations.
	//
	// # Why the dial must not own the pool lock
	//
	// ResetConnections runs on every network change and has to clear this pool. While the dial
	// held http2Access for its whole TLS handshake, a transition waited for a handshake that
	// belonged to the network being left - up to the TLS timeout - before it could start tearing
	// the old network down. The dial is serialised by its own gate instead, and its result is
	// only published if the network it was made on is still the current one.
	generation := c.networkEpoch.Load()
	releaseSlot, err := c.acquireHTTP2DialSlot(ctx, generation)
	if err != nil {
		return nil, nil, err
	}
	// Another setup may have finished a dial while this one waited for the slot.
	if clientConn, conn, reserved := c.reserveHTTP2Conn(); reserved {
		releaseSlot()
		return clientConn, conn, nil
	}
	if c.closed.Load() {
		releaseSlot()
		return nil, nil, net.ErrClosed
	}
	conn, err := c.tlsDialer.DialTLSContext(ctx, c.server)
	if err != nil {
		releaseSlot()
		if c.closed.Load() {
			return nil, nil, net.ErrClosed
		}
		return nil, nil, err
	}
	if c.closed.Load() {
		// Close() returned while this dial was running: the connection must not be used or
		// pooled, and the caller must learn the client is gone.
		releaseSlot()
		conn.Close()
		return nil, nil, net.ErrClosed
	}
	if !c.isCurrentNetwork(generation) {
		// This connection belongs to the network being left. Do not put it in the new pool and do
		// not spend a round trip on it: the setup fails and the next attempt dials on the network
		// that is current by then.
		releaseSlot()
		conn.Close()
		return nil, nil, errHTTP2DialSuperseded
	}
	if conn.ConnectionState().NegotiatedProtocol != http2.NextProtoTLS {
		c.observeHTTP2Unsupported(generation)
		releaseSlot()
		return nil, conn, nil
	}
	clientConn, err := newHTTP2ClientConn(c.http2Transport, conn)
	if err != nil {
		releaseSlot()
		conn.Close()
		return nil, nil, E.Cause(err, "create HTTP/2 connection")
	}
	clientConn.reserveNewRequest()
	published := c.publishHTTP2Conn(generation, clientConn, conn)
	releaseSlot()
	if !published {
		// Close() and a network change both land here; the caller needs to know which, because a
		// closed client is not retried and a retired generation is.
		if c.closed.Load() {
			return nil, nil, net.ErrClosed
		}
		return nil, nil, errHTTP2DialSuperseded
	}
	return clientConn, nil, nil
}

// reserveHTTP2Conn takes a request slot on an existing connection, if one is available.
func (c *Client) reserveHTTP2Conn() (*http2ClientConn, net.Conn, bool) {
	c.http2Access.Lock()
	defer c.http2Access.Unlock()
	c.http2Conns = slices.DeleteFunc(c.http2Conns, func(it *http2ClientConn) bool { return it.isClosed() })
	for _, clientConn := range c.http2Conns {
		if clientConn.draining() {
			// The peer already retired this connection, so it refuses new streams; handing it out
			// would spend a request on it and fail. It is NOT closed here: the streams it does
			// carry must finish, and http2 closes the physical connection when the last one ends.
			continue
		}
		if clientConn.reserveNewRequest() {
			return clientConn, nil, true
		}
	}
	return nil, nil, false
}

// retireHTTP2Conn drops a connection the peer retired from the pool.
//
// It is not closed: the streams the peer allowed to finish still live on it, and the h2 client closes
// the physical connection when the last stream ends. It is remembered on the retired list so a client
// Close or a network reset still owns it - dropping it from the pool alone would leave a connection
// nothing ever closes.
func (c *Client) retireHTTP2Conn(clientConn *http2ClientConn) {
	c.http2Access.Lock()
	defer c.http2Access.Unlock()
	c.http2Conns = slices.DeleteFunc(c.http2Conns, func(it *http2ClientConn) bool { return it == clientConn })
	c.http2Retired = append(c.http2Retired, clientConn)
}

// sweepRetiredHTTP2Locked closes the retired connections that carry no stream. A retired connection
// with a live stream is left alone: the peer allowed that stream to finish, and closing it here would
// abort work the GOAWAY explicitly preserved.
func (c *Client) sweepRetiredHTTP2Locked() {
	kept := c.http2Retired[:0]
	for _, clientConn := range c.http2Retired {
		if clientConn.isClosed() || clientConn.idle() {
			clientConn.Close()
			continue
		}
		kept = append(kept, clientConn)
	}
	c.http2Retired = kept
}

// closeRetiredHTTP2Locked closes every retired connection, streams or not. It is the shutdown and
// network-reset path, where the caller has decided those streams are gone.
func (c *Client) closeRetiredHTTP2Locked() {
	for _, clientConn := range c.http2Retired {
		clientConn.Close()
	}
	c.http2Retired = nil
}

var (
	// errHTTP2ConnUnusable and errHTTP2GotGoAway are x/net/http2's unexported sentinels. They are
	// recognised by EXACT text, never by substring: `http2.GoAwayError` carries peer-supplied debug
	// data, so a substring test lets a peer's diagnostic text decide that a request may be re-sent.
	errHTTP2ConnUnusable = errors.New("http2: client conn not usable")
	errHTTP2GotGoAway    = errors.New("http2: Transport received Server's graceful shutdown GOAWAY")
	// errHTTP2DispatchNotAccepted is the client's own verdict: the transport refused to create the
	// stream, so the peer cannot have accepted this request and one re-dial is safe.
	errHTTP2DispatchNotAccepted = errors.New("http2: the request was not accepted on this connection")
)

// classifyHTTP2RoundTripError maps the ORIGINAL RoundTrip error to the client's vocabulary.
//
// The boundary matters: only these two sentinels prove that no stream was created. A `GoAwayError`
// means the peer closed a connection the transport had already been using, so the request may have
// been processed and it is never retried. The same holds for every other error, including one whose
// text merely contains a sentinel's words.
func classifyHTTP2RoundTripError(err error) error {
	if err == nil {
		return nil
	}
	var goAwayError http2.GoAwayError
	if errors.As(err, &goAwayError) {
		return err
	}
	message := err.Error()
	if message == errHTTP2ConnUnusable.Error() || message == errHTTP2GotGoAway.Error() {
		return E.Cause(errHTTP2DispatchNotAccepted, err)
	}
	return err
}

// isHTTP2DispatchRejection reports whether the error is the client's own "not accepted" verdict.
func isHTTP2DispatchRejection(err error) bool {
	return errors.Is(err, errHTTP2DispatchNotAccepted)
}

// testHookHTTP2BeforeDispatch runs after a pooled connection was reserved for a dial and before the
// request is dispatched on it. It exists so a test can put the peer's GOAWAY exactly in that window:
// that interleaving is the only one no amount of dialling reproduces reliably.
var testHookHTTP2BeforeDispatch func(clientConn *http2ClientConn)

// isCurrentNetwork reports whether the network an attempt started on is still the current one.
func (c *Client) isCurrentNetwork(networkEpoch uint64) bool {
	c.capabilityAccess.Lock()
	defer c.capabilityAccess.Unlock()
	return c.networkEpoch.Load() == networkEpoch
}

// publishHTTP2Conn installs a freshly dialled connection unless the client is closed or the network
// it was dialled on is no longer current.
//
// The closed/epoch checks and the append happen under the SAME pool lock as Close and
// ResetConnections' clear, instead of checking closed before taking the lock. With the old order a
// publisher could pass the check, lose the CPU, let Close() return after clearing the pool, and
// then append its connection to an already-torn-down pool - the review reproduced exactly that
// interleaving. Now either the append happens before the clear (and the clear closes it) or the
// check sees the closed client / new epoch and refuses.
func (c *Client) publishHTTP2Conn(networkEpoch uint64, clientConn *http2ClientConn, conn net.Conn) bool {
	c.http2Access.Lock()
	defer c.http2Access.Unlock()
	if c.closed.Load() || c.networkEpoch.Load() != networkEpoch {
		conn.Close()
		return false
	}
	c.http2Conns = append(c.http2Conns, clientConn)
	return true
}

// observeHTTP2Unsupported records the ALPN answer as a capability of the network it was observed
// on. The store used to happen unconditionally, so a dial that finished after a network change
// could mark the NEW network as "no HTTP/2" on the strength of the old one's server.
func (c *Client) observeHTTP2Unsupported(networkEpoch uint64) {
	if c.disableVersionFallback {
		return
	}
	c.capabilityAccess.Lock()
	defer c.capabilityAccess.Unlock()
	if c.networkEpoch.Load() != networkEpoch {
		return
	}
	c.http2Unsupported.Store(true)
}

func (c *Client) connectHTTP2(ctx context.Context, clientConn *http2ClientConn, destination M.Socksaddr) (net.Conn, error) {
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: destination.String()},
		Host:   destination.String(),
		Header: buildRequestHeader(c.headers, c.authorization, false),
	}
	streamConn, err := c.roundTripHTTP2(ctx, clientConn, request, destination)
	if err != nil {
		return nil, err
	}
	return newClientTunnelConn(streamConn), nil
}

func (c *Client) roundTripHTTP2(ctx context.Context, clientConn *http2ClientConn, request *http.Request, destination M.Socksaddr) (*clientStreamConn, error) {
	pipeReader, pipeWriter := pipe.Pipe()
	streamCtx, cancel := context.WithCancel(context.Background())
	request.Body = pipeReader
	request = request.WithContext(streamCtx)
	// The CONNECT exchange has a budget of its own, armed here - after the caller has acquired the
	// connection - and it is spent only on opening the stream, sending the request and waiting for
	// the response. A proxy that accepts the CONNECT and never answers must not park RoundTrip
	// until the caller's context ends: for a caller without a deadline that is forever. H1's
	// Client.connect arms the same C.TCPTimeout around its exchange.
	//
	// On success stop() disarms the timer and the stream keeps the background-derived streamCtx it
	// already had, so an established tunnel is never bound to the setup budget.
	exchangeCtx, cancelExchange := context.WithTimeout(ctx, C.TCPTimeout)
	defer cancelExchange()
	stop := context.AfterFunc(exchangeCtx, cancel)
	response, err := clientConn.roundTrip(request)
	stopped := stop()
	if err == nil && !stopped {
		response.Body.Close()
		err = exchangeCtx.Err()
	}
	if err != nil {
		cancel()
		pipeWriter.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(exchangeCtx.Err(), context.DeadlineExceeded) {
			return nil, E.Cause(exchangeCtx.Err(), "HTTP/2 CONNECT exchange exceeded ", C.TCPTimeout)
		}
		// golang.org/x/net/http2 has no exported sentinel for a peer that lacks
		// SETTINGS_ENABLE_CONNECT_PROTOCOL; it returns errExtendedConnectNotSupported
		// ("net/http: extended connect not supported by peer") from RoundTrip.
		if strings.Contains(err.Error(), "extended connect not supported") {
			return nil, E.Cause1(errExtendedConnectUnsupported, err)
		}
		// Classify at the ORIGINAL RoundTrip error, before the diagnostic context is added: the
		// verdict "the request was never accepted" may only come from the two transport sentinels.
		if classified := classifyHTTP2RoundTripError(err); classified != err {
			return nil, E.Cause(classified, "HTTP/2 CONNECT")
		}
		return nil, E.Cause(err, "HTTP/2 CONNECT")
	}
	if !successfulHTTP2ResponseStatus(request, response.StatusCode) {
		response.Body.Close()
		cancel()
		pipeWriter.Close()
		return nil, statusError(response)
	}
	// A successful MASQUE tunnel response must declare the Capsule Protocol: HTTP/2 has no
	// HTTP Datagrams, so the capsule framing is the tunnel's only data path (QP2-08). The
	// helper gates on the extended-CONNECT marker, because this same round trip also carries
	// ordinary TCP CONNECT tunnels.
	if err = requireHTTP2TunnelCapsuleProtocol(request, response.Header); err != nil {
		response.Body.Close()
		cancel()
		pipeWriter.Close()
		return nil, err
	}
	return &clientStreamConn{
		reader:     response.Body,
		writer:     pipeWriter,
		cancel:     cancel,
		localAddr:  M.Socksaddr{},
		remoteAddr: destination,
	}, nil
}

func (c *Client) connectAndClose(ctx context.Context, conn net.Conn, destination M.Socksaddr) (net.Conn, error) {
	result, err := c.connect(ctx, conn, destination)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return result, nil
}
