//go:build with_tailscale

package route

// L06, the conformance half: every one of the five production on-demand endpoint kinds must be the
// value the eligibility pass drives.
//
// The matrix in reference_on_demand_matrix_test.go proves the fifteen cells of the DECISION - which
// verdict each kind receives in each state - by driving the real reference manager over a kind that
// models its suspend action. What a model cannot show is whether the real types are reachable at
// all: the pass iterates `endpointManager.Endpoints()` and hands each `adapter.Endpoint` straight to
// `adapter.OnDemandEndpoint`-shaped code. A kind whose OnDemand()/SetKeepIdleConnections live on a
// different receiver, or that lost the method in a refactor, would still pass the matrix and fail in
// production at the first pause.
//
// So this file pins the conformance at COMPILE time, for the real types, and pins which type string
// each one reports. It is tag-gated because protocol/tailscale only exists under `with_tailscale`;
// the tag is the release recipe's own (`release/DEFAULT_BUILD_TAGS_WINDOWS` and
// `DEFAULT_BUILD_TAGS_OTHERS` both carry it), so the evidence command carries it too.
//
// It still does not prove a live tunnel is torn down on a device - that needs the device and a real
// peer per protocol, and it stays on the six-piece record rather than in this file.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/protocol/masque"
	"github.com/sagernet/sing-box/protocol/openconnect"
	"github.com/sagernet/sing-box/protocol/openvpn"
	"github.com/sagernet/sing-box/protocol/tailscale"
	"github.com/sagernet/sing-box/protocol/wireguard"
)

// The five production kinds, each asserted to be the interface the pass drives. These are
// declarations rather than tests: if one of them stops satisfying adapter.OnDemandEndpoint, the
// package stops compiling, which is the earliest and cheapest place to find out.
var (
	_ adapter.OnDemandEndpoint = (*wireguard.Endpoint)(nil)
	_ adapter.OnDemandEndpoint = (*openvpn.ClientEndpoint)(nil)
	_ adapter.OnDemandEndpoint = (*openconnect.Endpoint)(nil)
	_ adapter.OnDemandEndpoint = (*tailscale.Endpoint)(nil)
	_ adapter.OnDemandEndpoint = (*masque.ClientEndpoint)(nil)
)

// TestEveryOnDemandKindIsOneOfTheFiveConformers closes the loop between the two halves: the matrix's
// table must name exactly the five production type strings, and none of them may be something else.
//
// Without this the matrix would be a table of five nice-sounding names: it would keep passing if a
// kind were removed from the table, or if a name no endpoint reports were substituted for a real one.
func TestEveryOnDemandKindIsOneOfTheFiveConformers(t *testing.T) {
	production := []string{
		C.TypeWireGuard,
		C.TypeOpenVPNClient,
		C.TypeOpenConnect,
		C.TypeTailscale,
		C.TypeMASQUEClient,
	}
	if len(onDemandKinds) != len(production) {
		t.Fatalf("the matrix covers %d kinds but %d production kinds exist", len(onDemandKinds), len(production))
	}
	seen := make(map[string]bool, len(onDemandKinds))
	for _, kind := range onDemandKinds {
		if seen[kind.typeName] {
			t.Fatalf("the matrix names %q twice", kind.typeName)
		}
		seen[kind.typeName] = true
		if kind.suspendAction == "" {
			t.Fatalf("%q has no recorded suspend action: the cell would assert a boolean and nothing else", kind.typeName)
		}
	}
	for _, name := range production {
		if !seen[name] {
			t.Fatalf("the matrix has no cell for the production kind %q", name)
		}
	}
}
