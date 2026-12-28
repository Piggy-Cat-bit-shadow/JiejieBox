package group

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/stretchr/testify/require"
)

const k2RetryLink = "http://probe.example/generate_204"

type k2RetryOutbound struct {
	adapter.Outbound
	tag   string
	calls atomic.Int32
	dial  func(call int32) (net.Conn, error)
}

func (o *k2RetryOutbound) Type() string      { return "r254-retry-test" }
func (o *k2RetryOutbound) Tag() string       { return o.tag }
func (o *k2RetryOutbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }
func (o *k2RetryOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	call := o.calls.Add(1)
	if o.dial != nil {
		return o.dial(call)
	}
	return nil, adapter.ErrEndpointNotReady
}
func (o *k2RetryOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, adapter.ErrEndpointNotReady
}

func newK2RetryGroup(t *testing.T, ctx context.Context, members ...adapter.Outbound) (*URLTestGroup, *urltest.HistoryStorage) {
	t.Helper()
	ctx = service.ContextWithPtr(ctx, urltest.NewHistoryStorage())
	group, err := NewURLTestGroup(ctx, &stubOutboundManager{}, log.NewNOPFactory().NewLogger("retry"), members, k2RetryLink, 0, 0, 0, false)
	require.NoError(t, err)
	t.Cleanup(func() { _ = group.Close() })
	return group, service.PtrFromContext[urltest.HistoryStorage](ctx)
}

// k2SuccessConn answers the two HEAD requests Measure makes on one conn.
func k2SuccessConn() net.Conn {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		reader := bufio.NewReader(server)
		for range 2 {
			request, err := http.ReadRequest(reader)
			if err != nil {
				return
			}
			_ = request.Body.Close()
			if _, err = io.WriteString(server, "HTTP/1.1 204 No Content\r\nContent-Length: 0\r\n\r\n"); err != nil {
				return
			}
		}
	}()
	return client
}

func TestR254RetryScheduleOriginThreeStepsAndNoReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		group, storage := newK2RetryGroup(t, t.Context(), member)
		scope, err := urltest.NewMeasurementScope(k2RetryLink, nil)
		require.NoError(t, err)
		storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now().Add(-time.Minute), Delay: 42})

		group.CheckOutbounds(context.Background(), true)
		require.Equal(t, int32(1), member.calls.Load())
		require.Equal(t, 1, group.retryDue())
		synctest.Wait()
		time.Sleep(4 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load(), "the first re-probe is at 5s from the refusing probe start")
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load())
		require.Equal(t, 1, group.retryDue(), "a repeated not-ready keeps the one series")
		time.Sleep(9 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load(), "the repeated refusal did not reset the 15s origin")
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, int32(3), member.calls.Load())
		time.Sleep(14 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(3), member.calls.Load())
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, int32(4), member.calls.Load())
		require.Zero(t, group.retryDue(), "after the third recheck the series is retired")
		time.Sleep(30 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(4), member.calls.Load(), "a retired series starts nothing more")

		health := storage.LoadURLTestHistoryFor(member.tag, scope)
		require.NotNil(t, health)
		require.EqualValues(t, 42, health.Delay, "typed not-ready never removes health")
		_, display := storage.LoadDisplayResultFor(member.tag, scope)
		require.False(t, display, "typed not-ready never writes a display failure")
	})
}

