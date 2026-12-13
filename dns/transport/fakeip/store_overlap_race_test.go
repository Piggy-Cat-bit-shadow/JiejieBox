package fakeip

import (
	"fmt"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sagernet/sing-box/adapter"
)

// TestR79CachedHitsAndFreshAllocationAfterOverlapReload pins the one-lock invariant of Create.
//
// The scenario is the real one: a wider generation filled part of the pool, the range then narrowed
// so the new generation inherits protected intervals, and traffic now mixes cache HITS for one
// domain with FRESH allocations. Both paths reach the same per-address "already issued" sets - the
// hit records the address it returns, the fresh allocation searches past everything recorded - so
// they have to run under the same lock.
//
// It failed under `-race` while write/recheck/record ran under a second mutex and the search ran
// under `addressAccess`: markIssued wrote inet4Issued under one and skipProtected read it under the
// other. The fix is to hold `addressAccess` for the whole decision, which is what this test keeps
// honest: it fails as a data race, not as a wrong answer.
func TestR79CachedHitsAndFreshAllocationAfterOverlapReload(t *testing.T) {
	ledger := adapter.NewFakeIPIssuanceLedger()
	previous := newOverlapStore(t, ledger, netip.MustParsePrefix("198.18.0.0/15"))
	require.NoError(t, previous.Start())
	_, err := previous.Create("previous.example", false)
	require.NoError(t, err)
	require.NoError(t, previous.Close())

	current := newOverlapStore(t, ledger, netip.MustParsePrefix("198.18.0.0/24"))
	require.NoError(t, current.Start())
	defer current.Close()
	require.NotEmpty(t, current.inet4Protected)
	hotAddress, err := current.Create("hot.example", false)
	require.NoError(t, err)

	start := make(chan struct{})
	errs := make(chan error, 2)
	go func() {
		<-start
		for round := 0; round < 240; round++ {
			address, err := current.Create("hot.example", false)
			if err != nil || address != hotAddress {
				errs <- fmt.Errorf("cached Create: %v %v", address, err)
				return
			}
		}
		errs <- nil
	}()
	go func() {
		<-start
		for round := 0; round < 100; round++ {
			if _, err := current.Create(fmt.Sprintf("fresh-%d.example", round), false); err != nil {
				errs <- err
				return
			}
		}
		errs <- nil
	}()
	close(start)
	firstErr, secondErr := <-errs, <-errs
	require.NoError(t, firstErr)
	require.NoError(t, secondErr)
}
