package masque

import (
	"context"
	"errors"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func newRefusalErrorClient() *Client {
	return &Client{ctx: context.Background(), stateUpdated: make(chan struct{})}
}

func TestRefusalErrorOnlyTypesFreshBringUp(t *testing.T) {
	t.Run("fresh bring-up is typed", func(t *testing.T) {
		client := newRefusalErrorClient()
		require.ErrorIs(t, client.RefusalError(), adapter.ErrEndpointNotReady)
		require.False(t, client.Ready())
	})
	t.Run("current session still becoming ready is typed", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.current = &clientSession{}
		require.ErrorIs(t, client.RefusalError(), adapter.ErrEndpointNotReady)
	})
	t.Run("recorded failure stays untyped and private", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.lastError = errors.New("authentication rejected for secret-user")
		err := client.RefusalError()
		require.Error(t, err)
		require.False(t, adapter.IsEndpointNotReady(err))
		require.EqualError(t, err, "endpoint is not ready yet")
		require.NotContains(t, err.Error(), "authentication")
		require.NotContains(t, err.Error(), "secret-user")
	})
	t.Run("suspended and restarting stay untyped", func(t *testing.T) {
		for _, testCase := range []struct {
			name  string
			apply func(*Client)
		}{
			{"suspended", func(client *Client) { client.suspended = true }},
			{"restarting", func(client *Client) { client.restarting = true }},
		} {
			client := newRefusalErrorClient()
			testCase.apply(client)
			err := client.RefusalError()
			require.EqualError(t, err, "endpoint is not ready yet", testCase.name)
			require.False(t, adapter.IsEndpointNotReady(err), testCase.name)
		}
	})
	t.Run("closed stays untyped", func(t *testing.T) {
		client := newRefusalErrorClient()
		ctx, cancel := context.WithCancel(context.Background())
		client.ctx = ctx
		cancel()
		err := client.RefusalError()
		require.EqualError(t, err, "endpoint is not ready yet")
		require.False(t, adapter.IsEndpointNotReady(err))
	})
	t.Run("ready returns nil", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.current = &clientSession{}
		client.current.state.Store(&sessionState{ready: true})
		require.True(t, client.Ready())
		require.NoError(t, client.RefusalError())
	})
	t.Run("nil receiver keeps generic refusal", func(t *testing.T) {
		var client *Client
		err := client.RefusalError()
		require.Error(t, err)
		require.False(t, adapter.IsEndpointNotReady(err))
	})
	t.Run("zero-value non-nil client keeps generic refusal", func(t *testing.T) {
		var client Client
		err := client.RefusalError()
		require.EqualError(t, err, "endpoint is not ready yet")
		require.False(t, adapter.IsEndpointNotReady(err))
	})
}
