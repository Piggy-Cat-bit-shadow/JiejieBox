package transport

// The HTTPS DNS transport remembers an ALPN mismatch in a fallback latch so that a server which
// does not speak h2 is not re-negotiated on every query. These tests pin both halves of that
// contract:
//
//   - the latch survives ordinary queries (no per-query probe), and
//   - Reset rebuilds the wrapper, which must forget the transient mismatch and allow one new h2
//     probe. Without that, a path that downgraded once (a proxy, a captive portal, a middlebox that
//     strips ALPN) would pin the transport to HTTP/1.1 for the rest of the process even after the
//     path recovers.
//
// The tests drive the REAL wrapper, a REAL TLS handshake and a REAL HTTP server, so the latch is
// set by the same code that sets it in production. The dial-counting dialer only observes how many
// TCP/TLS connections the transport opened.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// doHCountingDialer performs the TLS handshake itself and counts every connection the transport
// opens. The transport under test is given a nil tls.Config, so this dialer is the only TLS layer;
// it advertises both h2 and HTTP/1.1 exactly like the production dialer's ALPN list.
type doHCountingDialer struct {
	access    sync.Mutex
	address   string
	tlsConfig *tls.Config
	dials     atomic.Int32
}

func newDoHCountingDialer(address string) *doHCountingDialer {
	return &doHCountingDialer{
		address: address,
		tlsConfig: &tls.Config{
			InsecureSkipVerify: true,
			NextProtos:         []string{"h2", "http/1.1"},
		},
	}
}

func (d *doHCountingDialer) setAddress(address string) {
	d.access.Lock()
	defer d.access.Unlock()
	d.address = address
}

func (d *doHCountingDialer) currentAddress() string {
	d.access.Lock()
	defer d.access.Unlock()
	return d.address
}

func (d *doHCountingDialer) DialContext(ctx context.Context, network string, _ M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	rawConn, err := (&net.Dialer{}).DialContext(ctx, network, d.currentAddress())
	if err != nil {
		return nil, err
	}
	tlsConn := tls.Client(rawConn, d.tlsConfig)
	if err = tlsConn.HandshakeContext(ctx); err != nil {
		rawConn.Close()
		return nil, err
	}
	// The wrapper's ALPN check asserts the connection to common/tls.Conn (net.Conn plus NetConn,
	// HandshakeContext and ConnectionState); crypto/tls.Conn only lacks NetConn.
	return &doHTLSConn{Conn: tlsConn}, nil
}

func (d *doHCountingDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

type doHTLSConn struct {
	*tls.Conn
}

func (c *doHTLSConn) NetConn() net.Conn {
	return c.Conn
}

// doHHandler answers one RFC 8484 POST and records the HTTP major version the request used.
func doHHandler(protoSeen *atomic.Int32) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if protoSeen != nil {
			protoSeen.Store(int32(request.ProtoMajor))
		}
		body, err := io.ReadAll(request.Body)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		var query mDNS.Msg
		if err = query.Unpack(body); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}
		response := &mDNS.Msg{
			MsgHdr:   mDNS.MsgHdr{Id: query.Id, Response: true, RecursionAvailable: true},
			Question: query.Question,
		}
		if len(query.Question) == 1 {
			response.Answer = []mDNS.RR{&mDNS.A{
				Hdr: mDNS.RR_Header{
					Name:   query.Question[0].Name,
					Rrtype: mDNS.TypeA,
					Class:  mDNS.ClassINET,
					Ttl:    60,
				},
				A: net.IPv4(192, 0, 2, 1).To4(),
			}}
		}
		payload, err := response.Pack()
		if err != nil {
			http.Error(writer, err.Error(), http.StatusInternalServerError)
			return
		}
		writer.Header().Set("Content-Type", MimeType)
		_, _ = writer.Write(payload)
	})
}

func newDoHTestTransport(t *testing.T, dialer N.Dialer, scheme string, serverAddr M.Socksaddr) *HTTPSTransport {
	t.Helper()
	transport := NewHTTPSRaw(
		boxDNS.NewTransportAdapterWithRemoteOptions(constant.DNSTypeHTTPS, "doh-latch-test", option.RemoteDNSServerOptions{}),
		log.NewNOPFactory().NewLogger("doh-latch-test"),
		dialer,
		&url.URL{Scheme: scheme, Host: "dns.example", Path: "/dns-query"},
		http.Header{},
		serverAddr,
		nil,
	)
	t.Cleanup(transport.CloseIdleConnections)
	return transport
}

func exchangeDoH(t *testing.T, transport *HTTPSTransport, name string) {
	t.Helper()
	query := new(mDNS.Msg)
	query.SetQuestion(mDNS.Fqdn(name), mDNS.TypeA)
	query.RecursionDesired = true
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	response, err := transport.Exchange(ctx, query)
	require.NoError(t, err)
	require.Len(t, response.Answer, 1)
}

