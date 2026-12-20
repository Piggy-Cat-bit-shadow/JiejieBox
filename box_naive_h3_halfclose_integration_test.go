//go:build with_quic

package box_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	box "github.com/sagernet/sing-box"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/stretchr/testify/require"
)

const (
	h3HalfCloseUser     = "native-half-close"
	h3HalfClosePassword = "native-half-close-password"
)

// startProductionNaiveH3Box uses the same public Box construction path as the
// daemon: JSON configuration -> include registration -> production route and
// protocol/naive inbound. The client below is a real pinned-quic-go HTTP/3
// CONNECT peer, not a fake router or an HTTP/2 fixture.
type producedNaiveH3Box struct {
	address     string
	certificate string
}

func startProductionNaiveH3Box(t *testing.T) producedNaiveH3Box {
	t.Helper()
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	port := listener.LocalAddr().(*net.UDPAddr).Port
	require.NoError(t, listener.Close())
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(time.Hour))
	require.NoError(t, err)
	config := fmt.Sprintf(`{
		%s,
		"inbounds": [{
			"type": "naive",
			"tag": "production-naive-h3",
			"listen": "127.0.0.1",
			"listen_port": %d,
			"network": "udp",
			"users": [{"username": %q, "password": %q}],
			"tls": {
				"enabled": true,
				"server_name": "localhost",
				"certificate": [%q],
				"key": [%q]
			}
		}],
		"outbounds": [{"type": "direct", "tag": "direct"}],
		"route": {"final": "direct"}
	}`, boxDebugLogOption("server"), port, h3HalfCloseUser, h3HalfClosePassword, string(certPEM), string(keyPEM))
	ctx := include.Context(context.Background())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	t.Cleanup(func() { _ = instance.Close() })
	return producedNaiveH3Box{
		address:     fmt.Sprintf("127.0.0.1:%d", port),
		certificate: string(certPEM),
	}
}

func boxDebugLogOption(name string) string {
	directory := os.Getenv("NAIVE_H3_DEBUG_LOG_DIR")
	if directory == "" {
		return `"log": {"disabled": true}`
	}
	return fmt.Sprintf(`"log": {"level": "debug", "output": %q}`,
		filepath.Join(directory, name+"-box.log"))
}

func dialProductionNaiveH3(t *testing.T, serverAddress string) (*quic.Conn, *http3.ClientConn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, serverAddress, &tls.Config{
		ServerName:         "localhost",
		InsecureSkipVerify: true,
		NextProtos:         []string{http3.NextProtoH3},
	}, &quic.Config{HandshakeIdleTimeout: 5 * time.Second, MaxIdleTimeout: 30 * time.Second})
	require.NoError(t, err)
	clientConn := (&http3.Transport{}).NewClientConn(conn)
	t.Cleanup(func() {
		_ = clientConn.CloseWithError(quic.ApplicationErrorCode(http3.ErrCodeNoError), "")
		_ = conn.CloseWithError(quic.ApplicationErrorCode(http3.ErrCodeNoError), "")
	})
	return conn, clientConn
}

func openProductionNaiveConnect(t *testing.T, clientConn *http3.ClientConn, target string) (*http3.RequestStream, *http.Response) {
	t.Helper()
	stream, err := clientConn.OpenRequestStream(t.Context())
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodConnect, (&url.URL{Scheme: "https", Host: target}).String(), nil)
	require.NoError(t, err)
	request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(h3HalfCloseUser+":"+h3HalfClosePassword)))
	require.NoError(t, stream.SendRequestHeader(request))
	response, err := stream.ReadResponse()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	return stream, response
}

type halfCloseTarget struct {
	address string
	after   chan []byte
	closed  chan error
	active  atomic.Int32
}

