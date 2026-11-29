package v2rayhttpupgrade

// Round-08 review, LX14: the success path needs business I/O, not just "returns within the budget".
//
// The handshake ends by handing a live connection to the caller. Two things can go wrong there and only one
// is visible from a timeout test:
//
//  1. the 101 response arrives with the first payload bytes already buffered behind it, and they get dropped
//     when the bufio.Reader is wrapped;
//  2. the setup budget closes the connection it just established, because the closer was not disarmed.
//
// These tests drive a real server that answers 101 (optionally with trailing bytes) and then echoes, and
// assert the tunnel carries data in both directions afterwards.

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// upgradeServer answers the Upgrade handshake and then echoes whatever it receives.
func upgradeServer(t *testing.T, trailing []byte) (string, <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()

		reader := make([]byte, 4096)
		// Read the request headers up to the blank line.
		total := 0
		for {
			n, readErr := conn.Read(reader[total:])
			if readErr != nil {
				return
			}
			total += n
			if total >= 4 && string(reader[total-4:total]) == "\r\n\r\n" {
				break
			}
		}
		response := "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n"
		if _, writeErr := conn.Write([]byte(response)); writeErr != nil {
			return
		}
		if len(trailing) > 0 {
			if _, writeErr := conn.Write(trailing); writeErr != nil {
				return
			}
		}
		// Echo everything after the handshake.
		if _, copyErr := io.Copy(conn, conn); copyErr != nil {
			return
		}
	}()
	return listener.Addr().String(), done
}

func upgradeClient(t *testing.T, addr string) *Client {
	t.Helper()
	requestURL, err := url.Parse("http://example.test/upgrade")
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	return &Client{
		dialer:     N.SystemDialer,
		serverAddr: M.ParseSocksaddr(addr),
		requestURL: *requestURL,
		headers:    http.Header{},
		host:       "example.test",
	}
}

// TestASuccessfulUpgradeCarriesBusinessTraffic is the case the budget tests could not see: the tunnel works.
func TestASuccessfulUpgradeCarriesBusinessTraffic(t *testing.T) {
	addr, done := upgradeServer(t, nil)
	client := upgradeClient(t, addr)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := client.DialContext(ctx)
	if err != nil {
		t.Fatalf("a 101 response must produce a tunnel, got %v", err)
	}
	defer conn.Close()

	payload := []byte("get / HTTP/1.1\r\nhost: example.test\r\n\r\n")
	if _, err = conn.Write(payload); err != nil {
		t.Fatalf("write into the tunnel: %v", err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	echo := make([]byte, len(payload))
	if _, err = io.ReadFull(conn, echo); err != nil {
		t.Fatalf("read back through the tunnel: %v", err)
	}
	if string(echo) != string(payload) {
		t.Fatalf("tunnel echoed %q, want %q", echo, payload)
	}

	// The server goroutine exits when the client closes; waiting on it here would just cost the test 5s.
	_ = done
}

// TestTheFirstPayloadBehindThe101IsNotDropped covers the buffered-bytes path: a server may send data in the
// same packet as the switch response, and those bytes belong to the tunnel.
func TestTheFirstPayloadBehindThe101IsNotDropped(t *testing.T) {
	trailing := []byte("EARLY")
	addr, done := upgradeServer(t, trailing)
	client := upgradeClient(t, addr)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	conn, err := client.DialContext(ctx)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	got := make([]byte, len(trailing))
	if _, err = io.ReadFull(conn, got); err != nil {
		t.Fatalf("bytes sent behind the 101 were dropped: %v", err)
	}
	if string(got) != string(trailing) {
		t.Fatalf("first payload %q, want %q", got, trailing)
	}

	// The tunnel is still bidirectional after that.
	probe := []byte("PING")
	if _, err = conn.Write(probe); err != nil {
		t.Fatalf("write after the early payload: %v", err)
	}
	echo := make([]byte, len(probe))
	if _, err = io.ReadFull(conn, echo); err != nil {
		t.Fatalf("echo after the early payload: %v", err)
	}
	if string(echo) != string(probe) {
		t.Fatalf("echo %q, want %q", echo, probe)
	}

	// The server goroutine exits when the client closes; waiting on it here would just cost the test 5s.
	_ = done
}
