package libbox

import C "github.com/sagernet/sing-box/constant"

type PlatformInterface interface {
	LocalDNSTransport() LocalDNSTransport
	UsePlatformAutoDetectInterfaceControl() bool
	AutoDetectInterfaceControl(fd int32) error
	OpenTun(options TunOptions) (int32, error)
	FindConnectionOwner(ipProtocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32) (*ConnectionOwner, error)
	StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error
	CloseDefaultInterfaceMonitor(listener InterfaceUpdateListener) error
	GetInterfaces() (NetworkInterfaceIterator, error)
	UnderNetworkExtension() bool
	UnderAppStore() bool
	IncludeAllNetworks() bool
	ReadWIFIState() *WIFIState
	ClearDNSCache()
	SendNotification(notification *Notification) error
	CancelNotification(identifier string, typeID int32) error
	StartNeighborMonitor(listener NeighborUpdateListener) error
	CloseNeighborMonitor(listener NeighborUpdateListener) error
	RegisterMyInterface(name string)
	UsePlatformShell() bool
	CheckPlatformShell() error
	OpenShellSession(user *PlatformUser, command string, environ StringIterator, term string, rows int32, cols int32) (ShellSession, error)
	LookupUser(username string) (*PlatformUser, error)
	LookupSFTPServer() (string, error)
	ReadSystemSSHHostKey() (string, error)
	TailscaleHostname() string
	UsePlatformBridge() bool
	CreateBridge(options *BridgeOptions) (BridgeSession, error)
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

type AutoRedirectHandler interface {
	JudgeFlow(ipProtocol int32, sourceAddress string, sourcePort int32, destinationAddress string, destinationPort int32, firstPacket []byte) (int32, error)
	RedirectListenerFileDescriptor() (int32, error)
	RouteAddressSetFileDescriptor() (int32, error)
	WriteLog(level int32, message string)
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
	// Name returns *StringBox rather than string: NewBridgeService hands a Go implementation of
	// this interface to the platform, so the platform's call comes back through the generated
	// //export wrapper and its packed result frame (gomobile_surface_test.go). The box moves the
	// pointer out of the frame. Shipped call sites that move with it:
	//
	//	clients/apple/Library/Network/BridgeTunTracker.swift               session.name()!.value
	//	clients/apple/HelperService/RootHelperService.swift                session.name()!.value
	//	clients/apple/JailbreakDaemon/IOSRootHelperService.swift           session.name()!.value
	//	clients/android/.../bg/RootServer.kt                               session.name().value
	Name() *StringBox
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

	groups []int32
}

func (u *PlatformUser) SetGroups(groups Int32Iterator) {
	u.groups = iteratorToArray[int32](groups)
}

func (u *PlatformUser) Groups() Int32Iterator {
	return newIterator(u.groups)
}

type NeighborUpdateListener interface {
	UpdateNeighborTable(entries NeighborEntryIterator)
}

type ConnectionOwner struct {
	UserId              int32
	UserName            string
	ProcessPath         string
	processPaths        []string
	androidPackageNames []string
}

func (c *ConnectionOwner) SetProcessPaths(paths StringIterator) {
	c.processPaths = iteratorToArray[string](paths)
}

func (c *ConnectionOwner) ProcessPaths() StringIterator {
	return newIterator(c.processPaths)
}

func (c *ConnectionOwner) SetAndroidPackageNames(names StringIterator) {
	c.androidPackageNames = iteratorToArray[string](names)
}

func (c *ConnectionOwner) AndroidPackageNames() StringIterator {
	return newIterator(c.androidPackageNames)
}

type InterfaceUpdateListener interface {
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
	Index     int32
	MTU       int32
	Name      string
	Addresses StringIterator
	Flags     int32

	Type            int32
	DNSServer       StringIterator
	DNSSearchDomain StringIterator
	Gateway         StringIterator
	Metered         bool
}

type WIFIState struct {
	SSID  string
	BSSID string
}

func NewWIFIState(wifiSSID string, wifiBSSID string) *WIFIState {
	return &WIFIState{wifiSSID, wifiBSSID}
}

type NetworkInterfaceIterator interface {
	Next() *NetworkInterface
	HasNext() bool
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

type OnDemandRule interface {
	Target() int32
	DNSSearchDomainMatch() StringIterator
	DNSServerAddressMatch() StringIterator
	InterfaceTypeMatch() int32
	SSIDMatch() StringIterator
	// ProbeURL returns *StringBox rather than string for the same packed-result-frame reason as
	// BridgeSession.Name. Unlike the PlatformInterface methods, this interface is not implemented
	// by the platform: it has no producer, no consumer and no client conformance anywhere in this
	// module or in clients/apple and clients/android (both clients have their own native
	// OnDemandRule type; only the prebuilt headers name LibboxOnDemandRule). The pointer-bearing
	// frame was therefore latent rather than live, which is why the conversion is free.
	ProbeURL() *StringBox
}

type OnDemandRuleIterator interface {
	Next() OnDemandRule
	HasNext() bool
}