func TestR254RetrySuccessAndGenuineFailureAreOrdinary(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		member.dial = func(call int32) (net.Conn, error) {
			if call == 1 {
				return nil, adapter.ErrEndpointNotReady
			}
			return k2SuccessConn(), nil
		}
		group, storage := newK2RetryGroup(t, t.Context(), member)
		scope, err := urltest.NewMeasurementScope(k2RetryLink, nil)
		require.NoError(t, err)
		group.CheckOutbounds(context.Background(), true)
		synctest.Wait()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load())
		require.Zero(t, group.retryDue())
		health := storage.LoadURLTestHistoryFor(member.tag, scope)
		require.NotNil(t, health)
		require.Positive(t, health.Delay)
		display, loaded := storage.LoadDisplayResultFor(member.tag, scope)
		require.True(t, loaded)
		require.Positive(t, display.Delay)
	})
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		member.dial = func(call int32) (net.Conn, error) {
			if call == 1 {
				return nil, adapter.ErrEndpointNotReady
			}
			return nil, errors.New("upstream refused the tunnel")
		}
		group, storage := newK2RetryGroup(t, t.Context(), member)
		scope, err := urltest.NewMeasurementScope(k2RetryLink, nil)
		require.NoError(t, err)
		storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now().Add(-time.Minute), Delay: 42})
		group.CheckOutbounds(context.Background(), true)
		synctest.Wait()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load())
		require.Zero(t, group.retryDue())
		require.Nil(t, storage.LoadURLTestHistoryFor(member.tag, scope))
		display, loaded := storage.LoadDisplayResultFor(member.tag, scope)
		require.True(t, loaded)
		require.Zero(t, display.Delay)
	})
}

func TestR254RetryNewerEvidenceCancelsBeforeProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		group, storage := newK2RetryGroup(t, t.Context(), member)
		scope, err := urltest.NewMeasurementScope(k2RetryLink, nil)
		require.NoError(t, err)
		group.CheckOutbounds(context.Background(), true)
		synctest.Wait()
		require.Equal(t, 1, group.retryDue())
		time.Sleep(2 * time.Second)
		storage.StoreHealthHistory(member.tag, scope, &adapter.URLTestHistory{Time: time.Now(), Delay: 77})
		time.Sleep(3 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load(), "newer health ends the due series without a probe")
		require.Zero(t, group.retryDue())
	})
}

func TestR254RetryLifecyclePauseGenerationAndClose(t *testing.T) {
	checkStopped := func(t *testing.T, group *URLTestGroup, member *k2RetryOutbound, stop func()) {
		t.Helper()
		group.CheckOutbounds(context.Background(), true)
		synctest.Wait()
		require.Equal(t, 1, group.retryDue())
		stop()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load(), "a cancelled series probes nothing")
		require.Zero(t, group.retryDue())
	}
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		group, _ := newK2RetryGroup(t, t.Context(), member)
		checkStopped(t, group, member, func() { _ = group.Close() })
	})
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		ctx := pause.WithDefaultManager(t.Context())
		group, _ := newK2RetryGroup(t, ctx, member)
		checkStopped(t, group, member, func() {
			service.FromContext[pause.Manager](ctx).DevicePause()
		})
	})
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		facts := newNetworkFacts(1, 0)
		ctx := service.ContextWith[adapter.NetworkManager](t.Context(), facts)
		group, _ := newK2RetryGroup(t, ctx, member)
		checkStopped(t, group, member, func() { facts.resetGeneration.Add(1) })
	})
}

func TestR254RetryDisplayOnlyDoesNotSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		ctx := service.ContextWithPtr(t.Context(), urltest.NewHistoryStorage())
		result := URLTestOutboundsWithTarget(ctx, &stubOutboundManager{}, service.PtrFromContext[urltest.HistoryStorage](ctx), log.NewNOPFactory().NewLogger("display"), []adapter.Outbound{member}, k2RetryLink, nil, 0, true, TestHistoryDisplayOnly)
		require.Empty(t, result)
		require.Equal(t, int32(1), member.calls.Load())
		time.Sleep(40 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load(), "a display-only round never starts a retry series")
	})
}

func TestR254RetryWaitingRoundSkipsPeriodicTick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		member := &k2RetryOutbound{tag: "vpn"}
		member.dial = func(call int32) (net.Conn, error) {
			if call == 2 {
				<-release
			}
			return nil, adapter.ErrEndpointNotReady
		}
		group, _ := newK2RetryGroup(t, t.Context(), member)
		group.CheckOutbounds(context.Background(), true)
		synctest.Wait()
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load(), "the recheck is in flight and held")
		group.CheckOutbounds(context.Background(), false)
		require.Equal(t, int32(2), member.calls.Load(), "the existing periodic-tick skip also applies while a recheck runs")
		close(release)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load())
	})
}

