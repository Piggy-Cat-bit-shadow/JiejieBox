//go:build unix

package artifact

// B3 — an mmap reader across an update and a collection.
//
// This is the Unix half of the lease contract: a version that is mapped by a live reader must
// survive Collect even though it is no longer the newest, and the mapping must stay readable after
// the lease is dropped and the directory is removed. Windows cannot run this test (an open mapping
// means the file cannot be removed at all); it is delivered for the Unix integration run:
//
//	go test ./common/artifact -run TestAnMMapReaderSurvivesUpdateAndCollection -count=1 -v
//
// Required environment: any Linux or Darwin host, Go toolchain as in the window handoff. The
// test is silent when it cannot map (e.g. an unusual filesystem); it must not be counted as a
// pass on a platform where it skipped.

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAnMMapReaderSurvivesUpdateAndCollection(t *testing.T) {
	store, err := Open(t.TempDir())
	require.NoError(t, err)

	first, err := store.Commit("geosite", manifestFor(0, ""), strings.NewReader("domain:mapped.example"))
	require.NoError(t, err)
	firstID := first.ID()

	file, err := first.Open()
	require.NoError(t, err)
	info, err := file.Stat()
	require.NoError(t, err)
	// The fixture must be a real, non-empty file before a mapping error can mean anything: a
	// truncated or replaced file also fails the mapping, and only the size tells them apart.
	require.True(t, info.Mode().IsRegular(), "the committed version must open as a regular file")
	require.Positive(t, info.Size(), "the committed version must not be empty")
	mapped, err := syscall.Mmap(int(file.Fd()), 0, int(info.Size()), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		_ = file.Close()
		if mmapUnsupported(err) {
			t.Skipf("mmap is not available on this filesystem: %v. This is a SKIP, not a pass.", err)
		}
		t.Fatalf("mmap failed for a reason other than an unsupported filesystem: %v", err)
	}
	mappedCopy := string(mapped)
	require.Equal(t, "domain:mapped.example", mappedCopy)

	// A newer version appears while the old one is mapped. The lease is what keeps the directory.
	time.Sleep(time.Millisecond)
	newer, err := store.Commit("geosite", manifestFor(0, ""), strings.NewReader("domain:newer.example"))
	require.NoError(t, err)
	newer.Release()
	require.NoError(t, store.Collect("geosite"))
	require.FileExists(t, first.Path(), "a mapped version must not be removed by Collect")

	require.Equal(t, "domain:mapped.example", string(mapped),
		"the mapped bytes must still be the published ones after an update")

	first.Release()
	require.NoError(t, store.Collect("geosite"))
	_, statErr := os.Stat(first.dir)
	require.ErrorIs(t, statErr, os.ErrNotExist, "after the lease is dropped the version is collectable")
	require.Equal(t, "domain:mapped.example", string(mapped),
		"a mapping outlives the directory name: it stays readable until munmap")

	require.NoError(t, syscall.Munmap(mapped))
	require.NoError(t, file.Close())
	require.NotEmpty(t, firstID)

	loaded, err := store.Load("geosite")
	require.NoError(t, err)
	require.NotEqual(t, firstID, loaded.ID())
	loaded.Release()
}

// mmapUnsupported reports whether err means this filesystem cannot map a file, which is the only
// condition the mapping test may skip on. Resource exhaustion and access denial are failures.
func mmapUnsupported(err error) bool {
	if err == nil {
		return false
	}
	// EINVAL is deliberately absent: it is what a zero-length or truncated mapping returns, and a
	// fixture that mapped a truncated file would otherwise report itself as an unsupported
	// filesystem. A filesystem that really cannot map is expected to say so with one of these.
	for _, target := range []error{syscall.ENODEV, syscall.EOPNOTSUPP, syscall.ENOTSUP} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
