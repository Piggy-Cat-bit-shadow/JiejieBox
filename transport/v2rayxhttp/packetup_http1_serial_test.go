package v2rayxhttp

// TP-P1-03 (X04): sc_max_inflight_posts is a window over multiplexed streams.
//
// HTTP/2 and HTTP/3 carry several POST exchanges on one connection, so a window of N overlaps N
// exchanges on that connection. HTTP/1.1 has no multiplexing: http.Transport satisfies each
// concurrent exchange with a SEPARATE TCP connection, so the same window would silently turn into N
// connections (the very resource the XMUX pool counts), not into pipelining on one. The reference
// keeps the packet-up upload serial on H1, and newPacketUplink now forces the window to 1 there.
//
// The test holds the FIRST POST's response while an unbounded writer keeps the queue full, then
// measures how many POSTs the client actually has in flight: exactly 1 on H1, and a bounded overlap
// (2..4, never above the configured 4) on H2/H3. Holding the first response is what separates "the
// window is configured" from "the window is used": a serial flusher cannot start the second POST
// until the first response arrives, whatever the configuration says.

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestPacketUpInflightWindowIsSerialOnHTTP1(t *testing.T) {
	testCases := []struct {
		name    string
		version httpVersion
		serial  bool
	}{
		{name: "h1", version: httpVersion11, serial: true},
		{name: "h2", version: httpVersion2, serial: false},
		{name: "h3", version: httpVersion3, serial: false},
	}
	const configuredWindow = 4
	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			transport := newProbeTransport()
			entered := make(chan struct{})
			release := make(chan struct{})
			var gateOnce sync.Once
			transport.onPost = func(*http.Request, []byte) (*http.Response, error) {
				// Hold the first response: every later POST in the window can only start if the
				// flusher really overlaps exchanges.
				gateOnce.Do(func() {
					close(entered)
					<-release
				})
				return okProbeResponse(), nil
			}
			client := pipelineClient(t, transport, metaOptions{
				ScMinPostsIntervalMs: "0",
				ScMaxInflightPosts:   configuredWindow,
				ScMaxEachPostBytes:   "30000-30000",
			})
			client.httpVersion = testCase.version
			conn := dialBatchConn(t, client)

			writerDone := make(chan struct{})
			go func() {
				defer close(writerDone)
				// More than one window's worth of POSTs, so the flusher is never starved.
				_, _ = conn.Write(make([]byte, 1<<20))
			}()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("the first POST's response was never requested: the upload never started")
			}

			maxInflight := 0
			deadline := time.Now().Add(750 * time.Millisecond)
			for time.Now().Before(deadline) {
				if _, _, _, measured := transport.snapshot(); measured > maxInflight {
					maxInflight = measured
				}
				if testCase.serial && maxInflight > 1 {
					break
				}
				if !testCase.serial && maxInflight >= configuredWindow {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			close(release)

			if testCase.serial {
				// More than one would mean a second HTTP/1.1 connection was opened behind the
				// configuration's back.
				if maxInflight != 1 {
					t.Fatalf("HTTP/1.1 reached %d overlapping POSTs with sc_max_inflight_posts=%d, "+
						"want 1: an H1 overlap is a second connection, not pipelining",
						maxInflight, configuredWindow)
				}
			} else {
				if maxInflight < 2 {
					t.Fatalf("%s never overlapped POSTs (max %d in flight) although the window is %d",
						testCase.name, maxInflight, configuredWindow)
				}
				if maxInflight > configuredWindow {
					t.Fatalf("%s reached %d overlapping POSTs, above the configured %d",
						testCase.name, maxInflight, configuredWindow)
				}
			}

			if err := conn.Close(); err != nil {
				t.Fatalf("Close: %v", err)
			}
			select {
			case <-writerDone:
			case <-time.After(10 * time.Second):
				t.Fatal("the writer did not return after Close")
			}
			// The window change must not disturb the ledger: every accepted byte is settled and
			// nothing stays retained once the flusher has exited.
			stats := uplinkOf(t, conn).stats()
			if stats.PostedBytes+stats.AbandonedBytes != stats.AcceptedBytes {
				t.Fatalf("ledger not closed: accepted=%d posted=%d abandoned=%d",
					stats.AcceptedBytes, stats.PostedBytes, stats.AbandonedBytes)
			}
			if stats.PendingBytes != 0 || stats.InFlightBytes != 0 || stats.InFlightPosts != 0 {
				t.Fatalf("retained after Close: pending=%d inFlight=%d posts=%d",
					stats.PendingBytes, stats.InFlightBytes, stats.InFlightPosts)
			}
		})
	}
}
