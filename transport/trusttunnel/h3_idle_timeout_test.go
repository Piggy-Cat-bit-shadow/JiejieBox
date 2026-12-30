//go:build with_quic

package trusttunnel

// Shortened-timeout active-idle experiment for the H2/H3 timeout equivalence question.
//
// H3's QUIC MaxIdleTimeout is 600s and this client sends no keepalive. The QUIC idle timer counts
// packets, so an ACTIVE stream that is silent past the timeout loses its carrier. H2's server clears
// its read deadline while any stream is active, so the same active stream survives. The experiment
// sets the shared serverIdleTimeout to 500ms; the production default (600s) is restored afterwards.

import (
	"context"
	"io"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type activeIdleHandler struct {
	ready    chan struct{}
	canceled chan struct{}
	release  chan struct{}
}

func newActiveIdleHandler() *activeIdleHandler {
	return &activeIdleHandler{
		ready:    make(chan struct{}),
		canceled: make(chan struct{}),
		release:  make(chan struct{}),
	}
}

func (h *activeIdleHandler) NewConnection(ctx context.Context, conn *ServerConn, _ Metadata) {
	go func() {
		if _, err := conn.Write([]byte("ready")); err != nil {
			return
		}
		close(h.ready)
		select {
		case <-ctx.Done():
			close(h.canceled)
		case <-h.release:
		}
	}()
}

func (h *activeIdleHandler) NewPacketConnection(context.Context, N.PacketConn, Metadata) {}

func TestActiveSilentStreamTimeoutH2VsH3(t *testing.T) {
	previousTimeout := serverIdleTimeout.Load()
	serverIdleTimeout.Store(int64(500 * time.Millisecond))
	t.Cleanup(func() { serverIdleTimeout.Store(previousTimeout) })

	t.Run("h2 active stream survives the shortened idle timeout", func(t *testing.T) {
		handler := newActiveIdleHandler()
		t.Cleanup(func() { close(handler.release) })
		server := startTestService(t, ProtocolHTTP2, handler, UDPLimits{})
		client := server.newClient(t, ProtocolHTTP2, testPassword, &testDialer{}, nil)
		ctx := testContext(t)

		conn, err := client.DialContext(ctx, M.ParseSocksaddr("active-idle.test:443"))
		require.NoError(t, err)
		defer conn.Close()
		ready := make([]byte, len("ready"))
		_, err = io.ReadFull(conn, ready)
		require.NoError(t, err)
		<-handler.ready

		select {
		case <-handler.canceled:
			t.Fatal("the H2 active stream was ended by the server idle timeout")
		case <-time.After(1500 * time.Millisecond):
		}
		client.access.Lock()
		session := client.session
		client.access.Unlock()
		require.NotNil(t, session, "the H2 carrier disappeared during the active-idle wait")
		require.True(t, session.conn.alive(), "the H2 carrier was closed during the active-idle wait")
	})

	t.Run("h3 active silent stream dies at the QUIC idle timeout", func(t *testing.T) {
		handler := newActiveIdleHandler()
		t.Cleanup(func() { close(handler.release) })
		server := startTestService(t, ProtocolHTTP3, handler, UDPLimits{})
		client := server.newClient(t, ProtocolHTTP3, testPassword, &testDialer{}, nil)
		ctx := testContext(t)

		conn, err := client.DialContext(ctx, M.ParseSocksaddr("active-idle.test:443"))
		require.NoError(t, err)
		defer conn.Close()
		ready := make([]byte, len("ready"))
		_, err = io.ReadFull(conn, ready)
		require.NoError(t, err)
		<-handler.ready

		select {
		case <-handler.canceled:
		case <-time.After(4 * time.Second):
			t.Fatal("the H3 active-silent stream survived past the shortened QUIC idle timeout")
		}

		client.access.Lock()
		session := client.session
		client.access.Unlock()
		if session != nil {
			t.Logf("client carrier alive after the server closed the quiet connection: %v", session.conn.alive())
		}
	})
}

// A CONNECT stream that is actively transferring is not idle. This loop crosses the shortened
// server deadline several times while carrying echo traffic, checking that neither the HTTP/3
// layer IdleTimeout (stopped while the stream is active) nor QUIC MaxIdleTimeout (reset by every
// packet) terminates an active tunnel. The contrast is TestActiveSilentStreamTimeoutH2VsH3, where
// only the H3 stream stays packet-silent and is not rescued by a keepalive.
func TestActiveTrafficSurvivesShortenedServerIdleTimeout(t *testing.T) {
	previousTimeout := serverIdleTimeout.Load()
	serverIdleTimeout.Store(int64(500 * time.Millisecond))
	t.Cleanup(func() { serverIdleTimeout.Store(previousTimeout) })

	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			server := startTestServer(t, protocol)
			echo := startEchoServer(t)
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)
			conn, err := client.DialContext(testContext(t), echo)
			require.NoError(t, err)
			defer conn.Close()
			for i := 0; i < 15; i++ {
				echoSequential(t, conn, 1024)
				time.Sleep(100 * time.Millisecond)
			}
		})
	}
}
