package masque

// The two DoH shapes, exercised against a REAL HTTP/2 DoH server.
//
// # What these prove that the policy tests do not
//
// The capability tests show which shape is compiled for an advertisement. These show that the
// compiled tunnel-HTTPS shape actually works: RFC 8484 POST, TLS verified against the
// certificate store, HTTP/2 negotiated because the server named h2, and the TCP flow handed to
// the MASQUE device (the only dialer in the test) rather than to the host resolver.
//
// The H3->H2 fallback case is the audit's M2-04: an `alpn=h2` advertisement (or any assignment
// recompiled after the tunnel fell back from H3 to H2) used to fail closed. It is now carried by
// an ordinary inner HTTPS connection, and only genuinely unsupported advertisements stay
// unusable.

import (
	"bytes"
	"context"
	stdTLS "crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/dns/dnsmessage"
)

// testCertificateStore is the certificate store service the DoH TLS config takes its roots from.
type testCertificateStore struct {
	pool *x509.CertPool
}

func (s *testCertificateStore) Name() string                                   { return "test" }
func (s *testCertificateStore) Start(adapter.StartStage, *adapter.Scope) error { return nil }
func (s *testCertificateStore) Pool() *x509.CertPool                           { return s.pool }
func (s *testCertificateStore) ExclusiveAnchors() bool                         { return false }

var errTestNotAHostDial = errors.New("test: the tunnel device is the only dialer")

// assignedDoHDialer is the MASQUE device for one test: every dial is recorded, and TCP is mapped
// onto the real loopback DoH server. The destination it was asked for is what proves the request
// went to the ASSIGNED resolver address rather than to a host lookup of the authority.
type assignedDoHDialer struct {
	target net.Addr
	access sync.Mutex
	dials  int
	last   M.Socksaddr
}

func newAssignedDoHDialer(target net.Addr) *assignedDoHDialer {
	return &assignedDoHDialer{target: target}
}

func (d *assignedDoHDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.access.Lock()
	d.dials++
	d.last = destination
	d.access.Unlock()
	if network != N.NetworkTCP {
		return nil, errTestNotAHostDial
	}
	var dialer net.Dialer
	return dialer.DialContext(ctx, "tcp", d.target.String())
}

func (d *assignedDoHDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, errTestNotAHostDial
}

func (d *assignedDoHDialer) snapshot() (int, M.Socksaddr) {
	d.access.Lock()
	defer d.access.Unlock()
	return d.dials, d.last
}

// assignedDoHCertificate issues a certificate valid for "doh.example" plus the root pool a client
// must trust.
func assignedDoHCertificate(t *testing.T) (stdTLS.Certificate, *x509.CertPool) {
	t.Helper()
	keyPEM, certPEM, err := boxTLS.GenerateCertificate(nil, nil, time.Now, "doh.example", time.Now().Add(time.Hour))
	require.NoError(t, err)
	pair, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	require.NoError(t, err)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return pair, pool
}

// assignedDoHHandler answers one RFC 8484 POST with a fixed A record.
func assignedDoHHandler() http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		body, readErr := io.ReadAll(io.LimitReader(request.Body, 65535))
		if readErr != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		var query mDNS.Msg
		if err := query.Unpack(body); err != nil {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		response := new(mDNS.Msg)
		response.SetReply(&query)
		response.Answer = []mDNS.RR{&mDNS.A{
			Hdr: mDNS.RR_Header{Name: query.Question[0].Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
			A:   net.IPv4(192, 0, 2, 99),
		}}
		payload, packErr := response.Pack()
		if packErr != nil {
			writer.WriteHeader(http.StatusInternalServerError)
			return
		}
		writer.Header().Set("Content-Type", "application/dns-message")
		_, _ = writer.Write(payload)
	}
}

