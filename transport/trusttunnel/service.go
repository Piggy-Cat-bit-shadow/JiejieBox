package trusttunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/auth"
	"github.com/sagernet/sing/common/baderror"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	aTLS "github.com/sagernet/sing/common/tls"

	"golang.org/x/net/http2"
)

const (
	// serverMaxConcurrentStreams mirrors the official endpoint's max_concurrent_streams.
	serverMaxConcurrentStreams = 1000
	// serverMaxIncomingStreams mirrors the endpoint's initial_max_streams_bidi.
	serverMaxIncomingStreams = 4096

	serverHandshakeTimeout = 15 * time.Second

	// serverMaxHeaderListSize is the official endpoint's HTTP/2 max_header_list_size
	// (http2_codec.rs sets it from header_table_size, default 65536). HTTP/3 applies the same
	// bound through quic-go's MaxHeaderBytes so both carriers refuse oversized concurrent header
	// lists instead of letting 1000 streams pin 1MiB each.
	serverMaxHeaderListSize = 64 << 10

	// The HTTP/2 receive parameters are the official endpoint's defaults
	// (lib/src/settings.rs:801-818, applied in http2_codec.rs:60-77). They are
	// stated here explicitly because they are advertised on the wire by this
	// package's HTTP/2 server (service_http2.go) and are pinned by
	// TestServerHTTP2SettingsArePinned: the Go toolchain's defaults are neither
	// these values nor stable (Go 1.27 advertises MAX_FRAME_SIZE=1 MiB and
	// INITIAL_WINDOW_SIZE=1 MiB).
	//
	// Value rationale, answering the one product question this pin raises
	// ("official or Chrome disguise?"): this is the SERVER half, and a
	// TrustTunnel client never presents a browser fingerprint to it. Matching the
	// official endpoint keeps the negotiated windows identical to a real
	// endpoint and bounds the credit a client can park in this process:
	//   - stream window 128 KiB  = official initial_stream_window_size;
	//   - connection window 8 MiB = official initial_connection_window_size;
	//   - frame size 16384       = official max_frame_size (also the RFC minimum);
	//   - header table 65536     = official header_table_size;
	//   - 1000 concurrent streams = official max_concurrent_streams.
	serverStreamReceiveWindow     = 128 << 10
	serverConnectionReceiveWindow = 8 << 20
	serverMaxFrameSize            = 16384
	serverHeaderTableSize         = 65536
)

// serverIdleTimeout mirrors the official endpoint's client_listener_timeout_secs. Production
// never changes the 600s default; the shortened-timeout active-idle experiments store a test
// value atomically. Server goroutines can still be unwinding when a test restores the default,
// so every reader must use Load rather than reading the shared value unsynchronized.
var serverIdleTimeout atomic.Int64

func init() {
	serverIdleTimeout.Store(int64(600 * time.Second))
}

// Metadata describes one tunnelled connection or UDP flow.
type Metadata struct {
	// User is the authenticated username.
	User string
	// Source is the client: the session's remote address, or for UDP the
	// frame's source when the client sent one.
	Source M.Socksaddr
	// Destination is the CONNECT authority (a domain is kept as a domain) or the
	// frame's destination.
	Destination M.Socksaddr
	Network     string
}

// Handler receives the server's tunnelled traffic.
type Handler interface {
	// NewConnection is called for a TCP CONNECT. It must hand conn over and
	// return; the stream stays open until conn is closed. The CONNECT is answered
	// 200 on the first Read or Write of conn, or 502 by Fail.
	NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata)
	// NewPacketConnection is called for each new UDP flow of a _udp2 stream.
	NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata Metadata)
}

type ServiceOptions struct {
	Context context.Context
	Logger  logger.ContextLogger
	Handler Handler
	Users   []auth.User
	// QUIC configures the HTTP/3 transport; nil means CUBIC.
	QUIC *QUICOptions
	// UDPLimits bounds the _udp2 associations of the service; zero takes the
	// defaults in UDPLimits. Tests lower the limits to reach the refusal paths
	// without thousands of sockets.
	UDPLimits UDPLimits
}

