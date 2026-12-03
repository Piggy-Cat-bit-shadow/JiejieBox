//go:build windows

package systemconfig

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/x/list"
	"github.com/stretchr/testify/require"

	"golang.org/x/sys/windows/registry"
)

// The two halves of the Windows DNS refresh (sing-tun R4's precondition).
//
// The interface monitor no longer compares resolver lists, so a resolver or search-domain change
// that leaves the default interface alone produces no interface callback. The source has to learn
// about it on its own; these tests pin both that the notification works and that the source reacts
// to it.

func TestRegistryWatcherNotifiesOnAValueChange(t *testing.T) {
	keyPath := fmt.Sprintf(`Software\JiejieBox\b22-watch-%d`, os.Getpid())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.ALL_ACCESS)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = key.Close()
		_ = registry.DeleteKey(registry.CURRENT_USER, keyPath)
	})

	var (
		access  sync.Mutex
		changes int
	)
	watcher, err := newRegistryWatcher(registry.CURRENT_USER, []string{keyPath}, func() {
		access.Lock()
		changes++
		access.Unlock()
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = watcher.Close()
	})

	require.NoError(t, key.SetStringValue("NameServer", "192.0.2.53"))
	require.Eventually(t, func() bool {
		access.Lock()
		defer access.Unlock()
		return changes > 0
	}, 10*time.Second, 20*time.Millisecond, "a write under the watched key did not notify")
}

// TestSourceMarksTheCachedConfigurationStaleOnADNSChange is the wiring assertion: the notification
// callback the source installs must invalidate the cache, otherwise the watcher would be a signal
// that nothing reads.
func TestSourceMarksTheCachedConfigurationStaleOnADNSChange(t *testing.T) {
	var (
		watcherCallback func()
		watcherClosed   bool
	)
	previousFactory := dnsConfigurationWatcherFactory
	t.Cleanup(func() {
		dnsConfigurationWatcherFactory = previousFactory
	})
	dnsConfigurationWatcherFactory = func(callback func()) (dnsConfigurationWatcher, error) {
		watcherCallback = callback
		return &fakeDNSConfigurationWatcher{onClose: func() { watcherClosed = true }}, nil
	}

	source := &Source{}
	source.startDNSWatcher()
	require.NotNil(t, watcherCallback, "the source did not install a DNS configuration watcher")
	require.False(t, source.watcherFailed)

	access := func() bool {
		source.access.Lock()
		defer source.access.Unlock()
		return source.stale
	}
	require.False(t, access())
	watcherCallback()
	require.True(t, access(), "the watcher's notification did not mark the cached DNS configuration stale")

	require.NoError(t, source.Close())
	require.True(t, watcherClosed, "Close did not release the DNS configuration watcher")
}

// TestSourceReReadsOnlyWhenSomethingInvalidatedTheCache asserts the cache contract around the
// watcher: an untouched cache is served, an invalidated one is not, and a source that could not
// install the notification never serves one.
func TestSourceReReadsOnlyWhenSomethingInvalidatedTheCache(t *testing.T) {
	cached := &Config{Servers: defaultServers}
	var callbacks list.List[tun.DefaultInterfaceUpdateCallback]
	source := &Source{config: cached}
	source.updateCallback = callbacks.PushBack(func(*control.Interface, int) {})
	t.Cleanup(func() {
		source.access.Lock()
		source.updateCallback = nil
		source.access.Unlock()
	})

	require.Same(t, cached, source.Configuration(), "an untouched cache was re-read")

	source.stale = true
	reRead := source.Configuration()
	require.NotSame(t, cached, reRead, "an invalidated cache was served")

	source.config = cached
	source.watcherFailed = true
	require.NotSame(t, cached, source.Configuration(),
		"a source without a working notification served a cache nothing can invalidate")
	require.True(t, source.watcherFailed, "the fallback must not clear the failure flag")
}

type fakeDNSConfigurationWatcher struct {
	onClose func()
}

func (w *fakeDNSConfigurationWatcher) Close() error {
	if w.onClose != nil {
		w.onClose()
	}
	return nil
}
