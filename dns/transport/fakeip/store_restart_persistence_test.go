package fakeip

// R78 / 936a7bcd2 at the REAL entry: does a mapping that Create SUCCESSFULLY returned survive an
// abnormal exit that happens before the background flusher runs?
//
// # Why the existing restart tests do not answer it
//
// TestStoreRestartWithoutCloseSkipsIssuedAddresses and TestARefusedMetadataSaveIssuesNoAddress...
// both pass today, and both restate the SAME half of the contract: the cursor is reserved a whole
// window ahead, so a crash cannot make the next generation RE-ISSUE an address. They never ask
// whether the next generation can still recover the MAPPING. `store_interrupted_write_test.go` even
// says it outright - "the addresses queued by FakeIPStoreAsync are lost" - and treats that as
// expected.
//
// R78's criterion is the other half: after Create returns successfully, an exit before the
// background flush must not lose the domain<->address mapping. The address was already handed to an
// application; the client holds it for a DNS TTL that spans a daemon restart, and a mapping the
// router cannot recover turns a synthetic destination into either a real dial or a refusal.
//
// # Why the crash has to be a subprocess
//
// In-process, the pending batch is still reachable, and closing the bbolt handle by hand leaves it
// in the same object. A real abnormal exit cannot be simulated that way: the only faithful model of
// "Create returned, then the process died before the flusher woke" is a process that returns from
// Create and calls os.Exit, with no Close, no scope drain and no Flush. That is what the child does.
//
// The child is this same test binary, re-executed with an environment marker (the standard Go
// helper-process pattern), so the fixture is the production wiring: cachefile.New -> Start ->
// fakeip.NewStore over that cache file -> Create.

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/experimental/cachefile"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

const (
	restartChildMarker = "SING_BOX_FAKEIP_RESTART_CHILD"
	restartChildPath   = "SING_BOX_FAKEIP_RESTART_PATH"
	restartChildDomain = "restart.example"
	// The result line the child prints before exiting. A plain stdout marker keeps the parent from
	// having to depend on the child's test log format.
	restartChildResult = "RESTART_CHILD_RESULT"
)

// TestAMappingCreatedBeforeAnAbnormalExitSurvivesARestart is R78/936a7bcd2's primary criterion.
func TestAMappingCreatedBeforeAnAbnormalExitSurvivesARestart(t *testing.T) {
	if os.Getenv(restartChildMarker) == "1" {
		runRestartChild()
		return
	}

	path := filepath.Join(t.TempDir(), "cache.db")
	child := exec.Command(os.Args[0], "-test.run=^TestAMappingCreatedBeforeAnAbnormalExitSurvivesARestart$")
	child.Env = append(os.Environ(),
		restartChildMarker+"=1",
		restartChildPath+"="+path,
	)
	output, err := child.CombinedOutput()
	require.NoError(t, err, "the child that allocates and then exits abnormally failed:\n%s", output)

	address := parseRestartChildAddress(t, string(output))

	// The process is gone. Reopen the same cache file through the same production wiring and ask
	// the question the router will ask: which domain did this address stand for?
	reopenedContext, closeReopened := openRestartCacheFile(t, path)
	defer closeReopened()
	restarted := NewStore(
		reopenedContext,
		logger.NOP(),
		netip.MustParsePrefix(testInet4RangeText),
		netip.MustParsePrefix(testInet6RangeText),
	)
	require.NoError(t, restarted.Start())
	t.Cleanup(func() { _ = restarted.Close() })

	domain, loaded := restarted.Lookup(address)
	require.True(t, loaded,
		"the child got %v from Create and exited before the background flush; after the restart the "+
			"mapping is gone, so the address a client is still holding cannot be attributed. This is "+
			"the persistence gap R78/936a7bcd2 asks about: the cursor is reserved a window ahead, so "+
			"the address is not re-issued, but %q cannot be recovered for it", address, restartChildDomain)
	require.Equal(t, restartChildDomain, domain)

	// The same question in the other direction, which is what the next DNS query asks.
	loadedDomainAddress, loadedDomain := restarted.storage.FakeIPLoadDomain(restartChildDomain, false)
	require.True(t, loadedDomain,
		"the restarted store cannot resolve %q to its issued address either", restartChildDomain)
	require.Equal(t, address, loadedDomainAddress)
}

