package v2rayxhttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// Explicit HTTP refusal is a peer verdict. If adopted, created and refused are
// all ready at once, Go's select would otherwise choose the successful branch
// half the time. Refusal must win every iteration; a created error (stream-one
// non-200 path) must likewise beat an already-adopted upload.
func TestRound26AwaitRaiseExplicitRefusalBeatsSimultaneousReady(t *testing.T) {
	refusal := errors.New("403 Forbidden")
	for iteration := 0; iteration < 512; iteration++ {
		adopted := make(chan struct{})
		created := make(chan struct{})
		refused := make(chan error, 1)
		close(adopted)
		close(created)
		refused <- refusal
		if err := awaitRaise(context.Background(), adopted, created, nil, refused, func() error { return nil }); !errors.Is(err, refusal) {
			t.Fatalf("iteration %d: adopted+created+refused returned %v, want explicit refusal", iteration, err)
		}
	}

	applyErr := errors.New("v2ray-xhttp: unexpected status: 403 Forbidden")
	for iteration := 0; iteration < 512; iteration++ {
		adopted := make(chan struct{})
		created := make(chan struct{})
		close(adopted)
		close(created)
		if err := awaitRaise(context.Background(), adopted, created, nil, nil, func() error { return applyErr }); !errors.Is(err, applyErr) {
			t.Fatalf("iteration %d: adopted+created(error) returned %v, want %v", iteration, err, applyErr)
		}
	}
}

// A download GET 200 is allowed to raise the conn before the upload POST has
// proved anything (O1 decision). The conn must stay usable: the server can wait
// for the first Write and then consume it normally.
func TestRound26StreamUpGET200ThenFirstWriteNormal(t *testing.T) {
	allowPost := make(chan struct{})
	postEntered := make(chan struct{})
	var entered sync.Once
	client := stubClient(t, modeStreamUp, methodRoundTripper{
		get: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("down")),
			}, nil
		}),
		post: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
			entered.Do(func() { close(postEntered) })
			<-allowPost
			// Keep consuming the request pipe after returning 200, as a real
			// HTTP carrier does.
			go io.Copy(io.Discard, request.Body)
			return &http.Response{
				StatusCode: http.StatusOK,
				Status:     "200 OK",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}),
	})

	dial := dialUnderTest(context.Background(), client)
	select {
	case <-postEntered:
	case <-time.After(writeFreeBudget):
		t.Fatal("upload POST RoundTrip never started")
	}
	var conn net.Conn
	select {
	case result := <-dial:
		if result.err != nil {
			t.Fatalf("dial returned early on a live download: %v", result.err)
		}
		var ok bool
		conn, ok = result.conn.(net.Conn)
		if !ok {
			t.Fatalf("dial returned %T, want net.Conn", result.conn)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("stream-up did not raise on the live 200 download while upload confirmation was still pending")
	}
	defer conn.Close()
	close(allowPost)
	if _, err := conn.Write([]byte("x")); err != nil {
		t.Fatalf("first Write after GET 200 raised: %v", err)
	}
	answer := make([]byte, 4)
	readDeadlineConn, _ := conn.(interface{ SetReadDeadline(time.Time) error })
	_ = readDeadlineConn.SetReadDeadline(time.Now().Add(writeFreeBudget))
	if _, err := io.ReadFull(conn, answer); err != nil || string(answer) != "down" {
		t.Fatalf("Read = %q, %v; want down", answer, err)
	}
}

type round26ReadResult struct {
	n   int
	err error
}

