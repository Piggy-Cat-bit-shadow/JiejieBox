package hysteria2

// The UDP baseline the joint-load case needs before it can say anything about pressure.
//
// # Why a dedicated server helper
//
// The Hysteria2 service creates a packet connection only for a session it can keep: it wraps the
// connection in a canceler with `udpTimeout` as the idle bound (sing-quic hysteria2/service_packet.go).
// The carrier harness never sets that value, so it is zero, and a UDP session opened against it is torn
// down before its first datagram is readable. That is why the earlier marker never arrived - not a
// flaky reply, a zero timeout.
//
// This helper sets a real UDPTimeout, and the case below is the plain round trip at Normal pressure:
// it is the baseline that has to pass before the pressure case can mean anything.

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	hysteria2 "github.com/sagernet/sing-quic/hysteria2"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const carrierUDPTimeout = 10 * time.Second

// startHysteriaUDPCarrierServer is startHysteriaCarrierServer with a real UDP idle bound, so packet
// sessions survive long enough to carry a datagram.
func startHysteriaUDPCarrierServer(t *testing.T, handler hysteria2.ServerHandler) uint16 {
	t.Helper()
	directory := t.TempDir()
	keyPEM, certPEM, err := tls.GenerateCertificate(nil, nil, time.Now, "localhost", time.Now().Add(24*time.Hour))
	require.NoError(t, err)
	certificatePath := filepath.Join(directory, "cert.pem")
	keyPath := filepath.Join(directory, "key.pem")
	require.NoError(t, os.WriteFile(certificatePath, certPEM, 0o600))
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))

	logger := log.NewNOPFactory().NewLogger("carrier-hysteria2-udp")
	serverTLS, err := tls.NewServer(context.Background(), logger, option.InboundTLSOptions{
		Enabled:         true,
		ServerName:      "localhost",
		CertificatePath: certificatePath,
		KeyPath:         keyPath,
	})
	require.NoError(t, err)
	require.NoError(t, serverTLS.Start())
	t.Cleanup(func() { _ = serverTLS.Close() })

	service, err := hysteria2.NewService[int](hysteria2.ServiceOptions{
		Context:               context.Background(),
		Logger:                logger,
		TLSConfig:             serverTLS,
		Handler:               handler,
		MasqueradeHandler:     http404(),
		IgnoreClientBandwidth: true,
		UDPTimeout:            carrierUDPTimeout,
	})
	require.NoError(t, err)
	service.UpdateUsers([]int{0}, []string{hysteriaCarrierPassword})
	packetConn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	require.NoError(t, service.Start(packetConn))
	t.Cleanup(func() { _ = service.Close() })
	return uint16(packetConn.LocalAddr().(*net.UDPAddr).Port)
}

// echoUDPHandler answers each datagram to the peer it came from and records what it saw.
type echoUDPHandler struct {
	*hysteriaCarrierHandler

	access   sync.Mutex
	received []string
	// destinations records the destination of every datagram the packet conn
	// returned, proving that one server-side session carries several targets.
	destinations []M.Socksaddr
}

func (h *echoUDPHandler) records() []string {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]string(nil), h.received...)
}

func (h *echoUDPHandler) destinationRecords() []M.Socksaddr {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]M.Socksaddr(nil), h.destinations...)
}

func (h *echoUDPHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	go func() {
		defer conn.Close()
		if onClose != nil {
			defer onClose(nil)
		}
		for {
			payload := buf.NewSize(2048)
			destination, readErr := conn.ReadPacket(payload)
			if readErr != nil {
				payload.Release()
				return
			}
			marker := string(payload.Bytes())
			payload.Release()
			h.access.Lock()
			h.received = append(h.received, marker)
			h.destinations = append(h.destinations, destination)
			h.access.Unlock()
			reply := buf.NewSize(len(marker))
			reply.Write([]byte(marker))
			// WritePacket takes ownership of the buffer: the pinned sing-quic implementation
			// releases it. Releasing here as well would be a double release.
			if writeErr := conn.WritePacket(reply, source); writeErr != nil {
				return
			}
		}
	}()
}

