package transport

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"sync/atomic"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

type r23CountingConn struct {
	closed atomic.Int32
}

func (c *r23CountingConn) Read([]byte) (int, error)         { return 0, net.ErrClosed }
func (c *r23CountingConn) Write(p []byte) (int, error)      { return 0, net.ErrClosed }
func (c *r23CountingConn) Close() error                     { c.closed.Add(1); return nil }
func (c *r23CountingConn) LocalAddr() net.Addr              { return nil }
func (c *r23CountingConn) RemoteAddr() net.Addr             { return nil }
func (c *r23CountingConn) SetDeadline(time.Time) error      { return nil }
func (c *r23CountingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *r23CountingConn) SetWriteDeadline(time.Time) error { return nil }

// r23PlanDialer returns a partial-success connection (conn, err) on the first DialContext and
// then falls through to the real system dialer, so a test can observe both the cleanup of the
// first failed attempt and a subsequent successful DNS exchange at the real transport entry.
type r23PlanDialer struct {
	partial *r23CountingConn
	calls   atomic.Int32
}

func (d *r23PlanDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if d.calls.Add(1) == 1 {
		return d.partial, errors.New("dial failed after producing a partial connection")
	}
	return N.SystemDialer.DialContext(ctx, network, destination)
}

func (d *r23PlanDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return N.SystemDialer.ListenPacket(ctx, destination)
}

func r23ServeTCPDNS(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				for {
					request, readErr := ReadMessage(conn)
					if readErr != nil {
						return
					}
					response := r23AnswerResponse(request, "192.0.2.7")
					if WriteMessage(conn, request.Id, response) != nil {
						return
					}
				}
			}()
		}
	}()
	return listener
}

func r23ServeUDPDNS(t *testing.T) net.PacketConn {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, remote, readErr := conn.ReadFrom(buffer)
			if readErr != nil {
				return
			}
			request := new(mDNS.Msg)
			if request.Unpack(buffer[:n]) != nil {
				continue
			}
			response := r23AnswerResponse(request, "192.0.2.7")
			raw, packErr := response.Pack()
			if packErr != nil {
				continue
			}
			_, _ = conn.WriteTo(raw, remote)
		}
	}()
	return conn
}

func r23ServeTruncatedUDPDNS(t *testing.T) net.PacketConn {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, remote, readErr := conn.ReadFrom(buffer)
			if readErr != nil {
				return
			}
			request := new(mDNS.Msg)
			if request.Unpack(buffer[:n]) != nil {
				continue
			}
			response := new(mDNS.Msg)
			response.SetReply(request)
			response.Truncated = true
			raw, packErr := response.Pack()
			if packErr != nil {
				continue
			}
			_, _ = conn.WriteTo(raw, remote)
		}
	}()
	return conn
}

// r23UDPThenPartialDialer lets the first UDP dial succeed (so the transport receives a TC
// response and enters exchangeTCP), then returns a partial TCP connection together with an
// error on the direct fallback dial. Calls after that fall through to the real system dialer.
type r23UDPThenPartialDialer struct {
	partial *r23CountingConn
	calls   atomic.Int32
}

func (d *r23UDPThenPartialDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if d.calls.Add(1) == 2 {
		return d.partial, errors.New("fallback TCP dial failed after producing a partial connection")
	}
	return N.SystemDialer.DialContext(ctx, network, destination)
}

func (d *r23UDPThenPartialDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return N.SystemDialer.ListenPacket(ctx, destination)
}

func r23TLSTestServer(t *testing.T) net.Listener {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "r23-dns-tls"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	tlsListener := tls.NewListener(listener, &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	})
	t.Cleanup(func() { _ = tlsListener.Close() })
	go func() {
		for {
			conn, acceptErr := tlsListener.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				request, readErr := ReadMessage(conn)
				if readErr != nil {
					return
				}
				response := r23AnswerResponse(request, "192.0.2.7")
				_ = WriteMessage(conn, request.Id, response)
			}()
		}
	}()
	return listener
}

func r23Message(name string) *mDNS.Msg {
	message := new(mDNS.Msg)
	message.SetQuestion(name, mDNS.TypeA)
	return message
}

