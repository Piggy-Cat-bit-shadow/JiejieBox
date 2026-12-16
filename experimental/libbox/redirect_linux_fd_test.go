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
