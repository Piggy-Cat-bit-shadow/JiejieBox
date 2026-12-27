//go:build with_quic

package http

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/httpclient"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// Generic HTTP/3 request support on the SAME connection the CONNECT-IP tunnel uses.
//
// # Why this exists
//
// draft-ietf-masque-connect-ip-dns-06 §3.5 says that when the proxy is authoritative for a DoH
// origin, "the client SHOULD send its DNS queries to that nameserver directly as independent
// HTTPS requests. When possible, those requests SHOULD be coalesced over the same HTTPS
// connection."
//
// That is a normative SHOULD for connection reuse, and it only means anything if the DoH requests
// really travel on the CONNECT-IP connection. So this exists to issue requests on the connection
// acquire() already memoizes -- never to create a second QUIC connection, and never to carry DoH
// inside the CONNECT-IP capsule stream.
//
// # The two lifecycles, and why they are NOT shared
//
//	A. CONNECT (a tunnel)
//	    The 200 response MARKS THE BEGINNING. The stream then carries payload in both
//	    directions for as long as the tunnel lives, and the write side must stay open.
//
//	B. Ordinary HTTP (a request)
//	    The response MARKS THE END of the request. The write side is finished once the
//	    request has been sent, and the response body is the whole remaining lifecycle.
//
// An earlier version of this file factored the two into one shared primitive that always closed
// the write side before reading the response. That is correct for B and catastrophic for A: it
// half-closed every tunnel immediately after its 200, so the first payload byte failed with
// "write on closed stream". This was not a missing branch -- it was two different protocols
// forced through one shape.
//
// So they are separated by shape rather than by a flag:
//
//	CONNECT          -> RequestStream, owned by the tunnel, write side left OPEN
//	ordinary HTTP/3  -> ClientConn.RoundTrip, which is quic-go's own request lifecycle
//
// They share exactly two things: the ClientConn, and the connection acquisition. Nothing about
// stream completion, response bodies, request bodies or cancellation is shared, because none of
// those mean the same thing in the two cases.

// http3ExistingConnectionRoundTripper is the narrow capability for callers that must use an
// ALREADY ESTABLISHED HTTP/3 connection and must never cause one to be created.
//
// It is separate from any auto-acquiring variant so the requirement is expressed in the type
// system rather than left to a caller's discipline: the only method available cannot dial.
type http3ExistingConnectionRoundTripper interface {
	// RoundTripExistingHTTP3 issues a request only if an HTTP/3 connection is already
	// established and alive. It must not dial.
	RoundTripExistingHTTP3(ctx context.Context, request *http.Request) (*http.Response, error)
	// HTTP3ConnectionAuthority reports the authority of the live HTTP/3 connection, or false
	// when there is none.
	HTTP3ConnectionAuthority() (string, bool)
}

var _ http3ExistingConnectionRoundTripper = (*http3ClientImpl)(nil)

// http3CandidateDialer is the capability the MASQUE racer needs: establish ONE candidate with
// the transport's own TLS, QUIC and congestion-control configuration.
//
// Supplying this from transport/http is what lets the racer own candidate policy while the
// transport keeps ownership of connection construction. The alternative -- the racer calling
// DialEarly itself -- would mean protocol/masque duplicating the TLS config resolution, the
// QUIC options and the congestion-control choice, and would put congestion control on the
// WRONG side of the handshake, which is the defect this seam exists to fix.
type http3CandidateDialer interface {
	DialHTTP3Candidate(ctx context.Context, server M.Socksaddr, address netip.Addr) (net.Conn, *quic.Conn, error)
}

// HTTP3CandidateDialer exposes the single-candidate primitive to a caller that supplies its own
// candidate ordering. It returns nil when this client has no HTTP/3 support, so a caller falls
// back to its own dialing rather than failing.
func (c *Client) HTTP3CandidateDialer() any {
	if c.http3 == nil {
		return nil
	}
	dialer, isDialer := c.http3.(http3CandidateDialer)
	if !isDialer {
		return nil
	}
	return dialer
}

