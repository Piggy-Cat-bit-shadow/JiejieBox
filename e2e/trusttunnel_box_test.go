//go:build with_quic && with_trusttunnel

package e2e

// Real Box configuration chain for TrustTunnel (P3-T02 / T01 / T04).
//
// This file deliberately starts from the production JSON, decodes it through the production
// registry (include.Context), builds real *box.Box instances, starts real TrustTunnel inbounds and
// outbounds, and drives business through the Box's mixed inbound. The only test-owned pieces are
// the loopback echo targets and a TCP/UDP relay that can silently drop UDP datagrams (the real
// failure mode the H3 -> H2 fallback exists for) or delay them for controlled-interruption tests.
//
// T04 interop scope: production client Box <-> production TrustTunnel server Box on loopback over
// real TLS, real HTTP/2/TCP and real HTTP/3/QUIC. It is not an independent third-party TrustTunnel
// implementation. The reusable test-owned middlebox (trustTunnelBoxRelay) provides the controlled
// interruption (UDP black hole) and per-datagram delay; physical interfaces/device switching remain
// outside this loopback test.

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

const (
	trustTunnelBoxUser     = "tt-box-user"
	trustTunnelBoxPassword = "tt-box-password"
	trustTunnelBoxServer   = "e2e.chain.test"
)

// trustTunnelBoxLogs records the Box's platform log stream. Client configs use debug level, so
// the TrustTunnel client's carrier decisions are visible without reaching into unexported state.
type trustTunnelBoxLogs struct {
	access sync.Mutex
	lines  []string
}

func (r *trustTunnelBoxLogs) WriteMessage(_ log.Level, message string) {
	r.access.Lock()
	defer r.access.Unlock()
	r.lines = append(r.lines, message)
}

func (r *trustTunnelBoxLogs) joined() string {
	r.access.Lock()
	defer r.access.Unlock()
	return strings.Join(r.lines, "\n")
}

func (r *trustTunnelBoxLogs) countSessionOpened(carrier string) int {
	return len(r.sessionOpenedGenerations(carrier))
}

// sessionOpenedGenerations returns the generation recorded in every "carrier session ... opened"
// publish line. It is the Box-visible proof that the real NetworkManager notification advanced the
// outbound's generation and that the new carrier belongs to the new generation.
func (r *trustTunnelBoxLogs) sessionOpenedGenerations(carrier string) []int {
	r.access.Lock()
	defer r.access.Unlock()
	marker := "trusttunnel: " + carrier + " session to "
	var generations []int
	for _, line := range r.lines {
		if strings.Contains(line, marker) && strings.Contains(line, " opened (id ") {
			index := strings.Index(line, "generation ")
			if index < 0 {
				continue
			}
			rest := line[index+len("generation "):]
			end := 0
			for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
				end++
			}
			generation, err := strconv.Atoi(rest[:end])
			if err == nil {
				generations = append(generations, generation)
			}
		}
	}
	return generations
}

// freeDualLoopbackPort reserves a port free for both TCP and UDP on loopback. TrustTunnel's
// inbound serves both transports on one listen_port.
func freeDualLoopbackPort(t *testing.T) uint16 {
	t.Helper()
	for attempt := 0; attempt < 512; attempt++ {
		tcp, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			continue
		}
		port := uint16(tcp.Addr().(*net.TCPAddr).Port)
		udp, udpErr := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", port))
		_ = tcp.Close()
		if udpErr != nil {
			continue
		}
		_ = udp.Close()
		return port
	}
	t.Fatal("no loopback port was free for both TCP and UDP")
	return 0
}

func trustTunnelBoxCertificate(t *testing.T) (certificatePath, keyPath string) {
	t.Helper()
	certificate, _ := generateCertificate(t)
	directory := t.TempDir()
	certificatePath = filepath.Join(directory, "cert.pem")
	keyPath = filepath.Join(directory, "key.pem")
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Certificate[0]})
	keyDER, err := x509.MarshalPKCS8PrivateKey(certificate.PrivateKey)
	require.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	require.NoError(t, os.WriteFile(certificatePath, certificatePEM, 0o600))
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))
	return certificatePath, keyPath
}

