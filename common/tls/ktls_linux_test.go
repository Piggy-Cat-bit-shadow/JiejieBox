//go:build linux && go1.25 && badlinkname

package tls

// Kernel-side evidence for the kTLS path.
//
// The configuration surface (option.InboundTLSOptions.KernelTx/KernelRx and the outbound
// equivalent) is only a pair of booleans until the socket is actually handed to the kernel's TLS
// ULP. Everything above that point - the codec, the record reader, the splice hooks - can succeed
// in userspace and still leave the kernel untouched, which is exactly what a silent fallback would
// look like. The independent observation is the kernel's own accounting, /proc/net/tls_stat:
//
//	TlsTxSw / TlsRxSw        cumulative sends/receives processed by the software kTLS path
//	TlsCurrTxSw/TlsCurrRxSw  sessions currently offloaded
//
// A userspace copy leaves every one of those at its previous value. The tests below therefore
// assert direction by direction, in the same shape the operator configures: neither flag, TX only,
// RX only, both, and the server-side equivalents. The same connection also carries real bytes in
// both directions, so a counter that moved while the payload was returned proves the records the
// peer decrypted were produced by the kernel, not by crypto/tls.
//
// The cumulative counters are asserted to move by at least one, not by a record count: the kernel
// accounts a send as one offloaded unit even when the payload spans several 16 KiB TLS records
// (measured on 6.18: one 128 KiB write moves TlsTxSw by one). The exact unit is a kernel
// accounting detail; the discriminating fact is "moved at all" versus the zero delta the
// no-offload cases assert.

import (
	"bytes"
	"context"
	"crypto/rand"
	stdtls "crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

const (
	ktlsCounterTestTimeout   = 15 * time.Second
	ktlsCounterPayloadSize   = 128 * 1024
	ktlsCounterDrainTimeout  = 5 * time.Second
	ktlsCounterDrainInterval = 10 * time.Millisecond
	ktlsCounterMinimumMoves  = 1
	// ktlsEarlyDataEnv is the opt-in for the early-application-data run. It exercises a known
	// race in kernel setup, so it is not part of the default suite; the invariant it checks (a
	// failure must be explicit, never a silent userspace success) is what this batch records.
	ktlsEarlyDataEnv = "A3_4_KTLS_EARLY_DATA"
)

// ktlsStats is one snapshot of /proc/net/tls_stat.
type ktlsStats map[string]int64

func readKTLSStats(t *testing.T) ktlsStats {
	t.Helper()
	if _, err := os.Stat("/proc/net/tls_stat"); err != nil {
		// The counters are created with the tls module, not with the kernel. Root can load the
		// same module KTLS kernel-side setup loads; anything else is a hard failure, because a
		// missing observation surface would turn this file into a test of nothing.
		if os.Geteuid() == 0 {
			_ = exec.Command("modprobe", "tls").Run()
		}
	}
	content, err := os.ReadFile("/proc/net/tls_stat")
	require.NoError(t, err, "read /proc/net/tls_stat; the tls module must be loadable (modprobe tls)")
	stats := make(ktlsStats)
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		value, parseErr := strconv.ParseInt(fields[1], 10, 64)
		require.NoError(t, parseErr, "parse /proc/net/tls_stat line %q", line)
		stats[fields[0]] = value
	}
	return stats
}

func (s ktlsStats) delta(previous ktlsStats, name string) int64 {
	return s[name] - previous[name]
}

type ktlsTestCertificate struct {
	certificatePEM string
	privateKeyPEM  string
}

func newKTLSTestCertificate(t *testing.T) ktlsTestCertificate {
	t.Helper()
	privateKeyPEM, certificatePEM, err := GenerateCertificate(nil, nil, time.Now, "example.org", time.Now().Add(time.Hour))
	require.NoError(t, err)
	return ktlsTestCertificate{
		certificatePEM: string(certificatePEM),
		privateKeyPEM:  string(privateKeyPEM),
	}
}

func (c ktlsTestCertificate) clientOptions() option.OutboundTLSOptions {
	return option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.org",
		Certificate: badoption.Listable[string]{
			c.certificatePEM,
		},
	}
}

