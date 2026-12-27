package http

import (
	std_bufio "bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"golang.org/x/net/http/httpguts"
)

// TunnelTransport identifies the protocol a CONNECT-IP tunnel was actually established over.
//
// # Why this is reported rather than inferred
//
// A caller can already ask whether this client is CAPABLE of HTTP/3 and whether it currently
// HOLDS a live HTTP/3 connection, and neither answers the question that matters to MASQUE DNS:
// was THIS tunnel session established over HTTP/3?
//
// They differ because the tunnel path falls back. An HTTP/3 attempt can fail and the session be
// established over HTTP/2, while a perfectly live HTTP/3 connection object remains in place from
// an earlier success. Inferring "the tunnel is HTTP/3" from that object would be wrong, and the
// consequence is specific: a DNS query would be sent as a request stream on an HTTP/3 connection
// that the tunnel traffic does NOT share, which is exactly what draft-ietf-masque-connect-ip-dns-06
// §3.5's coalescing requirement exists to prevent.
//
// So the fact is recorded where it is decided -- at the branch that successfully opened the
// tunnel -- and reported to the caller.
type TunnelTransport uint8

const (
	// TunnelTransportUnknown means no tunnel has been established.
	TunnelTransportUnknown TunnelTransport = iota
	TunnelTransportHTTP1
	TunnelTransportHTTP2
	TunnelTransportHTTP3
)

// String renders a transport for diagnostics.
func (t TunnelTransport) String() string {
	switch t {
	case TunnelTransportHTTP1:
		return "h1"
	case TunnelTransportHTTP2:
		return "h2"
	case TunnelTransportHTTP3:
		return "h3"
	default:
		return "unknown"
	}
}

type tunnelRequest struct {
	protocol            string
	url                 *url.URL
	destination         M.Socksaddr
	http2PlainConnect   bool
	originAuthorization bool
}

// successfulConnectStatus is the successful response range for an ordinary
// HTTP CONNECT tunnel. RFC 9110 section 9.3.6: every 2xx switches to tunnel
// mode, with no status-specific exception.
func successfulConnectStatus(status int) bool {
	return status >= 200 && status <= 299
}

// successfulCapsuleTunnelStatus is the response range for a MASQUE/Capsule
// Protocol tunnel. RFC 9484 section 4.5 and RFC 9298 section 3.5 accept 2xx,
// while RFC 9297 section 3.2 says 204/205/206 MUST NOT be sent on responses
// that use the Capsule Protocol and a receiver observing that violation MUST
// treat the HTTP message as malformed. The reference clients accept the whole
// 2xx range, so this stricter rejection is a deliberate RFC conformance boundary
// rather than a universal client convention.
func successfulCapsuleTunnelStatus(status int) bool {
	return successfulConnectStatus(status) &&
		status != http.StatusNoContent &&
		status != http.StatusResetContent &&
		status != http.StatusPartialContent
}

// successfulHTTP2ResponseStatus distinguishes ordinary CONNECT from an
// extended-CONNECT MASQUE request on the shared roundTripHTTP2 path.
func successfulHTTP2ResponseStatus(request *http.Request, status int) bool {
	if request.Header.Get(":protocol") != "" {
		return successfulCapsuleTunnelStatus(status)
	}
	return successfulConnectStatus(status)
}

// ClientTunnelRequest is the prepared form of one tunnel request. It is an alias of the
// package-internal tunnelRequest so existing callers and test fixtures keep working.
type ClientTunnelRequest = tunnelRequest

// NewClientTunnelRequest validates the protocol token, path and HTTP/2 CONNECT mode, and
// prepares a request that can be reused for multiple tunnel setups.
func NewClientTunnelRequest(protocol string, path string, http2ConnectMode string) (*ClientTunnelRequest, error) {
	if !httpguts.ValidHeaderFieldName(protocol) {
		return nil, E.New("invalid tunnel protocol: ", protocol)
	}
	switch http2ConnectMode {
	case "", "extended", "plain":
	default:
		return nil, E.New("unknown HTTP/2 CONNECT mode: ", http2ConnectMode)
	}
	requestURL, err := url.ParseRequestURI(path)
	if err != nil {
		return nil, E.Cause(err, "parse tunnel path")
	}
	return &ClientTunnelRequest{
		protocol:            protocol,
		url:                 &url.URL{Path: requestURL.Path, RawPath: requestURL.RawPath, RawQuery: requestURL.RawQuery},
		http2PlainConnect:   http2ConnectMode == "plain",
		originAuthorization: true,
	}, nil
}

