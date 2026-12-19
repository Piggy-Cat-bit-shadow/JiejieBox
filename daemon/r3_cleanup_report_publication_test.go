package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

func TestCleanupReportPublicationIsImmutable(t *testing.T) {
	owner, _ := newCleanupFaultService(t)
	if err := owner.StartOrReloadService(context.Background(), cleanupFaultCloseProfile, nil); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	readerStarted := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		close(readerStarted)
		for {
			select {
			case <-stop:
				return
			default:
			}
			if report := owner.LastServiceChange(); report != nil {
				_, _ = json.Marshal(report)
			}
		}
	}()
	<-readerStarted
	defer func() { close(stop); wg.Wait() }()
	if _, err := owner.ApplyServiceChangeWithRequest(context.Background(), "reload-with-cleanup-fault", cleanupFaultCleanProfile, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 500; i++ {
		_, _ = owner.ApplyServiceChangeWithRequest(ctx, fmt.Sprint(i), cleanupFaultCleanProfile, nil)
	}
}
