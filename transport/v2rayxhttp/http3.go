//go:build with_xhttp && with_quic

package v2rayxhttp

import (
	"context"
	stdTLS "crypto/tls"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/tls"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 104 — XHTTP over HTTP/3, the transport Xray uses when tls.alpn is
// exactly ["h3"] (the server then listens on QUIC only).

const (
	// http3MaxIdleTimeout is Xray's net.ConnIdleTimeout. With ChromeParrot quic-go
	// pins its own value; it is set for parity with Xray's config.
	http3MaxIdleTimeout = 300 * time.Second
	// http3DefaultKeepAlivePeriod is Xray's QuicgoH3KeepAlivePeriod, used when
	// xmux.h_keep_alive_period is 0.
	http3DefaultKeepAlivePeriod = 10 * time.Second
)

// detourPathCapacity resolves what a named lower tunnel can carry. It is a
// variable so the conversion can be driven directly by a test without standing
// up an endpoint manager; production always uses the shared helper, so the
// IPv4/IPv6 arithmetic is the same one hysteria2, TUIC and MASQUE use.
var detourPathCapacity = func(ctx context.Context, tag string) dialer.PathCapacity {
	return dialer.DetourPathCapacity(ctx, tag)
}

// applyReceiveWindowPolicy writes the Box's receive-window policy into a
// hand-built quic.Config, mirroring hysteria2's applyReceiveWindowPolicy
// (protocol/hysteria2/quicwindow.go): the ceilings always, the advertised grants
// only when this connection's handshake parameters are its own.
//
// XHTTP pins the Chrome QUIC profile by default, and quic-go's populateConfig
// replaces both advertised windows with the prototype's AFTER every other
// setting. Writing a grant there would be a configuration that looks applied and
// is not, which is exactly the failure the quicpolicy package documents. The
// ceilings are local and cannot be replaced, so they always apply.
func applyReceiveWindowPolicy(config *quic.Config, windows quicpolicy.ReceiveWindows, handshakeOwnedByProtocol bool) bool {
	if config == nil {
		return false
	}
	if !handshakeOwnedByProtocol {
		windows = quicpolicy.ReceiveWindows{MaxStream: windows.MaxStream, MaxConnection: windows.MaxConnection}
	}
	return windows.ApplyToQUICConfig(config, false, false)
}

// initialPacketSizeCeiling walks the dialer chain for a detour that publishes a
// FIXED inner MTU, and converts it to the QUIC payload that path can carry.
//
// A `detour` on an XHTTP outbound is resolved by common/dialer into a
// DetourDialer, optionally wrapped by a ResolveDialer; both expose the wrapped
// dialer through Upstream(), and DetourDialer's DetourName is read-only (it
// resolves nothing). The capacity helper is the same one hysteria2, TUIC and
// MASQUE use, so the IPv4/IPv6 arithmetic and the lower tunnel's own
// encapsulation overhead cannot disagree with theirs.
//
// A chain with no named detour, or whose detour is a group/dynamic outbound,
// yields ok=false and the caller must keep its previous behaviour: "we could not
// prove a capacity" is not "the capacity is zero" (common/dialer's rule).
func initialPacketSizeCeiling(ctx context.Context, d N.Dialer) (uint16, bool, error) {
	const maxChainDepth = 8
	for depth := 0; d != nil && depth < maxChainDepth; depth++ {
		if named, isNamed := d.(interface{ DetourName() string }); isNamed {
			tag := named.DetourName()
			if tag == "" {
				// The default outbound is a detour declaration too, but not a
				// fixed-capacity tunnel: nothing to prove.
				return 0, false, nil
			}
			capacity := detourPathCapacity(ctx, tag)
			ceiling, hasCeiling := capacity.QuicPayloadCeiling()
			if !hasCeiling {
				return 0, false, nil
			}
			if ceiling < dialer.MinimumQUICInitialPacketSize {
				return 0, false, E.New("v2ray-xhttp: the lower tunnel ", tag, " (inner MTU ", capacity.InnerMTU,
					") leaves ", ceiling, " bytes of QUIC payload, which cannot carry a QUIC Initial packet (minimum ",
					dialer.MinimumQUICInitialPacketSize, "); remove the detour or do not use HTTP/3 for this outbound")
			}
			if ceiling > math.MaxUint16 {
				// quic.Config cannot express a larger ceiling; clamping keeps the
				// uint16 conversion from wrapping to zero, which would remove the cap.
				ceiling = math.MaxUint16
			}
			return uint16(ceiling), true, nil
		}
		upstream, hasUpstream := d.(interface{ Upstream() any })
		if !hasUpstream {
			return 0, false, nil
		}
		next, isDialer := upstream.Upstream().(N.Dialer)
		if !isDialer {
			return 0, false, nil
		}
		d = next
	}
	return 0, false, nil
}

// http3XmuxConn is one pooled HTTP/3 connection. http3.Transport keeps one QUIC
// connection per host and every request targets serverAddr, so the resource is
// one QUIC connection, as an http2.Transport is one TCP connection.
type http3XmuxConn struct {
	transport *http3.Transport
	// conn is the last QUIC connection the transport dialed; once it is gone the
	// resource is evicted instead of letting http3.Transport redial silently.
	conn   atomic.Pointer[quic.Conn]
	closed atomic.Bool
}

func (c *http3XmuxConn) Close() {
	if c.closed.Swap(true) {
		return
	}
	c.transport.Close()
}

func (c *http3XmuxConn) IsClosed() bool {
	if c.closed.Load() {
		return true
	}
	conn := c.conn.Load()
	if conn == nil {
		return false
	}
	select {
	case <-conn.Context().Done():
		return true
	default:
		return false
	}
}

func (c *http3XmuxConn) roundTripper() http.RoundTripper {
	return c.transport
}

// http3KeepAlivePeriod maps xmux.h_keep_alive_period to quic.Config: 0 is
// Xray's 10 s default, a negative value turns keep-alive off.
func http3KeepAlivePeriod(period time.Duration) time.Duration {
	switch {
	case period == 0:
		return http3DefaultKeepAlivePeriod
	case period < 0:
		return 0
	default:
		return period
	}
}

// http3PathMTUDiscovery reports whether quic-go path MTU discovery stays on:
// Xray turns it off everywhere except linux, windows and darwin (Android
// included).
func http3PathMTUDiscovery() bool {
	switch runtime.GOOS {
	case "linux", "windows", "darwin":
		return true
	default:
		return false
	}
}

// newHTTP3Transport returns the factory of pooled HTTP/3 connections. warn
// receives the load-time warnings of SPEC 104 §6.
//
// ctx is the construction context: it carries the Box's QUIC receive-window
// policy (lx: P3 C01③) and is the context a detour's proven path capacity is
// resolved in.
func newHTTP3Transport(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, tlsConfig tls.Config, keepAlivePeriod time.Duration, warn func(string), admission creationAdmission) (func() xmuxConn, error) {
	stdConfig, fromUTLS, err := tls.STDConfigForQUIC(tlsConfig)
	var dialErr error
	if err != nil {
		if !errors.Is(err, tls.ErrECHOverQUIC) {
			return nil, E.Cause(err, "v2ray-xhttp: HTTP/3 TLS config")
		}
		// One bad subscription node must not fail the whole config: it loads, its
		// dials fail.
		warn("ECH is not supported over HTTP/3")
		dialErr = E.New("v2ray-xhttp: ECH is not supported over HTTP/3")
		stdConfig = &stdTLS.Config{}
	}
	if fromUTLS {
		warn("utls fingerprint is not applied over HTTP/3, the QUIC handshake uses the Chrome profile")
	}
	chromeParrot := true
	if stdConfig.VerifyConnection != nil {
		// quic-go refuses VerifyConnection with ChromeParrot; certificate
		// verification outranks the look of the handshake.
		chromeParrot = false
		warn("disable_sni turns off the Chrome QUIC profile for this server")
	}
	if len(stdConfig.Certificates) > 0 {
		// ChromeParrot refuses Certificates (a server-side field for quic-go); a
		// client certificate travels through GetClientCertificate instead.
		certificate := stdConfig.Certificates[0]
		stdConfig.Certificates = nil
		stdConfig.GetClientCertificate = func(*stdTLS.CertificateRequestInfo) (*stdTLS.Certificate, error) {
			return &certificate, nil
		}
	}
	stdConfig.NextProtos = []string{http3.NextProtoH3}
	// lx: P3 C01③ — the proven QUIC payload of a fixed-MTU detour, when this
	// dialer chain names one. A path too small for a conforming Initial packet is
	// a construction error, not a value to clamp.
	initialPacketSizeCeilingValue, hasInitialPacketSizeCeiling, ceilingErr := initialPacketSizeCeiling(ctx, dialer)
	if ceilingErr != nil {
		return nil, ceilingErr
	}
	quicConfig := &quic.Config{
		MaxIdleTimeout:          http3MaxIdleTimeout,
		KeepAlivePeriod:         http3KeepAlivePeriod(keepAlivePeriod),
		MaxIncomingStreams:      -1,
		DisablePathMTUDiscovery: !http3PathMTUDiscovery(),
		ChromeParrot:            chromeParrot,
	}
	if hasInitialPacketSizeCeiling {
		// A CONSTRAINT, not a preference: quic-go applies it AFTER the
		// ChromeParrot override, so it caps the Initial packets (and what path MTU
		// discovery may grow to) even while the fingerprint pins everything else.
		quicConfig.InitialPacketSizeCeiling = initialPacketSizeCeilingValue
	}
	// lx: P3 C01③ — the Box's QUIC receive-window policy, the same one every other
	// QUIC outbound converts at construction. XHTTP builds its own quic.Config, so
	// without this line it keeps the library's 8 MiB / 20 MiB windows while the
	// rest of an iOS Network Extension is bounded by the platform policy.
	if windows, hasPolicy := quicpolicy.FromContext(ctx); hasPolicy {
		grantsApplied := applyReceiveWindowPolicy(quicConfig, windows, !chromeParrot)
		grantsState := "owned by the Chrome QUIC profile"
		if grantsApplied {
			grantsState = "applied"
		}
		warn("QUIC receive windows: policy " + windows.String() + ", initial grants " + grantsState)
	}
	return func() xmuxConn {
		conn := &http3XmuxConn{}
		conn.transport = &http3.Transport{
			TLSClientConfig: stdConfig,
			QUICConfig:      quicConfig,
			// The address argument is the URL host, which is serverAddr anyway; the
			// TLS config is ours, not the transport's copy, which would put the URL
			// host into an SNI that disable_sni left empty.
			Dial: newHTTP3DialFunc(dialer, serverAddr, stdConfig, dialErr, admission, conn),
		}
		return conn
	}, nil
}

// newHTTP3DialFunc builds the Dial callback of one pooled HTTP/3 connection.
//
// It is a named function so the admission seam can be driven directly: the property that matters is
// "when the gate refuses, the UDP dial and the QUIC handshake are never entered", and reaching that
// through a full http3 round trip would test the test more than the seam.
func newHTTP3DialFunc(dialer N.Dialer, serverAddr M.Socksaddr, stdConfig *stdTLS.Config, dialErr error, admission creationAdmission, owner *http3XmuxConn) func(ctx context.Context, _ string, _ *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
	return func(ctx context.Context, _ string, _ *stdTLS.Config, quicConfig *quic.Config) (*quic.Conn, error) {
		if dialErr != nil {
			return nil, dialErr
		}
		var (
			packetConn net.Conn
			quicConn   *quic.Conn
		)
		create := func(dialCtx context.Context) error {
			conn, err := dialer.DialContext(dialCtx, N.NetworkUDP, serverAddr)
			if err != nil {
				return E.Cause(err, "v2ray-xhttp: HTTP/3 needs UDP to the server")
			}
			// quic.DialEarlyConn owns the TLS handshake here, so the shared TLS
			// client cannot see it. Record it through the same classifier; the
			// detail names this leg, so a later fallback keeps every attempt.
			handshakeStarted := time.Now()
			created, handshakeErr := quic.DialEarlyConn(dialCtx, conn, stdConfig.Clone(), quicConfig)
			tls.RecordTLSHandshakeStage(dialCtx, "v2ray xhttp HTTP/3", handshakeStarted, handshakeErr)
			if handshakeErr != nil {
				conn.Close()
				return handshakeErr
			}
			packetConn = conn
			quicConn = created
			return nil
		}
		var err error
		if admission != nil {
			err = admission(ctx, create)
		} else {
			err = create(ctx)
		}
		if err != nil {
			return nil, err
		}
		// quic-go does not own the conn it was given: close it when the QUIC connection ends.
		go func() {
			<-quicConn.Context().Done()
			packetConn.Close()
		}()
		owner.conn.Store(quicConn)
		return quicConn, nil
	}
}

// quicHiddenError replaces a quic-go / http3 error at the conn boundary. It keeps
// the text and drops Timeout()/Temporary(): the conn returns its saved read
// error on every Read, and a consumer that takes Timeout() for an expired
// deadline (or retries Temporary()) and reads again would spin without a
// syscall (the SPEC 082 class). Connection-level errors keep unwrapping to
// net.ErrClosed so the relay still sees a closed connection.
type quicHiddenError struct {
	text   string
	closed bool
}

func (e *quicHiddenError) Error() string {
	return e.text
}

func (e *quicHiddenError) Unwrap() error {
	if e.closed {
		return net.ErrClosed
	}
	return nil
}

func hideQUICError(err error) error {
	if err == nil || err == io.EOF {
		return err
	}
	var (
		idleTimeoutError        *quic.IdleTimeoutError
		handshakeTimeoutError   *quic.HandshakeTimeoutError
		statelessResetError     *quic.StatelessResetError
		transportError          *quic.TransportError
		applicationError        *quic.ApplicationError
		versionNegotiationError *quic.VersionNegotiationError
		streamError             *quic.StreamError
		h3Error                 *http3.Error
	)
	switch {
	case errors.As(err, &idleTimeoutError),
		errors.As(err, &handshakeTimeoutError),
		errors.As(err, &statelessResetError),
		errors.As(err, &transportError),
		errors.As(err, &applicationError),
		errors.As(err, &versionNegotiationError):
		return &quicHiddenError{text: err.Error(), closed: true}
	case errors.As(err, &streamError), errors.As(err, &h3Error):
		return &quicHiddenError{text: err.Error()}
	default:
		return err
	}
}
