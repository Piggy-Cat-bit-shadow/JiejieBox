package outbound

import (
	"context"
	"testing"

	commondialer "github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// detourAnchor is a real static outbound-shaped consumer: its only provider edge
// is the common DetourDialer that the proxy outbounds also use.
type detourAnchor struct {
	*graphNode
	detour *commondialer.DetourDialer
}

func installDetourAnchor(t *testing.T, manager *Manager, tag string, providerTag string) *detourAnchor {
	t.Helper()
	require.NoError(t, manager.Replace(context.Background(), nil, log.NewNOPFactory().NewLogger("test"),
		tag, "cached-detour", &graphNodeOptions{Dependencies: []string{providerTag}}))
	object, loaded := manager.Outbound(tag)
	require.True(t, loaded)
	anchor, isAnchor := object.(*detourAnchor)
	require.True(t, isAnchor)
	return anchor
}

// A tag-level edge is not a reference to a particular retired object. Installing
// an outbound whose DetourDialer has never resolved p/X must not keep every old
// generation alive.
func TestUnresolvedDetourDoesNotRetainRetiredProviderGenerations(t *testing.T) {
	manager := newGraphManager(t)
	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	firstObject, loaded := manager.Outbound("p/X")
	require.True(t, loaded)
	first := firstObject.(*graphNode)

	anchor := installDetourAnchor(t, manager, "anchor", "p/X")
	_ = anchor // only the tag dependency exists; the real DetourDialer has not resolved it

	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	require.NoError(t, manager.CompletePublication("p", []string{"p/X"}))
	require.EqualValues(t, 1, first.closed.Load(),
		"an unresolved detour must not keep the retired generation open")
}

// Once a real DetourDialer resolves a provider generation, its sync.Once cache
// keeps that exact object. The manager must pin that generation, but not later
// generations that no cache ever obtained.
func TestResolvedDetourPinsOnlyItsCachedProviderGenerationUntilReleased(t *testing.T) {
	manager := newGraphManager(t)
	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	firstObject, loaded := manager.Outbound("p/X")
	require.True(t, loaded)
	first := firstObject.(*graphNode)

	anchor := installDetourAnchor(t, manager, "anchor", "p/X")
	resolved, err := anchor.detour.Dialer()
	require.NoError(t, err)
	require.Same(t, first, resolved)
	var generations []*graphNode
	generations = append(generations, first)
	for i := 0; i < 3; i++ {
		require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
		current, ok := manager.Outbound("p/X")
		require.True(t, ok)
		generations = append(generations, current.(*graphNode))
		require.NoError(t, manager.CompletePublication("p", []string{"p/X"}))
	}
	require.Zero(t, generations[0].closed.Load(), "the exact object in the DetourDialer cache must stay usable")
	require.EqualValues(t, 1, generations[1].closed.Load(), "an uncached second generation must be released")
	require.EqualValues(t, 1, generations[2].closed.Load(), "an uncached third generation must be released")
	require.Zero(t, generations[3].closed.Load(), "the published generation stays live")
	require.Len(t, manager.retired, 1)
	require.Same(t, generations[0], manager.retired[0].outbound)

	require.NoError(t, manager.Remove("anchor"))
	require.EqualValues(t, 1, generations[0].closed.Load(),
		"releasing the owner's cache reference must release the pinned generation")
	require.Zero(t, generations[3].closed.Load(), "releasing a reference must never close the published generation")
	require.Empty(t, manager.retired)
}

// TestLastCachedDetourReleasesRetiredGenerationAndReconnectResolvesCurrent is the multi-holder
// half of the provider-generation contract: two real common/dialer.DetourDialer caches (the same
// owner the DNS transports use for their `detour`) resolve the same retired generation. Removing
// the first owner releases only its lease; the object stays usable through the second. Removing
// the last owner closes the retired generation exactly once. A new detour consumer then resolves
// the currently published generation (a reconnect uses the current object, never the retired
// one) and the retired object is not rebuilt or resurrected.
func TestLastCachedDetourReleasesRetiredGenerationAndReconnectResolvesCurrent(t *testing.T) {
	manager := newGraphManager(t)
	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	firstObject, loaded := manager.Outbound("p/X")
	require.True(t, loaded)
	first := firstObject.(*graphNode)

	firstAnchor := installDetourAnchor(t, manager, "dns-like-1", "p/X")
	secondAnchor := installDetourAnchor(t, manager, "dns-like-2", "p/X")
	firstResolved, err := firstAnchor.detour.Dialer()
	require.NoError(t, err)
	require.Same(t, first, firstResolved)
	secondResolved, err := secondAnchor.detour.Dialer()
	require.NoError(t, err)
	require.Same(t, first, secondResolved)

	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	require.NoError(t, manager.CompletePublication("p", []string{"p/X"}))
	currentObject, loaded := manager.Outbound("p/X")
	require.True(t, loaded)
	current := currentObject.(*graphNode)
	require.NotSame(t, first, current)
	require.Zero(t, first.closed.Load(), "two exact-object detour leases pin the retired generation")
	require.Zero(t, current.closed.Load())

	require.NoError(t, manager.Remove("dns-like-1"))
	require.Zero(t, first.closed.Load(), "the second cached holder still owns a lease")
	require.NoError(t, manager.Remove("dns-like-2"))
	require.EqualValues(t, 1, first.closed.Load(), "the last cached holder releases the retired generation exactly once")
	require.Zero(t, current.closed.Load(), "releasing a retired generation must not close the published one")
	require.Empty(t, manager.retired)

	thirdAnchor := installDetourAnchor(t, manager, "dns-like-3", "p/X")
	reconnected, err := thirdAnchor.detour.Dialer()
	require.NoError(t, err)
	require.Same(t, current, reconnected, "a reconnect after the last release must resolve the current generation")
	require.EqualValues(t, 1, first.closed.Load(), "the retired generation is not rebuilt or resurrected")
	require.Zero(t, current.closed.Load())
}
