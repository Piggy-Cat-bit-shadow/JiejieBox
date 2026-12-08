package sniff

// A Fake-IP flow already knows which domain it is for, and sniffing must not replace that answer.
//
// The shape matters, and an earlier version of this file got it wrong: for a connection to a Fake-IP
// placeholder the router restores the real domain into `Destination.Fqdn` and sets `metadata.FakeIP`,
// while `metadata.Domain` stays EMPTY (`route/candidate_admission.go` says so in as many words). A
// guard keyed on `Domain != ""` therefore never fires on the real path; it only fired in tests that
// hand-preset `Domain`. Every case below uses the production shape unless it is explicitly labelled as
// the defence-in-depth shape.
//
// With ECH the wire name differs by design: the outer ClientHello carries the PUBLIC name, the mapping
// holds the real one. Overwriting routes the flow by the public name - a different host - and shows it
// in the connections API and the logs. Upstream closed this as f2816c258; this fork drops the wire name
// for every Fake-IP flow, which is wider than upstream and is stated in publishSniffedDomain.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// fakeIPRecoveredMetadata is what route.go produces for a connection to a Fake-IP placeholder: the
// mapped name is in the DESTINATION, Domain is empty, and FakeIP marks the recovery.
func fakeIPRecoveredMetadata(realDomain string) adapter.InboundContext {
	return adapter.InboundContext{
		FakeIP:      true,
		Destination: M.ParseSocksaddrHostPort(realDomain, 443),
	}
}

func TestAFakeIPFlowKeepsTheNameItsMappingRestored(t *testing.T) {
	metadata := fakeIPRecoveredMetadata("real.example")

	publishSniffedDomain(&metadata, "public-name.example")

	require.Empty(t, metadata.Domain,
		"the wired name must not be published on a Fake-IP flow; the mapped name is the identity")
	require.Equal(t, "real.example", metadata.Destination.Fqdn,
		"the mapped name stays where the recovery put it")
}

func TestAFakeIPFlowWithAPresetDomainIsNotOverwrittenEither(t *testing.T) {
	// Defence in depth: some callers do set Domain before sniffing. The guard is the recovery flag, so
	// this shape is covered too.
	metadata := fakeIPRecoveredMetadata("real.example")
	metadata.Domain = "real.example"

	publishSniffedDomain(&metadata, "public-name.example")

	require.Equal(t, "real.example", metadata.Domain)
}

func TestAnOrdinaryFlowStillTakesTheSniffedName(t *testing.T) {
	// Everything that is not a Fake-IP destination keeps the behaviour this function has always had.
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
