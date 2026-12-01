package dns

// The network manager is published by Start and read by exchange paths that can already be running.
//
// # Why this is a test and not a comment
//
// `box.New` builds the DNS router before it creates the network manager, so the value cannot be
// resolved at construction: Start publishes it, and Start runs inside the Box's scope start while a
// provider download triggered by that same start sequence is already resolving its own hostname
// through this client. That reaches `networkTransitionStable()` from the dialer's LookupFamilies
// goroutine, so a plain field was a data race under the Go memory model.
//
// # Why the timing here is explicit and not incidental
//
// The release gate found this only intermittently: `go test -race -count=1` on the root package
// failed in one Kernel release run and passed in the push Verify run on the very same commit. A
// once-through sample of a startup interleave is not a proof. This test forces the overlap - both
// goroutines start from one barrier and each runs many iterations - so the detector sees the
// interleave on every run instead of whenever the scheduler happens to produce it.

import (
	"context"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func TestTheNetworkManagerPublicationIsSynchronisedWithReaders(t *testing.T) {
	client := &Client{ctx: context.Background()}
	manager := &transitionSnapshotOnlyManager{}
	manager.stable.Store(true)

	const iterations = 2000
	released := make(chan struct{})
	var waitGroup sync.WaitGroup
	waitGroup.Add(2)

	// The writer: what Start does, once per iteration, so a racing read cannot "miss" it.
	go func() {
		defer waitGroup.Done()
		<-released
		for index := 0; index < iterations; index++ {
			client.publishNetworkManager(manager)
		}
	}()
	// The readers: both public read paths, which is what an in-flight exchange calls.
	go func() {
		defer waitGroup.Done()
		<-released
		for index := 0; index < iterations; index++ {
			_ = client.networkTransitionStable()
			_ = client.resolvedNetworkManager()
		}
	}()

	close(released)
	waitGroup.Wait()

	require.Same(t, adapter.NetworkManager(manager), client.resolvedNetworkManager(),
		"the last published manager must be the one readers observe")
}

// TestAnUnpublishedNetworkManagerMeansStable keeps the nil case honest, because it is what a query
// served during start-up sees before Start publishes anything.
func TestAnUnpublishedNetworkManagerMeansStable(t *testing.T) {
	client := &Client{ctx: context.Background()}
	require.Nil(t, client.resolvedNetworkManager())
	require.True(t, client.networkTransitionStable(),
		"before Start publishes a manager there is no transition authority, and every reader treats "+
			"that as stable rather than as a fault")
	client.publishNetworkManager(nil)
	require.Nil(t, client.resolvedNetworkManager())
}
