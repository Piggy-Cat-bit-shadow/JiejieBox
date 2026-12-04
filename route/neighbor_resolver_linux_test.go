//go:build linux

package route

// A netlink receive overrun (ENOBUFS) means the kernel dropped neighbor updates for this socket.
// The dropped messages are gone: neither the increment nor the delete will ever be delivered, so the
// cached table stays wrong until a FULL read replaces it. The pre-fix Receive loop treated every error
// the same - warning and continuing - and the only full read happened once, in Start. A device that
// overran its neighbor socket once therefore answered MAC and hostname lookups from a table that
// never converged again.
//
// These tests drive the recovery through the production loop with a scripted subscription socket: an
// overrun must cause the full read, a storm of overruns must be debounced to one read, the debounce
// must reopen, and any other error must keep the old log-only behaviour.

import (
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mdlayher/netlink"
	"github.com/sagernet/sing/common/logger"
	"golang.org/x/sys/unix"

	"github.com/stretchr/testify/require"
)

// scriptedReceive is one scripted answer from the subscription socket.
type scriptedReceive struct {
	messages []netlink.Message
	err      error
}

// scriptedNeighborConnection answers from a script, then behaves like a socket with nothing to read
// until the test releases it.
type scriptedNeighborConnection struct {
	access   sync.Mutex
	answers  []scriptedReceive
	received atomic.Int32
	blocked  chan struct{}
	closed   atomic.Bool
}

func newScriptedNeighborConnection(answers ...scriptedReceive) *scriptedNeighborConnection {
	return &scriptedNeighborConnection{answers: answers, blocked: make(chan struct{})}
}

func (c *scriptedNeighborConnection) SetReadDeadline(time.Time) error { return nil }

func (c *scriptedNeighborConnection) Receive() ([]netlink.Message, error) {
	c.received.Add(1)
	c.access.Lock()
	if len(c.answers) > 0 {
		answer := c.answers[0]
		c.answers = c.answers[1:]
		c.access.Unlock()
		return answer.messages, answer.err
	}
	c.access.Unlock()
	// The script is exhausted. Block so the loop is parked exactly where the production loop would be
	// waiting for the next neighbor update; the test releases it during teardown and the read then
	// reports a deadline, which the loop already knows to continue on.
	<-c.blocked
	return nil, neighborReadTimeout{}
}

func (c *scriptedNeighborConnection) Close() error {
	c.closed.Store(true)
	return nil
}

// neighborReadTimeout is the net.Error the released socket reports.
type neighborReadTimeout struct{}

func (neighborReadTimeout) Error() string   { return "i/o timeout" }
func (neighborReadTimeout) Timeout() bool   { return true }
func (neighborReadTimeout) Temporary() bool { return true }

// newScriptedNeighborResolver wires a resolver to the scripted socket and to a counted full read.
func newScriptedNeighborResolver(t *testing.T, connection *scriptedNeighborConnection, cache, reloaded map[netip.Addr]net.HardwareAddr, listCalls *atomic.Int32) *neighborResolver {
	t.Helper()
	return &neighborResolver{
		logger:          logger.NOP(),
		neighborIPToMAC: cache,
		done:            make(chan struct{}),
		dialNeighborUpdates: func() (neighborUpdateConnection, error) {
			return connection, nil
		},
		listNeighborTable: func() (map[netip.Addr]net.HardwareAddr, error) {
			listCalls.Add(1)
			return reloaded, nil
		},
	}
}

// runNeighborSubscription starts the production subscription loop and returns a join for its exit.
func runNeighborSubscription(t *testing.T, resolver *neighborResolver, connection *scriptedNeighborConnection) <-chan struct{} {
	t.Helper()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		resolver.subscribeNeighborUpdates()
	}()
	t.Cleanup(func() {
		select {
		case <-resolver.done:
		default:
			close(resolver.done)
		}
		select {
		case <-connection.blocked:
		default:
			close(connection.blocked)
		}
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Error("the neighbor subscription loop did not stop after the resolver was closed")
		}
	})
	return finished
}

