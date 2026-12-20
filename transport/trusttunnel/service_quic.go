//go:build with_quic

package trusttunnel

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"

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
	// halfClosed is the request-scoped signal set before the response FIN. quic-go cancels the
	// HTTP/3 request context as a side effect of closing this stream's send side; the tunnel's
	// context must not treat that expected cancellation as a peer reset.
	halfClosed *atomic.Bool
}

func (w *http3HalfCloseWriter) setTunnelHalfClosed(halfClosed *atomic.Bool) {
	w.access.Lock()
	w.halfClosed = halfClosed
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
	if w.halfClosed != nil {
		w.halfClosed.Store(true)
	}
	return w.stream.Close()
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
	listener, err := qtls.ListenEarly(conn, tlsConfig, &quic.Config{
		MaxIncomingStreams: serverMaxIncomingStreams,
		Allow0RTT:          false,
		MaxIdleTimeout:     serverIdleTimeout,
		DisablePathManager: true,
	})
	if err != nil {
		return err
	}
	server := &http3.Server{
		Handler:     s,
		IdleTimeout: serverIdleTimeout,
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