// HTTP3ConnectionState reports whether this client currently HOLDS a live, usable HTTP/3
// connection, and the authority that connection is authenticated for.
//
// # What this does NOT say
//
// It does not say the tunnel is running over HTTP/3. That is a separate fact which this package
// cannot observe: transport/http falls back from HTTP/3 to HTTP/2, so after a fallback the client
// still holds the connection it opened while trying, while the tunnel is carried over HTTP/2. Only
// the code that opened the tunnel knows which branch won, and transport/http reports it separately
// through the tunnel-transport hook.
//
// The distinction matters because a caller that read this as "the tunnel is HTTP/3" would issue a
// same-connection DoH request during an HTTP/2 session and get a query on a connection the tunnel
// traffic does not share -- a second connection, silently, which is what the coalescing requirement
// exists to avoid. Callers must therefore combine this resource fact with the session fact.
//
// The authority is returned alongside because same-origin reuse is only meaningful against the
// origin the connection was actually verified for.
func (c *Client) HTTP3ConnectionState() (string, bool) {
	if c.http3 == nil {
		return "", false
	}
	provider, isProvider := c.http3.(http3ExistingConnectionRoundTripper)
	if !isProvider {
		return "", false
	}
	authority, live := provider.HTTP3ConnectionAuthority()
	if !live {
		return "", false
	}
	// The connection's own authority is what matters, falling back to the configured one when
	// the implementation does not track it separately.
	if authority == "" {
		authority = c.http3Authority
	}
	if authority == "" {
		return "", false
	}
	return authority, true
}

// validateSameOrigin restricts generic HTTP/3 requests to the connection's own authority.
//
// # Why this is not merely cautious
//
// The connection is established to the MASQUE server and authenticated with that server's
// TLS certificate. Allowing it to carry requests for an arbitrary authority would turn it
// into a cross-origin tunnel riding on credentials that were only ever presented for the
// configured origin -- the client would be asking the server to forward traffic it never
// agreed to carry, and any response would arrive over a connection whose identity does not
// match the request's authority.
//
// So a request must name the same authority the client was configured with. The check is
// on the request's HOST, which is what the server would route on, and it is compared
// case-insensitively because host names are.
//
// A future cross-origin path would need HTTP/3 coalescing rules plus independent
// certificate verification for the second origin. Neither is implemented here, and nothing
// in this API should be relaxed to make DNS_ASSIGN easier: an assigned resolver from a
// different origin uses the tunnel-carried path instead.
func (c *Client) validateSameOrigin(request *http.Request) error {
	authority := request.URL.Host
	if authority == "" {
		authority = request.Host
	}
	if authority == "" {
		return E.New("generic HTTP/3 request must name an authority")
	}
	expected := c.http3Authority
	if expected == "" {
		return E.New("generic HTTP/3 request requires a configured authority")
	}
	if !equalAuthority(authority, expected) {
		return E.New("refusing cross-origin generic HTTP/3 request: request authority ",
			authority, " does not match the connection authority ", expected)
	}
	return nil
}

// equalAuthority compares two authorities, ignoring case and an implicit default port.
func equalAuthority(first string, second string) bool {
	if equalFoldASCII(first, second) {
		return true
	}
	// "example.com" and "example.com:443" are the same authority for HTTPS.
	return equalFoldASCII(normalizeAuthority(first), normalizeAuthority(second))
}

// normalizeAuthority rewrites an authority into host:port form, supplying the HTTPS default
// port when none is present and the port is not an explicit default.
//
// Splitting on the LAST colon would be wrong twice over: it would read the colons inside an
// IPv6 literal as a port separator, and it would append a port to an authority that already
// carries one. So the host is located the way RFC 3986 defines it -- everything up to the
// final colon, but only when that colon is outside any brackets -- and the port, when
// present, is returned as written.
func normalizeAuthority(authority string) string {
	host, port, found := splitAuthority(authority)
	if !found {
		return authority + ":443"
	}
	return host + ":" + port
}

