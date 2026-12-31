package libbox

import "github.com/sagernet/sing-box/adapter"

// Process-search capability declarations for CommandServer.SetPlatformProcessSearchCapability.
//
// These values describe what the bound platform implementation can actually serve. They are not
// user preferences. The zero/default behaviour for a client that never declares them is
// PlatformProcessSearchPlatform: that is the historical unconditional platform-finder claim, kept
// so old bindings and Go embedders do not silently change behaviour.
const (
	// PlatformProcessSearchPlatform uses the platform implementation. On Apple this is
	// ExtensionPlatformInterface.findConnectionOwner / startNeighborMonitor, which are real only
	// for a macOS System Extension or a jailbroken iOS installation.
	PlatformProcessSearchPlatform int32 = int32(adapter.ProcessSearchPlatform)
	// PlatformProcessSearchNativeFallback says the platform callback is unavailable, but the
	// existing native searcher/resolver may be used. This is the ordinary macOS App Extension
	// case for connection ownership (the native Darwin searcher), and other platforms whose
	// native implementation is legal.
	PlatformProcessSearchNativeFallback int32 = int32(adapter.ProcessSearchNativeFallback)
	// PlatformProcessSearchUnsupported says neither source is available. The router installs
	// neither a platform nor a native searcher/resolver, so process conditions simply have no
	// ProcessInfo and there is no per-flow unsupported error or sysctl fallback.
	PlatformProcessSearchUnsupported int32 = int32(adapter.ProcessSearchUnsupported)
)
