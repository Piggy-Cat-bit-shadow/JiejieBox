package http

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// QP2-01: CONNECT-UDP reports target establishment the same way on all three
// carriers. The success status (101 for HTTP/1, 200 for HTTP/2 and HTTP/3) is
// written only after the target socket exists, and a failure before that point
// is answered with the one shared mapping (DNS -> 502 + error=dns_error,
// timeout -> 504, anything else -> 502). Previously HTTP/1 and HTTP/2 answered
// success first and dialled afterwards, so the same failure produced a tunnel
// that was up and then silently dead.

// connectUDPSetupHandler stands in for the routing layer. On success it performs
// a real UDP socket establishment against a silent loopback target, so "the
// target is ready" is a real socket and not a flag.
type connectUDPSetupHandler struct {
	setupErr     error
	established  chan struct{}
	release      chan struct{}
	beforeReport func()
}

func newConnectUDPSetupHandler(setupErr error) *connectUDPSetupHandler {
	return &connectUDPSetupHandler{setupErr: setupErr, established: make(chan struct{})}
}

func (h *connectUDPSetupHandler) NewConnectionEx(context.Context, net.Conn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc) {
}

func (h *connectUDPSetupHandler) NewPacketConnectionEx(_ context.Context, conn N.PacketConn, _ M.Socksaddr, _ M.Socksaddr, onClose N.CloseHandlerFunc) {
	if h.beforeReport != nil {
		h.beforeReport()
	}
	if h.setupErr != nil {
		N.CloseOnHandshakeFailure(conn, onClose, h.setupErr)
		return
	}
	target, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		N.CloseOnHandshakeFailure(conn, onClose, err)
		return
	}
	clientSocket, err := net.DialUDP("udp", nil, target.LocalAddr().(*net.UDPAddr))
	if err != nil {
		_ = target.Close()
		N.CloseOnHandshakeFailure(conn, onClose, err)
		return
	}
	// A SILENT target: the socket is established and nothing ever arrives on it.
	if err = N.ReportPacketConnHandshakeSuccess(conn, nil); err != nil {
		_ = clientSocket.Close()
		_ = target.Close()
		return
	}
	close(h.established)
	if h.release != nil {
		go func() {
			<-h.release
			_ = clientSocket.Close()
			_ = target.Close()
			_ = conn.Close()
			if onClose != nil {
				onClose(nil)
			}
		}()
	}
}

// flushingRecorder is a ResponseWriter for the HTTP/2 and HTTP/3 carriers.
//
// # Why status, body and flushed are lock-guarded
//
// The H2/H3 success tests drive serveConnectUDP on its own goroutine (the handler
// writes the 200 once the silent target is established) and poll for the status
// from the test goroutine. Without the lock that poll is a read/write data race on
// status, which the race detector reports as a second, unrelated root cause next to
// the production one in the same package. body and flushed are written on the same
// handler path, so they take the same lock instead of leaving the next poller a
// new race to find.
//
// header is deliberately NOT guarded: it is mutated only by the handler goroutine,
// and every test reads it after that goroutine has finished (synchronous call or a
// channel receive), so a lock around Header() would protect nothing it could
// actually cover - callers use the map outside the call.
type flushingRecorder struct {
	access  sync.Mutex
	header  http.Header
	status  int
	body    []byte
	flushed bool
}

func newFlushingRecorder() *flushingRecorder {
	return &flushingRecorder{header: make(http.Header)}
}

func (r *flushingRecorder) Header() http.Header { return r.header }

func (r *flushingRecorder) WriteHeader(statusCode int) {
	r.access.Lock()
	defer r.access.Unlock()
	if r.status == 0 {
		r.status = statusCode
	}
}

func (r *flushingRecorder) Write(p []byte) (int, error) {
	r.access.Lock()
	defer r.access.Unlock()
	if r.status == 0 {
		r.status = http.StatusOK
	}
	r.body = append(r.body, p...)
	return len(p), nil
}

func (r *flushingRecorder) Flush() {
	r.access.Lock()
	defer r.access.Unlock()
	r.flushed = true
}

// Status reports the recorded status code, or zero if none was written yet. It is
// safe to call while serveConnectUDP is still running.
func (r *flushingRecorder) Status() int {
	r.access.Lock()
	defer r.access.Unlock()
	return r.status
}

const connectUDPTestPath = connectUDPPathPrefix + "192.0.2.1/9/"

func connectUDPTestRequest(t *testing.T, protoMajor int) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "http://proxy.test"+connectUDPTestPath, nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", connectUDPProtocol)
	if protoMajor > 0 {
		request.ProtoMajor = protoMajor
		request.Proto = "HTTP/3"
	}
	return request
}

type connectUDPCarrierResult struct {
	status      int
	proxyStatus string
}

type connectUDPServeResult struct {
	result requestResult
	err    error
}