// startAssignedH2DoHServer runs a real HTTP/2 DoH server whose certificate is valid for
// "doh.example", and returns its address plus the root pool a client must trust.
func startAssignedH2DoHServer(t *testing.T) (net.Addr, *x509.CertPool) {
	t.Helper()
	pair, pool := assignedDoHCertificate(t)
	server := httptest.NewUnstartedServer(assignedDoHHandler())
	server.EnableHTTP2 = true
	server.TLS = &stdTLS.Config{
		Certificates: []stdTLS.Certificate{pair},
		NextProtos:   []string{"h2"},
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server.Listener.Addr(), pool
}

// assignedDoHTransport builds the per-lookup transport for one compiled configuration, with the
// certificate store injected the way the endpoint's construction context carries it.
func assignedDoHTransport(t *testing.T, dialer N.Dialer, configuration dnsConfigurationSnapshot, pool *x509.CertPool, executor dohExecutor) *configurationDNSTransport {
	t.Helper()
	transport := newConfigurationDNSTransport(logger.NOP(), dialer, "test", configuration, executor)
	if pool != nil {
		transport.serviceContext = service.ContextWith[adapter.CertificateStore](
			context.Background(), &testCertificateStore{pool: pool})
	}
	return transport
}

// assignedH2DoHResolver builds the M2-04 advertisement: an h2-only DoH origin, an assigned inner
// address, an explicit port, and no-default-alpn (plain DNS withdrawn).
func assignedH2DoHResolver() masque.DNSNameserver {
	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h2"), "10.0.0.53")
	nameserver.ServiceParameters[dnsmessage.SVCParamKey(3)] = []byte{0x20, 0xFB} // 8443
	nameserver.ServiceParameters[dnsmessage.SVCParamNoDefaultALPN] = nil
	return nameserver
}

// tcpRoutedCapability routes 10.0.0.0/24 for every protocol, so the assigned address is
// reachable over TCP through the tunnel.
func tcpRoutedCapability() resolverCapability {
	return resolverCapability{routes: []masque.AddressRange{{
		Start: netip.MustParseAddr("10.0.0.0"), End: netip.MustParseAddr("10.0.0.255"), Protocol: protocolAll,
	}}}
}

// TestH2OnlyAssignedDoHIsCarriedThroughTheTunnel is the M2-04 green: an h2-only, no-default-alpn
// assignment that used to be marked unusable now answers over an inner HTTP/2 connection.
func TestH2OnlyAssignedDoHIsCarriedThroughTheTunnel(t *testing.T) {
	serverAddress, pool := startAssignedH2DoHServer(t)
	dialer := newAssignedDoHDialer(serverAddress)

	snapshot := compile(t, tcpRoutedCapability(), []string{""}, assignedH2DoHResolver())
	decision := snapshot.decide("host.internal.example.")
	require.True(t, decision.claimed)
	require.True(t, decision.usable, "h2-only, encrypted-only DoH must be usable through the tunnel")
	resolver := decision.configuration.resolvers[0]
	require.NotNil(t, resolver.doh)
	require.False(t, resolver.doh.sameConnection)
	require.Equal(t, "doh.example:8443", resolver.doh.authority)
	require.Nil(t, resolver.plain, "no-default-alpn withdrew plain DNS")

	transport := assignedDoHTransport(t, dialer, decision.configuration, pool, nil)
	query := new(mDNS.Msg)
	query.SetQuestion("host.internal.example.", mDNS.TypeA)
	response, err := transport.Exchange(context.Background(), query)
	require.NoError(t, err, "the DoH request must be carried over an inner HTTP/2 connection")
	require.Len(t, response.Answer, 1)
	answer, isA := response.Answer[0].(*mDNS.A)
	require.True(t, isA)
	require.Equal(t, "192.0.2.99", answer.A.String())

	dials, lastDestination := dialer.snapshot()
	require.Equal(t, 1, dials, "the query must dial the tunnel device, not a host resolver")
	require.Equal(t, "10.0.0.53:8443", lastDestination.String(),
		"the dial must address the ASSIGNED resolver address and port, never the authority's host name")
}

// TestSameConnectionDoHIsPreferredOverTheTunnel proves the coalescing preference still wins when
// both shapes are compiled: the tunnel connection serves the request and no inner dial happens.
func TestSameConnectionDoHIsPreferredOverTheTunnel(t *testing.T) {
	serverAddress, pool := startAssignedH2DoHServer(t)
	dialer := newAssignedDoHDialer(serverAddress)

	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h2", "h3"), "10.0.0.53")
	snapshot := compile(t, h3SessionCapability("doh.example"), []string{""}, nameserver)
	decision := snapshot.decide("host.internal.example.")
	require.True(t, decision.usable)
	resolver := decision.configuration.resolvers[0]
	require.True(t, resolver.doh.sameConnection)
	require.NotEmpty(t, resolver.doh.tunnelAddresses, "the h2 shape is compiled as a fallback")

	executor := &answeringDoHExecutor{}
	transport := assignedDoHTransport(t, dialer, decision.configuration, pool, executor)
	query := new(mDNS.Msg)
	query.SetQuestion("host.internal.example.", mDNS.TypeA)
	response, err := transport.Exchange(context.Background(), query)
	require.NoError(t, err)
	require.Len(t, response.Answer, 1)
	require.Equal(t, 1, executor.calls)
	dials, _ := dialer.snapshot()
	require.Zero(t, dials, "a working same-connection DoH must not dial the tunnel device")
}

// TestAFailedSameConnectionDoHRequestFallsBackToTheTunnel is the runtime half of the H3->H2
// behaviour: the compiled session capability can go stale between compile and query, and the
// tunnel shape then carries the query instead of failing the resolver.
func TestAFailedSameConnectionDoHRequestFallsBackToTheTunnel(t *testing.T) {
	serverAddress, pool := startAssignedH2DoHServer(t)
	dialer := newAssignedDoHDialer(serverAddress)

	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h2", "h3"), "10.0.0.53")
	snapshot := compile(t, h3SessionCapability("doh.example"), []string{""}, nameserver)
	decision := snapshot.decide("host.internal.example.")
	require.True(t, decision.usable)

	transport := assignedDoHTransport(t, dialer, decision.configuration, pool, failingDoHExecutor{})
	query := new(mDNS.Msg)
	query.SetQuestion("host.internal.example.", mDNS.TypeA)
	response, err := transport.Exchange(context.Background(), query)
	require.NoError(t, err, "a failed coalesced request must fall back to the tunnel HTTPS shape")
	require.Len(t, response.Answer, 1)
	dials, lastDestination := dialer.snapshot()
	require.Equal(t, 1, dials)
	require.Equal(t, "10.0.0.53:443", lastDestination.String())
}

// TestH3ToH2SessionFallbackKeepsH2AssignedDoHUsable is the compile-time half of the same case:
// the server did not resend the assignment, the session simply fell back to HTTP/2, and the
// recompiled snapshot must keep the resolver usable.
func TestH3ToH2SessionFallbackKeepsH2AssignedDoHUsable(t *testing.T) {
	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h2", "h3"), "10.0.0.53")

	onH3 := compile(t, h3SessionCapability("doh.example"), []string{""}, nameserver).
		decide("host.internal.example.")
	require.True(t, onH3.usable)
	require.True(t, onH3.configuration.resolvers[0].doh.sameConnection)

	fallback := resolverCapability{routes: allRoutes()}
	onH2 := compile(t, fallback, []string{""}, nameserver).decide("host.internal.example.")
	require.True(t, onH2.usable, "the H3->H2 fallback must not make the assigned DoH unusable")
	resolver := onH2.configuration.resolvers[0]
	require.NotNil(t, resolver.doh)
	require.False(t, resolver.doh.sameConnection)
	require.NotEmpty(t, resolver.doh.tunnelAddresses)
}

// TestAnH3OnlyAdvertisementIsNotOfferedOverHTTP2 is the negative control for the new shape: the
// server named only h3, so an HTTP/2 connection is not ours to make even though the address is
// routable and the session is HTTP/2.
func TestAnH3OnlyAdvertisementIsNotOfferedOverHTTP2(t *testing.T) {
	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h3"), "10.0.0.53")
	nameserver.ServiceParameters[dnsmessage.SVCParamNoDefaultALPN] = nil

	decision := compile(t, resolverCapability{routes: allRoutes()}, []string{""}, nameserver).
		decide("host.internal.example.")
	require.True(t, decision.claimed)
	require.False(t, decision.usable,
		"h3-only on an H2 session: no h2 was named, so the tunnel-HTTPS shape must not be invented")
	require.Equal(t, unusableNoTransport, decision.configuration.resolvers[0].unusable)
}

// TestH2AssignedDoHNeedsATCPRoute proves the new shape stays inside the tunnel: a UDP-only route
// does not carry an HTTP/2 connection, and the request must fail closed rather than dial outside.
func TestH2AssignedDoHNeedsATCPRoute(t *testing.T) {
	nameserver := dohResolverWithALPN(1, "doh.example", "/dns-query{?dns}", alpnWire("h2"), "10.0.0.53")
	nameserver.ServiceParameters[dnsmessage.SVCParamNoDefaultALPN] = nil

	udpOnly := resolverCapability{routes: []masque.AddressRange{{
		Start: netip.MustParseAddr("10.0.0.0"), End: netip.MustParseAddr("10.0.0.255"), Protocol: protocolUDP,
	}}}
	decision := compile(t, udpOnly, []string{""}, nameserver).decide("host.internal.example.")
	require.True(t, decision.claimed)
	require.False(t, decision.usable, "an HTTP/2 connection needs a TCP route through the tunnel")
	resolver := decision.configuration.resolvers[0]
	require.Nil(t, resolver.doh)
	require.Nil(t, resolver.plain)
}

// answeringDoHExecutor stands in for the live HTTP/3 connection and returns a canned answer.
type answeringDoHExecutor struct {
	calls int
}

func (e *answeringDoHExecutor) RoundTripExistingHTTP3(ctx context.Context, request *http.Request) (*http.Response, error) {
	e.calls++
	body, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	var query mDNS.Msg
	if err = query.Unpack(body); err != nil {
		return nil, err
	}
	response := new(mDNS.Msg)
	response.SetReply(&query)
	response.Answer = []mDNS.RR{&mDNS.A{
		Hdr: mDNS.RR_Header{Name: query.Question[0].Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
		A:   net.IPv4(192, 0, 2, 98),
	}}
	payload, err := response.Pack()
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{"Content-Type": []string{"application/dns-message"}},
		Body:       io.NopCloser(bytes.NewReader(payload)),
	}, nil
}
