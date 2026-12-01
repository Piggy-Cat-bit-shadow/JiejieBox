package rule

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// The remote rule-set's UPDATE LOOP: does it stop, and does it obey the device?
//
// # Why this file exists at all
//
// Everything about a remote rule-set's lifecycle was untested. `rule_set_ref_cleanup_test.go` covers the
// reference counter on a constructed object, and nothing covered the goroutine that owns the refreshes: not
// that it exits on Close, and not that the fork's sleep gate is actually wired to it.
//
// The fork added that gate (`RuleSetUpdater.powerGovernor`), and its own comment records that "the intent to
// defer these refreshes was there and the wiring never was" - a field carried unused for a long time. A
// wiring that has never been exercised is exactly the kind that is deleted by a later refactor without a
// single test failing, and the symptom is a radio wakeup at 3am rather than a crash.
//
// # The fixture
//
// A REAL `RemoteRuleSet` over a REAL HTTP server, with the rule-set's transport injected rather than resolved
// from an HTTP client manager: the question is the loop's lifecycle, and a real manager would pull the whole
// dialer graph into the fixture for no extra evidence. Every assertion is a count of requests the server
// actually received, so "the fetch did not happen" is a wire fact rather than a suspicion.

// newRemoteRuleSetPayload builds a valid binary rule-set: one default rule matching a private range.
func newRemoteRuleSetPayload(t *testing.T) []byte {
	t.Helper()
	var payload bytes.Buffer
	err := srs.Write(&payload, option.PlainRuleSet{
		Rules: []option.HeadlessRule{{
			Type: C.RuleTypeDefault,
			DefaultOptions: option.DefaultHeadlessRule{
				IPCIDR: badoption.Listable[*badoption.Prefixable]{
					common.Ptr(badoption.Prefixable(netip.MustParsePrefix("10.0.0.0/8"))),
				},
			},
		}},
	}, C.RuleSetVersionCurrent)
	require.NoError(t, err)
	return payload.Bytes()
}

// updaterFixture is the updater plus the only observable it has: how many times the server was asked.
type updaterFixture struct {
	updater *RuleSetUpdater
	ruleSet *RemoteRuleSet
	hits    *atomic.Int32
}

func newUpdaterFixture(t *testing.T, ctx context.Context, interval time.Duration) *updaterFixture {
	t.Helper()
	payload := newRemoteRuleSetPayload(t)
	hits := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		hits.Add(1)
		_, _ = writer.Write(payload)
	}))
	t.Cleanup(server.Close)

	ruleSet, err := NewRemoteRuleSet(ctx, log.NewNOPFactory().Logger(), "updater-lifecycle-test", option.RuleSet{
		Type:   C.RuleSetTypeRemote,
		Format: C.RuleSetFormatBinary,
		RemoteOptions: option.RemoteRuleSet{
			URL:            server.URL,
			UpdateInterval: badoption.Duration(interval),
		},
	})
	require.NoError(t, err)
	// The transport is the test server's own client, for the reason in the file comment.
	ruleSet.httpClient = server.Client()

	updater := NewRuleSetUpdater(ctx, []adapter.RuleSet{ruleSet})
	require.NotNil(t, updater, "a remote rule-set must produce an updater")
	return &updaterFixture{updater: updater, ruleSet: ruleSet, hits: hits}
}

// newRefreshGovernor builds a real governor whose deep-idle threshold cannot be reached during a test, so
// only the explicit pause in the test moves it.
func newRefreshGovernor(t *testing.T) *power.Governor {
	t.Helper()
	policy := power.DefaultPolicy()
	policy.DeepIdleAfter = time.Hour
	policy.WakeStagger = power.WakeStagger{}
	governor := power.NewGovernor(policy)
	t.Cleanup(governor.Close)
	return governor
}

// TestTheUpdaterDoesNotOutliveItsClose is the shutdown contract.
//
// The updater holds the only goroutine a rule-set owns. `Router.Start` hands `updater.Close` to the Box's
// Scope, so a reload cancels it - but nothing proved the goroutine actually returns, and a goroutine parked
// in `select` on a timer that is never rearmed is invisible: it costs one goroutine and one rule-set's
// parsed rules per reload, forever.
func TestTheUpdaterDoesNotOutliveItsClose(t *testing.T) {
	fixture := newUpdaterFixture(t, context.Background(), 5*time.Millisecond)
	fixture.updater.Start()

	require.Eventually(t, func() bool { return fixture.hits.Load() >= 3 }, 10*time.Second, 2*time.Millisecond,
		"the periodic refresh must run before it can be proven to stop")

	require.NoError(t, fixture.updater.Close())

	// NOTHING may land after Close returns. Close used to only cancel the context, which let the
	// request already in flight complete - and that request is also the one that publishes an
	// artifact, which is how a refresh kept writing into a directory its caller had already
	// removed. Close now joins the loop, so the count after it must be stable.
	stopped := fixture.hits.Load()
	time.Sleep(150 * time.Millisecond)
	require.Equal(t, stopped, fixture.hits.Load(),
		"a request landed after Close returned: the loop outlived the close, or Close did not wait "+
			"for the refresh it had already started")
}