// TestDoHResetAllowsOneNewH2Probe is the red->green test: the first query learns that h2 is not
// negotiated and falls back; the next query without Reset must stay on HTTP/1.1; Reset must make
// the following query probe h2 once more before falling back again.
//
// The server only speaks HTTP/1.1, so the probe is rejected by ALPN every time and the query still
// succeeds over HTTP/1.1. That keeps the assertion about the DIAL, not about the server.
func TestDoHResetAllowsOneNewH2Probe(t *testing.T) {
	server := httptest.NewTLSServer(doHHandler(nil))
	t.Cleanup(server.Close)
	dialer := newDoHCountingDialer(server.Listener.Addr().String())
	transport := newDoHTestTransport(t, dialer, "https", M.SocksaddrFromNet(server.Listener.Addr()))

	exchangeDoH(t, transport, "first.example")
	require.EqualValues(t, 2, dialer.dials.Load(),
		"first query must spend one H2 attempt on the ALPN mismatch and one HTTP/1.1 retry")

	exchangeDoH(t, transport, "second.example")
	require.EqualValues(t, 2, dialer.dials.Load(),
		"without Reset the latch must hold: the next query reuses HTTP/1.1 and must not renegotiate")

	transport.Reset()
	exchangeDoH(t, transport, "third.example")
	require.EqualValues(t, 4, dialer.dials.Load(),
		"after Reset the next query must probe H2 once again before falling back to HTTP/1.1")
}

// TestDoHDoesNotProbeH2OnEveryQuery is the anti-jitter control. It must pass both before and after
// the Reset change: the latch keeps its meaning for the lifetime of one wrapper.
func TestDoHDoesNotProbeH2OnEveryQuery(t *testing.T) {
	server := httptest.NewTLSServer(doHHandler(nil))
	t.Cleanup(server.Close)
	dialer := newDoHCountingDialer(server.Listener.Addr().String())
	transport := newDoHTestTransport(t, dialer, "https", M.SocksaddrFromNet(server.Listener.Addr()))

	exchangeDoH(t, transport, "first.example")
	require.EqualValues(t, 2, dialer.dials.Load())

	for i := 0; i < 3; i++ {
		exchangeDoH(t, transport, "follow-up.example")
	}
	require.EqualValues(t, 2, dialer.dials.Load(),
		"three more queries must all reuse the HTTP/1.1 connection, not probe H2 per query")
}

// TestDoHRecoversH2AfterReset proves the recovered path is usable, not merely probed: after a
// downgrade on the HTTP/1.1-only server, the same transport is pointed at an h2-capable server and
// Reset; the next query must be served over HTTP/2.
func TestDoHRecoversH2AfterReset(t *testing.T) {
	fallbackServer := httptest.NewTLSServer(doHHandler(nil))
	t.Cleanup(fallbackServer.Close)
	dialer := newDoHCountingDialer(fallbackServer.Listener.Addr().String())
	transport := newDoHTestTransport(t, dialer, "https", M.SocksaddrFromNet(fallbackServer.Listener.Addr()))

	exchangeDoH(t, transport, "downgraded.example")

	protoSeen := new(atomic.Int32)
	h2Server := httptest.NewUnstartedServer(doHHandler(protoSeen))
	h2Server.EnableHTTP2 = true
	h2Server.StartTLS()
	t.Cleanup(h2Server.Close)

	dialer.setAddress(h2Server.Listener.Addr().String())
	transport.Reset()
	exchangeDoH(t, transport, "recovered.example")
	require.EqualValues(t, 2, protoSeen.Load(),
		"after Reset the transport must negotiate h2 again and serve the query over HTTP/2")
}

// TestPlainHTTPDoHStaysOnHTTP1AfterReset keeps the scheme-based mode pinned: a plain-HTTP DoH
// endpoint (the one Tailscale supplies) can never negotiate h2, so Reset must not re-enable the
// probe for it.
func TestPlainHTTPDoHStaysOnHTTP1AfterReset(t *testing.T) {
	server := httptest.NewServer(doHHandler(nil))
	t.Cleanup(server.Close)
	dialer := &plainDoHDialer{}
	transport := newDoHTestTransport(t, dialer, "http", M.SocksaddrFromNet(server.Listener.Addr()))

	exchangeDoH(t, transport, "first.example")
	require.EqualValues(t, 1, dialer.dials.Load())

	transport.Reset()
	exchangeDoH(t, transport, "second.example")
	require.EqualValues(t, 2, dialer.dials.Load(),
		"a plain-HTTP DoH endpoint must stay on HTTP/1.1 across Reset, never probing H2")
}

type plainDoHDialer struct {
	dials atomic.Int32
}

func (d *plainDoHDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	return (&net.Dialer{}).DialContext(ctx, network, destination.String())
}

func (d *plainDoHDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}