// startConnectUDPH1 starts the HTTP/1 handler over a real TCP-like pipe and
// returns the client side plus the completion channel.
func startConnectUDPH1(t *testing.T, handler Handler, ctx context.Context) (net.Conn, *http.Request, chan connectUDPServeResult) {
	t.Helper()
	client, server := net.Pipe()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	connection := &serverConn{
		server:  &Server{logger: logger.NOP()},
		ctx:     ctx,
		conn:    server,
		reader:  NewReader(server),
		handler: handler,
	}
	request := connectUDPTestRequest(t, 0)
	done := make(chan connectUDPServeResult, 1)
	go func() {
		result, err := connection.serveConnectUDP(ctx, request, M.ParseSocksaddr("127.0.0.1:1234"))
		done <- connectUDPServeResult{result: result, err: err}
	}()
	return client, request, done
}

func readConnectUDPH1Response(t *testing.T, client net.Conn, request *http.Request) connectUDPCarrierResult {
	t.Helper()
	require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))
	response, err := http.ReadResponse(bufio.NewReader(client), request)
	require.NoError(t, err)
	// Drain the body: the rejection response carries one, and net.Pipe writers
	// block until every byte they wrote has been consumed.
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	return connectUDPCarrierResult{status: response.StatusCode, proxyStatus: response.Header.Get("Proxy-Status")}
}

// serveConnectUDPH2 drives the HTTP/2 carrier synchronously: a setup failure
// returns after the error response.
func serveConnectUDPH2(t *testing.T, handler Handler) connectUDPCarrierResult {
	t.Helper()
	recorder := newFlushingRecorder()
	serverHandler := &httpHandler{server: &Server{logger: logger.NOP()}, handler: handler}
	serverHandler.serveConnectUDP(context.Background(), recorder, connectUDPTestRequest(t, 0), M.ParseSocksaddr("127.0.0.1:1234"))
	return connectUDPCarrierResult{status: recorder.status, proxyStatus: recorder.header.Get("Proxy-Status")}
}

func withConnectUDPH3Stream(t *testing.T) {
	t.Helper()
	previous := HTTP3StreamFunc
	HTTP3StreamFunc = func(context.Context, http.ResponseWriter) (DatagramStream, bool) {
		return &datagramFeedingStream{}, true
	}
	t.Cleanup(func() { HTTP3StreamFunc = previous })
}

func serveConnectUDPH3(t *testing.T, ctx context.Context, handler Handler) *flushingRecorder {
	t.Helper()
	withConnectUDPH3Stream(t)
	recorder := newFlushingRecorder()
	serverHandler := &httpHandler{server: &Server{logger: logger.NOP()}, handler: handler}
	serverHandler.serveConnectUDP(ctx, recorder, connectUDPTestRequest(t, 3), M.ParseSocksaddr("127.0.0.1:1234"))
	return recorder
}

// TestConnectUDPCarrierFailureMatrix proves all three carriers answer the same
// target-setup failure with the same status and Proxy-Status.
func TestConnectUDPCarrierFailureMatrix(t *testing.T) {
	cases := []struct {
		name            string
		err             error
		wantStatus      int
		wantProxyStatus string
	}{
		{"dns", &net.DNSError{Err: "no such host", Name: "example.invalid"}, http.StatusBadGateway, "sing-box; error=dns_error"},
		{"timeout", context.DeadlineExceeded, http.StatusGatewayTimeout, ""},
		{"generic", errors.New("dial udp: connection refused"), http.StatusBadGateway, ""},
	}
	for _, testCase := range cases {
		for _, carrier := range []string{"h1", "h2", "h3"} {
			t.Run(carrier+"/"+testCase.name, func(t *testing.T) {
				var result connectUDPCarrierResult
				switch carrier {
				case "h1":
					client, request, done := startConnectUDPH1(t, newConnectUDPSetupHandler(testCase.err), context.Background())
					result = readConnectUDPH1Response(t, client, request)
					serveResult := <-done
					require.Error(t, serveResult.err, "the setup cause is what the H1 server logs; the response itself is already asserted")
					require.Equal(t, requestClose, serveResult.result)
				case "h2":
					result = serveConnectUDPH2(t, newConnectUDPSetupHandler(testCase.err))
				case "h3":
					recorder := serveConnectUDPH3(t, context.Background(), newConnectUDPSetupHandler(testCase.err))
					result = connectUDPCarrierResult{status: recorder.status, proxyStatus: recorder.header.Get("Proxy-Status")}
				}
				require.Equal(t, testCase.wantStatus, result.status,
					"the same target failure must map to the same status on every carrier")
				require.Equal(t, testCase.wantProxyStatus, result.proxyStatus)
			})
		}
	}
}

