//go:build with_clash_api

package clashapi_test

// A3 / A-05: the Clash API's configuration -> service -> real HTTP API closure.
//
// These tests are deliberately NOT handler tests. The package's own tests already pin the JSON shape
// of every endpoint against fixtures (see clashapi_fixture_test.go and the legacy oracle). What was
// missing is the chain a user actually runs:
//
//	JSON configuration
//	-> option.ClashAPIOptions
//	-> box.New -> experimental.NewClashServer (registered by include, gated by with_clash_api)
//	-> Server.Start binds the external controller
//	-> a real HTTP request over loopback
//
// and, for /connections, that the document describes the flows the kernel is really holding:
//
//	len(/connections.connections) == adapter.ConnectionManager.Count() == traffic manager in-register
//
// The box is a real Box with a real SOCKS inbound and a real direct outbound; the flow is a real
// SOCKS5 CONNECT to a real listening socket that holds the stream open. The two counters are two
// different structures (the traffic manager joins the flow BEFORE the dial, the connection manager
// tracks the outbound socket AFTER it), so the assertion is on the established steady state and on
// the fall-back after the flow ends, and that transient difference is documented in the A3-3
// handoff instead of being asserted away.

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// connectionsDocument is the subset of GET /connections these tests read. It is a decoding target,
// not a shape oracle: the byte-level shape is already pinned by the package's own tests.
type connectionsDocument struct {
	DownloadTotal int64             `json:"downloadTotal"`
	UploadTotal   int64             `json:"uploadTotal"`
	Connections   []connectionEntry `json:"connections"`
}

type connectionEntry struct {
	Chains   []string `json:"chains"`
	Download int64    `json:"download"`
	ID       string   `json:"id"`
	Metadata struct {
		DestinationIP   string `json:"destinationIP"`
		DestinationPort string `json:"destinationPort"`
		Host            string `json:"host"`
		Network         string `json:"network"`
		SourceIP        string `json:"sourceIP"`
		SourcePort      string `json:"sourcePort"`
		Type            string `json:"type"`
	} `json:"metadata"`
	Rule   string `json:"rule"`
	Start  string `json:"start"`
	Upload int64  `json:"upload"`
}

// clashBox is a started Box whose Clash API the test talks to over loopback.
type clashBox struct {
	// connections is the Box's own connection manager, read from the construction context: Box
	// registers it as the interface type, so service.FromContext is the accessor the daemon's
	// memory harness also uses.
	connections adapter.ConnectionManager
	// traffic is the Box's own traffic manager, the same instance the /connections handler reads.
	traffic *trafficcontrol.Manager
}

func startClashBox(t *testing.T, config string) *clashBox {
	t.Helper()
	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err, "the configuration must decode through the real option tree")
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err, "box.New must construct the Clash API service")
	err = instance.Start()
	require.NoError(t, err, "box.Start must bind the external controller")
	t.Cleanup(func() { _ = instance.Close() })

	connections := service.FromContext[adapter.ConnectionManager](ctx)
	require.NotNil(t, connections, "the Box must register its connection manager on the construction context")
	traffic := service.PtrFromContext[trafficcontrol.Manager](ctx)
	require.NotNil(t, traffic, "the Box must register the traffic manager the Clash API serves")

	return &clashBox{connections: connections, traffic: traffic}
}

// waitForListener waits until the external controller accepts a TCP connection. It deliberately does
// not issue an HTTP request: a Box with a secret answers 401, which is still "listening".
func waitForListener(t *testing.T, address string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp4", address, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the Clash API on %s never accepted a connection", address)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func clashGet(t *testing.T, client *http.Client, url string) (int, []byte) {
	t.Helper()
	response, err := client.Get(url)
	require.NoError(t, err)
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	return response.StatusCode, body
}

// tryFetchConnectionsCount is the Eventually-safe reader: it returns an error instead of failing the
// test, because testify runs the condition on its own goroutine where t.FailNow is not allowed.
func tryFetchConnectionsCount(client *http.Client, controller string) (int, error) {
	response, err := client.Get("http://" + controller + "/connections")
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("GET /connections answered %d", response.StatusCode)
	}
	var document connectionsDocument
	if err = json.NewDecoder(response.Body).Decode(&document); err != nil {
		return 0, err
	}
	return len(document.Connections), nil
}

