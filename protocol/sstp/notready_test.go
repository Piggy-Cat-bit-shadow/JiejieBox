package sstp

import (
	"testing"

	extsstp "github.com/sagernet/sing-sstp"
)

func TestEndpointNotReadyReporterState(t *testing.T) {
	endpoint := &ClientEndpoint{client: &extsstp.Client{}}
	if !endpoint.EndpointNotReady() {
		t.Fatal("a not-started ordinary tunnel must report not-ready")
	}
	endpoint.onDemand = true
	if endpoint.EndpointNotReady() {
		t.Fatal("on_demand waits instead of refusing and must report false")
	}
}