func (c *Client) OpenTunnel(ctx context.Context, protocol string, path string) (io.ReadWriteCloser, error) {
	stream, _, err := c.OpenTunnelWithInfo(ctx, protocol, path)
	return stream, err
}

// OpenTunnelWithInfo opens a CONNECT-IP tunnel and reports the protocol it was established over.
//
// OpenTunnel remains as a wrapper, so existing callers are unaffected.
func (c *Client) OpenTunnelWithInfo(ctx context.Context, protocol string, path string) (io.ReadWriteCloser, TunnelTransport, error) {
	request, err := NewClientTunnelRequest(protocol, path, "")
	if err != nil {
		return nil, TunnelTransportUnknown, err
	}
	return c.OpenTunnelWithInfoRequest(ctx, request)
}

// OpenTunnelWithInfoRequest opens a tunnel from a prepared request and reports the
// protocol it was established over. The destination is filled from the client when the
// request was built without one, so a request can be prepared before the client exists.
func (c *Client) OpenTunnelWithInfoRequest(ctx context.Context, request *ClientTunnelRequest) (io.ReadWriteCloser, TunnelTransport, error) {
	if request == nil {
		return nil, TunnelTransportUnknown, E.New("nil tunnel request")
	}
	tunnelReq := *request
	if !tunnelReq.destination.IsValid() {
		tunnelReq.destination = c.server
	}
	conn, stream, transport, err := c.openTunnel(ctx, tunnelReq)
	if err != nil {
		return nil, TunnelTransportUnknown, err
	}
	if stream != nil {
		return stream, transport, nil
	}
	return conn, transport, nil
}

// http3TunnelEstablishTimeout is the window ONE HTTP/3 CONNECT-IP setup gets inside an openTunnel
// call.
//
// # Why the tunnel needed its own bound, and why it is not a copy of the dial window
//
// The version fallback below is only reachable while the caller still has budget. Without a bound,
// an H3 attempt against a silently blackholed UDP path sleeps until the CALLER's deadline - the
// MASQUE client passes C.TCPTimeout, 15 s - and returns the caller's own deadline error. That error
// is not ErrHTTP3Unavailable, so the branch returns it and HTTP/2 is never attempted: the observed
// behaviour is "this node does not work" rather than "the node fell back to HTTP/2", and it repeats
// on every reconnect because nothing was remembered either.
//
// It is deliberately a SEPARATE tunable from http3EstablishTimeout rather than the same constant
// reused. The two paths have different lifecycles (a stream dial ends with the connection; a tunnel
// setup ends with the 200 that starts a long-lived session) and a future change to one must not
// silently move the other. The value is the same 3 s because the measurement supports it, not
// because the constant was copied: the window covers a UDP dial plus a QUIC handshake plus one
// CONNECT round trip, which is four round trips of ~750 ms each - well beyond any usable mobile or
// satellite RTT - while still leaving 12 s of the MASQUE client's 15 s budget for the HTTP/2
// attempt. Measured on the loopback HTTP/3 stand: a real CONNECT-IP setup takes ~3.4 ms
// (TestH3TunnelSetupOverRealLoopbackIsFarInsideTheWindow); the before/after evidence, including the
// 10 s quic-go handshake bound this window must stay under, is
// verify-evidence/mieru/2026-10-19-early-facts/MIERU-MASQUE-CHANGE-LEDGER.md.
var http3TunnelEstablishTimeout = 3 * time.Second

// errHTTP3TunnelWindowExpired is the cancellation cause of a tunnel attempt's OWN HTTP/3 window.
// It lets the HTTP/3 client tell "this window ended" from a caller cancellation (or a network
// change): only the former means the connection the wait was spent on must not be used again.
var errHTTP3TunnelWindowExpired = E.New("the HTTP/3 tunnel attempt window expired")

