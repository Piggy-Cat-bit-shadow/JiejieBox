package masque

// D02b: the assigned-DoH entry must not widen the ALPN set the resolver advertised.
//
// The tunnel-HTTPS DoH shape hands the advertised protocols to dns/transport.NewHTTPSRaw as its
// TLS config. The HTTP/1.1 fallback used to be unconditional, so an h2-only advertisement whose
// first handshake succeeded without negotiating h2 produced a SECOND ClientHello offering
// http/1.1, followed by an HTTP/1.1 request - a protocol the server never named.
//
// These tests drive the real compiled assignment, the real TLS config and a real server that
// records every ClientHello's ALPN list and every served request.

import (
	"context"
	stdTLS "crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	dnsTransport "github.com/sagernet/sing-box/dns/transport"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

// recordedAssignedDoHServer accepts TLS but records the ALPN list of every ClientHello and the
// HTTP major version of every served request.
type recordedAssignedDoHServer struct {
	*httptest.Server
	access   sync.Mutex
	offered  [][]string
	requests []int
}

func startRecordedAssignedDoHServer(t *testing.T, nextProtos []string) (net.Addr, *x509.CertPool, *recordedAssignedDoHServer) {
	t.Helper()
	pair, pool := assignedDoHCertificate(t)
	recorded := &recordedAssignedDoHServer{}
	handler := assignedDoHHandler()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recorded.access.Lock()
		recorded.requests = append(recorded.requests, request.ProtoMajor)
		recorded.access.Unlock()
		handler.ServeHTTP(writer, request)
	}))
	// A non-nil empty list means the server performs no ALPN selection: the handshake succeeds
	// but negotiates nothing, which is the stripped-ALPN path that latches the fallback. A nil
	// list would be replaced by httptest with http/1.1.
	server.TLS = &stdTLS.Config{
		Certificates: []stdTLS.Certificate{pair},
		NextProtos:   append([]string{}, nextProtos...),
		GetConfigForClient: func(hello *stdTLS.ClientHelloInfo) (*stdTLS.Config, error) {
			recorded.access.Lock()
			recorded.offered = append(recorded.offered, append([]string(nil), hello.SupportedProtos...))
			recorded.access.Unlock()
			return nil, nil
		},
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	recorded.Server = server
	return server.Listener.Addr(), pool, recorded
}

func (s *recordedAssignedDoHServer) snapshot() (offered [][]string, requests []int) {
	s.access.Lock()
	defer s.access.Unlock()
	return append([][]string(nil), s.offered...), append([]int(nil), s.requests...)
}

// TestH2OnlyAssignedDoHDoesNotFallBackToHTTP1 is the P2 red->green case at the assigned entry: the
// resolver named only h2, the first TLS handshake succeeded but negotiated nothing, and the
// transport must report a policy refusal instead of making a second, wider attempt.
func TestH2OnlyAssignedDoHDoesNotFallBackToHTTP1(t *testing.T) {
	serverAddress, pool, server := startRecordedAssignedDoHServer(t, nil)
	dialer := newAssignedDoHDialer(serverAddress)

	snapshot := compile(t, tcpRoutedCapability(), []string{""}, assignedH2DoHResolver())
	decision := snapshot.decide("host.internal.example.")
	require.True(t, decision.usable, "h2-only, encrypted-only DoH must remain usable through the tunnel")
	require.False(t, decision.configuration.resolvers[0].doh.sameConnection)

	transport := assignedDoHTransport(t, dialer, decision.configuration, pool, nil)
	query := new(mDNS.Msg)
	query.SetQuestion("host.internal.example.", mDNS.TypeA)
	response, err := transport.Exchange(context.Background(), query)
	offered, requests := server.snapshot()
	t.Logf("assigned h2-only DoH: offered=%v requests=%v err=%v", offered, requests, err)

	require.Nil(t, response)
	require.Error(t, err)
	require.ErrorIs(t, err, dnsTransport.ErrHTTP1FallbackNotAdvertised,
		"the refusal must be identifiable rather than a generic DoH failure")
	require.Equal(t, [][]string{{"h2"}}, offered,
		"no second ClientHello may offer a protocol outside the advertisement")
	require.Empty(t, requests, "the server never named http/1.1, so no HTTP/1.1 request is ours to send")
	dials, lastDestination := dialer.snapshot()
	require.Equal(t, 1, dials, "the refused fallback must not dial the tunnel device again")
	require.Equal(t, "10.0.0.53:8443", lastDestination.String())
}

// TestAssignedDoHAdvertisedHTTP1StillDowngrades keeps the safe half: when the advertisement names
// http/1.1, the fallback is legal and must still carry the query.
func TestAssignedDoHAdvertisedHTTP1StillDowngrades(t *testing.T) {
	serverAddress, pool, server := startRecordedAssignedDoHServer(t, []string{"http/1.1"})
	dialer := newAssignedDoHDialer(serverAddress)

	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h2", "http/1.1"), "10.0.0.53")
	nameserver.ServiceParameters[dnsmessage.SVCParamKey(3)] = []byte{0x20, 0xFB} // 8443
	nameserver.ServiceParameters[dnsmessage.SVCParamNoDefaultALPN] = nil

	decision := compile(t, tcpRoutedCapability(), []string{""}, nameserver).decide("host.internal.example.")
	require.True(t, decision.usable)

	transport := assignedDoHTransport(t, dialer, decision.configuration, pool, nil)
	query := new(mDNS.Msg)
	query.SetQuestion("host.internal.example.", mDNS.TypeA)
	response, err := transport.Exchange(context.Background(), query)
	offered, requests := server.snapshot()
	t.Logf("assigned h2-or-h1 DoH: offered=%v requests=%v err=%v", offered, requests, err)

	require.NoError(t, err)
	require.Len(t, response.Answer, 1)
	require.Equal(t, [][]string{{"h2", "http/1.1"}, {"http/1.1"}}, offered,
		"the probe offers the advertised set and the fallback offers only the advertised http/1.1")
	require.Equal(t, []int{1}, requests)
	dials, _ := dialer.snapshot()
	require.Equal(t, 2, dials)
}
