package masque

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

func newRefusalErrorClient() *Client {
	return &Client{ctx: context.Background(), stateUpdated: make(chan struct{})}
}

type refusalReadyHandler struct{}

func (refusalReadyHandler) UpdateConfiguration(Configuration) error { return nil }
func (refusalReadyHandler) WriteInboundBuffers([]*buf.Buffer) error { return nil }
func (refusalReadyHandler) FrontHeadroom() int                      { return 0 }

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
	t.Run("retiring carrier is not fresh bring-up", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.current = &clientSession{client: client, retiring: true}
		err := client.RefusalError()
		require.EqualError(t, err, "endpoint is not ready yet")
		require.False(t, adapter.IsEndpointNotReady(err))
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
	t.Run("recorded failure stays untyped when retry clears lastError", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.lastError = errors.New("authentication rejected for secret-user")
		client.generationFailed = true // what loop() records when that attempt fails
		client.lastError = nil         // what loop() does at the START of the retry
		err := client.RefusalError()
		require.EqualError(t, err, "endpoint is not ready yet")
		require.False(t, adapter.IsEndpointNotReady(err))
		require.NotContains(t, err.Error(), "authentication")
		require.NotContains(t, err.Error(), "secret-user")
	})
	t.Run("pending WaitReady clear does not reopen typed bring-up", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.lastError = errors.New("authentication rejected")
		client.generationFailed = true
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		require.ErrorIs(t, client.WaitReady(ctx), context.Canceled)
		require.NoError(t, client.lastError, "WaitReady must have cleared the pending retry error")
		err := client.RefusalError()
		require.EqualError(t, err, "endpoint is not ready yet")
		require.False(t, adapter.IsEndpointNotReady(err))
	})
	t.Run("ready with sticky failure still returns nil", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.handler = refusalReadyHandler{}
		client.generationFailed = true
		client.current = &clientSession{client: client}
		require.NoError(t, client.current.updateConfiguration(Configuration{
			Address: []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")},
		}))
		require.True(t, client.Ready())
		require.True(t, client.generationFailed, "the late ready callback no longer clears the sticky failure")
		require.NoError(t, client.RefusalError())
	})
	t.Run("new carrier generation resets sticky failure", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.generationFailed = true
		client.current = &clientSession{client: client}
		client.access.Lock()
		client.startCarrierGenerationLocked() // the same transition connect() performs
		client.access.Unlock()
		require.ErrorIs(t, client.RefusalError(), adapter.ErrEndpointNotReady)
	})
	t.Run("stale ready callback cannot clear newer failure or replacement", func(t *testing.T) {
		client := newRefusalErrorClient()
		client.handler = refusalReadyHandler{}
		oldSession := &clientSession{client: client}
		client.current = oldSession
		client.access.Lock()
		updateDone := make(chan error, 1)
		go func() {
			updateDone <- oldSession.updateConfiguration(Configuration{
				Address: []netip.Prefix{netip.MustParsePrefix("192.0.2.1/32")},
			})
		}()
		require.Eventually(t, func() bool { return oldSession.loadState().ready }, time.Second, time.Millisecond)
		// updateConfiguration has published ready under s.access and is now
		// waiting for c.access. Record a newer failure and replacement session
		// before allowing its post-ready callback to continue.
		client.lastError = errors.New("late authentication/stream failure")
		client.generationFailed = true
		client.current = &clientSession{client: client}
		client.access.Unlock()
		require.NoError(t, <-updateDone)
		require.Error(t, client.lastError, "the stale callback must not clear the newer error")
		require.True(t, client.generationFailed, "the stale callback must not clear the newer failure flag")
		err := client.RefusalError()
		require.EqualError(t, err, "endpoint is not ready yet")
		require.False(t, adapter.IsEndpointNotReady(err))
	})
}

func TestRefusalErrorReadyWinsOverStaleRecordedFailure(t *testing.T) {
	client := newRefusalErrorClient()
	client.current = &clientSession{}
	client.current.state.Store(&sessionState{ready: true})
	client.lastError = errors.New("stale authentication failure for secret-user")

	require.True(t, client.Ready())
	require.NoError(t, client.RefusalError(),
		"a live ready carrier must not be refused because an older attempt left lastError")
	require.True(t, client.Ready())
}

func TestRefusalErrorConcurrentReadyAndStaleLastError(t *testing.T) {
	client := newRefusalErrorClient()
	client.current = &clientSession{}
	client.current.state.Store(&sessionState{ready: true})

	stopWriter := make(chan struct{})
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		stale := []error{
			errors.New("stale authentication failure for secret-user-a"),
			errors.New("stale authentication failure for secret-user-b"),
		}
		for iteration := 0; ; iteration++ {
			select {
			case <-stopWriter:
				return
			default:
			}
			client.access.Lock()
			client.lastError = stale[iteration%len(stale)]
			client.access.Unlock()
		}
	}()

	var readers sync.WaitGroup
	failures := make(chan error, 8)
	for reader := 0; reader < 8; reader++ {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for iteration := 0; iteration < 2000; iteration++ {
				if !client.Ready() {
					failures <- errors.New("Ready returned false for a live ready session")
					return
				}
				if err := client.RefusalError(); err != nil {
					failures <- errors.New("RefusalError returned an error for a live ready session")
					return
				}
			}
		}()
	}
	readers.Wait()
	close(stopWriter)
	<-writerDone
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
}
