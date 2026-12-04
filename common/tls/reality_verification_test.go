//go:build with_utls

package tls

// The certificate side of a REALITY connection: which roots and which clock the camouflage
// certificate is checked against, which configuration combination is refused instead of silently
// ignored, and what the server is allowed to write to a trace log.
//
// # The three defects this file pins
//
//  1. `realityVerifier.VerifyPeerCertificate` built its `x509.VerifyOptions` with only `DNSName`
//     and `Intermediates`. The camouflage certificate was therefore checked against the HOST's
//     root pool and the HOST's clock, not against the pool and clock this connection was
//     configured with. With NTP correction enabled, a host clock that is off by more than the
//     certificate's validity window rejects a camouflage site the connection could have used, and
//     the user sees a certificate error instead of the REALITY fallback.
//
//  2. `certificate_sha256` and `certificate_public_key_sha256` were accepted next to `reality`
//     and then replaced: `newUTLSClient` installs the pin callback, and `ClientHandshake`
//     overwrites `VerifyPeerCertificate` with the REALITY verifier. The pin never ran, and
//     nothing reported it.
//
//  3. The pinned REALITY server formats the derived auth key into a trace line
//     (`hs.c.AuthKey[:16]`). A trace log is still a log: the first 16 bytes of the key that
//     authenticates every greeting of that node do not belong in it.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"

	utls "github.com/metacubex/utls"
	"github.com/stretchr/testify/require"
)

// realityFallbackTime is an instant the camouflage certificate is valid at and the host clock is
// not. The test moves the CONNECTION's clock; nothing on the host is touched.
var realityFallbackTime = time.Date(2020, time.June, 1, 12, 0, 0, 0, time.UTC)

// realityFixedTime is the ntp.TimeService a connection context can carry. It is the clock a
// caller injects when it has a corrected time source, and the REALITY client already reads it
// through `ntp.TimeFuncFromContext`; the defect was that the fallback certificate check read the
// host clock instead.
type realityFixedTime struct {
	now time.Time
}

func (t realityFixedTime) TimeFunc() func() time.Time {
	return func() time.Time { return t.now }
}

// newRealityTestClientOptions is the smallest REALITY outbound configuration the tests vary.
func newRealityTestClientOptions(t *testing.T, serverName string) option.OutboundTLSOptions {
	t.Helper()
	clientPrivateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	return option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: serverName,
		UTLS: &option.OutboundUTLSOptions{
			Enabled:     true,
			Fingerprint: "chrome",
		},
		Reality: &option.OutboundRealityOptions{
			Enabled:   true,
			PublicKey: base64.RawURLEncoding.EncodeToString(clientPrivateKey.PublicKey().Bytes()),
			ShortID:   realityTestShortID,
		},
	}
}

// newSelfSignedCamouflageCertificate returns the PEM of a self-signed certificate that is valid
// only in a window around `validAt`, plus the key pair a camouflage TLS server needs to present it.
func newSelfSignedCamouflageCertificate(t *testing.T, serverName string, validAt time.Time) (string, tls.Certificate) {
	t.Helper()
	privateKeyPEM, certificatePEM, err := GenerateCertificate(nil, nil, func() time.Time { return validAt }, serverName, validAt.Add(time.Hour))
	require.NoError(t, err)
	keyPair, err := tls.X509KeyPair(certificatePEM, privateKeyPEM)
	require.NoError(t, err)
	return string(certificatePEM), keyPair
}

// startCamouflageCertificateServer serves exactly one TLS connection with `certificate` and then
// drains it, which is all a REALITY client needs from a camouflage site for the certificate check
// under test.
func startCamouflageCertificateServer(t *testing.T, certificate tls.Certificate) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = listener.Close()
	})
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		tlsConn := tls.Server(conn, &tls.Config{
			Certificates: []tls.Certificate{certificate},
			MinVersion:   tls.VersionTLS13,
		})
		if tlsConn.HandshakeContext(context.Background()) != nil {
			return
		}
		_, _ = io.Copy(io.Discard, tlsConn)
	}()
	return listener.Addr().String()
}

