package tf

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// syntheticClientHello builds one TLS record carrying a ClientHello whose SNI
// hostname sits at the END of a large padding extension. The fragmentation
// splits at the ServerName index, so the first (and only waited-for) fragment is
// the whole padding.
func syntheticClientHello(paddingLen int) []byte {
	const serverName = "a.example.com"
	padding := make([]byte, 4+paddingLen)
	binary.BigEndian.PutUint16(padding[0:2], 21) // padding extension
	binary.BigEndian.PutUint16(padding[2:4], uint16(paddingLen))

	sni := make([]byte, 0, 5+2+len(serverName))
	sni = append(sni, 0, 0)
	sni = append(sni, byte((2+1+len(serverName))>>8), byte(2+1+len(serverName)))
	sni = append(sni, 0, byte(1+len(serverName)))
	sni = append(sni, 0)
	sni = append(sni, byte(len(serverName)>>8), byte(len(serverName)))
	sni = append(sni, serverName...)

	extensions := append(append([]byte{}, padding...), sni...)
	extensionsBlock := make([]byte, 2, 2+len(extensions))
	binary.BigEndian.PutUint16(extensionsBlock[0:2], uint16(len(extensions)))
	extensionsBlock = append(extensionsBlock, extensions...)

	body := make([]byte, 0, 2+32+1+4+2+1+len(extensionsBlock))
	body = append(body, 0x03, 0x03)
	body = append(body, make([]byte, 32)...)
	body = append(body, 0)
	body = append(body, 0, 2, 0x13, 0x01)
	body = append(body, 1, 0)
	body = append(body, extensionsBlock...)

	handshake := make([]byte, 4, 4+len(body))
	handshake[0] = 1
	handshake[1] = byte(len(body) >> 16)
	handshake[2] = byte(len(body) >> 8)
	handshake[3] = byte(len(body))
	handshake = append(handshake, body...)

	record := make([]byte, 5, 5+len(handshake))
	record[0] = 22
	record[1] = 0x03
	record[2] = 0x01
	binary.BigEndian.PutUint16(record[3:5], uint16(len(handshake)))
	return append(record, handshake...)
}

// lx15Conn builds a real TCP pair and one fragmenting Conn on top of the client
// side. The ACK wait itself is replaced through ackWaitFn, so the test does not
// depend on a packet filter to make the peer stop acknowledging.
func lx15Conn(t *testing.T, wait func(ctx context.Context, conn *net.TCPConn, payload []byte, fallbackDelay time.Duration) (bool, error)) *Conn {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			close(accepted)
			return
		}
		accepted <- conn
	}()
	clientSide, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	serverSide, ok := <-accepted
	require.True(t, ok)
	t.Cleanup(func() {
		_ = clientSide.Close()
		_ = serverSide.Close()
	})
	previous := ackWaitFn
	if wait != nil {
		ackWaitFn = wait
	}
	t.Cleanup(func() { ackWaitFn = previous })
	conn, err := NewConn(clientSide, context.Background(), C.TLSFragmentSegment, time.Millisecond)
	require.NoError(t, err)
	return conn
}

// TestLX15CloseEndsPendingAckWait is the defect guard: the ACK wait must end
// when the connection is closed. Before the fix the wait listened only to the
// TLS config's context (box lifetime), so Close blocked on the descriptor
// reference the polling loop held and a handshake deadline could not return.
func TestLX15CloseEndsPendingAckWait(t *testing.T) {
	entered := make(chan struct{}, 1)
	conn := lx15Conn(t, func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		entered <- struct{}{}
		<-ctx.Done() // the peer never acknowledges
		// Production: the write went out and the wait was ended by a context.
		return true, errAckWaitBudget
	})

	writeDone := make(chan error, 1)
	go func() {
		_, writeErr := conn.Write(syntheticClientHello(8 * 1024))
		writeDone <- writeErr
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the fragmenting write never reached the ACK wait")
	}

	closeDone := make(chan error, 1)
	go func() { closeDone <- conn.Close() }()
	select {
	case <-closeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Close blocked behind the pending ACK wait")
	}
	select {
	case writeErr := <-writeDone:
		require.ErrorIs(t, writeErr, net.ErrClosed,
			"a write interrupted by Close must report the closed connection")
	case <-time.After(5 * time.Second):
		t.Fatal("Write is still blocked after Close")
	}
}

// TestLX15AckWaitBudget pins the second half of the contract: a peer that never
// acknowledges must not consume the whole handshake budget. The fragment is
// written, so an expired budget is not a write error.
func TestLX15AckWaitBudget(t *testing.T) {
	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 200 * time.Millisecond
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	conn := lx15Conn(t, func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		<-ctx.Done()
		// Production: the write succeeded and the wait was ended by a context. The wrapper must then decide
		// WHICH context - that is the round-08 review's R1-03.
		return true, errAckWaitBudget
	})
	start := time.Now()
	err := conn.writeAndWaitAckLx(syntheticClientHello(4 * 1024))
	elapsed := time.Since(start)
	require.NoError(t, err, "a completed write whose wait was abandoned is not a failed write")
	require.GreaterOrEqual(t, elapsed, ackWaitBudgetLx)
	require.Less(t, elapsed, 4*ackWaitBudgetLx)

	// The budget is per write, not per fragment: the second wait does not
	// restart the clock.
	start = time.Now()
	require.NoError(t, conn.writeAndWaitAckLx([]byte("second")))
	require.Less(t, time.Since(start), ackWaitBudgetLx)
}

// TestLX15CallerCancellationIsReported keeps the caller's own cancellation
// distinguishable from our budget: the box context ending is an error, not a
// silent pass.
func TestLX15CallerCancellationIsReported(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, acceptErr := listener.Accept()
		if acceptErr != nil {
			close(accepted)
			return
		}
		accepted <- c
	}()
	clientSide, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	serverSide, ok := <-accepted
	require.True(t, ok)
	defer clientSide.Close()
	defer serverSide.Close()

	boxContext, cancelBox := context.WithCancel(context.Background())
	conn, err := NewConn(clientSide, boxContext, C.TLSFragmentSegment, time.Millisecond)
	require.NoError(t, err)
	previous := ackWaitFn
	ackWaitFn = func(ctx context.Context, _ *net.TCPConn, _ []byte, _ time.Duration) (bool, error) {
		<-ctx.Done()
		// Production what a platform writer returns when a context ends the wait: the write succeeded.
		return true, errAckWaitBudget
	}
	t.Cleanup(func() { ackWaitFn = previous })

	go func() {
		time.Sleep(100 * time.Millisecond)
		cancelBox()
	}()
	err = conn.writeAndWaitAckLx(syntheticClientHello(256))
	require.ErrorIs(t, err, context.Canceled)
}
