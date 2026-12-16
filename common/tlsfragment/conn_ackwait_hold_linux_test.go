//go:build linux

package tf

// R1-03, final pass: hold a real kernel ACK and drive all three exits of the wait on real sockets.
//
// # Why the earlier pass stopped
//
// conn_ackwait_real_lx_test.go proved the pass-through and the write-failure cases on a real socket and
// recorded the remaining three (budget expiry, caller cancellation, and Close WHILE the wait is polling)
// as BLOCKED_BY_ENVIRONMENT: filling the peer's receive window blocks in conn.Write instead of entering
// the wait, and holding a window shut needs packet filtering the host did not appear to provide. The
// second half of that sentence is not true: on this host a user+network namespace (unshare -Urn) grants
// CAP_NET_ADMIN without root, so netfilter can drop exactly the peer's ACK segments on loopback.
//
// # The mechanism, and why it is not "looks like"
//
// The peer is a real loopback listener whose application never reads and never closes. Its kernel
// acknowledges the payload normally, but an INPUT rule drops every segment whose SOURCE PORT is the
// listener's - which is the source port of every ACK the peer sends. The payload is small (8 KiB) and
// the send buffer is far larger, so conn.Write copies and returns rather than blocking; the bytes go out;
// TCP_INFO reports Unacked > 0 because the ACK never arrives. That is the held ACK, and each assertion
// below is anchored to something observable:
//
//   - the write succeeds and the call lasts the budget, so the time is spent AFTER the write;
//   - TCP_INFO.Unacked stays > 0 for every sample taken outside the wait across the whole budget, so
//     the poll loop cannot have exited through its Unacked == 0 branch;
//   - removing the rule makes the retransmission's ACK arrive and the SAME wait returns at once, well
//     before the budget - so the wait is driven by the ACK, not by a timer;
//   - after the budget the bytes are still unacknowledged, and once the rule is gone the peer's ACK
//     clears them, so the data really reached the peer's kernel and only the ACK was withheld.
//
// # Privileges and how to run
//
// Dropping the ACK needs CAP_NET_ADMIN. Run as root, or inside a disposable network namespace:
//
//	unshare -Urn bash -c 'ip link set lo up; TF_REQUIRE_ACK_HOLD=1 \
//	    go test -race -v -run TestTheRealSocket ./common/tlsfragment/'
//
// Without that privilege these tests skip with the reason, unless TF_REQUIRE_ACK_HOLD is set, in which
// case they FAIL: a skipped test is not evidence and must never be read as one.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	// ackHoldRequiredEnv turns "the privilege is missing, skip" into a failure. The evidence runs set
	// it, so a silent skip cannot be mistaken for a pass.
	ackHoldRequiredEnv = "TF_REQUIRE_ACK_HOLD"
	ackHoldPayloadSize = 8 << 10
)

// requireAckHold refuses to run without the ability to drop the peer's ACKs, loudly when the caller
// demanded evidence.
func requireAckHold(t *testing.T) {
	t.Helper()
	required := os.Getenv(ackHoldRequiredEnv) != ""
	refuse := func(format string, args ...any) {
		t.Helper()
		reason := fmt.Sprintf(format, args...)
		if required {
			t.Fatalf("%s=1 but the real ACK hold is unavailable: %s", ackHoldRequiredEnv, reason)
			return
		}
		t.Skipf("the real ACK hold is unavailable: %s", reason)
	}
	if _, err := exec.LookPath("iptables"); err != nil {
		refuse("iptables is not installed: %v", err)
		return
	}
	if output, err := exec.Command("iptables", "-S", "INPUT").CombinedOutput(); err != nil {
		refuse("cannot manage netfilter (euid=%d): %v: %s", os.Geteuid(), err, strings.TrimSpace(string(output)))
		return
	}
}

// ackDrop is one live netfilter rule: DROP every segment whose source port is the peer's port, i.e.
// every ACK and window update the peer sends back.
type ackDrop struct {
	t         *testing.T
	port      int
	installed bool
}