// splitAuthority separates an authority into host and port.
//
// The port separator is only a separator when it is not inside an IPv6 literal's brackets:
// in "[::1]:443" the last colon is the separator, while in "[::1]" the final colon is part
// of the address and there is no port at all.
func splitAuthority(authority string) (host string, port string, found bool) {
	separator := -1
	for i := len(authority) - 1; i >= 0; i-- {
		switch authority[i] {
		case ']':
			// Past this point everything belongs to the address literal, so any colon
			// already skipped is not a separator.
			i = strings.LastIndexByte(authority[:i], '[')
			if i < 0 {
				return authority, "", false
			}
			continue
		case ':':
			separator = i
		}
		if separator >= 0 {
			break
		}
	}
	if separator < 0 {
		return authority, "", false
	}
	return authority[:separator], authority[separator+1:], true
}

// equalFoldASCII compares ASCII strings case-insensitively.
//
// It is written out rather than using strings.EqualFold so that the comparison cannot be
// affected by Unicode case folding, which is not how host names are compared.
func equalFoldASCII(first string, second string) bool {
	if len(first) != len(second) {
		return false
	}
	for i := range len(first) {
		a, b := first[i], second[i]
		if 'A' <= a && a <= 'Z' {
			a += 'a' - 'A'
		}
		if 'A' <= b && b <= 'Z' {
			b += 'a' - 'A'
		}
		if a != b {
			return false
		}
	}
	return true
}

// http3StreamErrorCodeRequestCanceled mirrors quic-go's own ErrCodeRequestCanceled, which is
// unexported.
//
// The value is fixed by RFC 9114 §8.1: H3_REQUEST_CANCELLED is 0x010c. It is only used to abort a
// stream this client owns, so a wrong code would be a protocol nicety rather than a correctness
// problem -- but there is no reason to guess when the registry pins it.
const h3StreamErrorCodeRequestCanceled = 0x010c

// RoundTripExistingHTTP3 issues an ordinary HTTP request on the connection this client ALREADY
// holds.
//
// # It never dials
//
// The whole point is connection reuse: draft-06 §3.5 asks for DoH to be coalesced over the
// connection the CONNECT-IP tunnel already uses, and a request that opened its own connection
// would defeat that while appearing to work. If no live connection exists this reports HTTP/3
// unavailable, and the caller falls back rather than causing a second connection to appear.
//
// # It uses quic-go's own request lifecycle
//
// ClientConn.RoundTrip creates a request stream on THIS ClientConn, sends the request, streams a
// request body if there is one, applies the request context, and returns a response whose body
// closes the stream. Reimplementing that here is what produced the shared-primitive defect this
// file now avoids: a hand-rolled version has to get bodies, cancellation, trailers, and 1xx
// responses right, and any of it being subtly wrong is invisible until it is not.
func (c *http3ClientImpl) RoundTripExistingHTTP3(ctx context.Context, request *http.Request) (*http.Response, error) {
	clientConn, live := c.existingConn()
	if !live {
		return nil, E.Cause1(ErrHTTP3Unavailable, E.New("no live HTTP/3 connection to reuse"))
	}
	c.reserveStream(clientConn)
	// The request is cloned so RoundTrip can attach its own bookkeeping without disturbing a
	// caller-owned value.
	requestCopy := request.Clone(ctx)
	response, err := clientConn.RoundTrip(requestCopy)
	if err != nil {
		c.releaseStream(clientConn)
		if errors.Is(err, http3.ErrNoMoreStreams) {
			// This API must never dial, so it cannot retry; it can still make sure
			// the GOAWAY connection leaves the new-request pool for the next
			// caller instead of being handed out again.
			c.retireConn(ctx, clientConn)
		}
		return nil, E.Cause(err, "HTTP/3 request on the existing connection")
	}
	if response.Body == nil {
		c.releaseStream(clientConn)
		return response, nil
	}
	response.Body = &http3ReservedBody{
		ReadCloser: response.Body,
		release:    sync.OnceFunc(func() { c.releaseStream(clientConn) }),
	}
	return response, nil
}

// http3ReservedBody ends the connection-stream reservation of an existing-connection request
// when its response body is finished (EOF or Close). The reservation was taken before RoundTrip
// so a concurrent window retirement cannot close the connection while this request is starting.
type http3ReservedBody struct {
	io.ReadCloser
	release func()
}