// TestAPeriodicRefreshWaitsForTheDeviceToWake is the fork's sleep gate, end to end.
//
// `RuleSetUpdater.powerGovernor` is resolved from the context at construction. Nothing exercised that
// resolution: the governor's own tests prove the wait blocks, and none of them prove the updater asks.
func TestAPeriodicRefreshWaitsForTheDeviceToWake(t *testing.T) {
	governor := newRefreshGovernor(t)
	ctx := service.ContextWith[*power.Governor](context.Background(), governor)

	fixture := newUpdaterFixture(t, ctx, 5*time.Millisecond)
	fixture.updater.Start()
	defer fixture.updater.Close()

	require.Eventually(t, func() bool { return fixture.hits.Load() >= 2 }, 10*time.Second, 2*time.Millisecond,
		"a refresh must run while the device is awake")

	governor.DevicePaused()
	// One pass may already be in flight when the pause lands; let it finish so the snapshot below is not
	// racing it.
	time.Sleep(30 * time.Millisecond)
	paused := fixture.hits.Load()

	time.Sleep(150 * time.Millisecond)
	require.Equal(t, paused, fixture.hits.Load(),
		"a paused device must not wake the radio for a rule-set refresh: that is the whole point of the "+
			"gate, and a nil powerGovernor (a dropped context lookup) fails exactly here")

	governor.DeviceWake()
	require.Eventually(t, func() bool { return fixture.hits.Load() > paused }, 10*time.Second, 2*time.Millisecond,
		"the refresh must resume on wake, or the rules would go stale indefinitely after one nap")
}

// TestTheInitialPassIsNotDeferred pins the deliberate exception.
//
// Routing needs the rules before the tunnel is usable, and Start runs while the device is awake by
// definition. Deferring the first pass would leave a freshly started Box with no rules until the user
// unlocked the phone - a much worse trade than the wakeup it saves.
func TestTheInitialPassIsNotDeferred(t *testing.T) {
	governor := newRefreshGovernor(t)
	governor.DevicePaused()
	ctx := service.ContextWith[*power.Governor](context.Background(), governor)

	fixture := newUpdaterFixture(t, ctx, 5*time.Millisecond)
	fixture.updater.Start()
	defer fixture.updater.Close()

	require.Eventually(t, func() bool { return fixture.hits.Load() >= 1 }, 10*time.Second, 2*time.Millisecond,
		"the first pass must fetch even while paused: a Box that starts while the device is asleep still "+
			"has to route what the device is doing")

	// And the passes after it ARE deferred, which is what makes the exception an exception.
	time.Sleep(30 * time.Millisecond)
	initial := fixture.hits.Load()
	time.Sleep(150 * time.Millisecond)
	require.Equal(t, initial, fixture.hits.Load(),
		"only the FIRST pass is exempt; every later one must wait for the device")
}

// TestCloseWaitsForTheRefreshAlreadyInFlight is the shutdown BARRIER, not just the stop.
//
// Cancelling the context only prevents the next refresh; one already running keeps running, because
// updateOnce fetches with the rule-set's own context. That running fetch is what publishes an
// artifact, so a caller that closes and then removes the artifact directory can race it - the macOS
// failure ("TempDir RemoveAll cleanup: directory not empty") is that race. The server below parks the
// refresh, and the test requires Close not to return until it is released.
func TestCloseWaitsForTheRefreshAlreadyInFlight(t *testing.T) {
	payload := newRemoteRuleSetPayload(t)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		_, _ = writer.Write(payload)
	}))
	defer server.Close()

	ruleSet, err := NewRemoteRuleSet(context.Background(), log.NewNOPFactory().Logger(), "updater-close-barrier", option.RuleSet{
		Type:   C.RuleSetTypeRemote,
		Format: C.RuleSetFormatBinary,
		RemoteOptions: option.RemoteRuleSet{
			URL:            server.URL,
			UpdateInterval: badoption.Duration(5 * time.Millisecond),
		},
	})
	require.NoError(t, err)
	ruleSet.httpClient = server.Client()

	updater := NewRuleSetUpdater(context.Background(), []adapter.RuleSet{ruleSet})
	require.NotNil(t, updater)
	updater.Start()

	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the first refresh never reached the server")
	}

	// Released exactly once and also on every failure path below: the handler is parked in the
	// server, so a t.Fatal before the release would leave server.Close() waiting for it.
	var releaseOnce sync.Once
	releaseHandler := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseHandler()

	closed := make(chan struct{})
	go func() {
		defer close(closed)
		_ = updater.Close()
	}()

	select {
	case <-closed:
		t.Fatal("Close returned while a refresh was still in flight: a caller that removes the artifact " +
			"directory right after Close can race the write")
	case <-time.After(200 * time.Millisecond):
	}

	releaseHandler()

	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return after the in-flight refresh completed")
	}
}

