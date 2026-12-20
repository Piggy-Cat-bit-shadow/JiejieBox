package http

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

// eventuallyTimeout and eventuallyTick are local to this file so the assertions below do
// not depend on another test file's fixtures.
const (
	eventuallyTimeout = 10 * time.Second
	eventuallyTick    = 20 * time.Millisecond
)

// mustCapsule builds the buffer WriteDatagramCapsule frames.
func mustCapsule(payload string) *buf.Buffer {
	capsule := buf.NewSize(len(payload))
	capsule.Write([]byte(payload))
	return capsule
}

// QP2-08: the Capsule-Protocol response header must be INTERPRETED, not only sent.
//
// The client writes `Capsule-Protocol: ?1` on every MASQUE tunnel request and puts
// capsule frames on the stream afterwards. It never read the peer's answer back, so a
// proxy that answered 101/200 without the declaration still received capsule-framed
// traffic. RFC 9297 §3.4 makes the header an Item Structured Field whose value is a
// Boolean: false is the same as absent, non-Boolean values (including a repeated field,
// which becomes a List) must be handled as absent, and parameters are ignored. RFC 9298
// §3.3/§3.5 and RFC 9484 §4.3/§4.5 require a successful response to satisfy the Capsule
// Protocol requirements. The field itself is only a SHOULD on responses and can be
// identified by the upgrade token, so the deployed-compatible client accepts its
// absence. RFC 9297 section 3.4 gives ?0 the same semantics as absence and requires
// every non-Boolean type to be handled as absent as well.

// TestCapsuleProtocolHeaderSemantics pins the RFC 9297 §3.4 interpretation the tunnel
// validation is built on.
func TestCapsuleProtocolHeaderSemantics(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		values   []string
		declared bool
	}{
		{name: "true", values: []string{"?1"}, declared: true},
		{name: "true with OWS", values: []string{"  ?1  "}, declared: true},
		{name: "true with an unknown parameter", values: []string{"?1;foo=bar"}, declared: true},
		{name: "true with a bare parameter", values: []string{"?1;foo"}, declared: true},
		{name: "true with a quoted comma in a parameter", values: []string{`?1;extension="a,b"`}, declared: true},
		{name: "true with a quoted semicolon in a parameter", values: []string{`?1;extension="a;b"`}, declared: true},
		{name: "a list after a parameter is still a list", values: []string{`?1;extension="a,b", ?0`}, declared: false},
		{name: "an escaped backslash closes the quote", values: []string{`?1;extension="a\\", ?0`}, declared: false},
		{name: "an escaped quote stays inside the string", values: []string{`?1;extension="a\"b"`}, declared: true},
		{name: "absent", values: nil, declared: false},
		{name: "false is the same as absent", values: []string{"?0"}, declared: false},
		{name: "not a Boolean", values: []string{"?2"}, declared: false},
		{name: "an integer, not a Boolean", values: []string{"1"}, declared: false},
		{name: "a token, not a Boolean", values: []string{"true"}, declared: false},
		{name: "a list on one line", values: []string{"?1, ?1"}, declared: false},
		{name: "repeated fields become a list", values: []string{"?1", "?1"}, declared: false},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			header := make(http.Header)
			for _, value := range testCase.values {
				header.Add(capsuleProtocolHeader, value)
			}
			require.Equal(t, testCase.declared, capsuleProtocolDeclared(header))

			// Whether the field is an effective true declaration or is treated as
			// absent, a successful response carrying it opens the tunnel. The
			// parser result remains pinned by the assertion above.
			require.NoError(t, requireCapsuleProtocol(header, false))
			require.NoError(t, requireCapsuleProtocol(header, true))
		})
	}
}