// TestRealityFallbackCertificateUsesTheConnectionsRootsAndClock is the regression guard for the
// first defect: the camouflage certificate must be judged by the pool and the clock THIS
// connection was configured with.
//
// # Why the assertion is "reaches the fallback"
//
// A verified camouflage certificate is not a successful REALITY handshake: `verifier.verified`
// stays false and the client hands the socket to the camouflage exchange. That is the observable
// difference the defect removed: with the host's pool and clock the same handshake ends in an
// x509 error and there is no fallback at all, so the prober sees a failed TLS connection where a
// REALITY client should have looked like an ordinary browser.
func TestRealityFallbackCertificateUsesTheConnectionsRootsAndClock(t *testing.T) {
	t.Parallel()

	certificatePEM, certificate := newSelfSignedCamouflageCertificate(t, realityTestServerName, realityFallbackTime)
	camouflageAddress := startCamouflageCertificateServer(t, certificate)

	clientOptions := newRealityTestClientOptions(t, realityTestServerName)
	// The host does not trust this certificate and the host clock is years past its window; only
	// the connection's own configuration can make it valid.
	clientOptions.Certificate = badoption.Listable[string]{certificatePEM}

	parent, cancelParent := context.WithCancel(context.Background())
	defer cancelParent()
	ctx := service.ContextWith[ntp.TimeService](parent, realityFixedTime{now: realityFallbackTime})
	created, err := NewRealityClient(ctx, log.NewNOPFactory().NewLogger("tls"), realityTestServerName, clientOptions)
	require.NoError(t, err)
	client, isReality := created.(*RealityClientConfig)
	require.True(t, isReality)

	conn, err := net.DialTimeout("tcp", camouflageAddress, 5*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = conn.Close()
	})

	handshakeContext, cancelHandshake := context.WithTimeout(ctx, 15*time.Second)
	defer cancelHandshake()
	_, err = client.ClientHandshake(handshakeContext, conn)
	require.Error(t, err)
	var fallbackError *realityFallbackError
	require.ErrorAs(t, err, &fallbackError,
		"the camouflage certificate is valid under the connection's configured roots and clock, "+
			"so the handshake must end in the REALITY fallback rather than in a certificate error: %v", err)
}

// TestRealityRejectsAPinThatWouldBeSilentlyReplaced is the regression guard for the second defect.
//
// Pairing `certificate_sha256` with `reality` cannot work: the REALITY verifier replaces the pin
// callback when the connection is built, so the pin is accepted, ignored, and the operator's
// authentication requirement silently disappears. Refusing the combination at configuration time
// is the only outcome the user can act on.
func TestRealityRejectsAPinThatWouldBeSilentlyReplaced(t *testing.T) {
	t.Parallel()

	pin := badoption.Listable[[]byte]{make([]byte, 32)}
	for _, testCase := range []struct {
		name    string
		options func(*option.OutboundTLSOptions)
		want    string
	}{
		{
			name:    "certificate_sha256",
			options: func(options *option.OutboundTLSOptions) { options.CertificateSHA256 = pin },
			want:    "certificate_sha256",
		},
		{
			name:    "certificate_public_key_sha256",
			options: func(options *option.OutboundTLSOptions) { options.CertificatePublicKeySHA256 = pin },
			want:    "certificate_public_key_sha256",
		},
	} {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			clientOptions := newRealityTestClientOptions(t, realityTestServerName)
			testCase.options(&clientOptions)
			_, err := NewRealityClient(context.Background(), log.NewNOPFactory().NewLogger("tls"), realityTestServerName, clientOptions)
			require.Error(t, err)
			require.ErrorContains(t, err, testCase.want)
			require.ErrorContains(t, err, "reality")
		})
	}
}

// capturingLogger records every line the REALITY server writes at trace level.
type capturingLogger struct {
	access sync.Mutex
	buffer strings.Builder
}

func (l *capturingLogger) record(args ...any) {
	l.access.Lock()
	defer l.access.Unlock()
	l.buffer.WriteString(fmt.Sprintln(args...))
}

func (l *capturingLogger) String() string {
	l.access.Lock()
	defer l.access.Unlock()
	return l.buffer.String()
}

func (l *capturingLogger) contains(substring string) bool {
	return strings.Contains(l.String(), substring)
}

