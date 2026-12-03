package libbox

// The external-descriptor handover contract (T07).
//
// OpenTun can answer with a utun control socket (read directly by the Go stack) or with the
// socketpair of a PacketFlow bridge (the stack runs on a MemoryTun fed by the bridge). These
// tests pin the decision, the generation the bridge device is published as, and that a bridge
// failure reaches the T03 reporter exactly once with the published token.
//
// The branch is exercised on a host through the seams in handover.go, with a fake flow in place
// of the platform transport: the Darwin probe underneath is not reproducible here, and the fork
// owns the transport's contract tests.

import (
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
)

type handoverTestPlatform struct {
	PlatformInterface
	fd         int32
	openErr    error
	registered []string
}

func (p *handoverTestPlatform) OpenTun(TunOptions) (int32, error) {
	if p.openErr != nil {
		return -1, p.openErr
	}
	return p.fd, nil
}

func (p *handoverTestPlatform) RegisterMyInterface(name string) {
	p.registered = append(p.registered, name)
}

func TestClassifyHandover(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		nameErr     error
		packetFlow  bool
		want        handoverMode
		description string
	}{
		{"utun name", nil, false, handoverDirect, "a named descriptor is a utun, whatever else it looks like"},
		{"utun name wins over probe", nil, true, handoverDirect, "the name probe is authoritative"},
		{"socketpair", errors.New("invalid argument"), true, handoverPacketFlow, "no utun name plus a datagram socketpair"},
		{"broken descriptor", errors.New("invalid argument"), false, handoverUnsupported, "no utun name and no packet flow"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if got := classifyHandover(testCase.nameErr, testCase.packetFlow); got != testCase.want {
				t.Fatalf("classifyHandover = %d, want %d (%s)", got, testCase.want, testCase.description)
			}
		})
	}
}

// handoverFakePacketFlow is the fake platform transport: it blocks until the test fails it, then
// returns the failure to the bridge.
type handoverFakePacketFlow struct {
	access      sync.Mutex
	readSignal  chan struct{}
	failOnce    sync.Once
	readErr     error
	closeOnce   sync.Once
	closeSignal chan struct{}
	closeCalls  int
}

func newHandoverFakePacketFlow() *handoverFakePacketFlow {
	return &handoverFakePacketFlow{
		readSignal:  make(chan struct{}),
		closeSignal: make(chan struct{}),
	}
}

func (f *handoverFakePacketFlow) ReadPackets([][]byte) (int, error) {
	select {
	case <-f.readSignal:
		f.access.Lock()
		err := f.readErr
		f.access.Unlock()
		return 0, err
	case <-f.closeSignal:
		return 0, io.EOF
	}
}

func (f *handoverFakePacketFlow) WritePackets(frames [][]byte) (int, error) {
	return len(frames), nil
}

func (f *handoverFakePacketFlow) Close() error {
	f.closeOnce.Do(func() {
		f.access.Lock()
		f.closeCalls++
		f.access.Unlock()
		close(f.closeSignal)
	})
	return nil
}

func (f *handoverFakePacketFlow) fail(err error) {
	f.failOnce.Do(func() {
		f.access.Lock()
		f.readErr = err
		f.access.Unlock()
		close(f.readSignal)
	})
}

func (f *handoverFakePacketFlow) closeCount() int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.closeCalls
}

// installHandoverSeams replaces the three platform-dependent steps for the duration of a test and
// restores them afterwards.
func installHandoverSeams(t *testing.T, packetFlow bool, builder func(*tun.Options, tun.TunFailureHandler) (tun.Tun, error)) *int32 {
	t.Helper()
	previousProbe := packetFlowDescriptorProbe
	previousDup := dupTunDescriptor
	previousBuilder := packetFlowDeviceBuilder
	t.Cleanup(func() {
		packetFlowDescriptorProbe = previousProbe
		dupTunDescriptor = previousDup
		packetFlowDeviceBuilder = previousBuilder
	})
	packetFlowDescriptorProbe = func(int32) bool { return packetFlow }
	dupCalls := new(int32)
	dupTunDescriptor = func(fd int) (int, error) {
		*dupCalls++
		return 4242, nil
	}
	if builder != nil {
		packetFlowDeviceBuilder = builder
	}
	return dupCalls
}

