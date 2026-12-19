package outbound

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// TestDNSResolverTagDoesNotRetainSameNamedOutboundGeneration: a DNS transport's Dependencies() are
// DNS resolver tags, not outbound references. A DNS server that happens to share the provider
// node's tag p/X must not keep the replaced outbound generation from closing.
func TestDNSResolverTagDoesNotRetainSameNamedOutboundGeneration(t *testing.T) {
	manager := newGraphManager(t)
	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	first, loaded := manager.Outbound("p/X")
	require.True(t, loaded)
	require.NoError(t, manager.ValidateCrossKindCycles([]adapter.DNSTransport{
		&crossKindTestTransport{tag: "test-dns", dependsOn: []string{"p/X"}},
	}))
	require.NoError(t, replaceOwnedNode(t, manager, "p/X", "p"))
	require.NoError(t, manager.CompletePublication("p", []string{"p/X"}))
	require.EqualValues(t, 1, first.(*graphNode).closed.Load(),
		"a DNS resolver named p/X must not pin the replaced outbound p/X")
}

// TestDNSResolverTagDoesNotBlockSameNamedOutboundRemoval covers the second caller of the same
// helper: the outbound deletion dependency check must not treat a DNS-to-DNS edge as an outbound
// dependency either.
func TestDNSResolverTagDoesNotBlockSameNamedOutboundRemoval(t *testing.T) {
	manager := newGraphManager(t)
	node := &graphNode{tag: "p/X"}
	installOutbound(t, manager, node)
	require.NoError(t, manager.ValidateCrossKindCycles([]adapter.DNSTransport{
		&crossKindTestTransport{tag: "test-dns", dependsOn: []string{"p/X"}},
	}))
	require.NoError(t, manager.Remove("p/X"))
	require.EqualValues(t, 1, node.closed.Load())
}