func TestUDPRoundTripOnTheCarrierAtNormalPressure(t *testing.T) {
	handler := &echoUDPHandler{hysteriaCarrierHandler: &hysteriaCarrierHandler{}}
	port := startHysteriaUDPCarrierServer(t, handler)
	outbound := newHysteriaCarrierOutbound(t, port)
	destination := M.ParseSocksaddr("echo.test:53")

	ctx, cancel := context.WithTimeout(context.Background(), hysteriaCarrierSettle)
	defer cancel()
	packetConn, err := outbound.ListenPacket(ctx, destination)
	require.NoError(t, err)
	defer packetConn.Close()

	_, err = packetConn.WriteTo([]byte("udp-marker"), destination)
	require.NoError(t, err)
	require.NoError(t, packetConn.SetReadDeadline(time.Now().Add(5*time.Second)))
	reply := make([]byte, 64)
	count, _, err := packetConn.ReadFrom(reply)
	require.NoError(t, err, "the datagram did not come back")
	require.Equal(t, "udp-marker", string(reply[:count]))
	require.Equal(t, []string{"udp-marker"}, handler.records())
}

// TestCriticalPressureDropsTheRefusedFlowsFirstDatagram is the joint load M02 and F03 were missing: a
// creation held in flight (a blackhole that never answers its handshake), a cold outbound refused
// under Critical, and - the part the baseline above made possible - the refused flow's first datagram
// never reaching the server, while the recovered flow's does.
func TestCriticalPressureDropsTheRefusedFlowsFirstDatagram(t *testing.T) {
	var level atomic.Int32
	level.Store(int32(resourceguard.LevelNormal))
	guard := newPressureHysteriaGuard(&level)
	destination := M.ParseSocksaddr("echo.test:53")
	ctx := resourceguard.NewContext(context.Background(), guard)

	handler := &echoUDPHandler{hysteriaCarrierHandler: &hysteriaCarrierHandler{}}
	port := startHysteriaUDPCarrierServer(t, handler)

	// One creation is genuinely in flight: the blackhole never completes its handshake.
	blackholeAddress, blackholeDatagrams, stopBlackhole := startBlackholeUDP4(t)
	t.Cleanup(stopBlackhole)
	inFlight := newAdmittedHysteriaOutbound(t, portOf(t, blackholeAddress), guard)
	inFlightCtx, cancelInFlight := context.WithCancel(resourceguard.NewContext(context.Background(), guard))
	inFlightResult := make(chan error, 1)
	go func() {
		_, err := inFlight.ListenPacket(inFlightCtx, destination)
		inFlightResult <- err
	}()
	require.Eventually(t, func() bool { return blackholeDatagrams.Load() >= 1 }, 5*time.Second, 10*time.Millisecond,
		"the in-flight creation never started")

	level.Store(int32(resourceguard.LevelCritical))
	cold := newAdmittedHysteriaOutbound(t, port, guard)
	_, err := cold.ListenPacket(ctx, destination)
	require.Error(t, err, "under Critical the cold outbound must be refused")
	require.True(t, errors.Is(err, resourceguard.ErrQueueFull) || errors.Is(err, resourceguard.ErrWaitTimeout),
		"the refusal must be the gate's own, not a handshake failure: %v", err)
	require.Empty(t, handler.records(),
		"a refused flow has no packet connection, so no first datagram may reach the server")

	// The creation returns its permit, and the recovered flow's first datagram both arrives and is
	// answered.
	cancelInFlight()
	select {
	case <-inFlightResult:
	case <-time.After(5 * time.Second):
		t.Fatal("the in-flight creation did not return after cancellation")
	}
	level.Store(int32(resourceguard.LevelNormal))

	var packetConn net.PacketConn
	require.Eventually(t, func() bool {
		packetConn, err = cold.ListenPacket(ctx, destination)
		return err == nil
	}, 5*time.Second, 50*time.Millisecond, "the cold outbound must be admitted after recovery")
	defer packetConn.Close()

	_, err = packetConn.WriteTo([]byte("marker-recovered"), destination)
	require.NoError(t, err)
	require.NoError(t, packetConn.SetReadDeadline(time.Now().Add(5*time.Second)))
	reply := make([]byte, 64)
	count, _, err := packetConn.ReadFrom(reply)
	require.NoError(t, err, "the recovered flow's datagram did not come back")
	require.Equal(t, "marker-recovered", string(reply[:count]))
	require.Equal(t, []string{"marker-recovered"}, handler.records(),
		"exactly one first datagram may reach the server: the recovered flow's")
}
