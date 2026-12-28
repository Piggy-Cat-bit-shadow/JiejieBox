package group

// R2-53 fix2 regression: a URLTest walk takes a TCP preview from the old generation, then the
// URLTest wrapper publishes a replacement generation whose committed member has the SAME tag but
// is a DIFFERENT object. Tag-only comparison reported the old preview as Committed=true with the
// replacement's Decision; identity comparison must keep the walked preview uncommitted.

import (
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type r253HookLeaf struct {
	*edgeLeaf
	typeName string
	mu       sync.Mutex
	onTag    func()
	fired    bool
}

func (l *r253HookLeaf) Type() string { return l.typeName }
func (l *r253HookLeaf) Tag() string {
	l.mu.Lock()
	hook := l.onTag
	fire := hook != nil && !l.fired
	if fire {
		l.fired = true
	}
	l.mu.Unlock()
	if fire {
		hook()
	}
	return l.edgeLeaf.Tag()
}

func TestR253Fix2SameTagReplacementPreviewStaysUncommitted(t *testing.T) {
	world := newChainAssocWorld(t)
	// The old generation can serve TCP only as a preview (its committed TCP slot is empty).
	oldPreview := &r253HookLeaf{
		edgeLeaf: newEdgeLeaf("same", N.NetworkTCP),
		typeName: "old-preview",
	}
	world.manager.add(oldPreview)
	urlTest := world.urlTest("ut", "same")
	oldGroup := urlTest.currentGroup()
	require.NotNil(t, oldGroup)
	oldGroup.selected.Store(&selectedState{})

	// Replacement generation: different outbound object, same configured tag, committed for TCP.
	replacementMember := &r253HookLeaf{
		edgeLeaf: newEdgeLeaf("same", N.NetworkTCP),
		typeName: "new-committed",
	}
	replacement, err := urlTest.buildGroup([]adapter.Outbound{replacementMember})
	require.NoError(t, err)
	require.NotNil(t, replacement)
	replacement.selected.Store(&selectedState{tcp: replacementMember})
	t.Cleanup(func() {
		_ = replacement.Close()
		_ = oldGroup.Close()
	})

	// Switching the wrapper's generation when the walk asks the preview's tag reproduces the
	// verifier's ordering without a scheduler: Selected already produced oldPreview; the next
	// typed read (SelectedCommitted) sees the replacement generation.
	oldPreview.onTag = func() { urlTest.group.Store(replacement) }

	status := r253URLTestStatus(world, urlTest, N.NetworkTCP)
	require.Len(t, status.Hops, 1)
	require.Equal(t, "same", status.Hops[0].Tag)
	require.Equal(t, "old-preview", status.Hops[0].Type,
		"the walked physical hop is the old generation's preview object")
	require.Len(t, status.Controls, 1)
	require.Equal(t, "ut", status.Controls[0].Tag)
	require.False(t, status.Controls[0].Committed,
		"a same-tag replacement object's committed slot must not make the old preview committed")
	require.Empty(t, status.Controls[0].Decision)
	require.NotEmpty(t, status.Controls[0].Reason)
	require.Same(t, replacementMember, urlTest.SelectedCommitted(N.NetworkTCP).(*r253HookLeaf),
		"the replacement object really is the committed member after the switch")
}
