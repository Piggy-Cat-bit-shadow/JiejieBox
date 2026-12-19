//go:build with_quic

package masque

// P3-Q01: a CONNECT-IP peer can acknowledge CONNECT and keep the request stream alive while
// withholding a usable ADDRESS_ASSIGN. The dial budget ends at the 200 response, so these tests
// drive the production transport client over real loopback HTTP/3 against a controlled peer:
// the session owner -- not the WaitReady caller -- must bound setup, retire that generation, and
// retry.

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// setupTestPeerCallback handles one CONNECT-IP request. It owns the response writer for the whole
// life of the tunnel stream, exactly as the production HTTP handler does.
type setupTestPeerCallback func(attempt int, writer http.ResponseWriter, request *http.Request)

type setupTestPeer struct {
	address  string
	attempts atomic.Int32
}

func writeSetupTunnelOK(writer http.ResponseWriter) {
	writer.Header().Set("Capsule-Protocol", "?1")
	writer.WriteHeader(http.StatusOK)
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
}

func writeSetupCapsule(writer http.ResponseWriter, capsule *buf.Buffer) error {
	payload := append([]byte(nil), capsule.Bytes()...)
	capsule.Release()
	return writeSetupBytes(writer, payload)
}

func writeSetupBytes(writer http.ResponseWriter, payload []byte) error {
	_, err := writer.Write(payload)
	if err != nil {
		return err
	}
	if flusher, ok := writer.(http.Flusher); ok {
		flusher.Flush()
	}
	return nil
}

func startSetupTestPeer(t *testing.T, callback setupTestPeerCallback) *setupTestPeer {
	return startSetupTestPeerWithQUICConfig(t, callback, nil)
}

func startSetupTestPeerWithQUICConfig(t *testing.T, callback setupTestPeerCallback, configureQUIC func(*quic.Config)) *setupTestPeer {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)

	peer := &setupTestPeer{}
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	peer.address = packetConn.LocalAddr().String()

	quicConfig := &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
		MaxIdleTimeout:       60 * time.Second,
		EnableDatagrams:      true,
	}
	if configureQUIC != nil {
		configureQUIC(quicConfig)
	}
	http3Server := &http3.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodConnect {
				writer.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			attempt := int(peer.attempts.Add(1))
			callback(attempt, writer, request)
		}),
		TLSConfig: &stdTLS.Config{
			Certificates: []stdTLS.Certificate{certificate},
			NextProtos:   []string{http3.NextProtoH3},
		},
		QUICConfig:      quicConfig,
		EnableDatagrams: true,
	}
	go func() { _ = http3Server.Serve(packetConn) }()
	t.Cleanup(func() {
		_ = http3Server.Close()
		_ = packetConn.Close()
	})
	return peer
}

type setupTestConfigurationHandler struct {
	access   sync.Mutex
	configs  []Configuration
	failCall func(call int, configuration Configuration) error
	hook     func(call int, configuration Configuration) error
}

func (h *setupTestConfigurationHandler) UpdateConfiguration(configuration Configuration) error {
	h.access.Lock()
	h.configs = append(h.configs, configuration)
	call := len(h.configs)
	failCall := h.failCall
	hook := h.hook
	h.access.Unlock()
	if hook != nil {
		if err := hook(call, configuration); err != nil {
			return err
		}
	}
	if failCall != nil {
		return failCall(call, configuration)
	}
	return nil
}

func (h *setupTestConfigurationHandler) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	buf.ReleaseMulti(packetBuffers)
	return nil
}

func (h *setupTestConfigurationHandler) FrontHeadroom() int { return PacketHeadroom }

func (h *setupTestConfigurationHandler) configurations() []Configuration {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]Configuration(nil), h.configs...)
}

func (h *setupTestConfigurationHandler) configurationCount() int {
	h.access.Lock()
	defer h.access.Unlock()
	return len(h.configs)
}

func newSetupTestClient(t *testing.T, peerAddress string, handler *setupTestConfigurationHandler, static []netip.Prefix) (*Client, *setupTestConfigurationHandler) {
	t.Helper()
	client, resolvedHandler, closeClient := newSetupTestClientRaw(t, peerAddress, handler, static, nil)
	t.Cleanup(closeClient)
	return client, resolvedHandler
}