func fetchConnections(t *testing.T, client *http.Client, controller string) connectionsDocument {
	t.Helper()
	status, body := clashGet(t, client, "http://"+controller+"/connections")
	require.Equal(t, http.StatusOK, status, "GET /connections must answer 200: %s", body)
	var document connectionsDocument
	require.NoError(t, json.Unmarshal(body, &document), "GET /connections must be JSON: %s", body)
	return document
}

// freeLoopbackPort reserves and releases a loopback port. The Box binds it afterwards; the gap is
// the same one every real-configuration test in this tree has, and a conflict now surfaces as an
// explicit startup error rather than a silent fallback (asserted separately).
func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	return port
}

func socksBoxConfig(socksPort int, clashPort int) string {
	return fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": %d}],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {"final": "direct"},
  "experimental": {"clash_api": {"external_controller": "127.0.0.1:%d"}}
}`, socksPort, clashPort)
}

// heldBackend is a real TCP peer that accepts a request, reports it as established, and then holds
// the stream open until release. Holding the peer is what keeps the proxied flow alive long enough
// for the snapshot to describe it.
type heldBackend struct {
	address      string
	established  chan struct{}
	release      chan struct{}
	releaseGuard sync.Once
}

func startHeldBackend(t *testing.T) *heldBackend {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	backend := &heldBackend{
		address:     listener.Addr().String(),
		established: make(chan struct{}, 8),
		release:     make(chan struct{}),
	}
	t.Cleanup(func() {
		_ = listener.Close()
		backend.releaseNow()
	})
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go backend.serve(conn)
		}
	}()
	return backend
}

func (b *heldBackend) releaseNow() {
	b.releaseGuard.Do(func() { close(b.release) })
}

func (b *heldBackend) serve(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}
	select {
	case b.established <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
	case <-time.After(30 * time.Second):
	}
	_, _ = conn.Write([]byte("HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok"))
}

func waitForEstablished(t *testing.T, backend *heldBackend) {
	t.Helper()
	select {
	case <-backend.established:
	case <-time.After(20 * time.Second):
		t.Fatal("the destination never received the proxied request")
	}
}

// dialThroughSOCKS performs a SOCKS5 handshake (no auth) and CONNECTs to destination.
func dialThroughSOCKS(t *testing.T, proxyAddress string, destination string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp4", proxyAddress, 10*time.Second)
	require.NoError(t, err)
	fail := func(message string, err error) {
		if err == nil {
			return
		}
		_ = conn.Close()
		require.NoError(t, err, message)
	}
	_, err = conn.Write([]byte{5, 1, 0})
	fail("write the SOCKS greeting", err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(conn, greeting)
	fail("read the SOCKS greeting", err)
	require.Equal(t, []byte{5, 0}, greeting, "the SOCKS inbound refused passwordless negotiation")
	host, portText, err := net.SplitHostPort(destination)
	require.NoError(t, err)
	ipv4 := net.ParseIP(host).To4()
	require.NotNil(t, ipv4, "the destination must be IPv4")
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	request := []byte{5, 1, 0, 1}
	request = append(request, ipv4...)
	request = binary.BigEndian.AppendUint16(request, uint16(port))
	_, err = conn.Write(request)
	fail("write the SOCKS CONNECT", err)
	reply := make([]byte, 10)
	_, err = io.ReadFull(conn, reply)
	fail("read the SOCKS CONNECT reply", err)
	require.Equal(t, byte(0), reply[1], "the SOCKS inbound refused the CONNECT: code %d", reply[1])
	return conn
}

func sendHTTPRequest(t *testing.T, conn net.Conn) {
	t.Helper()
	_, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: a3-3.example\r\nConnection: close\r\n\r\n"))
	require.NoError(t, err)
}

// TestClashAPIBoxConnectionsMatchTheKernelCount is the data half of the closure: the snapshot's
// connection list is the same set the Box's connection manager is holding, and it falls back to
// empty when the flow ends.
func TestClashAPIBoxConnectionsMatchTheKernelCount(t *testing.T) {
	backend := startHeldBackend(t)
	socksPort := freeLoopbackPort(t)
	clashPort := freeLoopbackPort(t)
	instance := startClashBox(t, socksBoxConfig(socksPort, clashPort))
	controller := fmt.Sprintf("127.0.0.1:%d", clashPort)
	waitForListener(t, controller)
	client := &http.Client{Timeout: 5 * time.Second}

	// Before any traffic: an idle Box reports no connections in both structures. A snapshot that
	// reported a phantom entry here would make the count assertion below meaningless.
	idle := fetchConnections(t, client, controller)
	require.Empty(t, idle.Connections, "an idle Box must report no connections")
	require.Equal(t, 0, instance.connections.Count())
	require.Equal(t, 0, instance.traffic.ConnectionsLen())

	proxied := dialThroughSOCKS(t, fmt.Sprintf("127.0.0.1:%d", socksPort), backend.address)
	sendHTTPRequest(t, proxied)
	waitForEstablished(t, backend)
	t.Cleanup(func() { _ = proxied.Close() })

	// The two counters are updated at different points of the same flow (see the file header), so
	// the equality is asserted on the established steady state.
	require.Eventually(t, func() bool {
		count, err := tryFetchConnectionsCount(client, controller)
		return err == nil && count == 1 &&
			instance.connections.Count() == 1 &&
			instance.traffic.ConnectionsLen() == 1
	}, 10*time.Second, 20*time.Millisecond,
		"the snapshot, the connection manager and the traffic manager must agree on the held flow")

	document := fetchConnections(t, client, controller)
	require.Len(t, document.Connections, 1)
	require.Equal(t, instance.connections.Count(), len(document.Connections),
		"GET /connections must report exactly the connections the Box's manager holds")
	entry := document.Connections[0]
	_, backendPortText, err := net.SplitHostPort(backend.address)
	require.NoError(t, err)
	require.Equal(t, "socks/socks-in", entry.Metadata.Type, "the entry must name the real inbound")
	require.Equal(t, "tcp", entry.Metadata.Network)
	require.Equal(t, "127.0.0.1", entry.Metadata.DestinationIP)
	require.Equal(t, backendPortText, entry.Metadata.DestinationPort,
		"the entry must describe the flow's real destination")
	require.Equal(t, "final", entry.Rule, "no rule matched, so the flow is the final outbound's")
	require.Equal(t, []string{"direct"}, entry.Chains, "the chain must be the real outbound chain")
	require.NotEmpty(t, entry.ID)
	require.NotEmpty(t, entry.Start)

	// End the flow for real (peer and client both), then the same structures return to zero.
	require.NoError(t, proxied.Close())
	backend.releaseNow()
	require.Eventually(t, func() bool {
		count, err := tryFetchConnectionsCount(client, controller)
		return err == nil && count == 0 &&
			instance.connections.Count() == 0 &&
			instance.traffic.ConnectionsLen() == 0
	}, 10*time.Second, 20*time.Millisecond,
		"a closed flow must leave both the snapshot and the connection manager")
}

// TestClashAPIDeleteConnectionClosesTheRealFlow proves the snapshot's id is actionable: the DELETE
// endpoint closes the very flow whose bytes the snapshot described, not a copy.
func TestClashAPIDeleteConnectionClosesTheRealFlow(t *testing.T) {
	backend := startHeldBackend(t)
	socksPort := freeLoopbackPort(t)
	clashPort := freeLoopbackPort(t)
	instance := startClashBox(t, socksBoxConfig(socksPort, clashPort))
	controller := fmt.Sprintf("127.0.0.1:%d", clashPort)
	waitForListener(t, controller)
	client := &http.Client{Timeout: 5 * time.Second}

	proxied := dialThroughSOCKS(t, fmt.Sprintf("127.0.0.1:%d", socksPort), backend.address)
	sendHTTPRequest(t, proxied)
	waitForEstablished(t, backend)
	t.Cleanup(func() { _ = proxied.Close() })
	require.Eventually(t, func() bool {
		count, err := tryFetchConnectionsCount(client, controller)
		return err == nil && count == 1
	}, 10*time.Second, 20*time.Millisecond)

	entry := fetchConnections(t, client, controller).Connections[0]
	request, err := http.NewRequest(http.MethodDelete, "http://"+controller+"/connections/"+entry.ID, nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	_ = response.Body.Close()
	require.Equal(t, http.StatusNoContent, response.StatusCode, "DELETE /connections/{id} must answer 204")

	// The proxy side really closed the client's stream.
	_ = proxied.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, readErr := proxied.Read(make([]byte, 1))
	require.Error(t, readErr, "the deleted connection must be closed on the client side too")

	require.Eventually(t, func() bool {
		count, err := tryFetchConnectionsCount(client, controller)
		return err == nil && count == 0 && instance.connections.Count() == 0
	}, 10*time.Second, 20*time.Millisecond)
}

// headerTransport stamps a fixed authorization header on every request.
type headerTransport struct {
	inner  http.RoundTripper
	header http.Header
}

func (t *headerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	clone := request.Clone(request.Context())
	for key, values := range t.header {
		for _, value := range values {
			clone.Header.Add(key, value)
		}
	}
	return t.inner.RoundTrip(clone)
}

// TestClashAPIBoxAuthenticationAndErrorPaths is the failure-control group at Box level: the secret
// is enforced (401, never a silent allow), unknown paths are 404, unknown methods are 405, and a
// mode switch through PATCH /configs really moves the shared mode manager.
func TestClashAPIBoxAuthenticationAndErrorPaths(t *testing.T) {
	socksPort := freeLoopbackPort(t)
	clashPort := freeLoopbackPort(t)
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": %d}],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {
    "rules": [{"clash_mode": "Custom", "action": "route", "outbound": "direct"}],
    "final": "direct"
  },
  "experimental": {"clash_api": {"external_controller": "127.0.0.1:%d", "secret": "a3-3-secret"}}
}`, socksPort, clashPort)
	startClashBox(t, config)
	controller := fmt.Sprintf("127.0.0.1:%d", clashPort)
	waitForListener(t, controller)

	authorized := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &headerTransport{
			inner:  http.DefaultTransport,
			header: http.Header{"Authorization": []string{"Bearer a3-3-secret"}},
		},
	}
	unauthenticated := &http.Client{Timeout: 5 * time.Second}

	status, body := clashGet(t, unauthenticated, "http://"+controller+"/version")
	require.Equal(t, http.StatusUnauthorized, status, "a request with no credentials must be rejected")
	require.Contains(t, string(body), "Unauthorized")

	status, _ = clashGet(t, unauthenticated, "http://"+controller+"/version?token=a3-3-secret")
	require.Equal(t, http.StatusUnauthorized, status,
		"the websocket token query parameter must not authenticate a plain HTTP request")

	wrongSecret := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &headerTransport{
			inner:  http.DefaultTransport,
			header: http.Header{"Authorization": []string{"Bearer wrong"}},
		},
	}
	status, _ = clashGet(t, wrongSecret, "http://"+controller+"/version")
	require.Equal(t, http.StatusUnauthorized, status, "a wrong secret must be rejected")

	status, body = clashGet(t, authorized, "http://"+controller+"/version")
	require.Equal(t, http.StatusOK, status, "the configured secret must be accepted")
	require.Contains(t, string(body), "sing-box")
	status, body = clashGet(t, authorized, "http://"+controller+"/")
	require.Equal(t, http.StatusOK, status)
	require.Contains(t, string(body), `"hello":"clash"`)

	status, _ = clashGet(t, authorized, "http://"+controller+"/definitely-not-a-route")
	require.Equal(t, http.StatusNotFound, status, "an unknown path must be an explicit 404")

	patchRequest, err := http.NewRequest(http.MethodPatch, "http://"+controller+"/connections", strings.NewReader("{}"))
	require.NoError(t, err)
	patchRequest.Header.Set("Authorization", "Bearer a3-3-secret")
	patchResponse, err := http.DefaultClient.Do(patchRequest)
	require.NoError(t, err)
	_ = patchResponse.Body.Close()
	require.Equal(t, http.StatusMethodNotAllowed, patchResponse.StatusCode,
		"PATCH /connections does not exist and must answer 405")

	// PATCH /configs is the real write path. The mode list is derived from the configured rule's
	// clash_mode, so "Custom" is a legal target and a bogus mode is a documented no-op (204, unchanged):
	// the endpoint reports acceptance of the REQUEST, and GET /configs is what tells the truth about
	// the mode.
	patchMode := func(mode string) {
		request, buildErr := http.NewRequest(http.MethodPatch, "http://"+controller+"/configs",
			strings.NewReader(fmt.Sprintf(`{"mode":%q}`, mode)))
		require.NoError(t, buildErr)
		request.Header.Set("Authorization", "Bearer a3-3-secret")
		request.Header.Set("Content-Type", "application/json")
		response, doErr := http.DefaultClient.Do(request)
		require.NoError(t, doErr)
		_ = response.Body.Close()
		require.Equal(t, http.StatusNoContent, response.StatusCode)
	}
	readMode := func() (string, []string) {
		code, configBody := clashGet(t, authorized, "http://"+controller+"/configs")
		require.Equal(t, http.StatusOK, code)
		var configs struct {
			Mode     string   `json:"mode"`
			ModeList []string `json:"mode-list"`
		}
		require.NoError(t, json.Unmarshal(configBody, &configs))
		return configs.Mode, configs.ModeList
	}
	mode, modeList := readMode()
	require.Equal(t, "Rule", mode, "default_mode must seed the shared mode manager")
	require.Contains(t, modeList, "Custom", "the configured rule's clash_mode must be in the mode list")
	patchMode("Custom")
	mode, _ = readMode()
	require.Equal(t, "Custom", mode, "PATCH /configs must move the shared mode")
	patchMode("not-a-mode")
	mode, _ = readMode()
	require.Equal(t, "Custom", mode, "an unknown mode is a no-op, not a silent mode change")
}