// startHalfCloseTarget is a real TCP target. It sends a response and FIN on
// only the target->proxy direction, then records what still arrives on the
// opposite direction before the client finishes its request body.
func startHalfCloseTarget(t *testing.T) *halfCloseTarget {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	target := &halfCloseTarget{
		address: listener.Addr().String(),
		after:   make(chan []byte, 4),
		closed:  make(chan error, 4),
	}
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			target.active.Add(1)
			go func() {
				defer target.active.Add(-1)
				tcp := conn.(*net.TCPConn)
				defer tcp.Close()
				before := make([]byte, len("before-eof"))
				if _, readErr := io.ReadFull(tcp, before); readErr != nil {
					target.closed <- readErr
					return
				}
				if !bytes.Equal(before, []byte("before-eof")) {
					target.closed <- fmt.Errorf("unexpected before payload %q", before)
					return
				}
				if _, writeErr := tcp.Write([]byte("response-before-fin")); writeErr != nil {
					target.closed <- writeErr
					return
				}
				if closeErr := tcp.CloseWrite(); closeErr != nil {
					target.closed <- closeErr
					return
				}
				after := make([]byte, 0, 64)
				readBuffer := make([]byte, 32)
				_ = tcp.SetReadDeadline(time.Now().Add(12 * time.Second))
				for {
					n, readErr := tcp.Read(readBuffer)
					after = append(after, readBuffer[:n]...)
					if readErr != nil {
						target.closed <- readErr
						target.after <- append([]byte(nil), after...)
						return
					}
				}
			}()
		}
	}()
	return target
}

func startEchoTarget(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	var active atomic.Int32
	var wg sync.WaitGroup
	t.Cleanup(wg.Wait)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			active.Add(1)
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer active.Add(-1)
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return listener.Addr().String()
}

func TestProductionH3HalfCloseAndHealthySibling(t *testing.T) {
	server := startProductionNaiveH3Box(t)
	target := startHalfCloseTarget(t)
	echoAddress := startEchoTarget(t)
	_, clientConn := dialProductionNaiveH3(t, server.address)

	slow, _ := openProductionNaiveConnect(t, clientConn, target.address)
	_, err := slow.Write([]byte("before-eof"))
	require.NoError(t, err)
	response := make([]byte, len("response-before-fin"))
	_, err = io.ReadFull(slow, response)
	require.Equal(t, "response-before-fin", string(response))
	one := make([]byte, 1)
	n, err := slow.Read(one)
	require.ErrorIs(t, err, io.EOF, "target CloseWrite must become response-direction FIN")
	require.Zero(t, n)

	// While the first upload direction is still open after EOF, a second
	// CONNECT on the same QUIC connection must still carry a complete echo.
	healthy, _ := openProductionNaiveConnect(t, clientConn, echoAddress)
	healthyPayload := []byte("healthy-on-same-quic-connection")
	_, err = healthy.Write(healthyPayload)
	require.NoError(t, err)
	require.NoError(t, healthy.Close())
	healthyResponse, err := io.ReadAll(healthy)
	require.NoError(t, err)
	require.Equal(t, healthyPayload, healthyResponse)

	// The client has observed EOF on the response half and now sends on the
	// same stream. These bytes must reach the real TCP target after its FIN.
	_, err = slow.Write([]byte("after-eof"))
	require.NoError(t, err)
	require.NoError(t, slow.Close())
	select {
	case after := <-target.after:
		require.Equal(t, "after-eof", string(after))
	case <-time.After(10 * time.Second):
		t.Fatal("target did not receive after-eof on the upload half")
	}
	select {
	case closeErr := <-target.closed:
		require.ErrorIs(t, closeErr, io.EOF, "target must see upload FIN after the client closes its send direction")
	case <-time.After(10 * time.Second):
		t.Fatal("target did not observe request-direction FIN")
	}
	require.Eventually(t, func() bool { return target.active.Load() == 0 }, 5*time.Second, 10*time.Millisecond)
}

type targetClosure struct {
	address  string
	accepted chan struct{}
	result   chan error
	active   atomic.Int32
	written  atomic.Int64
}

func startTargetUntilClosed(t *testing.T, writeContinuously bool) *targetClosure {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	target := &targetClosure{
		address:  listener.Addr().String(),
		accepted: make(chan struct{}, 4),
		result:   make(chan error, 4),
	}
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			target.active.Add(1)
			go func() {
				defer target.active.Add(-1)
				defer conn.Close()
				target.accepted <- struct{}{}
				if writeContinuously {
					_ = conn.SetWriteDeadline(time.Now().Add(12 * time.Second))
					payload := bytes.Repeat([]byte{'S'}, 32*1024)
					for {
						n, writeErr := conn.Write(payload)
						target.written.Add(int64(n))
						if writeErr != nil {
							target.result <- writeErr
							return
						}
					}
				}
				buffer := make([]byte, 4096)
				for {
					_, readErr := conn.Read(buffer)
					if readErr != nil {
						target.result <- readErr
						return
					}
				}
			}()
		}
	}()
	return target
}

