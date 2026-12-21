package provider

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestProviderSnapshotTracksDependencyGenerationsAcrossFailedApply reads the published snapshot
// directly: a dependent's record describes its own configuration, so the fact that it was built
// against an older dependency generation has to live beside the record, survive the failed apply,
// and be dropped together with the tag on removal or Close.
func TestProviderSnapshotTracksDependencyGenerationsAcrossFailedApply(t *testing.T) {
	fixture := newRecordFixture(t)
	detours := map[string]string{"front": "subscription/alpha"}
	require.NoError(t, fixture.provider.UpdateNodes(recordNodes(map[string]int{"alpha": 1, "front": 1}, nil, detours)))

	first := fixture.provider.currentSnapshot()
	require.NotNil(t, first)
	firstAlpha, tracked := first.generations["subscription/alpha"]
	require.True(t, tracked)
	require.NotZero(t, firstAlpha)
	require.Equal(t, firstAlpha, first.dependencies["subscription/front"]["subscription/alpha"])
	require.False(t, fixture.provider.pendingDependencyRebuild())

	// alpha moves to generation 2; front's rebuild fails and keeps the object built against 1.
	err := fixture.provider.UpdateNodes(recordNodes(map[string]int{"alpha": 2, "front": 1}, map[string]bool{"front": true}, detours))
	require.ErrorContains(t, err, "failed candidate")
	second := fixture.provider.currentSnapshot()
	require.NotNil(t, second)
	require.NotEqual(t, firstAlpha, second.generations["subscription/alpha"], "the entry object changed generation")
	require.Equal(t, firstAlpha, second.dependencies["subscription/front"]["subscription/alpha"],
		"the failed dependent still records the generation it was built against")
	require.True(t, fixture.provider.pendingDependencyRebuild(),
		"the snapshot must expose the pending dependent rebuild to the next apply")

	// The same document again, now buildable: front is rebuilt against generation 2 and the state
	// converges (the pending predicate is false again).
	require.NoError(t, fixture.provider.UpdateNodes(recordNodes(map[string]int{"alpha": 2, "front": 1}, nil, detours)))
	third := fixture.provider.currentSnapshot()
	require.NotNil(t, third)
	require.Equal(t, third.generations["subscription/alpha"], third.dependencies["subscription/front"]["subscription/alpha"])
	require.NotEqual(t, firstAlpha, third.dependencies["subscription/front"]["subscription/alpha"])
	require.False(t, fixture.provider.pendingDependencyRebuild())

	// Removal drops the generation bookkeeping with the record it belongs to.
	require.NoError(t, fixture.provider.UpdateNodes(recordNodes(map[string]int{"beta": 1}, nil, nil)))
	fourth := fixture.provider.currentSnapshot()
	require.NotNil(t, fourth)
	for _, gone := range []string{"subscription/alpha", "subscription/front"} {
		_, hasRecord := fourth.entries[gone]
		require.False(t, hasRecord)
		if _, hasGeneration := fourth.generations[gone]; hasGeneration {
			require.Failf(t, "generation leaked for removed tag", gone)
		}
		if _, hasDependencies := fourth.dependencies[gone]; hasDependencies {
			require.Failf(t, "dependency state leaked for removed tag", gone)
		}
	}
	require.Contains(t, fourth.generations, "subscription/beta")

	require.NoError(t, fixture.provider.Close())
	require.Nil(t, fixture.provider.currentSnapshot())
}