func newSetupTestClientRaw(t *testing.T, peerAddress string, handler *setupTestConfigurationHandler, static, advertise []netip.Prefix) (*Client, *setupTestConfigurationHandler, func()) {
	t.Helper()
	if handler == nil {
		handler = &setupTestConfigurationHandler{}
	}
	logger := log.NewNOPFactory().NewLogger("setup-timeout-client")
	host, portText, err := net.SplitHostPort(peerAddress)
	require.NoError(t, err)
	port, err := net.LookupPort("udp", portText)
	require.NoError(t, err)
	httpClient, err := transportHTTP.NewClientWithTLS(t.Context(), logger, e2eUDPDialer{},
		option.ServerOptions{Server: host, ServerPort: uint16(port)},
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true},
		transportHTTP.ClientOptions{Version: 3})
	require.NoError(t, err)
	t.Cleanup(func() { _ = httpClient.Close() })
	client, err := NewClient(ClientOptions{
		Context:         t.Context(),
		Logger:          logger,
		HTTPClient:      httpClient,
		Path:            "/",
		Address:         static,
		AdvertiseRoutes: advertise,
		Handler:         handler,
	})
	require.NoError(t, err)
	client.Start()
	return client, handler, func() { _ = client.Close() }
}

func setMASQUESetupTimeout(t *testing.T, timeout time.Duration) {
	t.Helper()
	previous := masqueSetupTimeout
	masqueSetupTimeout = timeout
	t.Cleanup(func() { masqueSetupTimeout = previous })
}

func setupTestCurrent(client *Client) *clientSession {
	client.access.Lock()
	defer client.access.Unlock()
	return client.current
}

func setupTestAddressCapsule(address string) *buf.Buffer {
	return newAddressCapsule(capsuleTypeAddressAssign, []AssignedAddress{
		{RequestID: 1, Prefix: netip.MustParsePrefix(address + "/32")},
	})
}

// TestSetupDeadlineRetriesASessionWhosePeerNeverAssignsAnAddress is the P3-Q01 reproduction:
// the first CONNECT is answered with 200 and kept alive, but no ADDRESS_ASSIGN ever arrives.
// The second attempt assigns an address. The caller waits with a budget far larger than the
// setup deadline: a green result requires the session owner to retire attempt 1 and establish
// attempt 2 on its own.
func TestSetupDeadlineRetriesASessionWhosePeerNeverAssignsAnAddress(t *testing.T) {
	setMASQUESetupTimeout(t, 100*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			<-request.Context().Done()
			return
		}
		_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		<-request.Context().Done()
	})
	client, handler := newSetupTestClient(t, peer.address, nil, nil)
	require.Eventually(t, func() bool { return peer.attempts.Load() >= 1 }, 5*time.Second, time.Millisecond,
		"the controlled peer never received the first CONNECT")

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx),
		"a withheld ADDRESS_ASSIGN must be bounded by the session owner, not by the caller's wait")
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2),
		"the timed-out generation must be replaced by a new CONNECT")
	configurations := handler.configurations()
	require.Len(t, configurations, 1)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, configurations[0].Address)
	require.EqualValues(t, 1, client.ResidencyLedger().Terminated,
		"the stalled session must be retired before the replacement is ready")
}

func TestSlowValidAssignmentStaysInsideSetupDeadlineWithoutReconnect(t *testing.T) {
	setMASQUESetupTimeout(t, 500*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			time.Sleep(150 * time.Millisecond)
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		}
		<-request.Context().Done()
	})
	client, handler := newSetupTestClient(t, peer.address, nil, nil)

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.EqualValues(t, 1, peer.attempts.Load())
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, handler.configurations()[0].Address)

	// The deadline must be disarmed once Ready was published: a healthy session is not recycled
	// merely because its slow assignment took most of the setup window.
	time.Sleep(600 * time.Millisecond)
	require.EqualValues(t, 1, peer.attempts.Load())
	require.True(t, client.Ready())
}

