package openvpn

import "testing"

func TestEndpointNotReadyReporterState(t *testing.T) {
	endpoint := &ClientEndpoint{}
	endpoint.state.Store(&clientState{})
	if !endpoint.EndpointNotReady() {
		t.Fatal("a not-started ordinary tunnel must report not-ready")
	}
	endpoint.onDemand = true
	if endpoint.EndpointNotReady() {
		t.Fatal("on_demand waits instead of refusing and must report false")
	}
	endpoint.onDemand = false
	endpoint.statusAccess.Lock()
	endpoint.terminalError = "bad credentials"
	endpoint.statusAccess.Unlock()
	if endpoint.EndpointNotReady() {
		t.Fatal("a terminal error is not a tunnel that is coming up")
	}
}
