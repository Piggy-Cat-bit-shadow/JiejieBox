package main

// Round22 real-chain audit for the four legacy stream protocols (VLESS, VMess, Trojan and
// SS2022). Each case runs the production Box client and server, a real loopback echo peer and a
// controllable TCP cut proxy between the client and server. The suite does not rely on a
// successful handshake alone:
//
//   - normal echo through the full client-outbound -> protocol server -> direct -> echo chain;
//   - wrong credential: the server must reject the stream, not carry application data;
//   - malformed raw peers: short, garbage and oversized first messages hit the protocol listener
//     directly, then a valid client must still succeed (the listener is not wedged/poisoned);
//   - reconnect: the cut proxy closes every live relay socket between client and server, and the
//     next Dial through the same Box outbound must create a fresh working connection;
//   - concurrency: several goroutines dial and echo unique payloads through the same outbound.
//
// Half-close: the dependency stream conns for VLESS/VMess/Trojan/SS2022 do not expose CloseWrite
// (the VLESS Vision encryption layer has its own half-close tests); this suite records the
// capability when present and never claims half-close where the wire type has none.
// Cancellation before an early-connect protocol returns is a TCP-connect/TLS-handshake budget,
// not a request round trip; that row is reported as unproven for these plain configurations.

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type round22EchoServer struct {
	listener   net.Listener
	acceptDone chan struct{}
	mu         sync.Mutex
	conns      map[net.Conn]struct{}
	wg         sync.WaitGroup
}

func startRound22EchoServer(t *testing.T, port uint16) *round22EchoServer {
	t.Helper()
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	require.NoError(t, err)
	server := &round22EchoServer{
		listener:   listener,
		acceptDone: make(chan struct{}),
		conns:      make(map[net.Conn]struct{}),
	}
	go func() {
		defer close(server.acceptDone)
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			server.mu.Lock()
			server.conns[conn] = struct{}{}
			server.mu.Unlock()
			server.wg.Add(1)
			go func(conn net.Conn) {
				defer server.wg.Done()
				defer func() {
					server.mu.Lock()
					delete(server.conns, conn)
					server.mu.Unlock()
					_ = conn.Close()
				}()
				_, _ = io.Copy(conn, conn)
				if tcpConn, isTCP := conn.(*net.TCPConn); isTCP {
					_ = tcpConn.CloseWrite()
				}
			}(conn)
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-server.acceptDone
		server.mu.Lock()
		for conn := range server.conns {
			_ = conn.Close()
		}
		server.mu.Unlock()
		server.wg.Wait()
	})
	return server
}

type round22CutProxy struct {
	listener   net.Listener
	target     string
	acceptDone chan struct{}
	mu         sync.Mutex
	conns      map[net.Conn]struct{}
	wg         sync.WaitGroup
}

func startRound22CutProxy(t *testing.T, targetPort uint16) *round22CutProxy {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	proxy := &round22CutProxy{
		listener:   listener,
		target:     fmt.Sprintf("127.0.0.1:%d", targetPort),
		acceptDone: make(chan struct{}),
		conns:      make(map[net.Conn]struct{}),
	}
	go func() {
		defer close(proxy.acceptDone)
		for {
			clientConn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			proxy.wg.Add(1)
			go func(clientConn net.Conn) {
				defer proxy.wg.Done()
				upstreamConn, dialErr := net.DialTimeout("tcp", proxy.target, 2*time.Second)
				if dialErr != nil {
					_ = clientConn.Close()
					return
				}
				proxy.mu.Lock()
				proxy.conns[clientConn] = struct{}{}
				proxy.conns[upstreamConn] = struct{}{}
				proxy.mu.Unlock()
				defer func() {
					proxy.mu.Lock()
					delete(proxy.conns, clientConn)
					delete(proxy.conns, upstreamConn)
					proxy.mu.Unlock()
					_ = clientConn.Close()
					_ = upstreamConn.Close()
				}()
				done := make(chan struct{}, 2)
				go func() {
					_, _ = io.Copy(upstreamConn, clientConn)
					done <- struct{}{}
				}()
				go func() {
					_, _ = io.Copy(clientConn, upstreamConn)
					done <- struct{}{}
				}()
				<-done
				_ = clientConn.Close()
				_ = upstreamConn.Close()
				<-done
			}(clientConn)
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-proxy.acceptDone
		proxy.DropAll()
		proxy.wg.Wait()
	})
	return proxy
}

func (p *round22CutProxy) port() uint16 {
	return uint16(p.listener.Addr().(*net.TCPAddr).Port)
}

