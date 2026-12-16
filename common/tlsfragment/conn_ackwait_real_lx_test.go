package tf

// R1-03, second pass: what the REAL socket path can and cannot prove here.
//
// The wrapper has to tell three end causes apart - our per-write budget, the caller's context, and Close -
// and the round-08 review rejected the earlier tests because they injected ctx.Err() through the ackWaitFn
// seam. This file takes the other route as far as the environment allows:
//
//   * TestTheRealSocketAckWaitReturns proves production writeAndWaitAck really runs against a kernel socket
//     and that a completed exchange passes through the wrapper untouched.
//   * TestTheRealSocketWriteFailureIsReported proves a closed socket surfaces as a write error rather than
//     being masked by the budget.
//
// The remaining three cases (budget expiry, caller cancellation and Close WHILE the wait is polling) need a
// peer that stops acknowledging. This file could not produce one on Windows, but Linux can: the netfilter
// rule in conn_ackwait_hold_linux_test.go drops the peer's ACK segments inside a user+network namespace
// (unshare -Urn grants CAP_NET_ADMIN without root), so the write still succeeds and TCP_INFO keeps
// Unacked > 0 until each exit is driven on a real socket. The seam-level tests remain the deterministic
// cross-check, not the substitute.

import (
	"context"
	"net"
	"testing"
	"time"
)

func ackWaitLoopback(t *testing.T) (*Conn, *net.TCPConn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		// Echo, so the kernel acknowledges normally and the wait loop can finish.
		buffer := make([]byte, 32<<10)
		for {
			if _, readErr := conn.Read(buffer); readErr != nil {
				conn.Close()
				return
			}
		}
	}()

	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	tcpConn := client.(*net.TCPConn)
	t.Cleanup(func() { client.Close() })

	conn, err := NewConn(tcpConn, context.Background(), legacyCombinedFragmentMethod, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn, tcpConn
}

// TestTheRealSocketAckWaitReturns is the end-to-end proof that the production writer works: real socket,
// real TCP_INFO polling, nil error, well inside the budget.
func TestTheRealSocketAckWaitReturns(t *testing.T) {
	previous := ackWaitBudgetLx
	ackWaitBudgetLx = 5 * time.Second
	t.Cleanup(func() { ackWaitBudgetLx = previous })

	conn, _ := ackWaitLoopback(t)

	start := time.Now()
	err := conn.writeAndWaitAckLx(make([]byte, 16<<10))
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("a completed write on a normal socket must pass through the wrapper, got %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("the wait took %s on an acknowledging peer", elapsed)
	}
}

// TestTheRealSocketWriteFailureIsReported: a socket that is already closed fails the Write, and the budget
// must not turn that into a completed fragment.
func TestTheRealSocketWriteFailureIsReported(t *testing.T) {
	conn, tcpConn := ackWaitLoopback(t)
	_ = tcpConn.Close()

	err := conn.writeAndWaitAckLx(make([]byte, 1024))
	if err == nil {
		t.Fatal("a write on a closed socket must be reported, not masked by the budget")
	}
}
