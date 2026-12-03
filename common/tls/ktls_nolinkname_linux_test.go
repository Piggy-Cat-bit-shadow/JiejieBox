//go:build linux && go1.25 && !badlinkname

package tls

// The failure side of the kTLS configuration gate on Linux.
//
// `kernel_tx`/`kernel_rx` are accepted by the parser on every platform - they are plain fields of
// the TLS option, not a build-tagged extension. What must never happen is a build that accepts the
// configuration and then quietly keeps the records in userspace: the operator asked for the kernel
// path, the traffic is encrypted either way, and no error would ever say the offload never ran.
//
// On Linux the implementation is behind `badlinkname` (the record hooks reach into crypto/tls) and
// `common/ktls`'s non-linkname stub refuses with the exact build recipe. These tests run the real
// handshake first, so the refusal is shown to happen at kernel-setup time rather than at parse
// time, and they also assert the kernel counters stayed still - the concrete difference between
// "refused" and "fell back".

import (
	"context"
	stdtls "crypto/tls"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

const ktlsRefusalTestTimeout = 10 * time.Second

func ktlsRefusalCounter(t *testing.T, name string) int64 {
	t.Helper()
	if _, err := os.Stat("/proc/net/tls_stat"); err != nil && os.Geteuid() == 0 {
		_ = exec.Command("modprobe", "tls").Run()
	}
	content, err := os.ReadFile("/proc/net/tls_stat")
	if err != nil {
		// The counter is corroboration, not the assertion: on a host without the tls module this
		// contrast cannot show that a refusal left the kernel counters still, so it is reported as
		// skipped rather than turned into a pass. The refusal itself is still asserted wherever the
		// counters exist.
		t.Skipf("the kernel tls module is unavailable here (%v), so the counters this contrast reads do not exist", err)
	}
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == name {
			value, parseErr := strconv.ParseInt(fields[1], 10, 64)
			require.NoError(t, parseErr)
			return value
		}
	}
	t.Fatalf("counter %s is missing from /proc/net/tls_stat", name)
	return 0
}

func ktlsRefusalCertificate(t *testing.T) (certificatePEM, privateKeyPEM string) {
	t.Helper()
	privatePEM, publicPEM, err := GenerateCertificate(nil, nil, time.Now, "example.org", time.Now().Add(time.Hour))
	require.NoError(t, err)
	return string(publicPEM), string(privatePEM)
}

func TestKTLSWithoutBuildFlagsIsExplicitAndDoesNotFallBack(t *testing.T) {
	certificatePEM, privateKeyPEM := ktlsRefusalCertificate(t)
	stdCertificate, err := stdtls.X509KeyPair([]byte(certificatePEM), []byte(privateKeyPEM))
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), ktlsRefusalTestTimeout)
	defer cancel()

	t.Run("client", func(t *testing.T) {
		clientConfig, configErr := NewClientWithOptions(ClientOptions{
			Context: ctx,
			Logger:  logger.NOP(),
			Options: option.OutboundTLSOptions{
				Enabled:    true,
				ServerName: "example.org",
				Certificate: badoption.Listable[string]{
					certificatePEM,
				},
				KernelTx: true,
			},
			KTLSCompatible: true,
		})
		require.NoError(t, configErr, "the configuration itself is valid; the refusal belongs to kernel setup")

		listener, listenErr := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, listenErr)
		defer listener.Close()
		serverDone := make(chan struct{})
		go func() {
			defer close(serverDone)
			rawConn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			defer rawConn.Close()
			rawConn.SetDeadline(time.Now().Add(ktlsRefusalTestTimeout))
			tlsConn := stdtls.Server(rawConn, &stdtls.Config{Certificates: []stdtls.Certificate{stdCertificate}})
			if tlsConn.HandshakeContext(ctx) != nil {
				return
			}
			buffer := make([]byte, 16)
			_, _ = tlsConn.Read(buffer)
		}()

		beforeTx := ktlsRefusalCounter(t, "TlsTxSw")
		beforeRx := ktlsRefusalCounter(t, "TlsRxSw")
		rawConn, dialErr := net.DialTimeout("tcp", listener.Addr().String(), ktlsRefusalTestTimeout)
		require.NoError(t, dialErr)
		defer rawConn.Close()
		rawConn.SetDeadline(time.Now().Add(ktlsRefusalTestTimeout))
		_, handshakeErr := ClientHandshake(ctx, rawConn, clientConfig)
		require.Error(t, handshakeErr)
		require.ErrorContains(t, handshakeErr, "initialize kernel TLS")
		require.ErrorContains(t, handshakeErr, "badlinkname")
		require.ErrorContains(t, handshakeErr, "-checklinkname=0")
		<-serverDone
		require.Equal(t, beforeTx, ktlsRefusalCounter(t, "TlsTxSw"), "a refused kTLS client must not encrypt anything in the kernel")
		require.Equal(t, beforeRx, ktlsRefusalCounter(t, "TlsRxSw"), "a refused kTLS client must not decrypt anything in the kernel")
	})

	t.Run("server", func(t *testing.T) {
		serverConfig, configErr := NewServerWithOptions(ServerOptions{
			Context: ctx,
			Logger:  log.NewNOPFactory().Logger(),
			Options: option.InboundTLSOptions{
				Enabled:    true,
				ServerName: "example.org",
				Certificate: badoption.Listable[string]{
					certificatePEM,
				},
				Key: badoption.Listable[string]{
					privateKeyPEM,
				},
				KernelTx: true,
			},
			KTLSCompatible: true,
		})
		require.NoError(t, configErr, "the inbound configuration itself is valid")
		require.NoError(t, serverConfig.Start())
		defer serverConfig.Close()

		listener, listenErr := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, listenErr)
		defer listener.Close()
		serverResult := make(chan error, 1)
		go func() {
			rawConn, acceptErr := listener.Accept()
			if acceptErr != nil {
				serverResult <- acceptErr
				return
			}
			rawConn.SetDeadline(time.Now().Add(ktlsRefusalTestTimeout))
			_, handshakeErr := ServerHandshake(ctx, rawConn, serverConfig)
			rawConn.Close()
			serverResult <- handshakeErr
		}()

		beforeTx := ktlsRefusalCounter(t, "TlsTxSw")
		rawConn, dialErr := net.DialTimeout("tcp", listener.Addr().String(), ktlsRefusalTestTimeout)
		require.NoError(t, dialErr)
		defer rawConn.Close()
		rawConn.SetDeadline(time.Now().Add(ktlsRefusalTestTimeout))
		clientConn := stdtls.Client(rawConn, &stdtls.Config{InsecureSkipVerify: true})
		clientHandshakeErr := clientConn.HandshakeContext(ctx)
		serverErr := <-serverResult
		require.Error(t, serverErr)
		require.ErrorContains(t, serverErr, "initialize kernel TLS")
		require.ErrorContains(t, serverErr, "badlinkname")
		// The peer's TLS handshake can complete before the server-side kTLS setup refuses, because
		// the refusal belongs to kernel setup, not to the handshake. What may not happen is the
		// refusal being swallowed, and it is not: the connection is dropped and the counters stay
		// still. The peer error is recorded because it is only an EOF/close, not a protocol answer.
		t.Logf("peer handshake result after the server-side refusal: %v", clientHandshakeErr)
		require.Equal(t, beforeTx, ktlsRefusalCounter(t, "TlsTxSw"), "a refused kTLS server must not encrypt anything in the kernel")
	})
}