func (c ktlsTestCertificate) serverOptions() *option.InboundTLSOptions {
	return &option.InboundTLSOptions{
		Enabled:    true,
		ServerName: "example.org",
		Certificate: badoption.Listable[string]{
			c.certificatePEM,
		},
		Key: badoption.Listable[string]{
			c.privateKeyPEM,
		},
	}
}

type ktlsTestExchange struct {
	clientConn    Conn
	serverConn    Conn
	before        ktlsStats
	whileOpen     ktlsStats
	closeClient   func()
	releaseServer func()
}

// exchangeKTLSTraffic performs one real TLS connection through common/tls, transfers a fixed
// payload in both directions, and reports the counter snapshots taken before the connection and
// while both ends are still open. A nil serverOptions means a plain crypto/tls server, so only the
// client side can be offloaded; a non-nil value builds the same config the inbound uses.
//
// waitForServerReady holds the client's first application write until the server side has finished
// its kTLS setup. Without it the client's payload can land in the server's handshake read-ahead,
// which is the early-application-data race recorded separately by
// TestKTLSEarlyApplicationDataHasNoSilentFallback. The measurements above are about direction, not
// about that race.
func exchangeKTLSTraffic(t *testing.T, certificate ktlsTestCertificate, clientOptions option.OutboundTLSOptions, serverOptions *option.InboundTLSOptions, waitForServerReady bool) (*ktlsTestExchange, error) {
	t.Helper()
	stdCertificate, err := stdtls.X509KeyPair([]byte(certificate.certificatePEM), []byte(certificate.privateKeyPEM))
	require.NoError(t, err)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	ctx, cancel := context.WithTimeout(context.Background(), ktlsCounterTestTimeout)
	defer cancel()

	payload := make([]byte, ktlsCounterPayloadSize)
	_, err = rand.Read(payload)
	require.NoError(t, err)

	exchange := &ktlsTestExchange{
		closeClient:   func() {},
		releaseServer: func() {},
	}

	var serverConfig ServerConfig
	if serverOptions != nil {
		serverConfig, err = NewServerWithOptions(ServerOptions{
			Context:        ctx,
			Logger:         log.NewNOPFactory().Logger(),
			Options:        *serverOptions,
			KTLSCompatible: true,
		})
		require.NoError(t, err)
		require.NotNil(t, serverConfig)
		require.NoError(t, serverConfig.Start())
		defer serverConfig.Close()
	}

	type serverResult struct {
		conn Conn
		err  error
	}
	serverDone := make(chan serverResult, 1)
	serverReady := make(chan struct{})
	release := make(chan struct{})
	go func() {
		rawConn, acceptErr := listener.Accept()
		if acceptErr != nil {
			serverDone <- serverResult{err: acceptErr}
			return
		}
		rawConn.SetDeadline(time.Now().Add(ktlsCounterTestTimeout))
		var tlsConn Conn
		if serverConfig != nil {
			tlsConn, acceptErr = ServerHandshake(ctx, rawConn, serverConfig)
		} else {
			stdConn := stdtls.Server(rawConn, &stdtls.Config{Certificates: []stdtls.Certificate{stdCertificate}})
			acceptErr = stdConn.HandshakeContext(ctx)
			tlsConn = stdConn
		}
		if acceptErr != nil {
			rawConn.Close()
			serverDone <- serverResult{err: acceptErr}
			return
		}
		close(serverReady)
		echo := make([]byte, len(payload))
		_, acceptErr = io.ReadFull(tlsConn, echo)
		if acceptErr == nil {
			_, acceptErr = tlsConn.Write(echo)
		}
		serverDone <- serverResult{conn: tlsConn, err: acceptErr}
		if acceptErr != nil {
			tlsConn.Close()
			return
		}
		<-release
		tlsConn.Close()
	}()
	var releaseOnce sync.Once
	releaseServer := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseServer)

	clientConfig, err := NewClientWithOptions(ClientOptions{
		Context:        ctx,
		Logger:         logger.NOP(),
		Options:        clientOptions,
		KTLSCompatible: true,
	})
	require.NoError(t, err)

	exchange.before = readKTLSStats(t)

	rawConn, err := net.DialTimeout("tcp", listener.Addr().String(), ktlsCounterTestTimeout)
	require.NoError(t, err)
	rawConn.SetDeadline(time.Now().Add(ktlsCounterTestTimeout))
	clientConn, handshakeErr := ClientHandshake(ctx, rawConn, clientConfig)
	exchange.closeClient = func() {
		if clientConn != nil {
			clientConn.Close()
		}
		rawConn.Close()
	}
	t.Cleanup(exchange.closeClient)
	if handshakeErr != nil {
		rawConn.Close()
		return exchange, fmt.Errorf("client handshake: %w", handshakeErr)
	}
	exchange.clientConn = clientConn

	if waitForServerReady {
		select {
		case <-serverReady:
		case <-ctx.Done():
			return exchange, errors.New("the server side did not finish its kTLS setup before the test deadline")
		}
	}
	_, writeErr := clientConn.Write(payload)
	if writeErr != nil {
		return exchange, fmt.Errorf("client write: %w", writeErr)
	}
	echo := make([]byte, len(payload))
	_, readErr := io.ReadFull(clientConn, echo)

	// Both ends are still open here, so the "current sessions" counters describe this connection.
	exchange.whileOpen = readKTLSStats(t)

	result := <-serverDone
	exchange.serverConn = result.conn
	exchange.releaseServer = releaseServer
	if result.err != nil {
		return exchange, fmt.Errorf("server exchange: %w", result.err)
	}
	if readErr != nil {
		return exchange, fmt.Errorf("client read: %w", readErr)
	}
	if !bytes.Equal(payload, echo) {
		return exchange, errors.New("the payload was not returned unchanged")
	}
	return exchange, nil
}

