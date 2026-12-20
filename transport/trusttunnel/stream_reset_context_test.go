package trusttunnel

// A CONNECT stream is independently cancellable in both carriers: HTTP/2 RST_STREAM and HTTP/3
// RESET_STREAM/STOP_SENDING end that stream without affecting the session. The handler's context
// must observe that cancellation on both carriers, or a reset during a slow target dial leaves the
// dial running on HTTP/3 only. The response half-close is a different event: it cancels the HTTP/3
// request context as a side effect of quic-go's send-side context, and must not end the tunnel.

import (
	"context"
	"errors"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type tunnelContextProbeHandler struct {
	started chan context.Context
	release chan struct{}
}

func newTunnelContextProbeHandler() *tunnelContextProbeHandler {
	return &tunnelContextProbeHandler{
		started: make(chan context.Context, 1),
		release: make(chan struct{}),
	}
}

func (h *tunnelContextProbeHandler) NewConnection(ctx context.Context, _ *ServerConn, _ Metadata) {
	select {
	case h.started <- ctx:
	default:
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-h.release:
		}
	}()
}

func (h *tunnelContextProbeHandler) NewPacketConnection(context.Context, N.PacketConn, Metadata) {}

func TestStreamResetCancelsServerTunnelContext(t *testing.T) {
	for _, protocol := range clientProtocols() {
		protocol := protocol
		t.Run(protocol, func(t *testing.T) {
			probe := newTunnelContextProbeHandler()
			t.Cleanup(func() { close(probe.release) })

			server := startTestService(t, protocol, probe, UDPLimits{})
			client := server.newClient(t, protocol, testPassword, &testDialer{}, nil)

			dialCtx, cancelDial := context.WithCancel(testContext(t))
			defer cancelDial()
			result := make(chan error, 1)
			go func() {
				_, err := client.DialContext(dialCtx, M.ParseSocksaddr("reset-context.test:443"))
				result <- err
			}()

			var tunnelCtx context.Context
			select {
			case tunnelCtx = <-probe.started:
			case <-time.After(5 * time.Second):
				t.Fatal("the server handler never received the CONNECT")
			}

			cancelDial()
			select {
			case err := <-result:
				require.Error(t, err)
				require.True(t, errors.Is(err, context.Canceled), "the caller's error: %v", err)
			case <-time.After(5 * time.Second):
				t.Fatal("the client's DialContext did not return after its context was cancelled")
			}

			select {
			case <-tunnelCtx.Done():
			case <-time.After(2 * time.Second):
				t.Fatal("the server handler's context is still alive after the client reset the CONNECT stream")
			}
		})
	}
}
