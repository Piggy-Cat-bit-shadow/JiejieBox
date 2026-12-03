package anytls

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	singanytls "github.com/sagernet/sing-anytls"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/tls"

	"github.com/stretchr/testify/require"
)

// These tests pin the pending-decision prologue contract (QP2-02, decision b):
//
// A first Read shorter than the 32-byte AnyTLS password is only a delivery
// boundary, never a protocol identity. The wrapper keeps reading until it has
// 32 bytes under ONE fixed pre-authentication deadline and only then lets
// sing-anytls decide. A partial prologue that reaches the deadline is handed to
// the fallback byte for byte, with the probe deadline cleared so the fallback is
// no longer governed by it. A complete wrong password still falls back
// immediately, and a zero-byte timeout still closes.

const testProloguePassword = "prologue-split-password"

// recordingFallback counts fallback invocations and records every byte the
// fallback connection delivers. It never writes, so any byte the client reads
// can only come from an authenticated AnyTLS session.
type recordingFallback struct {
	access sync.Mutex
	calls  int
	data   []byte
	read   chan struct{}
}

func newRecordingFallback() *recordingFallback {
	return &recordingFallback{read: make(chan struct{}, 16)}
}

func (h *recordingFallback) NewConnectionEx(_ context.Context, conn net.Conn, _ M.Socksaddr, _ M.Socksaddr, onClose N.CloseHandlerFunc) {
	h.access.Lock()
	h.calls++
	h.access.Unlock()
	defer conn.Close()
	buffer := make([]byte, 256)
	for {
		n, err := conn.Read(buffer)
		if n > 0 {
			h.access.Lock()
			h.data = append(h.data, buffer[:n]...)
			h.access.Unlock()
			select {
			case h.read <- struct{}{}:
			default:
			}
		}
		if err != nil {
			if onClose != nil {
				onClose(err)
			}
			return
		}
	}
}

func (h *recordingFallback) snapshot() (int, []byte) {
	h.access.Lock()
	defer h.access.Unlock()
	return h.calls, append([]byte(nil), h.data...)
}

func (h *recordingFallback) callCount() int {
	h.access.Lock()
	defer h.access.Unlock()
	return h.calls
}

func (h *recordingFallback) receivedBytes() []byte {
	_, data := h.snapshot()
	return data
}

const (
	testCommandSettings = 4
	testFrameOverhead   = 7
)

func anytlsTestFrame(command byte, streamID uint32, payload []byte) []byte {
	frame := make([]byte, testFrameOverhead+len(payload))
	frame[0] = command
	binary.BigEndian.PutUint32(frame[1:5], streamID)
	binary.BigEndian.PutUint16(frame[5:7], uint16(len(payload)))
	copy(frame[7:], payload)
	return frame
}

// authenticatedPrologue returns what a minimal authenticated AnyTLS client sends
// after the password: a zero padding length and a settings frame. The settings
// frame is what makes the server write back, which is the observable proof that
// the connection was authenticated (the fallback handler never writes).
func authenticatedPrologue() []byte {
	prologue := []byte{0, 0}
	prologue = append(prologue, anytlsTestFrame(testCommandSettings, 0, []byte("v=2"))...)
	return prologue
}

func startPrologueService(t *testing.T, fallback *recordingFallback) *singanytls.Service {
	t.Helper()
	service, err := singanytls.NewService(testProloguePassword, singanytls.ServiceOptions{
		Handler:         discardHandler{},
		FallbackHandler: fallback,
	})
	require.NoError(t, err)
	return service
}

// TestPrologueSplitWithinBudgetAuthenticates splits the 32-byte password at
// 1, 2, 8, 16 and 31 bytes. A Read boundary is not a protocol boundary: the
// wrapper must collect the password under one fixed budget and authenticate.
// Zero fallback calls is the direct assertion; the server's settings response
// proves the authenticated path ran.
func TestPrologueSplitWithinBudgetAuthenticates(t *testing.T) {
	password := sha256.Sum256([]byte(testProloguePassword))
	for _, split := range []int{1, 2, 8, 16, 31} {
		t.Run(fmt.Sprintf("split-%d", split), func(t *testing.T) {
			fallback := newRecordingFallback()
			service := startPrologueService(t, fallback)

			client, server := net.Pipe()
			t.Cleanup(func() {
				_ = client.Close()
				_ = server.Close()
			})
			wrapped := newFirstReadTimeoutConn(&plainTLSConn{Conn: server}, 2*time.Second)
			serveDone := make(chan error, 1)
			go func() {
				serveDone <- service.NewConnection(context.Background(), wrapped, M.Socksaddr{}, nil)
			}()

			go func() {
				if _, err := client.Write(password[:split]); err != nil {
					return
				}
				// Long enough for the split to be a real delivery boundary,
				// far shorter than the probe budget.
				time.Sleep(50 * time.Millisecond)
				remainder := append(append([]byte(nil), password[split:]...), authenticatedPrologue()...)
				_, _ = client.Write(remainder)
			}()

			require.NoError(t, client.SetReadDeadline(time.Now().Add(2*time.Second)))
			response := make([]byte, 1)
			_, err := client.Read(response)
			require.NoError(t, err,
				"a password split at %d bytes must authenticate once the remainder arrives within the budget", split)
			require.Zero(t, fallback.callCount(),
				"a split at %d bytes must not be treated as a non-AnyTLS client", split)

			_ = client.Close()
			select {
			case <-serveDone:
			case <-time.After(2 * time.Second):
			}
		})
	}
}

