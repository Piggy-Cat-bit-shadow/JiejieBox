//go:build with_quic

package trusttunnel

// P3-T03: real loopback HTTP/3 peers for the boundary between a slow/silent TARGET and a dead
// CARRIER.
//
//   - One CONNECT to a target that waits before answering times out on the establishment budget
//     while another established stream on the same HTTP/3 session keeps receiving echoed bytes.
//     The carrier must be kept (no retirement, no HTTP/3 cooldown, no retry of the slow CONNECT)
//     and both the receiving stream and a new demand keep working on the same session.
//   - A normal TCP target that accepted its CONNECT and then stays silent for longer than the
//     CONNECT budget is an idle application flow, not carrier evidence. The session stays current
//     and healthy, the silent flow and other flows keep working.
//
// Everything is a real Service + real HTTP/3 carrier on loopback; the only scripted part is the
// server-side handler deciding which destination answers slowly or goes silent.

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// echoOneRoundTrip is a sequential echo exchange on one established stream. echoRoundTrip starts
// the write in a goroutine and returns after the read without joining it, so calling it twice on
// the same stream could overlap two writes (which the -race detector rightly flags inside
// http3.Stream.Write). This helper keeps the exchanges on one stream strictly sequential.
func echoOneRoundTrip(t *testing.T, conn net.Conn, size int) {
	t.Helper()
	payload := make([]byte, size)
	for index := range payload {
		payload[index] = byte(index*31 + 7)
	}
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("echo write: %v", err)
	}
	received := make([]byte, size)
	if _, err := io.ReadFull(conn, received); err != nil {
		t.Fatalf("echo read: %v", err)
	}
	if !bytes.Equal(payload, received) {
		t.Fatal("echo mismatch")
	}
}

type slowAndSilentTargetHandler struct {
	echo        *testHandler
	slowHost    string
	silentHost  string
	slowDelay   time.Duration
	slowCalls   atomic.Int32
	silentCalls atomic.Int32
}

func (h *slowAndSilentTargetHandler) NewConnection(ctx context.Context, conn *ServerConn, metadata Metadata) {
	switch {
	case h.slowHost != "" && metadata.Destination.Fqdn == h.slowHost:
		h.slowCalls.Add(1)
		go func() {
			defer conn.Close()
			timer := time.NewTimer(h.slowDelay)
			defer timer.Stop()
			select {
			case <-timer.C:
				_, _ = conn.Write([]byte("slow-answer"))
				_, _ = io.Copy(io.Discard, conn)
			case <-ctx.Done():
			}
		}()
		return
	case h.silentHost != "" && metadata.Destination.Fqdn == h.silentHost:
		h.silentCalls.Add(1)
		go func() {
			defer conn.Close()
			// Answer the CONNECT (the first Write emits the 200) and then stay a long-silent TCP
			// flow: no more bytes are written until the peer or the carrier ends it.
			if _, err := conn.Write([]byte("ready")); err != nil {
				return
			}
			_, _ = io.Copy(io.Discard, conn)
		}()
		return
	}
	h.echo.NewConnection(ctx, conn, metadata)
}

func (h *slowAndSilentTargetHandler) NewPacketConnection(ctx context.Context, conn N.PacketConn, metadata Metadata) {
	conn.Close()
}