func (p *round22CutProxy) DropAll() {
	p.mu.Lock()
	for conn := range p.conns {
		_ = conn.Close()
	}
	p.mu.Unlock()
}

type round22LegacyProtocolCase struct {
	name           string
	goodCredential string
	badCredential  string
	serverInbound  func(port uint16, credential string) option.Inbound
	clientOutbound func(port uint16, credential string) option.Outbound
}

func round22LegacyProtocolCases(t *testing.T) []round22LegacyProtocolCase {
	t.Helper()
	uuid := "11111111-1111-1111-1111-111111111111"
	badUUID := "22222222-2222-2222-2222-222222222222"
	ssKey := mkBase64(t, 16)
	badSSKey := mkBase64(t, 16)
	listenOptions := func(port uint16) option.ListenOptions {
		return option.ListenOptions{
			Listen:     common.Ptr(badoption.Addr(netip.MustParseAddr("127.0.0.1"))),
			ListenPort: port,
		}
	}
	return []round22LegacyProtocolCase{
		{
			name: "vless", goodCredential: uuid, badCredential: badUUID,
			serverInbound: func(port uint16, credential string) option.Inbound {
				return option.Inbound{Type: C.TypeVLESS, Options: &option.VLESSInboundOptions{
					ListenOptions: listenOptions(port),
					Users:         []option.VLESSUser{{Name: "round22", UUID: credential}},
				}}
			},
			clientOutbound: func(port uint16, credential string) option.Outbound {
				return option.Outbound{Type: C.TypeVLESS, Tag: "legacy-out", Options: &option.VLESSOutboundOptions{
					ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
					UUID:          credential,
				}}
			},
		},
		{
			name: "vmess", goodCredential: uuid, badCredential: badUUID,
			serverInbound: func(port uint16, credential string) option.Inbound {
				return option.Inbound{Type: C.TypeVMess, Options: &option.VMessInboundOptions{
					ListenOptions: listenOptions(port),
					Users:         []option.VMessUser{{Name: "round22", UUID: credential}},
				}}
			},
			clientOutbound: func(port uint16, credential string) option.Outbound {
				return option.Outbound{Type: C.TypeVMess, Tag: "legacy-out", Options: &option.VMessOutboundOptions{
					ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
					UUID:          credential,
					Security:      "zero",
				}}
			},
		},
		{
			name: "trojan", goodCredential: "round22-password", badCredential: "wrong-password",
			serverInbound: func(port uint16, credential string) option.Inbound {
				return option.Inbound{Type: C.TypeTrojan, Options: &option.TrojanInboundOptions{
					ListenOptions: listenOptions(port),
					Users:         []option.TrojanUser{{Name: "round22", Password: credential}},
				}}
			},
			clientOutbound: func(port uint16, credential string) option.Outbound {
				return option.Outbound{Type: C.TypeTrojan, Tag: "legacy-out", Options: &option.TrojanOutboundOptions{
					ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
					Password:      credential,
				}}
			},
		},
		{
			name: "shadowsocks2022", goodCredential: ssKey, badCredential: badSSKey,
			serverInbound: func(port uint16, credential string) option.Inbound {
				return option.Inbound{Type: C.TypeShadowsocks, Options: &option.ShadowsocksInboundOptions{
					ListenOptions: listenOptions(port),
					Method:        "2022-blake3-aes-128-gcm",
					Password:      credential,
				}}
			},
			clientOutbound: func(port uint16, credential string) option.Outbound {
				return option.Outbound{Type: C.TypeShadowsocks, Tag: "legacy-out", Options: &option.ShadowsocksOutboundOptions{
					ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
					Method:        "2022-blake3-aes-128-gcm",
					Password:      credential,
				}}
			},
		},
	}
}

func round22EchoOnce(ctx context.Context, outbound adapter.Outbound, echoPort uint16, payload []byte) error {
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("127.0.0.1", echoPort))
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err = conn.Write(payload); err != nil {
		return err
	}
	echoed := make([]byte, len(payload))
	if _, err = io.ReadFull(conn, echoed); err != nil {
		return err
	}
	if string(echoed) != string(payload) {
		return fmt.Errorf("echo mismatch: got %q want %q", echoed, payload)
	}
	if _, halfClose := conn.(interface{ CloseWrite() error }); halfClose {
		closer := conn.(interface{ CloseWrite() error })
		if err = closer.CloseWrite(); err != nil {
			return err
		}
		n, readErr := io.ReadAll(conn)
		if readErr != nil || len(n) != 0 {
			return fmt.Errorf("after CloseWrite: extra=%q err=%v", n, readErr)
		}
	}
	return nil
}