// trustTunnelBoxRelay is the production-path middlebox used by the real Box chain: TCP always
// reaches the TrustTunnel server, UDP either reaches it, is silently dropped (the H3 black hole),
// or is delayed by a configured amount. It is reusable for controlled delay/interruption tests.
type trustTunnelBoxRelay struct {
	address    string
	serverTCP  string
	serverUDP  string
	tcp        net.Listener
	udp        net.PacketConn
	blackhole  atomic.Bool
	delay      atomic.Int64
	dropped    atomic.Int64
	forwarded  atomic.Int64
	returned   atomic.Int64
	clientAddr atomic.Pointer[net.UDPAddr]
	closeOnce  sync.Once
}

func startTrustTunnelBoxRelay(t *testing.T, serverTCP, serverUDP string) *trustTunnelBoxRelay {
	t.Helper()
	var (
		tcpListener net.Listener
		udpSocket   net.PacketConn
		err         error
	)
	seed := uint64(time.Now().UnixNano())
	for attempt := 0; attempt < 512; attempt++ {
		port := 20000 + int((seed+uint64(attempt)*2654435761)%30000)
		address := fmt.Sprintf("127.0.0.1:%d", port)
		tcpListener, err = net.Listen("tcp", address)
		if err != nil {
			tcpListener = nil
			continue
		}
		udpSocket, err = net.ListenPacket("udp", address)
		if err == nil {
			break
		}
		_ = tcpListener.Close()
		tcpListener = nil
	}
	require.NotNil(t, tcpListener)
	require.NotNil(t, udpSocket)
	relay := &trustTunnelBoxRelay{
		address:   tcpListener.Addr().String(),
		serverTCP: serverTCP,
		serverUDP: serverUDP,
		tcp:       tcpListener,
		udp:       udpSocket,
	}
	go relay.serveTCP()
	go relay.serveUDP()
	t.Cleanup(relay.close)
	return relay
}

func (r *trustTunnelBoxRelay) close() {
	r.closeOnce.Do(func() {
		_ = r.tcp.Close()
		_ = r.udp.Close()
	})
}

func (r *trustTunnelBoxRelay) setBlackhole(drop bool) { r.blackhole.Store(drop) }
func (r *trustTunnelBoxRelay) setDelay(delay time.Duration) {
	r.delay.Store(int64(delay))
}

func (r *trustTunnelBoxRelay) serveTCP() {
	for {
		clientConn, err := r.tcp.Accept()
		if err != nil {
			return
		}
		go func() {
			defer clientConn.Close()
			serverConn, dialErr := net.DialTimeout("tcp", r.serverTCP, 5*time.Second)
			if dialErr != nil {
				return
			}
			defer serverConn.Close()
			done := make(chan struct{}, 2)
			go func() {
				_, _ = io.Copy(serverConn, clientConn)
				done <- struct{}{}
			}()
			go func() {
				_, _ = io.Copy(clientConn, serverConn)
				done <- struct{}{}
			}()
			<-done
		}()
	}
}

func (r *trustTunnelBoxRelay) serveUDP() {
	serverAddr, err := net.ResolveUDPAddr("udp", r.serverUDP)
	if err != nil {
		return
	}
	outbound, err := net.DialUDP("udp", nil, serverAddr)
	if err != nil {
		return
	}
	defer outbound.Close()
	go func() {
		reply := make([]byte, 65535)
		for {
			n, readErr := outbound.Read(reply)
			if readErr != nil {
				return
			}
			client := r.clientAddr.Load()
			if client == nil {
				continue
			}
			if _, writeErr := r.udp.WriteTo(reply[:n], client); writeErr == nil {
				r.returned.Add(1)
			}
		}
	}()
	buffer := make([]byte, 65535)
	for {
		n, from, readErr := r.udp.ReadFrom(buffer)
		if readErr != nil {
			return
		}
		if udpAddr, ok := from.(*net.UDPAddr); ok {
			r.clientAddr.Store(udpAddr)
		}
		if r.blackhole.Load() {
			r.dropped.Add(1)
			continue
		}
		if delay := time.Duration(r.delay.Load()); delay > 0 {
			time.Sleep(delay)
		}
		if _, writeErr := outbound.Write(buffer[:n]); writeErr == nil {
			r.forwarded.Add(1)
		}
	}
}