func TestCallerWaitCancellationDoesNotAbortTheOwnerDeadline(t *testing.T) {
	setMASQUESetupTimeout(t, 700*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt > 1 {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.3"))
		}
		<-request.Context().Done()
	})
	client, _ := newSetupTestClient(t, peer.address, nil, nil)
	require.Eventually(t, func() bool { return setupTestCurrent(client) != nil }, 5*time.Second, time.Millisecond)
	old := setupTestCurrent(client)
	require.NotNil(t, old)
	require.NoError(t, old.ctx.Err())

	deadlineCtx, cancelDeadline := context.WithTimeout(context.Background(), 50*time.Millisecond)
	err := client.WaitReady(deadlineCtx)
	cancelDeadline()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.False(t, errors.Is(err, errMASQUESetupTimeout),
		"a caller's own deadline must not be classified as the owner's setup timeout")

	cancelCtx, cancelWait := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancelWait()
	}()
	require.ErrorIs(t, client.WaitReady(cancelCtx), context.Canceled)

	require.Same(t, old, setupTestCurrent(client),
		"cancelling a WaitReady caller must only stop that wait, never the generation")
	require.NoError(t, old.ctx.Err(), "the owner's current generation must still be live after caller cancellation")
	require.EqualValues(t, 1, peer.attempts.Load(), "caller cancellation must not cause a reconnect")

	waitCtx, cancelWait2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait2()
	require.NoError(t, client.WaitReady(waitCtx),
		"after the owner timeout the retry must publish a ready generation without returning the old error")
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
	require.True(t, client.Ready())
}

func TestUnusableAddressAssignmentRetriesWithinOwnerDeadline(t *testing.T) {
	setMASQUESetupTimeout(t, 100*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, newAddressCapsule(capsuleTypeAddressAssign, []AssignedAddress{
				{RequestID: 1, Prefix: netip.PrefixFrom(netip.IPv4Unspecified(), 32)},
				{RequestID: 2, Prefix: netip.PrefixFrom(netip.IPv6Unspecified(), 128)},
			}))
		} else {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.4"))
		}
		<-request.Context().Done()
	})
	client, handler := newSetupTestClient(t, peer.address, nil, nil)

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.4/32")}, handler.configurations()[0].Address)
}

func TestMalformedAddressCapsuleEndsTheGenerationAndRetries(t *testing.T) {
	// The malformed capsule must fail the stream immediately; the 2s owner deadline is only the
	// safety net, so the reconnect happens through the normal terminal-error path.
	setMASQUESetupTimeout(t, 2*time.Second)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, newCapsule(capsuleTypeAddressAssign, []byte{0xff}))
		} else {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.5"))
		}
		<-request.Context().Done()
	})
	client, handler := newSetupTestClient(t, peer.address, nil, nil)

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.5/32")}, handler.configurations()[0].Address)
}

func TestStaticAddressesBecomeReadyWithoutServerAssignmentAndIgnoreLateAddress(t *testing.T) {
	setMASQUESetupTimeout(t, 100*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		time.Sleep(30 * time.Millisecond)
		_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.99"))
		<-request.Context().Done()
	})
	staticAddresses := []netip.Prefix{netip.MustParsePrefix("10.77.0.9/32")}
	client, handler := newSetupTestClient(t, peer.address, nil, staticAddresses)

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx), "static addresses are Ready without an ADDRESS_ASSIGN")
	require.True(t, client.Ready())

	time.Sleep(250 * time.Millisecond)
	require.EqualValues(t, 1, peer.attempts.Load(), "a static session must not be recycled by the setup deadline")
	configurations := handler.configurations()
	require.Len(t, configurations, 1)
	require.Equal(t, staticAddresses, configurations[0].Address,
		"the late server assignment must not replace the configured static addresses")
}

func TestStaticAddressConfigurationFailureRetries(t *testing.T) {
	setMASQUESetupTimeout(t, time.Second)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		<-request.Context().Done()
	})
	handler := &setupTestConfigurationHandler{}
	handler.failCall = func(call int, configuration Configuration) error {
		if call == 1 {
			return errors.New("static address configuration rejected")
		}
		return nil
	}
	staticAddresses := []netip.Prefix{netip.MustParsePrefix("10.77.0.9/32")}
	client, _ := newSetupTestClient(t, peer.address, handler, staticAddresses)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
	configurations := handler.configurations()
	require.Len(t, configurations, 2)
	require.Equal(t, staticAddresses, configurations[1].Address)
	require.True(t, client.Ready())
}

