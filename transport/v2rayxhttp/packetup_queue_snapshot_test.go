package v2rayxhttp

import (
	"bytes"
	"net/http"
	"sync"
	"testing"
	"time"
)

// TestUploadBudgetQueueSnapshotShowsQueuedAndInFlight is the read-side companion of the existing
// packet-up ledger tests. The budget snapshot says how much is charged; this new report aggregate
// must say where those bytes are: queued (PendingBytes), owned by a live POST (InFlightBytes),
// or abandoned, and how much queue-array capacity the streams still retain. It must not report a
// zero budget when the budget is simply absent.
func TestUploadBudgetQueueSnapshotShowsQueuedAndInFlight(t *testing.T) {
	t.Parallel()

	transport := newProbeTransport()
	entered := make(chan struct{})
	gate := make(chan struct{})
	var once sync.Once
	transport.onPost = func(request *http.Request, body []byte) (*http.Response, error) {
		if seqOf(t, request.URL.Path) == 0 {
			once.Do(func() { close(entered) })
			<-gate
		}
		return okProbeResponse(), nil
	}
	client := batchClient(t, transport, metaOptions{ScMinPostsIntervalMs: "0", ScMaxEachPostBytes: "30000-30000"})
	client.budget = newSharedUplinkBudget(packetUpSharedCapacity(packetUpPendingBound(client.meta)), packetUpSharedReserve)
	client.uploadBudget = &UploadBudget{pool: client.budget}
	conn := dialBatchConn(t, client)
	packet := conn.(*packetConn)
	budget := client.UploadBudget()
	if budget == nil {
		t.Fatal("the fixture must hand the stream a real shared upload budget")
	}

	inflight := []byte("inflight")
	if _, err := conn.Write(inflight); err != nil {
		t.Fatalf("first Write: %v", err)
	}
	select {
	case <-entered:
	case <-time.After(writeFreeBudget):
		t.Fatal("the first post never started")
	}
	queued := bytes.Repeat([]byte("q"), 3*1024)
	if _, err := conn.Write(queued); err != nil {
		t.Fatalf("queued Write: %v", err)
	}

	snapshot := budget.QueueSnapshot()
	if !snapshot.Observed {
		t.Fatal("a real UploadBudget must be observed, not a missing zero")
	}
	if snapshot.Streams != 1 {
		t.Fatalf("streams = %d, want 1: one packet-up session has one uplink", snapshot.Streams)
	}
	if snapshot.PendingBytes != len(queued) || snapshot.InFlightBytes != len(inflight) || snapshot.InFlightPosts != 1 {
		t.Fatalf("queue snapshot pending=%d in-flight=%d posts=%d, want %d and %d with one post",
			snapshot.PendingBytes, snapshot.InFlightBytes, snapshot.InFlightPosts, len(queued), len(inflight))
	}
	if snapshot.SharedHeldBytes != snapshot.PendingBytes+snapshot.InFlightBytes {
		t.Fatalf("shared held = %d, want pending+in-flight = %d",
			snapshot.SharedHeldBytes, snapshot.PendingBytes+snapshot.InFlightBytes)
	}
	if snapshot.AcceptedBytes != uint64(len(inflight)+len(queued)) || snapshot.PostedBytes != 0 || snapshot.AbandonedBytes != 0 {
		t.Fatalf("accepted=%d posted=%d abandoned=%d, want %d all unposted",
			snapshot.AcceptedBytes, snapshot.PostedBytes, snapshot.AbandonedBytes, len(inflight)+len(queued))
	}
	if snapshot.RetainedCapacity < len(queued) || snapshot.AllocatedCapacity < snapshot.RetainedCapacity {
		t.Fatalf("retained=%d allocated=%d, want allocated >= retained >= %d",
			snapshot.RetainedCapacity, snapshot.AllocatedCapacity, len(queued))
	}
	if snapshot.PendingHighWater < snapshot.PendingBytes || snapshot.InFlightHighWater < snapshot.InFlightBytes {
		t.Fatalf("high water %d/%d is below the live %d/%d",
			snapshot.PendingHighWater, snapshot.InFlightHighWater, snapshot.PendingBytes, snapshot.InFlightBytes)
	}
	if direct := packet.uplink.stats(); snapshot.PendingBytes != direct.PendingBytes ||
		snapshot.InFlightBytes != direct.InFlightBytes ||
		snapshot.RetainedCapacity != direct.RetainedCapacity {
		t.Fatalf("aggregate does not match the one stream's own ledger: %+v vs %+v", snapshot, direct)
	}

	close(gate)
	transport.waitForPosts(t, 1)
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	deadline := time.Now().Add(writeFreeBudget)
	for {
		snapshot = budget.QueueSnapshot()
		if snapshot.Streams == 0 && snapshot.PendingBytes == 0 && snapshot.InFlightBytes == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after Close the queue aggregate still holds streams=%d pending=%d in-flight=%d",
				snapshot.Streams, snapshot.PendingBytes, snapshot.InFlightBytes)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !snapshot.Observed {
		t.Fatal("an empty budget is still observed, not unavailable")
	}
	if snapshot.AbandonedBytes != 0 || snapshot.PostedBytes != snapshot.AcceptedBytes {
		t.Fatalf("after a clean session accepted=%d posted=%d abandoned=%d",
			snapshot.AcceptedBytes, snapshot.PostedBytes, snapshot.AbandonedBytes)
	}

	var absent *UploadBudget
	missing := absent.QueueSnapshot()
	if missing.Observed || missing.Streams != 0 {
		t.Fatalf("a nil budget must be unobserved, got %+v", missing)
	}
	empty := (&UploadBudget{}).QueueSnapshot()
	if empty.Observed {
		t.Fatalf("an uninitialized budget must not claim a measured zero: %+v", empty)
	}
}