func trustTunnelBoxServerConfig(port uint16, certificatePath, keyPath string) string {
	return fmt.Sprintf(`{
  "log": {"level": "warning"},
  "inbounds": [{
    "type": "trusttunnel",
    "tag": "tt-in",
    "listen": "127.0.0.1",
    "listen_port": %d,
    "network": ["tcp", "udp"],
    "users": [{"username": %q, "password": %q}],
    "tls": {
      "enabled": true,
      "certificate_path": %q,
      "key_path": %q,
      "alpn": ["h3", "h2"]
    }
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"}
}`, port, trustTunnelBoxUser, trustTunnelBoxPassword,
		filepath.ToSlash(certificatePath), filepath.ToSlash(keyPath))
}

func trustTunnelBoxClientConfig(mixedPort, proxyPort uint16, certificatePath, username, password string) string {
	return fmt.Sprintf(`{
  "log": {"level": "debug"},
  "inbounds": [{
    "type": "mixed",
    "tag": "mixed-in",
    "listen": "127.0.0.1",
    "listen_port": %d
  }],
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {
      "type": "trusttunnel",
      "tag": "proxy",
      "server": "127.0.0.1",
      "server_port": %d,
      "username": %q,
      "password": %q,
      "quic": true,
      "quic_fallback_to_h2": true,
      "health_check": true,
      "idle_timeout": "0s",
      "tls": {
        "enabled": true,
        "server_name": %q,
        "certificate_path": %q,
        "alpn": ["h3", "h2"]
      }
    }
  ],
  "route": {"final": "proxy"}
}`, mixedPort, proxyPort, username, password, trustTunnelBoxServer,
		filepath.ToSlash(certificatePath))
}

func requireTrustTunnelClientField(t *testing.T, outbound any, fieldName string) reflect.Value {
	t.Helper()
	value := reflect.ValueOf(outbound)
	for value.Kind() == reflect.Interface || value.Kind() == reflect.Pointer {
		if value.IsNil() {
			t.Fatalf("outbound is nil while looking for %s", fieldName)
		}
		value = value.Elem()
	}
	clientField := value.FieldByName("client")
	require.True(t, clientField.IsValid(), "outbound %T has no client field", outbound)
	for clientField.Kind() == reflect.Interface || clientField.Kind() == reflect.Pointer {
		clientField = clientField.Elem()
	}
	field := clientField.FieldByName(fieldName)
	require.True(t, field.IsValid(), "client %s has no field %s", clientField.Type(), fieldName)
	return field
}

// startTCPResetPeer accepts a connection, waits for the first payload byte (so the CONNECT has
// already been answered 200 and data flowed), then resets the accepted connection. A flow to this
// peer gets a successful CONNECT and then a stream-level failure; the carrier is not involved and
// other flows on it must keep working.
func startTCPResetPeer(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				buffer := make([]byte, 64)
				_, _ = conn.Read(buffer)
				if tcpConn, ok := conn.(*net.TCPConn); ok {
					_ = tcpConn.SetLinger(0)
				}
				_ = conn.Close()
			}()
		}
	}()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