func requireOffload(t *testing.T, label string, before, current ktlsStats, direction string) {
	t.Helper()
	cumulative := "Tls" + direction + "Sw"
	active := "TlsCurr" + direction + "Sw"
	device := "Tls" + direction + "Device"
	require.GreaterOrEqual(t, current.delta(before, cumulative), int64(ktlsCounterMinimumMoves),
		"%s: %s must move for a real kernel-offloaded %s send", label, cumulative, direction)
	require.Positive(t, current.delta(before, active),
		"%s: %s must report this still-open connection as offloaded", label, active)
	require.Zero(t, current.delta(before, device),
		"%s: %s must stay at zero; software kTLS is what this kernel exposes here", label, device)
}

func requireNoOffload(t *testing.T, label string, before, current ktlsStats, direction string) {
	t.Helper()
	cumulative := "Tls" + direction + "Sw"
	active := "TlsCurr" + direction + "Sw"
	require.Zero(t, current.delta(before, cumulative),
		"%s: %s must not move when kernel %s offload was not requested", label, cumulative, direction)
	require.Zero(t, current.delta(before, active),
		"%s: %s must not move when kernel %s offload was not requested", label, active, direction)
}

// waitKTLSStatsSettled polls until the "current sessions" counters are back to the
// pre-connection baseline, which is what proves those counters belonged to this connection and the
// sockets were released. The cumulative counters are deliberately not compared: they only grow,
// and comparing them would demand that the kernel forget work it has already accounted for.
func waitKTLSStatsSettled(t *testing.T, baseline ktlsStats) {
	t.Helper()
	settledNames := make([]string, 0, 2)
	for _, direction := range []string{"Tx", "Rx"} {
		name := "TlsCurr" + direction + "Sw"
		if _, loaded := baseline[name]; loaded {
			settledNames = append(settledNames, name)
		}
	}
	require.NotEmpty(t, settledNames, "the kernel counters expose the session counters this test relies on")
	deadline := time.Now().Add(ktlsCounterDrainTimeout)
	for time.Now().Before(deadline) {
		current := readKTLSStats(t)
		settled := true
		for _, name := range settledNames {
			settled = settled && current[name] == baseline[name]
		}
		if settled {
			return
		}
		time.Sleep(ktlsCounterDrainInterval)
	}
	current := readKTLSStats(t)
	for _, name := range settledNames {
		require.Equal(t, baseline[name], current[name], "TLS counter %s did not return to its pre-connection value", name)
	}
}

