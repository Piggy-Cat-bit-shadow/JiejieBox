package httpclient

// Identity failures are not transport verdicts.
//
// A certificate, hostname or trust failure means the peer is not who this client requires. It says
// nothing about whether HTTP/3 works on this path - the same endpoint over TCP would fail the same
// way - so charging it to the H3 broken ladder both hides the real cause and postpones the next
// legitimate H3 attempt (5s, doubling to 5min). TrustTunnel already draws this distinction
// (fallbackEligible + isQUICTLSLayerError in transport/trusttunnel); this is the same rule for the
// HTTP/3 client, and it is what "do not let a downgrade paper over an authentication failure" means
// in practice.
//
// It lives here because two transports need it: the HTTP/3 client in transport/http and the
// control-plane H3 transport in this package. Both see an error chain from quic-go plus the
// standard library's x509 types, so one predicate serves both - and a second copy would be the kind
// of duplicate that drifts.

import (
	"crypto/tls"
	"crypto/x509"
	"errors"

	"github.com/sagernet/quic-go"
)

// quicCryptoErrorBase is the QUIC transport error code base for CRYPTO_ERROR (RFC 9001 §4.8).
const quicCryptoErrorBase = 0x0100

// IsH3IdentityFailure reports whether err is a peer-identity failure rather than a statement about
// the availability of HTTP/3.
func IsH3IdentityFailure(err error) bool {
	if err == nil {
		return false
	}
	var verificationError *tls.CertificateVerificationError
	if errors.As(err, &verificationError) {
		return true
	}
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		return true
	}
	var hostnameError x509.HostnameError
	if errors.As(err, &hostnameError) {
		return true
	}
	var certificateInvalid x509.CertificateInvalidError
	if errors.As(err, &certificateInvalid) {
		return true
	}
	// Across QUIC, the same failures arrive as TLS alerts carried in CRYPTO_ERROR.
	var transportError *quic.TransportError
	if errors.As(err, &transportError) && transportError.ErrorCode >= quicCryptoErrorBase {
		switch int(transportError.ErrorCode - quicCryptoErrorBase) {
		case 42, // bad_certificate
			43,  // unsupported_certificate
			44,  // certificate_revoked
			45,  // certificate_expired
			46,  // certificate_unknown
			48,  // unknown_ca
			111, // certificate_unobtainable
			112, // unrecognized_name
			113, // bad_certificate_status_response
			114, // bad_certificate_hash_value
			116: // certificate_required
			return true
		}
	}
	return false
}
