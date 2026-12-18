package libbox

import (
	"context"
	"github.com/stretchr/testify/require"
	"io"
	"testing"
	"time"
)

type reviewBufferedStatus struct{ n int }

func (s *reviewBufferedStatus) Recv() (*int, error) {
	s.n++
	if s.n > 2 {
		return nil, io.EOF
	}
	// Model a message already available at the transport boundary when cancellation wins.
	n := s.n
	return &n, nil
}
func TestClosedSessionDoesNotAdmitBufferedUpdatesAlreadyInTransport(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionHoldServer{})
	c := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() { _ = c.Disconnect() })
	var session streamSession
	var seen []int
	err := subscribeStatus(c, &session, "review", false,
		func(context.Context, *commandServiceClient) (statusStream[int], error) {
			return &reviewBufferedStatus{}, nil
		},
		func(v *int) {
			seen = append(seen, *v)
			if *v == 1 {
				_ = session.Close()
			}
		},
		func(string) { t.Error("explicitly closed session reported an error") })
	require.NoError(t, err)
	select {
	case <-session.closeDone:
	case <-time.After(time.Second):
		t.Fatal("session failed to drain")
	}
	require.Equal(t, []int{1}, seen, "no new progress/status callback may be admitted after Close")
}
