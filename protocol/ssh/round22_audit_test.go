package ssh

// Round22 audit: the two paths the earlier SSH rows did not cover.
//
//  1. Idle reclamation after a stream was actually used. The old accounting added the stream
//     twice (once in connect, once after it returned), so the session's count could never reach
//     zero after any Dial: SetKeepIdleConnections(false) and CloseIdleConnections both skipped
//     the session forever. This test drives the real Outbound through the real SSH server and
//     observes both the count and the stored client after the stream closes.
//
//  2. Cancellation after the SSH handshake, while the direct-tcpip channel open is outstanding.
//     connect() learns the context's deadline, but the old code called ssh.Client.Dial, which
//     has no context. A server that completes auth and then never answers a channel open would
//     park DialContext forever. The peer below is a real x/crypto/ssh server that deliberately
//     does not answer channel opens, so only the production path can make the call return.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/crypto/ssh"

	"github.com/stretchr/testify/require"
)

func TestRound22SSHIdleSessionIsReclaimedAfterTheLastStreamCloses(t *testing.T) {
	echo := startCarrierEcho(t)
	server := startCarrierSSHServer(t)
	outbound := newCarrierOutbound(t, server.port())

	// This is the policy the memory/reuse boundary applies: no idle session is to be kept.
	outbound.SetKeepIdleConnections(false)

	conn := sshRoundTrip(t, outbound, echo, "one-stream")
	require.NoError(t, conn.Close())

	require.Eventually(t, func() bool {
		outbound.clientAccess.Lock()
		defer outbound.clientAccess.Unlock()
		return outbound.client == nil && outbound.clientConn == nil && outbound.streams == 0
	}, 2*time.Second, 10*time.Millisecond,
		"after the only stream closed with keep-idle disabled, the SSH session must be retired and the stream count must be zero")

	// A fresh demand builds a new session and one stream again; the count must still settle at zero.
	again := sshRoundTrip(t, outbound, echo, "next-session")
	require.NoError(t, again.Close())
	require.Eventually(t, func() bool {
		outbound.clientAccess.Lock()
		defer outbound.clientAccess.Unlock()
		return outbound.client == nil && outbound.streams == 0
	}, 2*time.Second, 10*time.Millisecond,
		"the second session must be retired the same way: a balance that only works for the first Dial is still a leak")
}

// startSilentChannelSSHServer accepts password auth, then consumes global requests but never
// reads, accepts or rejects channel opens. The client's direct-tcpip request therefore stays
// outstanding until the client gives up or the session is closed.
func startSilentChannelSSHServer(t *testing.T) uint16 {
	t.Helper()
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(privateKey)
	require.NoError(t, err)
	serverConfig := &ssh.ServerConfig{
		PasswordCallback: func(metadata ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if metadata.User() == carrierUser && string(password) == carrierPassword {
				return nil, nil
			}
			return nil, fmt.Errorf("ssh: denied")
		},
	}
	serverConfig.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(conn net.Conn) {
				serverConn, channels, requests, handshakeErr := ssh.NewServerConn(conn, serverConfig)
				if handshakeErr != nil {
					_ = conn.Close()
					return
				}
				// Keep the channel stream alive and untouched: the client's open request gets no reply.
				defer func() { _ = channels }()
				go ssh.DiscardRequests(requests)
				serverConn.Wait()
				_ = serverConn.Close()
			}(conn)
		}
	}()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

func TestRound22SSHDialHonoursTheContextWhileOpeningAChannel(t *testing.T) {
	port := startSilentChannelSSHServer(t)
	outbound := newCarrierOutbound(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	type dialResult struct {
		conn net.Conn
		err  error
	}
	result := make(chan dialResult, 1)
	go func() {
		conn, dialErr := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddrHostPort("127.0.0.1", 9))
		result <- dialResult{conn, dialErr}
	}()

	select {
	case got := <-result:
		if got.conn != nil {
			_ = got.conn.Close()
		}
		require.Nil(t, got.conn, "a cancelled channel open must not hand a connection to the caller")
		require.ErrorIs(t, got.err, context.DeadlineExceeded,
			"DialContext returned %v instead of the caller's deadline: the channel open did not use the caller's context", got.err)
	case <-time.After(3 * time.Second):
		outbound.clientAccess.Lock()
		if outbound.client != nil {
			_ = outbound.client.Close()
		}
		outbound.clientAccess.Unlock()
		t.Fatal("DialContext did not return after its context deadline while the SSH channel open was unanswered")
	}
}

