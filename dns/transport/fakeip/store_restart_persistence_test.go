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