func TestWithdrawnAddressRearmsSetupDeadlineAndRetries(t *testing.T) {
	setMASQUESetupTimeout(t, 150*time.Millisecond)
	withdraw := make(chan struct{})
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
			select {
			case <-withdraw:
			case <-request.Context().Done():
				return
			}
			_ = writeSetupCapsule(writer, newAddressCapsule(capsuleTypeAddressAssign, nil))
		} else {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.3"))
		}
		<-request.Context().Done()
	})
	client, handler := newSetupTestClient(t, peer.address, nil, nil)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.True(t, client.Ready())
	close(withdraw)
	require.Eventually(t, func() bool { return !client.Ready() }, 5*time.Second, time.Millisecond,
		"the empty ADDRESS_ASSIGN must withdraw readiness")
	require.NoError(t, client.WaitReady(waitCtx),
		"losing the only usable address must be bounded and recover through a new generation")
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
	configurations := handler.configurations()
	require.GreaterOrEqual(t, len(configurations), 2)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.3/32")},
		configurations[len(configurations)-1].Address)
}

func setupTestDNSCapsuleBytes(t *testing.T) []byte {
	t.Helper()
	encoded, err := encodeDNSAssign([]DNSConfiguration{{
		Nameservers: []DNSNameserver{{
			ServicePriority: 1,
			IPv4Addresses:   []netip.Addr{netip.MustParseAddr("10.0.0.53")},
		}},
		InternalDomains: []string{""},
	}})
	require.NoError(t, err)
	payload := append([]byte(nil), encoded.Bytes()...)
	encoded.Release()
	return payload
}

func TestConfigurationApplyFailuresEndTheGenerationAndRetry(t *testing.T) {
	t.Run("route-failure", func(t *testing.T) {
		setMASQUESetupTimeout(t, 2*time.Second)
		peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
			writeSetupTunnelOK(writer)
			_ = writeSetupCapsule(writer, newRouteCapsule([]AddressRange{{
				Start: netip.MustParseAddr("10.99.0.0"),
				End:   netip.MustParseAddr("10.99.0.255"),
			}}))
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
			<-request.Context().Done()
		})
		handler := &setupTestConfigurationHandler{}
		handler.failCall = func(call int, configuration Configuration) error {
			if call == 1 && configuration.RoutesAdvertised && len(configuration.Routes) > 0 {
				return errors.New("route configuration rejected")
			}
			return nil
		}
		client, _ := newSetupTestClient(t, peer.address, handler, nil)
		waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelWait()
		require.NoError(t, client.WaitReady(waitCtx))
		require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
		configurations := handler.configurations()
		require.Len(t, configurations, 2)
		require.True(t, configurations[0].RoutesAdvertised)
		require.NotEmpty(t, configurations[0].Routes)
		require.True(t, configurations[1].RoutesAdvertised)
		require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, configurations[1].Address)
		require.True(t, client.Ready())
	})

	t.Run("dns-failure", func(t *testing.T) {
		setMASQUESetupTimeout(t, 2*time.Second)
		dnsCapsule := setupTestDNSCapsuleBytes(t)
		peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
			writeSetupTunnelOK(writer)
			_ = writeSetupBytes(writer, dnsCapsule)
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
			<-request.Context().Done()
		})
		handler := &setupTestConfigurationHandler{}
		handler.failCall = func(call int, configuration Configuration) error {
			if call == 1 && configuration.DNS != nil {
				return errors.New("dns configuration rejected")
			}
			return nil
		}
		client, _ := newSetupTestClient(t, peer.address, handler, nil)
		waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelWait()
		require.NoError(t, client.WaitReady(waitCtx))
		require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
		configurations := handler.configurations()
		require.Len(t, configurations, 2)
		require.NotNil(t, configurations[0].DNS)
		require.NotNil(t, configurations[1].DNS)
		require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, configurations[1].Address)
		require.True(t, client.Ready())
	})
}