func dropPeerAcks(t *testing.T, port int) *ackDrop {
	t.Helper()
	drop := &ackDrop{t: t, port: port}
	drop.install()
	t.Cleanup(drop.remove)
	return drop
}

func (d *ackDrop) command(verb string) *exec.Cmd {
	return exec.Command("iptables", verb, "INPUT", "-p", "tcp", "--sport", strconv.Itoa(d.port), "-j", "DROP")
}

func (d *ackDrop) install() {
	d.t.Helper()
	command := d.command("-I")
	if output, err := command.CombinedOutput(); err != nil {
		d.t.Fatalf("drop the peer's ACKs (port %d): %v: %s", d.port, err, strings.TrimSpace(string(output)))
	}
	d.installed = true
	d.t.Logf("ACK hold installed: %s", strings.Join(command.Args, " "))
}

// remove is idempotent: the tests call it early to prove causality, and Cleanup calls it again.
func (d *ackDrop) remove() {
	if !d.installed {
		return
	}
	d.installed = false
	command := d.command("-D")
	if output, err := command.CombinedOutput(); err != nil {
		d.t.Errorf("release the peer's ACKs (port %d): %v: %s", d.port, err, strings.TrimSpace(string(output)))
		return
	}
	d.t.Logf("ACK hold released: unacked bytes can now be acknowledged on port %d", d.port)
}

// heldPeer builds a real loopback TCP pair whose peer never reads and never closes, and returns the
// listener port - the source port of every ACK the peer's kernel sends - plus a Conn over the client.
func heldPeer(t *testing.T, ctx context.Context) (*Conn, *net.TCPConn, int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port

	accepted := make(chan net.Conn, 1)
	go func() {
		peer, acceptErr := listener.Accept()
		if acceptErr == nil {
			accepted <- peer
		}
	}()

	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial the loopback peer: %v", err)
	}
	tcpConn, ok := client.(*net.TCPConn)
	if !ok {
		t.Fatalf("loopback client is %T, not *net.TCPConn", client)
	}
	t.Cleanup(func() { _ = tcpConn.Close() })

	var peer net.Conn
	select {
	case peer = <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the loopback listener never accepted the connection")
	}
	t.Cleanup(func() { _ = peer.Close() })

	conn, err := NewConn(tcpConn, ctx, legacyCombinedFragmentMethod, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	return conn, tcpConn, port
}

func queryTCPInfo(conn *net.TCPConn) (unix.TCPInfo, error) {
	var info unix.TCPInfo
	raw, err := conn.SyscallConn()
	if err != nil {
		return info, err
	}
	var queryErr error
	controlErr := raw.Control(func(fd uintptr) {
		// x/sys returns a pointer here, so copy it under the Control callback.
		queried, err := unix.GetsockoptTCPInfo(int(fd), unix.IPPROTO_TCP, unix.TCP_INFO)
		queryErr = err
		if queried != nil {
			info = *queried
		}
	})
	if controlErr != nil {
		return info, controlErr
	}
	return info, queryErr
}

func socketSendBuffer(conn *net.TCPConn) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var size int
	var queryErr error
	controlErr := raw.Control(func(fd uintptr) {
		size, queryErr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_SNDBUF)
	})
	if controlErr != nil {
		return 0, controlErr
	}
	return size, queryErr
}

// waitForHeldAck polls the kernel until it reports unacknowledged bytes for the write already in
// flight, and returns that observation. It is the test's own view of the state the production loop
// reads, not an extra hook into it.
func waitForHeldAck(t *testing.T, conn *net.TCPConn, deadline time.Time) unix.TCPInfo {
	t.Helper()
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		info, err := queryTCPInfo(conn)
		if err != nil {
			lastErr = err
		} else if info.Unacked > 0 {
			return info
		}
		if time.Now().After(deadline) {
			t.Fatalf("the kernel never reported an unacknowledged byte, so there was no ACK to wait for (last query error: %v)", lastErr)
		}
		<-ticker.C
	}
}