// TestConnectUDPOverHTTP1TreatsNonTrueCapsuleDeclarationAsAbsent is the wire
// counterpart: a 101 for connect-udp identifies the Capsule Protocol even when
// Capsule-Protocol is ?0, malformed, or repeated. All three are absent semantics
// under RFC 9297 section 3.4, and absence is accepted.
func TestConnectUDPOverHTTP1TreatsNonTrueCapsuleDeclarationAsAbsent(t *testing.T) {
	for _, testCase := range []struct {
		name   string
		header []string
	}{

		{name: "declared false", header: []string{"Capsule-Protocol: ?0"}},
		{name: "not a Boolean", header: []string{"Capsule-Protocol: ?2"}},
		{name: "repeated field", header: []string{"Capsule-Protocol: ?1", "Capsule-Protocol: ?1"}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			proxy := newControlledProxy(t)
			proxy.Serve(t)
			proxy.responseStatus = "101 Switching Protocols"
			proxy.responseHeader = append([]string{
				"Connection: Upgrade",
				"Upgrade: connect-udp",
			}, testCase.header...)

			client := newRFC9931TestClient(proxy.address())
			request := rfc9931TunnelRequest(t)

			proxy.Release()
			go func() { proxy.awaitRequest(t) }()

			conn, stream, err := client.openTunnelHTTP1AndClose(context.Background(), mustDialProxy(t, proxy), request)
			require.NoError(t, err,
				"a non-true declaration is handled as absent; the 101 upgrade token still selects the protocol")
			require.Nil(t, stream)
			require.NotNil(t, conn)
			defer conn.Close()

			require.NoError(t, WriteDatagramCapsule(conn, mustCapsule("capsule-after-non-true")))
			require.Eventually(t, func() bool {
				return len(proxy.observedBytes()) > 0
			}, eventuallyTimeout, eventuallyTick,
				"the accepted tunnel must carry the capsule frame")
		})
	}
}

// TestConnectUDPOverHTTP1AcceptsAParameterizedDeclaration is the positive control for
// the validation itself: `?1` with an extension parameter is a valid declaration, and
// the tunnel must still open and carry a capsule to the proxy.
func TestConnectUDPOverHTTP1AcceptsAParameterizedDeclaration(t *testing.T) {
	proxy := newControlledProxy(t)
	proxy.Serve(t)
	proxy.responseStatus = "101 Switching Protocols"
	proxy.responseHeader = []string{
		"Connection: Upgrade",
		"Upgrade: connect-udp",
		"Capsule-Protocol: ?1;future=value",
	}

	client := newRFC9931TestClient(proxy.address())
	request := rfc9931TunnelRequest(t)

	proxy.Release()
	go func() { proxy.awaitRequest(t) }()

	conn, stream, err := client.openTunnelHTTP1AndClose(context.Background(), mustDialProxy(t, proxy), request)
	if stream != nil {
		_ = stream.Close()
	}
	require.NoError(t, err, "a valid declaration must open the tunnel")
	require.NotNil(t, conn)
	defer conn.Close()

	require.NoError(t, WriteDatagramCapsule(conn, mustCapsule("capsule-after-declaration")))
	require.Eventually(t, func() bool {
		return len(proxy.observedBytes()) > 0
	}, eventuallyTimeout, eventuallyTick,
		"the accepted tunnel must actually carry the capsule frame")
}

// HTTP/2 shares its successful-response path (roundTripHTTP2) with ordinary TCP CONNECT
// tunnels, which do not use the Capsule Protocol at all. The validation is therefore gated
// on the extended-CONNECT marker (`:protocol`), and that gate is what this test pins: a
// tunnel without an effective declaration is accepted as absent, while the same bare
// 200 on a plain CONNECT still opens a TCP tunnel.
//
// The wire path needs x/net/http2 to send `:protocol`; the tree's product profiles build
// `client_h2_legacy.go`, whose raw ClientConn.RoundTrip rejects that pseudo-header before any
// response exists, so the gate is asserted on the request/response pair the call site sees
// rather than through a live HTTP/2 exchange.
func TestHTTP2TunnelCapsuleDeclarationGate(t *testing.T) {
	plainConnect := &http.Request{Method: http.MethodConnect, Header: make(http.Header)}
	tunnelConnect := &http.Request{Method: http.MethodConnect, Header: http.Header{
		":protocol": []string{connectUDPProtocol},
	}}
	undeclared := make(http.Header)
	declared := http.Header{"Capsule-Protocol": []string{"?1"}}

	require.NoError(t, requireHTTP2TunnelCapsuleProtocol(plainConnect, undeclared),
		"a plain TCP CONNECT does not use capsules and must not be refused for their absence")
	require.NoError(t, requireHTTP2TunnelCapsuleProtocol(tunnelConnect, declared),
		"a tunnel that declares capsules must open")

	require.NoError(t, requireHTTP2TunnelCapsuleProtocol(tunnelConnect, undeclared),
		"an omitted field is silence; the request already declared capsules")
	falseDeclaration := http.Header{"Capsule-Protocol": []string{"?0"}}
	require.NoError(t, requireHTTP2TunnelCapsuleProtocol(tunnelConnect, falseDeclaration),
		"?0 has the same semantics as an absent field")
}