// TestRound22SSHConnectionPreservesHalfClose pins the CloseWrite capability of the SSH channel.
//
// ssh.Client.Dial returns *ssh.chanConn, whose embedded Channel promotes CloseWrite (the SSH
// channel EOF). chanConnWrapper embeds net.Conn as an INTERFACE, so it only promoted the net.Conn
// methods and silently dropped CloseWrite. The route layer detects half-close by type assertion:
// an SSH flow that wrote its request and then CloseWrite'd would instead never deliver EOF to the
// remote application, leaving the reverse direction waiting forever. The real SSH server's echo
// handler closes its peer only on channel EOF, so both the capability and the wire effect are
// asserted here.
func TestRound22SSHConnectionPreservesHalfClose(t *testing.T) {
	echo := startCarrierEcho(t)
	server := startCarrierSSHServer(t)
	outbound := newCarrierOutbound(t, server.port())

	ctx, cancel := context.WithTimeout(context.Background(), carrierSettle)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.SocksaddrFromNet(echo))
	require.NoError(t, err)
	defer conn.Close()
	closeWriter, supportsHalfClose := conn.(interface{ CloseWrite() error })
	require.True(t, supportsHalfClose,
		"the SSH conn wrapper hid the ssh channel's CloseWrite; half-closed flows can never deliver EOF")

	_, err = conn.Write([]byte("half-close"))
	require.NoError(t, err)
	require.NoError(t, closeWriter.CloseWrite())

	type readResult struct {
		data []byte
		err  error
	}
	readDone := make(chan readResult, 1)
	go func() {
		data, readErr := io.ReadAll(conn)
		readDone <- readResult{data, readErr}
	}()
	select {
	case result := <-readDone:
		require.NoError(t, result.err)
		require.Equal(t, "half-close", string(result.data),
			"the echo must come back after CloseWrite and the channel must then end")
	case <-time.After(3 * time.Second):
		t.Fatal("the SSH reverse direction never reached EOF after CloseWrite")
	}
}

func newRound22SSHOutbound(t *testing.T, port uint16, password string) *Outbound {
	t.Helper()
	created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("ssh-round22"), "ssh-round22", option.SSHOutboundOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		User:          carrierUser,
		Password:      password,
	})
	require.NoError(t, err)
	outbound := created.(*Outbound)
	t.Cleanup(func() {
		outbound.clientAccess.Lock()
		if outbound.client != nil {
			_ = outbound.client.Close()
		}
		outbound.clientAccess.Unlock()
	})
	return outbound
}

func TestRound22SSHAuthenticationFailureAndMalformedPeers(t *testing.T) {
	echo := startCarrierEcho(t)
	server := startCarrierSSHServer(t)
	good := newCarrierOutbound(t, server.port())
	require.NoError(t, round22SSHEcho(good, echo, "before-attack"))

	bad := newRound22SSHOutbound(t, server.port(), "wrong-password")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	badConn, badErr := bad.DialContext(ctx, N.NetworkTCP, M.SocksaddrFromNet(echo))
	if badErr == nil {
		_ = badConn.Close()
		t.Fatal("a wrong SSH password was accepted")
	}
	require.Error(t, badErr)

	// Short, garbage and oversized first bytes hit the real SSH server directly. None may wedge
	// the listener or change the good client's next session.
	rawPeers := [][]byte{nil, {0x00}, []byte("SSH-2.0-evil\r\n"), make([]byte, 64<<10)}
	for _, payload := range rawPeers {
		rawConn, rawErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", server.port()), time.Second)
		require.NoError(t, rawErr)
		_ = rawConn.SetDeadline(time.Now().Add(time.Second))
		if len(payload) > 0 {
			_, _ = rawConn.Write(payload)
		}
		_ = rawConn.Close()
	}
	require.NoError(t, round22SSHEcho(good, echo, "after-malformed"))
}

func round22SSHEcho(outbound *Outbound, destination net.Addr, payload string) error {
	ctx, cancel := context.WithTimeout(context.Background(), carrierSettle)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.SocksaddrFromNet(destination))
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	if _, err = conn.Write([]byte(payload)); err != nil {
		return err
	}
	echo := make([]byte, len(payload))
	if _, err = io.ReadFull(conn, echo); err != nil {
		return err
	}
	if string(echo) != payload {
		return fmt.Errorf("ssh echo mismatch")
	}
	return nil
}

func TestRound22SSHConcurrentStreamsStayIsolated(t *testing.T) {
	echo := startCarrierEcho(t)
	server := startCarrierSSHServer(t)
	outbound := newCarrierOutbound(t, server.port())

	const workers = 8
	var waitGroup sync.WaitGroup
	errs := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		worker := worker
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			payload := fmt.Sprintf("ssh-concurrent-%02d-%v", worker, make([]byte, worker+1))
			errs <- round22SSHEcho(outbound, echo, payload)
		}()
	}
	waitGroup.Wait()
	close(errs)
	for workerErr := range errs {
		require.NoError(t, workerErr)
	}
	outbound.clientAccess.Lock()
	streams := outbound.streams
	outbound.clientAccess.Unlock()
	require.Zero(t, streams, "every concurrent stream must release its count exactly once")
}
