package socks

// The address guard must not hide the socket's descriptor.
//
// # Why this is its own test
//
// The shared network core checks for syscall.Conn BEFORE it consults ReaderReplaceable (sing
// common/network/direct.go, SyscallAvailableForRead/SyscallConnForRead). The guard sits on the
// inbound connection and wraps a bare *net.TCPConn, which answers false to ReaderReplaceable -
// so without a forwarded SyscallConn the splice/zero-copy fast path is switched off for every SOCKS
// connection.
//
// # Why the capability is added conditionally
//
// A method on the shared forwardedConn would make EVERY guard satisfy syscall.Conn, including one
// wrapping net.Pipe or a test double with no descriptor: the probe is a type assertion and cannot
// see the error SyscallConn would return. The wrapper is therefore a distinct type, returned only
// when the wrapped connection really implements syscall.Conn.

import (
	"io"
	"net"
	"syscall"
	"testing"
	"time"

	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// TestGuardForwardsSyscallConnFromARealSocket is the green half: the guarded socket reaches the
// shared core's splice probe with its raw descriptor intact.
func TestGuardForwardsSyscallConnFromARealSocket(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- conn
		}
	}()

	socket, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = socket.Close() })
	var peer net.Conn
	select {
	case peer = <-accepted:
		t.Cleanup(func() { _ = peer.Close() })
	case <-time.After(5 * time.Second):
		t.Fatal("the fake peer did not accept the loopback connection")
	}

	guarded := GuardSOCKS5Address(socket)

	rawOwner, isSyscallConn := guarded.(syscall.Conn)
	require.True(t, isSyscallConn,
		"the guard hid syscall.Conn from a real TCP socket: the shared core's splice probe sees "+
			"only the wrapper and gives up, so the fast path is unavailable")
	rawConn, err := rawOwner.SyscallConn()
	require.NoError(t, err)
	require.NotNil(t, rawConn)

	var descriptor uintptr
	require.NoError(t, rawConn.Control(func(fd uintptr) {
		descriptor = fd
	}))
	require.NotZero(t, descriptor, "the forwarded RawConn must carry the real socket descriptor")

	// The exact probe route/conn and sing's copy engine use.
	require.True(t, N.SyscallAvailableForRead(guarded),
		"the core still does not see a replaceable reader after the guard")
	syscallReader, syscallRawConn := N.SyscallConnForRead(guarded)
	require.Nil(t, syscallReader, "a bare socket must be handed back as a RawConn, not a SyscallReader")
	require.NotNil(t, syscallRawConn, "the core did not receive the socket's RawConn")

	// The guard still scans the stream through the same wrapper; forwarding a capability must not
	// bypass the address check. The peer is the sender: the guard reads the client socket's inbound
	// direction.
	_, writeErr := peer.Write(wires(false, domainAddress("", 80)))
	require.NoError(t, writeErr)
	buffer := make([]byte, 64)
	_, readErr := guarded.Read(buffer)
	require.ErrorIs(t, readErr, errEmptyDomain,
		"the guarded connection stopped applying the empty-domain rejection")
}

// TestGuardDoesNotInventSyscallConnForANonSocket is the honesty half: a wrapped connection with no
// descriptor must NOT satisfy syscall.Conn, or the core would plan a splice for a conn that cannot
// provide one.
func TestGuardDoesNotInventSyscallConnForANonSocket(t *testing.T) {
	client, server := net.Pipe()
	t.Cleanup(func() { _ = client.Close() })
	t.Cleanup(func() { _ = server.Close() })

	guarded := GuardSOCKS5Address(client)
	_, isSyscallConn := guarded.(syscall.Conn)
	require.False(t, isSyscallConn,
		"the guard invented syscall.Conn for a connection with no descriptor")
	require.False(t, N.SyscallAvailableForRead(guarded),
		"the core would plan a splice for a conn with no socket")
	syscallReader, rawConn := N.SyscallConnForRead(guarded)
	require.Nil(t, syscallReader)
	require.Nil(t, rawConn)

	// The guard's own reason for existing is unaffected: it still reads and scans through the pipe.
	stream := wires(false, domainAddress("example.com", 443))
	go func() {
		_, _ = server.Write(stream)
		_ = server.Close()
	}()
	got, err := io.ReadAll(guarded)
	require.NoError(t, err)
	require.Equal(t, stream, got)
}