// Service is the server half: it serves CONNECT over HTTP/2 (ServeTCP) and
// HTTP/3 (ServeQUIC, with_quic only) and hands the tunnelled traffic to the
// Handler.
type Service struct {
	ctx        context.Context
	logger     logger.ContextLogger
	handler    Handler
	users      userTable
	congestion string

	udp *udpBudget

	access  sync.Mutex
	closed  bool
	closers map[io.Closer]struct{}
}

func NewService(options ServiceOptions) (*Service, error) {
	if options.Handler == nil {
		return nil, E.New("trusttunnel: missing handler")
	}
	var congestion string
	if options.QUIC != nil {
		congestion = options.QUIC.CongestionControl
	}
	err := validateCongestionControl(congestion)
	if err != nil {
		return nil, err
	}
	ctx := options.Context
	if ctx == nil {
		ctx = context.Background()
	}
	contextLogger := options.Logger
	if contextLogger == nil {
		contextLogger = logger.NOP()
	}
	service := &Service{
		ctx:        ctx,
		logger:     contextLogger,
		handler:    options.Handler,
		congestion: congestion,
		udp:        newUDPBudget(options.UDPLimits),
		closers:    make(map[io.Closer]struct{}),
	}
	service.users.update(options.Users)
	return service, nil
}

// UpdateUsers replaces the user table; established sessions are not affected,
// new requests are checked against the new table.
func (s *Service) UpdateUsers(users []auth.User) {
	s.users.update(users)
}

// UDPStats reports the service-wide _udp2 accounting: live associations, bytes
// waiting in their queues and the refusals since start. The limits themselves
// live in UDPLimits.
func (s *Service) UDPStats() UDPStats {
	return s.udp.stats()
}

// ServeTCP serves HTTP/2 over TLS on the listener until it fails or the service
// is closed. Connections that do not negotiate h2 are closed; HTTP/1.1 is not
// served.
func (s *Service) ServeTCP(listener net.Listener, tlsConfig aTLS.ServerConfig) error {
	if tlsConfig == nil {
		return E.New("trusttunnel: TLS is required")
	}
	if nextProtos := tlsConfig.NextProtos(); !common.Contains(nextProtos, http2.NextProtoTLS) {
		tlsConfig.SetNextProtos(append([]string{http2.NextProtoTLS}, nextProtos...))
	}
	if !s.track(listener) {
		return net.ErrClosed
	}
	defer s.untrack(listener)
	var tempDelay time.Duration
	for {
		conn, err := listener.Accept()
		if err != nil {
			if s.isClosed() {
				return net.ErrClosed
			}
			//nolint:staticcheck
			if netErr, isNetErr := err.(net.Error); isNetErr && netErr.Temporary() {
				if tempDelay == 0 {
					tempDelay = 5 * time.Millisecond
				} else {
					tempDelay = min(tempDelay*2, time.Second)
				}
				s.logger.Error("trusttunnel: accept: ", err, "; retrying in ", tempDelay)
				time.Sleep(tempDelay)
				continue
			}
			return err
		}
		tempDelay = 0
		go s.serveHTTP2(conn, tlsConfig)
	}
}

func (s *Service) serveHTTP2(conn net.Conn, tlsConfig aTLS.ServerConfig) {
	if !s.track(conn) {
		conn.Close()
		return
	}
	defer s.untrack(conn)
	defer conn.Close()
	handshakeCtx, cancel := context.WithTimeout(s.ctx, serverHandshakeTimeout)
	tlsConn, err := aTLS.ServerHandshake(handshakeCtx, conn, tlsConfig)
	cancel()
	if err != nil {
		s.logger.DebugContext(s.ctx, "trusttunnel: TLS handshake from ", conn.RemoteAddr(), ": ", err)
		return
	}
	if negotiated := tlsConn.ConnectionState().NegotiatedProtocol; negotiated != http2.NextProtoTLS {
		// A permanent configuration failure, not a transient blip: a client that offered something this
		// listener can speak but is not h2 gets its connection closed here, every time. Debug made the
		// TCP half of the ALPN incident invisible while the QUIC half already warns.
		s.logger.WarnContext(s.ctx, "trusttunnel: closing connection from ", conn.RemoteAddr(),
			": ALPN ", negotiated, " is not h2; check tls.alpn or the client's protocol selection")
		return
	}
	// The HTTP/2 server is this package's own small implementation (service_http2.go): net/http
	// cannot end a response while the handler is still reading the request, and the tunnel needs
	// exactly that to deliver a request tail after the target's FIN.
	s.serveHTTP2Connection(tlsConn)
}

