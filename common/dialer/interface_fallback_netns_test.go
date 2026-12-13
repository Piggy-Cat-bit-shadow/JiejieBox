//go:build linux

package dialer

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// The interface-fallback layer on real veth pairs in real network namespaces.
//
// # Why this needs namespaces and not a fake
//
// Three cheaper models were tried and each one was measured wrong, in this package and in the ledger:
//
//	an interface name that cannot bind     the bind does not fail, because it is a no-op where the OS has no
//	                                      SO_BINDTODEVICE
//	a real non-loopback interface          Linux lets a socket bound to eth0 reach 127.0.0.1, so the primary
//	                                      never failed
//	a dummy interface with no IPv4          the bind still succeeded, because the kernel picks the source
//
// What a machine with a dead primary path actually looks like is a destination that the primary interface cannot
// reach at all. So the fixture builds two veth pairs in separate namespaces, listens on the FALLBACK peer only,
// and lets the primary fail because its peer cannot answer for that address.
//
// # What is asserted, and how
//
// The negative control comes first: with only the primary configured, the real TCP dial fails and exactly one
// socket was created. Then, with the fallback list and a 75 ms delay, the dial succeeds - and the successful
// socket reports what carried it: SO_BINDTODEVICE reads back the fallback device, the local address is the
// fallback address, the peer sees that address as the source, and the socket counter is two.
//
// Run it through scripts/ci/run-interface-fallback-netns.sh, which creates the topology; without that endpoint
// the test skips, so an ordinary `go test ./common/dialer` on Linux is unaffected.
func TestTheFallbackInterfaceCarriesRealVethTraffic(t *testing.T) {
	endpoint := os.Getenv("DS05_NETNS_ENDPOINT")
	if endpoint == "" {
		t.Skip("this case needs the veth topology: run scripts/ci/run-interface-fallback-netns.sh")
	}
	destination := M.ParseSocksaddr(endpoint)
	manager := netnsFixtureManager{interfaces: []adapter.NetworkInterface{
		netnsFixtureInterface(t, "ds05p", "10.233.10.1/30", C.InterfaceTypeWIFI),
		netnsFixtureInterface(t, "ds05f", "10.233.20.1/30", C.InterfaceTypeCellular),
	}}
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), manager)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	created, err := NewDefault(ctx, option.DialerOptions{})
	require.NoError(t, err)

	var sockets atomic.Int32
	tcp := created.parallelDialer("tcp", destination)
	tcp.Control = control.Append(tcp.Control, func(string, string, syscall.RawConn) error {
		sockets.Add(1)
		return nil
	})
	primary := []C.InterfaceType{C.InterfaceTypeWIFI}
	fallback := []C.InterfaceType{C.InterfaceTypeCellular}

	// Negative control: the primary cannot reach the fallback peer's address, so the dial must fail and must
	// have created exactly one socket - the fallback is what the next case adds.
	primaryOnly := C.NetworkStrategyDefault
	primaryCtx, stopPrimary := context.WithTimeout(ctx, 400*time.Millisecond)
	conn, err := created.DialParallelInterface(primaryCtx, "tcp", destination, &primaryOnly, primary, nil,
		time.Second)
	stopPrimary()
	require.Error(t, err, "the primary interface cannot reach the fallback peer")
	require.Nil(t, conn)
	require.Equal(t, int32(1), sockets.Swap(0), "the failed attempt is one socket")
	t.Logf("primary-only: ds05p -> %s failed: %v", destination, err)

	strategy := C.NetworkStrategyFallback
	conn, err = created.DialParallelInterface(ctx, "tcp", destination, &strategy, primary, fallback,
		75*time.Millisecond)
	require.NoError(t, err, "the fallback interface reaches the listener")
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(2*time.Second)))

	raw, err := conn.(syscall.Conn).SyscallConn()
	require.NoError(t, err)
	var device string
	var socketErr error
	require.NoError(t, raw.Control(func(fd uintptr) {
		device, socketErr = unix.GetsockoptString(int(fd), unix.SOL_SOCKET, unix.SO_BINDTODEVICE)
	}))
	require.NoError(t, socketErr)
	require.Equal(t, "ds05f", device,
		"the successful socket is bound to the FALLBACK device: this is the interface that carried it")
	require.Equal(t, "10.233.20.1", conn.LocalAddr().(*net.TCPAddr).IP.String(),
		"the local address is the fallback interface's address")
	body, err := io.ReadAll(conn)
	require.NoError(t, err)
	require.Equal(t, "10.233.20.1\n", string(body),
		"the peer observed the fallback address as the source")
	require.Equal(t, int32(2), sockets.Load(),
		"two sockets: the failed primary attempt and the successful fallback one, nothing more")
	t.Logf("fallback: SO_BINDTODEVICE=%s local=%s peer observed=%q sockets=%d",
		device, conn.LocalAddr(), body, sockets.Load())
}

type netnsFixtureMonitor struct{ tun.DefaultInterfaceMonitor }

func (netnsFixtureMonitor) DefaultInterface() *control.Interface { return nil }
func (netnsFixtureMonitor) MyInterfaces() []string               { return nil }

type netnsFixtureManager struct {
	adapter.NetworkManager
	interfaces []adapter.NetworkInterface
}

func (m netnsFixtureManager) NetworkInterfaces() []adapter.NetworkInterface { return m.interfaces }
func (netnsFixtureManager) InterfaceMonitor() tun.DefaultInterfaceMonitor {
	return netnsFixtureMonitor{}
}
func (netnsFixtureManager) InterfaceFinder() control.InterfaceFinder {
	return control.NewDefaultInterfaceFinder()
}
func (netnsFixtureManager) DefaultOptions() adapter.NetworkOptions   { return adapter.NetworkOptions{} }
func (netnsFixtureManager) AutoDetectInterface() bool                { return false }
func (netnsFixtureManager) AutoRedirectOutputMarkFunc() control.Func { return nil }
func (netnsFixtureManager) NetworkEnvironment() uint64               { return 1 }

func netnsFixtureInterface(t *testing.T, name, address string, kind C.InterfaceType) adapter.NetworkInterface {
	t.Helper()
	iface, err := net.InterfaceByName(name)
	require.NoError(t, err, "the fixture's interface %s must exist: run the script that creates it", name)
	return adapter.NetworkInterface{
		Interface: control.Interface{
			Index: iface.Index, Name: iface.Name, MTU: iface.MTU, Flags: iface.Flags,
			Addresses: []netip.Prefix{netip.MustParsePrefix(address)},
		},
		Type: kind,
	}
}