// waitForUnackedCleared proves the data really reached the peer's kernel: once the rule is gone, the
// next retransmission is acknowledged and Unacked falls to zero.
func waitForUnackedCleared(t *testing.T, conn *net.TCPConn, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var last unix.TCPInfo
	var lastErr error
	for {
		info, err := queryTCPInfo(conn)
		if err != nil {
			lastErr = err
		} else {
			last = info
			if info.Unacked == 0 {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the ACK hold was released but unacked never cleared within %s (last unacked=%d, last error=%v)", within, last.Unacked, lastErr)
		}
		<-ticker.C
	}
}

// TestTheRealSocketAckWaitBudgetExpiresOnAHeldAck is exit one: the fragment is written and the kernel
// ACK never arrives, so the wait must end at the per-write budget and report success (the bytes went
// out; the caller continues by its own deadline), after having polled a real Unacked > 0 the whole time.
func TestTheRealSocketAckWaitBudgetExpiresOnAHeldAck(t *testing.T) {
	requireAckHold(t)

	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 500 * time.Millisecond
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	conn, tcpConn, port := heldPeer(t, context.Background())
	if baseline, err := queryTCPInfo(tcpConn); err != nil || baseline.Unacked != 0 {
		t.Fatalf("before the write there is nothing to acknowledge: unacked=%d err=%v", baseline.Unacked, err)
	}
	// The previous investigation's trap: a payload larger than the send buffer blocks inside conn.Write
	// instead of entering the wait. Measure that the payload fits, so "the time was spent waiting" is not
	// an assumption about scheduling.
	sendBuffer, err := socketSendBuffer(tcpConn)
	if err != nil {
		t.Fatalf("SO_SNDBUF: %v", err)
	}
	if ackHoldPayloadSize > sendBuffer {
		t.Fatalf("payload %d does not fit the %d-byte send buffer; conn.Write could block instead of entering the ACK wait", ackHoldPayloadSize, sendBuffer)
	}
	t.Logf("send buffer %d bytes, payload %d: the write fits and returns without blocking", sendBuffer, ackHoldPayloadSize)
	drop := dropPeerAcks(t, port)

	start := time.Now()
	result := make(chan error, 1)
	go func() { result <- conn.writeAndWaitAckLx(make([]byte, ackHoldPayloadSize)) }()

	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	var samples, held, heldLate, warmupSamples, warmupHeld int
	var lastUnacked uint32
	nextMilestone := 100 * time.Millisecond
	for {
		select {
		case err := <-result:
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("the fragment was written and only the ACK wait was abandoned; that is success, got %v", err)
			}
			if elapsed < ackWaitBudgetLx-30*time.Millisecond {
				t.Fatalf("the wait ended after %s, before its %s budget: it did not wait for the ACK", elapsed, ackWaitBudgetLx)
			}
			if elapsed > ackWaitBudgetLx+2*time.Second {
				t.Fatalf("the wait took %s, far past the %s budget", elapsed, ackWaitBudgetLx)
			}
			if samples < 20 {
				t.Fatalf("only %d TCP_INFO samples were taken while the wait was running", samples)
			}
			if warmupSamples < 10 {
				t.Fatalf("only %d TCP_INFO samples were taken after the 50ms warm-up", warmupSamples)
			}
			if warmupHeld != warmupSamples {
				t.Fatalf("only %d of %d post-warm-up samples reported unacknowledged bytes: the ACK hold was not continuous", warmupHeld, warmupSamples)
			}
			if heldLate < 20 {
				t.Fatalf("only %d samples in the second half of the budget reported unacknowledged bytes", heldLate)
			}
			t.Logf("budget=%s elapsed=%s payload=%d samples=%d held=%d post-warmup=%d/%d second-half=%d last_unacked=%d",
				ackWaitBudgetLx, elapsed, ackHoldPayloadSize, samples, held, warmupHeld, warmupSamples, heldLate, lastUnacked)

			// The bytes are still on the wire, unacknowledged: the budget ended the wait, not the ACK.
			if after, err := queryTCPInfo(tcpConn); err != nil || after.Unacked == 0 {
				t.Fatalf("after the budget the segment must still be unacknowledged: unacked=%d err=%v", after.Unacked, err)
			}
			drop.remove()
			waitForUnackedCleared(t, tcpConn, 5*time.Second)
			t.Logf("after releasing the hold the peer's ACK cleared the outstanding bytes, so the payload had been sent all along")
			return
		case <-ticker.C:
			if time.Since(start) > ackWaitBudgetLx+5*time.Second {
				t.Fatal("the ACK wait never returned")
			}
			info, err := queryTCPInfo(tcpConn)
			if err != nil {
				continue
			}
			since := time.Since(start)
			samples++
			lastUnacked = info.Unacked
			if info.Unacked > 0 {
				held++
			}
			if since > 50*time.Millisecond {
				warmupSamples++
				if info.Unacked > 0 {
					warmupHeld++
				}
			}
			if since > ackWaitBudgetLx/2 && info.Unacked > 0 {
				heldLate++
			}
			if since >= nextMilestone {
				t.Logf("t=%s tcp_info.unacked=%d", since.Round(time.Millisecond), info.Unacked)
				nextMilestone += 100 * time.Millisecond
			}
		}
	}
}

