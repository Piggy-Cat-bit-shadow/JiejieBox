//go:build linux

package libbox

// The JudgeFlow fd protocol replaced synchronous binder transactions. These tests pin the local
// framing/ownership contract without needing a device: concurrent requests get their own verdicts
// even when responses return out of order, malformed oversized frames are refused, and closing the
// session unblocks every waiter and is idempotent.

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tun "github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type judgeFlowFDTestHandler struct {
	judge func(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict
}

func (h *judgeFlowFDTestHandler) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return h.judge(network, source, destination, firstPacket)
}

func (h *judgeFlowFDTestHandler) NewDNSPacket([]byte, M.Socksaddr, M.Socksaddr, N.PacketWriter) {
}

func (h *judgeFlowFDTestHandler) NewConnectionEx(context.Context, net.Conn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc) {
}

func (h *judgeFlowFDTestHandler) NewPacketConnectionEx(context.Context, N.PacketConn, M.Socksaddr, M.Socksaddr, N.CloseHandlerFunc) {
}

func TestJudgeFlowFDMatchesConcurrentOutOfOrderVerdicts(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	handler := &judgeFlowFDTestHandler{judge: func(_ uint8, source netip.AddrPort, _ netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
		if source.Port() == 1001 {
			close(firstEntered)
			<-releaseFirst
			return tun.FlowVerdict{Action: tun.ActionReject}
		}
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}}
	server := newJudgeFlowServer(serverConn, handler)
	client := newJudgeFlowClient(clientConn)
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Close()
	})

	first := make(chan tun.FlowAction, 1)
	firstErr := make(chan error, 1)
	go func() {
		action, err := client.JudgeFlow(6, netip.MustParseAddrPort("192.0.2.1:1001"),
			netip.MustParseAddrPort("198.51.100.1:80"), []byte{1, 2, 3})
		if err != nil {
			firstErr <- err
			return
		}
		first <- action
	}()
	select {
	case <-firstEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first request never reached the handler")
	}

	// The second flow is answered while the first is still parked, so the responses cannot be
	// applied by arrival order.
	second, err := client.JudgeFlow(6, netip.MustParseAddrPort("192.0.2.1:1002"),
		netip.MustParseAddrPort("198.51.100.1:80"), []byte{4, 5, 6})
	require.NoError(t, err)
	require.Equal(t, tun.ActionAccept, second)

	close(releaseFirst)
	select {
	case err = <-firstErr:
		require.NoError(t, err)
	case action := <-first:
		require.Equal(t, tun.ActionReject, action)
	case <-time.After(5 * time.Second):
		t.Fatal("the first request never completed")
	}
}

func TestJudgeFlowFDCloseUnblocksWaitersAndIsIdempotent(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	entered := make(chan struct{})
	release := make(chan struct{})
	handler := &judgeFlowFDTestHandler{judge: func(uint8, netip.AddrPort, netip.AddrPort, []byte) tun.FlowVerdict {
		close(entered)
		<-release
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}}
	server := newJudgeFlowServer(serverConn, handler)
	client := newJudgeFlowClient(clientConn)
	t.Cleanup(func() {
		close(release)
		_ = client.Close()
		_ = server.Close()
	})

	done := make(chan error, 1)
	go func() {
		_, err := client.JudgeFlow(6, netip.MustParseAddrPort("192.0.2.1:2001"),
			netip.MustParseAddrPort("198.51.100.1:443"), nil)
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the pending request never reached the handler")
	}

	require.NoError(t, client.Close())
	select {
	case err := <-done:
		require.Error(t, err, "closing the session must release a pending caller")
	case <-time.After(5 * time.Second):
		t.Fatal("a pending JudgeFlow did not return after Close")
	}
	require.NoError(t, client.Close(), "a second Close must be harmless")
	_, err := client.JudgeFlow(6, netip.MustParseAddrPort("192.0.2.1:2002"),
		netip.MustParseAddrPort("198.51.100.1:443"), nil)
	require.Error(t, err, "a closed session must refuse a new request")
}

