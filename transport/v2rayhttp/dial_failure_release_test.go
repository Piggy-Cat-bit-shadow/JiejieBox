package v2rayhttp

import (
	"net/http"
	"runtime"
	"testing"
	"time"
)

// TestFailedDialReleasesRequestPipe is the counter-example for the leak upstream fixed in 61c433762.
//
// dialHTTP2 hands the http2 transport a request whose body is the read half of an io.Pipe. When the
// round trip fails - an error, a non-200 status, or a generation that went stale - nobody will read
// that pipe again, so unless the reader is closed the transport keeps the stream, and its reader
// goroutine, alive. A 403 is the branch that never had a response body to consume, so it leaks one
// goroutine per attempt; twenty attempts are enough to see the count drift and then come back once
// the reader is closed.
//
// The error is delivered through the connection, not from DialContext: the dial succeeds and the
// first read carries the status error, which is the contract Setup implements.
func TestFailedDialReleasesRequestPipe(t *testing.T) {
	ctx, _ := generationTestContext(t)
	server, _, _ := newGenerationServer(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusForbidden)
	}))
	client := newGenerationClient(t, ctx, server.Listener.Addr().String())

	failOnce := func() {
		conn, err := client.DialContext(ctx)
		if err != nil {
			return
		}
		// The failure is reported on first use; a usable connection would return the server's bytes.
		buffer := make([]byte, 1)
		_, err = conn.Read(buffer)
		_ = conn.Close()
		if err == nil {
			t.Fatal("a 403 must not produce a usable connection")
		}
	}

	// Warm up: the first dial builds the transport and the goroutines that belong to it, so the
	// baseline is taken after one attempt rather than before it.
	failOnce()
	time.Sleep(200 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	for range 20 {
		failOnce()
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseline+2 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("goroutines did not return to baseline after 20 failed dials: baseline=%d now=%d",
		baseline, runtime.NumGoroutine())
}
