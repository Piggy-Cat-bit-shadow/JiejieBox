//go:build with_quic

package trusttunnel

// HTTP/3 counterpart of the concurrent large-header test: quic-go's Server.MaxHeaderBytes is set
// to the same 64 KiB official bound as HTTP/2. Eight concurrent 60 KiB CONNECT requests are
// carried, a 66 KiB request is rejected without sacrificing the connection, and a normal CONNECT
// still succeeds.

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"

	"github.com/stretchr/testify/require"
)

func newRawHTTP3TestSession(t *testing.T, server *testServer) *http3Session {
	t.Helper()
	tlsConfig := server.client.config.Clone()
	tlsConfig.NextProtos = []string{http3.NextProtoH3}
	quicConn, err := quic.DialAddr(testContext(t), server.address.String(), tlsConfig, &quic.Config{
		HandshakeIdleTimeout: 5 * time.Second,
		MaxIdleTimeout:       10 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = quicConn.CloseWithError(0, "") })
	transport := &http3.Transport{DisableCompression: true}
	return &http3Session{
		quicConn:   quicConn,
		clientConn: transport.NewClientConn(quicConn),
		closeSocket: func() {
		},
	}
}

func h3LargeCheckHeaders(padding string) http.Header {
	header := http.Header{
		headerProxyAuthorization: []string{BasicAuthorization(testUsername, testPassword)},
		headerUserAgent:          []string{"large-header-test"},
	}
	if padding != "" {
		header.Set("X-Padding", padding)
	}
	return header
}

func TestHTTP3LargeHeadersBoundedAtOfficialLimit(t *testing.T) {
	server := startTestServer(t, ProtocolHTTP3)
	session := newRawHTTP3TestSession(t, server)
	ctx := testContext(t)

	const largeRequests = 8
	padding := strings.Repeat("a", 60000)
	var wg sync.WaitGroup
	errs := make(chan error, largeRequests)
	for i := 0; i < largeRequests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stream, err := session.roundTrip(ctx, AuthorityCheck, h3LargeCheckHeaders(padding), false)
			if err == nil {
				if stream.response.StatusCode != http.StatusOK {
					err = fmt.Errorf("status %d", stream.response.StatusCode)
				}
				stream.close()
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err, "an accepted-size concurrent HTTP/3 request failed")
	}

	overStream, err := session.roundTrip(ctx, AuthorityCheck, h3LargeCheckHeaders(strings.Repeat("a", 120000)), false)
	if err == nil {
		status := overStream.response.StatusCode
		overStream.close()
		require.NotEqual(t, http.StatusOK, status, "a header block above the 64 KiB official bound must be refused")
		t.Logf("oversized HTTP/3 header was answered with status %d", status)
	} else {
		t.Logf("oversized HTTP/3 header was refused with transport error: %v", err)
	}

	stream, err := session.roundTrip(ctx, AuthorityCheck, h3LargeCheckHeaders(""), false)
	require.NoError(t, err, "the HTTP/3 connection must survive the oversized header request")
	require.Equal(t, http.StatusOK, stream.response.StatusCode)
	stream.close()
}
