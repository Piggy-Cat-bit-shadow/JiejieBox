//go:build linux || darwin

package libbox

// Real-descriptor half of HK-P2-01: the seam tests in handover_ownership_test.go prove which
// descriptor the code closes; these prove it on a real process descriptor table, with real dup,
// real close, and a real descriptor count. The failure case is injected at the device constructor,
// which is the controllable Darwin failure (both configurations refused) without a Darwin utun.
//
// Linux reads /proc/self/fd, Darwin /dev/fd. Where neither exists the count assertion is skipped
// by countOpenDescriptors; the per-descriptor F_GETFD assertions still run.
//
// Darwin recheck (from a macOS host, after the pin is consumed):
//
//	GOOS=darwin go test -count=1 -v -run 'Handover|HandedOver' ./experimental/libbox/
//
// The Darwin-only case at the bottom uses the real socketpair probe, so it is the one that runs
// the production classification end to end.

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"

	tun "github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// descriptorPair is the process-level stand-in for a handed-over descriptor: the two connected
// ends of an AF_UNIX/SOCK_DGRAM socketpair, which is also the real Darwin PacketFlow transport.
type descriptorPair struct {
	core int32
	peer int32
}

func newDescriptorPair(t *testing.T) *descriptorPair {
	t.Helper()
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	require.NoError(t, err, "socketpair")
	pair := &descriptorPair{core: int32(fds[0]), peer: int32(fds[1])}
	t.Cleanup(func() {
		_ = unix.Close(fds[0])
		_ = unix.Close(fds[1])
	})
	return pair
}

// bothOpen asserts the platform's own descriptors were not touched by the handover.
func (p *descriptorPair) bothOpen(t *testing.T) {
	t.Helper()
	require.True(t, descriptorOpen(int(p.core)), "the platform's own descriptor must stay open")
	require.True(t, descriptorOpen(int(p.peer)), "the platform's peer must stay open")
}

func descriptorOpen(fd int) bool {
	_, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	return err == nil
}

// countOpenDescriptors counts the descriptors the process has open. os.ReadDir closes its own
// directory descriptor before returning, so two calls measured the same way are comparable.
func countOpenDescriptors(t *testing.T) int {
	t.Helper()
	for _, path := range []string{"/proc/self/fd", "/dev/fd"} {
		entries, err := os.ReadDir(path)
		if err == nil {
			return len(entries)
		}
	}
	t.Skip("neither /proc/self/fd nor /dev/fd exists: no host descriptor count is available")
	return 0
}