func assertEchoOnSameCarrier(t *testing.T, clientConn *http3.ClientConn, echoAddress, payload string) {
	t.Helper()
	stream, _ := openProductionNaiveConnect(t, clientConn, echoAddress)
	_, err := stream.Write([]byte(payload))
	require.NoError(t, err)
	require.NoError(t, stream.Close())
	echoed, err := io.ReadAll(stream)
	require.NoError(t, err)
	require.Equal(t, payload, string(echoed))
}

func TestProductionH3ResetStreamsAndReturnsResources(t *testing.T) {
	server := startProductionNaiveH3Box(t)
	target := startTargetUntilClosed(t, false)
	echoAddress := startEchoTarget(t)
	_, clientConn := dialProductionNaiveH3(t, server.address)

	stream, _ := openProductionNaiveConnect(t, clientConn, target.address)
	<-target.accepted
	_, err := stream.Write([]byte("before-reset"))
	require.NoError(t, err)
	// RESET_STREAM on the request direction: the proxy has no target-side FIN
	// to rely on here, so this is an abrupt peer cancellation.
	stream.CancelWrite(quic.StreamErrorCode(0x4242))
	select {
	case <-target.result:
	case <-time.After(8 * time.Second):
		t.Fatal("RESET_STREAM on the request direction did not close the target")
	}
	require.Eventually(t, func() bool { return target.active.Load() == 0 }, 5*time.Second, 10*time.Millisecond)
	stream.CancelRead(quic.StreamErrorCode(0x4242))

	// A stream-scoped reset must not kill the QUIC connection or another
	// stream on it.
	assertEchoOnSameCarrier(t, clientConn, echoAddress, "healthy-after-reset")
}

func TestProductionH3StopSendingCancelsProxyAndTarget(t *testing.T) {
	server := startProductionNaiveH3Box(t)
	target := startTargetUntilClosed(t, true)
	echoAddress := startEchoTarget(t)
	_, clientConn := dialProductionNaiveH3(t, server.address)

	stream, _ := openProductionNaiveConnect(t, clientConn, target.address)
	<-target.accepted
	require.Eventually(t, func() bool { return target.written.Load() > 0 }, 5*time.Second, 10*time.Millisecond,
		"target should start producing response bytes")
	// STOP_SENDING on the response direction: the server can no longer write
	// its download half. It must release both the upload read side and the TCP
	// target, rather than leaving either parked.
	stream.CancelRead(quic.StreamErrorCode(0x5151))
	select {
	case <-target.result:
	case <-time.After(8 * time.Second):
		t.Fatal("STOP_SENDING on the response direction did not release the target")
	}
	require.Eventually(t, func() bool { return target.active.Load() == 0 }, 5*time.Second, 10*time.Millisecond)
	stream.CancelWrite(quic.StreamErrorCode(0x5151))

	// The connection survives a stream-level STOP_SENDING and can carry the
	// next complete CONNECT.
	assertEchoOnSameCarrier(t, clientConn, echoAddress, "healthy-after-stop-sending")
}

func TestProductionH3ConnectionCancelReleasesHalfClosedStream(t *testing.T) {
	server := startProductionNaiveH3Box(t)
	target := startHalfCloseTarget(t)
	conn, clientConn := dialProductionNaiveH3(t, server.address)

	stream, _ := openProductionNaiveConnect(t, clientConn, target.address)
	_, err := stream.Write([]byte("before-eof"))
	require.NoError(t, err)
	response := make([]byte, len("response-before-fin"))
	_, err = io.ReadFull(stream, response)
	require.NoError(t, err)
	one := make([]byte, 1)
	_, err = stream.Read(one)
	require.ErrorIs(t, err, io.EOF)

	// Terminal carrier cancellation while the second half is intentionally
	// still open after EOF. Both the target socket and proxy-side stream
	// readers must be released.
	require.NoError(t, conn.CloseWithError(quic.ApplicationErrorCode(0x7181), "client cancellation probe"))
	select {
	case <-target.closed:
	case <-time.After(8 * time.Second):
		t.Fatal("connection cancellation did not release the half-closed target")
	}
	require.Eventually(t, func() bool { return target.active.Load() == 0 }, 5*time.Second, 10*time.Millisecond)
}

