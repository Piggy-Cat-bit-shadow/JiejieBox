package masque

// R3-B45 / R2-33: the tunnel of masque-client comes up in the background after post-start, and a
// dial before that is refused as "endpoint is not ready yet". The `tools` commands start the
// endpoint of -o themselves and wait for the tunnel here before they dial.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

var _ adapter.EndpointReadyWaiter = (*ClientEndpoint)(nil)

// WaitEndpointReady waits until the tunnel is up, as a dial does: an on_demand tunnel is resumed.
// The deadline is the caller's.
func (c *ClientEndpoint) WaitEndpointReady(ctx context.Context) error {
	if c.onDemand {
		c.client.Resume()
	}
	return c.client.WaitReady(ctx)
}
