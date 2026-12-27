package adapter

import "context"

// EndpointReadyWaiter is implemented by an endpoint whose tunnel comes up in the background after
// its start stages, so a dial right after the start is refused. The `tools` commands start only the
// endpoint of -o (and the endpoints it depends on) themselves and wait through this interface
// before they dial. WaitEndpointReady returns nil once the tunnel carries traffic, the context's
// error otherwise.
type EndpointReadyWaiter interface {
	WaitEndpointReady(ctx context.Context) error
}
