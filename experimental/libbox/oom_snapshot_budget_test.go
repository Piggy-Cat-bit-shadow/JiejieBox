//go:build darwin || linux || windows

package libbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sagernet/sing-box/daemon"
)

// TestOOMSnapshotPayloadLightAndFullSets pins the production OOMRecorderOptions wiring. A reset
// or pressure snapshot gets the light bundle (goroutine profile + runtimeinfo) only; the full
// six-profile bundle is what manual WriteReport takes.
func TestOOMSnapshotPayloadLightAndFullSets(t *testing.T) {
	options := OOMRecorderOptions(&daemon.StartedService{})
	if options.LightSnapshotCallback == nil {
		t.Fatal("OOMRecorderOptions must provide the light automatic snapshot callback")
	}
	if options.SnapshotCallback == nil {
		t.Fatal("OOMRecorderOptions must keep the full manual snapshot callback")
	}
	const prefix = "snapshot-7-reset"

	lightDir := t.TempDir()
	options.LightSnapshotCallback(lightDir, prefix)
	for _, name := range []string{
		prefix + ".goroutine.pb",
		prefix + ".runtime.json",
	} {
		info, err := os.Stat(filepath.Join(lightDir, name))
		if err != nil {
			t.Fatalf("light bundle is missing %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("light bundle wrote empty %s", name)
		}
	}
	for _, name := range []string{
		prefix + ".allocs.pb",
		prefix + ".block.pb",
		prefix + ".heap.pb",
		prefix + ".mutex.pb",
		prefix + ".threadcreate.pb",
		prefix + ".connections.json",
	} {
		if _, err := os.Stat(filepath.Join(lightDir, name)); !os.IsNotExist(err) {
			t.Fatalf("light bundle unexpectedly wrote %s (err=%v)", name, err)
		}
	}

	fullDir := t.TempDir()
	options.SnapshotCallback(fullDir, prefix)
	for _, name := range []string{
		prefix + ".allocs.pb",
		prefix + ".block.pb",
		prefix + ".goroutine.pb",
		prefix + ".heap.pb",
		prefix + ".mutex.pb",
		prefix + ".threadcreate.pb",
		prefix + ".runtime.json",
	} {
		info, err := os.Stat(filepath.Join(fullDir, name))
		if err != nil {
			t.Fatalf("full bundle is missing %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("full bundle wrote empty %s", name)
		}
	}
}
