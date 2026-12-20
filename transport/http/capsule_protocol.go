package http

import (
	"net/http"
	"strings"
)

// The Capsule-Protocol response header, and how this client interprets it (QP2-08).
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
// response to satisfy the Capsule Protocol requirements. Sending the declaration
// itself is only a SHOULD (§3.4), and the protocol is selected by the successful
// Upgrade or Extended CONNECT token rather than by this optional reply field. This
// client therefore accepts an omitted declaration as well as every spelling that
// §3.4 says to handle as absent. It does not turn ?0 or a malformed field into a
// tunnel verdict; the Boolean parser below remains available for diagnostics and
// regression tests, which separately pin that only an effective ?1 is "declared".

const capsuleProtocolHeader = "Capsule-Protocol"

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

// requireCapsuleProtocol applies the response-header rule of RFC 9297 §3.4.
//
// The two parameters are retained because both carriers and both payload paths use
// this one call site. The negotiated carrier does not change the result: ?0 and
// non-Boolean values have absent semantics, and an absent declaration is tolerated
// because the successful HTTP token already selected this protocol.
func requireCapsuleProtocol(http.Header, bool) error {
	// RFC 9297 section 3.4 defines ?0 as having the same semantics as an absent
	// field, and requires every other non-Boolean type to be handled as absent.
	// An absent Capsule-Protocol declaration does not fail the tunnel: the
	// successful Extended CONNECT/Upgrade token already selected this protocol,
	// and the field is only a SHOULD on responses. Every non-true spelling is
	// therefore accepted for the same reason as an omitted field. The Boolean
	// parser above remains the one place tests and diagnostics decide whether a
	// declaration was effectively present.
	return nil

}

// requireHTTP2TunnelCapsuleProtocol validates a successful response on the shared HTTP/2
// round trip, which also carries ordinary TCP CONNECT tunnels.
//
// The `:protocol` pseudo-header is this package's own extended-CONNECT marker
// (client_h2_wrap.go selects the extended-CONNECT round trip with the same test). A plain
// CONNECT for a TCP tunnel carries none and returns without examining a
// Capsule-Protocol response. A MASQUE tunnel goes through the common RFC 9297
// interpretation above.
func requireHTTP2TunnelCapsuleProtocol(request *http.Request, header http.Header) error {
	if request.Header.Get(":protocol") == "" {
		return nil
	}
	return requireCapsuleProtocol(header, false)
}
