package fakeip

// MH03's counter-example: a metadata write that never landed cannot make the next generation
// re-issue an address the previous one already handed out.
//
// # Why the existing restart test is not this case
//
// TestStoreRestartWithoutCloseSkipsIssuedAddresses covers the ordinary crash: the process dies after
// a reservation reached the disk, the addresses queued by FakeIPStoreAsync are lost, and the restart
// resumes past them. That passes because the cursor was written a whole window ahead.
//
// It does not cover the write that was REFUSED. The reservation is the only place Create writes
// metadata, and its error path decides whether an address may still be issued in the generation
// whose reservation failed. Handing one out anyway would put the resume cursor behind a live
// address, and the next generation would re-issue it to a different host - exactly the defect MH03
// names.
//
// So this test stages the refusal directly: the storage layer is wrapped so the SECOND reservation
// fails, the addresses issued before it are recorded, and a fresh store over the SAME cache file
// must not re-issue any of them.

import (
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// refusingStorage delegates every call to the real storage and refuses exactly one
// FakeIPSaveMetadata call, so "the write did not land" can be staged without a real crash.
//
// It refuses ONE call rather than every call after a point: the store's own Close saves metadata, and
// a wrapper that kept refusing would fail the cleanup assertion instead of the behaviour under test.
type refusingStorage struct {
	adapter.FakeIPStorage

	access   sync.Mutex
	calls    int
	refuseAt int
	refused  int
}

func (s *refusingStorage) FakeIPSaveMetadata(metadata *adapter.FakeIPMetadata) error {
	s.access.Lock()
	s.calls++
	refuse := s.calls == s.refuseAt
	if refuse {
		s.refused++
	}
	s.access.Unlock()
	if refuse {
		return errors.New("simulated interrupted metadata write")
	}
	return s.FakeIPStorage.FakeIPSaveMetadata(metadata)
}

func (s *refusingStorage) state() (calls, refused int) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.calls, s.refused
}

// TestARefusedMetadataSaveIssuesNoAddressAndTheRestartDoesNotReissue is MH03's required
// counter-example: the write is interrupted, the store restarts, and the old address must not be
// treated as new.
func TestARefusedMetadataSaveIssuesNoAddressAndTheRestartDoesNotReissue(t *testing.T) {
	store, _, storeCtx := newStoreWithCacheFile(t)

	// The first Create reserves a window and saves; the reserve that FOLLOWS that window is refused.
	store.storage = &refusingStorage{FakeIPStorage: store.storage, refuseAt: 2}

	seen := make(map[string]struct{})
	var issued []string
	var failure error
	// A window's worth of addresses come from the first reservation; the Create that exhausts it
	// needs the refused one, so the failure is reached inside one window.
	for index := 0; index < reservedAddressCount+2; index++ {
		var address netip.Addr
		address, err := store.Create(fmt.Sprintf("host-%d.example", index), false)
		if err != nil {
			failure = err
			break
		}
		seen[address.String()] = struct{}{}
		issued = append(issued, address.String())
	}

	require.Error(t, failure,
		"the Create whose reservation was refused returned no error: an address was handed out whose "+
			"cursor is not on disk, which is the state that makes the next generation re-issue it")
	require.Contains(t, failure.Error(), "simulated interrupted metadata write",
		"the failure must be the refused write, not something else")
	require.Len(t, issued, reservedAddressCount,
		"the window's own addresses must still have been issued before the reservation that follows it")

	wrapper, isWrapper := store.storage.(*refusingStorage)
	require.True(t, isWrapper)
	calls, refused := wrapper.state()
	require.Equal(t, 2, calls, "exactly the two reservations must have been attempted")
	require.Equal(t, 1, refused, "exactly one save must have been refused")

	// A NEW store over the same cache file is the restart a crash would have produced. It shares the
	// open cache file with the first store, which is what the ordinary restart test does too.
	restarted := NewStore(
		storeCtx,
		logger.NOP(),
		netip.MustParsePrefix(testInet4RangeText),
		netip.MustParsePrefix(testInet6RangeText),
	)
	require.NoError(t, restarted.Start())
	t.Cleanup(func() { _ = restarted.Close() })

	for _, name := range []string{"after-restart-1.example", "after-restart-2.example"} {
		address, err := restarted.Create(name, false)
		require.NoError(t, err)
		_, reused := seen[address.String()]
		require.False(t, reused,
			"the restarted store re-issued %s to %q, which the previous generation had already handed "+
				"out: the refused reservation left the resume cursor behind a live address",
			address.String(), name)
	}
}
