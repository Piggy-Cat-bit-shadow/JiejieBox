package openvpn

import "github.com/sagernet/sing-box/adapter"

var _ adapter.EndpointNotReadyReporter = (*ClientEndpoint)(nil)

// EndpointNotReady reports the immediate ordinary-dial refusal while the tunnel is coming
// up. on_demand waits instead and a terminal error is not a tunnel that is coming up.
func (c *ClientEndpoint) EndpointNotReady() bool {
	if c.onDemand {
		return false
	}
	c.statusAccess.Lock()
	terminalError := c.terminalError
	c.statusAccess.Unlock()
	return terminalError == "" && (!c.ready() || !c.client.Ready())
}
