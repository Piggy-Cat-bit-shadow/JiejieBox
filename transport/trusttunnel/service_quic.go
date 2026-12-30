//go:build with_quic

package trusttunnel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-quic"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	aTLS "github.com/sagernet/sing/common/tls"
)

// http3HalfCloseWriter gives a CONNECT response the HTTP/3 half-close: the response direction can
// send FIN while the request direction keeps reading. quic-go exposes the underlying QUIC stream
// (HTTPStream) only BEFORE any response body byte was written, so the writer takes the stream over
// at the first body write, and every write from then on is framed directly by that stream. Closing
// the stream's send direction is the FIN the tunnel client sees as the response EOF.
type http3HalfCloseWriter struct {
	http.ResponseWriter
	streamer interface {
		HTTPStream() *http3.Stream
	}

	access sync.Mutex
	stream *http3.Stream
	// signal is the request-scoped one-way cancel shared with the tunnel context. It is set before
	// the handler runs; closing our send side marks the local half-close before quic-go cancels the
	// send-stream context with ErrStreamClosed. A reset cause is forwarded regardless of whether a
	// local FIN was sent first.
	signal *tunnelSignal
	// observedOnce guards the per-stream observers (send-stream context and receive final size).
	observedOnce sync.Once
}

// testHookH3SendStreamDone blocks at the start of the send-stream completion callback. Tests use
// it to hold the quic-go notification until after a local CloseWrite and prove the cause check is
// not dependent on that goroutine winning a race.
var testHookH3SendStreamDone atomic.Pointer[func(*http3HalfCloseWriter)]

// testHookH3ReceiveTerminalBeforeProbe pauses the receive-side callback after it released
// w.access and before its TryWriteAll state probe. Tests use it to put a concurrent streaming
// Write (which holds the QUIC stream's writeOnce) under the probe deterministically.
var testHookH3ReceiveTerminalBeforeProbe atomic.Pointer[func(*http3HalfCloseWriter)]

func (w *http3HalfCloseWriter) bindTunnelSignal(signal *tunnelSignal) {
	w.access.Lock()
	w.signal = signal
	w.access.Unlock()
}

// ensureStreamLocked flushes the response headers and takes over the stream. HTTPStream panics once
// the response writer has counted a body byte, so this must be the first body operation.
func (w *http3HalfCloseWriter) ensureStreamLocked() {
	if w.stream != nil {
		return
	}
	w.ResponseWriter.WriteHeader(http.StatusOK)
	if flusher, isFlusher := w.ResponseWriter.(interface{ FlushError() error }); isFlusher {
		_ = flusher.FlushError()
	} else if flusher, isFlusher := w.ResponseWriter.(http.Flusher); isFlusher {
		flusher.Flush()
	}
	w.stream = w.streamer.HTTPStream()
	w.observeStreamLocked()
}

// observeStreamLocked installs the two observers quic-go exposes for a stream's terminal events.
// SendStream.Context is canceled once, with ErrStreamClosed for our own FIN or with a
// *quic.StreamError for a reset/STOP_SENDING. Reset after our FIN therefore has to come from the
// receive side: SetReceiveFinalSizeCallback fires for FIN or RESET_STREAM, and TryWriteAll(nil)
// exposes the STOP_SENDING error even after the one-shot send context is already ErrStreamClosed.
func (w *http3HalfCloseWriter) observeStreamLocked() {
	if w.stream == nil {
		return
	}
	w.observedOnce.Do(func() {
		if w.isPeerResetLocked() {
			w.signalPeerResetLocked()
		}
		context.AfterFunc(w.stream.Context(), w.sendStreamDone)
		quicStream := w.stream.QUICStream()
		if quicStream != nil {
			quicStream.SetReceiveFinalSizeCallback(func(int64) {
				go w.receiveTerminal()
			})
		}
	})
}

func (w *http3HalfCloseWriter) signalPeerResetLocked() {
	if w.signal != nil {
		w.signal.peerReset()
	}
}

// isQUICStreamResetError reports the one error class that proves a peer reset: the
// *quic.StreamError recorded by quic-go for STOP_SENDING / RESET_STREAM. ErrWouldBlock is a
// transient lock-contention answer from TryWriteAll (another Write holds the send stream's
// writeOnce); ErrStreamClosed is our own FIN; neither is a reset.
func isQUICStreamResetError(err error) bool {
	var streamError *quic.StreamError
	return errors.As(err, &streamError)
}

