package libbox

import C "github.com/sagernet/sing-box/constant"

type PlatformInterface interface {
	LocalDNSTransport() LocalDNSTransport
	UsePlatformAutoDetectInterfaceControl() bool
	AutoDetectInterfaceControl(fd int32) error
	OpenTun(options TunOptions) (int32, error)
	FindConnectionOwner(ipProtocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32) (ConnectionOwner, error)
	StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error
	CloseDefaultInterfaceMonitor(listener InterfaceUpdateListener) error
	GetInterfaces() ([]NetworkInterface, error)
	UnderNetworkExtension() bool
	UnderAppStore() bool
	IncludeAllNetworks() bool
	ReadWIFIState() WIFIState
	ClearDNSCache()
	SendNotification(notification Notification) error
	CancelNotification(identifier string, typeID int32) error
	StartNeighborMonitor(listener NeighborUpdateListener) error
	CloseNeighborMonitor(listener NeighborUpdateListener) error
	RegisterMyInterface(name string)
	UsePlatformShell() bool
	CheckPlatformShell() error
	OpenShellSession(user PlatformUser, command string, environ []string, term string, rows int32, cols int32) (ShellSession, error)
	LookupUser(username string) (PlatformUser, error)
	LookupSFTPServer() (string, error)
	ReadSystemSSHHostKey() (string, error)
	TailscaleHostname() string
	UsePlatformBridge() bool
	CreateBridge(options BridgeOptions) (BridgeSession, error)
	UsePlatformAutoRedirect() bool
	CreateAutoRedirect(options []byte, handler AutoRedirectHandler) (AutoRedirectSession, error)
}

// PlatformAutoRedirectPreparer is the explicit Android Root preparation path.
//
// # Why this is not a PlatformInterface method
//
// PlatformInterface is what every client conformance implements: adding a required method would
// make an old client unable to build or run against a new core, and the ABI guard exists precisely
// because such a break ships as a runtime failure. Like TunFailureReporter, this is a separate
// optional interface that a bound client attaches with
// CommandServer.SetPlatformAutoRedirectPreparer - gomobile cannot surface a conformance the client
// added to the object it already passes as PlatformInterface.
//
// The return value is the closed vocabulary the daemon reports to the user:
//
//	0 ready
//	1 no Root service on this device
//	2 the authorization was refused
//	3 timed out waiting for authorization or the Root service
//	4 the Root service disconnected
//	5 could not confirm the authorization state
//
// A negative value (or an error) means the preparation itself failed. The kernel maps the value to
// a user-facing error and never treats a non-ready result as a running capability.
type PlatformAutoRedirectPreparer interface {
	PrepareAutoRedirect() (int32, error)
}

// TunFailureReporter is the optional tunnel-failure half of the platform interface.
//
// # Why this is not a PlatformInterface method
//
// PlatformInterface is what every client conformance implements: adding a required method
// there would make an old client unable to build or run against a new core, and the ABI
// guard (scripts/ci/check-libbox-abi.sh) exists precisely because such a break ships as a
// runtime failure, not a compile failure. So the failure callback is its own interface and a
// platform that does not implement it keeps the historical behaviour: the engine exit is
// logged and nothing asks the tunnel session to end.
//
// # How a platform attaches it
//
// A Go embedder that already implements this interface on the value it passes as the
// platform interface is picked up by NewCommandServer. A bound client (Swift, Kotlin) must
// hand it over explicitly with CommandServer.SetTunFailureReporter, because gomobile
// materializes one proxy type per interface the platform object is passed as: a type
// assertion from the PlatformInterface value cannot see a conformance the client added, and
// relying on the assertion alone would leave the callback silently unwired.
//
// # The generation contract of the callback
//
// A TUN stack is one tunnel generation. libbox allocates the generation in OpenInterface (the
// device it just built is the generation's identity) and calls ReportTunFailure at most once per
// generation. The generation is current while the Box that opened it is still the one serving: a
// stop retires it, and a replacement publishes its own device, which is what makes the old one a
// late report. A configuration apply that keeps the running Box (`unchanged`/`applied_live`, or a
// failure that retained it) keeps the generation, including its consumed report.
//
//   - a report from a device that is not the current generation's device is a late report
//     from a replaced tunnel and is dropped;
//   - a report from a device whose Box a rebuild already closed is dropped the same way;
//   - the second report of the current generation is dropped;
//   - an orderly stop or replacement produces no report at all (the Go stack suppresses a
//     report once it is closed, and libbox retires the generation before it asks the service to
//     close).
//
// ReportTunFailure runs on the goroutine that observed the engine exit and must not block.
// The reason is non-empty and carries the underlying cause (for example "go: engine read:
// input/output error"); the platform decides how to end the session, normally
// cancelTunnelWithError on Apple. The core never restarts the tunnel on its own: the next
// start is the platform's on-demand policy.
type TunFailureReporter interface {
	ReportTunFailure(reason string)
}

