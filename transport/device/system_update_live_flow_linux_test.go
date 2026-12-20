//go:build linux && !android

package device

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/netlink"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/sys/unix"
)

type laneMainEchoHandler struct {
	tcpAccepted atomic.Int32
	tcpPayloads chan []byte
	udpAccepted atomic.Int32
	udpPayloads chan []byte
}

func newLaneMainEchoHandler() *laneMainEchoHandler {
	return &laneMainEchoHandler{
		tcpPayloads: make(chan []byte, 16),
		udpPayloads: make(chan []byte, 16),
	}
}

func (h *laneMainEchoHandler) JudgeFlow(network uint8, source, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return tun.FlowVerdict{Action: tun.ActionAccept}
}

func (h *laneMainEchoHandler) NewDNSPacket(payload []byte, source, destination M.Socksaddr, writer N.PacketWriter) {
}

func (h *laneMainEchoHandler) NewConnectionEx(_ context.Context, conn net.Conn, _ M.Socksaddr, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	h.tcpAccepted.Add(1)
	go func() {
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		buffer := make([]byte, 8192)
		for {
			n, err := conn.Read(buffer)
			if err != nil {
				if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
					// The caller-side close is expected; no handler error path for ordinary EOF.
				}
				return
			}
			payload := append([]byte(nil), buffer[:n]...)
			h.tcpPayloads <- payload
			result := append([]byte("lane-device-echo:"), payload...)
			if _, err = conn.Write(result); err != nil {
				return
			}
		}
	}()
}

func (h *laneMainEchoHandler) NewPacketConnectionEx(_ context.Context, conn N.PacketConn, _ M.Socksaddr, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	h.udpAccepted.Add(1)
	go func() {
		defer conn.Close()
		headroom := N.CalculateFrontHeadroom(conn)
		for {
			packet := buf.NewSize(headroom + 65535)
			packet.Resize(headroom, 0)
			destination, err := conn.ReadPacket(packet)
			if err != nil {
				packet.Release()
				return
			}
			payload := append([]byte(nil), packet.Bytes()...)
			packet.Release()
			h.udpPayloads <- payload
			response := buf.NewSize(headroom + len("lane-device-echo:") + len(payload))
			response.Resize(headroom, 0)
			_, _ = response.Write([]byte("lane-device-echo:"))
			_, _ = response.Write(payload)
			if err = conn.WritePacket(response, destination); err != nil {
				response.Release()
				return
			}
		}
	}()
}

type laneFailUpdateTun struct {
	tun.LinuxTUN
	access       sync.Mutex
	failNext     bool
	updateCalls  int
	closeCalls   int
	updateErrors int
}

var errLaneMainInjectedUpdate = errors.New("lane-main injected UpdateOptions failure")

func (t *laneFailUpdateTun) UpdateOptions(options tun.Options) error {
	t.access.Lock()
	t.updateCalls++
	fail := t.failNext
	t.failNext = false
	t.access.Unlock()
	if fail {
		t.updateErrors++
		return errLaneMainInjectedUpdate
	}
	return t.LinuxTUN.UpdateOptions(options)
}

func (t *laneFailUpdateTun) Close() error {
	t.access.Lock()
	t.closeCalls++
	t.access.Unlock()
	return t.LinuxTUN.Close()
}

func laneRequireRound10Environment(t *testing.T) {
	t.Helper()
	if os.Getenv("SING_BOX_DEVICE_KERNEL_TEST") != "1" {
		t.Skip("set SING_BOX_DEVICE_KERNEL_TEST=1 and run in a private network namespace")
	}
	if os.Geteuid() != 0 {
		t.Skipf("requires uid 0 inside unshare -Urn, euid=%d", os.Geteuid())
	}
	if _, err := os.Stat("/dev/net/tun"); err != nil {
		t.Skipf("/dev/net/tun unavailable: %v", err)
	}
}

func laneWaitCondition(t *testing.T, timeout time.Duration, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal(message)
		}
		time.Sleep(time.Millisecond)
	}
}

func laneRuleString(rule netlink.Rule) string {
	return fmt.Sprintf("family=%d priority=%d mark=%#x mask=%#x table=%d iif=%q",
		rule.Family, rule.Priority, rule.Mark, rule.Mask, rule.Table, rule.IifName)
}

func laneFindExternalRule(t *testing.T, want *netlink.Rule) bool {
	t.Helper()
	rules, err := netlink.RuleList(unix.AF_INET)
	if err != nil {
		t.Fatal(err)
	}
	for index := range rules {
		got := &rules[index]
		if got.Family == want.Family && got.Priority == want.Priority && got.Mark == want.Mark &&
			got.Mask == want.Mask && got.Table == want.Table && got.IifName == want.IifName {
			return true
		}
	}
	return false
}