// TestTheRealSocketHeldAckWaitEndsWhenTheAckArrives is the mechanism's own control: the SAME wait,
// with the same held ACK, returns as soon as the rule is removed and the retransmission is
// acknowledged - far inside the budget. A sleep dressed as a wait cannot do that.
func TestTheRealSocketHeldAckWaitEndsWhenTheAckArrives(t *testing.T) {
	requireAckHold(t)

	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 6 * time.Second
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	conn, tcpConn, port := heldPeer(t, context.Background())
	drop := dropPeerAcks(t, port)

	start := time.Now()
	result := make(chan error, 1)
	go func() { result <- conn.writeAndWaitAckLx(make([]byte, ackHoldPayloadSize)) }()

	held := waitForHeldAck(t, tcpConn, start.Add(2*time.Second))
	t.Logf("t=%s held ACK observed: tcp_info.unacked=%d", time.Since(start).Round(time.Millisecond), held.Unacked)
	if heldAt := time.Since(start); heldAt > time.Second {
		t.Fatalf("the held ACK appeared only after %s; the write was supposed to complete immediately", heldAt)
	}

	releasedAt := time.Now()
	drop.remove()
	select {
	case err := <-result:
		total := time.Since(start)
		noticed := time.Since(releasedAt)
		if err != nil {
			t.Fatalf("the write succeeded and the ACK arrived; the wait must report success, got %v", err)
		}
		if total >= ackWaitBudgetLx {
			t.Fatalf("the wait ended after %s, at its budget, instead of when the ACK arrived", total)
		}
		if noticed > 3*time.Second {
			t.Fatalf("the ACK was delivered but the wait took %s to notice it", noticed)
		}
		if final, err := queryTCPInfo(tcpConn); err != nil || final.Unacked != 0 {
			t.Fatalf("after the wait the kernel must have no unacknowledged bytes: unacked=%d err=%v", final.Unacked, err)
		}
		t.Logf("ACK delivered at t=%s: the wait returned %s later, well inside its %s budget", total.Round(time.Millisecond), noticed.Round(time.Millisecond), ackWaitBudgetLx)
	case <-time.After(5 * time.Second):
		t.Fatal("the ACK hold was released but the wait never returned")
	}
}

