package tun

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// inboundMemoryControlStub is only a type carrier for the provider gate; the adapter owner
// handle's real behavior is exercised with structured fake controls in adapter and oomkiller.
type inboundMemoryControlStub struct {
	tun.TUNMemoryControl
}

func TestInboundTUNMemoryOwnerProviderGatesLifecycle(t *testing.T) {
	inbound := &Inbound{}
	require.Nil(t, inbound.TUNMemoryOwner(), "no Go control was published")
	inbound.tunMemoryOwner.Store(adapter.NewTUNMemoryOwnerHandle(&inboundMemoryControlStub{}))
	owner := inbound.TUNMemoryOwner()
	require.NotNil(t, owner, "a live Inbound exposes the handle from its Go stack")

	inbound.closed.Store(true)
	require.Nil(t, inbound.TUNMemoryOwner(), "a closed Inbound must stop being discoverable")
}

var _ adapter.TUNMemoryOwnerProvider = (*Inbound)(nil)
