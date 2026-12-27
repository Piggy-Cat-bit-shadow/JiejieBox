package ikev2

import (
	"testing"

	extikev2 "github.com/sagernet/sing-ikev2"
)

func TestEndpointNotReadyReporterState(t *testing.T) {
	endpoint := &ClientEndpoint{client: &extikev2.Client{}}
	endpoint.state.Store(&clientState{})
	if !endpoint.EndpointNotReady() {
		t.Fatal("a not-started ordinary tunnel must report not-ready")
	}
	endpoint.onDemand = true
	if endpoint.EndpointNotReady() {
		t.Fatal("on_demand waits instead of refusing and must report false")
	}
}