func (b *http3ReservedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.release()
	}
	return n, err
}

func (b *http3ReservedBody) Close() error {
	err := b.ReadCloser.Close()
	b.release()
	return err
}

// openConnectStream opens a CONNECT stream and returns it LIVE, which is what makes it a tunnel.
//
// # The single most important line in this file is the one that is NOT here
//
// There is no stream.Close() on the success path, and there must never be one. For an ordinary
// request the write side is finished once the request has been sent; for a CONNECT the 200 is
// where the tunnel STARTS, and closing the write side there leaves a stream that can be read but
// never written. The failure is immediate and total: the first payload byte is rejected with
// "write on closed stream", which is exactly the production symptom this function exists to fix.
//
// The write side is closed only on the paths where the stream will not become a tunnel:
//
//	the request failed            -> close, since there is nothing to carry
//	the response was not 200      -> close, since the tunnel was refused
//
// # Setup cancellation stops when setup succeeds
//
// The context passed here bounds SETUP: acquiring the connection, opening the stream, sending the
// headers, and reading the response. Once the stream is handed to the caller the setup context has
// no further authority over it -- the caller's DialContext typically cancels its own setup
// context on return, and if that cancellation were still wired to the stream it would tear down a
// perfectly healthy tunnel. So the hook is stopped before returning, and lifetime passes to the
// stream's owner.
// isExtendedConnectRequest reports whether this request uses the RFC 9220 :protocol pseudo-header.
//
// It mirrors quic-go's own predicate (http3/request_writer.go) so the client-side capability check
// and the transport's protocol check cannot disagree about which requests need
// SETTINGS_ENABLE_CONNECT_PROTOCOL. A plain CONNECT carries no :protocol and is legal on HTTP/3
// without the setting (RFC 9114 §4.4).
func isExtendedConnectRequest(request *http.Request) bool {
	return request.Method == http.MethodConnect && request.Proto != "" && request.Proto != "HTTP/1.1"
}

// connectStreamAttempt is the result of one CONNECT stream attempt.
type connectStreamAttempt struct {
	stream     *http3.RequestStream
	clientConn *http3.ClientConn
}

// retryGoAwayOnce runs one CONNECT stream attempt and retries it ONCE when the
// peer's GOAWAY refused a request stream before anything was written.
//
// # The idempotency boundary
//
// http3.ErrNoMoreStreams is raised by OpenRequestStream, which is the step
// immediately before the request header is written. Nothing has reached the
// peer, so a retry on a fresh connection cannot duplicate a side effect. That is
// the ONLY error this helper retries: an error that arrives after the header was
// written is not retried here, because the peer may already have processed the
// CONNECT.
//
// # Why the retry is bounded and does not touch the ladder
//
// A second consecutive GOAWAY means the endpoint is draining, not that one
// connection was retired: a third connection would only be refused again and
// would pay a full QUIC handshake for it. It is reported as
// errHTTP3GracefulShutdown, which callers treat as a safe pre-send fallback and
// NOT as a transport failure, so a planned shutdown cannot arm the degradation
// backoff.
func retryGoAwayOnce(ctx context.Context, attempt func() (connectStreamAttempt, error)) (connectStreamAttempt, error) {
	var none connectStreamAttempt
	first, err := attempt()
	if !errors.Is(err, http3.ErrNoMoreStreams) {
		return first, err
	}
	if ctx.Err() != nil {
		return none, E.Cause(errHTTP3PreSend, ctx.Err())
	}
	second, err := attempt()
	if err == nil {
		return second, nil
	}
	if errors.Is(err, http3.ErrNoMoreStreams) {
		if ctx.Err() != nil {
			return none, E.Cause(errHTTP3PreSend, ctx.Err())
		}
		return none, E.Cause1(errHTTP3GracefulShutdown, err)
	}
	return none, err
}