func newRealHTTP3SlowClient(t *testing.T, handler Handler) (*Client, *dualTestServer) {
	t.Helper()
	node := startDualProtocolTestServerWithHandler(t, handler)
	client, err := NewClient(ClientOptions{
		Context:      context.Background(),
		Dialer:       &testDialer{},
		Server:       node.address,
		TLSConfig:    node.client.Clone(),
		Protocol:     ProtocolHTTP3,
		QUICFallback: true,
		Username:     testUsername,
		Password:     testPassword,
		AppName:      "real-slow-silent-target",
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	client.connectBudget = 300 * time.Millisecond
	client.creationBudget = 5 * time.Second
	client.h3Budget = 3 * time.Second
	client.h3Cooldown = time.Minute
	return client, node
}

// TestRealHTTP3OneSlowTargetTimeoutKeepsReceivingCarrier drives a real HTTP/3 session where a
// second established echo stream keeps receiving bytes while a CONNECT to a slow target reaches
// its establishment budget. The timeout must be reported to that caller only.
func TestRealHTTP3OneSlowTargetTimeoutKeepsReceivingCarrier(t *testing.T) {
	handler := &slowAndSilentTargetHandler{echo: &testHandler{}, slowHost: "slow.test", slowDelay: 900 * time.Millisecond}
	client, _ := newRealHTTP3SlowClient(t, handler)
	echo := startEchoServer(t)
	ctx := testContext(t)

	receiver, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoOneRoundTrip(t, receiver, 4096)
	require.True(t, http3SessionOf(client), "the first session must be a real HTTP/3 one")
	session := currentClientSession(client)
	require.NotNil(t, session)

	// An established stream keeps receiving echoed bytes through the same shared session.
	stopTraffic := make(chan struct{})
	trafficDone := make(chan error, 1)
	var samples atomic.Int64
	go func() {
		payload := []byte("tick")
		buffer := make([]byte, len(payload))
		for {
			select {
			case <-stopTraffic:
				trafficDone <- nil
				return
			default:
			}
			if _, err := receiver.Write(payload); err != nil {
				trafficDone <- err
				return
			}
			if _, err := io.ReadFull(receiver, buffer); err != nil {
				trafficDone <- err
				return
			}
			samples.Add(1)
			time.Sleep(2 * time.Millisecond)
		}
	}()
	require.Eventually(t, func() bool { return samples.Load() >= 3 }, 2*time.Second, time.Millisecond)
	receivedBeforeTimeout := samples.Load()

	_, err = client.DialContext(ctx, M.ParseSocksaddr("slow.test:443"))
	require.Error(t, err)
	require.ErrorIs(t, err, errConnectEstablishTimeout)
	require.NotErrorIs(t, err, errCarrierRetired)
	require.Greater(t, samples.Load(), receivedBeforeTimeout,
		"the other stream was not receiving while the slow CONNECT waited")
	require.False(t, client.h3Cordoned(), "one slow target timed out on a receiving carrier and armed the HTTP/3 verdict")
	require.False(t, session.retiring.Load(), "one slow target timed out on a receiving carrier and retired the session")
	require.Same(t, session, currentClientSession(client))
	require.True(t, http3SessionOf(client))
	require.EqualValues(t, 1, handler.slowCalls.Load(), "the slow CONNECT was retried")

	close(stopTraffic)
	require.NoError(t, <-trafficDone)

	echoOneRoundTrip(t, receiver, 4096)
	next, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoOneRoundTrip(t, next, 4096)
	require.Same(t, session, currentClientSession(client), "the carrier was replaced after a single slow target")
	require.NoError(t, next.Close())
	require.NoError(t, receiver.Close())
}

// TestRealHTTP3LongSilentTCPTargetIsNotACarrierFailure establishes a tunnel to a target that
// accepts its CONNECT and then sends nothing for longer than the CONNECT establishment budget. A
// silent application flow is not carrier evidence: the session stays current, uncordoned and keeps
// carrying the silent flow and new demands.
func TestRealHTTP3LongSilentTCPTargetIsNotACarrierFailure(t *testing.T) {
	handler := &slowAndSilentTargetHandler{echo: &testHandler{}, silentHost: "silent.test"}
	client, _ := newRealHTTP3SlowClient(t, handler)
	echo := startEchoServer(t)
	ctx := testContext(t)

	silent, err := client.DialContext(ctx, M.ParseSocksaddr("silent.test:443"))
	require.NoError(t, err)
	ready := make([]byte, len("ready"))
	_, err = io.ReadFull(silent, ready)
	require.NoError(t, err)
	require.Equal(t, "ready", string(ready))
	require.EqualValues(t, 1, handler.silentCalls.Load())

	receiver, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoOneRoundTrip(t, receiver, 4096)
	require.True(t, http3SessionOf(client))
	session := currentClientSession(client)
	require.NotNil(t, session)

	// Both established flows are now idle for longer than the CONNECT budget: the TCP target has
	// said nothing since "ready". No stream deadline or timeout exists for an accepted stream.
	time.Sleep(3 * client.connectBudget)
	require.Same(t, session, currentClientSession(client), "a long-silent established target retired the carrier")
	require.False(t, session.retiring.Load())
	require.False(t, client.h3Cordoned(), "a long-silent established target armed the HTTP/3 verdict")
	require.True(t, http3SessionOf(client))

	// The silent flow is still attached (its slot was not reclaimed) and the carrier still serves.
	echoOneRoundTrip(t, receiver, 4096)
	next, err := client.DialContext(ctx, echo)
	require.NoError(t, err)
	echoOneRoundTrip(t, next, 4096)
	require.Same(t, session, currentClientSession(client), "a long-silent target replaced the carrier")
	require.Eventually(t, func() bool { return handler.silentCalls.Load() == 1 }, time.Second, time.Millisecond)
	require.EqualValues(t, 3, session.streams.Load(), "the silent flow's slot was reclaimed while its stream was open")

	require.NoError(t, next.Close())
	require.NoError(t, receiver.Close())
	require.NoError(t, silent.Close())
}