// startProductionNaiveH3ClientBox is the second production endpoint: a real
// Box SOCKS inbound routed to the production Naive outbound with quic=true.
// The outbound uses the controlled Windows Cronet DLL through with_purego.
func startProductionNaiveH3ClientBox(t *testing.T, server producedNaiveH3Box) string {
	t.Helper()
	_, portText, err := net.SplitHostPort(server.address)
	require.NoError(t, err)
	serverPort, err := strconv.Atoi(portText)
	require.NoError(t, err)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	socksPort := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	config := fmt.Sprintf(`{
		%s,
		"inbounds": [{
			"type": "socks",
			"tag": "local-socks",
			"listen": "127.0.0.1",
			"listen_port": %d
		}],
		"outbounds": [{
			"type": "naive",
			"tag": "production-naive-out",
			"server": "127.0.0.1",
			"server_port": %d,
			"username": %q,
			"password": %q,
			"quic": true,
			"quic_fallback_to_h2": true,
			"tls": {
				"enabled": true,
				"server_name": "localhost",
				"certificate": [%q]
			}
		}],
		"route": {"final": "production-naive-out"}
	}`, boxDebugLogOption("client"), socksPort, serverPort, h3HalfCloseUser, h3HalfClosePassword, server.certificate)
	ctx := include.Context(context.Background())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	t.Cleanup(func() { _ = instance.Close() })
	return fmt.Sprintf("127.0.0.1:%d", socksPort)
}