// openConnectStream opens a CONNECT stream, retrying once on a fresh HTTP/3
// connection when the cached one was retired by GOAWAY before the request header
// was written.
func (c *http3ClientImpl) openConnectStream(ctx context.Context, request *http.Request) (*http3.RequestStream, *http3.ClientConn, error) {
	attempt, err := retryGoAwayOnce(ctx, func() (connectStreamAttempt, error) {
		stream, clientConn, attemptErr := c.openConnectStreamAttempt(ctx, request)
		return connectStreamAttempt{stream: stream, clientConn: clientConn}, attemptErr
	})
	if err != nil {
		return nil, nil, err
	}
	return attempt.stream, attempt.clientConn, nil
}

// openConnectStreamAttempt performs ONE CONNECT stream attempt. It owns the
// stream lifecycle from OpenRequestStream to the live tunnel, and retires a
// GOAWAY-refused connection before reporting the sentinel.
func (c *http3ClientImpl) openConnectStreamAttempt(ctx context.Context, request *http.Request) (*http3.RequestStream, *http3.ClientConn, error) {
	clientConn, err := c.acquire(ctx)
	if err != nil {
		if c.closed.Load() {
			// We closed the client while this request was acquiring. A shutdown must not be
			// reported as an HTTP/3 transport failure, and must not cascade into a TCP dial.
			return nil, nil, errHTTP3ClientClosed
		}
		return nil, nil, err
	}
	c.reserveStream(clientConn)
	stream, err := clientConn.OpenRequestStream(ctx)
	if err != nil {
		c.releaseStream(clientConn)
		if errors.Is(err, http3.ErrNoMoreStreams) {
			// The peer sent GOAWAY: RFC 9114 §5.2 forbids new request streams on
			// this connection, and the sentinel is raised BEFORE any byte of the
			// request was written. Remove the connection from the new-request
			// pool (streams already accepted on it keep running) and report the
			// sentinel unchanged so the one bounded retry can replace it.
			c.retireConn(ctx, clientConn)
			return nil, nil, err
		}
		if ctx.Err() != nil && clientConn.Context().Err() == nil {
			// The connection is already established; failing to open a request stream because the
			// setup window expired is a delay, not evidence that the version is unavailable. The
			// request header was NEVER written, so a second attempt on another version is safe.
			if context.Cause(ctx) == errHTTP3TunnelWindowExpired {
				// This call's own window ended while it waited on this connection (stream credit).
				// Retire it so the next HTTP/3 attempt does not wait on the same connection again:
				// existing streams keep running, only new ones leave the pool.
				c.retireConnOnWindow(ctx, clientConn)
			}
			return nil, nil, E.Cause(errHTTP3PreSend, ctx.Err())
		}
		if httpclient.IsH3IdentityFailure(err) {
			// certificate_required and friends: the peer rejected this client's identity,
			// which says nothing about whether HTTP/3 works on this path.
			return nil, nil, err
		}
		return nil, nil, E.Cause1(ErrHTTP3Unavailable, err)
	}
	stopSetupCancel := context.AfterFunc(ctx, func() {
		stream.CancelRead(quic.StreamErrorCode(h3StreamErrorCodeRequestCanceled))
		stream.CancelWrite(quic.StreamErrorCode(h3StreamErrorCodeRequestCanceled))
	})
	release := sync.OnceFunc(func() { c.releaseStream(clientConn) })
	// From here on the stream must be released on every failure path.
	//
	// headerSent is the safety boundary this function reports to its caller: before the request
	// header is written the peer cannot have processed anything, so another version may be tried;
	// after it, "did the peer see it?" is unknown and a second tunnel would be a guess.
	fail := func(cause error, headerSent bool) (*http3.RequestStream, *http3.ClientConn, error) {
		stopSetupCancel()
		stream.CancelRead(quic.StreamErrorCode(h3StreamErrorCodeRequestCanceled))
		_ = stream.Close()
		defer release()
		// Our own Close is not a statement about the peer, and it is not a statement about HTTP/3
		// either. Reporting it as a transport failure made a shutdown dial TCP and write a health
		// verdict; reporting it as "not sent" invited a fallback for a request nobody cancelled.
		if c.closed.Load() {
			return nil, nil, errHTTP3ClientClosed
		}
		if errors.Is(cause, errHTTP3ExtendedConnectUnsupported) {
			// A definitive capability answer: it outranks our own window expiring.
			return nil, nil, cause
		}
		if isHTTP3RequestRejected(cause) {
			// RFC 9114 H3_REQUEST_REJECTED: the peer says it did not process the request, so a retry on
			// another version cannot duplicate an effect. That is the one refusal that is provably safe to
			// fall back from, and it is not a verdict about the transport either.
			if testHookAfterRejectClassification != nil {
				testHookAfterRejectClassification()
			}
			return nil, nil, E.Cause(errHTTP3RequestRejected, cause)
		}
		if peerResponded(cause) {
			// The peer ANSWERED. The setup context expiring afterwards cannot change an answer that
			// was already decoded, and rewriting it to "response pending" is what made the caller
			// fall back and open a SECOND tunnel for a request the peer had already decided.
			return nil, nil, cause
		}
		// An identity verdict outranks our window expiring. The peer already decided; rewriting it
		// into "nothing was sent, try another version" both hides the cause and starts a downgrade
		// that the same peer would refuse identically.
		if httpclient.IsH3IdentityFailure(cause) {
			return nil, nil, cause
		}
		if ctx.Err() != nil {
			if context.Cause(ctx) == errHTTP3TunnelWindowExpired {
				// The tunnel window expired while this connection was still being waited on.
				// Retire it (without closing its existing streams) so the next setup does not
				// spend the same window on it again.
				c.retireConnOnWindow(ctx, clientConn)
			}
			if headerSent {
				return nil, nil, newHTTP3ResponsePendingError(ctx.Err())
			}
			return nil, nil, E.Cause(errHTTP3PreSend, ctx.Err())
		}
		return nil, nil, cause
	}
	// The settings must have arrived before the stream is usable: sending a request before
	// SETTINGS is a protocol error, and the server's settings are what advertise the extended
	// CONNECT support this request depends on.
	select {
	case <-clientConn.ReceivedSettings():
	case <-clientConn.Context().Done():
		// The connection died between "QUIC handshake accepted" and "SETTINGS arrived". Nothing has
		// been written (the fail() below carries headerSent=false), so this is a transport failure
		// of the attempt, not an answer from the peer - and it has to be CLASSIFIED as one.
		//
		// Returning the bare cause here was a real defect: the callers' fallback decision keys on
		// ErrHTTP3Unavailable, so a peer that accepts QUIC and then closes before SETTINGS (an
		// overloaded or half-configured HTTP/3 listener, a load balancer that refuses after the
		// handshake) produced an error that neither fell back to HTTP/2 nor recorded the attempt.
		// Every reconnect then repeated the same dead end while the same endpoint's HTTP/2 was
		// healthy. See the round-07 audit, finding B-05.
		cause := context.Cause(clientConn.Context())
		if httpclient.IsH3IdentityFailure(cause) {
			// certificate_required and friends arrive as a connection-level alert. It is still an
			// identity verdict, not a transport one.
			return fail(cause, false)
		}
		return fail(E.Cause1(ErrHTTP3Unavailable, cause), false)
	case <-ctx.Done():
		if context.Cause(ctx) == errHTTP3TunnelWindowExpired {
			// SETTINGS never arrived before this tunnel's own window: the connection is not a
			// usable carrier for the next attempt either. Nothing was written; retire it.
			c.retireConnOnWindow(ctx, clientConn)
		}
		return fail(ctx.Err(), false)
	}
	// The peer's SETTINGS are known now, and an EXTENDED CONNECT request is only legal once the
	// server advertised SETTINGS_ENABLE_CONNECT_PROTOCOL (RFC 9220 §3). The setting belongs to the
	// :protocol pseudo-header: a plain CONNECT (RFC 9114 §4.4) does not use it and must not be
	// refused for its absence, or a strict server's perfectly usable HTTP/3 tunnel would be taken
	// away and downgraded. The transport applies the same predicate, so the two cannot disagree.
	if isExtendedConnectRequest(request) && !clientConn.Settings().EnableExtendedConnect {
		return fail(errHTTP3ExtendedConnectUnsupported, false)
	}
	if err = stream.SendRequestHeader(request); err != nil {
		return fail(E.Cause(err, "send CONNECT request header"), true)
	}
	response, err := stream.ReadResponse()
	if err != nil {
		return fail(E.Cause(err, "read CONNECT response"), true)
	}
	statusAccepted := successfulConnectStatus(response.StatusCode)
	if isExtendedConnectRequest(request) {
		statusAccepted = successfulCapsuleTunnelStatus(response.StatusCode)
	}
	if !statusAccepted {
		// The tunnel was refused. The response body is not a tunnel and is not read: the caller
		// receives the status error, and the stream is released.
		return fail(statusError(response), true)
	}
	if isExtendedConnectRequest(request) {
		// The DATAGRAM exception is CONNECT-UDP only: with SETTINGS_H3_DATAGRAM negotiated its
		// payloads travel in QUIC DATAGRAM frames and the capsule framing is optional (RFC 9297
		// §3.5). CONNECT-IP's ADDRESS_ASSIGN/ADDRESS_REQUEST/ROUTE_ADVERTISEMENT are capsules by
		// definition (RFC 9484 §4.7), so a peer that has not declared the capsule protocol cannot
		// configure that tunnel even when packets use DATAGRAM frames. Everywhere else the 200
		// must carry `Capsule-Protocol: ?1` or the attempt fails closed (QP2-08).
		datagramsAvailable := request.Proto == connectUDPProtocol && clientConn.Settings().EnableDatagrams
		if capsuleErr := requireCapsuleProtocol(response.Header, datagramsAvailable); capsuleErr != nil {
			return fail(capsuleErr, true)
		}
	}
	if !stopSetupCancel() && ctx.Err() != nil {
		// Setup "succeeded" only after the caller gave up. Returning the stream would hand over a
		// tunnel nobody is waiting for. The connection did come up, so this is the pending case,
		// not a transport verdict.
		if context.Cause(ctx) == errHTTP3TunnelWindowExpired {
			c.retireConnOnWindow(ctx, clientConn)
		}
		stream.CancelRead(quic.StreamErrorCode(h3StreamErrorCodeRequestCanceled))
		_ = stream.Close()
		release()
		return nil, nil, newHTTP3ResponsePendingError(ctx.Err())
	}
	// LIVE. The write side is open and stays open.
	return stream, clientConn, nil
}