// TunFailureGenerationReporter is the generation-carrying form of TunFailureReporter (T03-R3).
//
// A bound client that can use it should. The reason alone cannot tell a report that was claimed
// for the tunnel a rebuild just replaced from one claimed for the tunnel that replaced it: the
// claim releases the generation lock before the reporter runs, so the callback can be delayed past
// `publish`. The generation parameter is the number claim accepted - the same number
// CommandServer.CurrentTunnelGeneration reports - so the platform can drop a callback whose
// generation is not the one it is running now. That matters because the platform resets its
// "already reported" entitlement when it reopens the TUN: a stale callback must not consume the
// replacement's one report.
//
// The contract of the old interface still applies: one call per generation, no call for an
// orderly close or a replaced generation, and the callback runs on the goroutine that observed the
// engine exit and must not block. When both reporters are attached, this one is used.
type TunFailureGenerationReporter interface {
	ReportTunFailure(generation int64, reason string)
}

// IOSMemoryFuseReporter is the optional iOS-only physical-footprint fuse bridge.
// It is deliberately distinct from the tun-failure interfaces. Bind receives
// the one published tunnel generation Go snapshotted before sampling; zero
// explicitly unbinds. Report carries that same bound generation and raw bytes
// and returns true only after the host terminal gate has durably accepted the
// event. Returning false is a rejection (for example Swift unbundled before an
// apply); the wrapper retains that terminal event for the same live tunnel and
// retries it after a retained apply rebinds, never for a replacement/stop.
// Both methods are on this one interface so a generated host proxy cannot
// satisfy reporting while silently lacking the bind callback.
//
// Both callbacks are synchronous and serialized with tunnel publication and
// each other. They must not reenter reporter registration, Bind/Report, apply
// or tunnel publish/invalidate on the same wrapper: those mutating entry points
// take the same non-reentrant serialization and would deadlock. Host callbacks
// should record/forward the values and return; CanReportIOSMemoryFuse is a
// read-only query that does not take the callback serialization.
type IOSMemoryFuseReporter interface {
	BindIOSMemoryFuseGeneration(generation int64)
	ReportIOSMemoryFuse(generation int64, footprintBytes int64) bool
}

type AutoRedirectHandler interface {
	JudgeFlowFileDescriptor() (int32, error)
	RedirectListenerFileDescriptor() (int32, error)
	RouteAddressSetFileDescriptor() (int32, error)
	WriteLog(level int32, message string)
}

// AutoRedirectPacketHandler is an optional extension of AutoRedirectHandler.
// Older platform clients implement only AutoRedirectHandler; absence of this
// capability must fall back to starting without the IPv6 DNS packet relay.
type AutoRedirectPacketHandler interface {
	RedirectPacketFileDescriptor() (int32, error)
}

// AutoRedirectHandlerWithPacket is the complete callback surface for a bound
// platform that can provide the IPv6 DNS packet relay descriptor. It composes
// the legacy handler with the existing optional capability, giving a binding
// generator one interface from which both the legacy methods and the packet
// method are available. The legacy AutoRedirectHandler remains unchanged.
type AutoRedirectHandlerWithPacket interface {
	AutoRedirectHandler
	AutoRedirectPacketHandler
}

