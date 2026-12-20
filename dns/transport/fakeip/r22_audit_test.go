package fakeip

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// r22CloseRaceStorage wraps the real memory storage and makes the FIRST metadata save wait
// until the test has observed whether a concurrent Create can slip in and advance the cursor.
type r22CloseRaceStorage struct {
	*MemoryStorage
	mu               sync.Mutex
	metadata         *adapter.FakeIPMetadata
	saves            int
	firstSaveStarted chan struct{}
	releaseFirstSave chan struct{}
	secondSaveDone   chan struct{}
	firstClaimed     atomic.Bool
}

func newR22CloseRaceStorage() *r22CloseRaceStorage {
	return &r22CloseRaceStorage{
		MemoryStorage:    NewMemoryStorage(),
		firstSaveStarted: make(chan struct{}),
		releaseFirstSave: make(chan struct{}),
		secondSaveDone:   make(chan struct{}),
	}
}

func (s *r22CloseRaceStorage) FakeIPMetadata() *adapter.FakeIPMetadata {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.metadata == nil {
		return nil
	}
	copied := *s.metadata
	return &copied
}

func (s *r22CloseRaceStorage) FakeIPSaveMetadata(metadata *adapter.FakeIPMetadata) error {
	if s.firstClaimed.CompareAndSwap(false, true) {
		close(s.firstSaveStarted)
		<-s.releaseFirstSave
	}
	s.mu.Lock()
	copied := *metadata
	s.metadata = &copied
	s.saves++
	if s.saves == 2 {
		close(s.secondSaveDone)
	}
	s.mu.Unlock()
	return nil
}

// Round 22 audit: Close snapshots the cursor under addressAccess but used to release that lock
// before persisting it. A Create that starts after the snapshot can advance and persist a newer
// cursor; Close then writes the older snapshot over it. A restart resumes from the older cursor
// and can re-issue an address that was already handed out (the exact wrong-destination hazard the
// reservation window exists to prevent).
func TestR22CloseAndCreateDoNotRegressThePersistedCursor(t *testing.T) {
	prefix := netip.MustParsePrefix("198.18.0.0/24")
	storage := newR22CloseRaceStorage()
	store := NewStore(context.Background(), logger.NOP(), prefix, netip.Prefix{})
	store.storage = storage
	store.inet4Current = prefix.Addr().Next()
	require.True(t, store.inet4Current.IsValid())

	closeDone := make(chan error, 1)
	go func() {
		closeDone <- store.Close()
	}()
	select {
	case <-storage.firstSaveStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("Close never reached the metadata save")
	}

	started := make(chan struct{})
	type createResult struct {
		address netip.Addr
		err     error
	}
	createDone := make(chan createResult, 1)
	go func() {
		close(started)
		address, err := store.Create("first.example", false)
		createDone <- createResult{address, err}
	}()
	<-started

	// In the broken order Create runs while Close is inside the save and finishes a newer save
	// first. In the fixed order it waits for Close to release addressAccess, so this select times
	// out and the test proceeds to release Close.
	select {
	case <-storage.secondSaveDone:
	case <-time.After(300 * time.Millisecond):
	}
	close(storage.releaseFirstSave)

	select {
	case err := <-closeDone:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return")
	}
	var first createResult
	select {
	case first = <-createDone:
	case <-time.After(5 * time.Second):
		t.Fatal("Create did not return")
	}
	require.NoError(t, first.err)
	require.True(t, prefix.Contains(first.address))

	persisted := storage.FakeIPMetadata()
	require.NotNil(t, persisted)

	// Simulate the restart from whatever Close+Create left on disk. The second generation starts
	// from the persisted cursor (with no active reservation) and must not hand the first
	// generation's still-live address to another name.
	restarted := NewStore(context.Background(), logger.NOP(), prefix, netip.Prefix{})
	restarted.storage = storage
	restarted.inet4Current = persisted.Inet4Current
	restarted.reservedCount = 0
	second, err := restarted.Create("second.example", false)
	require.NoError(t, err)
	require.NotEqual(t, first.address, second,
		"restart re-issued the first address after Close overwrote the newer cursor")
	domain, loaded := storage.FakeIPLoad(first.address)
	require.True(t, loaded)
	require.Equal(t, "first.example", domain,
		"the first generation's mapping must not be replaced by the restarted one")
}
