package sniff_test

// A sniffer that learned no name must not erase the name the flow already had.
//
// # The defect these pin
//
// The HTTP, TLS and QUIC sniffers each ended with
//
//	metadata.Domain = M.ParseSocksaddr*(peer-supplied value).Fqdn
//
// unconditionally. When the peer supplies no name - an HTTP/1.0 request without a Host header, a
// ClientHello without SNI (ECH, an address-literal target, a client that simply omits it) - the
// sockaddr parse yields the empty string and the write CLEARS the Domain the caller already had.
// That field is the domain plane: domain route rules match on it, the connections API and the logs
// display it, and a non-empty Domain disqualifies the flow from the direct fast path. A sniffer that
// found no name has learned nothing, so the correct answer is to leave the caller's value alone.
//
// # What this is NOT
//
// Historical reports describe this as "the sniffer clears the reverse-mapped domain". That is not
// the mechanism in the current architecture: the reverse-mapping name never enters metadata.Domain
// any more. It is recorded on ReverseMappingDomain for diagnosis only, and route/route.go:1473-1481
// states that nothing in the router may read it as identity. The remaining defect is the one above,
// and it is stated in terms of the caller's own value rather than a cache's.
//
// # The normalization contract is unchanged
//
// A non-empty parse still OVERWRITES the caller's value, and the IP-literal rejection still holds:
// `Host: 1.2.3.4` and an SNI of `1.2.3.4` parse to an empty Fqdn, so they never become a domain
// (LX 19f57607). They now leave the known domain in place instead of clearing it.

