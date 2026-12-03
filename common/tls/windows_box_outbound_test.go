//go:build windows

package tls_test

// The Windows TLS engine is not a build tag: it is the outbound TLS option
// `engine: windows`, implemented only in common/tls/windows_client.go and
// common/schannel. These tests take that FIELD through the production
// configuration parser and a real box:
//
//	JSON config -> option.Options -> box.New (outbound constructor calls
//	tls.NewClientWithOptions -> newWindowsClient) -> Box.Start -> outbound
//	DialContext -> Schannel handshake against a real crypto/tls server -> trojan
//	session -> HTTP response
//
// The rejection cases pin the other half of the contract. A Schannel engine that
// cannot serve the configuration must fail the box's start with the option
// named, and an engine this platform does not have must be refused - never
// silently ignored or replaced by the Go engine.

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	boxtls "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
)

const (
	windowsBoxServerName   = "localhost"
	windowsBoxUser         = "a04-user"
	windowsBoxPassword     = "a04-password"
	windowsBoxBackendBody  = "a04-schannel-box-outbound-body"
	windowsBoxTimeout      = 15 * time.Second
	windowsBoxStartRetries = 5
)

// newWindowsBoxCertificate writes a fresh self-signed server certificate for
// localhost to the test's temporary directory. Its SAN is the server name the
// outbound is configured to verify, so a successful handshake proves the
// certificate was actually checked against the configured name.
func newWindowsBoxCertificate(t *testing.T) (certificatePath string, keyPath string) {
	t.Helper()
	privateKeyPEM, certificatePEM, err := boxtls.GenerateCertificate(nil, nil, time.Now, windowsBoxServerName, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("generate test certificate: %v", err)
	}
	directory := t.TempDir()
	certificatePath = filepath.Join(directory, "certificate.pem")
	keyPath = filepath.Join(directory, "key.pem")
	if err = os.WriteFile(certificatePath, certificatePEM, 0o600); err != nil {
		t.Fatalf("write certificate: %v", err)
	}
	if err = os.WriteFile(keyPath, privateKeyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return certificatePath, keyPath
}

// startWindowsBoxBackend starts the plain HTTP origin the trojan inbound will
// dial. It stays on its ephemeral port for the whole test, so the port cannot be
// stolen between reservation and use.
func startWindowsBoxBackend(t *testing.T) (port uint16, requests *atomic.Int64) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for backend: %v", err)
	}
	requests = &atomic.Int64{}
	server := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requests.Add(1)
			writer.Header().Set("X-A04-Backend", "windows-schannel")
			_, _ = io.WriteString(writer, windowsBoxBackendBody)
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return uint16(listener.Addr().(*net.TCPAddr).Port), requests
}

// reserveWindowsBoxPort picks a loopback port for the trojan inbound. The
// listener is closed before it is handed to the box; startWindowsBox retries a
// failed start with a fresh port, so losing this race is not a test failure.
func reserveWindowsBoxPort(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer listener.Close()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

func newWindowsBoxContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	t.Cleanup(cancel)
	return ctx
}

// windowsOutboundTLSJSON is the production outbound TLS object under test.
func windowsOutboundTLSJSON(certificatePath string, serverName string) string {
	return fmt.Sprintf(`{
      "enabled": true,
      "engine": "windows",
      "server_name": %s,
      "certificate_path": %s
    }`, strconv.Quote(serverName), strconv.Quote(certificatePath))
}

