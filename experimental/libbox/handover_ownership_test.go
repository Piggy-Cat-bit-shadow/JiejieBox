package libbox

// HK-P2-01: who closes the duplicated descriptor of a handed-over interface.
//
// publishHandedOverInterface duplicates the platform's descriptor and hands the duplicate to a
// device constructor. The constructor owns the duplicate from that point on. These tests pin the
// half of that rule that was missing until HK-P2-01 - a constructor that refuses the descriptor
// must not leak the duplicate - and they pin the other half so a later change cannot over-correct:
// a device that was built owns the duplicate, and for the packet-flow transport the holder device
// is what closes it. The publisher must never close the number a second time: the same number can
// already belong to an unrelated descriptor once it is reused.
//
// The tests drive the real code (newDirectDevice, newPacketFlowDevice, and publishHandedOverInterface
// through OpenInterface) with the descriptor seams swapped; handover_ownership_unix_test.go repeats
// the failure and success paths on real process descriptors.

import (
	"errors"
	"io"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// ownershipFakeDevice is what the injected device constructor returns. It records Close calls and
// nothing else: these tests are about which layer closes, not about what the device does.
type ownershipFakeDevice struct {
	access sync.Mutex
	closes int
}

func (d *ownershipFakeDevice) Read([]byte) (int, error)             { return 0, io.EOF }
func (d *ownershipFakeDevice) Write([]byte) (int, error)            { return 0, io.EOF }
func (d *ownershipFakeDevice) Name() (string, error)                { return "fake-tun", nil }
func (d *ownershipFakeDevice) Start() error                         { return nil }
func (d *ownershipFakeDevice) UpdateRouteOptions(tun.Options) error { return nil }

func (d *ownershipFakeDevice) Close() error {
	d.access.Lock()
	defer d.access.Unlock()
	d.closes++
	return nil
}

func (d *ownershipFakeDevice) closeCount() int {
	d.access.Lock()
	defer d.access.Unlock()
	return d.closes
}

// ownershipRecorder observes the descriptor calls production code makes during a case.
type ownershipRecorder struct {
	// duplicate is the number dupTunDescriptor hands out. It is deliberately not a descriptor
	// any live object holds, so a close of the wrong number is visible as a recorded value.
	duplicate int
	dupErr    error
	dupCalls  int
	// closed records every descriptor closeTunDescriptor was asked to close.
	closed []int
	// buildFDs records the descriptor each device constructor was handed.
	buildFDs   []int
	buildCalls int
	buildErr   error
	// device is what the injected constructor returns when buildErr is nil.
	device tun.Tun
}

// installOwnershipSeams replaces all descriptor seams for one case and restores them afterwards.
// packetFlow forces the classification, because the host has neither a utun nor - off Darwin - the
// real socketpair probe.
func installOwnershipSeams(t *testing.T, packetFlow bool, recorder *ownershipRecorder) {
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
	packetFlowDescriptorProbe = func(int32) bool { return packetFlow }
	dupTunDescriptor = func(int) (int, error) {
		recorder.dupCalls++
		if recorder.dupErr != nil {
			return 0, recorder.dupErr
		}
		return recorder.duplicate, nil
	}
	closeTunDescriptor = func(fd int) error {
		recorder.closed = append(recorder.closed, fd)
		return nil
	}
	packetFlowDeviceBuilder = newPacketFlowDevice
	tunDeviceBuilder = func(options tun.Options) (tun.Tun, error) {
		recorder.buildCalls++
		recorder.buildFDs = append(recorder.buildFDs, options.FileDescriptor)
		if recorder.buildErr != nil {
			return nil, recorder.buildErr
		}
		return recorder.device, nil
	}
}

// TestPacketFlowConstructorFailureClosesTheDuplicate is the HK-P2-01 failure case through the
// production entry: a packet-flow descriptor the device constructor refuses must not leak the
// duplicate, and the platform's descriptor must be left alone.
func TestPacketFlowConstructorFailureClosesTheDuplicate(t *testing.T) {
	buildErr := errors.New("injected: handed-over descriptor configuration refused")
	recorder := &ownershipRecorder{duplicate: 4242, buildErr: buildErr}
	installOwnershipSeams(t, true, recorder)
	platform := &handoverTestPlatform{fd: 77}
	wrapper := &platformInterfaceWrapper{iif: platform}

	device, err := wrapper.OpenInterface(&tun.Options{MTU: 1500}, option.TunPlatformOptions{})
	require.Error(t, err, "a refused descriptor must fail the startup")
	require.Nil(t, device, "no device exists when the constructor refuses the descriptor")
	require.ErrorIs(t, err, buildErr, "the constructor's error must reach the caller")
	require.Equal(t, 1, recorder.dupCalls, "the platform descriptor is duplicated once")
	require.Equal(t, []int{4242}, recorder.buildFDs,
		"the constructor must be handed the duplicate, not the platform's descriptor")
	require.Equal(t, []int{4242}, recorder.closed,
		"the duplicate must be closed exactly once when the constructor refuses it")
	require.NotContains(t, recorder.closed, 77, "the platform's own descriptor must never be closed")

	wrapper.tunGeneration.access.Lock()
	published := wrapper.tunGeneration.device
	wrapper.tunGeneration.access.Unlock()
	require.Nil(t, published, "a failed handover must not publish a generation")
}

// TestDirectConstructorFailureClosesTheDuplicate is the same failure on the shared error boundary
// of the direct utun transport: it is the same dup-then-construct shape, so it must close its copy
// the same way.
func TestDirectConstructorFailureClosesTheDuplicate(t *testing.T) {
	buildErr := errors.New("injected: handed-over utun configuration refused")
	recorder := &ownershipRecorder{duplicate: 4242, buildErr: buildErr}
	installOwnershipSeams(t, false, recorder)

	device, err := newDirectDevice(&tun.Options{MTU: 1500, FileDescriptor: 4242})
	require.Error(t, err)
	require.ErrorIs(t, err, buildErr)
	require.Nil(t, device)
	require.Equal(t, []int{4242}, recorder.buildFDs)
	require.Equal(t, []int{4242}, recorder.closed,
		"the direct transport's duplicate must be closed when tun.New refuses it")
}

// TestDirectSuccessHandsTheDuplicateToTheDevice is the success half of the direct transport: a
// built device owns the duplicate, so nothing closes it early and the descriptor stays available
// to the device's Close.
func TestDirectSuccessHandsTheDuplicateToTheDevice(t *testing.T) {
	fake := &ownershipFakeDevice{}
	recorder := &ownershipRecorder{duplicate: 4242, device: fake}
	installOwnershipSeams(t, false, recorder)

	device, err := newDirectDevice(&tun.Options{MTU: 1500, FileDescriptor: 4242})
	require.NoError(t, err)
	require.True(t, device == tun.Tun(fake), "the constructor's device is what the caller gets")
	require.Empty(t, recorder.closed,
		"a built device owns the duplicate; nothing may close it before the device does")
	require.NoError(t, device.Close())
	require.Equal(t, 1, fake.closeCount(), "closing the device is what releases the duplicate")
}

// TestPacketFlowBridgeFailureClosesTheHolderOnce pins the branch that makes a publisher-side close
// unsafe: once the holder device exists, the duplicate belongs to the holder. A bridge that cannot
// be built must close the holder - and therefore the duplicate - exactly once, not also close the
// raw number.
func TestPacketFlowBridgeFailureClosesTheHolderOnce(t *testing.T) {
	holder := &ownershipFakeDevice{}
	recorder := &ownershipRecorder{duplicate: 4242, device: holder}
	installOwnershipSeams(t, true, recorder)

	// MTU 0 is refused by NewPacketFlowBridge after the holder device exists: the controllable
	// failure between "the descriptor was accepted" and "the bridge exists".
	device, err := newPacketFlowDevice(&tun.Options{MTU: 0}, nil)
	require.Error(t, err)
	require.Nil(t, device)
	require.Equal(t, 1, holder.closeCount(),
		"the holder device owns the duplicate and must be closed once when the bridge cannot be built")
	require.Empty(t, recorder.closed,
		"the publisher must not close the duplicate again after the holder's Close already released it")
}

// TestPacketFlowSuccessClosesTheDuplicateThroughTheBridge is the packet-flow success half: closing
// the returned bridge device is what closes the holder, and the publisher never closes the raw
// number itself.
func TestPacketFlowSuccessClosesTheDuplicateThroughTheBridge(t *testing.T) {
	holder := &ownershipFakeDevice{}
	recorder := &ownershipRecorder{duplicate: 4242, device: holder}
	installOwnershipSeams(t, true, recorder)

	device, err := newPacketFlowDevice(&tun.Options{MTU: 1500}, nil)
	require.NoError(t, err)
	require.NotNil(t, device)
	require.Empty(t, recorder.closed, "the bridge owns the duplicate from construction on")

	require.NoError(t, device.Close())
	require.Equal(t, 1, holder.closeCount(),
		"closing the bridge device closes the holder, which is the duplicate's owner")
	require.Empty(t, recorder.closed,
		"the bridge release must not be followed by a second close of the same number")
}

// TestDuplicateFailureClosesNothing: when the dup itself fails there is no duplicate, so nothing
// may be closed - least of all the platform's descriptor.
func TestDuplicateFailureClosesNothing(t *testing.T) {
	dupErr := errors.New("injected: dup failed")
	recorder := &ownershipRecorder{dupErr: dupErr}
	installOwnershipSeams(t, true, recorder)
	wrapper := &platformInterfaceWrapper{}

	device, err := wrapper.publishHandedOverInterface(&tun.Options{MTU: 1500}, 77)
	require.Error(t, err)
	require.ErrorIs(t, err, dupErr)
	require.Nil(t, device)
	require.Zero(t, recorder.buildCalls)
	require.Empty(t, recorder.buildFDs, "no constructor runs without a duplicate")
	require.Empty(t, recorder.closed, "nothing was duplicated, so nothing may be closed")
}