import (
	"bytes"
	"context"
	"crypto/tls"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	"github.com/sagernet/sing-box/common/sniff/internal/qtls"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// callerKnownDomain is the value an inbound would have put in metadata.Domain before sniffing - the
// destination it already knows this flow is for.
const callerKnownDomain = "known.example"

// TestHTTPSnifferWithoutAHostPreservesTheCallerKnownDomain is the HTTP half. net/http's readRequest,
// which badhttp.ReadRequest linknames, accepts an HTTP/1.0 request with no Host header (the
// "missing required Host header" check belongs to the server's request loop, not to readRequest),
// so this is the ordinary no-name input rather than a synthetic one.
func TestHTTPSnifferWithoutAHostPreservesTheCallerKnownDomain(t *testing.T) {
	metadata := adapter.InboundContext{Domain: callerKnownDomain}
	err := sniff.HTTPHost(context.Background(), &metadata, strings.NewReader("GET / HTTP/1.0\r\n\r\n"))
	require.NoError(t, err, "an HTTP/1.0 request without Host is a valid request")
	require.Equal(t, C.ProtocolHTTP, metadata.Protocol)
	require.Equal(t, callerKnownDomain, metadata.Domain,
		"a request with no Host taught the sniffer no name, so it must not clear the name the caller "+
			"already had")
}

// TestHTTPSnifferWithAHostStillOverwritesTheCallerKnownDomain is the HTTP guard on the fix: a Host
// that IS a domain must still replace the caller's value, and an IP-literal Host must still be
// refused as a domain without erasing the known one.
func TestHTTPSnifferWithAHostStillOverwritesTheCallerKnownDomain(t *testing.T) {
	t.Run("domain Host overwrites", func(t *testing.T) {
		metadata := adapter.InboundContext{Domain: callerKnownDomain}
		err := sniff.HTTPHost(context.Background(), &metadata,
			strings.NewReader("GET / HTTP/1.1\r\nHost: fresh.example\r\n\r\n"))
		require.NoError(t, err)
		require.Equal(t, "fresh.example", metadata.Domain,
			"a Host that parses to a domain must still overwrite the caller's value")
	})
	t.Run("IP literal Host is still not a domain", func(t *testing.T) {
		metadata := adapter.InboundContext{Domain: callerKnownDomain}
		err := sniff.HTTPHost(context.Background(), &metadata,
			strings.NewReader("GET / HTTP/1.1\r\nHost: 1.2.3.4\r\n\r\n"))
		require.NoError(t, err)
		require.Equal(t, callerKnownDomain, metadata.Domain,
			"an IP-literal Host must not become a domain (LX 19f57607); the sniffer learned no name "+
				"from it, so the known one must survive")
	})
}

// TestTLSSnifferWithoutSNIPreservesTheCallerKnownDomain is the TLS half. The greeting is captured
// from a real crypto/tls client with no ServerName, which is how a peer omits SNI on the wire. The
// comment on sni_domain_normalization_test.go records why a Go client cannot express an IP-literal
// SNI, but omitting the extension entirely it can: crypto/tls writes no server_name extension when
// ServerName is empty, and InsecureSkipVerify is what lets makeClientHello get that far.
func TestTLSSnifferWithoutSNIPreservesTheCallerKnownDomain(t *testing.T) {
	hello := captureClientHello(t, &tls.Config{InsecureSkipVerify: true})
	metadata := adapter.InboundContext{Domain: callerKnownDomain}
	err := sniff.TLSClientHello(context.Background(), &metadata, bytes.NewReader(hello))
	require.NoError(t, err)
	require.Equal(t, C.ProtocolTLS, metadata.Protocol,
		"the greeting must still be recognised as TLS; otherwise this measures the fixture")
	require.Equal(t, callerKnownDomain, metadata.Domain,
		"a ClientHello without SNI taught the sniffer no name, so it must not clear the known one")
}

// TestTLSSnifferWithSNIStillOverwritesTheCallerKnownDomain is the TLS guard on the fix.
func TestTLSSnifferWithSNIStillOverwritesTheCallerKnownDomain(t *testing.T) {
	hello, wireName := clientHelloWithSNI(t, "fresh.example.com")
	metadata := adapter.InboundContext{Domain: callerKnownDomain}
	err := sniff.TLSClientHello(context.Background(), &metadata, bytes.NewReader(hello))
	require.NoError(t, err)
	require.Equal(t, C.ProtocolTLS, metadata.Protocol)
	require.Equal(t, wireName, metadata.Domain,
		"an SNI that parses to a domain must still overwrite the caller's value")
}

// quicInitialWithoutSNI builds a QUIC Initial whose ClientHello carries no server_name extension.
//
// It reuses the captured Chrome 115 ClientHello the boundary tests are built from and rewrites one
// field in place: the extension TYPE of the server_name extension (0x0000) becomes an undefined
// one (0xaaaa, a reserved/GREASE value). The payload and every length prefix stay untouched, so the
// greeting remains byte-for-byte well formed and the only thing that changed is that the extension
// is no longer recognised as SNI - which is exactly the wire state a peer that omits SNI produces,
// without hand-writing a ClientHello or depending on a live handshake.
func quicInitialWithoutSNI(tb testing.TB) []byte {
	tb.Helper()
	hello := append([]byte(nil), quicChromeClientHello...)
	at := bytes.Index(hello, []byte("www.google.com"))
	require.NotEqual(tb, -1, at, "the captured ClientHello must contain its SNI verbatim")
	// server_name extension layout before the name: type(2) ext-len(2) list-len(2) host_name(1)
	// name-len(2).
	require.Equal(tb, []byte{0x00, 0x00, 0x00, 0x13, 0x00, 0x11, 0x00, 0x00, 0x0e}, hello[at-9:at],
		"the fixture must actually rewrite the server_name extension, or the test measures nothing")
	hello[at-9] = 0xaa
	hello[at-8] = 0xaa

	// The same CRYPTO frame sequence the captured ClientHello was reassembled from, over the
	// rewritten greeting: the frame offsets and lengths are unchanged.
	plaintext := make([]byte, 16)
	for _, frame := range quicFrames {
		length := len(frame.payload)
		offset := int(frame.offset)
		plaintext = append(plaintext, 0x06)
		plaintext = appendQUICVarint(plaintext, frame.offset)
		plaintext = appendQUICVarint(plaintext, uint64(length))
		plaintext = append(plaintext, hello[offset:offset+length]...)
	}
	return buildInitialPacket(tb, quicPacketSpec{
		version:      qtls.Version1,
		dcid:         []byte{1, 2, 3, 4, 5, 6, 7, 8},
		packetNumLen: 1,
		plaintext:    plaintext,
	})
}

// TestQUICSnifferWithoutSNIPreservesTheCallerKnownDomain is the QUIC half, on the same built packet.
func TestQUICSnifferWithoutSNIPreservesTheCallerKnownDomain(t *testing.T) {
	packet := quicInitialWithoutSNI(t)
	metadata := adapter.InboundContext{Domain: callerKnownDomain}
	err := sniff.QUICClientHello(context.Background(), &metadata, packet)
	require.NoError(t, err)
	require.Equal(t, C.ProtocolQUIC, metadata.Protocol,
		"the greeting must still be recognised as QUIC; otherwise this measures the fixture")
	require.Equal(t, callerKnownDomain, metadata.Domain,
		"a ClientHello without SNI taught the sniffer no name, so it must not clear the known one")
}

// TestQUICSnifferWithSNIStillOverwritesTheCallerKnownDomain is the QUIC guard on the fix.
func TestQUICSnifferWithSNIStillOverwritesTheCallerKnownDomain(t *testing.T) {
	metadata := adapter.InboundContext{Domain: callerKnownDomain}
	err := sniff.QUICClientHello(context.Background(), &metadata, quicInitial)
	require.NoError(t, err)
	require.Equal(t, C.ProtocolQUIC, metadata.Protocol)
	require.Equal(t, "www.google.com", metadata.Domain,
		"an SNI that parses to a domain must still overwrite the caller's value")
}
