//go:build with_quic

package masque

// M06's wiring half: the MASQUE endpoint must read the Box's DATAGRAM upload budget from its
// construction context and hand it to the transport client, which hands it to every session.

import (
	"testing"

	"github.com/sagernet/sing-box/common/uploadbudget"

	"github.com/stretchr/testify/require"
)

func TestTheMasqueEndpointInstallsTheBoxDatagramBudget(t *testing.T) {
	budget := uploadbudget.New(1 << 20)
	ctx := uploadbudget.WithContext(newTestRegistryContext(nil), budget)

	endpoint := buildDirectEndpointWithContext(t, ctx)

	require.NotNil(t, endpoint.client, "the constructor must have built the transport client")
	require.Same(t, budget, endpoint.client.UploadBudget(),
		"the endpoint must pass the Box's budget down to its transport client; a nil here means "+
			"the sessions keep the previous unbounded send path")
}

// TestTheMasqueEndpointKeepsTheSendPathUnchangedWithoutABudget is the compatibility half.
func TestTheMasqueEndpointKeepsTheSendPathUnchangedWithoutABudget(t *testing.T) {
	endpoint := buildDirectEndpointWithContext(t, newTestRegistryContext(nil))
	require.NotNil(t, endpoint.client)
	require.Nil(t, endpoint.client.UploadBudget(),
		"a Box (or an embedder) that installs no budget must keep the previous behaviour: each "+
			"stream's send is bounded by its own layers only")
}
