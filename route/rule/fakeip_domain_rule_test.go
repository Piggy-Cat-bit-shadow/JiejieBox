package rule

// A Fake-IP flow keeps its mapped name, and the DOMAIN RULE must still see it.
//
// The sniffer no longer publishes a wire name on a Fake-IP flow (common/sniff), so `metadata.Domain`
// stays empty and the mapped name lives in `Destination.Fqdn`. This case is the other half of that
// change: the rule engine must still match the mapped name - and must NOT match the name that was on
// the wire. Without it, "do not overwrite the domain" could be satisfied by breaking routing.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func TestAFakeIPFlowMatchesItsMappedDomainThroughTheDestination(t *testing.T) {
	realItem, err := NewDomainItem([]string{"real.example"}, nil)
	require.NoError(t, err)
	publicItem, err := NewDomainItem([]string{"public-name.example"}, nil)
	require.NoError(t, err)

	metadata := adapter.InboundContext{
		FakeIP:      true,
		Destination: M.ParseSocksaddrHostPort("real.example", 443),
	}

	require.True(t, realItem.Match(&metadata),
		"the mapped domain decides the flow, so domain:real.example must match")
	require.False(t, publicItem.Match(&metadata),
		"the name on the wire is not the flow's identity, so a rule for it must not match")

	// And the same rule keeps working when a caller did set Domain (the ordinary, non-Fake-IP shape).
	ordinary := adapter.InboundContext{
		Domain:      "real.example",
		Destination: M.ParseSocksaddrHostPort("1.2.3.4", 443),
	}
	require.True(t, realItem.Match(&ordinary))
}
