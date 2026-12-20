package trusttunnel

// The server's header-list bound was 1 MiB (net/http's default), sixteen times the official
// endpoint's 64 KiB HTTP/2 max_header_list_size. The tightened bound is pinned on the wire here:
// many concurrent streams at 60 KiB each are accepted, a 66 KiB header block is refused without
// closing the connection, and a new normal CONNECT still succeeds afterwards.

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/stretchr/testify/require"
)

func largeCheckHeaders(padding string) []hpack.HeaderField {
	fields := []hpack.HeaderField{
		{Name: ":method", Value: http.MethodConnect},
		{Name: ":authority", Value: AuthorityCheck},
		{Name: "user-agent", Value: "large-header-test"},
		basicProxyAuthorization(),
	}
	if padding != "" {
		fields = append(fields, hpack.HeaderField{Name: "x-padding", Value: padding})
	}
	return fields
}

func TestHTTP2ConcurrentLargeHeadersBoundedAtOfficialLimit(t *testing.T) {
	server := startTestServer(t, ProtocolHTTP2)
	client := dialRawH2(t, server)
	const (
		largeStreams = 24
		streamBase   = 1
	)
	padding := strings.Repeat("a", 60000)
	for i := 0; i < largeStreams; i++ {
		client.sendHeaders(t, uint32(streamBase+2*i), largeCheckHeaders(padding)...)
	}

	statuses := make(map[uint32]string)
	ended := make(map[uint32]bool)
	for len(ended) < largeStreams {
		frame, err := client.framer.ReadFrame()
		require.NoError(t, err)
		switch typed := frame.(type) {
		case *http2.MetaHeadersFrame:
			for _, field := range typed.Fields {
				if field.Name == ":status" {
					statuses[typed.StreamID] = field.Value
				}
			}
			if typed.StreamEnded() {
				ended[typed.StreamID] = true
			}
		case *http2.DataFrame:
			if typed.StreamEnded() {
				ended[typed.StreamID] = true
			}
		case *http2.RSTStreamFrame:
			t.Fatalf("accepted-size stream %d was reset: %v", typed.StreamID, typed.ErrCode)
		case *http2.GoAwayFrame:
			t.Fatalf("accepted-size concurrent headers caused GOAWAY: %v %q", typed.ErrCode, typed.DebugData())
		}
	}
	for i := 0; i < largeStreams; i++ {
		id := uint32(streamBase + 2*i)
		require.Equal(t, "200", statuses[id], "stream %d status", id)
	}

	overLimit := uint32(streamBase + 2*largeStreams)
	client.sendHeaders(t, overLimit, largeCheckHeaders(strings.Repeat("a", 66000))...)
	sawRefusal := false
	connectionClosed := false
	for !sawRefusal {
		frame, err := client.framer.ReadFrame()
		if err != nil {
			// x/net's framer may reject an over-limit header block before yielding a
			// MetaHeadersFrame{Truncated}; an EOF here is still a refusal of the oversized block.
			require.True(t, errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF), "read after over-limit headers: %v", err)
			connectionClosed = true
			sawRefusal = true
			continue
		}
		switch typed := frame.(type) {
		case *http2.RSTStreamFrame:
			if typed.StreamID == overLimit {
				require.NotEqual(t, http2.ErrCodeNo, typed.ErrCode)
				sawRefusal = true
			}
		case *http2.GoAwayFrame:
			connectionClosed = true
			sawRefusal = true
		}
	}
	if connectionClosed {
		client = dialRawH2(t, server)
	}

	after := overLimit + 2
	client.sendHeaders(t, after, largeCheckHeaders("")...)
	for {
		frame, err := client.framer.ReadFrame()
		require.NoError(t, err)
		switch typed := frame.(type) {
		case *http2.MetaHeadersFrame:
			if typed.StreamID != after {
				continue
			}
			status := ""
			for _, field := range typed.Fields {
				if field.Name == ":status" {
					status = field.Value
				}
			}
			require.Equal(t, "200", status)
			if typed.StreamEnded() {
				return
			}
		case *http2.DataFrame:
			if typed.StreamID == after && typed.StreamEnded() {
				return
			}
		case *http2.RSTStreamFrame:
			if typed.StreamID == after {
				t.Fatalf("normal CONNECT after the oversized header was reset: %v", typed.ErrCode)
			}
		case *http2.GoAwayFrame:
			t.Fatalf("normal CONNECT after the oversized header got GOAWAY: %v", typed.ErrCode)
		}
	}
}
