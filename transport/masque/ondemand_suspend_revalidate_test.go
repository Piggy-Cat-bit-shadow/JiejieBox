package masque

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/stretchr/testify/require"
)

func TestSuspendProposalRevalidatesCurrentReadyGeneration(t *testing.T) {
	cases := []struct {
		name       string
		invalidate func(*testing.T, *Client, *clientSession, context.CancelFunc)
		want       adapter.OnDemandSuspendDisposition
	}{
		{"configuration-withdrawn", func(t *testing.T, _ *Client, session *clientSession, _ context.CancelFunc) {
			require.NoError(t, session.updateConfiguration(Configuration{}))
		}, adapter.OnDemandSuspendConnecting},
		{"network-restarting", func(_ *testing.T, client *Client, _ *clientSession, _ context.CancelFunc) {
			client.httpClient = &transportHTTP.Client{}
			client.RestartSession()
		}, adapter.OnDemandSuspendConnecting},
		{"context-closed", func(_ *testing.T, _ *Client, _ *clientSession, cancel context.CancelFunc) {
			cancel()
		}, adapter.OnDemandSuspendInactive},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, session := newSafeSuspendTestClient()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			client.ctx = ctx
			session.lastActivity.Store(time.Now().Add(-2 * time.Minute).UnixNano())
			snapshot, before := client.OnDemandSuspendState()
			require.Equal(t, adapter.OnDemandSuspendReady, before)
			tc.invalidate(t, client, session, cancel)
			_, after := client.OnDemandSuspendState()
			require.Equal(t, tc.want, after)
			require.Same(t, session, client.current, "hold the old pointer in current while the state changes")
			require.False(t, client.TrySuspendOnDemandIdle(snapshot, time.Minute, func() bool { return true }),
				"the captured pointer alone does not preserve readiness")
			require.False(t, client.suspended)
		})
	}
}
