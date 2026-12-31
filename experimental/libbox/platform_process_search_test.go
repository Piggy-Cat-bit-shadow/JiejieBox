package libbox

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

type platformProcessSearchTestPlatform struct {
	PlatformInterface
}

// TestPlatformProcessSearchCapabilityDefaultsAndDeclaration pins the bound-client wiring: the
// setter on the real CommandServer updates the wrapper the router consumes, the zero/default is
// the historical platform claim, and the two capabilities are declared independently.
func TestPlatformProcessSearchCapabilityDefaultsAndDeclaration(t *testing.T) {
	// The underlying legacy methods return false, which is what an old binding's platform object
	// looks like. The historical wrapper ignored them and claimed both capabilities anyway.
	wrapper := &platformInterfaceWrapper{iif: &platformProcessSearchTestPlatform{}}
	server := &CommandServer{platformWrapper: wrapper}
	var capability adapter.PlatformProcessSearchCapability = wrapper

	require.Equal(t, adapter.ProcessSearchPlatform, capability.ConnectionOwnerProcessSearchMode())
	require.Equal(t, adapter.ProcessSearchPlatform, capability.NeighborResolverProcessSearchMode())
	require.True(t, wrapper.UsePlatformConnectionOwnerFinder(), "no declaration keeps the historical claim")
	require.True(t, wrapper.UsePlatformNeighborResolver(), "no declaration keeps the historical claim")

	server.SetPlatformProcessSearchCapability(PlatformProcessSearchUnsupported, PlatformProcessSearchNativeFallback)
	require.Equal(t, adapter.ProcessSearchUnsupported, capability.ConnectionOwnerProcessSearchMode())
	require.Equal(t, adapter.ProcessSearchNativeFallback, capability.NeighborResolverProcessSearchMode())
	require.False(t, wrapper.UsePlatformConnectionOwnerFinder())
	require.False(t, wrapper.UsePlatformNeighborResolver(), "native fallback is not a platform monitor")

	// The declaration is part of the server and can be replaced; the last declaration wins.
	server.SetPlatformProcessSearchCapability(PlatformProcessSearchPlatform, PlatformProcessSearchPlatform)
	require.True(t, wrapper.UsePlatformConnectionOwnerFinder())
	require.True(t, wrapper.UsePlatformNeighborResolver())
	require.Equal(t, adapter.ProcessSearchPlatform, capability.ConnectionOwnerProcessSearchMode())
	require.Equal(t, adapter.ProcessSearchPlatform, capability.NeighborResolverProcessSearchMode())

	// Unknown values keep the legacy platform claim rather than silently disabling a capability
	// when a newer binding sends a mode this core does not know.
	server.SetPlatformProcessSearchCapability(99, -1)
	require.Equal(t, adapter.ProcessSearchPlatform, capability.ConnectionOwnerProcessSearchMode())
	require.Equal(t, adapter.ProcessSearchPlatform, capability.NeighborResolverProcessSearchMode())
	require.True(t, wrapper.UsePlatformConnectionOwnerFinder())
	require.True(t, wrapper.UsePlatformNeighborResolver())
}

func TestPlatformProcessSearchCapabilityDeclarationIsNotResetByLaterReads(t *testing.T) {
	wrapper := &platformInterfaceWrapper{iif: &platformProcessSearchTestPlatform{}}
	server := &CommandServer{platformWrapper: wrapper}
	server.SetPlatformProcessSearchCapability(PlatformProcessSearchUnsupported, PlatformProcessSearchUnsupported)

	// Reads model the router consulting the capability at Start and again after a rule-set metadata
	// update. Nothing in a read path rewrites the declaration.
	for range 3 {
		require.Equal(t, adapter.ProcessSearchUnsupported, wrapper.ConnectionOwnerProcessSearchMode())
		require.Equal(t, adapter.ProcessSearchUnsupported, wrapper.NeighborResolverProcessSearchMode())
		require.False(t, wrapper.UsePlatformConnectionOwnerFinder())
		require.False(t, wrapper.UsePlatformNeighborResolver())
	}
}
