package v2rayxhttp

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

// stream-up has two independent HTTP exchanges. A failure of the upload POST
// after DialContext returned breaks the upload pipe, but must also fail the
// download side: otherwise a Read parked before the server's response headers
// has no waiter left to publish an error and stays blocked until its own
// deadline (or forever if it has none).
func TestStreamUpUploadFailureWakesPendingRead(t *testing.T) {
	uploadAborted := make(chan struct{}, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			one := make([]byte, 1)
			_, _ = r.Body.Read(one)
			select {
			case uploadAborted <- struct{}{}:
			default:
			}
			panic(http.ErrAbortHandler)
		}
		// The server withholds the download response, as Xray does until the
		// stream-up upload delivers data.
		<-r.Context().Done()
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: h2c.NewHandler(handler, &http2.Server{})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })

	client := liveH2CClient(t, listener.Addr().String(), modeStreamUp)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	if _, err = conn.Write([]byte("x")); err != nil {
		t.Fatalf("write: %v", err)
	}
	select {
	case <-uploadAborted:
	case <-time.After(3 * time.Second):
		t.Fatal("the upload POST never reached the server")
	}
	if err = conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}
	started := time.Now()
	n, readErr := conn.Read(make([]byte, 1))
	elapsed := time.Since(started)
	if readErr == nil || n != 0 {
		t.Fatalf("read after upload failure returned n=%d err=%v, want the upload error", n, readErr)
	}
	if elapsed > 750*time.Millisecond {
		t.Fatalf("Read blocked %s after the upload side failed; pending download read was not woken", elapsed)
	}
	if errorsIsDeadline(readErr) {
		t.Fatalf("Read reported its deadline instead of the upload failure: %v", readErr)
	}
}

func errorsIsDeadline(err error) bool {
	type timeout interface{ Timeout() bool }
	te, ok := err.(timeout)
	return ok && te.Timeout()
}
