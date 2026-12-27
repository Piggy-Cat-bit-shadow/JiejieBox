package openconnect

import "github.com/sagernet/sing-box/adapter"

var _ adapter.EndpointNotReadyReporter = (*Endpoint)(nil)

// EndpointNotReady reports the immediate ordinary-dial refusal while the tunnel is coming
// up. on_demand waits instead and a terminal error is not a tunnel that is coming up.
func (e *Endpoint) EndpointNotReady() bool {
	if e.onDemand {
		return false
	}
	e.statusAccess.Lock()
	terminalError := e.terminalError
	e.statusAccess.Unlock()
	return terminalError == "" && (!e.ready() || !e.client.Ready())
}