// TestTheRealSocketCallerCancellationEndsAHeldAckWait is exit two: with the ACK held and the ACK wait
// polling, cancelling the request context must end the wait immediately and surface the caller's error.
func TestTheRealSocketCallerCancellationEndsAHeldAckWait(t *testing.T) {
	requireAckHold(t)

	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 5 * time.Second
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	callerContext, cancelCaller := context.WithCancel(context.Background())
	t.Cleanup(cancelCaller)
	conn, tcpConn, port := heldPeer(t, callerContext)
	dropPeerAcks(t, port)

	start := time.Now()
	result := make(chan error, 1)
	go func() { result <- conn.writeAndWaitAckLx(make([]byte, ackHoldPayloadSize)) }()

	held := waitForHeldAck(t, tcpConn, start.Add(2*time.Second))
	t.Logf("t=%s held ACK observed: tcp_info.unacked=%d", time.Since(start).Round(time.Millisecond), held.Unacked)
	if heldAt := time.Since(start); heldAt > time.Second {
		t.Fatalf("the hold was only observed after %s, not promptly after the write", heldAt)
	}

	canceledAt := time.Now()
	cancelCaller()
	select {
	case err := <-result:
		noticed := time.Since(canceledAt)
		total := time.Since(start)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("the caller's cancellation must surface as context.Canceled, got %v", err)
		}
		if noticed > 2*time.Second {
			t.Fatalf("the wait took %s to notice the caller's cancellation", noticed)
		}
		if total >= ackWaitBudgetLx {
			t.Fatalf("the wait ended at %s, i.e. at its budget rather than at the caller's cancellation", total)
		}
		t.Logf("caller cancelled at t=%s: the wait returned %s later, well inside its %s budget", total.Round(time.Microsecond), noticed.Round(time.Microsecond), ackWaitBudgetLx)
	case <-time.After(3 * time.Second):
		t.Fatal("the ACK wait ignored the caller's context cancellation")
	}
}

// TestTheRealSocketCloseEndsAHeldAckWait is exit three: Close must end the pending wait before it
// closes the socket, so the polling loop does not hold the descriptor and the write reports a closed
// connection instead of running to the budget.
func TestTheRealSocketCloseEndsAHeldAckWait(t *testing.T) {
	requireAckHold(t)

	previousBudget := ackWaitBudgetLx
	ackWaitBudgetLx = 5 * time.Second
	t.Cleanup(func() { ackWaitBudgetLx = previousBudget })

	conn, tcpConn, port := heldPeer(t, context.Background())
	dropPeerAcks(t, port)

	start := time.Now()
	result := make(chan error, 1)
	go func() { result <- conn.writeAndWaitAckLx(make([]byte, ackHoldPayloadSize)) }()

	held := waitForHeldAck(t, tcpConn, start.Add(2*time.Second))
	t.Logf("t=%s held ACK observed: tcp_info.unacked=%d", time.Since(start).Round(time.Millisecond), held.Unacked)
	if heldAt := time.Since(start); heldAt > time.Second {
		t.Fatalf("the hold was only observed after %s, not promptly after the write", heldAt)
	}

	closedAt := time.Now()
	closeResult := make(chan error, 1)
	go func() { closeResult <- conn.Close() }()
	select {
	case err := <-closeResult:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close blocked behind the pending ACK wait")
	}

	select {
	case err := <-result:
		noticed := time.Since(closedAt)
		total := time.Since(start)
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("a wait ended by Close must surface net.ErrClosed, got %v", err)
		}
		if noticed > 2*time.Second {
			t.Fatalf("the wait took %s to notice Close", noticed)
		}
		if total >= ackWaitBudgetLx {
			t.Fatalf("the wait ended at %s, i.e. at its budget rather than at Close", total)
		}
		t.Logf("Close at t=%s: the wait returned %s later, well inside its %s budget", total.Round(time.Microsecond), noticed.Round(time.Microsecond), ackWaitBudgetLx)
	case <-time.After(2 * time.Second):
		t.Fatal("Write stayed blocked after Close")
	}
}
