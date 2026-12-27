package transport

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/dialer"
	C "github.com/sagernet/sing-box/constant"
	boxDNS "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

func r216Loopback(t *testing.T) net.PacketConn {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func r216Transport(t *testing.T, conn net.PacketConn, tag string) *UDPTransport {
	t.Helper()
	transportDialer, err := dialer.NewDefault(context.Background(), option.DialerOptions{})
	require.NoError(t, err)
	transport := NewUDPRaw(
		log.NewNOPFactory().Logger(),
		boxDNS.NewTransportAdapter(C.DNSTypeUDP, tag, nil),
		transportDialer,
		M.SocksaddrFromNet(conn.LocalAddr()),
	)
	t.Cleanup(func() { _ = transport.Close() })
	return transport
}

func r216Question(name string) *mDNS.Msg {
	message := new(mDNS.Msg)
	message.SetQuestion(name, mDNS.TypeA)
	message.RecursionDesired = true
	return message
}

func r216Reply(conn net.PacketConn, request *mDNS.Msg, remote net.Addr, address string) {
	response := new(mDNS.Msg)
	response.SetReply(request)
	response.Answer = []mDNS.RR{&mDNS.A{
		Hdr: mDNS.RR_Header{Name: request.Question[0].Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
		A:   net.ParseIP(address).To4(),
	}}
	raw, err := response.Pack()
	if err == nil {
		_, _ = conn.WriteTo(raw, remote)
	}
}

// A lost first datagram must be retransmitted inside the request's existing
// deadline. An answered query calls its callback once and schedules no later send.
func TestR216UDPAsyncLostFirstDatagramRetriedOnce(t *testing.T) {
	conn := r216Loopback(t)
	sent := make(chan int, 8)
	var count atomic.Int32
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, remote, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			request := new(mDNS.Msg)
			if request.Unpack(buffer[:n]) != nil {
				continue
			}
			current := count.Add(1)
			sent <- int(current)
			if current > 1 {
				r216Reply(conn, request, remote, "192.0.2.2")
			}
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-async-loss")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	started := time.Now()
	type outcome struct {
		response *mDNS.Msg
		err      error
	}
	result := make(chan outcome, 2)
	var callbacks atomic.Int32
	transport.ExchangeAsync(ctx, r216Question("r216-async.example."), func(response *mDNS.Msg, err error) {
		callbacks.Add(1)
		result <- outcome{response: response, err: err}
	})
	select {
	case got := <-result:
		require.NoError(t, got.err)
		require.Len(t, got.response.Answer, 1)
		require.Equal(t, "192.0.2.2", got.response.Answer[0].(*mDNS.A).A.String())
	case <-time.After(3500 * time.Millisecond):
		t.Fatal("retransmitted UDP query was not answered")
	}
	require.GreaterOrEqual(t, time.Since(started), 900*time.Millisecond)
	require.Equal(t, int32(2), count.Load())
	// No third attempt at the next backoff and no second callback.
	if remaining := 3200*time.Millisecond - time.Since(started); remaining > 0 {
		time.Sleep(remaining)
	}
	require.Equal(t, int32(2), count.Load())
	require.Equal(t, int32(1), callbacks.Load())
	select {
	case <-result:
		t.Fatal("UDP exchange callback ran more than once")
	default:
	}
}

// A late answer for the retired attempt goes to the old socket. The retry uses
// a new socket, and only its answer is accepted.
func TestR216UDPLateReplyForRetiredAttemptIgnored(t *testing.T) {
	conn := r216Loopback(t)
	ports := make(chan string, 4)
	var count atomic.Int32
	go func() {
		buffer := make([]byte, 4096)
		var first net.Addr
		for {
			n, remote, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			request := new(mDNS.Msg)
			if request.Unpack(buffer[:n]) != nil {
				continue
			}
			switch count.Add(1) {
			case 1:
				first = remote
				ports <- remote.String()
			case 2:
				ports <- remote.String()
				r216Reply(conn, request, first, "192.0.2.66")
				r216Reply(conn, request, remote, "192.0.2.7")
			}
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-late-reply")
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	response, err := transport.Exchange(ctx, r216Question("r216-late.example."))
	require.NoError(t, err)
	require.Len(t, response.Answer, 1)
	require.Equal(t, "192.0.2.7", response.Answer[0].(*mDNS.A).A.String())
	require.Equal(t, int32(2), count.Load())
	require.NotEqual(t, <-ports, <-ports, "a timed-out attempt's socket must not be reused")
}

// Reset closes the old socket under the pending send. The single request
// resends on a new socket and completes without a caller retry.
func TestR216UDPResetDuringRequestResendsOnFreshSocket(t *testing.T) {
	conn := r216Loopback(t)
	first := make(chan net.Addr, 1)
	ports := make(chan string, 2)
	var count atomic.Int32
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, remote, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			request := new(mDNS.Msg)
			if request.Unpack(buffer[:n]) != nil {
				continue
			}
			if count.Add(1) == 1 {
				first <- remote
				ports <- remote.String()
				continue
			}
			ports <- remote.String()
			r216Reply(conn, request, remote, "192.0.2.8")
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-reset")
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		response, err := transport.Exchange(ctx, r216Question("r216-reset.example."))
		if err == nil {
			if len(response.Answer) != 1 || response.Answer[0].(*mDNS.A).A.String() != "192.0.2.8" {
				err = errors.New("unexpected reset retry answer")
			}
		}
		result <- err
	}()
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatal("first UDP datagram was not sent")
	}
	transport.Reset()
	select {
	case err := <-result:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("reset request did not finish after the resend")
	}
	require.Equal(t, int32(2), count.Load())
	require.NotEqual(t, <-ports, <-ports)
}

// Cancellation owns the same completion as success and failure: no retry is
// scheduled once the parent request is cancelled.
func TestR216UDPCancelDuringRequestDoesNotRetry(t *testing.T) {
	conn := r216Loopback(t)
	first := make(chan struct{}, 1)
	var count atomic.Int32
	go func() {
		buffer := make([]byte, 4096)
		for {
			if _, _, err := conn.ReadFrom(buffer); err != nil {
				return
			}
			if count.Add(1) == 1 {
				first <- struct{}{}
			}
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-cancel")
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 2)
	go func() {
		_, err := transport.Exchange(ctx, r216Question("r216-cancel.example."))
		result <- err
	}()
	select {
	case <-first:
	case <-time.After(time.Second):
		t.Fatal("first UDP datagram was not sent")
	}
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("cancelled request did not finish")
	}
	time.Sleep(1200 * time.Millisecond)
	require.Equal(t, int32(1), count.Load())
	select {
	case <-result:
		t.Fatal("cancelled request completed more than once")
	default:
	}
}

// The parent deadline remains the query's budget: it can cut retries short, and
// no new attempt starts after it expires.
func TestR216UDPParentDeadlineStopsScheduling(t *testing.T) {
	conn := r216Loopback(t)
	var count atomic.Int32
	go func() {
		buffer := make([]byte, 4096)
		for {
			if _, _, err := conn.ReadFrom(buffer); err != nil {
				return
			}
			count.Add(1)
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-deadline")
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := transport.Exchange(ctx, r216Question("r216-deadline.example."))
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Less(t, time.Since(started), 4*time.Second)
	require.Equal(t, int32(2), count.Load())
	time.Sleep(750 * time.Millisecond)
	require.Equal(t, int32(2), count.Load())
}

// Concurrent siblings own separate retries and answers. Dropping the first
// datagram of each question must not cross-complete either caller.
func TestR216UDPConcurrentSiblingsRetryIndependently(t *testing.T) {
	conn := r216Loopback(t)
	var mu sync.Mutex
	seen := make(map[string]int)
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, remote, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			request := new(mDNS.Msg)
			if request.Unpack(buffer[:n]) != nil || len(request.Question) != 1 {
				continue
			}
			name := request.Question[0].Name
			mu.Lock()
			seen[name]++
			current := seen[name]
			mu.Unlock()
			if current > 1 {
				if name == "r216-first.example." {
					r216Reply(conn, request, remote, "192.0.2.11")
				} else {
					r216Reply(conn, request, remote, "192.0.2.12")
				}
			}
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-siblings")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := make(chan struct{})
	type siblingOutcome struct {
		name    string
		address string
		err     error
	}
	results := make(chan siblingOutcome, 2)
	for _, item := range []struct{ name, address string }{
		{"r216-first.example.", "192.0.2.11"},
		{"r216-second.example.", "192.0.2.12"},
	} {
		item := item
		go func() {
			<-start
			response, err := transport.Exchange(ctx, r216Question(item.name))
			got := siblingOutcome{name: item.name, err: err}
			if err == nil && response != nil && len(response.Answer) == 1 {
				if answer, ok := response.Answer[0].(*mDNS.A); ok {
					got.address = answer.A.String()
				} else {
					got.err = errors.New("answer is not an A record")
				}
			} else if err == nil {
				got.err = errors.New("missing or unexpected answer count")
			}
			results <- got
		}()
	}
	close(start)
	for range 2 {
		select {
		case result := <-results:
			require.NoError(t, result.err)
			want := map[string]string{"r216-first.example.": "192.0.2.11", "r216-second.example.": "192.0.2.12"}[result.name]
			require.Equal(t, want, result.address)
		case <-time.After(2500 * time.Millisecond):
			t.Fatal("a concurrent sibling did not finish")
		}
	}
	mu.Lock()
	require.Equal(t, map[string]int{
		"r216-first.example.":  2,
		"r216-second.example.": 2,
	}, seen)
	mu.Unlock()
}

// Three retransmissions are the hard cap. With no answer, the fourth datagram
// is final and only parent cancellation ends the waiter.
func TestR216UDPRetriesBoundedToThree(t *testing.T) {
	conn := r216Loopback(t)
	sent := make(chan int, 8)
	var count atomic.Int32
	go func() {
		buffer := make([]byte, 4096)
		for {
			if _, _, err := conn.ReadFrom(buffer); err != nil {
				return
			}
			sent <- int(count.Add(1))
		}
	}()
	transport := r216Transport(t, conn, "r216-udp-bound")
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 2)
	go func() {
		_, err := transport.Exchange(ctx, r216Question("r216-bound.example."))
		result <- err
	}()
	waitFor := func(want int, timeout time.Duration) {
		t.Helper()
		deadline := time.After(timeout)
		for count.Load() < int32(want) {
			select {
			case <-sent:
			case <-deadline:
				t.Fatalf("waiting for datagram %d (sent %d)", want, count.Load())
			}
		}
	}
	waitFor(1, time.Second)
	waitFor(2, 2*time.Second)
	waitFor(3, 3*time.Second)
	waitFor(4, 6*time.Second)
	time.Sleep(1200 * time.Millisecond)
	require.Equal(t, int32(4), count.Load(), "at most initial send plus three retries")
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("final retry did not honour parent cancellation")
	}
	time.Sleep(200 * time.Millisecond)
	require.Equal(t, int32(4), count.Load())
	select {
	case <-result:
		t.Fatal("bounded request completed more than once")
	default:
	}
}
