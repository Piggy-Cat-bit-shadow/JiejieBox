package v2rayhttpupgrade

// Round-08 audit, LX14 remainder. The HTTP Upgrade exchange after the TCP connect had no budget of its
// own: a peer that accepts the connection and then never answers blocked ReadResponse until the caller's
// context expired. Same SPEC 161 shape the audit measured for HTTP CONNECT and SOCKS5.
//
// The fixture is the shape that worked for those two: a REAL listener, one goroutine that accepts and
// stays silent, and the client's own dialer connecting to it. Two earlier attempts failed on the fixture
// (an acceptor racing the client's dialer, then a dialer accepting from a listener nobody connected to) -
// not on the budget.

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// TestTheUpgradeExchangeEndsWithoutACallerDeadline pins the contract: the caller supplies a context with
// no deadline, so only the handshake budget can end the wait.
func TestTheUpgradeExchangeEndsWithoutACallerDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	release := make(chan struct{})
	accepted := make(chan struct{})
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			close(accepted)
			return
		}
		close(accepted)
		// Silent: never reads the request, never answers. Holding the socket is the point.
		<-release
		_ = conn.Close()
	}()
	defer close(release)

	requestURL, err := url.Parse("http://example.test/upgrade")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	client := &Client{
		dialer:     N.SystemDialer,
		serverAddr: M.ParseSocksaddr(listener.Addr().String()),
		requestURL: *requestURL,
		headers:    http.Header{},
		host:       "example.test",
	}

	start := time.Now()
	type result struct {
		err     error
		elapsed time.Duration
	}
	done := make(chan result, 1)
	go func() {
		_, dialErr := client.DialContext(context.Background())
		done <- result{err: dialErr, elapsed: time.Since(start)}
	}()

	select {
	case <-accepted:
	case <-time.After(5 * time.Second):
		t.Fatal("the client never reached the listener")
	}

	// The watchdog is the budget plus scheduling room. A wait that ignored the budget produces a clean
	// FAIL here instead of a test timeout, so the negative control can be an assertion rather than a
	// build break or a hang.
	limit := C.TCPTimeout + 10*time.Second
	select {
	case got := <-done:
		if got.err == nil {
			t.Fatal("a silent peer cannot produce a tunnel")
		}
		if got.elapsed < time.Second {
			t.Fatalf("the exchange returned in %s, too fast to have exercised the wait", got.elapsed)
		}
	case <-time.After(limit):
		t.Fatalf("the exchange did not return within %s; the handshake has no budget of its own", limit)
	}
}