// Close stops every listener and closes every session; streams and UDP flows
// end with them.
func (s *Service) Close() error {
	s.access.Lock()
	if s.closed {
		s.access.Unlock()
		return nil
	}
	s.closed = true
	closers := make([]io.Closer, 0, len(s.closers))
	for closer := range s.closers {
		closers = append(closers, closer)
	}
	s.closers = nil
	s.access.Unlock()
	var errs []error
	for _, closer := range closers {
		err := closer.Close()
		if err != nil && !E.IsClosed(err) {
			errs = append(errs, err)
		}
	}
	return E.Errors(errs...)
}

func (s *Service) track(closer io.Closer) bool {
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed {
		return false
	}
	s.closers[closer] = struct{}{}
	return true
}

func (s *Service) untrack(closer io.Closer) {
	s.access.Lock()
	defer s.access.Unlock()
	delete(s.closers, closer)
}

func (s *Service) isClosed() bool {
	s.access.Lock()
	defer s.access.Unlock()
	return s.closed
}

// writeErrorResponse answers a non-CONNECT failure. The official endpoint sends
// Content-Length: 0 on every bad response (http_codec.rs:121-136); it is set explicitly instead of
// relying on the HTTP/2 stack's zero-body handling, which is a toolchain detail and does not cover
// the flushed 502 path.
func writeErrorResponse(writer http.ResponseWriter, statusCode int) {
	writer.Header().Set(headerContentLength, "0")
	writer.WriteHeader(statusCode)
}

// ServeHTTP handles one request of an HTTP/2 or HTTP/3 session.
func (s *Service) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	ctx, signal, releaseTunnelContext := tunnelContext(request)
	defer releaseTunnelContext()
	source := M.ParseSocksaddr(request.RemoteAddr).Unwrap()
	if request.Method != http.MethodConnect {
		// A browser or a scanner sees a web server with nothing on it.
		writeErrorResponse(writer, http.StatusNotFound)
		return
	}
	username, authenticated := s.users.verify(request.Header.Get(headerProxyAuthorization))
	if !authenticated {
		s.logger.ErrorContext(ctx, "trusttunnel: process connection from ", source, ": authentication failed")
		writer.Header().Set(headerProxyAuthenticate, proxyAuthenticateValue)
		writeErrorResponse(writer, http.StatusProxyAuthRequired)
		return
	}
	authority := request.Host
	if authority == "" && request.URL != nil {
		authority = request.URL.Host
	}
	switch authority {
	case AuthorityCheck:
		writer.WriteHeader(http.StatusOK)
		flush(writer)
		return
	case AuthorityICMP:
		writeErrorResponse(writer, http.StatusNotFound)
		return
	case AuthorityUDP:
		s.serveUDP(ctx, writer, request, username, source)
		return
	}
	destination, err := parseAuthority(authority)
	if err != nil {
		s.logger.DebugContext(ctx, "trusttunnel: process connection from ", source, ": ", err)
		writeErrorResponse(writer, http.StatusBadRequest)
		return
	}
	conn := &ServerConn{
		reader:      request.Body,
		writer:      wrapResponseWriter(writer),
		source:      source,
		destination: destination,
		done:        make(chan struct{}),
	}
	if signal != nil {
		if binder, isBinder := conn.writer.(interface{ bindTunnelSignal(*tunnelSignal) }); isBinder {
			binder.bindTunnelSignal(signal)
		}
		conn.onPeerReset = signal.peerReset
	}
	if localAddr, loaded := ctx.Value(http.LocalAddrContextKey).(net.Addr); loaded {
		conn.local = M.SocksaddrFromNet(localAddr).Unwrap()
	}
	s.handler.NewConnection(ctx, conn, Metadata{
		User:        username,
		Source:      source,
		Destination: destination,
		Network:     N.NetworkTCP,
	})
	select {
	case <-conn.done:
	case <-ctx.Done():
	}
	// No write may reach the response writer once the handler returns.
	conn.Close()
}