// http3TunnelAmbiguousWindow is how long the next CONNECT-IP setup avoids HTTP/3 after one whose
// request header may already have been written produced no response. It is deliberately short: it
// exists so a server that is merely slower than the window produces one failed attempt and then a
// working HTTP/2 tunnel, not so a transient delay is remembered as a property of the server.
var http3TunnelAmbiguousWindow = 30 * time.Second

// http3TunnelAmbiguous reports whether HTTP/3 CONNECT-IP should be skipped for this setup.
func (c *Client) http3TunnelAmbiguous(now time.Time) bool {
	until := c.http3TunnelAmbiguousUntil.Load()
	return until != 0 && now.UnixNano() < until
}

// noteHTTP3TunnelAmbiguous records a possibly-sent CONNECT-IP outcome.
//
// The epoch check, the ordering check and the store are one critical section, so a pending result
// that started on the network being left cannot reopen the window on the network just entered. A
// result older than the last recorded one is ignored: a newer success already disproved it.
func (c *Client) noteHTTP3TunnelAmbiguous(networkEpoch uint64, attempt uint64) {
	c.capabilityAccess.Lock()
	defer c.capabilityAccess.Unlock()
	if c.networkEpoch.Load() != networkEpoch {
		return
	}
	if attempt <= c.http3TunnelAmbiguityAttempt {
		return
	}
	c.http3TunnelAmbiguityAttempt = attempt
	c.http3TunnelAmbiguousUntil.Store(time.Now().Add(http3TunnelAmbiguousWindow).UnixNano())
}

// clearHTTP3TunnelAmbiguous records a successful CONNECT-IP setup, which disproves an older
// ambiguity. It is the same ordering rule as the H3 verdict: the newest attempt that STARTED wins.
func (c *Client) clearHTTP3TunnelAmbiguous(networkEpoch uint64, attempt uint64) {
	c.capabilityAccess.Lock()
	defer c.capabilityAccess.Unlock()
	if c.networkEpoch.Load() != networkEpoch {
		return
	}
	if attempt <= c.http3TunnelAmbiguityAttempt {
		return
	}
	c.http3TunnelAmbiguityAttempt = attempt
	c.http3TunnelAmbiguousUntil.Store(0)
}