// TestKTLSServerWithoutKernelFlagsIsNotWrapped is the inbound half of the "neither flag" case:
// the configuration still constructs a working TLS server, but it must not take the kTLS wrapper,
// so no kernel setup and no splice hook exist for it. The plain server in the client tests is the
// same path; this makes the constructor decision explicit.
func TestKTLSServerWithoutKernelFlagsIsNotWrapped(t *testing.T) {
	certificate := newKTLSTestCertificate(t)
	serverConfig, err := NewServerWithOptions(ServerOptions{
		Context:        context.Background(),
		Logger:         log.NewNOPFactory().Logger(),
		Options:        *certificate.serverOptions(),
		KTLSCompatible: true,
	})
	require.NoError(t, err)
	require.NotNil(t, serverConfig)
	_, offloaded := serverConfig.(*KTlSServerConfig)
	require.False(t, offloaded, "an inbound with neither kernel flag must stay on the userspace TLS path")
	require.NoError(t, serverConfig.Start())
	require.NoError(t, serverConfig.Close())
}

func TestKTLSClientKernelOffloadCombinations(t *testing.T) {
	certificate := newKTLSTestCertificate(t)
	tests := []struct {
		name     string
		kernelTx bool
		kernelRx bool
		wantTx   bool
		wantRx   bool
	}{
		{name: "neither", wantTx: false, wantRx: false},
		{name: "tx_only", kernelTx: true, wantTx: true, wantRx: false},
		{name: "rx_only", kernelRx: true, wantTx: false, wantRx: true},
		{name: "tx_and_rx", kernelTx: true, kernelRx: true, wantTx: true, wantRx: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			clientOptions := certificate.clientOptions()
			clientOptions.KernelTx = testCase.kernelTx
			clientOptions.KernelRx = testCase.kernelRx
			clientConfig, err := NewClientWithOptions(ClientOptions{
				Context:        context.Background(),
				Logger:         logger.NOP(),
				Options:        clientOptions,
				KTLSCompatible: true,
			})
			require.NoError(t, err)
			_, offloaded := clientConfig.(*KTLSClientConfig)
			require.Equal(t, testCase.kernelTx || testCase.kernelRx, offloaded,
				"the kTLS wrapper must be selected exactly when one of the two flags is set")

			exchange, exchangeErr := exchangeKTLSTraffic(t, certificate, clientOptions, nil, true)
			require.NoError(t, exchangeErr)
			if testCase.wantTx {
				requireOffload(t, testCase.name, exchange.before, exchange.whileOpen, "Tx")
			} else {
				requireNoOffload(t, testCase.name, exchange.before, exchange.whileOpen, "Tx")
			}
			if testCase.wantRx {
				requireOffload(t, testCase.name, exchange.before, exchange.whileOpen, "Rx")
			} else {
				requireNoOffload(t, testCase.name, exchange.before, exchange.whileOpen, "Rx")
			}
			if testCase.kernelRx {
				syscallReader, isSyscallReader := exchange.clientConn.(interface {
					SyscallConnForRead() syscall.RawConn
				})
				require.True(t, isSyscallReader, "a client kTLS conn must expose its read fd for splice")
				require.NotNil(t, syscallReader.SyscallConnForRead(), "client RX splice must be eligible")
			}
			if testCase.kernelTx {
				syscallWriter, isSyscallWriter := exchange.clientConn.(interface {
					SyscallConnForWrite() syscall.RawConn
				})
				require.True(t, isSyscallWriter, "a client kTLS conn must expose its write fd for splice")
				require.NotNil(t, syscallWriter.SyscallConnForWrite(), "client TX splice must be eligible")
			}
			exchange.closeClient()
			exchange.releaseServer()
			waitKTLSStatsSettled(t, exchange.before)
		})
	}
}

