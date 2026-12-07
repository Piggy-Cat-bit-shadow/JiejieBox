package e2e

// FLOW-03: the byte contract of the data path, from the real inbound through the route entry.
//
// The existing system-proxy test already proves that sniffing RUNS (it selects an outbound by the
// sniffed SNI). What it does not pin is the byte contract of the sniffing wrapper: the prefix the
// sniffer consumed must be replayed to the outbound unchanged, the tail that arrived in later reads
// must stay attached to the same flow, and a slow/partial reader must not lose either end.
//
// The first scenario is the adversarial one for replay: the stream STARTS like a TLS record
// (0x16 0x03 0x03 + length) so the TLS sniffer consumes the prefix, and then carries bytes that are
// not a ClientHello, so the parse fails. A wrapper that dropped the consumed prefix, or that
// replayed it into the wrong direction, loses those bytes here while a "bytes crossed" counter
// would still look healthy.
//
// The last scenarios pin the same contract on the paths that carry the bulk: a partial-write /
// partial-read transfer with distinctive first and last bytes, and a real TLS handshake whose SNI
// is what the router reports (capability recognition and real execution must agree).

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func flow03Config(socksPort uint16) string {
	return fmt.Sprintf(`{
  "log": {"level": %q},
  "inbounds": [
    {"type": "socks", "tag": "flow03-in", "listen": "127.0.0.1", "listen_port": %d}
  ],
  "outbounds": [
    {"type": "direct", "tag": "direct"}
  ],
  "route": {
    "rules": [{"action": "sniff"}],
    "final": "direct"
  }
}`, chainLogLevel, socksPort)
}

func TestFLOW03SniffedPrefixAndTailSurviveTheRoute(t *testing.T) {
	echo := startEchoServer(t, "tcp", "127.0.0.1:0")
	tlsEcho, _, tlsPool := startTLSEchoServer(t, "tcp", "127.0.0.1:0")
	socksPort := freePort(t)
	running := startChain(t, flow03Config(socksPort))
	proxyAddress := fmt.Sprintf("127.0.0.1:%d", socksPort)
	echoPort := uint16(echo.listener.Addr().(*net.TCPAddr).Port)
	tlsPort := uint16(tlsEcho.listener.Addr().(*net.TCPAddr).Port)

	t.Run("unparseable_tls_prefix_is_replayed", func(t *testing.T) {
		conn := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", echoPort)
		defer conn.Close()
		require.NoError(t, conn.SetDeadline(time.Now().Add(15*time.Second)))

		// A TLS record header that promises 64 bytes, followed by bytes that are not a ClientHello.
		// The sniffer consumes this prefix; the parse then fails on the body.
		prefix := []byte{0x16, 0x03, 0x03, 0x00, 0x40}
		body := make([]byte, 512)
		_, err := rand.Read(body)
		require.NoError(t, err)
		copy(body[:8], []byte("PREFIX!!"))
		copy(body[len(body)-8:], []byte("BODYEND!"))

		// The two writes are separated so the sniff wrapper really sees a prefix and a tail in
		// different reads rather than one coalesced buffer.
		_, err = conn.Write(prefix)
		require.NoError(t, err)
		time.Sleep(50 * time.Millisecond)
		_, err = conn.Write(body)
		require.NoError(t, err)

		expected := append(append([]byte(nil), prefix...), body...)
		echoed := make([]byte, len(expected))
		_, err = io.ReadFull(conn, echoed)
		require.NoError(t, err, "the far end never saw the full replayed stream")
		require.True(t, bytes.Equal(expected, echoed),
			"the sniffed prefix or the tail was not replayed byte-for-byte: first mismatch at %d",
			firstMismatch(expected, echoed))
		require.Equal(t, []byte("PREFIX!!"), echoed[5:13], "the first payload byte after the sniffed header moved")
		require.Equal(t, []byte("BODYEND!"), echoed[len(echoed)-8:], "the last payload byte moved")
	})

	t.Run("partial_writes_and_partial_reads_keep_both_ends", func(t *testing.T) {
		conn := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", echoPort)
		defer conn.Close()
		require.NoError(t, conn.SetDeadline(time.Now().Add(30*time.Second)))

		payload := make([]byte, 128*1024)
		_, err := rand.Read(payload)
		require.NoError(t, err)
		copy(payload[:8], []byte("FIRSTPKT"))
		copy(payload[len(payload)-8:], []byte("LASTPKT!"))

		// Write in uneven chunks, and read in small chunks: both halves of the copy loop must
		// preserve order and completeness.
		writeDone := make(chan error, 1)
		go func() {
			for offset := 0; offset < len(payload); {
				chunk := 997
				if offset+chunk > len(payload) {
					chunk = len(payload) - offset
				}
				if _, writeErr := conn.Write(payload[offset : offset+chunk]); writeErr != nil {
					writeDone <- writeErr
					return
				}
				offset += chunk
			}
			writeDone <- nil
		}()

		echoed := make([]byte, 0, len(payload))
		buffer := make([]byte, 4096)
		for len(echoed) < len(payload) {
			read, readErr := conn.Read(buffer)
			if readErr != nil {
				require.NoError(t, readErr, "read stopped after %d of %d echoed bytes", len(echoed), len(payload))
			}
			echoed = append(echoed, buffer[:read]...)
		}
		require.NoError(t, <-writeDone)
		require.Equal(t, len(payload), len(echoed), "the echoed stream is %d bytes short or long", len(payload)-len(echoed))
		require.True(t, bytes.Equal(payload, echoed),
			"the echoed stream diverged at byte %d", firstMismatch(payload, echoed))
		require.Equal(t, []byte("FIRSTPKT"), echoed[:8])
		require.Equal(t, []byte("LASTPKT!"), echoed[len(echoed)-8:])
	})

	t.Run("sniffed_tls_capability_matches_the_execution", func(t *testing.T) {
		conn := dialSocks5(t, proxyAddress, 0x01, "127.0.0.1", tlsPort)
		defer conn.Close()
		require.NoError(t, conn.SetDeadline(time.Now().Add(15*time.Second)))
		tlsConn := tls.Client(conn, &tls.Config{ServerName: "sniffed.test", RootCAs: tlsPool})
		require.NoError(t, tlsConn.Handshake())

		payload := make([]byte, 8192)
		_, err := rand.Read(payload)
		require.NoError(t, err)
		copy(payload[:8], []byte("TLSFIRST"))
		copy(payload[len(payload)-8:], []byte("TLSLAST!"))
		_, err = tlsConn.Write(payload)
		require.NoError(t, err)
		echoed := make([]byte, len(payload))
		_, err = io.ReadFull(tlsConn, echoed)
		require.NoError(t, err)
		require.True(t, bytes.Equal(payload, echoed), "the TLS payload diverged at byte %d", firstMismatch(payload, echoed))
		require.Equal(t, []byte("TLSFIRST"), echoed[:8])
		require.Equal(t, []byte("TLSLAST!"), echoed[len(echoed)-8:])

		flows := running.tracker.waitForFlows(t, 1, 10*time.Second)
		found := false
		for _, flow := range flows {
			if flow.Protocol == "tls" && flow.Domain == "sniffed.test" {
				found = true
			}
		}
		require.True(t, found,
			"the router did not report the TLS capability the connection actually executed: %s",
			formatFlows(flows))
	})
}

func firstMismatch(expected, actual []byte) int {
	limit := len(expected)
	if len(actual) < limit {
		limit = len(actual)
	}
	for index := 0; index < limit; index++ {
		if expected[index] != actual[index] {
			return index
		}
	}
	return limit
}
