package trusttunnel

// What a failed dial through this client is allowed to say about the node.
//
// # Why the fact is produced here, at the client's stream entry
//
// The group classifiers (RetryThisFlow, PenalizeMemberGlobally) and the URL-test selection read
// adapter.FailureFacts from the error an outbound's dial returned. For this protocol that error is
// the one openStream produces: it is the only site that sees the WHOLE attempt - the session
// creation (TLS/QUIC establishment, the credentials the endpoint answered with) and the CONNECT
// answer that ends it - including the HTTP/3 -> HTTP/2 fallback aggregate connectSession composes.
// protocol/trusttunnel passes the error through unchanged, so the fact travels with the chain.
//
// # Proven rows
//
//	X-Warning 301/310/311 on a refused CONNECT   Target / Target
//	    The endpoint answered, and its own header says the DESTINATION was unreachable, or resolved
//	    to a non-routable/loopback address. The carrier worked; the statement is about the target.
//	    No flow retry and no member penalty, and a URL-test probe leaves the member's health alone.
//
//	credentials refused (407, or the protocol's auth code)   Handshake / Proxy
//	    The endpoint answered and rejected the credentials. Not the path, and emphatically not the
//	    target. Retryable on another member; never a reason to demote this one.
//	    The configurable auth_failure_status_code values 403/404/405 are refused for this flow
//	    (refusesSession) but deliberately stay in the unproven row below: a bare 403/404/405 is
//	    ambiguous with a non-auth policy answer. Only 407 and the auth error code are explicit.
//
//	certificate / name verdict                             Handshake / Proxy
//	    The endpoint was reached and its identity failed. The same verdict is what fallbackEligible
//	    already refuses to blame on the UDP path - see isPeerIdentityVerdict, which both use, so the
//	    two lists cannot drift.
//
// # Deliberately unproven rows (no fact: Unknown is not a verdict)
//
//	QUIC/UDP carrier failure (CONNECTION_CLOSE, handshake timeout, UDP refused)
//	    A UDP failure proves the UDP path failed, NOT that the member is broken: the same member is
//	    very likely healthy over HTTP/2, which is exactly why this protocol has a fallback. A Path
//	    fact here would demote a working node.
//	X-Warning 302 (the endpoint's dial timed out) and any unclassified timeout
//	    A stall is not proof that the member's path is gone; PenalizeMemberGlobally already refuses
//	    to demote on one.
//	a non-authentication CONNECT status (403/500/502 ...)
//	    Something answered, but whether the endpoint's target policy or the destination refused
//	    cannot be told apart here; guessing Target or Proxy would be a wrong verdict either way.
//	resets, EOF, stream-level REFUSED_STREAM, session lifecycle (retired/closed) and caller
//	cancellation: "something answered" or "this process ended it", neither of which another member
//	can cure.
//
// # How the two legs of a fallback compete
//
// They do not compete, structurally: connectSession reports a dual failure with fallbackFailure,
// which keeps BOTH reasons in the message but composes the chain around the HTTP/2 (fallback) leg
// only. So
//
//	the HTTP/2 leg OWNS the chain -> FailureFactsOf, errors.Is and dialer.ErroredWith read it;
//	the HTTP/3 leg contributes its reason as TEXT only.
//
// The asymmetry is the point of the fallback. The HTTP/3 leg is the transport that is EXPECTED to
// fail without the member being broken (that is why HTTP/2 was tried at all), and its error carries
// exactly the evidence that must not speak for the node: a refused/unreachable UDP endpoint, or the
// attempt's own expired budget. Promoting either over the HTTP/2 leg would report "this member's
// path is broken" for a member whose TCP leg failed for an unrelated reason - the escalation H3-03
// forbids. protocol/naive enforces the same rule in naiveH3FallbackFailure, so the two protocols
// grade a dual failure the same way.
//
// Both reasons still reach the caller and the log, and the order is the order the attempt happened:
// HTTP/3 first, then the leg that decided the flow.

import (
	"crypto/tls"
	"crypto/x509"
	"errors"

	"github.com/sagernet/sing-box/adapter"
)

// dialFailureFacts maps one failed dial to the facts the group policy understands. A zero value
// means "no fact", which leaves the existing errno policy in charge.
func dialFailureFacts(err error) adapter.FailureFacts {
	if err == nil {
		return adapter.FailureFacts{}
	}
	// The explicit authentication verdict comes BEFORE the advisory X-Warning.
	//
	// A 407 is the endpoint saying "these credentials are not accepted here"; X-Warning 301/310/311
	// is it saying "the destination was unusable". A response can carry both - the endpoint tried
	// the destination and also refused the credentials - and the credential statement is about THIS
	// node, while the warning is about one destination behind it. Classifying that response as a
	// target failure demotes a healthy node for a credential problem, so the status wins.
	if IsAuthenticationRequired(err) {
		return proxyHandshakeFacts()
	}
	if isTargetSideStatus(err) {
		return adapter.TargetFailureFacts()
	}
	if isPeerIdentityVerdict(err) {
		return proxyHandshakeFacts()
	}
	return adapter.FailureFacts{}
}

// attachDialFailureFacts is the entry point: it never replaces the error chain, and it leaves the
// error untouched when no fact is proven.
func attachDialFailureFacts(err error) error {
	return adapter.WrapFailure(err, dialFailureFacts(err))
}

func proxyHandshakeFacts() adapter.FailureFacts {
	return adapter.FailureFacts{
		Stage:  adapter.FailureStageHandshake,
		Origin: adapter.FailureOriginProxy,
	}
}

// isTargetSideStatus reports the endpoint's own statement that the DESTINATION was unusable:
// X-Warning 301 (host unreachable), 310 (resolved to a non-routable address) and 311 (loopback).
//
// 302 - the endpoint's dial timed out - is deliberately absent: a timeout is not proof about the
// node's path, and the group's penalty path already refuses to demote on one.
func isTargetSideStatus(err error) bool {
	var statusError *StatusError
	if !errors.As(err, &statusError) {
		return false
	}
	switch statusError.Warning {
	case WarningHostUnreachable, WarningDNSNonRoutable, WarningDNSLoopback:
		return true
	default:
		return false
	}
}

// isPeerIdentityVerdict reports a certificate/name verdict about the endpoint, in either stack: the
// standard library's x509/tls shape, or the QUIC representation (a CONNECTION_CLOSE in the
// CRYPTO_ERROR range, allow-listed to the identity alerts by isQUICTLSLayerError).
//
// It is the ONE definition of that verdict. fallbackEligible uses it to decide that the HTTP/2 leg
// would repeat the same refusal, and dialFailureFacts uses it to decide that the failure belongs to
// the endpoint. Two lists would eventually disagree about a certificate.
func isPeerIdentityVerdict(err error) bool {
	if err == nil {
		return false
	}
	var certificateVerificationError *tls.CertificateVerificationError
	if errors.As(err, &certificateVerificationError) {
		return true
	}
	var unknownAuthorityError x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthorityError) {
		return true
	}
	var hostnameError x509.HostnameError
	if errors.As(err, &hostnameError) {
		return true
	}
	var certificateInvalidError x509.CertificateInvalidError
	if errors.As(err, &certificateInvalidError) {
		return true
	}
	return quicTLSLayerError != nil && quicTLSLayerError(err)
}