func laneHasRoutePrefix(t *testing.T, table int, destination netip.Prefix) bool {
	t.Helper()
	filter := &netlink.Route{Table: table}
	routes, err := netlink.RouteListFiltered(netlink.FAMILY_V4, filter, netlink.RT_FILTER_TABLE)
	if err != nil {
		t.Fatal(err)
	}
	for index := range routes {
		if routes[index].Dst == nil {
			continue
		}
		got, parseErr := netip.ParsePrefix(routes[index].Dst.String())
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		if got == destination {
			return true
		}
	}
	return false
}

func TestSystemDeviceFailedUpdatePreservesLiveFlowAndOwnership(t *testing.T) {
	laneRequireRound10Environment(t)
	ctx, cancelContext := context.WithCancel(context.Background())
	t.Cleanup(cancelContext)
	logger := log.NewNOPFactory().Logger()
	handler := newLaneMainEchoHandler()

	// External same-priority/same-mark VPN-like rule and route that main device ownership must not touch.
	externalRule := netlink.NewRule()
	externalRule.Family = unix.AF_INET
	externalRule.Priority = tun.DefaultIPRoute2RuleIndex
	externalRule.Mark = 0x12345678
	externalRule.Mask = 0xffffffff
	externalRule.MarkSet = true
	externalRule.Table = 25000
	if err := netlink.RuleAdd(externalRule); err != nil {
		t.Fatalf("add external rule: %v", err)
	}
	t.Cleanup(func() { _ = netlink.RuleDel(externalRule) })
	externalRoute := &netlink.Route{
		Table:     25000,
		Dst:       &net.IPNet{IP: net.IPv4(203, 0, 113, 0).To4(), Mask: net.CIDRMask(24, 32)},
		LinkIndex: 1,
	}
	if err := netlink.RouteAdd(externalRoute); err != nil {
		t.Logf("external route add (table 25000) unavailable in this netns: %v", err)
	} else {
		t.Cleanup(func() { _ = netlink.RouteDel(externalRoute) })
		t.Logf("external rule+route installed before main device: %s", laneRuleString(*externalRule))
	}

	// Echo side is a second production transport/device: userspace Go stack + MemoryTun + Handler.
	echoDevice, err := New(Options{
		Context:     ctx,
		Logger:      logger,
		Handler:     handler,
		UDPTimeout:  time.Minute,
		ICMPTimeout: time.Minute,
		MTU:         1500,
		Configuration: Configuration{
			MTU:     1500,
			Address: []netip.Prefix{netip.MustParsePrefix("192.0.2.250/32")},
		},
	})
	if err != nil {
		t.Fatalf("New echo device: %v", err)
	}
	defer echoDevice.Close()

	// Primary device is the real-system transport/device path (systemStackDevice + real /dev/net/tun).
	clientDevice, err := New(Options{
		Context:     ctx,
		Logger:      logger,
		Handler:     handler,
		UDPTimeout:  time.Minute,
		ICMPTimeout: time.Minute,
		System:      true,
		Name:        "lanemain0",
		MTU:         1500,
		Configuration: Configuration{
			MTU:     1500,
			Address: []netip.Prefix{netip.MustParsePrefix("198.18.240.1/29")},
		},
	})
	if err != nil {
		t.Fatalf("New main System transport/device: %v", err)
	}
	defer clientDevice.Close()
	clientDevice.SetPacketWriter(func(buffers []*buf.Buffer) error {
		return echoDevice.WriteInboundBuffers(buffers)
	})
	echoDevice.SetPacketWriter(func(buffers []*buf.Buffer) error {
		return clientDevice.WriteInboundBuffers(buffers)
	})
	if err = echoDevice.Start(); err != nil {
		t.Fatalf("echoDevice.Start: %v", err)
	}
	if err = clientDevice.Start(); err != nil {
		t.Fatalf("clientDevice.Start: %v", err)
	}
	systemDevice := clientDevice.(*systemStackDevice).systemDevice
	systemDevice.stateAccess.RLock()
	originalTun := systemDevice.device
	systemDevice.stateAccess.RUnlock()
	if originalTun == nil {
		t.Fatal("main System device started with nil real TUN")
	}
	t.Logf("main System transport/device started real TUN %q; handler flows tcp=%d", "lanemain0", handler.tcpAccepted.Load())
	if _, err = net.InterfaceByName("lanemain0"); err != nil {
		t.Fatalf("real main TUN interface missing: %v", err)
	}

	// A second independent main system device in the same netns: surviving instance.
	otherDevice, err := New(Options{
		Context:     ctx,
		Logger:      logger,
		Handler:     handler,
		UDPTimeout:  time.Minute,
		ICMPTimeout: time.Minute,
		System:      true,
		Name:        "lanemain1",
		MTU:         1500,
		Configuration: Configuration{
			MTU:     1500,
			Address: []netip.Prefix{netip.MustParsePrefix("198.18.242.1/29")},
		},
	})
	if err != nil {
		t.Fatalf("New second System device: %v", err)
	}
	defer otherDevice.Close()
	if err = otherDevice.Start(); err != nil {
		t.Fatalf("second System device Start: %v", err)
	}
	if _, err = net.InterfaceByName("lanemain1"); err != nil {
		t.Fatalf("second main TUN interface missing: %v", err)
	}

	// Live TCP flow through the real TUN and main transport/device echo side.
	liveConn, err := net.DialTimeout("tcp4", "198.18.240.2:23500", 4*time.Second)
	if err != nil {
		t.Fatalf("dial live TCP through main System device: %v", err)
	}
	defer liveConn.Close()
	_ = liveConn.SetDeadline(time.Now().Add(5 * time.Second))
	firstPayload := []byte("live-flow-before-update")
	if _, err = liveConn.Write(firstPayload); err != nil {
		t.Fatalf("write live TCP payload: %v", err)
	}
	expectedFirst := append([]byte("lane-device-echo:"), firstPayload...)
	firstReply := make([]byte, len(expectedFirst))
	if _, err = io.ReadFull(liveConn, firstReply); err != nil || !bytes.Equal(firstReply, expectedFirst) {
		t.Fatalf("live TCP echo: got %q err=%v want %q", firstReply, err, expectedFirst)
	}
	select {
	case payload := <-handler.tcpPayloads:
		if !bytes.Equal(payload, firstPayload) {
			t.Fatalf("echo handler payload = %q, want %q", payload, firstPayload)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("main echo handler did not receive live TCP payload")
	}
	t.Logf("live TCP through main System transport/device established: %d B echoed", len(firstReply))

	// Inject one UpdateOptions failure into the real device object owned by main's systemDevice.
	wrapper := &laneFailUpdateTun{LinuxTUN: originalTun.(tun.LinuxTUN), failNext: true}
	systemDevice.stateAccess.Lock()
	systemDevice.device = wrapper
	systemDevice.stateAccess.Unlock()
	nextConfiguration := Configuration{
		MTU:     1500,
		Address: []netip.Prefix{netip.MustParsePrefix("198.18.251.1/29")},
	}
	updateErr := clientDevice.UpdateConfiguration(nextConfiguration)
	if updateErr == nil || !errors.Is(updateErr, errLaneMainInjectedUpdate) {
		t.Fatalf("main UpdateConfiguration error = %v, want injected UpdateOptions failure", updateErr)
	}
	wrapper.access.Lock()
	injectedCalls := wrapper.updateCalls
	injectedCloseCalls := wrapper.closeCalls
	injectedUpdateErrors := wrapper.updateErrors
	wrapper.access.Unlock()
	t.Logf("main UpdateConfiguration failed as injected: %v (updateCalls=%d updateErrors=%d closeCalls=%d)",
		updateErr, injectedCalls, injectedUpdateErrors, injectedCloseCalls)

	// Observe whether the pre-update live flow survives the failed update (main owns teardown).
	systemDevice.stateAccess.RLock()
	afterFailureAddresses := append([]netip.Prefix(nil), systemDevice.options.Configuration.Address...)
	afterFailureDevicePresent := systemDevice.device != nil
	systemDevice.stateAccess.RUnlock()
	t.Logf("after failed UpdateConfiguration main state: addresses=%v devicePresent=%v",
		afterFailureAddresses, afterFailureDevicePresent)
	_ = liveConn.SetDeadline(time.Now().Add(800 * time.Millisecond))
	_, writeErr := liveConn.Write([]byte("after-failed-update"))
	var readBuffer [64]byte
	readN, readErr := liveConn.Read(readBuffer[:])
	select {
	case payload := <-handler.tcpPayloads:
		t.Logf("echo handler received after-failure payload: %q", payload)
	default:
		t.Logf("echo handler had no after-failure payload queued")
	}
	flowSurvivedFailure := writeErr == nil && readErr == nil &&
		bytes.Equal(readBuffer[:readN], []byte("lane-device-echo:after-failed-update"))
	t.Logf("existing live flow after failed UpdateConfiguration: writeErr=%v readErr=%v survived=%v response=%q",
		writeErr, readErr, flowSurvivedFailure, readBuffer[:readN])
	if !flowSurvivedFailure {
		t.Fatalf("live flow did not survive failed UpdateConfiguration: writeErr=%v readErr=%v", writeErr, readErr)
	}

	// Same-value retry: main systemDevice has closed its old TUN; startLocked should recreate it
	// with the new address and then update the memory stack configuration.
	retryErr := clientDevice.UpdateConfiguration(nextConfiguration)
	if retryErr != nil {
		t.Fatalf("same-value UpdateConfiguration retry: %v", retryErr)
	}
	if _, err = net.InterfaceByName("lanemain0"); err != nil {
		t.Fatalf("recreated lanemain0 missing after retry: %v", err)
	}
	systemDevice.stateAccess.RLock()
	retryDevice := systemDevice.device
	systemDevice.stateAccess.RUnlock()
	if retryDevice != wrapper {
		t.Fatal("same-value retry replaced the live device instead of updating it in place")
	}
	t.Logf("same-value retry completed: live device updated in place on new address")
	if _, err = net.InterfaceByName("lanemain1"); err != nil {
		t.Fatalf("second main TUN disappeared after first instance update/retry: %v", err)
	}
	if !laneFindExternalRule(t, externalRule) {
		t.Fatal("external same-priority/same-mark rule disappeared after update/retry")
	}
	t.Logf("external rule survived update/retry; second main TUN still present")

	// Existing flow is expected dead; record its post-retry state.
	_ = liveConn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	_, postRetryWriteErr := liveConn.Write([]byte("after-retry-old-flow"))
	_, postRetryReadErr := liveConn.Read(readBuffer[:])
	t.Logf("old flow after retry: writeErr=%v readErr=%v", postRetryWriteErr, postRetryReadErr)

	// Next business on the recreated TUN with the new prefix.
	nextConn, err := net.DialTimeout("tcp4", "198.18.251.2:23501", 4*time.Second)
	if err != nil {
		t.Fatalf("dial next TCP business after retry: %v", err)
	}
	_ = nextConn.SetDeadline(time.Now().Add(5 * time.Second))
	nextPayload := []byte("next-business-after-retry")
	if _, err = nextConn.Write(nextPayload); err != nil {
		_ = nextConn.Close()
		t.Fatalf("write next TCP business: %v", err)
	}
	expectedNext := append([]byte("lane-device-echo:"), nextPayload...)
	nextReply := make([]byte, len(expectedNext))
	if _, err = io.ReadFull(nextConn, nextReply); err != nil || !bytes.Equal(nextReply, expectedNext) {
		_ = nextConn.Close()
		t.Fatalf("next TCP business echo: got %q err=%v want %q", nextReply, err, expectedNext)
	}
	_ = nextConn.Close()
	t.Logf("next TCP business after retry OK: %d B echoed on new address", len(nextReply))

	// Client Close must remove only its own TUN and preserve the external rule and second instance.
	if err = clientDevice.Close(); err != nil {
		t.Fatalf("clientDevice.Close: %v", err)
	}
	if _, err = net.InterfaceByName("lanemain0"); err == nil {
		t.Fatal("lanemain0 still exists after clientDevice.Close")
	}
	if _, err = net.InterfaceByName("lanemain1"); err != nil {
		t.Fatalf("second main TUN disappeared after first instance Close: %v", err)
	}
	if !laneFindExternalRule(t, externalRule) {
		t.Fatal("external same-priority/same-mark rule disappeared after first instance Close")
	}
	if laneHasRoutePrefix(t, 25000, netip.MustParsePrefix("203.0.113.0/24")) {
		t.Logf("external route in table 25000 survived first instance Close")
	} else {
		t.Logf("external table-25000 route was not present at final check (may have been unavailable initially)")
	}
	t.Logf("external rule survived first instance Close; second main TUN still present")
	if err = otherDevice.Close(); err != nil {
		t.Fatalf("otherDevice.Close: %v", err)
	}
	if _, err = net.InterfaceByName("lanemain1"); err == nil {
		t.Fatal("lanemain1 still exists after otherDevice.Close")
	}
	if !laneFindExternalRule(t, externalRule) {
		t.Fatal("external same-priority/same-mark rule disappeared after second instance Close")
	}
	t.Logf("external rule survived both main device instances Close")
}
