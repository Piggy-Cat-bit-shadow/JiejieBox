package hysteria2

// A completely silent Hysteria2 server must fail the dial inside the caller's budget (audit I12).
//
// # What was missing
//
// The carrier's first-creation race is covered for the case where ONE family is silent and the
// other answers (family_blackhole_test.go). Nothing covered the case the audit named: the server
// blackholes UDP on every family, so no handshake ever completes. The concern was that such a dial
// may wait for an implicit, unbounded time and leave goroutines behind.
//
// # What the bound is, and what it is not
//
// The production contract is the caller's context: family.go deliberately "shares the caller's
// total context; no second budget is invented", and the TUN/dial paths pass a bounded context. The
// test therefore asserts the honest property - the dial fails inside that budget - and that the
// failure leaves no goroutines behind once the carrier is closed. It does NOT claim the carrier has
// an internal timeout of its own; it must not, because inventing one would cut short a slow but
// healthy handshake.

import (
	"context"
	"errors"
	"net"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	boxTLS "github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-quic/hysteria2"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// startBlackholeUDP4 binds a real UDP socket that reads and discards every datagram. It is the
// "writable but silent" server: ICMP port-unreachable must not fire, or the client would fail fast
// for the wrong reason.
func startBlackholeUDP4(t *testing.T) (address string, received *atomic.Int64, stop func()) {
	t.Helper()
	packetConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	counter := new(atomic.Int64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		buffer := make([]byte, 2048)
		for {
			if _, _, readErr := packetConn.ReadFromUDP(buffer); readErr != nil {
				return
			}
			counter.Add(1)
		}
	}()
	return packetConn.LocalAddr().String(), counter, func() {
		_ = packetConn.Close()
		<-done
	}
}

// TestABlackholedServerFailsTheDialInsideTheCallersBudget is the I12 acceptance.
func TestABlackholedServerFailsTheDialInsideTheCallersBudget(t *testing.T) {
	baselineGoroutines := runtime.NumGoroutine()
	blackholeAddress, blackholed, stopBlackhole := startBlackholeUDP4(t)
	defer stopBlackhole()

	logger := log.NewNOPFactory().NewLogger("blackhole-dial")
	clientTLS, err := boxTLS.NewClient(context.Background(), logger, "localhost", option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "localhost",
		Insecure:   true,
	})
	require.NoError(t, err)

	newClient := func(family int) (*hysteria2.Client, error) {
		return hysteria2.NewClient(hysteria2.ClientOptions{
			Context:       context.Background(),
			Dialer:        fixedFamilyDialer{network: "udp4", address: blackholeAddress},
			Logger:        logger,
			ServerAddress: M.ParseSocksaddr("server.test:443"),
			Password:      hysteriaCarrierPassword,
			TLSConfig:     clientTLS,
		})
	}
	primary, err := newClient(1)
	require.NoError(t, err)
	carrier := newFamilyCarrier(newClient)
	carrier.families = 1
	carrier.clients[0] = primary
	t.Cleanup(func() { _ = carrier.CloseWithError(net.ErrClosed) })

	const callerBudget = 1500 * time.Millisecond
	dialContext, cancelDial := context.WithTimeout(context.Background(), callerBudget)
	defer cancelDial()
	startedAt := time.Now()
	_, err = carrier.DialConn(dialContext, M.ParseSocksaddr("echo.test:443"))
	elapsed := time.Since(startedAt)
	require.Error(t, err, "a server that never answers must not produce a session")
	require.LessOrEqual(t, elapsed, 3*time.Second,
		"the dial took %s, beyond any reasonable multiple of the caller's %s budget", elapsed, callerBudget)
	t.Logf("blackholed dial failed after %s with %v", elapsed, err)

	require.Eventually(t, func() bool { return blackholed.Load() > 0 }, 2*time.Second, 10*time.Millisecond,
		"the fixture must have written QUIC Initials at the silent socket, or the failure was not a blackhole")

	// Shutdown must release every goroutine the failed creation left: a failed first-creation may
	// have started an offer under the client lifetime (see family.go's no-winner branch).
	require.NoError(t, carrier.CloseWithError(os.ErrClosed))
	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+3
	}, 5*time.Second, 50*time.Millisecond,
		"the failed dial left goroutines behind (baseline %d, now %d)", baselineGoroutines, runtime.NumGoroutine())

	// The failure is the caller's, not a silent single-family success: the error must be readable.
	require.False(t, errors.Is(err, os.ErrClosed))
}
