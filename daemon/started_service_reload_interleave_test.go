package daemon

// The reload interleaving of the explicit close-all reclaim.
//
// # The exact window
//
// CloseAllConnections captures the running Instance under serviceAccess, runs both close passes,
// releases the lock, and only THEN looks up the oomkiller service in the captured instance's own
// context. A reload can publish a replacement Instance in that window. If the lookup used
// s.instance/s.ctx instead of the captured instance, the request would land on the replacement:
// the new instance would run a reclaim for connections it never closed, and the old instance's
// close would be silently uncovered.
//
// The test makes the window deterministic without a sleep or a new production seam: the captured
// instance's context is wrapped so that resolving the service registry publishes the replacement
// at exactly the lookup the delivery performs, then returns the OLD registry. That is the same
// instruction the production code executes; the test only controls when the reload lands.

import (
	"context"
	"sync"
	"testing"

	"github.com/sagernet/sing/common"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// serviceRegistryKey is the exact context key service.FromContext resolves. Comparing against it
// (rather than "the first Value call") keeps the hook tied to the one lookup under test.
var serviceRegistryKey any = common.DefaultValue[*singservice.Registry]()

// publishingContext runs publish just before the wrapped context resolves the service registry,
// i.e. between the daemon's capture of the instance and its delivery of the reclaim request.
type publishingContext struct {
	context.Context
	publish func()
	once    sync.Once
}

func (c *publishingContext) Value(key any) any {
	if key == serviceRegistryKey {
		c.once.Do(c.publish)
	}
	return c.Context.Value(key)
}

func TestCloseAllConnectionsDeliversToTheCapturedInstanceAcrossAReload(t *testing.T) {
	ctxA, reclaimA := newReclaimTestOOMService(t)
	ctxB, reclaimB := newReclaimTestOOMService(t)

	started := &StartedService{}
	published := make(chan struct{})
	instanceA := &Instance{}
	instanceA.ctx = &publishingContext{
		Context: ctxA,
		publish: func() {
			// The replacement is published at the delivery lookup, after the daemon has already
			// captured instanceA and finished both close passes.
			started.serviceAccess.Lock()
			started.setInstanceLocked(&Instance{ctx: ctxB})
			started.serviceAccess.Unlock()
			close(published)
		},
	}
	started.serviceAccess.Lock()
	started.setInstanceLocked(instanceA)
	started.serviceAccess.Unlock()

	_, err := started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	select {
	case <-published:
	default:
		t.Fatal("the reload did not land inside the capture-to-delivery window")
	}

	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests(),
		"the close that captured the old instance must deliver to the old instance's policy")
	require.Zero(t, reclaimB.PostCloseReclaimRequests(),
		"the replacement must not reclaim for connections it never closed")

	// The old instance is not revived: the next close-all captures the published replacement.
	_, err = started.CloseAllConnections(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, uint64(1), reclaimA.PostCloseReclaimRequests(),
		"a later close-all must not re-use the retired instance")
	require.Equal(t, uint64(1), reclaimB.PostCloseReclaimRequests())

	// The replacement is what the daemon now reports as current; the retired instance owns no
	// path back into the new one. (The stopped-instance refusal itself is pinned in the oomkiller
	// package, where the timer lifecycle is reachable: an armed request is dropped by stop and an
	// in-flight pass is cancelled at its first layer boundary.)
	started.serviceAccess.RLock()
	current := started.instance
	started.serviceAccess.RUnlock()
	require.NotSame(t, instanceA, current,
		"the capture must not keep the retired instance installed")
}