func TestLateCapsulesFromATimedOutGenerationCannotReachTheReplacement(t *testing.T) {
	setMASQUESetupTimeout(t, 100*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt > 1 {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		}
		<-request.Context().Done()
	})
	client, handler := newSetupTestClient(t, peer.address, nil, nil)
	require.Eventually(t, func() bool { return setupTestCurrent(client) != nil }, 5*time.Second, time.Millisecond)
	old := setupTestCurrent(client)
	require.NotNil(t, old)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	current := setupTestCurrent(client)
	require.NotNil(t, current)
	require.NotSame(t, old, current)
	require.True(t, client.Ready())
	require.ErrorIs(t, context.Cause(old.ctx), errMASQUESetupTimeout,
		"the retired generation must carry the distinct owner timeout cause")
	require.ErrorIs(t, context.Cause(old.ctx), context.DeadlineExceeded)

	lateErr := old.handleAddressAssign([]AssignedAddress{
		{RequestID: 1, Prefix: netip.MustParsePrefix("10.77.0.66/32")},
	})
	require.ErrorIs(t, lateErr, errMASQUESetupTimeout)
	lateDNSErr := old.handleDNSAssign([]DNSConfiguration{{
		Nameservers: []DNSNameserver{{
			ServicePriority: 1,
			IPv4Addresses:   []netip.Addr{netip.MustParseAddr("10.0.0.53")},
		}},
		InternalDomains: []string{""},
	}})
	require.ErrorIs(t, lateDNSErr, errMASQUESetupTimeout)
	lateRouteErr := old.handleRouteAdvertisement([]AddressRange{{
		Start: netip.MustParseAddr("10.99.0.0"),
		End:   netip.MustParseAddr("10.99.0.255"),
	}})
	require.ErrorIs(t, lateRouteErr, errMASQUESetupTimeout)

	oldState := old.loadState()
	require.False(t, oldState.ready)
	require.Empty(t, oldState.configuration.Address)
	require.Nil(t, oldState.configuration.DNS)
	require.Empty(t, oldState.configuration.Routes)
	require.True(t, client.Ready())
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")},
		current.loadState().configuration.Address)
	require.Len(t, handler.configurations(), 1,
		"the late assignment from the retired generation must never reach the handler")
	require.Same(t, current, setupTestCurrent(client))
}

func TestOldSetupDeadlineCallbackCannotCancelRearmedDeadline(t *testing.T) {
	setMASQUESetupTimeout(t, 2*time.Second)
	assignFirst := make(chan struct{})
	withdraw := make(chan struct{})
	reassign := make(chan struct{})
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			select {
			case <-assignFirst:
			case <-request.Context().Done():
				return
			}
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
			select {
			case <-withdraw:
			case <-request.Context().Done():
				return
			}
			_ = writeSetupCapsule(writer, newAddressCapsule(capsuleTypeAddressAssign, nil))
			select {
			case <-reassign:
			case <-request.Context().Done():
				return
			}
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.3"))
		} else {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.99"))
		}
		<-request.Context().Done()
	})
	client, _ := newSetupTestClient(t, peer.address, nil, nil)
	require.Eventually(t, func() bool { return setupTestCurrent(client) != nil }, 5*time.Second, time.Millisecond)
	current := setupTestCurrent(client)
	require.NotNil(t, current)
	current.access.Lock()
	oldDeadlineToken := current.setupDeadlineToken
	oldTimerArmed := current.setupTimer != nil
	current.access.Unlock()
	require.NotZero(t, oldDeadlineToken)
	require.True(t, oldTimerArmed)
	close(assignFirst)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.EqualValues(t, 1, peer.attempts.Load())

	close(withdraw)
	require.Eventually(t, func() bool { return !client.Ready() }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		current.access.Lock()
		defer current.access.Unlock()
		return current.setupTimer != nil
	}, time.Second, time.Millisecond, "withdrawing the address must arm the replacement deadline")

	// This is the callback of the deadline that was stopped when the first Ready was published,
	// arriving late after a later deadline was armed on the same session.
	client.expireSessionSetup(current, oldDeadlineToken)

	require.NoError(t, current.ctx.Err(),
		"a stale deadline callback must not cancel the generation under a new deadline")
	current.access.Lock()
	timerStillArmed := current.setupTimer != nil
	current.access.Unlock()
	require.True(t, timerStillArmed, "a stale callback must not clear the replacement timer")

	close(reassign)
	require.NoError(t, client.WaitReady(waitCtx))
	require.EqualValues(t, 1, peer.attempts.Load(),
		"the same generation must survive to Ready without a reconnect")
	require.Same(t, current, setupTestCurrent(client))
	require.True(t, client.Ready())
}

