package outbound

// WP-PROVIDER-DIAG (NEW-PV-02) - the start-order lint's half of the provider-node diagnostic.
//
// The DNS-transport half lives in common/dialer (the detour message); this is the other call site the
// ledger names: `dependency[<tag>] not found for outbound[<tag>]`, reported by the start-order sort
// when an object declares a dependency the graph does not hold.
//
// A provider publishes its nodes from its own Start, and the Box starts the outbound manager first
// (box.go: "outbound" then "provider"), so a static object that names a provider node directly is
// refused here with a tag that is spelled correctly. The message now says so instead of sending the
// reader to look for a typo.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/physicalpath"

	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestAProviderShapedDependencyNamesTheProviderAndThePublicationOrder(t *testing.T) {
	healthy := &dryRunLeaf{tag: "healthy", networks: []string{N.NetworkTCP}}
	selector := &dryRunGroup{
		tag:      "sel",
		members:  []string{"healthy", "p/n"},
		networks: []string{N.NetworkTCP},
		selected: "healthy",
	}

	err := startWithDryRun(t, []adapter.Outbound{healthy, selector}, physicalpath.Declarations{}, nil)
	require.Error(t, err, "a dependency the graph does not hold must refuse the start")
	message := err.Error()

	// The historical prefix stays: other tests and the audit's own evidence quote it verbatim.
	require.Contains(t, message, "dependency[p/n] not found for outbound[sel]")
	// The two facts the acceptance names.
	require.Contains(t, message, "provider p", "the refusal must name the provider; got: "+message)
	require.Contains(t, message, "AFTER the DNS transports and the outbound graph",
		"the refusal must explain the publication order; got: "+message)
}

func TestAnOrdinaryMissingDependencyKeepsTheShortMessage(t *testing.T) {
	healthy := &dryRunLeaf{tag: "healthy", networks: []string{N.NetworkTCP}}
	selector := &dryRunGroup{
		tag:      "sel",
		members:  []string{"healthy", "ghost"},
		networks: []string{N.NetworkTCP},
		selected: "healthy",
	}

	err := startWithDryRun(t, []adapter.Outbound{healthy, selector}, physicalpath.Declarations{}, nil)
	require.Error(t, err)
	require.Equal(t, "dependency[ghost] not found for outbound[sel]", err.Error(),
		"a plain missing tag must not be explained as a provider node")
}