// parseAuthority parses host:port; a missing or zero port is an error.
func parseAuthority(authority string) (M.Socksaddr, error) {
	host, port, err := net.SplitHostPort(authority)
	if err != nil {
		return M.Socksaddr{}, E.Cause(err, "parse authority")
	}
	destination := M.ParseSocksaddrHostPortStr(host, port)
	if !destination.IsValid() || destination.Port == 0 {
		return M.Socksaddr{}, E.New("invalid authority: ", authority)
	}
	return destination, nil
}

func flush(writer http.ResponseWriter) error {
	return http.NewResponseController(writer).Flush()
}

// responseHalfCloser ends a response direction without ending the request direction. Both server
// carriers implement it: the HTTP/2 server in this package and the HTTP/3 response writer through
// quic-go's stream hijack. A writer that does not implement it keeps the older full-duplex shape,
// where the response ends when ServeHTTP returns.
type responseHalfCloser interface {
	CloseWrite() error
}

// wrapResponseWriter attaches the carrier's response half-close capability when the writer offers
// one. It is replaced by the with_quic half of the package so this file stays build-tag free.
var wrapResponseWriter = func(writer http.ResponseWriter) http.ResponseWriter {
	return writer
}

// tunnelContextKey stores the carrier context that bounds a tunnel's life from the request context.
// HTTP/2's request context already has the right lifetime (it is canceled by the stream's reset or
// the connection's close, not by a response FIN). A QUIC stream's context is canceled when its
// write side closes, which the response half-close does on purpose, so the HTTP/3 carrier stores
// the connection-lifetime context here. The returned context is derived from that connection
// context, with a cancellation copied from the request context until the response half-closes:
// before the half-close a request-context cancellation is a peer reset; after it the cancellation is
// our own FIN and must not end the tunnel. A reset after the half-close is observed from the
// receive final-size callback (or the body read) and cancels the signal.
type tunnelContextKey struct{}

// tunnelSignal carries the one-way cancel of a CONNECT tunnel's derived context. The HTTP/3 carrier
// resolves the two terminal events that quic-go exposes through the same stream context: a local
// SendStream.Close cancels it with ErrStreamClosed, a peer reset cancels it with a *quic.StreamError
// (or reaches the receive side through the stream's final-size callback). The signal separates
// "we intentionally half-closed the response" from "the peer reset this stream" so a late callback
// cannot turn the former into a reset verdict, and a reset arriving after the local FIN still
// cancels the handler.
type tunnelSignal struct {
	cancel     context.CancelFunc
	cancelOnce sync.Once
	halfClosed atomic.Bool
}

// testHookTunnelRequestContextDone delays the request-context cancellation callback. Tests use it
// to hold that callback until after a local response FIN and prove the synchronous stream-cause
// check does not depend on callback scheduling.
var testHookTunnelRequestContextDone atomic.Pointer[func()]

func (s *tunnelSignal) peerReset() {
	s.cancelOnce.Do(s.cancel)
}

// tunnelContext returns the context that bounds the CONNECT tunnel, the per-request signal the
// HTTP/3 carrier uses, and the cleanup. The stream's own reset must end it; the response half-close
// must not.
func tunnelContext(request *http.Request) (context.Context, *tunnelSignal, func()) {
	carrierContext, loaded := request.Context().Value(tunnelContextKey{}).(context.Context)
	if !loaded {
		return request.Context(), nil, func() {}
	}
	ctx, cancel := context.WithCancel(carrierContext)
	signal := &tunnelSignal{cancel: cancel}
	stop := context.AfterFunc(request.Context(), func() {
		if hook := testHookTunnelRequestContextDone.Load(); hook != nil {
			(*hook)()
		}
		if !signal.halfClosed.Load() {
			signal.peerReset()
		}
	})
	return ctx, signal, func() {
		stop()
		cancel()
	}
}

