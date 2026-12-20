package fakeip

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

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

// r22StartFailureStorage is a real in-memory FakeIP storage with scripted Reset/retire failures.
// It models a storage that still serves its old mapping/retirement state after a failed write;
// the CacheFile is represented by the small adapter below because Store.Start only asks the
// context for the CacheFile capability and StoreFakeIP.
type r22StartFailureStorage struct {
	*MemoryStorage
	metadata  *adapter.FakeIPMetadata
	resetErr  error
	retireErr error
}

func (s *r22StartFailureStorage) FakeIPMetadata() *adapter.FakeIPMetadata {
	if s.metadata == nil {
		return nil
	}
	copied := *s.metadata
	return &copied
}

func (s *r22StartFailureStorage) FakeIPSaveMetadata(*adapter.FakeIPMetadata) error { return nil }

func (s *r22StartFailureStorage) FakeIPRetireInterval(interval adapter.FakeIPIssuanceInterval) error {
	if s.retireErr != nil {
		return s.retireErr
	}
	return s.MemoryStorage.FakeIPRetireInterval(interval)
}

func (s *r22StartFailureStorage) FakeIPReset() error {
	if s.resetErr != nil {
		return s.resetErr
	}
	return s.MemoryStorage.FakeIPReset()
}

type r22StartFailureCacheFile struct {
	adapter.CacheFile
	storage *r22StartFailureStorage
}

func (c *r22StartFailureCacheFile) StoreFakeIP() bool { return true }
func (c *r22StartFailureCacheFile) FakeIPMetadata() *adapter.FakeIPMetadata {
	return c.storage.FakeIPMetadata()
}
func (c *r22StartFailureCacheFile) FakeIPSaveMetadata(metadata *adapter.FakeIPMetadata) error {
	return c.storage.FakeIPSaveMetadata(metadata)
}
func (c *r22StartFailureCacheFile) FakeIPStore(address netip.Addr, domain string) error {
	return c.storage.FakeIPStore(address, domain)
}
func (c *r22StartFailureCacheFile) FakeIPLoad(address netip.Addr) (string, bool) {
	return c.storage.FakeIPLoad(address)
}
func (c *r22StartFailureCacheFile) FakeIPLoadDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	return c.storage.FakeIPLoadDomain(domain, isIPv6)
}
func (c *r22StartFailureCacheFile) FakeIPRetireInterval(interval adapter.FakeIPIssuanceInterval) error {
	return c.storage.FakeIPRetireInterval(interval)
}
func (c *r22StartFailureCacheFile) FakeIPRetired() []adapter.FakeIPIssuanceInterval {
	return c.storage.FakeIPRetired()
}
func (c *r22StartFailureCacheFile) FakeIPReset() error { return c.storage.FakeIPReset() }

// Round 22 audit: Store.Start discarded both FakeIPRetireInterval errors and the FakeIPReset
// error. A failed reset leaves the previous generation's mappings and cursor alive while the new
// Store has already chosen its new ranges/cursors. With overlapping ranges Lookup then rewrites an
// old address to the previous domain, and Create can even return the old mapping's address outside
// the new range. A failed retirement write loses the only cross-process proof of old issuance.
// These failures must stop Start instead of serving a half-migrated store.
func TestR22StartDoesNotIgnoreResetOrRetireFailures(t *testing.T) {
	oldRange := netip.MustParsePrefix("198.18.0.0/24")
	oldAddress := netip.MustParseAddr("198.18.0.5")

	t.Run("reset", func(t *testing.T) {
		storage := &r22StartFailureStorage{
			MemoryStorage: NewMemoryStorage(),
			metadata: &adapter.FakeIPMetadata{
				Inet4Range:   oldRange,
				Inet4Current: oldAddress,
			},
			resetErr: errors.New("injected reset failure"),
		}
		require.NoError(t, storage.FakeIPStore(oldAddress, "old.example"))
		ctx := service.ContextWith[adapter.CacheFile](context.Background(), &r22StartFailureCacheFile{storage: storage})
		store := NewStore(ctx, logger.NOP(), netip.MustParsePrefix("198.18.0.0/25"), netip.Prefix{})

		err := store.Start()
		require.Error(t, err, "a failed FakeIPReset must not be ignored")
		require.Contains(t, err.Error(), "reset")
		if err == nil {
			domain, loaded := store.Lookup(oldAddress)
			require.True(t, loaded, "unfixed path: old mapping survives the failed reset")
			require.Equal(t, "old.example", domain)
		}
	})

	t.Run("retire", func(t *testing.T) {
		storage := &r22StartFailureStorage{
			MemoryStorage: NewMemoryStorage(),
			metadata: &adapter.FakeIPMetadata{
				Inet4Range:   oldRange,
				Inet4Current: oldAddress,
			},
			retireErr: errors.New("injected retire failure"),
		}
		ctx := service.ContextWith[adapter.CacheFile](context.Background(), &r22StartFailureCacheFile{storage: storage})
		store := NewStore(ctx, logger.NOP(), netip.MustParsePrefix("198.19.0.0/24"), netip.Prefix{})

		err := store.Start()
		require.Error(t, err, "a failed FakeIPRetireInterval must not be ignored")
		require.Contains(t, err.Error(), "retire")
	})
}

// Round 22 attack test: a burst of distinct names against one small pool must not alias two live
// names to one address, must stop at the pool's issuable capacity under the default refuse policy,
// and every successful address must still reverse-map to the name that received it. The allocation
// lock is the only thing making the check-then-allocate sequence atomic; this drives it with many
// goroutines instead of the author's serial cases.
func TestR22FakeIPConcurrentBurstCannotAliasPastCapacity(t *testing.T) {
	prefix := netip.MustParsePrefix("198.18.0.0/24")
	store := NewStore(context.Background(), logger.NOP(), prefix, netip.Prefix{})
	require.NoError(t, store.Start())
	t.Cleanup(func() { require.NoError(t, store.Close()) })

	type result struct {
		address netip.Addr
		domain  string
		err     error
	}
	const callers = 600
	results := make(chan result, callers)
	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	for index := range callers {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			domain := fmt.Sprintf("burst-%d.example", index)
			address, err := store.Create(domain, false)
			results <- result{address: address, domain: domain, err: err}
		}()
	}
	close(start)
	waitGroup.Wait()
	close(results)

	owners := make(map[netip.Addr]string)
	failures := 0
	for result := range results {
		if result.err != nil {
			failures++
			continue
		}
		require.True(t, prefix.Contains(result.address))
		require.NotEqual(t, prefix.Addr(), result.address)
		require.NotEqual(t, netip.MustParseAddr("198.18.0.255"), result.address)
		previous, aliased := owners[result.address]
		require.False(t, aliased, "two live names were issued the same address: %s vs %s", previous, result.domain)
		owners[result.address] = result.domain
		domain, loaded := store.Lookup(result.address)
		require.True(t, loaded)
		require.Equal(t, result.domain, domain)
	}
	// A /24 excludes its network and broadcast addresses, and the first-issuable walk starts at .2.
	require.Len(t, owners, 253, "the default refuse policy must stop at the issuable pool capacity")
	require.Equal(t, callers-253, failures,
		"every allocation after the pool is exhausted must be refused, not only the first wrap")
}