func TestJudgeFlowFDServerRejectsOversizedPacketLength(t *testing.T) {
	serverConn, peerConn := net.Pipe()
	called := make(chan struct{}, 1)
	server := newJudgeFlowServer(serverConn, &judgeFlowFDTestHandler{judge: func(uint8, netip.AddrPort, netip.AddrPort, []byte) tun.FlowVerdict {
		called <- struct{}{}
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}})
	t.Cleanup(func() { _ = server.Close() })

	var header [judgeFlowRequestHeaderSize]byte
	binary.BigEndian.PutUint64(header[0:8], 1)
	header[8] = 6
	binary.BigEndian.PutUint32(header[46:50], judgeFlowMaxPacketSize+1)
	require.NoError(t, peerConn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err := peerConn.Write(header[:])
	if err == nil {
		var scratch [1]byte
		_, err = peerConn.Read(scratch[:])
	}
	require.Error(t, err, "the server must close the session instead of allocating an oversized packet")
	select {
	case <-called:
		t.Fatal("an oversized frame reached the handler")
	default:
	}
}

func TestJudgeFlowFDLimitsConcurrentHandlerCallsAndQueuedRequestsProgress(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	started := make(chan struct{}, autoRedirectJudgeConcurrency+2)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() {
		releaseOnce.Do(func() { close(release) })
	}
	var active atomic.Int32
	handler := &judgeFlowFDTestHandler{judge: func(uint8, netip.AddrPort, netip.AddrPort, []byte) tun.FlowVerdict {
		active.Add(1)
		defer active.Add(-1)
		started <- struct{}{}
		<-release
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}}
	server := newJudgeFlowServer(serverConn, handler)
	client := newJudgeFlowClient(clientConn)
	t.Cleanup(func() {
		releaseAll()
		_ = client.Close()
		_ = server.Close()
		select {
		case <-server.done:
		case <-time.After(5 * time.Second):
		}
	})

	const totalRequests = autoRedirectJudgeConcurrency + 2
	results := make(chan error, totalRequests)
	for i := range totalRequests {
		go func(i int) {
			_, err := client.JudgeFlow(
				6,
				netip.AddrPortFrom(netip.AddrFrom4([4]byte{192, 0, 2, 1}), uint16(3000+i)),
				netip.MustParseAddrPort("198.51.100.1:443"),
				nil,
			)
			results <- err
		}(i)
	}
	for i := range autoRedirectJudgeConcurrency {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d judge handlers started", i, autoRedirectJudgeConcurrency)
		}
	}
	select {
	case <-started:
		t.Fatal("more judge handlers started than the configured concurrency")
	case <-time.After(150 * time.Millisecond):
	}
	require.Equal(t, int32(autoRedirectJudgeConcurrency), active.Load(),
		"active JudgeFlow calls must not exceed the fixed bound")

	releaseAll()
	for range totalRequests {
		select {
		case err := <-results:
			require.NoError(t, err, "queued requests must eventually proceed after slots are released")
		case <-time.After(5 * time.Second):
			t.Fatal("a queued judge request did not complete")
		}
	}
	require.NoError(t, client.Close())
	require.NoError(t, server.Close())
	select {
	case <-server.done:
	case <-time.After(5 * time.Second):
		t.Fatal("judge server workers did not exit after all requests completed")
	}
}

func TestJudgeFlowFDCloseCancelsQueuedRequestsAndWorkersExit(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	started := make(chan struct{}, autoRedirectJudgeConcurrency)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() {
		releaseOnce.Do(func() { close(release) })
	}
	var active atomic.Int32
	handler := &judgeFlowFDTestHandler{judge: func(uint8, netip.AddrPort, netip.AddrPort, []byte) tun.FlowVerdict {
		active.Add(1)
		defer active.Add(-1)
		started <- struct{}{}
		<-release
		return tun.FlowVerdict{Action: tun.ActionAccept}
	}}
	server := newJudgeFlowServer(serverConn, handler)
	client := newJudgeFlowClient(clientConn)
	t.Cleanup(func() {
		releaseAll()
		_ = client.Close()
		_ = server.Close()
		select {
		case <-server.done:
		case <-time.After(5 * time.Second):
		}
	})

	const totalRequests = autoRedirectJudgeConcurrency + 2
	results := make(chan error, totalRequests)
	for i := range totalRequests {
		go func(i int) {
			_, err := client.JudgeFlow(
				6,
				netip.AddrPortFrom(netip.AddrFrom4([4]byte{192, 0, 2, 2}), uint16(4000+i)),
				netip.MustParseAddrPort("198.51.100.2:8443"),
				nil,
			)
			results <- err
		}(i)
	}
	for i := range autoRedirectJudgeConcurrency {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d judge handlers started", i, autoRedirectJudgeConcurrency)
		}
	}
	require.Equal(t, int32(autoRedirectJudgeConcurrency), active.Load())

	require.NoError(t, server.Close())
	for range totalRequests {
		select {
		case err := <-results:
			require.Error(t, err, "closing the judge server must release every waiting caller")
		case <-time.After(5 * time.Second):
			t.Fatal("a JudgeFlow caller remained blocked after server Close")
		}
	}
	releaseAll()
	select {
	case <-server.done:
	case <-time.After(5 * time.Second):
		t.Fatal("judge server workers did not exit after Close and handler release")
	}
	select {
	case <-client.done:
	case <-time.After(5 * time.Second):
		t.Fatal("judge flow client reader did not exit after Close")
	}
}
