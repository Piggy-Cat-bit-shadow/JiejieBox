package libbox

// Regression for the standalone connection reference count lost when the fork's lease-based
// connection ownership was merged over upstream 4bdaae33a9. A standalone client auto-connects and
// shares that connection across concurrent calls; a completed unary call must not close the
// connection a sibling stream is still using.

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type standaloneLeaseTestHandler struct {
	errors chan string
}

func (h *standaloneLeaseTestHandler) OnProgress(NetworkQualityProgress) {}
func (h *standaloneLeaseTestHandler) OnResult(NetworkQualityResult)     {}
func (h *standaloneLeaseTestHandler) OnError(message string) {
	select {
	case h.errors <- message:
	default:
	}
}

func TestStandaloneSharedConnectionSurvivesACompletedSiblingCall(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionHoldServer{})
	client := NewStandaloneCommandClient()
	t.Cleanup(func() { _ = client.Disconnect() })

	handler := &standaloneLeaseTestHandler{errors: make(chan string, 1)}
	session, err := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
	require.NoError(t, err)
	require.NotNil(t, session)
	defer session.Close()

	startedAt, err := client.GetStartedAt()
	require.NoError(t, err)
	require.NotZero(t, startedAt)

	// The unary call's lease release must not tear down the connection that still carries the
	// network-quality stream. Before the refcount was restored the stream ended here with
	// "client connection is closing" and delivered OnError.
	select {
	case message := <-handler.errors:
		t.Fatalf("the sibling stream ended after the unary call completed: %q", message)
	case <-time.After(500 * time.Millisecond):
	}

	session.Close()
	if startedAt == 0 {
		t.Fatal("unreachable")
	}
}