// TestConnectUDPH1SuccessIsSwitchingProtocols: a real, silent UDP target is
// established before the 101.
func TestConnectUDPH1SuccessIsSwitchingProtocols(t *testing.T) {
	handler := newConnectUDPSetupHandler(nil)
	client, request, done := startConnectUDPH1(t, handler, context.Background())
	result := readConnectUDPH1Response(t, client, request)
	select {
	case <-handler.established:
	case <-time.After(5 * time.Second):
		t.Fatal("the target socket was never established")
	}
	require.Equal(t, http.StatusSwitchingProtocols, result.status)
	serveResult := <-done
	require.NoError(t, serveResult.err)
	require.Equal(t, requestHandedOff, serveResult.result)
}

// TestConnectUDPH2SuccessIsOK: the 200 is written only after the silent target
// is established.
func TestConnectUDPH2SuccessIsOK(t *testing.T) {
	release := make(chan struct{})
	handler := newConnectUDPSetupHandler(nil)
	handler.release = release
	recorder := newFlushingRecorder()
	serverHandler := &httpHandler{server: &Server{logger: logger.NOP()}, handler: handler}
	done := make(chan struct{})
	go func() {
		serverHandler.serveConnectUDP(context.Background(), recorder, connectUDPTestRequest(t, 0), M.ParseSocksaddr("127.0.0.1:1234"))
		close(done)
	}()
	select {
	case <-handler.established:
	case <-time.After(5 * time.Second):
		t.Fatal("the target socket was never established")
	}
	require.Eventually(t, func() bool { return recorder.Status() != 0 }, 5*time.Second, time.Millisecond)
	require.Equal(t, http.StatusOK, recorder.Status())
	close(release)
	<-done
}

// TestConnectUDPH3SuccessIsOK: same ordering on the HTTP/3 carrier.
func TestConnectUDPH3SuccessIsOK(t *testing.T) {
	release := make(chan struct{})
	handler := newConnectUDPSetupHandler(nil)
	handler.release = release
	withConnectUDPH3Stream(t)
	recorder := newFlushingRecorder()
	serverHandler := &httpHandler{server: &Server{logger: logger.NOP()}, handler: handler}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		serverHandler.serveConnectUDP(ctx, recorder, connectUDPTestRequest(t, 3), M.ParseSocksaddr("127.0.0.1:1234"))
		close(done)
	}()
	select {
	case <-handler.established:
	case <-time.After(5 * time.Second):
		t.Fatal("the target socket was never established")
	}
	require.Eventually(t, func() bool { return recorder.Status() != 0 }, 5*time.Second, time.Millisecond)
	require.Equal(t, http.StatusOK, recorder.Status())
	close(release)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the HTTP/3 handler did not finish")
	}
}

// TestConnectUDPCarrierWithholdsStatusUntilTargetReady proves no status is
// written while the target setup is still in flight, on every carrier.
func TestConnectUDPCarrierWithholdsStatusUntilTargetReady(t *testing.T) {
	for _, carrier := range []string{"h1", "h2", "h3"} {
		t.Run(carrier, func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			handler := newConnectUDPSetupHandler(errors.New("dial failed"))
			handler.beforeReport = func() {
				close(entered)
				<-release
			}
			switch carrier {
			case "h1":
				client, request, done := startConnectUDPH1(t, handler, context.Background())
				<-entered
				time.Sleep(100 * time.Millisecond)
				require.NoError(t, client.SetReadDeadline(time.Now().Add(100*time.Millisecond)))
				buffer := make([]byte, 1)
				_, readErr := client.Read(buffer)
				require.Error(t, readErr, "no byte may be written before the target setup is decided")
				require.NoError(t, client.SetReadDeadline(time.Time{}))
				close(release)
				result := readConnectUDPH1Response(t, client, request)
				require.Equal(t, http.StatusBadGateway, result.status)
				require.Equal(t, requestClose, (<-done).result)
			case "h2":
				recorder := newFlushingRecorder()
				serverHandler := &httpHandler{server: &Server{logger: logger.NOP()}, handler: handler}
				done := make(chan struct{})
				go func() {
					serverHandler.serveConnectUDP(context.Background(), recorder, connectUDPTestRequest(t, 0), M.ParseSocksaddr("127.0.0.1:1234"))
					close(done)
				}()
				<-entered
				time.Sleep(100 * time.Millisecond)
				require.Zero(t, recorder.status, "no status may be written before the target setup is decided")
				close(release)
				<-done
				require.Equal(t, http.StatusBadGateway, recorder.status)
			case "h3":
				withConnectUDPH3Stream(t)
				recorder := newFlushingRecorder()
				serverHandler := &httpHandler{server: &Server{logger: logger.NOP()}, handler: handler}
				done := make(chan struct{})
				go func() {
					serverHandler.serveConnectUDP(context.Background(), recorder, connectUDPTestRequest(t, 3), M.ParseSocksaddr("127.0.0.1:1234"))
					close(done)
				}()
				<-entered
				time.Sleep(100 * time.Millisecond)
				require.Zero(t, recorder.status, "no status may be written before the target setup is decided")
				close(release)
				<-done
				require.Equal(t, http.StatusBadGateway, recorder.status)
			}
		})
	}
}
