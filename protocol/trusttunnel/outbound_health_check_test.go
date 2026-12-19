package trusttunnel

// P3-T03: the health_check option is not just decoded - it reaches the client that owns the
// session. The transport package pins what the flag does (transport/trusttunnel/client_health_check_test.go);
// these cases pin the outbound seam in between: option.TrustTunnelOutboundOptions.HealthCheck ->
// transfer.NewClient(ClientOptions{HealthCheck: ...}). The client's field is unexported (and its
// effect needs a 30 s silent session to observe through the public API), so the assertion reads the
// field value the same way other tests in this repository inspect private state.

import (
	"context"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

func TestTrustTunnelOutboundWiresHealthCheckToClient(t *testing.T) {
	cases := []struct {
		name        string
		healthCheck bool
	}{
		{"default (absent)", false},
		{"explicit false", false},
		{"enabled", true},
	}
	for _, testCase := range cases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			options := validOutboundOptions()
			options.HealthCheck = testCase.healthCheck
			created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().Logger(), "tt-health", options)
			require.NoError(t, err)
			outbound := created.(*Outbound)
			t.Cleanup(func() { _ = outbound.Close() })
			require.NotNil(t, outbound.client)

			field := reflect.ValueOf(outbound.client).Elem().FieldByName("healthCheck")
			require.True(t, field.IsValid(), "the client has no healthCheck field to wire the option into")
			require.Equal(t, testCase.healthCheck, field.Bool(),
				"option.TrustTunnelOutboundOptions.HealthCheck did not reach the client")
		})
	}
}