// RoundTripExistingHTTP3 is the public entry point for same-connection requests.
//
// It validates same-origin before delegating: the connection is authenticated for one authority,
// and a request naming another would ride on credentials never presented for that origin.
func (c *Client) RoundTripExistingHTTP3(ctx context.Context, request *http.Request) (*http.Response, error) {
	if c.http3 == nil {
		return nil, E.Cause1(ErrHTTP3Unavailable, E.New("this client is not using HTTP/3"))
	}
	roundTripper, isRoundTripper := c.http3.(http3ExistingConnectionRoundTripper)
	if !isRoundTripper {
		return nil, E.Cause1(ErrHTTP3Unavailable, E.New("this HTTP/3 client does not support existing-connection requests"))
	}
	if _, live := c.HTTP3ConnectionState(); !live {
		return nil, E.Cause1(ErrHTTP3Unavailable, E.New("no live HTTP/3 connection"))
	}
	if err := c.validateSameOrigin(request); err != nil {
		return nil, err
	}
	return roundTripper.RoundTripExistingHTTP3(ctx, request)
}

// testHookAfterRejectClassification runs after a peer rejection has been classified and before it
// is returned. Tests use it to make the setup window expire exactly in that instant; nil in
// production.
var testHookAfterRejectClassification func()

// isHTTP3RequestRejected reports whether the peer explicitly refused to process the request.
//
// RFC 9114 H3_REQUEST_REJECTED means "this request was not processed and may be retried". quic-go
// surfaces a stream reset as a *quic.StreamError whose code is the H3 error code, and the
// response-read path wraps it, so the check is on the error chain.
func isHTTP3RequestRejected(err error) bool {
	if errors.Is(err, errHTTP3RequestRejected) {
		return true
	}
	var streamErr *quic.StreamError
	if errors.As(err, &streamErr) {
		return uint64(streamErr.ErrorCode) == uint64(http3.ErrCodeRequestRejected)
	}
	return false
}