func TestTrustTunnelBoxRealConfigFallbackH2RecoveryAndStreamIsolation(t *testing.T) {
	certificatePath, keyPath := trustTunnelBoxCertificate(t)
	tcpEcho := startEchoServer(t, "tcp", "127.0.0.1:0")
	udpEcho := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	tcpEchoPort := uint16(tcpEcho.listener.Addr().(*net.TCPAddr).Port)
	udpEchoPort := uint16(udpEcho.conn.LocalAddr().(*net.UDPAddr).Port)

	serverPort := freeDualLoopbackPort(t)
	serverChain := startChain(t, trustTunnelBoxServerConfig(serverPort, certificatePath, keyPath))
	_ = serverChain

	relay := startTrustTunnelBoxRelay(t,
		fmt.Sprintf("127.0.0.1:%d", serverPort),
		fmt.Sprintf("127.0.0.1:%d", serverPort))
	relay.setBlackhole(true) // a real UDP black hole: every QUIC datagram is silently dropped

	mixedPort := freePort(t)
	logs := &trustTunnelBoxLogs{}
	_, relayPortText, splitErr := net.SplitHostPort(relay.address)
	require.NoError(t, splitErr)
	relayPort, parseErr := strconv.Atoi(relayPortText)
	require.NoError(t, parseErr)
	clientChain := startChainWithWriter(t,
		trustTunnelBoxClientConfig(mixedPort, uint16(relayPort), certificatePath,
			trustTunnelBoxUser, trustTunnelBoxPassword), logs)
	proxyAddress := fmt.Sprintf("127.0.0.1:%d", mixedPort)

	outboundObject, found := clientChain.instance.Outbound().Outbound("proxy")
	require.True(t, found, "the production JSON did not register the trusttunnel outbound")
	require.True(t, requireTrustTunnelClientField(t, outboundObject, "healthCheck").Bool(),
		"health_check: true in the production JSON did not reach the transport client")
	require.True(t, requireTrustTunnelClientField(t, outboundObject, "quicFallback").Bool(),
		"quic_fallback_to_h2: true in the production JSON did not reach the transport client")
	require.Equal(t, "h3", requireTrustTunnelClientField(t, outboundObject, "protocol").String(),
		"quic: true in the production JSON did not select HTTP/3")
	require.Zero(t, requireTrustTunnelClientField(t, outboundObject, "idleTimeout").Int(),
		"idle_timeout: 0s in the production JSON did not reach the transport client")

	// 1. With UDP blackholed, the first flow must pay the bounded H3 attempt, fall back to a real
	// HTTP/2 session through the production Box outbound, and carry real TCP bytes.
	started := time.Now()
	firstTCP := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", tcpEchoPort)
	t.Cleanup(func() { _ = firstTCP.Close() })
	require.GreaterOrEqual(t, time.Since(started), 2*time.Second,
		"the first flow did not wait out the bounded real H3 attempt before HTTP/2")
	requireEcho(t, firstTCP, "first-tcp-over-fallback-h2")
	require.Greater(t, tcpEcho.accepts.Load(), int64(0), "TCP bytes did not cross the Box chain")
	require.Greater(t, relay.dropped.Load(), int64(0), "the relay did not actually swallow QUIC datagrams")
	require.Eventually(t, func() bool {
		return logs.countSessionOpened("h2") >= 1 && strings.Contains(logs.joined(), "h3 attempt")
	}, 5*time.Second, 10*time.Millisecond, "the Box debug log did not show the H3 failure and H2 fallback: %s", logs.joined())
	require.Zero(t, logs.countSessionOpened("h3"), "H3 was published while UDP was blackholed: %s", logs.joined())
	fallbackGenerations := logs.sessionOpenedGenerations("h2")
	require.Len(t, fallbackGenerations, 1)
	fallbackGeneration := fallbackGenerations[0]

	// UDP business through the same healthy fallback session.
	firstUDP := dialSocks5UDP(t, proxyAddress, "127.0.0.1", udpEchoPort)
	t.Cleanup(func() { _ = firstUDP.Close() })
	requireEchoUDP(t, firstUDP, "first-udp-over-fallback-h2")
	require.Greater(t, udpEcho.packets.Load(), int64(0), "UDP datagrams did not cross the Box chain")

	// 2. Restore UDP, then deliver the real network notification through the Box's
	// NetworkManager: outbound InterfaceUpdated -> generation gate -> Reset clears the H3 cooldown
	// and advances the generation. The next demand must open a real H3 session (generation 1) and
	// carry both TCP and UDP bytes over it.
	relay.setBlackhole(false)
	clientChain.instance.Network().ResetNetwork(context.Background())

	h3TCP := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", tcpEchoPort)
	t.Cleanup(func() { _ = h3TCP.Close() })
	requireEcho(t, h3TCP, "tcp-over-recovered-h3")
	require.Eventually(t, func() bool {
		return logs.countSessionOpened("h3") == 1
	}, 5*time.Second, 10*time.Millisecond,
		"the demand after the network notification did not open a real H3 session: %s", logs.joined())
	require.EqualValues(t, 1, logs.countSessionOpened("h2"),
		"network recovery re-dialled HTTP/2 instead of using H3")
	h3Generations := logs.sessionOpenedGenerations("h3")
	require.Len(t, h3Generations, 1)
	require.Greater(t, h3Generations[0], fallbackGeneration,
		"the real NetworkManager notification did not advance the TrustTunnel session generation: %s", logs.joined())

	h3UDP := dialSocks5UDP(t, proxyAddress, "127.0.0.1", udpEchoPort)
	t.Cleanup(func() { _ = h3UDP.Close() })
	requireEchoUDP(t, h3UDP, "udp-over-recovered-h3")

	// T04 controlled delay: the reusable relay delays every forwarded UDP datagram on the H3 path.
	// A real round trip over the already established H3 session must reflect that delay, and clear
	// latency must return once the delay is removed. This is controlled interruption, not a
	// physical-network claim.
	relay.setDelay(120 * time.Millisecond)
	delayedStarted := time.Now()
	requireEcho(t, h3TCP, "delayed-over-h3")
	require.GreaterOrEqual(t, time.Since(delayedStarted), 90*time.Millisecond,
		"controlled UDP delay was not applied to the H3 round trip")
	relay.setDelay(0)
	requireEcho(t, h3TCP, "no-delay-after-interruption")

	// 3. Target refusal on the healthy H3 carrier: a CONNECT to a closed loopback port fails at
	// the server's target dial with a 502 + X-Warning. The flow fails, but the H3 carrier and the
	// flows already on it keep working, and the next demand reuses the same H3 session.
	closedPort := freePort(t)
	refusedConn, refusedCode := socks5Request(t, proxyAddress, 0x01, "127.0.0.1", closedPort)
	if refusedConn != nil {
		_ = refusedConn.Close()
	}
	require.NotEqual(t, byte(0x00), refusedCode, "a refused target must fail its SOCKS flow")
	requireEcho(t, h3TCP, "existing-tcp-still-works-after-target-refusal")
	requireEchoUDP(t, h3UDP, "existing-udp-still-works-after-target-refusal")

	// 4. Stream-only failure: the target accepts and resets the accepted connection. Only that
	// flow fails; the H3 carrier and the already open flows are untouched.
	resetPort := startTCPResetPeer(t)
	resetConn := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", resetPort)
	require.NoError(t, resetConn.SetDeadline(time.Now().Add(5*time.Second)))
	_, _ = resetConn.Write([]byte("reset-me"))
	buffer := make([]byte, 1)
	_, resetErr := resetConn.Read(buffer)
	require.Error(t, resetErr, "the reset target should make this one flow fail")
	_ = resetConn.Close()
	requireEcho(t, h3TCP, "existing-tcp-still-works-after-stream-failure")
	requireEchoUDP(t, h3UDP, "existing-udp-still-works-after-stream-failure")

	another := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", tcpEchoPort)
	requireEcho(t, another, "another-demand-over-same-recovered-h3")
	_ = another.Close()
	require.EqualValues(t, 1, logs.countSessionOpened("h3"),
		"target/stream failures caused an extra H3 session: %s", logs.joined())
	require.EqualValues(t, 1, logs.countSessionOpened("h2"),
		"target/stream failures caused a fallback HTTP/2 session: %s", logs.joined())
	require.Equal(t, h3Generations, logs.sessionOpenedGenerations("h3"))
}