// openRestartCacheFile opens a cache file the way the box does at startup.
func openRestartCacheFile(t *testing.T, path string) (context.Context, func()) {
	t.Helper()
	baseContext := context.Background()
	cacheFile := cachefile.New(
		baseContext,
		logger.NOP(),
		option.CacheFileOptions{
			Enabled:     true,
			Path:        path,
			StoreFakeIP: true,
		},
	)
	scope := adapter.NewScope(baseContext, log.NewNOPFactory().Logger())
	require.NoError(t, cacheFile.Start(adapter.StartStateInitialize, scope))
	return service.ContextWith[adapter.CacheFile](baseContext, cacheFile), func() {
		require.NoError(t, scope.Close())
	}
}

// runRestartChild is the child: allocate one mapping, prove it is visible in this process, print it
// and exit WITHOUT any of the paths that would flush it.
func runRestartChild() {
	path := os.Getenv(restartChildPath)
	baseContext := context.Background()
	cacheFile := cachefile.New(
		baseContext,
		logger.NOP(),
		option.CacheFileOptions{
			Enabled:     true,
			Path:        path,
			StoreFakeIP: true,
		},
	)
	scope := adapter.NewScope(baseContext, log.NewNOPFactory().Logger())
	if err := cacheFile.Start(adapter.StartStateInitialize, scope); err != nil {
		fmt.Printf("%s error=%v\n", restartChildResult, err)
		os.Exit(1)
	}
	store := NewStore(
		service.ContextWith[adapter.CacheFile](baseContext, cacheFile),
		logger.NOP(),
		netip.MustParsePrefix(testInet4RangeText),
		netip.MustParsePrefix(testInet6RangeText),
	)
	if err := store.Start(); err != nil {
		fmt.Printf("%s error=%v\n", restartChildResult, err)
		os.Exit(1)
	}
	address, err := store.Create(restartChildDomain, false)
	if err != nil {
		fmt.Printf("%s error=%v\n", restartChildResult, err)
		os.Exit(1)
	}
	// In-memory visibility only: this proves the allocation succeeded, NOT that it reached the disk.
	if domain, loaded := store.Lookup(address); !loaded || domain != restartChildDomain {
		fmt.Printf("%s error=the child cannot see its own mapping\n", restartChildResult)
		os.Exit(1)
	}
	fmt.Printf("%s address=%v\n", restartChildResult, address)
	// The abnormal exit: no store.Close, no scope.Close, no cache Flush. A process killed here has
	// exactly this durable state.
	os.Exit(0)
}

// parseRestartChildAddress extracts the address the child printed.
func parseRestartChildAddress(t *testing.T, output string) netip.Addr {
	t.Helper()
	var otherResultLines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		field, found := strings.CutPrefix(line, restartChildResult+" ")
		if !found {
			continue
		}
		if value, isAddress := strings.CutPrefix(field, "address="); isAddress {
			address, err := netip.ParseAddr(value)
			require.NoError(t, err, "the child printed an unparseable address: %q", value)
			return address
		}
		otherResultLines = append(otherResultLines, line)
	}
	require.Failf(t, "the child printed no address",
		"child output:\n%s\nother result lines: %v", output, otherResultLines)
	return netip.Addr{}
}

// fakeIPStoreAsync reaches the legacy staging entry point where the storage still has it. It was
// removed from adapter.FakeIPStorage when the store moved to the synchronous FakeIPStore; the
// wrappers in this file keep exercising the staged-versus-committed distinction through a type
// assertion so the regression remains meaningful for storages that implement the optional method.
func fakeIPStoreAsync(storage adapter.FakeIPStorage, address netip.Addr, domain string) {
	type asyncFakeIPStorage interface {
		FakeIPStoreAsync(address netip.Addr, domain string, logger logger.Logger)
	}
	if asyncStorage, ok := storage.(asyncFakeIPStorage); ok {
		asyncStorage.FakeIPStoreAsync(address, domain, logger.NOP())
		return
	}
	_ = storage.FakeIPStore(address, domain)
}

// r79StagedButFailedStorage is the R79 counterexample's storage: it accepts the mapping into the
// cache file's pending batch (FakeIPStoreAsync) and then reports the durable write as failed, which
// leaves a mapping that Create has NOT committed but that FakeIPLoadDomain can already answer from
// the staged batch.
type r79StagedButFailedStorage struct {
	adapter.FakeIPStorage
}

