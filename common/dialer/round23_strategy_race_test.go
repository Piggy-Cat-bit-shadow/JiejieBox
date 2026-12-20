package dialer

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/database64128/tfo-go/v2"
)

// The legacy-xiaomi EPERM tolerance publishes the degradation by writing
// DefaultDialer.networkStrategy = nil. Every dial entry (TCP parallel dial,
// UDP listen, ICMP control, and a plain dial reading the field for dispatch)
// already reads that field concurrently. Exercise the real EPERM branch while
// all of those readers run; run with -race on the baseline to see the
// unsynchronized publication.
func TestDefaultStrategyEPERMDegradationPublishesWithoutRace(t *testing.T) {
	strategy := C.NetworkStrategyDefault
	monitor := &icmpTestMonitor{}
	manager := &icmpTestNetworkManager{
		interfaces: []adapter.NetworkInterface{ethernetInterface("eth0", 5)},
		monitor:    monitor,
	}

	var gate sync.Mutex
	arrived := 0
	bothArrived := make(chan struct{})
	releaseTrigger := make(chan struct{})
	var bindCalls atomic.Int32
	originalDialBind := dialBindToInterface
	originalICMPBind := icmpBindToInterface
	t.Cleanup(func() {
		dialBindToInterface = originalDialBind
		icmpBindToInterface = originalICMPBind
	})
	dialBindToInterface = func(finder control.InterfaceFinder, interfaceName string, interfaceIndex int) control.Func {
		return func(network, address string, conn syscall.RawConn) error {
			bindCalls.Add(1)
			gate.Lock()
			if arrived < 2 {
				arrived++
				firstTwo := arrived
				gate.Unlock()
				if firstTwo == 2 {
					close(bothArrived)
				}
				<-releaseTrigger
				return syscall.EPERM
			}
			gate.Unlock()
			return syscall.EPERM
		}
	}
	// ICMP has a separate bind step; make it succeed so the ICMP control can
	// repeatedly read the strategy field while the two socket dials fall back.
	icmpBindToInterface = func(control.InterfaceFinder, syscall.RawConn, string, string, string, int, bool) error {
		return nil
	}

	closedPort := closedLocalTCPPort(t)
	target := M.ParseSocksaddr(fmt.Sprintf("127.0.0.1:%d", closedPort))
	dialer := &DefaultDialer{
		networkManager:         manager,
		networkStrategy:        &strategy,
		defaultNetworkStrategy: true,
		networkType:            []C.InterfaceType{C.InterfaceTypeEthernet},
		networkFallbackDelay:   time.Millisecond,
		dialer4:                tfo.Dialer{Dialer: net.Dialer{Timeout: 500 * time.Millisecond}, DisableTFO: true},
		dialer6:                tfo.Dialer{Dialer: net.Dialer{Timeout: 500 * time.Millisecond}, DisableTFO: true},
		udpDialer4:             net.Dialer{Timeout: 500 * time.Millisecond},
		udpDialer6:             net.Dialer{Timeout: 500 * time.Millisecond},
		familyHealth:           newFamilyHealth(),
	}

	// Two real EPERM fallbacks: TCP parallel dial and UDP serial packet listen.
	// Both are held inside the same bind hook until both have read the strategy
	// and reached the branch, so both publish the degradation concurrently.
	var triggers sync.WaitGroup
	triggers.Add(2)
	go func() {
		defer triggers.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = dialer.DialParallelInterface(ctx, N.NetworkTCP, target, nil, nil, nil, 0)
	}()
	go func() {
		defer triggers.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		packetConn, _ := dialer.ListenPacket(ctx, M.ParseSocksaddr("127.0.0.1:9"))
		if packetConn != nil {
			_ = packetConn.Close()
		}
	}()
	select {
	case <-bothArrived:
	case <-time.After(3 * time.Second):
		t.Fatal("TCP/UDP dials did not both reach the injected EPERM bind")
	}

	// Readers already use the field on the live path: ICMP control reads it to
	// choose its socket control, and another TCP dial reads it for dispatch.
	var stop atomic.Bool
	var readers sync.WaitGroup
	readerStarted := make(chan struct{}, 2)
	readers.Add(2)
	go func() {
		defer readers.Done()
		first := true
		for !stop.Load() {
			ctl := dialer.ICMPControl()
			if ctl != nil {
				_ = ctl("ip4:icmp", "127.0.0.1", nil)
			}
			if first {
				first = false
				readerStarted <- struct{}{}
			}
		}
	}()
	go func() {
		defer readers.Done()
		first := true
		for !stop.Load() {
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			conn, _ := dialer.DialParallelInterface(ctx, N.NetworkTCP, target, nil, nil, nil, 0)
			cancel()
			if conn != nil {
				_ = conn.Close()
			}
			if first {
				first = false
				readerStarted <- struct{}{}
			}
		}
	}()
	for range 2 {
		select {
		case <-readerStarted:
		case <-time.After(3 * time.Second):
			t.Fatal("a strategy reader did not start")
		}
	}
	close(releaseTrigger)
	triggers.Wait()
	stop.Store(true)
	readers.Wait()

	if bindCalls.Load() < 2 {
		t.Fatalf("EPERM bind hook called %d times, want at least the TCP+UDP triggers", bindCalls.Load())
	}
	if dialer.networkStrategy != nil {
		t.Fatal("the default strategy was not degraded to nil after the EPERM fallback")
	}
}

func closedLocalTCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}