// openTunnel returns the transport each successful branch used, so the caller never has to
// infer it from which connection objects happen to exist.
func (c *Client) openTunnel(ctx context.Context, request tunnelRequest) (net.Conn, DatagramStream, TunnelTransport, error) {
	if c.closed.Load() {
		return nil, nil, TunnelTransportUnknown, net.ErrClosed
	}
	// The epoch this setup belongs to. Capability memories learned below are only stored while it
	// is still the current network; see observeHTTP2ExtendedConnectUnsupported.
	networkEpoch := c.networkEpoch.Load()
	var http3AttemptErr error
	if c.http3Available() && !c.http3TunnelAmbiguous(time.Now()) {
		// Stamped before the attempt for the same reason as in DialContext: the verdict must be
		// decided by the newest attempt STARTED, not by whichever one reports last.
		http3Attempt := c.beginHTTP3Attempt()
		// The attempt gets its OWN window, not the caller's whole tunnel budget. This is the same
		// shape as DialContext's probe window, applied to the branch that actually carries MASQUE
		// traffic; context.WithTimeout resolves to the EARLIER of the two, so a caller with less
		// time is never delayed by it.
		probeCtx, cancelProbe := context.WithTimeoutCause(ctx, http3TunnelEstablishTimeout, errHTTP3TunnelWindowExpired)
		stream, err := c.http3.OpenTunnel(probeCtx, request)
		http3AttemptErr = err
		probeExpired := probeCtx.Err() != nil
		cancelProbe()
		if err == nil {
			c.clearHTTP3Broken(http3Attempt)
			// A success disproves an older ambiguity. It is recorded with the same attempt id the
			// failure path uses, so a pending result that started EARLIER cannot re-open the window
			// after this success.
			c.clearHTTP3TunnelAmbiguous(networkEpoch, http3Attempt)
			return nil, stream, TunnelTransportHTTP3, nil
		}
		// The CALLER gave up, or the core is closing. Same rule as the stream path: this is a
		// local lifecycle event, not evidence about H3, and nobody is waiting for an HTTP/2
		// tunnel.
		if ctx.Err() != nil {
			return nil, nil, TunnelTransportUnknown, ctx.Err()
		}
		// Same rule as the stream path: the creation never started because this process's
		// admission policy was still making it wait when the attempt window expired. The peer
		// was never contacted, so it is local backpressure and not an H3 verdict - no memory, no
		// fallback. A real QUIC handshake timeout carries no such marker and is classified
		// below.
		if errors.Is(err, errHTTP3AdmissionDeferred) {
			return nil, nil, TunnelTransportUnknown, err
		}
		// Strict mode covers EVERY way H3 can fail, including running out of the window above.
		// Nothing is armed here either: arming the memory is itself a fallback, because it makes
		// the next tunnel setup skip H3.
		if c.disableVersionFallback {
			if probeExpired {
				return nil, nil, TunnelTransportUnknown, E.Cause(err, "HTTP/3 tunnel attempt exceeded ", http3TunnelEstablishTimeout)
			}
			return nil, nil, TunnelTransportUnknown, err
		}
		// An attempt that merely ran out of its window is still an attempt that did not work.
		// Returning its deadline error would hand a QUIC timeout to MASQUE and never try HTTP/2.
		// An application error from a WORKING H3 connection (a status error, for example) is NOT
		// ErrHTTP3Unavailable and must not be turned into a transport verdict: the version did
		// come up, the server refused this CONNECT.
		//
		// A response that is merely SLOWER than the window is the third case: the connection came
		// up, so the transport is not known to be broken. Falling back for this attempt is right;
		// remembering the version as unavailable is not, because the next setup would skip a path
		// that works.
		switch {
		case errors.Is(err, errHTTP3ExtendedConnectUnsupported):
			// HTTP/3 answered, and the answer was "not for CONNECT": the server did not enable
			// extended CONNECT. That is a capability, so it is remembered as one and NOT charged
			// to the failure ladder; falling back for this setup is still correct, because
			// HTTP/2 extended CONNECT is a different capability.
			c.observeHTTP3ExtendedConnectUnsupported(networkEpoch, http3Attempt)
		case peerResponded(err):
			// The server answered the CONNECT - a status, not a transport failure. A window
			// that expired in the same instant does not change that answer, and a second tunnel
			// over HTTP/2 would be a duplicate setup of one the peer already decided.
			return nil, nil, TunnelTransportUnknown, err
		case errors.Is(err, errHTTP3DialSuperseded):
			// The dial belonged to the network being left. This setup continues on the new
			// network's TCP path below; nothing is remembered about the peer.
		case errors.Is(err, errHTTP3RequestRejected):
			// The peer explicitly did not process the request (RFC 9114 H3_REQUEST_REJECTED), so a retry
			// on another version cannot duplicate an effect. It is not a transport verdict.
			c.noteHTTP3AmbiguousOutcome(http3Attempt)
		case errors.Is(err, errHTTP3GracefulShutdown):
			// The endpoint is draining HTTP/3 connections: the one permitted replacement
			// connection was refused for new streams too. Nothing was written, so falling
			// back is safe for this setup, and a planned shutdown is not evidence that
			// HTTP/3 is broken - charging the ladder would pin the retry window to HTTP/2
			// after every server restart.
			c.noteHTTP3AmbiguousOutcome(http3Attempt)
		case errors.Is(err, errHTTP3PreSend):
			// Nothing was written: the peer cannot have processed a CONNECT. The fallback is safe
			// for this setup, and our own window expiring says nothing about the transport.
			c.noteHTTP3AmbiguousOutcome(http3Attempt)
		case errors.Is(err, errHTTP3ResponsePending):
			// The request header was written and no response arrived. The peer may have accepted
			// the tunnel already, so opening a second one over HTTP/2 would be an unsafe duplicate
			// - the review measured the old code doing exactly that, with the H3 address still
			// allocated when the H2 tunnel came up. Report the stage instead, and make the NEXT
			// setup take the HTTP/2 path so a slow server still becomes usable on the retry. The
			// store is epoch- and attempt-guarded: a result from the network being left (or one
			// older than a success) cannot reopen the window.
			c.noteHTTP3TunnelAmbiguous(networkEpoch, http3Attempt)
			return nil, nil, TunnelTransportUnknown, E.Cause(err,
				"the HTTP/3 CONNECT header was sent and no response arrived; refusing to open a second tunnel over HTTP/2")
		case errors.Is(err, ErrHTTP3Unavailable):
			c.markHTTP3Broken(http3Attempt)
		case !probeExpired:
			return nil, nil, TunnelTransportUnknown, err
		case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
			c.markHTTP3Broken(http3Attempt)
		default:
			// The window expired and nothing here proves the request header was never written.
			// Stop rather than risk a second tunnel; the caller's retry re-enters with a fresh
			// budget and a known connection state.
			return nil, nil, TunnelTransportUnknown, E.Cause(err,
				"HTTP/3 CONNECT ended without a verdict; refusing to retry on another version")
		}
	}
	if c.tcpFallbackDiagnostic != "" {
		// The configuration leaves no protocol for the TCP side, so no tunnel can be established
		// on this network. Name the configuration instead of the TLS alert it would produce.
		return nil, nil, TunnelTransportUnknown, fallbackUnavailableError(http3AttemptErr, c.tcpFallbackDiagnostic)
	}
	http2Available := c.tlsDialer != nil && !c.http2Unsupported.Load()
	if http2Available && !request.http2PlainConnect {
		if !extendedConnectAvailable && c.disableVersionFallback {
			return nil, nil, TunnelTransportUnknown, errExtendedConnectUnavailable
		}
		http2Available = extendedConnectAvailable && !c.http2ExtendedConnectUnsupported.Load()
	}
	if http2Available {
		clientConn, conn, err := c.acquireHTTP2(ctx)
		if err != nil {
			return nil, nil, TunnelTransportUnknown, err
		}
		if clientConn != nil {
			if testHookHTTP2BeforeDispatch != nil {
				testHookHTTP2BeforeDispatch(clientConn)
			}
			streamConn, connectErr := c.openTunnelHTTP2(ctx, clientConn, request)
			if connectErr == nil {
				return streamConn, nil, TunnelTransportHTTP2, nil
			}
			// Same window as the CONNECT dial: the peer can retire the connection between the
			// reservation and the request, and only a provable non-acceptance may be re-sent once.
			//
			// The retry is NOT gated on the version fallback: `disable_version_fallback` says "do not
			// fall back to another protocol", not "do not retry the protocol the caller asked for". A
			// strict caller hitting this window must still be served by another HTTP/2 connection;
			// what strict mode forbids is the HTTP/1 fallback, so a re-dial that comes back non-H2 is
			// closed and reported as the original failure.
			if isHTTP2DispatchRejection(connectErr) {
				c.retireHTTP2Conn(clientConn)
				retryConn, retryRaw, retryErr := c.acquireHTTP2(ctx)
				if retryErr == nil && retryConn != nil {
					streamConn, connectErr = c.openTunnelHTTP2(ctx, retryConn, request)
					if connectErr == nil {
						return streamConn, nil, TunnelTransportHTTP2, nil
					}
				} else if retryErr == nil && retryRaw != nil {
					if c.disableVersionFallback {
						retryRaw.Close()
						return nil, nil, TunnelTransportUnknown, errHTTP2DispatchNotAccepted
					}
					tunnelConn, _, http1Err := c.openTunnelHTTP1AndClose(ctx, retryRaw, request)
					return tunnelConn, nil, TunnelTransportHTTP1, http1Err
				}
			}
			if !errors.Is(connectErr, errExtendedConnectUnsupported) || c.disableVersionFallback {
				return nil, nil, TunnelTransportUnknown, connectErr
			}
			c.observeHTTP2ExtendedConnectUnsupported(networkEpoch)
		} else if c.disableVersionFallback {
			conn.Close()
			return nil, nil, TunnelTransportUnknown, ErrHTTP2Unsupported
		} else {
			tunnelConn, _, http1Err := c.openTunnelHTTP1AndClose(ctx, conn, request)
			return tunnelConn, nil, TunnelTransportHTTP1, http1Err
		}
	}
	conn, err := c.http1Dialer.DialContext(ctx, N.NetworkTCP, c.server)
	if err != nil {
		return nil, nil, TunnelTransportUnknown, err
	}
	tunnelConn, _, http1Err := c.openTunnelHTTP1AndClose(ctx, conn, request)
	return tunnelConn, nil, TunnelTransportHTTP1, http1Err
}