// PlatformAutoRedirectPacketHandler is the optional platform-side counterpart.
// A client that implements it receives the complete callback through
// CreateAutoRedirectWithPacket instead of the legacy CreateAutoRedirect. It is
// attached explicitly with CommandServer.SetPlatformAutoRedirectPacketHandler
// (or detected on a Go platform value), following the same binding rule as
// PlatformAutoRedirectPreparer: gomobile/sing-ffi cannot surface an extra
// conformance added to the object already passed as PlatformInterface, so the
// bound client must pass this interface explicitly.
//
// Clients that do not implement or attach it keep using the unchanged legacy
// PlatformInterface.CreateAutoRedirect and its AutoRedirectHandler argument.
type PlatformAutoRedirectPacketHandler interface {
	CreateAutoRedirectWithPacket(options []byte, handler AutoRedirectHandlerWithPacket) (AutoRedirectSession, error)
}

// PlatformShellSessionWithStderr is the optional platform-side counterpart for
// shell sessions whose stderr is separate from stdout. It returns the composed
// ShellSessionWithStderr interface instead of the legacy five-method
// ShellSession, so a binding generator exposes StderrFD to the client.
//
// A bound client attaches this interface explicitly with
// CommandServer.SetPlatformShellSessionWithStderr, because gomobile/sing-ffi
// cannot surface an extra conformance added to the object already passed as
// PlatformInterface. A Go embedder implementing it on its platform value is
// detected by NewCommandServer. Until it is attached, the unchanged legacy
// PlatformInterface.OpenShellSession is used and its sessions keep merged
// stderr behavior.
//
// For a non-PTY request (term == ""), an implementation must return a session
// whose StderrFD is non-negative: the bridge relies on this guarantee when it
// decides whether SFTP diagnostics can be forwarded without corrupting the
// protocol stream. PTY sessions may return -1 because terminal output remains
// merged.
type PlatformShellSessionWithStderr interface {
	OpenShellSessionWithStderr(user PlatformUser, command string, environ []string, term string, rows int32, cols int32) (ShellSessionWithStderr, error)
}

type AutoRedirectSession interface {
	Close() error
	UpdateRouteAddressSet() error
}

type BridgeOptions struct {
	BridgeName string
	MTU        int32
	Inet4Port  string
	Inet6Port  string
	Interface  string
	RuleIndex  int32
	RouteTable int32
}

type BridgeSession interface {
	FileDescriptor() int32
	Name() string
	Inet6Active() bool
	SetEgress(interfaceName string) error
	Close() error
}

type PlatformUser struct {
	Username string
	Uid      int32
	Gid      int32
	HomeDir  string
	Shell    string
	Groups   []int32
}

type NeighborUpdateListener interface {
	UpdateNeighborTable(entries []NeighborEntry)
}

type ConnectionOwner struct {
	UserId              int32
	UserName            string
	ProcessPath         string
	ProcessPaths        []string
	AndroidPackageNames []string
}

type InterfaceUpdateListener interface {
	// Identity is the stable identity of this registration, not of the callback receiver.
	// StartDefaultInterfaceMonitor and the matching CloseDefaultInterfaceMonitor receive the same
	// value even though the host gets a fresh object wrapper on each FFI crossing. A platform can
	// therefore key registrations by this value instead of by wrapper identity.
	Identity() int64
	UpdateDefaultInterface(interfaceName string, interfaceIndex int32, isExpensive bool, isConstrained bool)
	UpdateNetworkPath(networkPath string)
}

const (
	InterfaceTypeWIFI     = int32(C.InterfaceTypeWIFI)
	InterfaceTypeCellular = int32(C.InterfaceTypeCellular)
	InterfaceTypeEthernet = int32(C.InterfaceTypeEthernet)
	InterfaceTypeOther    = int32(C.InterfaceTypeOther)
)

type NetworkInterface struct {
	Index           int32
	MTU             int32
	Name            string
	Addresses       []string
	Flags           int32
	Type            int32
	DNSServer       []string
	DNSSearchDomain []string
	Gateway         []string
	Metered         bool
}

type WIFIState struct {
	SSID  string
	BSSID string
}

type Notification struct {
	Identifier string
	TypeName   string
	TypeID     int32
	Title      string
	Subtitle   string
	Body       string
	OpenURL    string
}