// TestCloseDoesNotWaitForARefreshItStartedItself is the "one round, not N rounds" contract.
//
// # The defect
//
// The loop's only observation point for cancellation was the `select` at the top. Two things made
// that insufficient together:
//
//  1. `nextUpdates[i]` was computed from the `now` taken BEFORE the refresh, so any refresh that
//     outlasted `update_interval` was already due when it finished - `timer.Reset(0)`, the timer
//     permanently ready.
//  2. A cancel that lands while the timer is already due makes BOTH `select` cases ready, and Go
//     chooses between ready cases at random. Half of those races took the timer branch and ran one
//     more full refresh - a network fetch bounded by `remoteRuleSetHTTPTimeout` (5 min).
//
// Since 0.1.58 `Close()` joins the loop, so that extra round became shutdown time: measured
// 2.422 s against a 1.2 s-per-round server, i.e. Close waited for TWO rounds. The barrier is
// supposed to wait for the refresh that was already in flight, never for one the loop began after
// being told to stop.
//
// # Why the assertion is on arrivals, not on elapsed time
//
// "Close was slow" is not the contract. The contract is "no new request is issued once Close has
// begun", which is a wire fact: the server counts the requests it actually received, and any
// arrival after the close flag is set is a violation.
//
// Each trial drives the timer into the permanently-ready state on purpose - the first response is
// parked past `update_interval`, so the next update is already due the moment it returns - so the
// random-select race is entered on every trial rather than occasionally. Before the fix roughly
// half of the trials issued one extra request; the test runs 8 trials and requires none.
func TestCloseDoesNotWaitForARefreshItStartedItself(t *testing.T) {
	payload := newRemoteRuleSetPayload(t)

	const trials = 8
	for trial := 0; trial < trials; trial++ {
		var arrivals atomic.Int32
		var lateArrivals atomic.Int32
		var closedFlag atomic.Bool
		var first atomic.Bool

		flight := make(chan struct{})
		var releaseOnce sync.Once
		release := func() { releaseOnce.Do(func() { close(flight) }) }

		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			arrivals.Add(1)
			if closedFlag.Load() {
				lateArrivals.Add(1)
			}
			if first.CompareAndSwap(false, true) {
				<-flight
			}
			_, _ = writer.Write(payload)
		}))

		ruleSet, err := NewRemoteRuleSet(context.Background(), log.NewNOPFactory().Logger(),
			fmt.Sprintf("updater-not-after-close-%d", trial), option.RuleSet{
				Type:   C.RuleSetTypeRemote,
				Format: C.RuleSetFormatBinary,
				RemoteOptions: option.RemoteRuleSet{
					URL:            server.URL,
					UpdateInterval: badoption.Duration(5 * time.Millisecond),
				},
			})
		require.NoError(t, err)
		ruleSet.httpClient = server.Client()

		updater := NewRuleSetUpdater(context.Background(), []adapter.RuleSet{ruleSet})
		require.NotNil(t, updater)
		updater.Start()

		require.Eventually(t, func() bool { return arrivals.Load() >= 1 }, 10*time.Second,
			2*time.Millisecond, "the first refresh must reach the server before the close can be tested")
		before := arrivals.Load()

		// The flag is raised BEFORE Close is called, and only then is the parked round released:
		// every request that arrives from here on was issued by a loop already told to stop.
		closedFlag.Store(true)
		closeReturned := make(chan struct{})
		go func() {
			defer close(closeReturned)
			_ = updater.Close()
		}()

		select {
		case <-closeReturned:
			release()
			server.Close()
			t.Fatalf("trial %d: Close returned while its in-flight refresh was still parked: the "+
				"barrier that stops a refresh writing into a directory the caller already removed is gone",
				trial)
		case <-time.After(100 * time.Millisecond):
		}

		release()

		select {
		case <-closeReturned:
		case <-time.After(10 * time.Second):
			server.Close()
			t.Fatalf("trial %d: Close did not return after the in-flight refresh completed", trial)
		}

		after := arrivals.Load()
		late := lateArrivals.Load()
		server.Close()

		require.Zero(t, late,
			"trial %d: a request reached the server after Close had cancelled the loop", trial)
		require.Equal(t, before, after,
			"trial %d: the updater issued a new refresh after Close had cancelled it, so Close waited "+
				"for a round the loop started itself instead of the one already in flight", trial)
	}
}

