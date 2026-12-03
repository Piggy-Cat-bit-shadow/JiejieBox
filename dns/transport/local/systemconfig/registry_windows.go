package systemconfig

import (
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The registry keys that hold the per-interface DNS server configuration. A write to any of them is
// the notification that the resolver list changed; GetAdaptersAddresses, which readConfig uses,
// reflects the same values.
const registryDNSNotifyFilter = windows.REG_NOTIFY_CHANGE_NAME | windows.REG_NOTIFY_CHANGE_LAST_SET

var dnsRegistryPaths = []string{
	`SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces`,
	`SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\Interfaces`,
}

// registryWatcher turns a write under the watched keys into a callback.
//
// Windows has no single "DNS changed" event; the configuration lives in these registry keys, and
// RegNotifyChangeKeyValue on their subtree is the platform's own way to observe a change. The root
// is a parameter so the notification path can be exercised against a key the test owns instead of
// reconfiguring the machine the test runs on.
type registryWatcher struct {
	keys   []registry.Key
	events []windows.Handle
	done   chan struct{}
}

func newRegistryWatcher(root registry.Key, paths []string, callback func()) (*registryWatcher, error) {
	closeEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, E.Cause(err, "create event")
	}
	watcher := &registryWatcher{
		events: []windows.Handle{closeEvent},
		done:   make(chan struct{}),
	}
	for _, path := range paths {
		var key registry.Key
		key, err = registry.OpenKey(root, path, registry.NOTIFY)
		if err != nil {
			watcher.release()
			return nil, E.Cause(err, "open registry key ", path)
		}
		watcher.keys = append(watcher.keys, key)
		var event windows.Handle
		event, err = windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			watcher.release()
			return nil, E.Cause(err, "create event")
		}
		watcher.events = append(watcher.events, event)
		err = windows.RegNotifyChangeKeyValue(windows.Handle(key), true, registryDNSNotifyFilter, event, true)
		if err != nil {
			watcher.release()
			return nil, E.Cause(err, "watch registry key ", path)
		}
	}
	go watcher.loop(callback)
	return watcher, nil
}

func (w *registryWatcher) loop(callback func()) {
	defer close(w.done)
	for {
		event, err := windows.WaitForMultipleObjects(w.events, false, windows.INFINITE)
		if err != nil {
			return
		}
		index := int(event - windows.WAIT_OBJECT_0)
		if index == 0 {
			return
		}
		err = windows.RegNotifyChangeKeyValue(windows.Handle(w.keys[index-1]), true, registryDNSNotifyFilter, w.events[index], true)
		if err != nil {
			return
		}
		callback()
	}
}

func (w *registryWatcher) Close() error {
	windows.SetEvent(w.events[0])
	<-w.done
	w.release()
	return nil
}

func (w *registryWatcher) release() {
	for _, key := range w.keys {
		key.Close()
	}
	for _, event := range w.events {
		windows.CloseHandle(event)
	}
}