// windowsFullConfigJSON is a complete box: a real trojan TLS server inbound that
// the outbound under test connects to, and the same box's trojan outbound using
// the Windows engine. The route's final outbound is direct so the inbound's own
// dial to the backend does not re-enter the outbound under test.
func windowsFullConfigJSON(listenPort int, certificatePath string, keyPath string, outboundTLS string) string {
	return fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{
    "type": "trojan",
    "tag": "a04-trojan-in",
    "listen": "127.0.0.1",
    "listen_port": %d,
    "users": [{"name": %s, "password": %s}],
    "tls": {
      "enabled": true,
      "server_name": %s,
      "alpn": ["http/1.1"],
      "certificate_path": %s,
      "key_path": %s
    }
  }],
  "outbounds": [{
    "type": "trojan",
    "tag": "a04-trojan-out",
    "server": "127.0.0.1",
    "server_port": %d,
    "password": %s,
    "tls": %s
  }, {
    "type": "direct",
    "tag": "direct"
  }],
  "route": {"final": "direct"}
}`, listenPort, strconv.Quote(windowsBoxUser), strconv.Quote(windowsBoxPassword),
		strconv.Quote(windowsBoxServerName), strconv.Quote(certificatePath), strconv.Quote(keyPath),
		listenPort, strconv.Quote(windowsBoxPassword), outboundTLS)
}

// windowsOutboundOnlyConfigJSON leaves the inbound side out. It is the shape
// used by the rejection cases: box.New must fail while constructing the
// outbound, before any listener or handshake exists.
func windowsOutboundOnlyConfigJSON(outboundTLS string) string {
	return fmt.Sprintf(`{
  "log": {"disabled": true},
  "outbounds": [{
    "type": "trojan",
    "tag": "a04-trojan-out",
    "server": "127.0.0.1",
    "server_port": 1,
    "password": %s,
    "tls": %s
  }, {
    "type": "direct",
    "tag": "direct"
  }],
  "route": {"final": "direct"}
}`, strconv.Quote(windowsBoxPassword), outboundTLS)
}

// newWindowsBox parses configuration exactly as the command does and builds the
// box. A construction error is the subject of the rejection cases, so it is
// returned instead of failing the test.
func newWindowsBox(ctx context.Context, configJSON string) (*box.Box, error) {
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(configJSON))
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return box.New(box.Options{Context: ctx, Options: options})
}

// startWindowsBox builds and starts the box, retrying only the start (a port
// claimed between reservation and bind) with a fresh port.
func startWindowsBox(t *testing.T, ctx context.Context, config func(listenPort int) string) *box.Box {
	t.Helper()
	var lastErr error
	for attempt := 0; attempt < windowsBoxStartRetries; attempt++ {
		listenPort := int(reserveWindowsBoxPort(t))
		instance, err := newWindowsBox(ctx, config(listenPort))
		if err != nil {
			t.Fatalf("box.New rejected the Windows engine configuration: %v", err)
		}
		err = instance.Start()
		if err == nil {
			t.Cleanup(func() { _ = instance.Close() })
			return instance
		}
		_ = instance.Close()
		lastErr = err
	}
	t.Fatalf("box did not start after %d attempts: %v", windowsBoxStartRetries, lastErr)
	return nil
}

// requestThroughBox dials the backend through the box's trojan outbound and
// returns the raw HTTP response.
func requestThroughBox(t *testing.T, ctx context.Context, instance *box.Box, backendPort uint16) []byte {
	t.Helper()
	outbound, loaded := instance.Outbound().Outbound("a04-trojan-out")
	if !loaded {
		t.Fatal("the outbound under test was not created")
	}

	dialCtx, cancel := context.WithTimeout(ctx, windowsBoxTimeout)
	defer cancel()
	conn, err := outbound.DialContext(dialCtx, "tcp", M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), backendPort))
	if err != nil {
		t.Fatalf("dial through the outbound failed: %v", err)
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(windowsBoxTimeout)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	request := fmt.Sprintf("GET / HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nConnection: close\r\n\r\n", backendPort)
	if _, err = io.WriteString(conn, request); err != nil {
		t.Fatalf("write request through the outbound: %v", err)
	}
	response, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("read response through the outbound: %v", err)
	}
	return response
}

// TestWindowsEngineBoxOutboundRealHandshake is the closure claim: a JSON
// outbound TLS field `engine: windows` is accepted by the production parser and
// constructor, and the resulting outbound completes a real TLS handshake through
// Schannel and carries an HTTP exchange over the trojan session.
func TestWindowsEngineBoxOutboundRealHandshake(t *testing.T) {
	ctx := newWindowsBoxContext(t)
	certificatePath, keyPath := newWindowsBoxCertificate(t)
	backendPort, backendRequests := startWindowsBoxBackend(t)

	instance := startWindowsBox(t, ctx, func(listenPort int) string {
		return windowsFullConfigJSON(listenPort, certificatePath, keyPath, windowsOutboundTLSJSON(certificatePath, windowsBoxServerName))
	})

	response := requestThroughBox(t, ctx, instance, backendPort)
	if !strings.Contains(string(response), "200 OK") {
		t.Fatalf("backend did not answer over the Schannel session: %q", response)
	}
	if !strings.Contains(string(response), windowsBoxBackendBody) {
		t.Fatalf("response body did not survive the session: %q", response)
	}
	if served := backendRequests.Load(); served != 1 {
		t.Fatalf("backend served %d requests, want exactly 1", served)
	}
}

// TestGoEngineSameConfigurationControl is the control group for the test above:
// the same configuration, the same TLS server and the same HTTP origin, but with
// the engine every platform supports. It shows the harness itself (ports,
// certificate, trojan pair, backend) is sound, so a success in the Windows test
// is attributable to the engine under test and a failure there could not be
// blamed on the fixture.
func TestGoEngineSameConfigurationControl(t *testing.T) {
	ctx := newWindowsBoxContext(t)
	certificatePath, keyPath := newWindowsBoxCertificate(t)
	backendPort, backendRequests := startWindowsBoxBackend(t)

	goEngineTLS := strings.Replace(windowsOutboundTLSJSON(certificatePath, windowsBoxServerName), `"engine": "windows"`, `"engine": "go"`, 1)
	instance := startWindowsBox(t, ctx, func(listenPort int) string {
		return windowsFullConfigJSON(listenPort, certificatePath, keyPath, goEngineTLS)
	})

	response := requestThroughBox(t, ctx, instance, backendPort)
	if !strings.Contains(string(response), windowsBoxBackendBody) {
		t.Fatalf("the control group did not carry the HTTP exchange: %q", response)
	}
	if served := backendRequests.Load(); served != 1 {
		t.Fatalf("backend served %d requests, want exactly 1", served)
	}
}

// TestWindowsEngineIsOutboundOnly pins the schema boundary: the engine field
// exists on the outbound TLS object only. Naming it on an inbound TLS object is a
// parse error (the parser rejects unknown fields), not a silently ignored setting
// that would make an operator believe the server side is Schannel too.
func TestWindowsEngineIsOutboundOnly(t *testing.T) {
	ctx := newWindowsBoxContext(t)
	config := `{
  "log": {"disabled": true},
  "inbounds": [{
    "type": "trojan",
    "tag": "a04-trojan-in",
    "listen": "127.0.0.1",
    "listen_port": 1,
    "users": [{"name": "a04-user", "password": "a04-password"}],
    "tls": {"enabled": true, "engine": "windows", "certificate": ["-----BEGIN CERTIFICATE-----"]}
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"}
}`
	_, err := newWindowsBox(ctx, config)
	if err == nil {
		t.Fatal("the parser accepted engine on an inbound TLS object")
	}
	if !strings.Contains(err.Error(), "engine") {
		t.Fatalf("parse error does not name the outbound-only field: %v", err)
	}
}

// TestWindowsEngineRejectsGoOnlyTLSOptions pins the explicit-refusal half: the
// fields ValidateSystemTLSOptions checks for every system engine are rejected
// with the option named, so an unsupported configuration fails the box's start
// instead of being dropped while the handshake quietly proceeds.
func TestWindowsEngineRejectsGoOnlyTLSOptions(t *testing.T) {
	ctx := newWindowsBoxContext(t)
	testCases := []struct {
		name     string
		tlsJSON  string
		expected string
	}{
		{
			name:     "reality",
			tlsJSON:  `{"enabled": true, "engine": "windows", "server_name": "localhost", "reality": {"enabled": true, "public_key": "a04-reality-key"}}`,
			expected: "reality is unsupported in Windows TLS engine",
		},
		{
			name:     "utls",
			tlsJSON:  `{"enabled": true, "engine": "windows", "server_name": "localhost", "utls": {"enabled": true, "fingerprint": "chrome"}}`,
			expected: "utls is unsupported in Windows TLS engine",
		},
		{
			name:     "ech",
			tlsJSON:  `{"enabled": true, "engine": "windows", "server_name": "localhost", "ech": {"enabled": true}}`,
			expected: "ech is unsupported in Windows TLS engine",
		},
		{
			name:     "ktls",
			tlsJSON:  `{"enabled": true, "engine": "windows", "server_name": "localhost", "kernel_tx": true}`,
			expected: "ktls is unsupported in Windows TLS engine",
		},
		{
			name:     "disable_sni",
			tlsJSON:  `{"enabled": true, "engine": "windows", "server_name": "localhost", "disable_sni": true}`,
			expected: "disable_sni is unsupported in Windows TLS engine",
		},
		{
			name:     "cipher_suites",
			tlsJSON:  `{"enabled": true, "engine": "windows", "server_name": "localhost", "cipher_suites": ["TLS_AES_128_GCM_SHA256"]}`,
			expected: "cipher_suites is unsupported in Windows TLS engine",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := newWindowsBox(ctx, windowsOutboundOnlyConfigJSON(testCase.tlsJSON))
			if err == nil {
				t.Fatalf("box.New accepted a %s configuration for the Windows engine", testCase.name)
			}
			if !strings.Contains(err.Error(), testCase.expected) {
				t.Fatalf("expected %q, got %v", testCase.expected, err)
			}
		})
	}
}

// TestWindowsEngineRejectsUnavailableEngines pins the platform half: an engine
// this platform does not implement is refused by name, and a value outside the
// enum is refused instead of being treated as "go".
func TestWindowsEngineRejectsUnavailableEngines(t *testing.T) {
	ctx := newWindowsBoxContext(t)
	testCases := []struct {
		name     string
		engine   string
		expected string
	}{
		{
			name:     "apple",
			engine:   "apple",
			expected: "Apple TLS engine is not available on non-Apple platforms",
		},
		{
			name:     "unknown",
			engine:   "utls",
			expected: "unknown tls engine: utls",
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			tlsJSON := fmt.Sprintf(`{"enabled": true, "engine": %s, "server_name": "localhost"}`, strconv.Quote(testCase.engine))
			_, err := newWindowsBox(ctx, windowsOutboundOnlyConfigJSON(tlsJSON))
			if err == nil {
				t.Fatalf("box.New accepted engine %q on this platform", testCase.engine)
			}
			if !strings.Contains(err.Error(), testCase.expected) {
				t.Fatalf("expected %q, got %v", testCase.expected, err)
			}
		})
	}
}

// TestWindowsEngineHandshakeFailureIsExplicit pins the runtime half: when the
// Schannel handshake cannot verify the peer against the configured name, the
// dial returns that error and no request reaches the backend. A silent success
// here would mean the certificate check was skipped.
func TestWindowsEngineHandshakeFailureIsExplicit(t *testing.T) {
	ctx := newWindowsBoxContext(t)
	certificatePath, keyPath := newWindowsBoxCertificate(t)
	backendPort, backendRequests := startWindowsBoxBackend(t)

	instance := startWindowsBox(t, ctx, func(listenPort int) string {
		wrongNameTLS := windowsOutboundTLSJSON(certificatePath, "wrong.example")
		return windowsFullConfigJSON(listenPort, certificatePath, keyPath, wrongNameTLS)
	})

	outbound, loaded := instance.Outbound().Outbound("a04-trojan-out")
	if !loaded {
		t.Fatal("the outbound under test was not created")
	}

	dialCtx, cancel := context.WithTimeout(ctx, windowsBoxTimeout)
	defer cancel()
	conn, err := outbound.DialContext(dialCtx, "tcp", M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), backendPort))
	if err == nil {
		_ = conn.Close()
		t.Fatal("the Windows engine accepted a certificate that does not match server_name")
	}
	if !strings.Contains(err.Error(), "certificate") && !strings.Contains(err.Error(), "x509") {
		t.Fatalf("handshake failure does not identify the certificate check: %v", err)
	}
	if served := backendRequests.Load(); served != 0 {
		t.Fatalf("backend served %d requests despite the failed handshake", served)
	}
}
