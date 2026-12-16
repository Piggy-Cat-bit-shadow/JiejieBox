package tf

// P16 cross-check: the fragmented-write pacing delay is a wait like the ACK wait, and it must obey
// the same end rule.
//
// writeAndWaitAckLx was given a Close-owned context because "the handshake context never reaches this
// package": the only way a cancelled handshake can end a wait in here is that the cancelled handshake
// closes the connection, and Close has to end the wait. That reasoning applies verbatim to the OTHER
// wait on the same write path - the per-fragment pacing delay taken when no ACK wait is possible - and
// that one is still a bare time.Sleep. It is reachable in production on a DETOURED dial: the
// connection handed to the TLS layer is then not a *net.TCPConn after unwrapping, so tcpConn is nil
// and the fragmenter falls back to write-then-sleep.
//
// Consequence: a handshake that has already been cancelled still writes every remaining fragment and
// sleeps the configured delay after each one. The bytes go to a socket the handshake has closed, and
// the goroutine the caller is waiting for is held open for (fragments-1) x fallback_delay - 1.5 s at
// three split points with the 500 ms default, and 6 s with a configured 2 s.
//
// The witnesses are external: a real peer records how many TLS records the fragmented ClientHello
// arrived as, and the test measures how long the cancelled handshake took to return.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// lxP16OpaqueConn is a connection that cannot be unwrapped to the TCP socket: exactly the shape a
// detoured dial hands to the TLS layer. It has no Upstream()/ReaderReplaceable(), so
// NewConn's tcpConn stays nil and the fragmenter uses its no-ACK-wait branch.
type lxP16OpaqueConn struct {
	net.Conn
}

type lxP16SilentServer struct {
	address  string
	received chan []byte
}

func startLxP16SilentServer(t *testing.T) *lxP16SilentServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	server := &lxP16SilentServer{address: listener.Addr().String(), received: make(chan []byte, 1)}
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		// Read until the client gives up: those bytes are the peer's witness.
		received, _ := io.ReadAll(conn)
		server.received <- received
	}()
	return server
}

// countTLSRecords counts complete record-layer headers at the front of the received stream. The
// record-splitting path sends one record per fragment; the identity path sends one.
func countTLSRecords(received []byte) int {
	count := 0
	for index := 0; index+5 <= len(received); {
		if received[index] != 0x16 { // handshake content type
			return count
		}
		length := int(received[index+3])<<8 | int(received[index+4])
		if index+5+length > len(received) {
			return count
		}
		index += 5 + length
		count++
	}
	return count
}

func TestP16RecordCountHelperSeesFragments(t *testing.T) {
	require.Equal(t, 0, countTLSRecords(nil))
	stream := []byte{0x16, 0x03, 0x01, 0x00, 0x01, 0xaa, 0x16, 0x03, 0x01, 0x00, 0x02, 0xbb, 0xcc}
	require.Equal(t, 2, countTLSRecords(stream))
}

// TestP16AHandshakeDeadlineEndsTheFragmentPacingDelay is the defect: the cancelled handshake must
// return with its deadline, not after walking the remaining pacing delays.
func TestP16AHandshakeDeadlineEndsTheFragmentPacingDelay(t *testing.T) {
	const fallbackDelay = 1500 * time.Millisecond
	server := startLxP16SilentServer(t)

	raw, err := net.Dial("tcp", server.address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	// The opaque wrapper is what makes this the no-ACK-wait branch; both split modes are on so the
	// peer can see the fragments as records.
	fragmented, err := NewConn(&lxP16OpaqueConn{Conn: raw}, context.Background(), legacyCombinedFragmentMethod, fallbackDelay)
	require.NoError(t, err)
	require.Nil(t, fragmented.tcpConn,
		"precondition: this test is about the branch used when the TCP socket cannot be reached")

	client := tls.Client(fragmented, &tls.Config{
		ServerName:         "a.b.example.com", // four labels => three split points
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	started := time.Now()
	handshakeErr := client.HandshakeContext(ctx)
	elapsed := time.Since(started)

	var received []byte
	select {
	case received = <-server.received:
	case <-time.After(20 * time.Second):
		t.Fatal("the silent peer never saw the client's bytes")
	}
	records := countTLSRecords(received)
	t.Logf("cancelled fragmented handshake: err=%v elapsed=%s peerBytes=%d peerRecords=%d",
		handshakeErr, elapsed.Round(time.Millisecond), len(received), records)

	require.Error(t, handshakeErr, "a silent peer must not complete a handshake")
	require.GreaterOrEqual(t, records, 1,
		"the first fragment must really have reached the peer")
	// The deadline was 300 ms. The unfixed code spends (records-1) x 1.5 s here; the bound is loose
	// enough for a slow host and far below that.
	require.Less(t, elapsed, time.Second,
		"the cancelled handshake waited out the fragment pacing delay: %s", elapsed.Round(time.Millisecond))
}

// TestP16AHealthyHandshakeStillPaysThePacingDelay is the positive half: the delay must still happen
// when nothing cancelled it, so the fix cannot turn fragmentation into an unpaced burst.
func TestP16AHealthyHandshakeStillPaysThePacingDelay(t *testing.T) {
	const fallbackDelay = 120 * time.Millisecond
	const fragments = 1 // one split point: the label before the public suffix
	certificate := lxP16SelfSigned(t)
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{certificate},
		NextProtos:   []string{"h2"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	serverNegotiated := make(chan string, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverNegotiated <- ""
			return
		}
		defer conn.Close()
		tlsConn := conn.(*tls.Conn)
		if tlsConn.Handshake() != nil {
			serverNegotiated <- ""
			return
		}
		serverNegotiated <- tlsConn.ConnectionState().NegotiatedProtocol
		_, _ = tlsConn.Write([]byte("lx-p16-ok"))
	}()

	raw, err := net.Dial("tcp", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	fragmented, err := NewConn(&lxP16OpaqueConn{Conn: raw}, context.Background(), legacyCombinedFragmentMethod, fallbackDelay)
	require.NoError(t, err)
	t.Cleanup(func() { _ = fragmented.Close() })
	client := tls.Client(fragmented, &tls.Config{
		ServerName:         "a.b.example.com",
		InsecureSkipVerify: true,
		NextProtos:         []string{"h2"},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	started := time.Now()
	require.NoError(t, client.HandshakeContext(ctx))
	elapsed := time.Since(started)
	echo := make([]byte, len("lx-p16-ok"))
	_, err = io.ReadFull(client, echo)
	require.NoError(t, err)
	require.Equal(t, "lx-p16-ok", string(echo))
	require.Equal(t, "h2", <-serverNegotiated)
	require.GreaterOrEqual(t, elapsed, fragments*fallbackDelay,
		"fragmentation lost its pacing delay: %s", elapsed.Round(time.Millisecond))
	t.Logf("healthy fragmented handshake paced over %s", elapsed.Round(time.Millisecond))
}