func (l *capturingLogger) Trace(args ...any)                           { l.record(args...) }
func (l *capturingLogger) Debug(args ...any)                           { l.record(args...) }
func (l *capturingLogger) Info(args ...any)                            { l.record(args...) }
func (l *capturingLogger) Warn(args ...any)                            { l.record(args...) }
func (l *capturingLogger) Error(args ...any)                           { l.record(args...) }
func (l *capturingLogger) Fatal(args ...any)                           { l.record(args...) }
func (l *capturingLogger) Panic(args ...any)                           { l.record(args...) }
func (l *capturingLogger) TraceContext(_ context.Context, args ...any) { l.record(args...) }
func (l *capturingLogger) DebugContext(_ context.Context, args ...any) { l.record(args...) }
func (l *capturingLogger) InfoContext(_ context.Context, args ...any)  { l.record(args...) }
func (l *capturingLogger) WarnContext(_ context.Context, args ...any)  { l.record(args...) }
func (l *capturingLogger) ErrorContext(_ context.Context, args ...any) { l.record(args...) }
func (l *capturingLogger) FatalContext(_ context.Context, args ...any) { l.record(args...) }
func (l *capturingLogger) PanicContext(_ context.Context, args ...any) { l.record(args...) }

var _ logger.ContextLogger = (*capturingLogger)(nil)

// buildPlainUTLSGreeting builds the wire bytes of the ClientHello a browser-shaped uTLS client
// sends, without performing a handshake. The REALITY server derives the auth key from any greeting
// whose SNI it accepts, so this is enough to drive the code that writes the trace line.
func buildPlainUTLSGreeting(t *testing.T, serverName string) []byte {
	t.Helper()
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	uConn := utls.UClient(clientConn, &utls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: true,
	}, utls.HelloChrome_Auto)
	require.NoError(t, uConn.BuildHandshakeState())
	greeting := append([]byte(nil), uConn.HandshakeState.Hello.Raw...)
	require.NotEmpty(t, greeting, "the greeting must be marshalled before it can be replayed")
	return greeting
}

// TestRealityServerTraceDoesNotCarryTheAuthKey is the regression guard for the third defect: the
// trace log must not contain the first 16 bytes of the REALITY auth key.
func TestRealityServerTraceDoesNotCarryTheAuthKey(t *testing.T) {
	t.Parallel()

	serverPrivateKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	serverPrivateKeyBytes := serverPrivateKey.Bytes()

	camouflageAddress := startCamouflageTLSServer(t, realityTestServerName)
	camouflageHost, camouflagePortString, err := net.SplitHostPort(camouflageAddress)
	require.NoError(t, err)
	var camouflagePort uint16
	_, err = fmt.Sscan(camouflagePortString, &camouflagePort)
	require.NoError(t, err)

	trace := &capturingLogger{}
	serverConfig, err := NewRealityServer(context.Background(), trace, option.InboundTLSOptions{
		Enabled:    true,
		ServerName: realityTestServerName,
		Reality: &option.InboundRealityOptions{
			Enabled:    true,
			PrivateKey: base64.RawURLEncoding.EncodeToString(serverPrivateKeyBytes),
			Handshake: option.InboundRealityHandshakeOptions{
				ServerOptions: option.ServerOptions{Server: camouflageHost, ServerPort: camouflagePort},
			},
			ShortID: badoption.Listable[string]{realityTestShortID},
		},
	})
	require.NoError(t, err)

	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	go func() {
		_, _ = ServerHandshake(context.Background(), serverConn, serverConfig)
	}()

	greeting := buildPlainUTLSGreeting(t, realityTestServerName)
	const tlsRecordHeaderLen = 5
	record := make([]byte, tlsRecordHeaderLen+len(greeting))
	record[0] = 22 // handshake
	record[1] = 0x03
	record[2] = 0x01
	binary.BigEndian.PutUint16(record[3:], uint16(len(greeting)))
	copy(record[tlsRecordHeaderLen:], greeting)
	_, err = clientConn.Write(record)
	require.NoError(t, err)

	// The auth key the server derives for THIS greeting, so the assertion is about the key
	// material and not only about the label the pinned fork happens to use.
	parsed, err := parseRealityClientHello(greeting)
	require.NoError(t, err)
	peerPublicKey := parsed.referencePeerPublicKey()
	require.NotEmpty(t, peerPublicKey)
	authKey, err := realityAuthKey(serverPrivateKeyBytes, peerPublicKey, parsed.random[:20])
	require.NoError(t, err)

	deadline := time.Now().Add(10 * time.Second)
	for !trace.contains("REALITY remoteAddr") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	require.True(t, trace.contains("REALITY remoteAddr"),
		"the REALITY server must have handled the greeting for this test to mean anything; captured: %s", trace.String())
	require.NotContains(t, trace.String(), "AuthKey",
		"the trace log must not label REALITY auth key material")
	require.NotContains(t, trace.String(), fmt.Sprint(authKey[:16]),
		"the first 16 bytes of the REALITY auth key reached the trace log")
}
