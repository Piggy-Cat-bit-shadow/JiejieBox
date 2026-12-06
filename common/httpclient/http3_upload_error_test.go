//go:build with_quic

package httpclient

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

// What a request-body read error means on an HTTP/3 stream.
//
// This is the minimal experiment behind TestFirstUploadReadErrorStillClosesTheBody. It drives the
// pinned quic-go http3.Transport directly (no sing-box wrapper) against a real HTTP/3 server that
// records what its handler read, and it gates the first body Read on the handler having started.
// The gate is what makes the wire observation deterministic: without it the client's RESET_STREAM
// can overtake its own request HEADERS, the handler never runs, and the peer has nothing to
// observe - the request is then incomplete in an even stronger sense.
//
// The pinned quic-go (github.com/sagernet/quic-go via the go.mod replace):
//
//   - writes the request body in its own goroutine - "send the request body asynchronously"
//     (http3/client.go:397-423);
//   - reports a body error to httptrace.WroteRequest (http3/client.go:407, http3/trace.go:77-81),
//     NOT as RoundTrip's error. doRequest propagates only sendRequestHeader and ReadResponse
//     failures (http3/client.go:382-455), so a response obtained around the body error is returned
//     with err == nil (http3/transport.go:255-274);
//   - cancels the write direction on any non-EOF Read error through cancelingReader
//     (http3/client.go:343-356), i.e. the peer sees RESET_STREAM, not FIN. quic-go's
//     SendStream.CancelWrite documents that the peer may observe the cancellation before in-flight
//     data - here, even before the request HEADERS (send_stream.go:683-688).
//
// So "RoundTrip returned an error" is not the guarantee to pin. The wire is: the peer must never
// see the upload as complete, and the body must be closed exactly once.

// peerUploadObservation is what the HTTP/3 server's handler saw when it read the request body.
type peerUploadObservation struct {
	readBytes   int64
	readErr     error
	handlerRan  chan struct{}
	handlerDone chan struct{}
	ranOnce     sync.Once
	doneOnce    sync.Once
}

// startUploadObservationH3Server runs a real HTTP/3 server whose handler records the request-body
// read and then answers 200 (a server is free to answer even though the upload was incomplete).
func startUploadObservationH3Server(t *testing.T) (*peerUploadObservation, string) {
	t.Helper()
	observation := &peerUploadObservation{
		handlerRan:  make(chan struct{}),
		handlerDone: make(chan struct{}),
	}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	qtls.SetDesiredBufferSizes(packetConn)
	server := &http3.Server{
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{retrySafetyCertificate(t)},
			NextProtos:   []string{http3.NextProtoH3},
		},
		QUICConfig: &quic.Config{HandshakeIdleTimeout: 5 * time.Second},
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			observation.ranOnce.Do(func() { close(observation.handlerRan) })
			n, readErr := io.Copy(io.Discard, request.Body)
			observation.readBytes = n
			observation.readErr = readErr
			writer.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(writer, "ok")
			observation.doneOnce.Do(func() { close(observation.handlerDone) })
		}),
	}
	go func() { _ = server.Serve(packetConn) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = packetConn.Close()
	})
	return observation, packetConn.LocalAddr().String()
}

// firstReadErrorBody fails its very first Read and reports no bytes.
type firstReadErrorBody struct{}

func (firstReadErrorBody) Read([]byte) (int, error) {
	return 0, errors.New("first upload read failed")
}

func (firstReadErrorBody) Close() error { return nil }

// gatedFirstReadErrorBody fails its very first Read, but only once the peer's handler has started:
// that orders HEADERS delivery before the reset and makes the peer's observation deterministic.
type gatedFirstReadErrorBody struct {
	body firstReadErrorBody
	gate <-chan struct{}
	ctx  context.Context
}

func (b *gatedFirstReadErrorBody) Read(p []byte) (int, error) {
	select {
	case <-b.gate:
		return b.body.Read(p)
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	}
}

func (b *gatedFirstReadErrorBody) Close() error { return nil }

func newUploadObservationTransport(address string) *http3.Transport {
	dial := dialRetrySafetyH3(address)
	return &http3.Transport{
		TLSClientConfig: &stdTLS.Config{InsecureSkipVerify: true},
		QUICConfig:      &quic.Config{HandshakeIdleTimeout: 2 * time.Second},
		Dial: func(ctx context.Context, _ string, tlsConfig *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
			return dial(ctx, tlsConfig, quicConfig)
		},
	}
}

// TestFirstUploadReadErrorPeerSeesIncompleteUpload pins the dependency behaviour that the product
// test depends on: a first-Read error resets the stream (the peer reads an HTTP/3 cancellation, 0
// bytes, never EOF) while RoundTrip still reports the 200 the server wrote afterwards.
//
// If this ever fails because RoundTrip starts reporting the body error, that is a dependency
// behaviour change, not a product regression: revisit TestFirstUploadReadErrorStillClosesTheBody,
// which deliberately accepts both dispositions.
func TestFirstUploadReadErrorPeerSeesIncompleteUpload(t *testing.T) {
	observation, address := startUploadObservationH3Server(t)
	transport := newUploadObservationTransport(address)
	t.Cleanup(func() { _ = transport.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	tracked := &auditTrackedBody{Reader: &gatedFirstReadErrorBody{gate: observation.handlerRan, ctx: ctx}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+address, tracked)
	require.NoError(t, err)
	response, roundTripErr := transport.RoundTrip(request)
	select {
	case <-observation.handlerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("the server handler never finished reading the request body")
	}
	if response != nil {
		_ = response.Body.Close()
	}

	require.Error(t, observation.readErr, "the peer observed the upload as complete")
	var h3Err *http3.Error
	require.ErrorAs(t, observation.readErr, &h3Err)
	require.Equal(t, http3.ErrCodeRequestCanceled, h3Err.ErrorCode,
		"the client must reset the upload (H3_REQUEST_CANCELLED), not end it with FIN")
	require.Equal(t, int64(0), observation.readBytes, "no upload byte may be presented as a complete body")
	require.NoError(t, roundTripErr,
		"the pinned quic-go reports the body error through httptrace.WroteRequest, not RoundTrip")
	require.NotNil(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
}