func (c *Client) openTunnelHTTP1AndClose(ctx context.Context, conn net.Conn, request tunnelRequest) (net.Conn, DatagramStream, error) {
	tunnelConn, err := c.openTunnelHTTP1(ctx, conn, request)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, err
	}
	return tunnelConn, nil, nil
}

func (c *Client) openTunnelHTTP1(ctx context.Context, conn net.Conn, request tunnelRequest) (net.Conn, error) {
	stop := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stop()
	httpRequest := &http.Request{
		Method: http.MethodGet,
		URL:    request.url,
		Host:   c.authority(),
		Header: buildRequestHeader(c.headers, c.authorization, request.originAuthorization),
	}
	httpRequest.Header.Set("Connection", "Upgrade")
	httpRequest.Header.Set("Upgrade", request.protocol)
	httpRequest.Header.Set("Capsule-Protocol", "?1")
	err := httpRequest.Write(conn)
	if err != nil {
		return nil, E.Cause(err, "write request")
	}
	reader := std_bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, httpRequest)
	if err != nil {
		return nil, E.Cause(err, "read response")
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		return nil, statusError(response)
	}
	if !strings.EqualFold(response.Header.Get("Upgrade"), request.protocol) {
		return nil, E.New("unexpected upgrade protocol: ", response.Header.Get("Upgrade"))
	}
	// A 101 is the peer's agreement to speak this upgrade token, not an agreement to
	// speak capsules. HTTP/1 has no HTTP Datagram fallback, so the capsule framing is
	// the whole data path; a peer that did not declare it fails closed (QP2-08).
	if err = requireCapsuleProtocol(response.Header, false); err != nil {
		return nil, err
	}
	if !stop() {
		return nil, ctx.Err()
	}
	if reader.Buffered() > 0 {
		buffer := buf.NewSize(reader.Buffered())
		_, err = buffer.ReadFullFrom(reader, buffer.FreeLen())
		if err != nil {
			buffer.Release()
			return nil, err
		}
		return bufio.NewCachedConn(conn, buffer), nil
	}
	return conn, nil
}

func (c *Client) openTunnelHTTP2(ctx context.Context, clientConn *http2ClientConn, request tunnelRequest) (net.Conn, error) {
	httpRequest := &http.Request{
		Method: http.MethodConnect,
		Host:   c.authority(),
		Header: buildRequestHeader(c.headers, c.authorization, request.originAuthorization),
	}
	if request.http2PlainConnect {
		httpRequest.Host = parseAuthority(httpRequest.Host, 443).String()
		httpRequest.URL = &url.URL{Host: httpRequest.Host}
	} else {
		requestURL := *request.url
		requestURL.Scheme = "https"
		requestURL.Host = httpRequest.Host
		httpRequest.URL = &requestURL
		httpRequest.Header.Set(":protocol", request.protocol)
		httpRequest.Header.Set("Capsule-Protocol", "?1")
	}
	streamConn, err := c.roundTripHTTP2(ctx, clientConn, httpRequest, request.destination)
	if err != nil {
		return nil, err
	}
	return streamConn, nil
}

func (c *Client) authority() string {
	if c.host != "" {
		return c.host
	}
	if c.authorityOverride != "" {
		return c.authorityOverride
	}
	return c.server.String()
}
