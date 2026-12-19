package e2e

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	"github.com/stretchr/testify/require"
)

func newTunFixtureWithUDPTimeout(t *testing.T, running *chain, timeout time.Duration) *tunFixture {
	t.Helper()
	fixture := &tunFixture{t: t, frameSignal: make(chan struct{}, 1)}
	fixture.handler = &tunStackHandler{router: running.router(), tag: "tun-in", logger: &testLogger{}}
	fixture.device = tun.NewMemoryTun(tun.MemoryTunOptions{MTU: 1500, Outbound: func(packets []*buf.Buffer) {
		fixture.access.Lock()
		for _, packet := range packets {
			frame := make([]byte, packet.Len())
			copy(frame, packet.Bytes())
			fixture.frames = append(fixture.frames, frame)
		}
		fixture.access.Unlock()
		buf.ReleaseMulti(packets)
		select {
		case fixture.frameSignal <- struct{}{}:
		default:
		}
	}})
	stack, err := tun.NewStack("go", tun.StackOptions{Context: context.Background(), Tun: fixture.device, TunOptions: tun.Options{MTU: 1500, Inet4Address: []netip.Prefix{netip.MustParsePrefix(tunStackAddress)}, Inet6Address: []netip.Prefix{netip.MustParsePrefix("fd00::1/126")}, Logger: logger.NOP()}, Handler: fixture.handler, Logger: logger.NOP(), UDPTimeout: timeout, ICMPTimeout: time.Minute})
	require.NoError(t, err)
	require.NoError(t, stack.Start())
	fixture.stack = stack
	t.Cleanup(func() {
		_ = stack.Close()
		_ = fixture.device.Close()
		done := make(chan struct{})
		go func() { fixture.handler.connections.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Errorf("handler delegation survived stack close")
		}
	})
	return fixture
}

