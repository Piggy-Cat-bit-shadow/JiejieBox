package provider_test

import (
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// Independent review regression: with two dependents on the same entry, only the one whose rebuild
// failed is retried on the next identical apply; the dependent that already followed the new
// generation is reused. Once the failed one recovers, its detour resolves the new entry object.
func TestProviderTwoDependentsPartialRecovery(t *testing.T) {
	fixture := newGenerationFixture(t)
	document := func(entryRevision int) []option.Outbound {
		return []option.Outbound{
			{Type: "gen", Tag: "entry", Options: &generationNodeOptions{Revision: entryRevision}},
			{Type: "gen", Tag: "front", Options: &generationNodeOptions{
				DialerOptions: option.DialerOptions{Detour: "p/entry"}, Revision: 1}},
			{Type: "gen", Tag: "side", Options: &generationNodeOptions{
				DialerOptions: option.DialerOptions{Detour: "p/entry"}, Revision: 1}},
		}
	}
	require.NoError(t, fixture.provider.UpdateNodes(document(1)))
	entry1 := fixture.published(t, "entry")
	front1 := fixture.published(t, "front")
	side1 := fixture.published(t, "side")
	require.Same(t, entry1, fixture.resolved(t, front1))
	require.Same(t, entry1, fixture.resolved(t, side1))
	require.Equal(t, 1, fixture.attemptsFor("entry"))
	require.Equal(t, 1, fixture.attemptsFor("front"))
	require.Equal(t, 1, fixture.attemptsFor("side"))

	fixture.setFail("front", true)
	require.ErrorContains(t, fixture.provider.UpdateNodes(document(2)), "transient generation build failure")
	entry2 := fixture.published(t, "entry")
	evidenceSide2 := fixture.published(t, "side")
	require.NotSame(t, entry1, entry2)
	require.Same(t, front1, fixture.published(t, "front"), "failed dependent keeps its old object")
	require.NotSame(t, side1, evidenceSide2, "the healthy dependent follows the new entry in the same apply")
	require.Same(t, entry2, fixture.resolved(t, evidenceSide2))
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 2, fixture.attemptsFor("front"))
	require.Equal(t, 2, fixture.attemptsFor("side"))

	fixture.setFail("front", false)
	require.NoError(t, fixture.provider.UpdateNodes(document(2)))
	front2 := fixture.published(t, "front")
	require.NotSame(t, front1, front2)
	require.Same(t, entry2, fixture.resolved(t, front2))
	require.Same(t, evidenceSide2, fixture.published(t, "side"), "the healthy dependent is not churned by the retry")
	require.Equal(t, 2, fixture.attemptsFor("entry"), "the already-current entry is not rebuilt")
	require.Equal(t, 3, fixture.attemptsFor("front"))
	require.Equal(t, 2, fixture.attemptsFor("side"))

	// A further identical apply rebuilds nothing.
	require.NoError(t, fixture.provider.UpdateNodes(document(2)))
	require.Equal(t, 2, fixture.attemptsFor("entry"))
	require.Equal(t, 3, fixture.attemptsFor("front"))
	require.Equal(t, 2, fixture.attemptsFor("side"))
	require.Same(t, front2, fixture.published(t, "front"))
	require.Same(t, evidenceSide2, fixture.published(t, "side"))

	require.NoError(t, fixture.provider.Close())
	requireNodeCloses(t, front2, 1)
	requireNodeCloses(t, side1, 1)
	requireNodeCloses(t, evidenceSide2, 1)
	requireNodeCloses(t, front1, 1)
	requireNodeCloses(t, entry1, 1)
	requireNodeCloses(t, entry2, 1)
}