// isPeerResetLocked reports a reset already visible without waiting for the AfterFunc scheduling.
// context.Cause keeps quic-go's original cause; TryWriteAll(nil) is a state probe that also sees a
// STOP_SENDING recorded after the send context's first cancellation.
func (w *http3HalfCloseWriter) isPeerResetLocked() bool {
	if w.stream == nil {
		return false
	}
	if isQUICStreamResetError(context.Cause(w.stream.Context())) {
		return true
	}
	quicStream := w.stream.QUICStream()
	if quicStream == nil {
		return false
	}
	return isQUICStreamResetError(quicStream.TryWriteAll(nil))
}

func (w *http3HalfCloseWriter) sendStreamDone() {
	if hook := testHookH3SendStreamDone.Load(); hook != nil {
		(*hook)(w)
	}
	w.access.Lock()
	defer w.access.Unlock()
	if w.stream == nil {
		return
	}
	if isQUICStreamResetError(context.Cause(w.stream.Context())) {
		w.signalPeerResetLocked()
	}
}

// receiveTerminal runs after the receive side's final size is known. That happens on a normal
// request FIN as well as on RESET_STREAM. After a peer reset, the STOP_SENDING error is quic-go's
// durable signal (the send context's cause stays ErrStreamClosed once our own FIN ran first), so
// probe it briefly: RESET_STREAM and STOP_SENDING are commonly written back-to-back, and the
// callback can run between them. A normal FIN yields ErrStreamClosed/nil and cancels nothing.
func (w *http3HalfCloseWriter) receiveTerminal() {
	w.access.Lock()
	stream := w.stream
	signal := w.signal
	w.access.Unlock()
	if stream == nil {
		return
	}
	quicStream := stream.QUICStream()
	if quicStream == nil {
		return
	}
	if hook := testHookH3ReceiveTerminalBeforeProbe.Load(); hook != nil {
		(*hook)(w)
	}
	// TryWriteAll(nil) returns quic.ErrWouldBlock whenever another normal Write currently holds
	// the send stream's writeOnce lock. That is lock contention, not a reset. Retry briefly while
	// the writer makes progress; a true reset recorded by quic-go is a *quic.StreamError once the
	// probe gets the lock (and the blocked Write also fails with that StreamError).
	const probeAttempts = 40
	for attempt := 0; attempt < probeAttempts; attempt++ {
		err := quicStream.TryWriteAll(nil)
		if isQUICStreamResetError(err) {
			if signal != nil {
				signal.peerReset()
			}
			return
		}
		if !errors.Is(err, quic.ErrWouldBlock) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	// The receive final-size callback fires for FIN and RESET_STREAM alike. With no unread data
	// the raw receive side returns EOF for the former and *quic.StreamError for the latter; Peek
	// observes that without consuming bytes. If unread data is still buffered it returns that data
	// instead, and ServerConn.Read forwards the reset error to the same signal once it drains.
	var probe [1]byte
	_, err := quicStream.Peek(probe[:])
	if isQUICStreamResetError(err) {
		if signal != nil {
			signal.peerReset()
		}
	}
}

func (w *http3HalfCloseWriter) Write(p []byte) (int, error) {
	w.access.Lock()
	defer w.access.Unlock()
	w.ensureStreamLocked()
	if w.stream == nil {
		return 0, net.ErrClosed
	}
	return w.stream.Write(p)
}

func (w *http3HalfCloseWriter) FlushError() error {
	w.access.Lock()
	defer w.access.Unlock()
	if w.stream != nil {
		return nil
	}
	if flusher, isFlusher := w.ResponseWriter.(interface{ FlushError() error }); isFlusher {
		return flusher.FlushError()
	}
	if flusher, isFlusher := w.ResponseWriter.(http.Flusher); isFlusher {
		flusher.Flush()
	}
	return nil
}

func (w *http3HalfCloseWriter) Flush() {
	_ = w.FlushError()
}

// CloseWrite ends the response direction with FIN.
func (w *http3HalfCloseWriter) CloseWrite() error {
	w.access.Lock()
	defer w.access.Unlock()
	w.ensureStreamLocked()
	if w.stream == nil {
		return net.ErrClosed
	}
	if w.isPeerResetLocked() {
		// A peer reset may have arrived before the AfterFunc that forwards quic-go's original
		// StreamError ran. Check the cause synchronously before claiming this is our own FIN.
		w.signalPeerResetLocked()
		return w.stream.Close()
	}
	if w.signal != nil {
		w.signal.halfClosed.Store(true)
	}
	err := w.stream.Close()
	if w.isPeerResetLocked() {
		w.signalPeerResetLocked()
	}
	return err
}

// CloseResponse is the full-close hook: it only ends a response that the writer already took over.
// Without a hijack the HTTP/3 server finalizes the response itself.
func (w *http3HalfCloseWriter) CloseResponse() error {
	w.access.Lock()
	defer w.access.Unlock()
	if w.stream == nil {
		return nil
	}
	return w.stream.Close()
}

func (w *http3HalfCloseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func init() {
	wrapResponseWriter = func(writer http.ResponseWriter) http.ResponseWriter {
		streamer, isStreamer := writer.(interface {
			HTTPStream() *http3.Stream
		})
		if !isStreamer {
			return writer
		}
		return &http3HalfCloseWriter{ResponseWriter: writer, streamer: streamer}
	}
}

// ServeQUIC serves HTTP/3 on the packet conn until it fails or the service is
// closed. The caller keeps ownership of conn.
func (s *Service) ServeQUIC(conn net.PacketConn, tlsConfig aTLS.ServerConfig) error {
	if tlsConfig == nil {
		return E.New("trusttunnel: TLS is required")
	}
	congestionControl, err := congestionControlFunc(s.ctx, s.congestion)
	if err != nil {
		return err
	}
	err = qtls.ConfigureHTTP3(tlsConfig)
	if err != nil {
		return err
	}
	if !common.Contains(tlsConfig.NextProtos(), http3.NextProtoH3) {
		tlsConfig.SetNextProtos(append(append([]string{}, tlsConfig.NextProtos()...), http3.NextProtoH3))
	}
	idleTimeout := time.Duration(serverIdleTimeout.Load())
	listener, err := qtls.ListenEarly(conn, tlsConfig, &quic.Config{
		MaxIncomingStreams: serverMaxIncomingStreams,
		Allow0RTT:          false,
		MaxIdleTimeout:     idleTimeout,
		DisablePathManager: true,
	})
	if err != nil {
		return err
	}
	server := &http3.Server{
		Handler:        s,
		IdleTimeout:    idleTimeout,
		MaxHeaderBytes: serverMaxHeaderListSize,
		ConnContext: func(ctx context.Context, conn *quic.Conn) context.Context {
			conn.SetCongestionControl(congestionControl(conn))
			if negotiated := conn.ConnectionState().TLS.NegotiatedProtocol; negotiated != http3.NextProtoH3 {
				// This is the failure that used to be completely silent on the server: the
				// client offered a shared ALPN list, QUIC picked h2, and the only trace was a
				// client-side fallback. One line per connection is cheap and names the shape.
				if s.logger != nil {
					s.logger.WarnContext(ctx, "trusttunnel: HTTP/3 connection negotiated ALPN ",
						strconv.Quote(negotiated), ", expected ", strconv.Quote(http3.NextProtoH3),
						"; clients that require h3 cannot use this listener")
				}
			}
			// A QUIC stream's context is canceled when its WRITE side closes, which is exactly what
			// the response half-close does; the tunnel must keep reading the request after that.
			// Bind the tunnel's lifetime to the connection instead (this ctx ends when the QUIC
			// connection closes), and keep it reachable from each request context.
			return context.WithValue(ctx, tunnelContextKey{}, ctx)
		},
	}
	closer := &http3Closer{server: server, listener: listener}
	if !s.track(closer) {
		closer.Close()
		return net.ErrClosed
	}
	defer s.untrack(closer)
	err = server.ServeListener(listener)
	if s.isClosed() {
		return net.ErrClosed
	}
	return err
}

type http3Closer struct {
	server   *http3.Server
	listener qtls.EarlyListener
}

func (c *http3Closer) Close() error {
	return common.Close(c.server, c.listener)
}