func (s *r79StagedButFailedStorage) FakeIPStore(address netip.Addr, domain string) error {
	fakeIPStoreAsync(s.FakeIPStorage, address, domain)
	return fmt.Errorf("forced write failure after staging the mapping")
}

// FakeIPLoadCommittedDomain mirrors the real storage: the wrapper's committed view is what the
// embedded cache file has on disk, not the staged batch this wrapper is injecting. Without it the
// store would treat the wrapper as a storage with no committed/staged distinction.
func (s *r79StagedButFailedStorage) FakeIPLoadCommittedDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	if loader, ok := s.FakeIPStorage.(fakeIPCommittedLoader); ok {
		return loader.FakeIPLoadCommittedDomain(domain, isIPv6)
	}
	return netip.Addr{}, false
}

func (s *r79StagedButFailedStorage) FakeIPLoadStagedDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	if loader, ok := s.FakeIPStorage.(fakeIPStagedLoader); ok {
		return loader.FakeIPLoadStagedDomain(domain, isIPv6)
	}
	return netip.Addr{}, false
}

func (s *r79StagedButFailedStorage) FakeIPLoadStagedAddress(address netip.Addr) (string, bool) {
	if loader, ok := s.FakeIPStorage.(fakeIPStagedLoader); ok {
		return loader.FakeIPLoadStagedAddress(address)
	}
	return "", false
}

// TestR79RetryCannotReturnAnUncommittedMapping: after FakeIPStore failed, a retry for the same domain
// must not answer success from the staged-only state. It either retries the write (and that write may
// succeed) or reports the failure again; a nil error here promises durability a restart cannot honour.
func TestR79RetryCannotReturnAnUncommittedMapping(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix(testInet4RangeText), netip.MustParsePrefix(testInet6RangeText))
	require.NoError(t, store.Start())
	store.storage = &r79StagedButFailedStorage{store.storage}
	_, err := store.Create("r79-retry.example", false)
	require.ErrorContains(t, err, "forced write failure")
	address, err := store.Create("r79-retry.example", false)
	require.Error(t, err, "Create reported success for the staged-only mapping %v after its write failed", address)
}

// r79FailOnceStorage fails the first FakeIPStore call (after staging it) and delegates the retry, so
// the same regression also proves the fix really writes the staged mapping again instead of merely
// failing twice.
type r79FailOnceStorage struct {
	adapter.FakeIPStorage
	failures    int
	attempts    int
	lastAddress netip.Addr
	lastDomain  string
}

func (s *r79FailOnceStorage) FakeIPStore(address netip.Addr, domain string) error {
	s.attempts++
	s.lastAddress = address
	s.lastDomain = domain
	if s.attempts <= s.failures {
		fakeIPStoreAsync(s.FakeIPStorage, address, domain)
		return fmt.Errorf("forced write failure after staging the mapping")
	}
	return s.FakeIPStorage.FakeIPStore(address, domain)
}

func (s *r79FailOnceStorage) FakeIPLoadCommittedDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	if loader, ok := s.FakeIPStorage.(fakeIPCommittedLoader); ok {
		return loader.FakeIPLoadCommittedDomain(domain, isIPv6)
	}
	return netip.Addr{}, false
}

func (s *r79FailOnceStorage) FakeIPLoadStagedDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	if loader, ok := s.FakeIPStorage.(fakeIPStagedLoader); ok {
		return loader.FakeIPLoadStagedDomain(domain, isIPv6)
	}
	return netip.Addr{}, false
}

func (s *r79FailOnceStorage) FakeIPLoadStagedAddress(address netip.Addr) (string, bool) {
	if loader, ok := s.FakeIPStorage.(fakeIPStagedLoader); ok {
		return loader.FakeIPLoadStagedAddress(address)
	}
	return "", false
}

// TestR79ARetryWritesTheStagedMappingAgain is the successful half: when the storage recovers, the
// second Create must re-issue the SAME staged mapping to the storage (not allocate another address
// and not return success without writing) before it reports success.
func TestR79ARetryWritesTheStagedMappingAgain(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix(testInet4RangeText), netip.MustParsePrefix(testInet6RangeText))
	require.NoError(t, store.Start())
	storage := &r79FailOnceStorage{FakeIPStorage: store.storage, failures: 1}
	store.storage = storage

	_, err := store.Create("r79-recover.example", false)
	require.ErrorContains(t, err, "forced write failure")
	address, err := store.Create("r79-recover.example", false)
	require.NoError(t, err, "the retry did not persist the staged mapping")
	require.Equal(t, 2, storage.attempts,
		"the retry returned success without asking the storage to write the staged mapping again")
	require.Equal(t, address, storage.lastAddress,
		"the retry wrote a different address from the one that was staged")
	require.Equal(t, "r79-recover.example", storage.lastDomain)
}

