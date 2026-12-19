package outbound

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// TestProviderReplacementKeepsAnOpenPacketListenerOnPreviousGeneration covers the packet half
// of a provider publication. The previous object has an open packet listener (its conns count
// pins it against a deferred sweep), then the provider publishes a replacement for the same tag.
// The old listener is still usable, its generation is closed/cleaned only once by the provider
// contract, and the next ListenPacket goes through the replacement, never back to the old object.
func TestProviderReplacementKeepsAnOpenPacketListenerOnPreviousGeneration(t *testing.T) {
	fixture := newAttackFixture(t)
	fixture.startAll(t)
	logger := log.NewNOPFactory().NewLogger("provider-packet")
	ctx := context.Background()

	firstConn := &attackPacketConn{}
	fixture.configure(func(config *attackConfig) { config.packetConn = firstConn })
	require.NoError(t, fixture.manager.ReplaceOwned(ctx, nil, logger, "provider-packet", "attack", nil, "provider"))
	oldObject, loaded := fixture.manager.Outbound("provider-packet")
	require.True(t, loaded)
	old := oldObject.(*LazyOutbound[string])
	oldListener, err := old.ListenPacket(ctx, M.Socksaddr{})
	require.NoError(t, err)
	require.NotNil(t, oldListener)
	require.EqualValues(t, 1, old.Builds())
	require.Equal(t, 1, old.ExpansionObservation().Conns,
		"an open NetPacketConn pins the old expansion against eviction")

	secondConn := &attackPacketConn{}
	fixture.configure(func(config *attackConfig) { config.packetConn = secondConn })
	require.NoError(t, fixture.manager.ReplaceOwned(ctx, nil, logger, "provider-packet", "attack", nil, "provider"))
	require.NoError(t, fixture.manager.CompletePublication("provider", []string{"provider-packet"}))
	require.Equal(t, LazyStateClosed, old.State(),
		"the provider publication retires the old object exactly as it does for an open stream")

	// The old packet listener was already returned to its caller and must remain usable after
	// that retirement. Provider replacement closes the generation, not the caller's listener.
	require.EqualValues(t, 0, firstConn.closed.Load())
	_, err = oldListener.WriteTo([]byte{1}, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, firstConn.closed.Load())

	runtimes := fixture.runtimesSnapshot()
	require.Len(t, runtimes, 1)
	require.EqualValues(t, 1, runtimes[0].cleanupRuns.Load(), "old provider generation cleanup runs exactly once")
	require.EqualValues(t, 0, runtimes[0].closeCalls.Load(), "a started generation is released by its build scope, not direct Close")

	// The next demand must use the new provider object. It must not resurrect the retired one.
	newObject, loaded := fixture.manager.Outbound("provider-packet")
	require.True(t, loaded)
	require.NotSame(t, oldObject, newObject)
	newLazy := newObject.(*LazyOutbound[string])
	require.EqualValues(t, 0, newLazy.Builds(), "replacement stays cold until demand")
	newListener, err := newLazy.ListenPacket(ctx, M.Socksaddr{})
	require.NoError(t, err)
	require.NotNil(t, newListener)
	require.EqualValues(t, 1, old.Builds(), "the old object is never built again after provider replacement")
	require.EqualValues(t, 1, newLazy.Builds())
	require.Equal(t, LazyStateReady, newLazy.State())
	require.Equal(t, 1, newLazy.ExpansionObservation().Conns)
	runtimes = fixture.runtimesSnapshot()
	require.Len(t, runtimes, 2)
	require.EqualValues(t, 1, runtimes[0].packetCalls.Load())
	require.EqualValues(t, 1, runtimes[1].packetCalls.Load())
	require.EqualValues(t, 0, secondConn.closed.Load())

	// Closing the old listener releases only the old generation's tracking. The new generation
	// must remain pinned and usable; its own close reaches only its own delegated packet conn.
	require.NoError(t, oldListener.Close())
	require.EqualValues(t, 1, firstConn.closed.Load())
	require.Equal(t, 1, newLazy.ExpansionObservation().Conns)
	_, err = newListener.WriteTo([]byte{1}, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, secondConn.closed.Load())
	require.NoError(t, newListener.Close())
	require.EqualValues(t, 1, secondConn.closed.Load())
	require.Equal(t, 0, newLazy.ExpansionObservation().Conns)
	require.Equal(t, LazyStateReady, newLazy.State())
	require.Equal(t, LazyStateClosed, old.State())
}
