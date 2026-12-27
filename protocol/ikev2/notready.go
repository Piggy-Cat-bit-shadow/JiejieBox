package ikev2

import "github.com/sagernet/sing-box/adapter"

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady reports the immediate ordinary-dial refusal while the tunnel is coming
// up. on_demand waits instead and a terminal error is not a tunnel that is coming up.
func (c *ClientEndpoint) EndpointNotReady() bool {
	if c.onDemand || c.client.Status().TerminalError != nil {
		return false
	}
	return !c.ready() || !c.client.Ready()
}
