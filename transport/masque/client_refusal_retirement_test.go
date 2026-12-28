//go:build with_quic

package masque

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/stretchr/testify/require"
)

type retirementRefusalHandler struct {
	refusalReadyHandler
	got     chan error
	clients chan *Client
}

func (h *retirementRefusalHandler) UpdateTunnelTransport(_ context.Context, transport transportHTTP.TunnelTransport) {
	if transport != transportHTTP.TunnelTransportUnknown {
		return
	}
	select {
	case client := <-h.clients:
		select {
		case h.got <- client.RefusalError():
		default:
		}
	default:
	}
}

func TestRetirementHandlerWithoutQueuedClientDoesNotBlock(t *testing.T) {
	handler := &retirementRefusalHandler{got: make(chan error, 1), clients: make(chan *Client, 1)}
	done := make(chan struct{})
	go func() {
		handler.UpdateTunnelTransport(context.Background(), transportHTTP.TunnelTransportUnknown)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a retirement notification with no queued client blocked its caller")
	}
}

func TestRefusalErrorAfterFailedCarrierBeforeLoopRecordsIt(t *testing.T) {
	setMASQUESetupTimeout(t, 120*time.Millisecond)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		<-request.Context().Done()
	})
	handler := &retirementRefusalHandler{got: make(chan error, 1), clients: make(chan *Client, 1)}
	client := newAdmissionClientWithHandler(t, peer.address, handler, nil)
	handler.clients <- client
	select {
	case result := <-handler.got:
		t.Logf("carrier retired: refusal=%v typed=%v", result, adapter.IsEndpointNotReady(result))
		require.Eventually(t, func() bool {
			client.access.Lock()
			defer client.access.Unlock()
			return client.generationFailed && client.lastError != nil
		}, time.Second, time.Millisecond)
		client.access.Lock()
		failure := client.lastError
		client.access.Unlock()
		t.Logf("recorded failure=%v", failure)
		require.Error(t, result)
		require.False(t, adapter.IsEndpointNotReady(result),
			"a finished failed session must not look like fresh bring-up to the retirement handler")
	case <-time.After(5 * time.Second):
		t.Fatal("carrier did not finish")
	}
}