// ServerConn is a TCP CONNECT stream on the server side. The answer to the
// CONNECT is deferred: 200 goes out on the first Read or Write, 502 with an
// X-Warning on Fail (or on Close before any I/O), so that the client sees a
// failed dial as an error rather than as a dead stream.
type ServerConn struct {
	reader      io.ReadCloser
	writer      http.ResponseWriter
	source      M.Socksaddr
	destination M.Socksaddr
	local       M.Socksaddr

	access    sync.Mutex
	responded bool
	closed    bool
	// writeClosed marks the response direction as ended (the target's FIN). readEOF marks the
	// request direction as ended (the client's FIN). Either one alone is a half-close; the stream is
	// released only when both are known (or the whole connection is closed).
	writeClosed bool
	readEOF     bool
	finished    bool
	done        chan struct{}
	onPeerReset func()
}

func (c *ServerConn) respondLocked() error {
	if c.responded {
		return nil
	}
	c.responded = true
	c.writer.WriteHeader(http.StatusOK)
	return flush(c.writer)
}

func (c *ServerConn) failLocked(err error) {
	if c.responded {
		return
	}
	c.responded = true
	warning := warningFor(err)
	c.writer.Header().Set(headerWarning, warning)
	// The official endpoint adds X-Adguard-Vpn-Error: <host> on its two DNS-refusal verdicts
	// (http_downstream.rs:463-470). The code alone does not name WHICH host was refused.
	if code, _ := parseWarning(warning); code == WarningDNSLoopback || code == WarningDNSNonRoutable {
		host := c.destination.Fqdn
		if host == "" {
			host = c.destination.AddrString()
		}
		c.writer.Header().Set(headerDNSError, host)
	}
	c.writer.Header().Set(headerContentLength, "0")
	c.writer.WriteHeader(http.StatusBadGateway)
	flush(c.writer)
}

func (c *ServerConn) Read(p []byte) (int, error) {
	c.access.Lock()
	if c.closed {
		c.access.Unlock()
		return 0, net.ErrClosed
	}
	err := c.respondLocked()
	c.access.Unlock()
	if err != nil {
		return 0, wrapWriteError(err)
	}
	n, err := c.reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) && c.onPeerReset != nil {
		// A request-body read error that is not the graceful FIN is the receive-side reset
		// notification for a handler that was actually reading the body. H3_REQUEST_CANCELLED is
		// also a peer reset here; the later streamClosedError mapping only decides the I/O error.
		c.onPeerReset()
	}
	mappedErr := baderror.WrapH2(err)
	if closedErr := streamClosedError(err); closedErr != nil {
		mappedErr = closedErr
	}
	if errors.Is(mappedErr, io.EOF) {
		// The client ended its write direction. That is half of the stream ending, not the whole
		// stream: the response direction may still carry data. It ends the response only when the
		// target has already half-closed too.
		c.access.Lock()
		c.readEOF = true
		if c.writeClosed {
			c.finishLocked()
		}
		c.access.Unlock()
	}
	return n, mappedErr
}

func (c *ServerConn) Write(p []byte) (int, error) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.closed {
		return 0, net.ErrClosed
	}
	if c.writeClosed {
		return 0, net.ErrClosed
	}
	err := c.respondLocked()
	if err != nil {
		return 0, wrapWriteError(err)
	}
	n, err := c.writer.Write(p)
	if err == nil {
		err = flush(c.writer)
	}
	mappedErr := wrapWriteError(err)
	if mappedErr != nil && c.onPeerReset != nil {
		// The streaming Write failed; for HTTP/3 this is the durable place where a peer reset is
		// observed when the receive-side TryWriteAll probe could only see ErrWouldBlock (another
		// Write was holding writeOnce) and the receive final-size callback had no reset text.
		c.onPeerReset()
	}
	return n, mappedErr
}