// The GET may answer 200 and raise the conn before the upload POST receives an
// explicit 400/403. Once that rejection is observed it must win over the
// download: a blocked Read wakes with the status, later Writes return the
// status, and the xmux usage is released without waiting for conn.Close.
func TestRound26StreamUpLateRejectionWinsAndReleases(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusBadRequest} {
		status := status
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			gate := make(chan struct{})
			postEntered := make(chan struct{})
			var entered sync.Once
			client := stubClient(t, modeStreamUp, methodRoundTripper{
				get: roundTripperFunc(func(request *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Status:     "200 OK",
						Header:     make(http.Header),
						Body:       &contextBody{ctx: request.Context()},
					}, nil
				}),
				post: roundTripperFunc(func(*http.Request) (*http.Response, error) {
					entered.Do(func() { close(postEntered) })
					<-gate
					return &http.Response{
						StatusCode: status,
						Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader("")),
					}, nil
				}),
			})
			dial := dialUnderTest(context.Background(), client)
			var conn net.Conn
			select {
			case result := <-dial:
				if result.err != nil {
					t.Fatalf("dial failed before the late upload verdict: %v", result.err)
				}
				var ok bool
				conn, ok = result.conn.(net.Conn)
				if !ok {
					t.Fatalf("dial returned %T, want net.Conn", result.conn)
				}
			case <-time.After(writeFreeBudget):
				t.Fatal("dial did not raise on the live download 200")
			}
			defer conn.Close()
			select {
			case <-postEntered:
			case <-time.After(writeFreeBudget):
				t.Fatal("upload POST RoundTrip never started")
			}
			if got := openUsageOf(client); got != 1 {
				t.Fatalf("openUsage before rejection = %d, want 1", got)
			}
			readResult := make(chan round26ReadResult, 1)
			go func() {
				buffer := make([]byte, 1)
				n, err := conn.Read(buffer)
				readResult <- round26ReadResult{n, err}
			}()
			close(gate)

			deadline := time.Now().Add(writeFreeBudget)
			for openUsageOf(client) != 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			if got := openUsageOf(client); got != 0 {
				t.Fatalf("openUsage after late upload rejection = %d, want 0 without Close", got)
			}
			if _, err := conn.Write([]byte("x")); err == nil || !strings.Contains(err.Error(), fmt.Sprint(status)) {
				t.Fatalf("Write error = %v, want the upload refusal status %d", err, status)
			}
			select {
			case result := <-readResult:
				if result.err == nil || !strings.Contains(result.err.Error(), fmt.Sprint(status)) {
					t.Fatalf("Read = (%d, %v), want the upload refusal status %d", result.n, result.err, status)
				}
			case <-time.After(writeFreeBudget):
				t.Fatal("blocked Read was not woken by the late upload rejection")
			}
			if err := conn.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			if err := conn.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
			if got := openUsageOf(client); got != 0 {
				t.Fatalf("openUsage after Close = %d, want 0 (no double release)", got)
			}
		})
	}
}

// Before the rejection reaches a caller that already got the conn, `fail` must
// leave the abandoned upload pipe and read half in a clean terminal state.
func TestRound26StreamUpImmediateRejectionStillFailsDial(t *testing.T) {
	client := stubClient(t, modeStreamUp, methodRoundTripper{
		get: &hangRoundTripper{},
		post: roundTripperFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusForbidden,
				Status:     "403 Forbidden",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}),
	})
	err := expectDialFailure(t, dialUnderTest(context.Background(), client), "403")
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Dial error %q lost the explicit refusal to a context error", err)
	}
	if got := openUsageOf(client); got != 0 {
		t.Fatalf("openUsage after failed dial = %d, want 0", got)
	}
}

// stream-one has one HTTP exchange, but the upload body can be adopted before
// the server's explicit non-200 response arrives. That raise is allowed to
// happen; once the rejection lands, both directions carry it and the pooled
// slot is reclaimed without a caller Close.
func TestRound26StreamOneLateRejectionPropagatesAndReleases(t *testing.T) {
	rejectGate := make(chan struct{})
	client := stubClient(t, modeStreamOne, roundTripperFunc(func(request *http.Request) (*http.Response, error) {
		go func() {
			_, _ = request.Body.Read(make([]byte, 1))
		}()
		<-rejectGate
		return &http.Response{
			StatusCode: http.StatusForbidden,
			Status:     "403 Forbidden",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("")),
		}, nil
	}))
	dial := dialUnderTest(context.Background(), client)
	var conn net.Conn
	select {
	case result := <-dial:
		if result.err != nil {
			t.Fatalf("stream-one failed before the late status: %v", result.err)
		}
		var ok bool
		conn, ok = result.conn.(net.Conn)
		if !ok {
			t.Fatalf("dial returned %T, want net.Conn", result.conn)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("stream-one did not raise after body adoption")
	}
	defer conn.Close()
	readResult := make(chan round26ReadResult, 1)
	go func() {
		buffer := make([]byte, 1)
		n, err := conn.Read(buffer)
		readResult <- round26ReadResult{n, err}
	}()
	close(rejectGate)
	deadline := time.Now().Add(writeFreeBudget)
	for openUsageOf(client) != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := openUsageOf(client); got != 0 {
		t.Fatalf("openUsage after late stream-one rejection = %d, want 0", got)
	}
	if _, err := conn.Write([]byte("x")); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("Write error = %v, want the late stream-one refusal", err)
	}
	select {
	case result := <-readResult:
		if result.err == nil || !strings.Contains(result.err.Error(), "403") {
			t.Fatalf("Read = (%d, %v), want the late stream-one refusal", result.n, result.err)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("blocked Read was not woken by the late stream-one rejection")
	}
}
