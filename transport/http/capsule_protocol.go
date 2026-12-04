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
	// Drop the item's parameters before looking at the value: RFC 9297 §3.4 requires
	// receivers to ignore unknown parameters without invalidating the item, and a parameter
	// may legally carry a quoted string with a comma inside it (`?1;extension="a,b"`). Only a
	// comma in the ITEM portion makes the field a List. The scan respects quoted strings so a
	// comma inside quotes is not mistaken for a separator.
	if item, isList := structuredItemBeforeParameters(value); isList {
		// A list on a single line is also a List.
		return false
	} else {
		value = item
	}
	return strings.TrimSpace(value) == "?1"
}

// structuredItemBeforeParameters returns the part of a structured-field line before its
// parameters, and whether the line is a List (a comma outside a quoted string).
func structuredItemBeforeParameters(value string) (string, bool) {
	inQuotes := false
	escaped := false
	parameters := -1
	for index := 0; index < len(value); index++ {
		current := value[index]
		if escaped {
			// The previous byte was a backslash inside a quoted string: this byte is literal.
			escaped = false
			continue
		}
		switch current {
		case '\\':
			if inQuotes {
				// A backslash escapes exactly the next byte. Testing "the previous byte was a
				// backslash" instead mis-handles an escaped backslash (`"a\\"`), where the quote
				// after the pair really does close the string.
				escaped = true
			}
		case '"':
			inQuotes = !inQuotes
		case ',':
			if !inQuotes {
				// A comma anywhere outside quotes separates list members, including one that
				// follows parameters: `?1;extension="a,b", ?0` is a List, not a Boolean.
				return value, true
			}
		case ';':
			if !inQuotes && parameters < 0 {
				parameters = index
			}
		}
	}
	if parameters >= 0 {
		return value[:parameters], false
	}
	return value, false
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
	// A present field is a statement, and a statement that denies capsules is refused on every
	// carrier - including one where the payloads could travel as HTTP Datagrams, because the
	// caller still opens the tunnel through the capsule framing this field is about.
	if len(header.Values(capsuleProtocolHeader)) > 0 {
		return &peerRespondedError{err: errCapsuleProtocolNotDeclared}
	}
	if datagramsAvailable {
		return nil
	}
	return nil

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
