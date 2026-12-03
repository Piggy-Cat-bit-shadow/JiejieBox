//go:build with_tailscale

package tailscale

import (
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/tailscale/net/tstun"
	"github.com/sagernet/tailscale/wgengine"

	"github.com/stretchr/testify/require"
)

// fakeReturnPath records every batch it is offered, so a test can tell whether the engine still
// holds it after a detach.
type fakeReturnPath struct {
	calls    atomic.Int32
	headroom int
}

func (f *fakeReturnPath) ReturnHeadroom() int { return f.headroom }

func (f *fakeReturnPath) ReturnPackets(packets [][]byte) [][]byte {
	f.calls.Add(1)
	return nil // consume everything, like a live dispatcher writing back
}

// fakeEngine is the exported engine surface these tests drive. The embedded nil interface
// satisfies the rest of wgengine.ExportedUserspaceEngine; every method the endpoint's return-path
// code calls is overridden here.
type fakeEngine struct {
	wgengine.ExportedUserspaceEngine
	returnPath tstun.ReturnPath
}

func (f *fakeEngine) SetReturnPath(returnPath tstun.ReturnPath) error {
	f.returnPath = returnPath
	return nil
}

// DetachReturn must take the path away from the ENGINE, not just from this endpoint's record. The
// engine offers every decrypted batch to the path it last stored and upstream has no clear call, so
// without a replacement sink the released object keeps being called after the dispatcher dropped it
// - the resource-ownership bug - which is what this asserts against.
func TestTheEngineStopsHoldingTheReturnPathWhenDetached(t *testing.T) {
	engine := &fakeEngine{}
	endpoint := &Endpoint{wgEngine: engine}

	counting := &fakeReturnPath{}
	require.NoError(t, endpoint.AttachReturn(counting))
	require.Same(t, tstun.ReturnPath(counting), engine.returnPath, "attach must install the path in the engine")

	require.NoError(t, endpoint.DetachReturn(counting))
	require.Nil(t, endpoint.returnPath, "the endpoint no longer owns a return path")
	require.NotNil(t, engine.returnPath, "the engine cannot be given nil: upstream dereferences it")
	require.IsType(t, detachedReturnPath{}, engine.returnPath, "the engine must hold a sink, not the released path")

	// Behavioural proof: what the engine holds cannot reach the released object any more.
	before := counting.calls.Load()
	unconsumed := engine.returnPath.ReturnPackets([][]byte{{0x45, 0, 0, 20}})
	require.Zero(t, counting.calls.Load()-before, "a detached return path must not be handed anything")
	require.Len(t, unconsumed, 1, "the sink reports the batch unconsumed, like a closed dispatcher")
	require.Zero(t, engine.returnPath.ReturnHeadroom(), "the sink asks for no space in front of the packet")
}

// A detach naming a path this endpoint does not own is a no-op: the live path must stay attached,
// otherwise a stale detach from a previous port would silently stop delivery for the current one.
func TestDetachReturnIgnoresAPathItDoesNotOwn(t *testing.T) {
	engine := &fakeEngine{}
	endpoint := &Endpoint{wgEngine: engine}

	live := &fakeReturnPath{}
	require.NoError(t, endpoint.AttachReturn(live))

	require.NoError(t, endpoint.DetachReturn(&fakeReturnPath{}))
	require.Same(t, tun.Return(live), endpoint.returnPath)
	require.Same(t, tstun.ReturnPath(live), engine.returnPath)

	// Attach after detach must work, and must replace the sink.
	require.NoError(t, endpoint.DetachReturn(live))
	require.IsType(t, detachedReturnPath{}, engine.returnPath)
	next := &fakeReturnPath{headroom: 4}
	require.NoError(t, endpoint.AttachReturn(next))
	require.Same(t, tstun.ReturnPath(next), engine.returnPath)
}