// TestNetlinkOverrunRestoresTheNeighborTable is the reproduction.
func TestNetlinkOverrunRestoresTheNeighborTable(t *testing.T) {
	lostAddress := netip.MustParseAddr("192.0.2.44")
	lostMAC := net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x44}
	staleAddress := netip.MustParseAddr("192.0.2.99")
	staleMAC := net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x99}

	var listCalls atomic.Int32
	connection := newScriptedNeighborConnection(
		scriptedReceive{err: unix.ENOBUFS},
		// A second overrun inside the debounce window: it must NOT buy a second full read.
		scriptedReceive{err: unix.ENOBUFS},
	)
	// The cache is stale in both directions: the neighbor that was dropped is absent, and an entry the
	// device removed while messages were being dropped is still present. One full read must fix both,
	// which is why the recovery REPLACES the map instead of merging into it.
	resolver := newScriptedNeighborResolver(t, connection,
		map[netip.Addr]net.HardwareAddr{staleAddress: staleMAC},
		map[netip.Addr]net.HardwareAddr{lostAddress: lostMAC},
		&listCalls,
	)
	resolver.overrunReloadInterval = time.Hour
	runNeighborSubscription(t, resolver, connection)

	require.Eventually(t, func() bool {
		_, found := resolver.LookupMAC(lostAddress)
		return found
	}, 5*time.Second, 5*time.Millisecond,
		"a netlink receive overrun did not restore the neighbor table: the update that was dropped is "+
			"never delivered again, so the table stays stale for the life of the process")

	_, staleFound := resolver.LookupMAC(staleAddress)
	require.False(t, staleFound,
		"the recovery merged into the cached table instead of replacing it: an entry deleted while "+
			"messages were being dropped is kept forever")

	// Join on the second overrun having been PROCESSED, not merely received: the third read starts
	// only after the second error has gone through the debounce decision.
	require.Eventually(t, func() bool {
		return connection.received.Load() >= 3
	}, 5*time.Second, 5*time.Millisecond, "the second overrun was never processed")
	require.EqualValues(t, 1, listCalls.Load(),
		"two overruns inside the debounce window caused %d full neighbor-table reads: a churn storm "+
			"would become a dump storm against the kernel that is already dropping messages", listCalls.Load())
}

// TestNetlinkOverrunReloadDebounceReopens proves the debounce is a rate limit, not a one-shot latch:
// a later overrun must reload again, or the table would only ever be repaired once.
func TestNetlinkOverrunReloadDebounceReopens(t *testing.T) {
	var listCalls atomic.Int32
	connection := newScriptedNeighborConnection(
		scriptedReceive{err: unix.ENOBUFS},
		scriptedReceive{err: unix.ENOBUFS},
	)
	resolver := newScriptedNeighborResolver(t, connection,
		map[netip.Addr]net.HardwareAddr{},
		map[netip.Addr]net.HardwareAddr{},
		&listCalls,
	)
	resolver.overrunReloadInterval = time.Nanosecond
	runNeighborSubscription(t, resolver, connection)

	require.Eventually(t, func() bool {
		return listCalls.Load() >= 2
	}, 5*time.Second, 5*time.Millisecond,
		"the second overrun did not reload after the debounce interval had elapsed")
}

// TestNetlinkReceiveErrorsThatAreNotOverrunsOnlyLog is the reverse assertion: an ordinary read error
// keeps the previous behaviour. It must not read the table (which would hide the fault behind a
// successful dump) and must leave the cache untouched.
func TestNetlinkReceiveErrorsThatAreNotOverrunsOnlyLog(t *testing.T) {
	cachedAddress := netip.MustParseAddr("192.0.2.55")
	cachedMAC := net.HardwareAddr{0x02, 0x00, 0x00, 0x00, 0x00, 0x55}
	reloadedAddress := netip.MustParseAddr("192.0.2.66")

	var listCalls atomic.Int32
	connection := newScriptedNeighborConnection(scriptedReceive{err: errors.New("netlink socket failed")})
	resolver := newScriptedNeighborResolver(t, connection,
		map[netip.Addr]net.HardwareAddr{cachedAddress: cachedMAC},
		map[netip.Addr]net.HardwareAddr{reloadedAddress: cachedMAC},
		&listCalls,
	)
	recorder := newRecordingLogger()
	resolver.logger = recorder
	runNeighborSubscription(t, resolver, connection)

	require.Eventually(t, func() bool {
		for _, warning := range recorder.warnings() {
			if strings.Contains(warning, "receive neighbor update") {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond,
		"an ordinary netlink read error was not logged")

	require.EqualValues(t, 0, listCalls.Load(),
		"an error that is not a dropped-message overrun triggered a full neighbor-table read: the "+
			"fault is then masked by a successful dump that repairs nothing")
	_, cachedFound := resolver.LookupMAC(cachedAddress)
	require.True(t, cachedFound, "the cache was modified by an error that did not drop any update")
	_, reloadedFound := resolver.LookupMAC(reloadedAddress)
	require.False(t, reloadedFound, "the table was replaced by a read that must not have happened")
}
