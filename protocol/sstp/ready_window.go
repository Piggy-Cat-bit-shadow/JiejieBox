package sstp

// R2-62 (LX SPEC-110 section 15, H1-H6): without on_demand a connection that
// comes while the tunnel is coming up waits for it within the bring-up window
// of the endpoint instead of being refused at once.

import (
	"context"

	"github.com/sagernet/sing-box/common/lxready"
)

// waitUp stands at the top of waitForTunnel. It returns nil when the dial is
// the endpoint's to judge (ready, or refused in its own words) and the error
// of ctx when ctx ended the wait. A delay measurement does not wait. The
// endpoint keeps no sign of its start, so a dial before post-start opens the
// window too.
func (c *ClientEndpoint) waitUp(ctx context.Context) error {
	if c.onDemand {
		return nil
	}
	window := lxready.WindowOf(c)
	generation := window.Generation()
	if c.client.Ready() {
		window.ReadySince(generation)
		return nil
	}
	if !lxready.Held(ctx) {
		return nil
	}
	return window.Wait(ctx, c)
}
