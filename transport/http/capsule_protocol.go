package http

import (
	"net/http"
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

// The Capsule-Protocol response header, and why this client checks it (QP2-08).
//
// # What the RFCs require
//
// RFC 9297 §3.4 defines `Capsule-Protocol` as an Item Structured Field whose value is a
// Boolean. A true value (`?1`) means "the Capsule Protocol is in use on this data
// stream"; a false value has the same semantics as the field being absent, and any
// non-Boolean value - including a List produced by repeating the field - "MUST be
// handled as if the field were not present by recipients". Unknown parameters after
// `;` MUST be ignored.
//
// RFC 9298 §3.3/§3.5 and RFC 9484 §4.3/§4.5 require a successful CONNECT-UDP/CONNECT-IP
// response to satisfy the Capsule Protocol requirements, and require the client to
// treat the proxying attempt as failed when they are not met. Sending the header
// itself is a SHOULD (§3.4), but this client has no way to discover a peer that speaks
// capsules without declaring them, and it frames every non-DATAGRAM MASQUE stream with
// capsules. `Capsule-Protocol` is the peer's only statement that those frames are
// expected, so a successful response that does not make it fails closed instead of
// writing capsule bytes onto a stream the peer may parse as opaque data.
//
// # The one exception: HTTP Datagrams
//
// On HTTP/3, when SETTINGS_H3_DATAGRAM was negotiated, CONNECT-UDP payloads travel in
// QUIC DATAGRAM frames and the capsule framing is optional (RFC 9297 §3.5 note: an
// extension can use HTTP Datagrams without the Capsule Protocol). Refusing such a peer
// would reject a working datagram-only tunnel, so absence is tolerated there. CONNECT-IP
// is NOT covered by that exception: ADDRESS_ASSIGN, ADDRESS_REQUEST and
// ROUTE_ADVERTISEMENT are capsules by definition (RFC 9484 §4.7), so a peer that has
// not declared the capsule protocol cannot configure the tunnel even when packets use
// DATAGRAM frames.

const capsuleProtocolHeader = "Capsule-Protocol"

// errCapsuleProtocolNotDeclared is returned when a successful MASQUE tunnel response
// carries no effective `Capsule-Protocol: ?1` and the carrier has no DATAGRAM fallback.
// It is a peer ANSWER (the status was successful), so it is reported through
// peerRespondedError and never charged to a transport-failure ladder.
var errCapsuleProtocolNotDeclared = E.New(
	"the proxy's successful tunnel response did not declare `Capsule-Protocol: ?1`")

// capsuleProtocolDeclared reports whether the header carries an effective true Boolean
// value, following RFC 9297 §3.4's treatment of absent, false, non-Boolean and repeated
// fields. Parameters are accepted and ignored: this document defines none, and future
// ones may.
func capsuleProtocolDeclared(header http.Header) bool {
	values := header.Values(capsuleProtocolHeader)
	if len(values) != 1 {
		// Repeated field lines are combined into a List, which is not a Boolean.
		return false
	}
	value := values[0]
	if strings.Contains(value, ",") {
		// A list on a single line is also a List.
		return false
	}
	if semicolon := strings.IndexByte(value, ';'); semicolon >= 0 {
		// Drop the item's parameters: RFC 9297 §3.4 requires receivers to ignore
		// unknown parameters without invalidating the value.
		value = value[:semicolon]
	}
	return strings.TrimSpace(value) == "?1"
}

// requireCapsuleProtocol validates a successful (101/2xx) MASQUE tunnel response.
//
// datagramsAvailable reports whether this carrier can carry the tunnel's payloads as
// HTTP Datagrams independently of the capsule framing (HTTP/3 with SETTINGS_H3_DATAGRAM,
// CONNECT-UDP only). When it is true a peer that did not declare capsules is accepted;
// when it is false the tunnel fails closed.
func requireCapsuleProtocol(header http.Header, datagramsAvailable bool) error {
	if capsuleProtocolDeclared(header) {
		return nil
	}
	if datagramsAvailable {
		return nil
	}
	// Silence is not a contradiction. RFC 9297 §3.4 lets a peer that does not use capsules
	// leave the field out, and deployed peers do exactly that on CONNECT-IP. A field that is
	// PRESENT and wrong (`?0`, `?2`, a list) is still refused - that peer answered and then
	// contradicted itself - but an omitted field keeps the tunnel, because refusing it would
	// break every peer that never adopted the header. The request already declared `?1`; the
	// response only has to avoid denying it.
	if len(header.Values(capsuleProtocolHeader)) == 0 {
		return nil
	}
	return &peerRespondedError{err: errCapsuleProtocolNotDeclared}
}

// requireHTTP2TunnelCapsuleProtocol validates a successful response on the shared HTTP/2
// round trip, which also carries ordinary TCP CONNECT tunnels.
//
// The `:protocol` pseudo-header is this package's own extended-CONNECT marker
// (client_h2_wrap.go selects the extended-CONNECT round trip with the same test). A plain
// CONNECT for a TCP tunnel carries none, and must not be held to a capsule requirement it
// does not have; a MASQUE tunnel does, because HTTP/2 has no HTTP Datagrams.
func requireHTTP2TunnelCapsuleProtocol(request *http.Request, header http.Header) error {
	if request.Header.Get(":protocol") == "" {
		return nil
	}
	return requireCapsuleProtocol(header, false)
}