// TestTrustTunnelBoxRealConfigAuthRefusal runs the wrong credentials through the same production
// Box JSON/registry/inbound/outbound chain. The server's authentication refusal must fail the SOCKS
// flow, reach the client's authentication path, and not be misreported as a carrier verdict.
func TestTrustTunnelBoxRealConfigAuthRefusal(t *testing.T) {
	certificatePath, keyPath := trustTunnelBoxCertificate(t)
	tcpEcho := startEchoServer(t, "tcp", "127.0.0.1:0")
	tcpEchoPort := uint16(tcpEcho.listener.Addr().(*net.TCPAddr).Port)

	serverPort := freeDualLoopbackPort(t)
	startChain(t, trustTunnelBoxServerConfig(serverPort, certificatePath, keyPath))
	mixedPort := freePort(t)
	logs := &trustTunnelBoxLogs{}
	clientChain := startChainWithWriter(t,
		trustTunnelBoxClientConfig(mixedPort, serverPort, certificatePath,
			trustTunnelBoxUser, "wrong-password"), logs)
	proxyAddress := fmt.Sprintf("127.0.0.1:%d", mixedPort)
	_ = clientChain

	refusedConn, refusedCode := socks5Request(t, proxyAddress, 0x01, "127.0.0.1", tcpEchoPort)
	if refusedConn != nil {
		_ = refusedConn.Close()
	}
	require.NotEqual(t, byte(0x00), refusedCode, "wrong credentials must fail the SOCKS flow")
	require.Eventually(t, func() bool {
		joined := logs.joined()
		return strings.Contains(joined, "refused the credentials (407)") ||
			strings.Contains(strings.ToLower(joined), "authentication")
	}, 5*time.Second, 10*time.Millisecond,
		"the real Box chain did not reach the authentication-refusal path: %s", logs.joined())
	require.Zero(t, tcpEcho.accepts.Load(), "the tunnelled target was reached despite refused credentials")
}
