package v2rayxhttp

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

type halfCloseWriter interface {
	CloseWrite() error
}

// A caller that has finished its request half must be able to end the upload
// stream while still reading the server's answer. Every sibling stream transport
// implements CloseWrite for this; route calls it on an upload-copy EOF and only
// closes both sockets when the destination cannot half-close.
func TestXHTTPStreamModesHalfCloseKeepsDownload(t *testing.T) {
	t.Run("stream-one", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(append([]byte("reply:"), body...))
			w.(http.Flusher).Flush()
		})
		addr := startHalfCloseH2CServer(t, handler)
		client := liveH2CClient(t, addr, modeStreamOne)
		conn, err := client.DialContext(context.Background())
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer conn.Close()
		half, ok := conn.(halfCloseWriter)
		if !ok {
			t.Fatal("stream-one conn does not implement CloseWrite, so its upload EOF must close the download side")
		}
		if _, err = conn.Write([]byte("payload")); err != nil {
			t.Fatalf("write: %v", err)
		}
		if err = half.CloseWrite(); err != nil {
			t.Fatalf("CloseWrite: %v", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		got, readErr := io.ReadAll(conn)
		if readErr != nil {
			t.Fatalf("read after CloseWrite: %v", readErr)
		}
		if string(got) != "reply:payload" {
			t.Fatalf("answer=%q, want %q", got, "reply:payload")
		}
	})

	t.Run("stream-up", func(t *testing.T) {
		var mu sync.Mutex
		uploadDone := make(map[string]chan struct{})
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sid := strings.Split(strings.TrimPrefix(r.URL.Path, "/xhttp/"), "/")[0]
			mu.Lock()
			done := uploadDone[sid]
			if done == nil {
				done = make(chan struct{})
				uploadDone[sid] = done
			}
			mu.Unlock()
			if r.Method == http.MethodGet {
				select {
				case <-done:
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte("reply"))
					w.(http.Flusher).Flush()
				case <-r.Context().Done():
				}
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			mu.Lock()
			select {
			case <-done:
			default:
				close(done)
			}
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
		})
		addr := startHalfCloseH2CServer(t, handler)
		client := liveH2CClient(t, addr, modeStreamUp)
		conn, err := client.DialContext(context.Background())
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer conn.Close()
		half, ok := conn.(halfCloseWriter)
		if !ok {
			t.Fatal("stream-up conn does not implement CloseWrite, so its upload EOF must close the download side")
		}
		if _, err = conn.Write([]byte("question")); err != nil {
			t.Fatalf("write: %v", err)
		}
		if err = half.CloseWrite(); err != nil {
			t.Fatalf("CloseWrite: %v", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		answer := make([]byte, len("reply"))
		if _, err = io.ReadFull(conn, answer); err != nil {
			t.Fatalf("read after CloseWrite: %v", err)
		}
		if string(answer) != "reply" {
			t.Fatalf("answer=%q, want %q", answer, "reply")
		}
	})
}

func startHalfCloseH2CServer(t *testing.T, handler http.Handler) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := &http.Server{Handler: h2c.NewHandler(handler, &http2.Server{})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return listener.Addr().String()
}