// CloseWrite ends the response direction only: the target has no more bytes to send, but the request
// direction may still be carrying them. It is the server's FIN, and the reason a target that only
// half-closes no longer loses the rest of the client's request.
//
// # Why the response ends here and not at the request EOF
//
// The two directions of a CONNECT stream are independent. The client may wait for the response EOF
// before sending the rest of its request - "read the answer, then upload" - so binding the response
// end to the request EOF makes the two halves wait for each other. CloseWrite therefore ends the
// response direction NOW, through the carrier's own half-close capability:
//   - the HTTP/2 server sends an empty END_STREAM DATA frame for this stream, and keeps reading the
//     request body;
//   - the HTTP/3 response writer closes the QUIC stream's send direction, and keeps reading.
//
// What remains delayed is only the stream's release: the handler keeps reading until the client's
// FIN (or reset) arrives, then ServeHTTP returns.
func (c *ServerConn) CloseWrite() error {
	c.access.Lock()
	if c.closed || c.writeClosed {
		c.access.Unlock()
		return nil
	}
	err := c.respondLocked()
	flushErr := error(nil)
	if err == nil {
		flushErr = flush(c.writer)
	}
	halfCloseErr := error(nil)
	if err == nil && flushErr == nil {
		if halfCloser, isHalfCloser := c.writer.(responseHalfCloser); isHalfCloser {
			halfCloseErr = halfCloser.CloseWrite()
		}
	}
	c.writeClosed = true
	if c.readEOF {
		c.finishLocked()
	}
	c.access.Unlock()
	if err != nil {
		return wrapWriteError(err)
	}
	if flushErr != nil {
		return wrapWriteError(flushErr)
	}
	return wrapWriteError(halfCloseErr)
}

// finishLocked ends ServeHTTP for this stream, which sends the response END_STREAM and releases the
// handler's hold on the CONNECT. It is called at most once.
func (c *ServerConn) finishLocked() {
	if c.finished {
		return
	}
	c.finished = true
	close(c.done)
}

// wrapWriteError maps a stream the client ended (NO_ERROR, CANCEL and their
// HTTP/3 forms) to net.ErrClosed and other HTTP/2 errors through
// baderror.WrapH2.
func wrapWriteError(err error) error {
	if isStreamClosed(err) {
		return net.ErrClosed
	}
	return baderror.WrapH2(err)
}

// Fail answers the CONNECT with 502 and closes the stream. err selects the
// X-Warning code: 302 for a timeout, 301 for an unreachable host, 300
// otherwise. After the CONNECT was answered it only closes the stream.
func (c *ServerConn) Fail(err error) error {
	c.access.Lock()
	if !c.closed {
		c.failLocked(err)
	}
	c.access.Unlock()
	return c.Close()
}

func (c *ServerConn) Close() error {
	c.access.Lock()
	if c.closed {
		c.access.Unlock()
		return nil
	}
	c.failLocked(nil)
	c.closed = true
	c.finishLocked()
	// A carrier that already took over the response direction (the HTTP/3 hijacked stream) must be
	// ended here too: the carrier's own handler-return finalization is skipped for a hijacked
	// stream.
	if responseCloser, isResponseCloser := c.writer.(interface{ CloseResponse() error }); isResponseCloser {
		_ = responseCloser.CloseResponse()
	}
	c.access.Unlock()
	return c.reader.Close()
}

func (c *ServerConn) LocalAddr() net.Addr {
	return c.local
}

func (c *ServerConn) RemoteAddr() net.Addr {
	return c.source
}

func (c *ServerConn) SetDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *ServerConn) SetReadDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *ServerConn) SetWriteDeadline(t time.Time) error {
	return os.ErrInvalid
}

func (c *ServerConn) NeedAdditionalReadDeadline() bool {
	return true
}
