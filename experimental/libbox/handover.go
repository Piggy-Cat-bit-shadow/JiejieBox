package libbox

// External-descriptor handover (T07).
//
// # The two descriptors OpenTun can return
//
// On Apple platforms the platform interface answers OpenTun with one of two things:
//
//  1. A utun control socket. This is the direct transport: the Go stack reads and writes the
//     descriptor itself, and the descriptor is the interface (its name comes from
//     UTUN_OPT_IFNAME). A utun whose batch-sizing options are refused is NOT a reason to switch
//     transports: tun.New degrades it in place (configureHandedOver) and the engine's start path
//     reads that decision, so a configuration failure stays a configuration degradation.
//
//  2. The core end of an AF_UNIX/SOCK_DGRAM socketpair owned by a PacketFlow bridge. This is the
//     fallback for a platform that cannot hand over a utun descriptor: the platform keeps the
//     device end, pumps NEPacketTunnelFlow packets through it in the handed-over frame format
//     (4-byte family header + one IP packet per datagram), and the Go side runs the stack on a
//     MemoryTun fed by the bridge.
//
// The classification is by descriptor type, never by a failure: a utun that failed to configure
// is still a utun. That is what keeps the direct path's priority and keeps a broken descriptor
// from being silently re-routed through the bridge.
//
// # Test seams
//
// The variables below exist because the branch itself - not the Darwin syscalls under it - is
// what has to be verified on a host: the only machine this lane runs on is not a Darwin one.
// They hold the production values, and the tests swap them for the duration of a case.

import (
	tun "github.com/sagernet/sing-tun"
	E "github.com/sagernet/sing/common/exceptions"
)

// handoverMode is how a descriptor the platform returned has to be consumed.
type handoverMode uint8

const (
	// handoverUnsupported is a descriptor that is neither a utun control socket nor a
	// packet-flow transport: startup must fail with the name probe's error.
	handoverUnsupported handoverMode = iota
	// handoverDirect is a utun control socket: the Go stack reads it directly.
	handoverDirect
	// handoverPacketFlow is the AF_UNIX/SOCK_DGRAM socketpair of a PacketFlow bridge: the Go
	// stack runs on a MemoryTun and the bridge moves frames.
	handoverPacketFlow
)

// classifyHandover decides the transport from the two facts OpenInterface can observe: whether
// the descriptor answers as a utun control socket, and whether it looks like a connected
// datagram socketpair. The order matters - a name means a utun, and only a descriptor that is
// not a utun may be a packet flow.
func classifyHandover(nameErr error, packetFlowDescriptor bool) handoverMode {
	if nameErr == nil {
		return handoverDirect
	}
	if packetFlowDescriptor {
		return handoverPacketFlow
	}
	return handoverUnsupported
}

var (
	// dupTunDescriptor duplicates the platform's descriptor, so libbox owns a copy and the
	// platform's own descriptor lifetime is unchanged. It is a variable only so a host test can
	// exercise the handover branch with a synthetic descriptor.
	dupTunDescriptor = dup
	// closeTunDescriptor releases a descriptor this package duplicated when the device
	// constructor refuses it. It is a variable for the same reason as dupTunDescriptor: the
	// ownership rule is about which descriptor number gets closed, and a host test has to be
	// able to observe the call.
	closeTunDescriptor = closeDescriptor
	// packetFlowDescriptorProbe is the platform probe for the socketpair. The Darwin
	// implementation looks at the socket type and peer; every other platform says no.
	packetFlowDescriptorProbe = isPacketFlowDescriptor
	// packetFlowDeviceBuilder builds the bridge device. The host test replaces it with a bridge
	// over a fake flow; production uses newPacketFlowDevice.
	packetFlowDeviceBuilder = newPacketFlowDevice
	// tunDeviceBuilder is the device constructor. It owns options.FileDescriptor when it returns
	// a device, and it does NOT close a handed-over descriptor when it refuses one: the Darwin
	// external-descriptor branch returns the configuration error before the descriptor is
	// wrapped (tun_darwin.go New). The duplicate is therefore still this package's to close on
	// that error path (newDirectDevice, newPacketFlowDevice). A variable so a host test can
	// inject exactly that refusal without a Darwin utun.
	tunDeviceBuilder = func(options tun.Options) (tun.Tun, error) {
		// tun.New returns the platform's concrete device type (WinTun on Windows, Tun elsewhere);
		// the wrapper keeps the seam one type on every platform.
		return tun.New(options)
	}
)

// newPacketFlowDevice builds the MemoryTun-backed device for a handed-over packet-flow
// descriptor.
//
// The descriptor is first wrapped in the ordinary tun device constructor, on purpose: that is the
// path that applies the external-descriptor configuration rule (C1) and owns the descriptor, so
// closing this device releases the descriptor exactly once. The device is only a transport holder
// here - the stack runs on the bridge's MemoryTun - so it is created with
// EXP_ExternalConfiguration: the platform has already configured the interface through
// NEPacketTunnelNetworkSettings, and a holder must not touch routes or the DNS cache on close.
//
// # Descriptor ownership (HK-P2-01)
//
// options.FileDescriptor is the duplicate publishHandedOverInterface made, never the descriptor
// the platform returned. This function owns that duplicate on both outcomes:
//
//   - if the device constructor refuses it, the constructor has not closed anything, so the
//     duplicate is closed here;
//   - if the holder device exists but the bridge cannot be built, closing the holder is what
//     releases the duplicate - it owns it from that point - so the number is not closed directly;
//   - on success the bridge owns the holder, and closing the returned device closes the duplicate
//     exactly once.
//
// The publisher must not close the duplicate after calling this builder: the bridge-failure path
// has already released it, and a second close of the same number could release an unrelated
// descriptor once the number is reused.
func newPacketFlowDevice(options *tun.Options, handler tun.TunFailureHandler) (tun.Tun, error) {
	descriptorOptions := *options
	descriptorOptions.EXP_ExternalConfiguration = true
	descriptor, err := tunDeviceBuilder(descriptorOptions)
	if err != nil {
		// The constructor refused the descriptor before taking it over: the duplicate is still
		// this package's to release.
		_ = closeTunDescriptor(descriptorOptions.FileDescriptor)
		return nil, E.Cause(err, "open handed-over packet flow descriptor")
	}
	bridge, err := tun.NewPacketFlowBridge(tun.NewTunPacketFlow(descriptor), tun.PacketFlowBridgeOptions{
		MTU:            int(options.MTU),
		Logger:         options.Logger,
		FailureHandler: handler,
	})
	if err != nil {
		// The holder device owns the duplicate: close it, which releases the descriptor exactly
		// once, instead of closing the raw number here.
		_ = descriptor.Close()
		return nil, E.Cause(err, "create packet flow bridge")
	}
	return bridge.Tun(), nil
}

// newDirectDevice builds the device for a handed-over utun control socket.
//
// # Descriptor ownership (HK-P2-01)
//
// options.FileDescriptor is the duplicate publishHandedOverInterface made, never the descriptor
// the platform returned. The constructor owns it on success; on failure this function has already
// closed it. The constructor deliberately does not close a handed-over descriptor when it refuses
// it - the external-descriptor configuration error is returned before the descriptor is wrapped
// in an os.File (tun_darwin.go New) - so without this close every failed startup would leak one
// descriptor. The platform's own descriptor is never passed to this function and cannot be the one
// released.
func newDirectDevice(options *tun.Options) (tun.Tun, error) {
	device, err := tunDeviceBuilder(*options)
	if err != nil {
		_ = closeTunDescriptor(options.FileDescriptor)
		return nil, err
	}
	return device, nil
}
