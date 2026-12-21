package hysteria2

// Round15 P3-FX/quic-admit: waiting for the first creation must be owned by the starter,
// but the wait itself must honor each queued demand's own cancellation/deadline. A
// waiter that leaves must not cancel the starter, retire its clients, or own its result.

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-quic/hysteria2"
	"github.com/stretchr/testify/require"
)

type r15RaceOutcome struct {
	value any
	err   error
}

func r15Hysteria2Pipe(t *testing.T) net.Conn {
	t.Helper()
	local, peer := net.Pipe()
	t.Cleanup(func() {
		_ = local.Close()
		_ = peer.Close()
	})
	return local
}

func TestR15Hysteria2FirstCreationWaitersHonorOwnContext(t *testing.T) {
	carrier := newFamilyCarrier(nil)
	carrier.families = 2
	carrier.clients = [2]*hysteria2.Client{{}, {}}

	var starts atomic.Int32
	starterStarted := make(chan struct{}, 2)
	releaseStarter := make(chan struct{})
	survivorClient := make(chan *hysteria2.Client, 1)
	attempt := func(ctx context.Context, client *hysteria2.Client) (any, error) {
		if starts.Add(1) <= 2 {
			starterStarted <- struct{}{}
			select {
			case <-releaseStarter:
				return r15Hysteria2Pipe(t), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		select {
		case survivorClient <- client:
		default:
		}
		return r15Hysteria2Pipe(t), nil
	}
	starter := make(chan r15RaceOutcome, 1)
	go func() {
		value, err := carrier.race(context.Background(), attempt)
		starter <- r15RaceOutcome{value, err}
	}()
	for range 2 {
		select {
		case <-starterStarted:
		case <-time.After(2 * time.Second):
			t.Fatal("starter race never began")
		}
	}

	cancelCtx, cancelWaiter := context.WithCancel(context.Background())
	cancelled := make(chan r15RaceOutcome, 1)
	go func() {
		value, err := carrier.race(cancelCtx, attempt)
		cancelled <- r15RaceOutcome{value, err}
	}()
	time.Sleep(30 * time.Millisecond)
	cancelWaiter()
	select {
	case result := <-cancelled:
		require.ErrorIs(t, result.err, context.Canceled)
		require.Nil(t, result.value)
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled first-creation waiter blocked on the starter's token")
	}
	require.EqualValues(t, 2, starts.Load(), "a cancelled waiter must not start an attempt")

	deadlineCtx, cancelDeadline := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancelDeadline()
	deadlineResult := make(chan r15RaceOutcome, 1)
	go func() {
		value, err := carrier.race(deadlineCtx, attempt)
		deadlineResult <- r15RaceOutcome{value, err}
	}()
	select {
	case result := <-deadlineResult:
		require.ErrorIs(t, result.err, context.DeadlineExceeded)
		require.Nil(t, result.value)
	case <-time.After(2 * time.Second):
		t.Fatal("deadline first-creation waiter blocked on the starter's token")
	}
	require.EqualValues(t, 2, starts.Load(), "a timed-out waiter must not start an attempt")

	survivor := make(chan r15RaceOutcome, 1)
	go func() {
		value, err := carrier.race(context.Background(), attempt)
		survivor <- r15RaceOutcome{value, err}
	}()
	time.Sleep(30 * time.Millisecond)
	require.EqualValues(t, 2, starts.Load(), "the live waiter must stay parked while the starter owns creation")
	select {
	case result := <-starter:
		require.NoError(t, result.err)
		t.Fatal("starter returned while its two family attempts were still held")
	default:
	}
	close(releaseStarter)

	starterResult := <-starter
	require.NoError(t, starterResult.err)
	require.NotNil(t, starterResult.value)
	var survivorResult r15RaceOutcome
	select {
	case survivorResult = <-survivor:
	case <-time.After(5 * time.Second):
		t.Fatal("survivor waiter did not open its stream after first-creation success")
	}
	require.NoError(t, survivorResult.err)
	require.NotNil(t, survivorResult.value)
	require.EqualValues(t, 3, starts.Load(), "one surviving waiter must add exactly one stream attempt on the winner")

	carrier.access.Lock()
	winner := carrier.winner
	winnerClient := carrier.clients[winner-1]
	established := carrier.established
	carrier.access.Unlock()
	require.True(t, established)
	require.NotNil(t, winnerClient)
	require.Same(t, winnerClient, <-survivorClient, "the waiter must dial the published winner, not race again")
	require.NotSame(t, starterResult.value, survivorResult.value, "starter and waiter must own distinct streams")
}

func TestR15Hysteria2WaiterTakesOverAfterFailedStarter(t *testing.T) {
	for _, starterCanceled := range []bool{false, true} {
		name := "starter-error"
		if starterCanceled {
			name = "starter-canceled"
		}
		t.Run(name, func(t *testing.T) {
			var created atomic.Int32
			var createdMu sync.Mutex
			createdClients := make([]*hysteria2.Client, 0, 4)
			carrier := newFamilyCarrier(func(int) (*hysteria2.Client, error) {
				created.Add(1)
				client := &hysteria2.Client{}
				createdMu.Lock()
				createdClients = append(createdClients, client)
				createdMu.Unlock()
				return client, nil
			})
			carrier.families = 2

			type contextKey struct{}
			var starts atomic.Int32
			starterStarted := make(chan struct{}, 2)
			releaseStarter := make(chan struct{})
			waiterContextValue := make(chan any, 2)
			waiterClients := make(chan *hysteria2.Client, 2)
			attempt := func(ctx context.Context, client *hysteria2.Client) (any, error) {
				if starts.Add(1) <= 2 {
					starterStarted <- struct{}{}
					if starterCanceled {
						<-ctx.Done()
						return nil, ctx.Err()
					}
					select {
					case <-releaseStarter:
						return nil, errors.New("starter creation failed")
					case <-ctx.Done():
						return nil, ctx.Err()
					}
				}
				waiterContextValue <- ctx.Value(contextKey{})
				waiterClients <- client
				return r15Hysteria2Pipe(t), nil
			}

			starterCtx, cancelStarter := context.WithCancel(context.Background())
			defer cancelStarter()
			starter := make(chan r15RaceOutcome, 1)
			go func() {
				value, err := carrier.race(starterCtx, attempt)
				starter <- r15RaceOutcome{value, err}
			}()
			for range 2 {
				select {
				case <-starterStarted:
				case <-time.After(2 * time.Second):
					t.Fatal("starter race never began")
				}
			}
			require.EqualValues(t, 2, created.Load())

			waiterCtx := context.WithValue(context.Background(), contextKey{}, "waiter-class")
			waiter := make(chan r15RaceOutcome, 1)
			go func() {
				value, err := carrier.race(waiterCtx, attempt)
				waiter <- r15RaceOutcome{value, err}
			}()
			time.Sleep(30 * time.Millisecond)
			require.EqualValues(t, 2, starts.Load(), "waiter must not start attempts while starter owns creation")
			select {
			case result := <-starter:
				require.NoError(t, result.err, "starter returned before its attempts were released")
				t.Fatal("starter returned early")
			default:
			}

			if starterCanceled {
				cancelStarter()
			} else {
				close(releaseStarter)
			}
			var starterErr error
			select {
			case result := <-starter:
				starterErr = result.err
			case <-time.After(5 * time.Second):
				t.Fatal("starter did not settle")
			}
			require.Error(t, starterErr)
			if starterCanceled {
				require.ErrorIs(t, starterErr, context.Canceled)
			}

			var waiterResult r15RaceOutcome
			select {
			case waiterResult = <-waiter:
			case <-time.After(5 * time.Second):
				t.Fatal("waiter did not take ownership after the starter failed")
			}
			require.NoError(t, waiterResult.err)
			require.NotNil(t, waiterResult.value)
			require.EqualValues(t, 4, created.Load(), "the failed generation's clients must be retired before fresh ones are created")
			for range 2 {
				require.Equal(t, "waiter-class", <-waiterContextValue,
					"the caretaker waiter's context values must reach the new shared creation")
			}
			ownedClient := <-waiterClients
			secondClient := <-waiterClients
			require.EqualValues(t, 4, starts.Load(), "the waiter's takeover must run its own two family attempts")

			carrier.access.Lock()
			winner := carrier.winner
			winnerClient := carrier.clients[winner-1]
			established := carrier.established
			attached := append([]*hysteria2.Client(nil), carrier.clients[:]...)
			carrier.access.Unlock()
			require.True(t, established)
			require.NotNil(t, winnerClient)
			require.True(t, winnerClient == ownedClient || winnerClient == secondClient,
				"the published winner must be one of the two attempted clients")
			createdMu.Lock()
			oldClients := append([]*hysteria2.Client(nil), createdClients[:2]...)
			createdMu.Unlock()
			for _, stale := range oldClients {
				require.NotSame(t, stale, attached[0])
				require.NotSame(t, stale, attached[1])
			}
			require.NotSame(t, winnerClient, oldClients[0])
			require.NotSame(t, winnerClient, oldClients[1])
		})
	}
}

// A waiter that arrives after a shutdown should observe the closed carrier once it acquires
// the token, not create a client on behalf of the dead owner.
func TestR15Hysteria2WaiterAfterShutdownDoesNotCreate(t *testing.T) {
	var created atomic.Int32
	carrier := newFamilyCarrier(func(int) (*hysteria2.Client, error) {
		created.Add(1)
		return nil, errNoFamilyClient
	})
	carrier.families = 2
	carrier.clients = [2]*hysteria2.Client{{}, {}}
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	starter := make(chan r15RaceOutcome, 1)
	go func() {
		value, err := carrier.race(context.Background(), func(ctx context.Context, _ *hysteria2.Client) (any, error) {
			started <- struct{}{}
			<-release
			return nil, errors.New("starter failed")
		})
		starter <- r15RaceOutcome{value, err}
	}()
	for range 2 {
		<-started
	}
	waiter := make(chan r15RaceOutcome, 1)
	go func() {
		value, err := carrier.race(context.Background(), func(context.Context, *hysteria2.Client) (any, error) {
			return nil, errors.New("waiter must not run an attempt")
		})
		waiter <- r15RaceOutcome{value, err}
	}()
	time.Sleep(20 * time.Millisecond)
	require.NoError(t, carrier.CloseWithError(os.ErrClosed))
	close(release)
	require.Error(t, (<-starter).err)
	select {
	case result := <-waiter:
		require.ErrorIs(t, result.err, os.ErrClosed)
	case <-time.After(2 * time.Second):
		t.Fatal("waiter did not observe shutdown after the starter settled")
	}
	require.Zero(t, created.Load(), "a closed carrier must not create clients for a queued waiter")
}