// requireDescriptorCount compares the current count with baseline, tolerating a descriptor that an
// unrelated background goroutine holds for a moment but not a permanent one - a leaked duplicate
// stays open for the process's lifetime.
func requireDescriptorCount(t *testing.T, baseline int, message string) {
	t.Helper()
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		observed := countOpenDescriptors(t)
		if observed == baseline {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %d descriptors open, baseline %d", message, observed, baseline)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// realDescriptorRecorder observes the real descriptor operations the code under test performs.
type realDescriptorRecorder struct {
	access     sync.Mutex
	dupCalls   int
	duplicates []int
	closes     []int
}

func (r *realDescriptorRecorder) recordDup(fd int) {
	r.access.Lock()
	defer r.access.Unlock()
	r.dupCalls++
	r.duplicates = append(r.duplicates, fd)
}

func (r *realDescriptorRecorder) recordClose(fd int) {
	r.access.Lock()
	defer r.access.Unlock()
	r.closes = append(r.closes, fd)
}

func (r *realDescriptorRecorder) duplicateCount() int {
	r.access.Lock()
	defer r.access.Unlock()
	return r.dupCalls
}

func (r *realDescriptorRecorder) lastDuplicate(t *testing.T) int {
	t.Helper()
	r.access.Lock()
	defer r.access.Unlock()
	require.NotEmpty(t, r.duplicates, "the handover did not duplicate the descriptor")
	return r.duplicates[len(r.duplicates)-1]
}

// installRealDescriptorSeams routes dup and close to the real syscalls and restores the seams
// afterwards. forcePacketFlow forces the classification for the host (no utun is available);
// leaving it false keeps the real platform probe, which is what the Darwin case needs.
func installRealDescriptorSeams(t *testing.T, forcePacketFlow bool) *realDescriptorRecorder {
	t.Helper()
	previousDup := dupTunDescriptor
	previousClose := closeTunDescriptor
	previousProbe := packetFlowDescriptorProbe
	previousBuilder := packetFlowDeviceBuilder
	previousTunBuilder := tunDeviceBuilder
	t.Cleanup(func() {
		dupTunDescriptor = previousDup
		closeTunDescriptor = previousClose
		packetFlowDescriptorProbe = previousProbe
		packetFlowDeviceBuilder = previousBuilder
		tunDeviceBuilder = previousTunBuilder
	})
	recorder := &realDescriptorRecorder{}
	dupTunDescriptor = func(fd int) (int, error) {
		duplicate, err := unix.Dup(fd)
		if err == nil {
			recorder.recordDup(duplicate)
		}
		return duplicate, err
	}
	closeTunDescriptor = func(fd int) error {
		recorder.recordClose(fd)
		return unix.Close(fd)
	}
	if forcePacketFlow {
		packetFlowDescriptorProbe = func(int32) bool { return true }
	}
	packetFlowDeviceBuilder = newPacketFlowDevice
	tunDeviceBuilder = tun.New
	return recorder
}

// TestFailedHandoverKeepsTheClientDescriptorAndLeaksNothing is the HK-P2-01 acceptance case:
// repeat a failing handover and compare the descriptor count before and after each attempt; the
// platform's descriptor and its peer must stay open, and every duplicate must be closed.
func TestFailedHandoverKeepsTheClientDescriptorAndLeaksNothing(t *testing.T) {
	pair := newDescriptorPair(t)
	recorder := installRealDescriptorSeams(t, true)
	refused := errors.New("injected: handed-over descriptor configuration refused")
	tunDeviceBuilder = func(tun.Options) (tun.Tun, error) { return nil, refused }
	wrapper := &platformInterfaceWrapper{}

	baseline := countOpenDescriptors(t)
	for attempt := 1; attempt <= 3; attempt++ {
		device, err := wrapper.publishHandedOverInterface(&tun.Options{MTU: 1500}, pair.core)
		require.Error(t, err, "attempt %d", attempt)
		require.ErrorIs(t, err, refused, "attempt %d", attempt)
		require.Nil(t, device, "attempt %d", attempt)

		require.Equal(t, attempt, recorder.duplicateCount(),
			"attempt %d: every attempt duplicates the platform descriptor exactly once", attempt)
		pair.bothOpen(t)
		requireDescriptorCount(t, baseline,
			"a failed handover must not leave a duplicated descriptor open")

		duplicate := recorder.lastDuplicate(t)
		require.NotEqual(t, int(pair.core), duplicate,
			"attempt %d: the duplicate must be a different descriptor than the platform's", attempt)
		require.False(t, descriptorOpen(duplicate),
			"attempt %d: the duplicate %d is still open after the failed handover", attempt, duplicate)
	}

	wrapper.tunGeneration.access.Lock()
	published := wrapper.tunGeneration.device
	wrapper.tunGeneration.access.Unlock()
	require.Nil(t, published, "a failed handover must not publish a generation")
}

// TestSuccessfulPacketFlowHandoverClosesOnlyItsDuplicate runs the success path on real descriptors
// and a real bridge: while the device lives the duplicate is open, and closing the device releases
// the duplicate and nothing else.
func TestSuccessfulPacketFlowHandoverClosesOnlyItsDuplicate(t *testing.T) {
	pair := newDescriptorPair(t)
	installRealDescriptorSeams(t, true)
	wrapper := &platformInterfaceWrapper{}
	options := &tun.Options{MTU: 1500}

	// The classification is the thing under test, so assert it before the publish path can hide a
	// wrong branch behind a later failure: a socketpair must NOT answer as a utun (XNU routes
	// option 2 to LOCAL_PEERPID on a UNIX socket), and it must answer as a packet flow.
	//
	// Darwin only. isPacketFlowDescriptor is the Apple PacketFlow probe; on Linux the production
	// answer is a deliberate false (a handed-over descriptor is a real TUN there, not a bridge),
	// so asking the Linux build for true asserts the wrong platform's contract. The Darwin-only
	// case below exercises the real probe end to end.
	if runtime.GOOS == "darwin" {
		tunnelName, nameErr := getTunnelName(pair.core)
		require.Error(t, nameErr, "a UNIX socketpair must not answer the utun interface-name query")
		require.Empty(t, tunnelName)
		require.True(t, isPacketFlowDescriptor(pair.core),
			"the real probe must classify a connected AF_UNIX datagram socketpair as a packet flow")
	}

	baseline := countOpenDescriptors(t)
	device, err := wrapper.publishHandedOverInterface(options, pair.core)
	require.NoError(t, err)
	require.NotNil(t, device)

	duplicate := options.FileDescriptor
	require.NotEqual(t, int(pair.core), duplicate,
		"the device must be given the duplicate, never the platform's descriptor")
	require.True(t, descriptorOpen(duplicate), "the duplicate stays open while the tunnel runs")
	pair.bothOpen(t)

	require.NoError(t, device.Close())
	require.False(t, descriptorOpen(duplicate), "closing the device releases the duplicate")
	pair.bothOpen(t)
	requireDescriptorCount(t, baseline,
		"closing the bridge device must release every descriptor the handover opened")
}

// TestSuccessfulDirectHandoverClosesOnlyItsDuplicate is the same success check for the direct
// transport's builder: the copy is handed to the device, and the device's Close is the only close.
func TestSuccessfulDirectHandoverClosesOnlyItsDuplicate(t *testing.T) {
	pair := newDescriptorPair(t)
	installRealDescriptorSeams(t, false)

	baseline := countOpenDescriptors(t)
	duplicate, err := dupTunDescriptor(int(pair.core))
	require.NoError(t, err)
	require.True(t, descriptorOpen(duplicate))
	pair.bothOpen(t)

	device, err := newDirectDevice(&tun.Options{
		MTU:                       1500,
		FileDescriptor:            duplicate,
		EXP_ExternalConfiguration: true,
	})
	require.NoError(t, err)
	require.True(t, descriptorOpen(duplicate), "the device owns the duplicate until it is closed")
	pair.bothOpen(t)

	require.NoError(t, device.Close())
	require.False(t, descriptorOpen(duplicate), "closing the device releases the duplicate")
	pair.bothOpen(t)
	requireDescriptorCount(t, baseline,
		"the direct device's Close must release the duplicate and nothing else")
}

// TestDarwinSocketPairClassificationIsPacketFlow is the Darwin-only end-to-end case: a real
// AF_UNIX/SOCK_DGRAM socketpair is classified by the real probe (no seam), duplicated, handed to
// tun.New, and owned by the bridge device. It needs a macOS host; elsewhere the seam tests cover
// the same ownership rule.
func TestDarwinSocketPairClassificationIsPacketFlow(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the real socketpair probe is Darwin-only; the seam tests force the classification elsewhere")
	}
	pair := newDescriptorPair(t)
	installRealDescriptorSeams(t, false)
	wrapper := &platformInterfaceWrapper{}
	options := &tun.Options{MTU: 1500}

	// The classification is the thing under test, so assert it before the publish path can hide a
	// wrong branch behind a later failure: a socketpair must NOT answer as a utun (XNU routes
	// option 2 to LOCAL_PEERPID on a UNIX socket), and it must answer as a packet flow.
	tunnelName, nameErr := getTunnelName(pair.core)
	require.Error(t, nameErr, "a UNIX socketpair must not answer the utun interface-name query")
	require.Empty(t, tunnelName)
	require.True(t, isPacketFlowDescriptor(pair.core),
		"the real probe must classify a connected AF_UNIX datagram socketpair as a packet flow")

	baseline := countOpenDescriptors(t)
	device, err := wrapper.publishHandedOverInterface(options, pair.core)
	require.NoError(t, err)
	require.NotNil(t, device)
	require.Equal(t, "packet-flow", options.Name, "the real probe must classify the socketpair as a packet flow")

	duplicate := options.FileDescriptor
	require.NotEqual(t, int(pair.core), duplicate)
	require.True(t, descriptorOpen(duplicate))
	pair.bothOpen(t)

	require.NoError(t, device.Close())
	require.False(t, descriptorOpen(duplicate))
	pair.bothOpen(t)
	requireDescriptorCount(t, baseline,
		"the Darwin socketpair handover must release only the descriptor it duplicated")
}