func TestBlockedInitialRouteWriteIsCancelledBySetupDeadlineAndRetries(t *testing.T) {
	setMASQUESetupTimeout(t, 150*time.Millisecond)
	peer := startSetupTestPeerWithQUICConfig(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt > 1 {
			go func() { _, _ = io.Copy(io.Discard, request.Body) }()
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		}
		<-request.Context().Done()
	}, func(config *quic.Config) {
		config.InitialStreamReceiveWindow = 64
		config.MaxStreamReceiveWindow = 64
	})
	var routes []netip.Prefix
	for i := 0; i < 300; i++ {
		routes = append(routes, netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 80 + byte(i>>8), byte(i), 1}), 32))
	}
	client, handler, closeClient := newSetupTestClientRaw(t, peer.address, nil, nil, routes)
	t.Cleanup(func() {
		if !t.Failed() {
			closeClient()
		}
	})
	require.Eventually(t, func() bool { return peer.attempts.Load() >= 2 }, 5*time.Second, 5*time.Millisecond,
		"a blocked initial ROUTE_ADVERTISEMENT write must be interruptible by the setup deadline")
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.True(t, client.Ready())
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, handler.configurations()[0].Address)
}

func TestLateAppliedConfigurationIsCompensatedAndNeverPublishesReady(t *testing.T) {
	setMASQUESetupTimeout(t, 150*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		if attempt == 1 {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		} else {
			_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.3"))
		}
		<-request.Context().Done()
	})
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	compensationEntered := make(chan struct{})
	releaseCompensation := make(chan struct{})
	handler := &setupTestConfigurationHandler{}
	handler.hook = func(call int, configuration Configuration) error {
		if call == 1 {
			close(firstEntered)
			<-releaseFirst
			return nil
		}
		if len(configuration.Address) == 0 {
			close(compensationEntered)
			<-releaseCompensation
		}
		return nil
	}
	client, _ := newSetupTestClient(t, peer.address, handler, nil)
	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the device configuration handler was never entered")
	}
	current := setupTestCurrent(client)
	require.NotNil(t, current)
	require.Eventually(t, func() bool { return current.ctx.Err() != nil }, 2*time.Second, time.Millisecond,
		"the setup deadline must cancel the generation while its synchronous handler is still running")
	require.False(t, current.loadState().ready)

	close(releaseFirst)
	select {
	case <-compensationEntered:
	case <-time.After(time.Second):
		t.Fatal("configuration applied after the deadline was not compensated")
	}
	readyReturned := make(chan bool, 1)
	go func() { readyReturned <- client.Ready() }()
	select {
	case <-readyReturned:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("compensating the rejected configuration holds Client.access across handler IO")
	}
	require.False(t, current.loadState().ready, "the late completion must not publish the old generation Ready")
	close(releaseCompensation)

	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.True(t, client.Ready())
	replacement := setupTestCurrent(client)
	require.NotNil(t, replacement)
	require.NotSame(t, current, replacement)
	require.False(t, current.loadState().ready, "the retired generation must stay non-ready")
	require.ErrorIs(t, context.Cause(current.ctx), errMASQUESetupTimeout)

	configurations := handler.configurations()
	require.Len(t, configurations, 3,
		"expected the rejected application, its empty-configuration compensation, then the replacement")
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, configurations[0].Address)
	require.Empty(t, configurations[1].Address)
	require.Nil(t, configurations[1].DNS)
	require.Empty(t, configurations[1].Routes)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("10.77.0.3/32")}, configurations[2].Address)
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(2))
}