// TestR79AStagedTombstoneShadowsTheCommittedDomain is the third R79 counterexample: under wrap the
// same address A is rebound from old.example to new.example, the write fails, and the staged rebind
// already makes Lookup(A) answer new.example. A later Create(old.example) must not take the
// committed reverse record (old.example -> A) at face value: the address no longer belongs to it, so
// that is not a success it may report. It has to re-write (which fails here) or fail.
func TestR79AStagedTombstoneShadowsTheCommittedDomain(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix("198.18.0.0/30"), netip.Prefix{}, WithExhaustionPolicy(ExhaustionWrap))
	require.NoError(t, store.Start())
	const oldDomain, newDomain = "old.example", "new.example"
	address, err := store.Create(oldDomain, false)
	require.NoError(t, err)
	store.storage = &r79StagedButFailedStorage{store.storage}
	_, err = store.Create(newDomain, false)
	require.ErrorContains(t, err, "forced write failure")
	owner, loaded := store.Lookup(address)
	require.True(t, loaded)
	require.Equal(t, newDomain, owner, "the pending rebind must already shadow the old forward entry")
	_, err = store.Create(oldDomain, false)
	require.Error(t, err, "returning the old committed address succeeds while its forward lookup already names %s", newDomain)
}

// TestR79AStagedRemapShadowsTheCommittedAddress is the reverse-direction shadow: a staged write has
// moved the DOMAIN to a new address B while bbolt still says old.example -> A. Create must not hand
// out A from the committed record; it has to write B (which succeeds here) and report B.
func TestR79AStagedRemapShadowsTheCommittedAddress(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix("198.18.0.0/29"), netip.Prefix{})
	require.NoError(t, store.Start())
	addressA, err := store.Create("remap-old.example", false)
	require.NoError(t, err)
	addressB, err := store.Create("remap-other.example", false)
	require.NoError(t, err)
	require.NotEqual(t, addressA, addressB)
	// Stage a remap of the old domain to B without flushing it.
	fakeIPStoreAsync(store.storage, addressB, "remap-old.example")

	address, err := store.Create("remap-old.example", false)
	require.NoError(t, err, "the staged remap could not be written")
	require.Equal(t, addressB, address,
		"Create returned the stale committed %v although a staged write had moved the domain to %v", addressA, addressB)
	owner, loaded := store.Lookup(addressB)
	require.True(t, loaded)
	require.Equal(t, "remap-old.example", owner)
}

// TestR79AConcurrentRetryNeverReportsAFalseSuccess runs the retry of a failed write from two
// goroutines. Both must report the failure; neither may turn the staged state into a success, and
// -race must see no unsynchronised access. Repeated so a scheduler-dependent interleaving is not a
// single lucky pass.
func TestR79AConcurrentRetryNeverReportsAFalseSuccess(t *testing.T) {
	for iteration := range 12 {
		cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
		store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix("198.18.0.0/30"), netip.Prefix{}, WithExhaustionPolicy(ExhaustionWrap))
		require.NoError(t, store.Start())
		store.storage = &r79StagedButFailedStorage{store.storage}
		const domain = "r79-concurrent.example"
		errors := make([]error, 2)
		var wait sync.WaitGroup
		wait.Add(len(errors))
		for index := range errors {
			go func(index int) {
				defer wait.Done()
				_, errors[index] = store.Create(domain, false)
			}(index)
		}
		wait.Wait()
		for index, err := range errors {
			require.Error(t, err, "iteration %d goroutine %d: a concurrent Create reported success for a mapping whose write failed", iteration, index)
		}
		closeCache()
	}
}

