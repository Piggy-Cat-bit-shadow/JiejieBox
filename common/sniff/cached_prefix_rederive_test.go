package sniff_test

// The cached prefix is sniffed even when the connection has nothing more to give.
//
// # The defect this covers
//
// A second sniff rule receives the payload an EARLIER rule already read (`buffers`), and the
// connection may have nothing more right now: the client finished its request and is waiting for
// the response, or the stream is half-closed. peekStream used to read first and sniff second, so
// that first read failed (EOF) and the call returned "read payload: EOF" WITHOUT ever running the
// sniffers over the bytes it already held. The second rule only worked if the peer happened to
// send more, which made it depend on timing rather than on the configuration.
//
// # Why this is observable and not a corner case
//
// The whole point of passing `buffers` is that the payload is already available. A rule that
// configures a different sniffer set is asking to inspect those bytes; refusing because the peer
// is quiet answers a different question.

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

func TestPeekStreamSniffsTheCachedPrefixWhenTheFirstReadFails(t *testing.T) {
	// The payload an earlier rule already read: a complete HTTP request.
	payload := []byte("GET /cached HTTP/1.1\r\nHost: cached.example\r\n\r\n")
	cached := buf.NewSize(len(payload))
	cached.Write(payload)

	// The connection has nothing more: the reader's first call reports EOF.
	conn := &scriptedConn{terminal: io.EOF}
	destination := buf.NewSize(64)

	metadata := &adapter.InboundContext{}
	err := sniff.PeekStream(context.Background(), metadata, conn,
		[]*buf.Buffer{cached}, destination, time.Second, sniff.HTTPHost)

	require.NoError(t, err, "the HTTP host was already in hand; a failed read must not hide it")
	require.Equal(t, "cached.example", metadata.Domain)
}

// Without a cached prefix there is nothing to sniff, and the read failure IS the answer - the
// original behaviour must survive for the first rule.
func TestPeekStreamReportsTheReadFailureWithNothingCached(t *testing.T) {
	conn := &scriptedConn{terminal: io.EOF}
	destination := buf.NewSize(64)

	metadata := &adapter.InboundContext{}
	err := sniff.PeekStream(context.Background(), metadata, conn, nil, destination, time.Second, sniff.HTTPHost)

	require.Error(t, err)
	require.Contains(t, err.Error(), "read payload")
	require.Empty(t, metadata.Domain)
}

// The cached bytes must reach the sniffer intact and in order: a Host split across two cached
// segments must still be assembled.
func TestPeekStreamCachedPrefixKeepsEveryByte(t *testing.T) {
	first := buf.NewSize(32)
	first.Write([]byte("GET /a HTTP/1.1\r\nHost: one.exa"))
	second := buf.NewSize(32)
	second.Write([]byte("mple\r\n\r\n"))

	conn := &scriptedConn{terminal: io.EOF}
	destination := buf.NewSize(16)

	metadata := &adapter.InboundContext{}
	err := sniff.PeekStream(context.Background(), metadata, conn,
		[]*buf.Buffer{first, second}, destination, time.Second, sniff.HTTPHost)

	require.NoError(t, err)
	require.Equal(t, "one.example", metadata.Domain)
}

// A sniff that still needs more data cannot get it from a connection that has already reported
// EOF: the read failure travels with the verdicts instead of being reported as "need more data".
func TestPeekStreamDoesNotPromiseMoreDataAfterAReadFailure(t *testing.T) {
	header := buf.NewSize(16)
	header.Write([]byte("GET / HTTP/1.1\r\n"))

	conn := &scriptedConn{terminal: io.EOF}
	destination := buf.NewSize(16)

	metadata := &adapter.InboundContext{}
	err := sniff.PeekStream(context.Background(), metadata, conn,
		[]*buf.Buffer{header}, destination, time.Second, sniff.HTTPHost)

	require.Error(t, err)
	require.Contains(t, err.Error(), "read payload",
		"the call must report the failure it actually hit, not another round it cannot perform")
	require.Empty(t, metadata.Domain)
}