// TestPrologueWrongCredentialsFallBackImmediately: a COMPLETE wrong password is
// immediately identifiable. It must reach fallback well before the probe budget,
// byte for byte.
func TestPrologueWrongCredentialsFallBackImmediately(t *testing.T) {
	fallback := newRecordingFallback()
	service := startPrologueService(t, fallback)

	client, server := net.Pipe()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	wrapped := newFirstReadTimeoutConn(&plainTLSConn{Conn: server}, 5*time.Second)
	go func() {
		_ = service.NewConnection(context.Background(), wrapped, M.Socksaddr{}, nil)
	}()

	wrong := sha256.Sum256([]byte("not-the-password"))
	payload := append(wrong[:], []byte("GET / HTTP/1.1\r\n\r\n")...)
	started := time.Now()
	_, err := client.Write(payload)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return len(fallback.receivedBytes()) == len(payload)
	}, time.Second, 5*time.Millisecond,
		"complete wrong credentials must fall back without waiting for the probe deadline")
	require.Less(t, time.Since(started), 2*time.Second,
		"the fallback happened only after the probe budget elapsed")
	require.Equal(t, payload, fallback.receivedBytes(),
		"the fallback must receive the prologue byte for byte")
}

// TestPrologueShortFirstPacketTimeoutHandsOff: a peer that sends fewer than 32
// bytes and then stops is held in the pending-decision state until the FIXED
// deadline, not handed to fallback on the first short delivery. At the deadline
// the bytes are handed over unchanged and the probe deadline is cleared, so a
// later write from the same peer reaches the fallback and is not killed by the
// expired probe deadline.
func TestPrologueShortFirstPacketTimeoutHandsOff(t *testing.T) {
	const probeBudget = 250 * time.Millisecond
	fallback := newRecordingFallback()
	service := startPrologueService(t, fallback)

	client, server := net.Pipe()
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})
	wrapped := newFirstReadTimeoutConn(&plainTLSConn{Conn: server}, probeBudget)
	underlying := wrapped.(*firstReadTimeoutConn)
	go func() {
		_ = service.NewConnection(context.Background(), wrapped, M.Socksaddr{}, nil)
	}()

	short := []byte("short-part")
	_, err := client.Write(short)
	require.NoError(t, err)

	// The delivery boundary alone must not decide the protocol.
	time.Sleep(probeBudget / 4)
	require.Zero(t, fallback.callCount(),
		"a short first delivery must stay in the pending-decision state until the fixed deadline")
	require.True(t, underlying.firstReadDeadlineArmed(),
		"the probe deadline must remain armed while the prologue is incomplete")

	require.Eventually(t, func() bool {
		return len(fallback.receivedBytes()) == len(short)
	}, 2*time.Second, 5*time.Millisecond,
		"the partial prologue was never handed to the fallback")
	require.Equal(t, short, fallback.receivedBytes(),
		"the handoff must be byte exact")
	require.False(t, underlying.firstReadDeadlineArmed(),
		"the probe deadline must be cleared when the bytes are handed over")

	// Well past the probe deadline: the fallback owns the connection now and its
	// reads must not be governed by the expired probe deadline.
	time.Sleep(probeBudget)
	tail := []byte("-tail")
	_, err = client.Write(tail)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		return len(fallback.receivedBytes()) == len(short)+len(tail)
	}, 2*time.Second, 5*time.Millisecond,
		"bytes written after the probe deadline never reached the fallback; the deadline was not cleared")
	require.Equal(t, append(append([]byte(nil), short...), tail...), fallback.receivedBytes())
}

// TestPrologueZeroByteTimeoutStillCloses keeps the previous contract: a peer
// that sends nothing at all is closed, it is not routed to fallback.
func TestPrologueZeroByteTimeoutStillCloses(t *testing.T) {
	fallback := newRecordingFallback()
	service := startPrologueService(t, fallback)

	_, server := net.Pipe()
	t.Cleanup(func() { _ = server.Close() })
	wrapped := newFirstReadTimeoutConn(&plainTLSConn{Conn: server}, 100*time.Millisecond)

	result := make(chan error, 1)
	go func() {
		result <- service.NewConnection(context.Background(), wrapped, M.Socksaddr{}, nil)
	}()
	select {
	case err := <-result:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("a silent peer was never timed out")
	}
	require.Zero(t, fallback.callCount(), "a silent peer must be closed, not routed to fallback")
}

// TestFirstReadTimeoutPreservesALPN is the fallback_for_alpn regression at the
// wrapper level: the wrapper must both keep the tls.Conn interface and forward
// ConnectionState() unchanged, because inbound.fallbackConnection reads
// NegotiatedProtocol off it to choose the backend.
func TestFirstReadTimeoutPreservesALPN(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()

	wrapped := newFirstReadTimeoutConn(&plainTLSConn{
		Conn:  server,
		state: tls.ConnectionState{NegotiatedProtocol: "h2"},
	}, time.Second)
	tlsConn, isTLS := wrapped.(tls.Conn)
	require.True(t, isTLS, "the wrapper must keep the tls.Conn interface")
	require.Equal(t, "h2", tlsConn.ConnectionState().NegotiatedProtocol,
		"the negotiated ALPN must survive wrapping or fallback_for_alpn routes to the default backend")
}