func TestR254RetryOverdueSeriesMergeIntoOneRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &k2RetryOutbound{tag: "a"}
		var bRecheckAt atomic.Int64
		a.dial = func(call int32) (net.Conn, error) {
			if call == 2 {
				time.Sleep(7 * time.Second) // holds the first recheck from t=5 to t=12
			}
			return nil, adapter.ErrEndpointNotReady
		}
		b := &k2RetryOutbound{tag: "b"}
		b.dial = func(call int32) (net.Conn, error) {
			if call == 1 {
				return nil, errors.New("ordinary failure")
			}
			if call == 3 {
				bRecheckAt.Store(time.Now().UnixNano())
			}
			return nil, adapter.ErrEndpointNotReady
		}
		group, _ := newK2RetryGroup(t, t.Context(), a, b)
		base := time.Now()
		group.CheckOutbounds(context.Background(), true) // a refuses at t=0, b fails ordinarily
		synctest.Wait()
		require.Equal(t, 1, group.retryDue())
		time.Sleep(4 * time.Second)
		group.CheckOutbounds(context.Background(), true) // b refuses at t=4; a's series is not reset
		afterLongRound := time.Now()
		require.Equal(t, 2, group.retryDue())
		time.Sleep(time.Second) // t=5: a's recheck is held until t=12; b is due at t=9
		synctest.Wait()
		require.Equal(t, int32(3), a.calls.Load())
		require.Equal(t, int32(3), b.calls.Load(), "both overdue rechecks merge into the run at t=12")
		require.GreaterOrEqual(t, bRecheckAt.Load(), afterLongRound.UnixNano())
		require.GreaterOrEqual(t, bRecheckAt.Load()-base.UnixNano(), int64(11*time.Second))
	})
}

func TestR254RetryFreshRefusalAfterNetworkResetReplacesStaleSeries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		member := &k2RetryOutbound{tag: "vpn"}
		facts := newNetworkFacts(1, 0)
		ctx := service.ContextWith[adapter.NetworkManager](t.Context(), facts)
		group, _ := newK2RetryGroup(t, ctx, member)

		group.CheckOutbounds(context.Background(), true) // refusal at t=0 in generation 0
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load())
		require.Equal(t, 1, group.retryDue())

		time.Sleep(2 * time.Second)
		facts.resetGeneration.Add(1)
		group.CheckOutbounds(context.Background(), true) // fresh refusal at t=2 in generation 1
		require.Equal(t, int32(2), member.calls.Load())
		require.Equal(t, 1, group.retryDue(), "the fresh refusal must replace, not be dropped behind, the stale series")

		time.Sleep(3 * time.Second) // t=5 is the OLD generation's due time
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load(), "the old timer must not probe the new generation")
		require.Equal(t, 1, group.retryDue(), "the old generation's timer must not delete the new generation's series")

		time.Sleep(2 * time.Second) // t=7 is 5s after the fresh refusal at t=2
		synctest.Wait()
		require.Equal(t, int32(3), member.calls.Load(), "the new generation must be rechecked on its own 2s-origin schedule")
		require.Equal(t, 1, group.retryDue(), "a not-ready again keeps the series while its next absolute step is ahead")
		require.NoError(t, group.Close())
		synctest.Wait()
	})
}

func TestR254RetryDeniedBackgroundClearsDueSeries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var level atomic.Int32
		level.Store(int32(resourceguard.LevelCritical))
		config := resourceguard.DefaultNetworkExtensionConfig()
		config.DemoteAfter = 10 * time.Millisecond // shorten the dwell; the test still waits for the real transition
		guard := resourceguard.NewGuard(config, func() resourceguard.Level {
			return resourceguard.Level(level.Load())
		})
		require.Equal(t, resourceguard.LevelCritical, guard.Advance())
		ctx := resourceguard.NewContext(t.Context(), guard)
		member := &k2RetryOutbound{tag: "vpn"}
		group, _ := newK2RetryGroup(t, ctx, member)
		require.False(t, resourceguard.BackgroundAllowed(ctx))

		group.CheckOutbounds(context.Background(), true)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load())
		require.Equal(t, 1, group.retryDue())

		// At the first due instant the background gate is closed. The due
		// series must be discarded, not left waiting for pressure to clear.
		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load(), "a denied background retry must not probe")
		require.Zero(t, group.retryDue(), "denial clears the due series")

		level.Store(int32(resourceguard.LevelNormal))
		guard.Advance() // first lower observation starts the guard's demotion dwell
		time.Sleep(10 * time.Millisecond)
		require.Equal(t, resourceguard.LevelNormal, guard.Advance())
		require.True(t, resourceguard.BackgroundAllowed(ctx))
		time.Sleep(30 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load(), "a cleared denied series must not execute after pressure clears")
		require.Zero(t, group.retryDue())
	})
}

