package rule

import (
	"bytes"
	"context"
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