func waitForNewUDPPayload(t *testing.T, f *tunFixture, sourcePort, destinationPort uint16, from int, timeout time.Duration) []byte {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		f.access.Lock()
		frames := append([][]byte(nil), f.frames[from:]...)
		f.access.Unlock()
		for _, frame := range frames {
			ip, transport, ok := parseFrame(frame)
			if !ok || ip.TransportProtocol() != header.UDPProtocolNumber || len(transport) < header.UDPMinimumSize {
				continue
			}
			udp := header.UDP(transport)
			if udp.SourcePort() != destinationPort || udp.DestinationPort() != sourcePort {
				continue
			}
			return append([]byte(nil), transport[header.UDPMinimumSize:]...)
		}
		if time.Now().After(deadline) {
			t.Fatalf("no new UDP reply for source %d from index %d", sourcePort, from)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestTUNUDPActiveIdleTrimMemoryAndResetNetwork(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	running := startChain(t, `{"log":{"level":"warning"},"outbounds":[{"type":"direct","tag":"direct"}],"route":{"rules":[{"ip_cidr":["10.9.9.11/32"],"action":"route","outbound":"direct","override_address":"127.0.0.1"}],"final":"direct"}}`)
	fixture := newTunFixtureWithUDPTimeout(t, running, 180*time.Millisecond)
	destination := netip.MustParseAddr(tunUDPAddress)
	send := func(src uint16, payload string) {
		fixture.access.Lock()
		from := len(fixture.frames)
		fixture.access.Unlock()
		fixture.emit(t, udpFrame(netip.MustParseAddr(tunDeviceAddress), src, destination, echoPort, []byte(payload)))
		require.Equal(t, payload, string(waitForNewUDPPayload(t, fixture, src, echoPort, from, 5*time.Second)))
	}
	const activeSource, idleSource = 40061, 40062
	send(activeSource, "a000")
	send(idleSource, "i000")
	require.EqualValues(t, 2, fixture.handler.delegations.Load(), "two source ports must be two real UDP mappings")

	// Keep only the active source alive past several idle deadlines.
	deadline := time.Now().Add(700 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(40 * time.Millisecond)
		send(activeSource, "a001")
	}
	require.EqualValues(t, 2, fixture.handler.delegations.Load(), "active traffic must keep its mapping; the idle mapping must expire")

	// The idle five-tuple now reaches the handler as a NEW mapping after the real UDP timeout.
	send(idleSource, "i002")
	require.EqualValues(t, 3, fixture.handler.delegations.Load(), "idle mapping was not expired/rebuilt after UDP timeout")

	// The production progressive path must not remove the active mapping or corrupt either tuple.
	running.instance.Network().TrimMemory(context.Background())
	send(activeSource, "a003")
	require.EqualValues(t, 3, fixture.handler.delegations.Load(), "TrimMemory must keep the active UDP mapping usable")

	// Network reset is the UDP purge contract in the pinned Go stack: the same tuple is a new mapping,
	// replies on the actual device path and the old mapping must not capture the new packet.
	fixture.stack.ResetNetwork()
	send(activeSource, "a004")
	require.EqualValues(t, 4, fixture.handler.delegations.Load(), "ResetNetwork must purge UDP NAT so same-tuple demand rebuilds the mapping")
}

// TestTUNUDPOldGenerationLateReplyCannotReachNewGeneration closes generation A while its real
// UDP peer still owes a delayed response. The same five-tuple is then injected through a brand-new
// MemoryTun/stack against the still-running Box config. A's late datagram must not appear on the
// new device, B's actual echo must round-trip, and the stale handler delegation must have exited.
func TestTUNUDPOldGenerationLateReplyCannotReachNewGeneration(t *testing.T) {
	server, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })
	oldReceived := make(chan struct{}, 1)
	oldReplied := make(chan error, 1)
	releaseOld := make(chan struct{}, 1)
	defer func() {
		select {
		case releaseOld <- struct{}{}:
		default:
		}
	}()
	go func() {
		buffer := make([]byte, 2048)
		for {
			n, addr, readErr := server.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			payload := append([]byte(nil), buffer[:n]...)
			if string(payload) == "old1" {
				select {
				case oldReceived <- struct{}{}:
				default:
				}
				go func() {
					<-releaseOld
					_, writeErr := server.WriteToUDP(payload, addr)
					select {
					case oldReplied <- writeErr:
					default:
					}
				}()
				continue
			}
			_, _ = server.WriteToUDP(payload, addr)
		}
	}()
	echoPort := uint16(server.LocalAddr().(*net.UDPAddr).Port)
	config := `{"log":{"level":"warning"},"outbounds":[{"type":"direct","tag":"direct"}],"route":{"rules":[{"ip_cidr":["10.9.9.11/32"],"action":"route","outbound":"direct","override_address":"127.0.0.1"}],"final":"direct"}}`
	const sourcePort = 40071
	destination := netip.MustParseAddr(tunUDPAddress)

	oldChain := startChain(t, config)
	oldFixture := newTunFixtureWithUDPTimeout(t, oldChain, time.Minute)
	oldFixture.emit(t, udpFrame(netip.MustParseAddr(tunDeviceAddress), sourcePort, destination, echoPort, []byte("old1")))
	select {
	case <-oldReceived:
	case <-time.After(5 * time.Second):
		t.Fatal("old generation request never reached the real UDP peer")
	}

	closed := make(chan struct{})
	go func() {
		_ = oldFixture.stack.Close()
		_ = oldFixture.device.Close()
		_ = oldChain.closeNow()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("closing old stack/Box blocked on the delayed UDP response")
	}

	freshChain := startChain(t, config)
	freshFixture := newTunFixtureWithUDPTimeout(t, freshChain, time.Minute)
	freshFixture.access.Lock()
	freshFrom := len(freshFixture.frames)
	freshFixture.access.Unlock()
	freshFixture.emit(t, udpFrame(netip.MustParseAddr(tunDeviceAddress), sourcePort, destination, echoPort, []byte("new2")))
	reply := waitForNewUDPPayload(t, freshFixture, sourcePort, echoPort, freshFrom, 5*time.Second)
	require.Equal(t, "new2", string(reply), "new generation same-tuple reply was polluted by old generation")
	releaseOld <- struct{}{}

	select {
	case writeErr := <-oldReplied:
		require.NoError(t, writeErr)
	case <-time.After(5 * time.Second):
		t.Fatal("delayed old response was never emitted")
	}
	time.Sleep(150 * time.Millisecond)
	freshFixture.access.Lock()
	frames := append([][]byte(nil), freshFixture.frames...)
	freshFixture.access.Unlock()
	for _, frame := range frames {
		if ip, transport, ok := parseFrame(frame); ok && ip.TransportProtocol() == header.UDPProtocolNumber && len(transport) >= header.UDPMinimumSize && string(transport[header.UDPMinimumSize:]) == "old1" {
			t.Fatalf("late old-generation UDP response leaked onto the new device generation")
		}
	}
	freshFixture.emit(t, udpFrame(netip.MustParseAddr(tunDeviceAddress), sourcePort, destination, echoPort, []byte("new3")))
	require.Equal(t, "new3", string(waitForNewUDPPayload(t, freshFixture, sourcePort, echoPort, len(frames), 5*time.Second)),
		"new generation must keep serving the same tuple after the late old response")
}
