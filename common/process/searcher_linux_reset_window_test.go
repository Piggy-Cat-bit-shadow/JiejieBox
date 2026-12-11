//go:build linux

package process

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestAResetMakesTheNextLookupStartItsOwnScan covers the window the publication
// check alone does not close.
//
// invalidate() stops an in-flight walk from *publishing* its snapshot, but a
// lookup that arrives after the reset can still join that walk and be handed the
// pre-reset snapshot directly - which is the same stale answer, delivered down a
// different path. The walk has to carry the generation it started in, and a
// lookup from a later generation must start its own instead of joining.
func TestAResetMakesTheNextLookupStartItsOwnScan(t *testing.T) {
	var scans atomic.Int32
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	releaseSecond := make(chan struct{})
	var releaseOnce atomic.Bool

	searcher := newScanTestSearcher(t, func(uid uint32) (map[uint32][]string, error) {
		call := scans.Add(1)
		switch call {
		case 1:
			close(firstStarted)
			<-releaseFirst
			return map[uint32][]string{42: {"/usr/bin/before-reset"}}, nil
		default:
			// The reset happened before this walk started, so waiting on the
			// second barrier proves the two walks are independent.
			<-releaseSecond
			return map[uint32][]string{42: {"/usr/bin/after-reset"}}, nil
		}
	})
	defer func() {
		if releaseOnce.CompareAndSwap(false, true) {
			close(releaseSecond)
		}
	}()

	firstResult := make(chan []string, 1)
	go func() {
		processPaths, err := searcher.scanProcessPaths(7)
		if err != nil {
			firstResult <- nil
			return
		}
		firstResult <- processPaths[42]
	}()

	select {
	case <-firstStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the first lookup never started its scan")
	}

	// The reset lands while the first walk is still blocked.
	searcher.ResetCache()

	secondResult := make(chan []string, 1)
	go func() {
		processPaths, err := searcher.scanProcessPaths(7)
		if err != nil {
			secondResult <- nil
			return
		}
		secondResult <- processPaths[42]
	}()

	require.Eventually(t, func() bool { return scans.Load() == 2 }, 2*time.Second, time.Millisecond,
		"a lookup after the reset joined the pre-reset walk instead of starting its own")

	close(releaseFirst)
	close(releaseSecond)
	releaseOnce.Store(true)

	require.Equal(t, []string{"/usr/bin/before-reset"}, <-firstResult)
	require.Equal(t, []string{"/usr/bin/after-reset"}, <-secondResult,
		"the lookup after the reset was served the pre-reset snapshot")
}
