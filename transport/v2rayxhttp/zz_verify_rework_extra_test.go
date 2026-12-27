package v2rayxhttp

// Incremental verification probes from the r3-xhttp-verify rework pass (F4 and
// repeated Close during drain), adapted verbatim. Kept in the candidate as the
// F4 red->green regression for the final rework commit.

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

type verifyPostFailTransport struct {
	getEntered chan struct{}
	getRespond chan struct{}
	uploadFail chan struct{}
	body       *verifyCountingBody
	getOnce    sync.Once
}

func (t *verifyPostFailTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method == http.MethodPost {
		// Touch the body so adoptedBody records the adoption and the dial raises.
		go func() {
			buf := make([]byte, 1)
			_, _ = request.Body.Read(buf)
		}()
		<-t.uploadFail
		return nil, errors.New("upload POST broke after the raise")
	}
	t.getOnce.Do(func() { close(t.getEntered) })
	<-t.getRespond
	return verifyOK(t.body), nil
}

// TestVerifyStreamUpUploadFailureLateBodyBreakerCount: stream-up raises on the
// upload body adoption, then the upload POST fails while a Read is blocked and
// the download body later binds. uploadFailed marks teardown without setting
// localClosed, so the body is closed by setupReader and the woken Read is
// charged as an additional remote failure on top of the one the failed POST
// already recorded.
func TestVerifyStreamUpUploadFailureLateBodyBreakerCount(t *testing.T) {
	transport := &verifyPostFailTransport{
		getEntered: make(chan struct{}),
		getRespond: make(chan struct{}),
		uploadFail: make(chan struct{}),
		body:       newVerifyCountingBody("late-after-upload-error"),
	}
	client := verifyClient(t, modeStreamUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	select {
	case <-transport.getEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("download RoundTrip never entered")
	}
	type readResult struct {
		n   int
		err error
	}
	reads := make(chan readResult, 1)
	go func() {
		buf := make([]byte, 64)
		n, err := conn.Read(buf)
		reads <- readResult{n, err}
	}()
	close(transport.uploadFail)
	// Let the upload roundTrip record its failure and uploadFailed mark the conn.
	deadline := time.Now().Add(2 * time.Second)
	failsBeforeBody := int32(0)
	for time.Now().Before(deadline) {
		failsBeforeBody = verifyPoolFails(client.xmux)
		if failsBeforeBody > 0 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if failsBeforeBody != 1 {
		t.Fatalf("after upload transport error: pooled consecFails=%d, want exactly 1 from the failed POST", failsBeforeBody)
	}
	// The download response arrives only now, after uploadFailed.
	close(transport.getRespond)
	var res readResult
	select {
	case res = <-reads:
	case <-time.After(2 * time.Second):
		t.Fatal("blocked Read did not wake after the late download body bound")
	}
	time.Sleep(20 * time.Millisecond)
	failsAfterBody := verifyPoolFails(client.xmux)
	closes := transport.body.closes.Load()
	usage := verifyPoolUsage(client.xmux)
	t.Logf("read=(%d,%v) bodyCloses=%d usage=%d consecFails before=%d after=%d", res.n, res.err, closes, usage, failsBeforeBody, failsAfterBody)
	if failsAfterBody != 1 {
		t.Fatalf("late-body close after uploadFailed charged another failure: consecFails=%d, want 1 (read err=%v)", failsAfterBody, res.err)
	}
	_ = conn.Close()
	_ = client.Close()
}

// TestVerifyPacketUpRepeatedCloseDuringDrain: a second Close while the first
// is still draining must share the same once-guarded finishClose.
func TestVerifyPacketUpRepeatedCloseDuringDrain(t *testing.T) {
	transport := &verifyDrainTransport{
		getEntered:  make(chan struct{}),
		getRespond:  make(chan struct{}),
		postStarted: make(chan struct{}),
		postRelease: make(chan struct{}),
		body:        newVerifyCountingBody("during-drain"),
	}
	client := verifyClient(t, modePacketUp, transport)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	select {
	case <-transport.getEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("download RoundTrip never entered")
	}
	if _, err := conn.Write([]byte("tail")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	select {
	case <-transport.postStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("tail upload POST never started")
	}
	first := make(chan error, 1)
	go func() { first <- conn.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		pc := conn.(*packetConn)
		pc.uplink.access.Lock()
		draining := pc.uplink.closed
		pc.uplink.access.Unlock()
		if draining {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Close never entered the drain")
		}
		time.Sleep(time.Millisecond)
	}
	second := make(chan error, 1)
	go func() { second <- conn.Close() }()
	close(transport.getRespond)
	time.Sleep(50 * time.Millisecond)
	close(transport.postRelease)
	for i, ch := range []chan error{first, second} {
		select {
		case err := <-ch:
			if err != nil {
				t.Fatalf("Close #%d: %v", i+1, err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("Close #%d did not return", i+1)
		}
	}
	if got := transport.body.closes.Load(); got != 1 {
		t.Fatalf("repeated Close during drain: body closes=%d, want 1", got)
	}
	if got := verifyPoolUsage(client.xmux); got != 0 {
		t.Fatalf("repeated Close during drain: openUsage=%d, want 0", got)
	}
	if got := verifyPoolFails(client.xmux); got != 0 {
		t.Fatalf("repeated Close during drain: consecFails=%d, want 0", got)
	}
	_ = client.Close()
}
