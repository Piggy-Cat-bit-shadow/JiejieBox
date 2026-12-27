// Codex formal review probe for R3-B01, adapted verbatim from
// C:\Deepseek\.tmp\review-xhttp-1798363096529\transport\v2rayxhttp\zz_review_bound_test.go
// (body bound BEFORE upload failure). Kept unweakened as the F5 regression.
package v2rayxhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

type reviewBoundBody struct {
	*verifyCountingBody
	entered chan struct{}
	once    sync.Once
}

func (b *reviewBoundBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered) })
	<-b.closed
	return 0, io.ErrClosedPipe
}

type reviewBoundTransport struct {
	down     *reviewBoundBody
	fail     chan struct{}
	canceled chan struct{}
}

func (tr *reviewBoundTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet {
		go func() { <-r.Context().Done(); close(tr.canceled) }()
		return verifyOK(tr.down), nil
	}
	<-tr.fail
	return nil, errors.New("upload failed")
}
func TestReviewBoundDownloadOnUploadFailure(t *testing.T) {
	b := &reviewBoundBody{verifyCountingBody: newVerifyCountingBody(""), entered: make(chan struct{})}
	tr := &reviewBoundTransport{down: b, fail: make(chan struct{}), canceled: make(chan struct{})}
	client := verifyClient(t, modeStreamUp, tr)
	defer client.Close()
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	read := make(chan error, 1)
	go func() { _, err := conn.Read(make([]byte, 1)); read <- err }()
	select {
	case <-b.entered:
	case <-time.After(time.Second):
		t.Fatal("read not started")
	}
	close(tr.fail)
	select {
	case <-tr.canceled:
	case <-time.After(time.Second):
		t.Fatal("upload never canceled context")
	}
	select {
	case err := <-read:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Read: %v", err)
		}
	case <-time.After(250 * time.Millisecond):
		t.Errorf("after upload error and cancellation: blocked Read, body closes=%d, failures=%d", b.closes.Load(), verifyPoolFails(client.xmux))
	}
}