// Round 23 P0: the actual DNS transport entry closures turned a dialer's (non-nil conn, err)
// into (nil, err) before the ConnPool could own anything. The partial socket was then leaked
// without ever being closed. Inject that partial success at each real wrapper (TCP, UDP, TLS),
// assert exactly one Close, then let the next Exchange use a real server connection.
func TestR23PartialDialIsClosedAtActualTransportEntries(t *testing.T) {
	transportDialer := func() *r23PlanDialer { return &r23PlanDialer{partial: &r23CountingConn{}} }

	t.Run("tcp", func(t *testing.T) {
		dialerInstance := transportDialer()
		listener := r23ServeTCPDNS(t)
		transport := NewTCPRaw(
			boxDNS.NewTransportAdapter(C.DNSTypeTCP, "r23-partial-tcp", nil),
			dialerInstance,
			M.SocksaddrFromNet(listener.Addr()),
		)
		t.Cleanup(func() { _ = transport.multiplexer.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := transport.Exchange(ctx, r23Message("partial-tcp.example."))
		require.Error(t, err)
		require.EqualValues(t, 1, dialerInstance.partial.closed.Load(),
			"the TCP transport wrapper must close the partial conn before returning the dial error")
		response, err := transport.Exchange(ctx, r23Message("after-partial-tcp.example."))
		require.NoError(t, err)
		require.Equal(t, "192.0.2.7", response.Answer[0].(*mDNS.A).A.String())
	})

	t.Run("udp", func(t *testing.T) {
		dialerInstance := transportDialer()
		packetConn := r23ServeUDPDNS(t)
		transport := NewUDPRaw(
			log.NewNOPFactory().Logger(),
			boxDNS.NewTransportAdapter(C.DNSTypeUDP, "r23-partial-udp", nil),
			dialerInstance,
			M.SocksaddrFromNet(packetConn.LocalAddr()),
		)
		t.Cleanup(func() { _ = transport.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := transport.Exchange(ctx, r23Message("partial-udp.example."))
		require.Error(t, err)
		require.EqualValues(t, 1, dialerInstance.partial.closed.Load(),
			"the UDP transport wrapper must close the partial conn before returning the dial error")
		response, err := transport.Exchange(ctx, r23Message("after-partial-udp.example."))
		require.NoError(t, err)
		require.Equal(t, "192.0.2.7", response.Answer[0].(*mDNS.A).A.String())
	})

	t.Run("tls", func(t *testing.T) {
		dialerInstance := transportDialer()
		listener := r23TLSTestServer(t)
		tlsConfig, err := boxTLS.NewClient(
			context.Background(),
			log.NewNOPFactory().NewLogger("r23-partial-tls"),
			"127.0.0.1",
			option.OutboundTLSOptions{Enabled: true, Insecure: true},
		)
		require.NoError(t, err)
		transport := NewTLSRaw(
			log.NewNOPFactory().Logger(),
			boxDNS.NewTransportAdapter(C.DNSTypeTLS, "r23-partial-tls", nil),
			dialerInstance,
			M.SocksaddrFromNet(listener.Addr()),
			tlsConfig,
		)
		t.Cleanup(func() { _ = transport.multiplexer.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err = transport.Exchange(ctx, r23Message("partial-tls.example."))
		require.Error(t, err)
		require.EqualValues(t, 1, dialerInstance.partial.closed.Load(),
			"the TLS dialer chain must close the partial conn before returning the dial error")
		response, err := transport.Exchange(ctx, r23Message("after-partial-tls.example."))
		require.NoError(t, err)
		require.Equal(t, "192.0.2.7", response.Answer[0].(*mDNS.A).A.String())
	})
}

// Round 23 related chain: the DoH wrapper's h2/http1/dialTLS closures are the same dial-entry
// shape. They had the same (nil, err) drop after a partial-success dialer; invoke the closure
// directly so the ownership assertion does not depend on an HTTPS server fixture.
func TestR23PartialDialClosedInDoHWrapperDialers(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		dial func(*HTTPSTransportWrapper) error
	}{
		{"http2", func(w *HTTPSTransportWrapper) error {
			_, err := w.http2Transport.DialTLSContext(ctx, "tcp", "unused", nil)
			return err
		}},
		{"http1", func(w *HTTPSTransportWrapper) error {
			_, err := w.httpTransport.DialContext(ctx, "tcp", "unused")
			return err
		}},
		{"http1-tls", func(w *HTTPSTransportWrapper) error {
			_, err := w.httpTransport.DialTLSContext(ctx, "tcp", "unused")
			return err
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			plan := &r23PlanDialer{partial: &r23CountingConn{}}
			wrapper := newHTTPSTransportWrapper(plan, plan, M.ParseSocksaddr("127.0.0.1:53"), false, nil)
			require.Error(t, testCase.dial(wrapper))
			require.EqualValues(t, 1, plan.partial.closed.Load(),
				"the DoH wrapper dial closure must close a partial-success connection")
		})
	}
}

// Round 23 review follow-up A: UDPTransport.exchangeTCP has its own direct
// t.dialer.DialContext(TCP) call, separate from the NewUDPRaw UDP dial closure fixed above.
// A real UDP TC response followed by a partial-success fallback TCP dial must close that
// fallback connection on the public Exchange and ExchangeAsync entries too.
func TestR23UDPTruncationFallbackClosesPartialTCPDial(t *testing.T) {
	for _, async := range []bool{false, true} {
		name := "exchange"
		if async {
			name = "exchange-async"
		}
		t.Run(name, func(t *testing.T) {
			packetConn := r23ServeTruncatedUDPDNS(t)
			dialerInstance := &r23UDPThenPartialDialer{partial: &r23CountingConn{}}
			transport := NewUDPRaw(
				log.NewNOPFactory().Logger(),
				boxDNS.NewTransportAdapter(C.DNSTypeUDP, "r23-fallback-partial-"+name, nil),
				dialerInstance,
				M.SocksaddrFromNet(packetConn.LocalAddr()),
			)
			t.Cleanup(func() { _ = transport.Close() })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			message := r23Message("fallback-partial." + name + ".example.")
			if !async {
				_, err := transport.Exchange(ctx, message)
				require.Error(t, err)
			} else {
				result := make(chan error, 1)
				transport.ExchangeAsync(ctx, message, func(_ *mDNS.Msg, err error) {
					result <- err
				})
				select {
				case err := <-result:
					require.Error(t, err)
				case <-time.After(5 * time.Second):
					t.Fatal("ExchangeAsync callback did not run")
				}
			}
			require.EqualValues(t, 2, dialerInstance.calls.Load(), "UDP first, then the TCP fallback dial")
			require.EqualValues(t, 1, dialerInstance.partial.closed.Load(),
				"the direct TCP fallback dial must close a partial-success connection")
		})
	}
}
