package dialer

// WP-PROVIDER-DIAG (NEW-PV-02) - a detour that names a provider node must say so.
//
// # The configuration this is about
//
//	"dns": {"servers": [{"tag": "d", "type": "udp", "detour": "p/n"}]},
//	"providers": [{"type": "remote", "tag": "p", "url": "..."}]
//
// The tag `p/n` is spelled correctly and the provider is declared in the same document, but the Box
// starts the DNS transports BEFORE the providers (box.go: "dns-transport" then "provider" in the
// StartStateStart list), and a remote provider publishes its nodes only from its own Start. The
// detour therefore resolves to nothing, and the message used to be the same one a typo produces:
// "outbound detour not found: p/n" - which sends the reader to the one place the cause is not.
//
// These cases pin the diagnostic: the provider-shaped tag names the provider and the publication
// order, and an ordinary missing tag keeps the short message (so the enrichment cannot become noise
// for every misspelling).

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// emptyOutboundManager resolves nothing. It is the state a detour sees during DNS start when the tag
// belongs to a provider that has not published yet.
type emptyOutboundManager struct {
	adapter.OutboundManager
}

func (emptyOutboundManager) Outbound(string) (adapter.Outbound, bool) { return nil, false }

func (emptyOutboundManager) Default() adapter.Outbound { return nil }

func TestADetourToAProviderNodeNamesTheProviderAndThePublicationOrder(t *testing.T) {
	detour := NewDetour(emptyOutboundManager{}, "p/n", false)

	err := InitializeDetour(detour)
	require.Error(t, err, "a detour naming a not-yet-published node cannot resolve")
	message := err.Error()

	// The historical prefix is preserved: logs and the ledger's own evidence quote it.
	require.Contains(t, message, "outbound detour not found: p/n")
	// The two facts the acceptance names: the PROVIDER tag, and the publication timing.
	require.Contains(t, message, "provider p", "the refusal must name the provider, not only the node; got: "+message)
	require.Contains(t, message, "AFTER the DNS transports and the outbound graph",
		"the refusal must say WHY a correct tag resolves to nothing; got: "+message)
}

func TestAnOrdinaryMissingDetourKeepsTheShortMessage(t *testing.T) {
	detour := NewDetour(emptyOutboundManager{}, "ghost", false)

	err := InitializeDetour(detour)
	require.Error(t, err)
	require.Equal(t, "outbound detour not found: ghost", err.Error(),
		"a tag without the provider shape must not be explained as a provider node")
}

func TestAProviderShapedDetourThatResolvesIsAccepted(t *testing.T) {
	// The control that keeps this from being "refuse every provider-shaped detour": once the node
	// IS published, the same tag resolves and nothing here may complain.
	resolved := &resolvingOutboundManager{outbound: &directTestOutbound{tag: "p/n"}}
	detour := NewDetour(resolved, "p/n", false)
	require.NoError(t, InitializeDetour(detour))
	inner, err := detour.(*DetourDialer).Dialer()
	require.NoError(t, err)
	require.NotNil(t, inner)
}

// resolvingOutboundManager hands back one outbound for any tag.
type resolvingOutboundManager struct {
	adapter.OutboundManager
	outbound adapter.Outbound
}

func (m *resolvingOutboundManager) Outbound(string) (adapter.Outbound, bool) { return m.outbound, true }

func (m *resolvingOutboundManager) Default() adapter.Outbound { return m.outbound }

// directTestOutbound is a non-empty direct outbound: the detour's "empty direct" check must pass it,
// so the acceptance case above proves resolution and nothing else.
type directTestOutbound struct {
	adapter.Outbound
	tag string
}

func (o *directTestOutbound) Tag() string            { return o.tag }
func (o *directTestOutbound) Type() string           { return "direct" }
func (o *directTestOutbound) IsEmpty() bool          { return false }
func (o *directTestOutbound) Dependencies() []string { return nil }
