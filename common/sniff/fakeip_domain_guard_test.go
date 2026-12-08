package sniff

// A Fake-IP flow already knows which domain it is for, and sniffing must not replace that answer.
//
// For a connection to a Fake-IP placeholder the router restores the real domain from the mapping and
// sets `metadata.FakeIP` (route/route.go) BEFORE any rule action runs, so by the time a `sniff` action
// looks at the payload, `metadata.Domain` is the name the client asked for. The sniffer only sees what
// the peer wrote on the wire.
//
// With ECH those two are different by design: the outer ClientHello carries the PUBLIC name, the
// mapping holds the real one. Overwriting routes the flow by the public name - a different host - and
// shows that name in the connections API and the logs. Upstream closed this as f2816c258 ("Fix sniffed
// ECH public name overriding DNS mapped domain"); this fork has no ECHPublicName field, so the guard
// lives where the fork writes the plane instead.
//
// The cases below are the whole contract: the Fake-IP name survives a conflicting sniff, a non-Fake-IP
// flow keeps the previous behaviour (the sniffed name wins), and an empty parse still changes nothing.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestAFakeIPFlowKeepsTheDomainItsMappingRestored(t *testing.T) {
	metadata := adapter.InboundContext{Domain: "real.example", FakeIP: true}

	publishSniffedDomain(&metadata, "public-name.example")

	require.Equal(t, "real.example", metadata.Domain,
		"the mapping's domain is the client's question; the wire name is not an answer to it")
}

func TestAFakeIPFlowWithoutARestoredDomainStillPublishesTheSniffedOne(t *testing.T) {
	// The guard is about a CONFLICT, not about Fake-IP in general: if the mapping produced no name
	// (a lookup that missed, or a flow that reached here before the restore), the sniffer's answer is
	// the only one there is.
	metadata := adapter.InboundContext{FakeIP: true}

	publishSniffedDomain(&metadata, "public-name.example")

	require.Equal(t, "public-name.example", metadata.Domain)
}

func TestAnOrdinaryFlowStillTakesTheSniffedName(t *testing.T) {
	// Everything that is not a Fake-IP destination keeps the behaviour this function has always had:
	// a non-empty parse replaces the caller's value.
	metadata := adapter.InboundContext{Domain: "dialed.example"}

	publishSniffedDomain(&metadata, "sni.example")

	require.Equal(t, "sni.example", metadata.Domain)
}

func TestAnEmptyParseStillChangesNothing(t *testing.T) {
	for _, fakeIP := range []bool{false, true} {
		metadata := adapter.InboundContext{Domain: "kept.example", FakeIP: fakeIP}
		publishSniffedDomain(&metadata, "")
		require.Equal(t, "kept.example", metadata.Domain)
	}
}
