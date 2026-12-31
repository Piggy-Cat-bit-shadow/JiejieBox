package adapter

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/logger"
)

type PlatformInterface interface {
	Initialize(networkManager NetworkManager) error

	UsePlatformAutoDetectInterfaceControl() bool
	AutoDetectInterfaceControl(fd int) error

	UsePlatformInterface() bool
	OpenInterface(options *tun.Options, platformOptions option.TunPlatformOptions) (tun.Tun, error)
	ProcessPlatformOptions(options option.TunPlatformOptions) error

	UsePlatformDefaultInterfaceMonitor() bool
	CreateDefaultInterfaceMonitor(logger logger.Logger) tun.DefaultInterfaceMonitor

	UsePlatformNetworkInterfaces() bool
	NetworkInterfaces() ([]NetworkInterface, error)

	UnderNetworkExtension() bool
	UnderAppStore() bool
	NetworkExtensionIncludeAllNetworks() bool

	ClearDNSCache()
	RequestPermissionForWIFIState() error
	ReadWIFIState(ctx context.Context) WIFIState

	UsePlatformConnectionOwnerFinder() bool
	FindConnectionOwner(request *FindConnectionOwnerRequest) (*ConnectionOwner, error)

	UsePlatformWIFIMonitor() bool

	UsePlatformNotification() bool
	SendNotification(notification *Notification) error
	CancelNotification(identifier string, typeID int32) error

	MyInterfaceAddress() []netip.Addr

	UsePlatformNeighborResolver() bool
	StartNeighborMonitor(listener NeighborUpdateListener) error
	CloseNeighborMonitor(listener NeighborUpdateListener) error

	UsePlatformShell() bool
	CheckPlatformShell() error
	OpenShellSession(user *PlatformUser, command string, env []string, term string, rows int32, cols int32) (ShellSession, error)
	LookupUser(username string) (*PlatformUser, error)
	LookupSFTPServer() (string, error)
	ReadSystemSSHHostKey() ([]byte, error)
	TailscaleHostname() string

	UsePlatformBridge() bool
	CreateBridge(options BridgeOptions) (BridgeSession, error)

	UsePlatformAutoRedirect() bool
	CreateAutoRedirect(options AutoRedirectOptions) (AutoRedirectSession, error)
}

// ProcessSearchMode is a platform's declaration of which process-information source the router
// may use for one capability. It is a statement about the platform implementation, not a policy
// preference: the router acts on it before it installs a searcher or neighbor resolver.
type ProcessSearchMode uint8

const (
	// ProcessSearchPlatform means the platform implementation is available and should be used.
	ProcessSearchPlatform ProcessSearchMode = iota
	// ProcessSearchNativeFallback means the platform implementation is unavailable, but the
	// existing native searcher or resolver is a legal source on this platform.
	ProcessSearchNativeFallback
	// ProcessSearchUnsupported means neither source is available. The router installs neither a
	// platform nor a native searcher/resolver, so an unavailable capability cannot turn into a
	// per-flow lookup or an error loop.
	ProcessSearchUnsupported
)

// PlatformProcessSearchCapability is an optional extension of PlatformInterface for platforms
// whose process-search implementation depends on runtime mode, signature or permissions. A bound
// client declares it through libbox.CommandServer.SetPlatformProcessSearchCapability; the libbox
// wrapper implements this interface for the router.
//
// Platform implementations that do not implement this interface keep the historical choice made
// from UsePlatformConnectionOwnerFinder and UsePlatformNeighborResolver. That is what preserves
// the old semantics for Go embedders and for clients built against an older binding.
type PlatformProcessSearchCapability interface {
	ConnectionOwnerProcessSearchMode() ProcessSearchMode
	NeighborResolverProcessSearchMode() ProcessSearchMode
}

type AutoRedirectOptions struct {
	TunOptions                     *tun.Options
	TableName                      string
	RedirectPort                   uint16
	RedirectListenerFileDescriptor func() (int, error)
	RedirectPacketFileDescriptor   func() (int, error)
	RouteAddressSetFileDescriptor  func() (int, error)
	Handler                        tun.AutoRedirectHandler
}

type AutoRedirectSession interface {
	Close() error
	UpdateRouteAddressSet() error
}

type BridgeOptions struct {
	BridgeName string
	MTU        uint32
	Inet4Port  netip.Addr
	Inet6Port  netip.Addr
	Interface  string
	RuleIndex  int
	RouteTable int
}

type BridgeSession interface {
	FileDescriptor() int
	Name() string
	Inet6Active() bool
	SetEgress(interfaceName string) error
	Close() error
}

type PlatformUser struct {
	Username string
	Uid      int
	Gid      int
	HomeDir  string
	Shell    string
	Groups   []int
}

type FindConnectionOwnerRequest struct {
	IpProtocol         int32
	SourceAddress      string
	SourcePort         int32
	DestinationAddress string
	DestinationPort    int32
}

type ConnectionOwner struct {
	ProcessID    uint32
	UserId       int32
	UserName     string
	ProcessPaths []string
	PackageNames []string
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

type SystemProxyStatus struct {
	Available bool
	Enabled   bool
}