// TestOpenInterfacePacketFlowPublishesTheBridgeGeneration is the wiring claim: the device the
// platform stack will run on is the bridge's MemoryTun, published as the current generation, and
// the bridge's terminal failure arrives at the T03 reporter once with that same token.
func TestOpenInterfacePacketFlowPublishesTheBridgeGeneration(t *testing.T) {
	flow := newHandoverFakePacketFlow()
	builderCalls := 0
	dupCalls := installHandoverSeams(t, true, func(options *tun.Options, handler tun.TunFailureHandler) (tun.Tun, error) {
		builderCalls++
		bridge, err := tun.NewPacketFlowBridge(flow, tun.PacketFlowBridgeOptions{
			MTU:            int(options.MTU),
			BatchSize:      8,
			FailureHandler: handler,
			ReadRetries:    3,
			RetryInitial:   time.Millisecond,
			RetryMax:       4 * time.Millisecond,
		})
		if err != nil {
			return nil, err
		}
		if err := bridge.Start(); err != nil {
			return nil, err
		}
		return bridge.Tun(), nil
	})

	platform := &handoverTestPlatform{fd: 7}
	wrapper := &platformInterfaceWrapper{iif: platform}
	reporter := &recordingTunFailureReporter{}
	wrapper.setTunFailureReporter(reporter)

	options := &tun.Options{MTU: 1500}
	device, err := wrapper.OpenInterface(options, option.TunPlatformOptions{})
	if err != nil {
		t.Fatalf("OpenInterface on a packet-flow descriptor: %v", err)
	}
	if device == nil {
		t.Fatal("OpenInterface returned no device")
	}
	if builderCalls != 1 {
		t.Fatalf("the packet-flow builder ran %d times, want 1", builderCalls)
	}
	if *dupCalls != 1 {
		t.Fatalf("the descriptor was duplicated %d times, want 1", *dupCalls)
	}
	if options.FileDescriptor != 4242 {
		t.Fatalf("options.FileDescriptor = %d, want the duplicate 4242", options.FileDescriptor)
	}
	if options.Name != "packet-flow" {
		t.Fatalf("options.Name = %q, want the packet-flow log label", options.Name)
	}
	if len(platform.registered) != 0 {
		t.Fatalf("the packet-flow device registered a utun name: %v", platform.registered)
	}
	wrapper.tunGeneration.access.Lock()
	published := wrapper.tunGeneration.device
	wrapper.tunGeneration.access.Unlock()
	if published != device {
		t.Fatal("OpenInterface published a different device than it returned")
	}

	// The bridge's terminal failure is the T03 path, bound to the published device.
	flow.fail(errors.New("packet flow: simulated transport failure"))
	deadline := time.Now().Add(2 * time.Second)
	for reporter.count() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the bridge failure did not reach the platform reporter")
		}
		time.Sleep(time.Millisecond)
	}
	reasons := reporter.snapshot()
	if len(reasons) != 1 {
		t.Fatalf("%d reports reached the platform, want 1", len(reasons))
	}
	// The reason is the bridge's cause chain: the operation and the underlying transport error,
	// which is what the platform shows as the tunnel's error text.
	if !strings.Contains(reasons[0], "packet flow: read") || !strings.Contains(reasons[0], "simulated transport failure") {
		t.Fatalf("the reason does not carry the operation and the cause: %q", reasons[0])
	}
	// The bridge reports once, and the generation claim drops anything later for the same
	// generation.
	wrapper.reportTunFailure(device, errors.New("duplicate bridge failure"))
	if count := reporter.count(); count != 1 {
		t.Fatalf("%d reports after a duplicate, want 1", count)
	}
	if flow.closeCount() != 1 {
		t.Fatalf("the bridge closed the transport %d times, want 1", flow.closeCount())
	}
}

// TestOpenInterfaceUnsupportedDescriptorFails: a descriptor that is neither a utun nor a packet
// flow fails startup with the name probe's error, before it is duplicated or handed to any device.
func TestOpenInterfaceUnsupportedDescriptorFails(t *testing.T) {
	dupCalls := installHandoverSeams(t, false, nil)
	platform := &handoverTestPlatform{fd: 7}
	wrapper := &platformInterfaceWrapper{iif: platform}
	_, err := wrapper.OpenInterface(&tun.Options{MTU: 1500}, option.TunPlatformOptions{})
	if err == nil {
		t.Fatal("OpenInterface accepted a descriptor that is neither a utun nor a packet flow")
	}
	if *dupCalls != 0 {
		t.Fatalf("the descriptor was duplicated %d times before the classification failed", *dupCalls)
	}
}

// TestOpenInterfaceOpenTunErrorIsReturned: the platform's own OpenTun failure is not reclassified.
func TestOpenInterfaceOpenTunErrorIsReturned(t *testing.T) {
	openErr := errors.New("no packet flow available")
	platform := &handoverTestPlatform{fd: 7, openErr: openErr}
	wrapper := &platformInterfaceWrapper{iif: platform}
	_, err := wrapper.OpenInterface(&tun.Options{MTU: 1500}, option.TunPlatformOptions{})
	if !errors.Is(err, openErr) {
		t.Fatalf("error = %v, want the platform's OpenTun error", err)
	}
}