// TestClashAPIBoxPortConflictIsExplicit pins the startup failure: the port is bound before the Box
// reports itself started, and the error names the external controller.
func TestClashAPIBoxPortConflictIsExplicit(t *testing.T) {
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer occupied.Close()
	clashPort := occupied.Addr().(*net.TCPAddr).Port
	socksPort := freeLoopbackPort(t)

	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx,
		[]byte(socksBoxConfig(socksPort, clashPort)))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err, "the conflict is a listen-time failure, not a construction failure")
	err = instance.Start()
	require.Error(t, err, "a Box whose external controller port is taken must fail to start")
	require.Contains(t, err.Error(), "external controller listen error",
		"the failure must name the Clash API listener, got: %v", err)
	require.Contains(t, err.Error(), fmt.Sprintf("127.0.0.1:%d", clashPort))
	// Box.Start closes the partially-started Box itself; a second Close here would hide a lifecycle
	// bug behind idempotence, so the cleanup only covers the successful path in startClashBox.
}

// TestClashAPIBoxRejectsTheDeprecatedClashCacheFields pins the configuration-level rejection the
// server performs: these fields are not silently ignored, they refuse the whole Box.
func TestClashAPIBoxRejectsTheDeprecatedClashCacheFields(t *testing.T) {
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "experimental": {"clash_api": {"external_controller": "127.0.0.1:%d", "cache_file": "clash-cache.db"}}
}`, freeLoopbackPort(t))
	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err, "the deprecated field still decodes: it is rejected by the server, not the parser")
	_, err = box.New(box.Options{Context: ctx, Options: options})
	require.Error(t, err)
	require.Contains(t, err.Error(), "create clash-server")
	require.Contains(t, err.Error(), "deprecated")
}
