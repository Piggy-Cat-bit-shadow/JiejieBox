package ssh

// An SSH outbound handshake must have a bound of its own.
//
// # The defect this pins
//
// `connect` only installed a cancellation hook: `context.AfterFunc(ctx, ...)`. When the caller's
// context had no deadline - the ordinary DialContext path, where the dial context is the caller's and
// nothing above bounds it - ssh.NewClientConn was free to park forever in its banner exchange. A
// server that accepts TCP and then says nothing reproduces it without any SSH implementation.
//
// # What the tests drive
//
// The fake peer is only a listener that accepts and stays silent. `connect` is called with no
// deadline: it must return within the (test-shrunk) handshake budget with a recognisable
// context.DeadlineExceeded error and a closed socket. The cancellation half stays intact: a
// cancelled context must still interrupt the same handshake immediately, so the timeout did not
// replace the existing interrupt.

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/stretchr/testify/require"
)

// silentSSHPeer accepts one connection and never speaks. SSH waits for the server banner before it
// can proceed, so this is the exact shape of an unbounded handshake.
func silentSSHPeer(t *testing.T) (address string, accepted chan net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	accepted = make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()
	// Red-run safety: when the pre-fix code hangs, the test fails on its own deadline and this
	// cleanup releases the parked handshake instead of leaking the goroutine for the rest of the
	// package's run.
	t.Cleanup(func() {
		select {
		case conn := <-accepted:
			_ = conn.Close()
		default:
		}
	})
	return listener.Addr().String(), accepted
}

func newTimeoutOutbound(t *testing.T, address string) *Outbound {
	t.Helper()
	host, portString, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := net.LookupPort("tcp", portString)
	require.NoError(t, err)
	created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("ssh-timeout"),
		"ssh-timeout", option.SSHOutboundOptions{
			ServerOptions: option.ServerOptions{Server: host, ServerPort: uint16(port)},
			User:          "root",
		})
	require.NoError(t, err)
	outbound, isOutbound := created.(*Outbound)
	require.True(t, isOutbound)
	return outbound
}

func TestSSHHandshakeIsBoundedWithoutADeadline(t *testing.T) {
	previousTimeout := sshHandshakeTimeout
	sshHandshakeTimeout = 150 * time.Millisecond
	t.Cleanup(func() { sshHandshakeTimeout = previousTimeout })

	address, accepted := silentSSHPeer(t)
	outbound := newTimeoutOutbound(t, address)

	started := time.Now()
	connectErr := make(chan error, 1)
	go func() {
		_, err := outbound.connect(context.Background())
		connectErr <- err
	}()

	select {
	case err := <-connectErr:
		require.Error(t, err, "a silent SSH peer must not be reported as a connected client")
		require.ErrorIs(t, err, context.DeadlineExceeded,
			"the handshake error must carry context.DeadlineExceeded so callers can classify a "+
				"silent server: got %v", err)
		require.Less(t, time.Since(started), 5*time.Second,
			"the handshake budget was not applied")
	case <-time.After(3 * time.Second):
		t.Fatal("connect stayed parked in ssh.NewClientConn: the handshake had no timeout of its " +
			"own and the caller's context carried no deadline")
	}

	serverConn := <-accepted
	t.Cleanup(func() { _ = serverConn.Close() })
	require.NoError(t, serverConn.SetReadDeadline(time.Now().Add(2*time.Second)))
	// The client's SSH banner is already buffered on the server side; drain it and then require the
	// stream to end. A read timeout instead of EOF means the socket was never closed.
	buffer := make([]byte, 64)
	for {
		_, readErr := serverConn.Read(buffer)
		if readErr != nil {
			require.ErrorIs(t, readErr, io.EOF,
				"the timed-out handshake did not close the TCP connection: wait ended with %v", readErr)
			break
		}
	}

	outbound.clientAccess.Lock()
	require.Nil(t, outbound.client, "a timed-out handshake must not install a client")
	require.Nil(t, outbound.clientConn, "a timed-out handshake must not retain the connection")
	outbound.clientAccess.Unlock()
}

func TestSSHHandshakeStillHonoursContextCancellation(t *testing.T) {
	address, accepted := silentSSHPeer(t)
	outbound := newTimeoutOutbound(t, address)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connectErr := make(chan error, 1)
	go func() {
		_, err := outbound.connect(ctx)
		connectErr <- err
	}()
	// Cancel only after the peer accepted, which proves the dial finished and the handshake is the
	// phase being interrupted.
	serverConn := <-accepted
	t.Cleanup(func() { _ = serverConn.Close() })
	cancel()

	select {
	case err := <-connectErr:
		require.ErrorIs(t, err, context.Canceled,
			"the existing immediate interruption on context cancellation was lost: got %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("connect ignored context cancellation: the handshake interrupt regressed")
	}
}
