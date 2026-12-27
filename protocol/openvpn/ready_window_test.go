package openvpn

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// R2-62: ordinary startup must wait in the endpoint's one bring-up window;
// a delay measurement, a dial before post-start and the on_demand path keep
// their own behaviour. No packet is sent: the endpoint is never started.
func TestR2R62NormalStartUsesBringUpWindow(t *testing.T) {
	trustAnchor, _ := serverTLSMaterial(t)
	endpoint, err := NewClientEndpoint(endpointTestContext(), nil, log.NewNOPFactory().Logger(), "r262-openvpn",
		option.OpenVPNClientEndpointOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1},
			Network:       "tcp",
			TLS:           &option.OpenVPNOutboundTLSOptions{Certificate: trustAnchor},
		})
	require.NoError(t, err)
	clientEndpoint := endpoint.(*ClientEndpoint)
	t.Cleanup(func() { _ = clientEndpoint.client.Close() })

	clientEndpoint.state.Store(&clientState{started: true})
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	start := time.Now()
	err = clientEndpoint.waitReady(ctx)
	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.GreaterOrEqual(t, time.Since(start), 30*time.Millisecond)

	start = time.Now()
	err = clientEndpoint.waitReady(urltest.WithMeasureContext(context.Background()))
	require.EqualError(t, err, "endpoint is not ready yet")
	require.Less(t, time.Since(start), 100*time.Millisecond)

	clientEndpoint.state.Store(&clientState{started: false})
	start = time.Now()
	err = clientEndpoint.waitReady(context.Background())
	require.EqualError(t, err, "endpoint is not ready yet")
	require.Less(t, time.Since(start), 100*time.Millisecond)

	clientEndpoint.onDemand = true
	clientEndpoint.state.Store(&clientState{started: true})
	ctx, cancel = context.WithTimeout(context.Background(), 40*time.Millisecond)
	start = time.Now()
	err = clientEndpoint.waitReady(ctx)
	cancel()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.GreaterOrEqual(t, time.Since(start), 30*time.Millisecond)
}