// TestR79ARecoveredStorageRewritesTheShadowedMapping is the recovery half of the tombstone case: the
// storage comes back after the failed rebind, and Create must perform a real write (attempt count
// grows) instead of returning the stale committed address; whichever address it returns is then the
// one the forward lookup names.
func TestR79ARecoveredStorageRewritesTheShadowedMapping(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix("198.18.0.0/30"), netip.Prefix{}, WithExhaustionPolicy(ExhaustionWrap))
	require.NoError(t, store.Start())
	const oldDomain, newDomain = "recover-old.example", "recover-new.example"
	address, err := store.Create(oldDomain, false)
	require.NoError(t, err)
	storage := &r79FailOnceStorage{FakeIPStorage: store.storage, failures: 1}
	store.storage = storage
	_, err = store.Create(newDomain, false)
	require.ErrorContains(t, err, "forced write failure")
	owner, loaded := store.Lookup(address)
	require.True(t, loaded)
	require.Equal(t, newDomain, owner)

	rewritten, err := store.Create(oldDomain, false)
	require.NoError(t, err, "the recovered storage could not write the shadowed mapping again")
	require.Equal(t, 2, storage.attempts,
		"Create returned a committed address without writing again after the staged rebind shadowed it")
	owner, loaded = store.Lookup(rewritten)
	require.True(t, loaded)
	require.Equal(t, oldDomain, owner, "the address Create returned is not the one the rewrite made current")
}

// TestR79SuccessfulRetryRecordsTheIssuedAddress is the fourth R79 counterexample: the retry that
// finally writes a staged mapping returned the address successfully but skipped the ledger record the
// allocation path performs. A successful Create is a successful issuance, however it got there - first
// allocation, staged rewrite, or retry - so the cross-generation ledger must contain the address
// exactly like it does for a first-try success.
func TestR79SuccessfulRetryRecordsTheIssuedAddress(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	ledger := &adapter.FakeIPIssuanceLedger{}
	cacheContext = service.ContextWithPtr(cacheContext, ledger)
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix(testInet4RangeText), netip.MustParsePrefix(testInet6RangeText))
	require.NoError(t, store.Start())
	storage := &r79FailOnceStorage{FakeIPStorage: store.storage, failures: 1}
	store.storage = storage
	const retried = "retry-ledger.example"
	_, err := store.Create(retried, false)
	require.ErrorContains(t, err, "forced write failure")
	address, err := store.Create(retried, false)
	require.NoError(t, err)
	require.Equal(t, 2, storage.attempts)
	owner, found := store.Lookup(address)
	require.True(t, found)
	require.Equal(t, retried, owner)
	require.True(t, ledger.Issued(address),
		"a successful retry returned %v but did not record it in the cross-generation issuance ledger", address)
}

// TestR79ConcurrentRetryRecordsTheIssuedAddressOnce is the concurrency half of the ledger contract:
// two goroutines retry the same failed write, both may report the same address, and the ledger must
// contain it exactly once (recording is idempotent by design, but a duplicate interval would widen the
// refusal and a missing one is the counterexample above).
func TestR79ConcurrentRetryRecordsTheIssuedAddressOnce(t *testing.T) {
	cacheContext, closeCache := openRestartCacheFile(t, filepath.Join(t.TempDir(), "cache.db"))
	defer closeCache()
	ledger := &adapter.FakeIPIssuanceLedger{}
	cacheContext = service.ContextWithPtr(cacheContext, ledger)
	store := NewStore(cacheContext, logger.NOP(), netip.MustParsePrefix(testInet4RangeText), netip.MustParsePrefix(testInet6RangeText))
	require.NoError(t, store.Start())
	storage := &r79FailOnceStorage{FakeIPStorage: store.storage, failures: 1}
	store.storage = storage
	const domain = "retry-ledger-concurrent.example"
	_, err := store.Create(domain, false)
	require.ErrorContains(t, err, "forced write failure")

	addresses := make([]netip.Addr, 2)
	errors := make([]error, 2)
	var wait sync.WaitGroup
	wait.Add(len(addresses))
	for index := range addresses {
		go func(index int) {
			defer wait.Done()
			addresses[index], errors[index] = store.Create(domain, false)
		}(index)
	}
	wait.Wait()
	for index := range errors {
		require.NoError(t, errors[index], "goroutine %d lost the concurrent retry", index)
		require.Equal(t, addresses[0], addresses[index], "the concurrent retries returned different addresses")
	}
	require.True(t, ledger.Issued(addresses[0]), "the concurrent retry recorded no issuance for %v", addresses[0])
	covering := 0
	for _, interval := range ledger.IssuedIntervals() {
		if interval.Covers(addresses[0]) {
			covering++
		}
	}
	require.Equal(t, 1, covering, "the ledger holds %d intervals covering %v, want exactly one", covering, addresses[0])
}