func TestRound22LegacyProtocolsRealChainAttack(t *testing.T) {
	for _, protocolCase := range round22LegacyProtocolCases(t) {
		protocolCase := protocolCase
		t.Run(protocolCase.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			serverPort := reserveLoopbackTCPPort(t)
			echoPort := reserveLoopbackTCPPort(t)
			startRound22EchoServer(t, echoPort)

			startInstance(t, option.Options{
				Inbounds:  []option.Inbound{protocolCase.serverInbound(serverPort, protocolCase.goodCredential)},
				Outbounds: []option.Outbound{{Type: C.TypeDirect}},
			})
			proxy := startRound22CutProxy(t, serverPort)

			clientBox := startInstance(t, option.Options{
				Outbounds: []option.Outbound{
					{Type: C.TypeDirect, Tag: "direct"},
					protocolCase.clientOutbound(proxy.port(), protocolCase.goodCredential),
				},
			})
			outbound, loaded := clientBox.Outbound().Outbound("legacy-out")
			require.True(t, loaded)

			// Normal full chain through the controllable proxy.
			require.NoError(t, round22EchoOnce(ctx, outbound, echoPort, []byte("round22-normal-payload")))

			// Reconnect: drop every relay socket without telling either endpoint, then demand again.
			proxy.DropAll()
			time.Sleep(50 * time.Millisecond)
			require.NoError(t, round22EchoOnce(ctx, outbound, echoPort, []byte("round22-after-drop")),
				"the same outbound must reconnect after its carrier was cut")

			// Concurrency: the same outbound serves several independent streams at once.
			const workers = 8
			var waitGroup sync.WaitGroup
			errs := make(chan error, workers)
			for worker := 0; worker < workers; worker++ {
				worker := worker
				waitGroup.Add(1)
				go func() {
					defer waitGroup.Done()
					payload := []byte(fmt.Sprintf("round22-concurrent-%02d-%v", worker, make([]byte, worker+1)))
					errs <- round22EchoOnce(ctx, outbound, echoPort, payload)
				}()
			}
			waitGroup.Wait()
			close(errs)
			for workerErr := range errs {
				require.NoError(t, workerErr, "a concurrent stream failed through the shared outbound")
			}

			// Wrong credential: the server must refuse to carry application bytes. The early-conn
			// clients can return from Dial before the server has seen the first request, so the
			// rejection shows up on the first write/read, not necessarily in Dial's error.
			badBox := startInstance(t, option.Options{
				Outbounds: []option.Outbound{
					{Type: C.TypeDirect, Tag: "direct"},
					protocolCase.clientOutbound(serverPort, protocolCase.badCredential),
				},
			})
			badOutbound, loaded := badBox.Outbound().Outbound("legacy-out")
			require.True(t, loaded)
			badConn, dialErr := badOutbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("127.0.0.1", echoPort))
			if dialErr == nil {
				defer badConn.Close()
				_ = badConn.SetDeadline(time.Now().Add(3 * time.Second))
				_, _ = badConn.Write([]byte("credential-probe"))
				buffer := make([]byte, 32)
				readCount, readErr := badConn.Read(buffer)
				require.Error(t, readErr, "wrong credential carried data: %q", buffer[:readCount])
			}

			// Malformed raw peers hit the protocol listener directly. They must be closed without
			// poisoning the listener: the valid client is used again afterwards.
			malformedPayloads := [][]byte{
				nil,
				{0x00},
				{0x05, 0x01, 0x00},
				[]byte("GET / HTTP/1.1\r\nHost: round22\r\n\r\n"),
				bytesRepeat(0xA5, 64<<10),
				append([]byte{0x01, 0x02, 0x03}, bytesRepeat(0x7F, 2048)...),
			}
			for _, payload := range malformedPayloads {
				rawConn, rawErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", serverPort), time.Second)
				require.NoError(t, rawErr)
				_ = rawConn.SetDeadline(time.Now().Add(time.Second))
				if len(payload) > 0 {
					_, _ = rawConn.Write(payload)
				}
				_ = rawConn.Close()
			}
			require.NoError(t, round22EchoOnce(ctx, outbound, echoPort, []byte("round22-after-malformed")),
				"malformed peers poisoned the protocol listener or the client's next connection")
		})
	}
}

func bytesRepeat(b byte, count int) []byte {
	data := make([]byte, count)
	for index := range data {
		data[index] = b
	}
	return data
}