func TestR254RetryInterleavesWithPeriodicAndForcedRounds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		releaseRecheck := make(chan struct{})
		member := &k2RetryOutbound{tag: "vpn"}
		member.dial = func(call int32) (net.Conn, error) {
			if call == 2 {
				<-releaseRecheck
			}
			return nil, adapter.ErrEndpointNotReady
		}
		ctx := pause.WithDefaultManager(t.Context())
		group, _ := newK2RetryGroup(t, ctx, member)
		// Establish the real ticker and activity baseline without PostStart's
		// own initial round, so this test controls every round boundary.
		group.access.Lock()
		group.started = true
		group.lastActive.Store(time.Now())
		group.access.Unlock()
		group.Touch()
		group.access.Lock()
		ticker := group.ticker
		group.access.Unlock()
		require.NotNil(t, ticker)
		lastActive := group.lastActive.Load()

		group.CheckOutbounds(context.Background(), true) // call 1 at t=0, schedules 5s
		synctest.Wait()
		require.Equal(t, int32(1), member.calls.Load())
		require.Equal(t, 1, group.retryDue())
		require.Zero(t, group.recheckRuns.Load())

		time.Sleep(5 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(2), member.calls.Load(), "the restricted recheck is held at the original 5s due")
		require.Equal(t, 1, group.retryDue())
		require.Zero(t, group.recheckRuns.Load(), "the restricted run is not a forced round")
		require.Zero(t, group.recheckRequested)
		require.Zero(t, group.recheckServed)

		// A periodic tick during the held restricted round takes the existing
		// skip path. A forced request is queued, not overlapped.
		group.CheckOutbounds(context.Background(), false)
		require.Equal(t, int32(2), member.calls.Load())
		group.CheckOutbounds(context.Background(), true)
		group.recheckAccess.Lock()
		requested := group.recheckRequested
		group.recheckAccess.Unlock()
		require.EqualValues(t, 1, requested)
		require.Zero(t, group.recheckRuns.Load())
		require.Same(t, ticker, group.ticker)
		require.Equal(t, lastActive, group.lastActive.Load())

		close(releaseRecheck)
		time.Sleep(10 * time.Millisecond) // let the queued forced worker win its 1ms handoff retry
		synctest.Wait()
		require.Equal(t, int32(3), member.calls.Load(), "the queued forced round runs after the restricted one")
		require.EqualValues(t, 1, group.recheckRuns.Load(), "only the explicit forced request increments forced-round runs")
		group.recheckAccess.Lock()
		requested = group.recheckRequested
		served := group.recheckServed
		group.recheckAccess.Unlock()
		require.EqualValues(t, 1, requested)
		require.EqualValues(t, 1, served)
		require.Equal(t, 1, group.retryDue(), "the interleaved forced refusal neither ends nor duplicates the series")
		require.Same(t, ticker, group.ticker)
		require.Equal(t, lastActive, group.lastActive.Load(), "neither restricted nor forced rounds reset activity")

		// The interleaved forced round must not move the absolute origin. The
		// next restricted retries remain at original t=15 and t=30.
		time.Sleep(9 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(3), member.calls.Load(), "no recheck before the original 15s due")
		require.Equal(t, 1, group.retryDue())
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, int32(4), member.calls.Load(), "the second restricted retry stays at original 15s")
		require.Equal(t, 1, group.retryDue())
		time.Sleep(15 * time.Second)
		synctest.Wait()
		require.Equal(t, int32(5), member.calls.Load(), "the third restricted retry stays at original 30s")
		require.Zero(t, group.retryDue())
		require.Equal(t, lastActive, group.lastActive.Load())
		require.Same(t, ticker, group.ticker)
	})
}