func socksConnectToTarget(t *testing.T, socksAddress, targetAddress string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", socksAddress, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(35*time.Second)))
	_, err = conn.Write([]byte{0x05, 0x01, 0x00})
	require.NoError(t, err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(conn, greeting)
	require.NoError(t, err)
	require.Equal(t, []byte{0x05, 0x00}, greeting)
	host, portText, err := net.SplitHostPort(targetAddress)
	require.NoError(t, err)
	ip := net.ParseIP(host).To4()
	require.NotNil(t, ip, "target must be a numeric IPv4 address in this loopback fixture")
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	request := []byte{0x05, 0x01, 0x00, 0x01, ip[0], ip[1], ip[2], ip[3], byte(port >> 8), byte(port)}
	_, err = conn.Write(request)
	require.NoError(t, err)
	header := make([]byte, 4)
	_, err = io.ReadFull(conn, header)
	require.NoError(t, err)
	require.Equal(t, byte(0x05), header[0])
	require.Equal(t, byte(0x00), header[1], "production Naive outbound did not establish its CONNECT")
	var addressLength int
	switch header[3] {
	case 0x01:
		addressLength = 4
	case 0x04:
		addressLength = 16
	case 0x03:
		length := make([]byte, 1)
		_, err = io.ReadFull(conn, length)
		require.NoError(t, err)
		addressLength = int(length[0])
	default:
		t.Fatalf("unexpected SOCKS address type %d", header[3])
	}
	rest := make([]byte, addressLength+2)
	_, err = io.ReadFull(conn, rest)
	require.NoError(t, err)
	return conn
}

func TestProductionNaiveH3BothEndsHalfClose(t *testing.T) {
	if os.Getenv("CRONET_NAIVE_DUAL_END") != "1" {
		t.Skip("set CRONET_NAIVE_DUAL_END=1 to run the production-Cronet-outbound dual-end probe; see REPORT.md for the local QUIC-handshake blocker")
	}
	server := startProductionNaiveH3Box(t)
	socksAddress := startProductionNaiveH3ClientBox(t, server)
	target := startHalfCloseTarget(t)
	conn := socksConnectToTarget(t, socksAddress, target.address)

	_, err := conn.Write([]byte("before-eof"))
	require.NoError(t, err)
	response := make([]byte, len("response-before-fin"))
	_, err = io.ReadFull(conn, response)
	require.NoError(t, err)
	require.Equal(t, "response-before-fin", string(response))
	one := make([]byte, 1)
	n, err := conn.Read(one)
	require.ErrorIs(t, err, io.EOF, "production Naive outbound must surface target FIN after the H3 inbound fix")
	require.Zero(t, n)

	_, err = conn.Write([]byte("after-eof"))
	require.NoError(t, err, "production outbound must still write after its Read observed EOF")
	select {
	case after := <-target.after:
		require.Equal(t, "after-eof", string(after))
	case <-time.After(10 * time.Second):
		t.Fatal("real target did not receive after-eof through both production Naive endpoints")
	}
	_ = conn.Close()
	require.Eventually(t, func() bool { return target.active.Load() == 0 }, 8*time.Second, 10*time.Millisecond)
}

// paddedClientStream applies the Naive request/response framing used by real
// clients on the first eight frames in each direction. Production clients
// always send a Padding header, so the half-close test must cover this path too.
type paddedClientStream struct {
	stream           *http3.RequestStream
	readFrames       int
	writeFrames      int
	readRemaining    int
	paddingRemaining int
}

func (c *paddedClientStream) Read(p []byte) (int, error) {
	for {
		if c.readRemaining > 0 {
			if len(p) > c.readRemaining {
				p = p[:c.readRemaining]
			}
			n, err := c.stream.Read(p)
			c.readRemaining -= n
			return n, err
		}
		if c.paddingRemaining > 0 {
			if _, err := io.CopyN(io.Discard, c.stream, int64(c.paddingRemaining)); err != nil {
				return 0, err
			}
			c.paddingRemaining = 0
		}
		if c.readFrames >= 8 {
			return c.stream.Read(p)
		}
		header := make([]byte, 3)
		if _, err := io.ReadFull(c.stream, header); err != nil {
			return 0, err
		}
		c.readRemaining = int(binary.BigEndian.Uint16(header[:2]))
		c.paddingRemaining = int(header[2])
		c.readFrames++
		if c.readRemaining == 0 {
			continue
		}
		if len(p) > c.readRemaining {
			p = p[:c.readRemaining]
		}
		n, err := c.stream.Read(p)
		c.readRemaining -= n
		return n, err
	}
}

func (c *paddedClientStream) Write(p []byte) (int, error) {
	if c.writeFrames >= 8 {
		return c.stream.Write(p)
	}
	const paddingSize = 3
	frame := make([]byte, 3+len(p)+paddingSize)
	binary.BigEndian.PutUint16(frame[:2], uint16(len(p)))
	frame[2] = paddingSize
	copy(frame[3:], p)
	if _, err := c.stream.Write(frame); err != nil {
		return 0, err
	}
	c.writeFrames++
	return len(p), nil
}

func (c *paddedClientStream) Close() error { return c.stream.Close() }

func openProductionNaivePaddedConnect(t *testing.T, clientConn *http3.ClientConn, target string) *paddedClientStream {
	t.Helper()
	stream, err := clientConn.OpenRequestStream(t.Context())
	require.NoError(t, err)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodConnect, (&url.URL{Scheme: "https", Host: target}).String(), nil)
	require.NoError(t, err)
	request.Header.Set("Padding", strings.Repeat("p", 32))
	request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(h3HalfCloseUser+":"+h3HalfClosePassword)))
	require.NoError(t, stream.SendRequestHeader(request))
	response, err := stream.ReadResponse()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, response.StatusCode)
	return &paddedClientStream{stream: stream}
}

func TestProductionH3PaddedHalfClose(t *testing.T) {
	server := startProductionNaiveH3Box(t)
	target := startHalfCloseTarget(t)
	_, clientConn := dialProductionNaiveH3(t, server.address)
	stream := openProductionNaivePaddedConnect(t, clientConn, target.address)
	_, err := stream.Write([]byte("before-eof"))
	require.NoError(t, err)
	response := make([]byte, len("response-before-fin"))
	_, err = io.ReadFull(stream, response)
	require.NoError(t, err)
	require.Equal(t, "response-before-fin", string(response))
	one := make([]byte, 1)
	n, err := stream.Read(one)
	require.ErrorIs(t, err, io.EOF)
	require.Zero(t, n)
	_, err = stream.Write([]byte("after-eof"))
	require.NoError(t, err)
	require.NoError(t, stream.Close())
	select {
	case after := <-target.after:
		require.Equal(t, "after-eof", string(after))
	case <-time.After(10 * time.Second):
		t.Fatal("padded target did not receive after-eof after response FIN")
	}
	select {
	case closeErr := <-target.closed:
		require.ErrorIs(t, closeErr, io.EOF)
	case <-time.After(10 * time.Second):
		t.Fatal("padded target did not observe request-direction FIN")
	}
	require.Eventually(t, func() bool { return target.active.Load() == 0 }, 5*time.Second, 10*time.Millisecond)
}