// TestASlowRefreshDoesNotCompressTheUpdateInterval is D-02's own judgment, separate from the
// cancellation one.
//
// # The contract
//
// `update_interval` is a floor BETWEEN refreshes, measured from the end of one to the start of the
// next. Scheduling it from the moment a refresh STARTED means any refresh slower than the interval is
// already overdue when it finishes, the timer is reset to zero, and the loop immediately fetches
// again: for a slow or failing server the configured interval becomes no rate limit at all, at one
// `runtime.GC()` per round.
//
// # Why this needs its own case
//
// The cancellation test (TestCloseDoesNotWaitForARefreshItStartedItself) also drives the timer into
// the overdue state, so reverting ONLY this scheduling line leaves that test green - the scheduling
// half of the fix would then have no red control of its own. This case observes the gap directly: the
// first response is deliberately slower than the interval, and the second request must not arrive
// until a full interval has passed since the first one finished.
//
// The margin is deliberately large (an interval of 200 ms, a first response of 600 ms, and a floor of
// 100 ms) so the assertion reads "was there any back-off at all", not "was the timer punctual". The
// old behaviour lands near zero.
func TestASlowRefreshDoesNotCompressTheUpdateInterval(t *testing.T) {
	const (
		interval            = 200 * time.Millisecond
		firstResponseDelay  = 600 * time.Millisecond
		requiredBackoff     = 100 * time.Millisecond
		secondRequestBudget = 5 * time.Second
	)
	payload := newRemoteRuleSetPayload(t)

	firstResponseDone := make(chan time.Time, 1)
	secondRequest := make(chan time.Time, 1)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if requests.Add(1) == 1 {
			// Slow enough that the interval has already elapsed when this finishes: the state in
			// which a start-relative schedule is overdue.
			time.Sleep(firstResponseDelay)
			_, _ = writer.Write(payload)
			select {
			case firstResponseDone <- time.Now():
			default:
			}
			return
		}
		select {
		case secondRequest <- time.Now():
		default:
		}
		_, _ = writer.Write(payload)
	}))
	defer server.Close()

	ruleSet, err := NewRemoteRuleSet(context.Background(), log.NewNOPFactory().Logger(),
		"updater-interval-floor", option.RuleSet{
			Type:   C.RuleSetTypeRemote,
			Format: C.RuleSetFormatBinary,
			RemoteOptions: option.RemoteRuleSet{
				URL:            server.URL,
				UpdateInterval: badoption.Duration(interval),
			},
		})
	require.NoError(t, err)
	ruleSet.httpClient = server.Client()

	updater := NewRuleSetUpdater(context.Background(), []adapter.RuleSet{ruleSet})
	require.NotNil(t, updater)
	updater.Start()
	defer func() { _ = updater.Close() }()

	var finished time.Time
	select {
	case finished = <-firstResponseDone:
	case <-time.After(10 * time.Second):
		t.Fatal("the first refresh never completed")
	}

	var arrived time.Time
	select {
	case arrived = <-secondRequest:
	case <-time.After(secondRequestBudget):
		// Current code waits a full interval, so the second request does arrive inside this budget.
		t.Fatal("no second refresh arrived: the loop stopped instead of backing off")
	}

	gap := arrived.Sub(finished)
	// The gap is measured from the time the FIRST response finished being written, so it is a lower
	// bound on the real backoff (the client still has to read and commit the body).
	require.GreaterOrEqual(t, gap, requiredBackoff,
		"the next refresh started %s after the previous one finished, with update_interval=%s: "+
			"the interval is being measured from the start of a refresh, so a slow server turns it "+
			"into no rate limit at all", gap, interval)
}

// TestCloseBeforeStartDoesNotBlock is the rollback path.
//
// Router registers updater.Close at StartStateStart and only calls Start at StartStatePostStart, so a
// failure in a later stage closes an updater whose loop never ran. Waiting for a done channel that only
// Start's goroutine closes would block that close forever, and Start after Close must not resurrect it.
func TestCloseBeforeStartDoesNotBlock(t *testing.T) {
	fixture := newUpdaterFixture(t, context.Background(), time.Hour)

	done := make(chan struct{})
	go func() {
		defer close(done)
		require.NoError(t, fixture.updater.Close())
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close blocked on an updater that never started: the router registers it one stage before it starts it")
	}

	// Start after Close is a no-op, not a goroutine nobody will join.
	fixture.updater.Start()
	require.Eventually(t, func() bool { return fixture.hits.Load() == 0 }, time.Second, 10*time.Millisecond,
		"an updater closed before Start must not begin fetching")
	require.NoError(t, fixture.updater.Close())
}
