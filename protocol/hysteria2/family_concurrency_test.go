package hysteria2

// Q05 follow-up: two demands arriving while the first session is being established must share ONE
// first-creation race. They cannot run their own races against the same client pair: each would
// declare a different family the winner and close the other race's winner.

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-quic/hysteria2"
	"github.com/stretchr/testify/require"
)

// TestBothFamiliesFailingRetireTheirClients pins the no-winner branch: a failed first-creation must
// not leave either client attached for the next demand to inherit.
func TestBothFamiliesFailingRetireTheirClients(t *testing.T) {
	carrier := newFamilyCarrier(nil)
	carrier.families = 2
	carrier.clients = [2]*hysteria2.Client{{}, {}}

	_, err := carrier.race(context.Background(), func(context.Context, *hysteria2.Client) (any, error) {
		return nil, errors.New("no route")
	})
	require.Error(t, err)

	carrier.access.Lock()
	defer carrier.access.Unlock()
	require.Nil(t, carrier.clients[0], "the first failed family must be retired")
	require.Nil(t, carrier.clients[1], "the second failed family must be retired")
}

func TestConcurrentFirstCreationRacesShareOneCreation(t *testing.T) {
	carrier := newFamilyCarrier(nil)
	carrier.families = 2
	carrier.clients = [2]*hysteria2.Client{{}, {}}

	var arrivals atomic.Int32
	release := make(chan struct{})
	var releaseOnce sync.Once
	signalArrival := func() {
		if arrivals.Add(1) >= 2 {
			releaseOnce.Do(func() { close(release) })
		}
	}

	attempt := func(ctx context.Context, _ *hysteria2.Client) (any, error) {
		// The first race's two family attempts and the second race's winner attempt all pass
		// through here. The barrier keeps the two races overlapping pre-fix: both snapshot the
		// same clients and spawn their attempts before either can publish a winner.
		signalArrival()
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		conn, peer := net.Pipe()
		t.Cleanup(func() {
			_ = conn.Close()
			_ = peer.Close()
		})
		return conn, nil
	}

	type outcome struct {
		value any
		err   error
	}
	outcomes := make(chan outcome, 2)
	for index := 0; index < 2; index++ {
		go func() {
			value, err := carrier.race(context.Background(), attempt)
			outcomes <- outcome{value: value, err: err}
		}()
	}
	for index := 0; index < 2; index++ {
		select {
		case result := <-outcomes:
			require.NoError(t, result.err, "both demands must receive a stream")
			require.NotNil(t, result.value)
		case <-time.After(5 * time.Second):
			t.Fatal("a first-creation race never settled")
		}
	}

	// The first race creates two family attempts; the second demand joins the published winner
	// with one stream attempt. A fourth attempt would mean the second race repeated the creation.
	require.EqualValues(t, 3, arrivals.Load(),
		"the second demand must dial the winner, not start a second first-creation race")

	require.Eventually(t, func() bool {
		carrier.access.Lock()
		defer carrier.access.Unlock()
		if !carrier.established || carrier.winner == 0 {
			return false
		}
		winnerClient := carrier.clients[carrier.winner-1]
		return winnerClient != nil
	}, 2*time.Second, time.Millisecond,
		"the published winner's client must stay attached; both slots nil means each race retired the other's winner")
}

// TestQueuedFirstCreationWaiterHonorsOwnCancellation keeps the gate context-aware:
// a demand queued behind another first-creation race must be able to leave on
// its own cancel/deadline without withdrawing the starter's race.
func TestQueuedFirstCreationWaiterHonorsOwnCancellation(t *testing.T) {
	carrier := newFamilyCarrier(nil)
	carrier.families = 1
	carrier.clients = [2]*hysteria2.Client{{}}

	entered := make(chan struct{})
	release := make(chan struct{})
	var attempts atomic.Int32
	firstDone := make(chan error, 1)
	go func() {
		_, err := carrier.race(context.Background(), func(context.Context, *hysteria2.Client) (any, error) {
			attempts.Add(1)
			close(entered)
			<-release
			return "first-session", nil
		})
		firstDone <- err
	}()
	<-entered

	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := carrier.race(cancelCtx, func(context.Context, *hysteria2.Client) (any, error) {
		attempts.Add(1)
		return "must-not-run", nil
	})
	require.ErrorIs(t, err, context.Canceled)

	deadlineCtx, cancelDeadline := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelDeadline()
	_, err = carrier.race(deadlineCtx, func(context.Context, *hysteria2.Client) (any, error) {
		attempts.Add(1)
		return "must-not-run", nil
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.EqualValues(t, 1, attempts.Load(), "a queued waiter cancelled before joining the first race")

	close(release)
	require.NoError(t, <-firstDone)
	require.EqualValues(t, 1, attempts.Load())
}