func TestKTLSServerKernelOffload(t *testing.T) {
	certificate := newKTLSTestCertificate(t)
	tests := []struct {
		name     string
		kernelTx bool
		kernelRx bool
	}{
		{name: "tx_only", kernelTx: true},
		{name: "rx_only", kernelRx: true},
		{name: "tx_and_rx", kernelTx: true, kernelRx: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			serverOptions := certificate.serverOptions()
			serverOptions.KernelTx = testCase.kernelTx
			serverOptions.KernelRx = testCase.kernelRx
			serverConfig, err := NewServerWithOptions(ServerOptions{
				Context:        context.Background(),
				Logger:         log.NewNOPFactory().Logger(),
				Options:        *serverOptions,
				KTLSCompatible: true,
			})
			require.NoError(t, err)
			_, offloaded := serverConfig.(*KTlSServerConfig)
			require.True(t, offloaded, "the inbound kTLS wrapper must be selected for kernel_tx/kernel_rx")

			exchange, exchangeErr := exchangeKTLSTraffic(t, certificate, certificate.clientOptions(), serverOptions, true)
			require.NoError(t, exchangeErr)
			if testCase.kernelTx {
				requireOffload(t, testCase.name, exchange.before, exchange.whileOpen, "Tx")
			}
			if testCase.kernelRx {
				requireOffload(t, testCase.name, exchange.before, exchange.whileOpen, "Rx")
				syscallReader, isSyscallReader := exchange.serverConn.(interface {
					SyscallConnForRead() syscall.RawConn
				})
				require.True(t, isSyscallReader, "the server kTLS conn implements the splice-read hook")
				require.Nil(t, syscallReader.SyscallConnForRead(),
					"server-side RX splice is documented as inert and must hand back no fd for the copy engine")
			}
			exchange.closeClient()
			exchange.releaseServer()
			waitKTLSStatsSettled(t, exchange.before)
		})
	}
}

// TestKTLSEarlyApplicationDataHasNoSilentFallback exercises the known race between a peer's first
// application write and kernel-side setup. The peer can send its first TLS records in the same
// flight that finishes the handshake; those records are then already in the handshake read-ahead
// when ktls.NewConn drains it, and the drain loop can fail with
//
//	initialize kernel TLS: tls: internal error: attempted to read record with pending application data
//
// That is a real connection failure for an inbound that enables kTLS - a defect recorded by this
// batch, NOT fixed here (an A-line production fix is a separate batch). What this test pins is the
// smaller, load-bearing contract: an attempt either completes with the kernel counters moved, or
// fails explicitly. A success whose counters did not move would be a silent userspace fallback
// masquerading as kernel offload, and that is the forbidden outcome.
//
// It is opt-in because it reproduces a race rather than asserting a guarantee:
//
//	A3_4_KTLS_EARLY_DATA=1 go test -tags badlinkname -run TestKTLSEarlyApplicationDataHasNoSilentFallback ./common/tls
func TestKTLSEarlyApplicationDataHasNoSilentFallback(t *testing.T) {
	if os.Getenv(ktlsEarlyDataEnv) != "1" {
		t.Skipf("set %s=1 to exercise the early-application-data race", ktlsEarlyDataEnv)
	}
	attempts := 32
	certificate := newKTLSTestCertificate(t)
	serverOptions := certificate.serverOptions()
	serverOptions.KernelTx = true
	serverOptions.KernelRx = true
	explicitSetups := 0
	successes := 0
	for attempt := 0; attempt < attempts; attempt++ {
		exchange, exchangeErr := exchangeKTLSTraffic(t, certificate, certificate.clientOptions(), serverOptions, false)
		if exchange != nil {
			exchange.closeClient()
			exchange.releaseServer()
		}
		if exchangeErr != nil {
			if !strings.Contains(exchangeErr.Error(), "initialize kernel TLS") {
				t.Fatalf("attempt %d failed for a reason other than kernel setup: %v", attempt, exchangeErr)
			}
			if explicitSetups == 0 {
				t.Logf("first explicit kernel-setup refusal: %v", exchangeErr)
			}
			explicitSetups++
			after := readKTLSStats(t)
			require.Zero(t, after.delta(exchange.before, "TlsTxSw"),
				"attempt %d: a refused kernel setup must not have written offloaded records", attempt)
			require.Zero(t, after.delta(exchange.before, "TlsRxSw"),
				"attempt %d: a refused kernel setup must not have read offloaded records", attempt)
			continue
		}
		successes++
		require.Positive(t, exchange.whileOpen.delta(exchange.before, "TlsTxSw"),
			"attempt %d: a successful exchange must have moved the TX counter", attempt)
		require.Positive(t, exchange.whileOpen.delta(exchange.before, "TlsRxSw"),
			"attempt %d: a successful exchange must have moved the RX counter", attempt)
		waitKTLSStatsSettled(t, exchange.before)
	}
	t.Logf("attempts=%d kernel-setup-refused=%d completed=%d", attempts, explicitSetups, successes)
}
