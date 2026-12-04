package provider_test

// The Provider's health check writes into the SAME history storage a URLTest group selects from.
// These tests pin what one probe may change: which target's evidence it may replace, what a failure
// may remove, and which generation it belongs to.
//
// The fixture is deliberately end-to-end: a real httptest server is the probe target, and the node's
// dial carries the measurement to it, so the success path really stores a delay and the failure path
// really fails. Nothing here fakes a delay into the storage.

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/provider"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// probeNodeOptions controls one test node.
type probeNodeOptions struct {
	// Fail makes every dial fail, which is how the provider's health check is made to fail without
	// waiting for a timeout.
	Fail *atomic.Bool
	// Gate, when non-nil, blocks the dial until it is closed. It is what makes an in-flight probe
	// observable: the test can hold a probe in the middle of its round, change the configuration,
	// and only then let it finish.
	Gate chan struct{}
	// Entered, when non-nil, receives one value when a dial starts. It is how a test knows the
	// probe has captured its evidence stamps and reached the network.
	Entered chan struct{}
}

// probeNode carries measurements to the httptest server, or fails on demand.
type probeNode struct {
	outbound.Adapter
	options *probeNodeOptions
}

func (*probeNode) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (n *probeNode) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if n.options.Entered != nil {
		select {
		case n.options.Entered <- struct{}{}:
		default:
		}
	}
	if n.options.Gate != nil {
		select {
		case <-n.options.Gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if n.options.Fail != nil && n.options.Fail.Load() {
		return nil, E.New("probe target unreachable")
	}
	return net.Dial(network, destination.String())
}

func (*probeNode) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, E.New("unsupported")
}

// probeFixture is one provider measuring into one history storage.
type probeFixture struct {
	adapter *provider.Adapter
	history *urltest.HistoryStorage
	server  *httptest.Server

	// providerScope is the target scope the adapter stores its own measurements under: the health
	// check URL it was configured with. The failure tests seed and inspect THAT entry, which is the
	// one a provider probe is allowed to change.
	providerScope urltest.MeasurementScope
}

// newProbeFixture builds a provider measuring the fixture's own HTTP server.
func newProbeFixture(t *testing.T) *probeFixture {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	history := urltest.NewHistoryStorage()
	t.Cleanup(func() { _ = history.Close() })
	ctx := service.ContextWithPtr(context.Background(), history)
	factory := log.NewNOPFactory()
	logger := factory.Logger()
	registry := outbound.NewRegistry()
	outbound.Register[probeNodeOptions](registry, "probe", func(_ context.Context, _ adapter.Router, _ log.ContextLogger, tag string, options probeNodeOptions) (adapter.Outbound, error) {
		return &probeNode{Adapter: outbound.NewAdapter("probe", tag, []string{"tcp"}, nil), options: &options}, nil
	})
	endpointManager := endpoint.NewManager(endpoint.NewRegistry())
	manager := outbound.NewManager(registry, endpointManager, "")
	require.NoError(t, manager.Create(ctx, nil, logger, "static", "probe", &probeNodeOptions{}))
	scope := adapter.NewScope(ctx, logger)
	t.Cleanup(func() { _ = scope.Close() })
	for _, stage := range adapter.ListStartStages {
		require.NoError(t, scope.Start("endpoint", endpointManager, stage))
		require.NoError(t, scope.Start("outbound", manager, stage))
	}
	// Health check is DISABLED: these tests drive the rounds themselves, so a refresh cannot start a
	// probe in the background and make the assertions race.
	p := provider.NewAdapter(ctx, nil, manager, factory, logger, "subscription", "inline",
		option.ProviderHealthCheckOptions{
			URL:     server.URL,
			Timeout: badoption.Duration(2 * time.Second),
		})
	require.NoError(t, p.Start())
	t.Cleanup(func() { _ = p.Close() })

	return &probeFixture{
		adapter: &p,
		history: history,
		server:  server,
		// The adapter stores its measurements for the target it actually probes.
		providerScope: mustScope(t, server.URL),
	}
}

// publish replaces the provider's nodes.
func (f *probeFixture) publish(t *testing.T, nodes ...option.Outbound) {
	t.Helper()
	f.adapter.UpdateNodes(nodes)
}

// probeNode builds one published node.
func probeNodeOutbound(tag string, options *probeNodeOptions) option.Outbound {
	return option.Outbound{Type: "probe", Tag: tag, Options: options}
}

// mustScope resolves a target to the identity a measurement is stored under.
func mustScope(t *testing.T, link string) urltest.MeasurementScope {
	t.Helper()
	scope, err := urltest.NewMeasurementScope(link, nil)
	require.NoError(t, err)
	return scope
}

// seedOtherTarget gives a tag a measurement against a target this provider does not measure, and
// returns the scope-ownership stamp an in-flight group probe would have captured before the round.
//
// This is the shape the group path uses: capture the stamps at probe start, then write through the
// owned API, so a drop that lands in between refuses the write instead of resurrecting evidence.
func seedOtherTarget(t *testing.T, history *urltest.HistoryStorage, tag string, scope urltest.MeasurementScope) urltest.EvidenceOwnership {
	t.Helper()
	started := time.Now().Add(-time.Minute)
	history.StoreHealthHistory(tag, scope, &adapter.URLTestHistory{Time: started, Delay: 42})
	history.StoreDisplayHistory(tag, scope, &adapter.URLTestHistory{Time: started, Delay: 42})
	tagEpoch, scopeEpoch := history.EvidenceStamp(tag, scope)
	return urltest.EvidenceOwnership{TagEpoch: tagEpoch, ScopeEpoch: scopeEpoch}
}

// TestAProviderFailureKeepsOtherTargetsEvidenceAndInFlightRounds is the failure-isolation contract.
//
// A probe against the provider's own target that fails says nothing about the node measured against
// another URL, and nothing about a group round already in flight. The old failure branch called
// DeleteURLTestHistory, which removes BOTH layers for the whole tag and bumps the tag's evidence
// epoch - so one provider URL's failure erased another group's selection evidence, erased the node's
// last successful display measurement, and voided every in-flight round for that node.
func TestAProviderFailureKeepsOtherTargetsEvidenceAndInFlightRounds(t *testing.T) {
	fixture := newProbeFixture(t)
	otherScope := mustScope(t, "https://another-target.example/generate_204")

	var failing atomic.Bool
	failing.Store(true)
	fixture.publish(t,
		probeNodeOutbound("failing", &probeNodeOptions{Fail: &failing}),
		probeNodeOutbound("healthy", &probeNodeOptions{}),
	)

	const failingTag = "subscription/failing"
	ownership := seedOtherTarget(t, fixture.history, failingTag, otherScope)
	// The provider's own target has an older measurement, which THIS failure is allowed to remove:
	// "not measured" is the correct state after a failed probe of that target.
	fixture.history.StoreHealthHistory(failingTag, fixture.providerScope,
		&adapter.URLTestHistory{Time: time.Now().Add(-2 * time.Minute), Delay: 7})

	_, err := fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)

	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(failingTag, otherScope),
		"a failure against the provider's target must not delete another target's health evidence")
	require.NotNil(t, fixture.history.LoadURLTestHistory(failingTag),
		"a failure must not delete the node's last successful display measurement")
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(failingTag, fixture.providerScope),
		"the failed target's own stale measurement must be removed")

	result, loaded := fixture.history.LoadDisplayResult(failingTag)
	require.True(t, loaded, "a genuine failure is a display terminal state, not an absence")
	require.True(t, result.Failed(), "the terminal result must say the probe failed")

	tagEpoch, scopeEpoch := fixture.history.EvidenceStamp(failingTag, otherScope)
	require.Equal(t, ownership.TagEpoch, tagEpoch,
		"a failed probe must not drop the tag's evidence epoch: that would void in-flight rounds for every target")
	require.Equal(t, ownership.ScopeEpoch, scopeEpoch)
	require.True(t, fixture.history.StoreHealthHistoryOwned(failingTag, otherScope,
		&adapter.URLTestHistory{Time: time.Now(), Delay: 43}, ownership),
		"a group round that was already in flight against another target must still be able to publish")

	// The healthy member was measured, so the round is not a blanket refusal.
	require.NotNil(t, fixture.history.LoadURLTestHistoryFor("subscription/healthy", fixture.providerScope),
		"the healthy member must still be measured against the provider's target")
}

// TestAProviderSuccessReplacesTheFailureTerminalState pins the pair rule: the display terminal state
// is written for BOTH outcomes, so a member that fails once and succeeds afterwards shows its delay
// rather than a failure that outlives it.
func TestAProviderSuccessReplacesTheFailureTerminalState(t *testing.T) {
	fixture := newProbeFixture(t)
	var failing atomic.Bool
	failing.Store(true)
	fixture.publish(t, probeNodeOutbound("member", &probeNodeOptions{Fail: &failing}))

	_, err := fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	result, loaded := fixture.history.LoadDisplayResult("subscription/member")
	require.True(t, loaded)
	require.True(t, result.Failed())

	failing.Store(false)
	_, err = fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	result, loaded = fixture.history.LoadDisplayResult("subscription/member")
	require.True(t, loaded)
	require.False(t, result.Failed(), "a later success must replace the earlier failure terminal state")
	require.NotZero(t, result.Delay)
}

// TestAProviderFailureVoidsTheInFlightProbeItOvertook is the SAME-TARGET half of the in-flight
// contract, and the shape two real probes can produce: a URLTest group round for the same
// (node, target) was already at the network when the provider's own probe started later, failed,
// and removed the evidence. The group's result describes an earlier path, so it must not land
// afterwards and restore the health evidence the failure removed.
//
// The failure-recorded-as-absence detail is the reason the timestamp rule cannot cover this on its
// own: with nothing stored, there is no record for the late write to be older than. The failure
// therefore advances the target's scope epoch, and the in-flight probe's stamp no longer matches.
func TestAProviderFailureVoidsTheInFlightProbeItOvertook(t *testing.T) {
	fixture := newProbeFixture(t)
	const tag = "subscription/member"
	var failing atomic.Bool
	failing.Store(true)
	fixture.publish(t, probeNodeOutbound("member", &probeNodeOptions{Fail: &failing}))

	// The in-flight group probe captures its stamps BEFORE the provider's round starts, and its
	// result is stamped with its own start - earlier than the failure.
	tagEpoch, scopeEpoch := fixture.history.EvidenceStamp(tag, fixture.providerScope)
	inFlight := urltest.EvidenceOwnership{TagEpoch: tagEpoch, ScopeEpoch: scopeEpoch}
	probeStart := time.Now().Add(-time.Second)

	_, err := fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"the failed probe must leave the target unmeasured")

	// The older attempt finishes after the failure: both of its records must be refused.
	require.False(t, fixture.history.StoreHealthHistoryOwned(tag, fixture.providerScope,
		&adapter.URLTestHistory{Time: probeStart, Delay: 25}, inFlight),
		"an attempt that started before the failure must not restore the removed health evidence")
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope))
	require.False(t, fixture.history.StoreDisplayResult(tag, fixture.providerScope, 25,
		probeStart, time.Now(), &inFlight))
	result, loaded := fixture.history.LoadDisplayResultFor(tag, fixture.providerScope)
	require.True(t, loaded)
	require.True(t, result.Failed(), "the failure must remain the target's terminal state")

	// The advance is not permanent damage: a round that starts afterwards captures the new stamps
	// and publishes normally.
	failing.Store(false)
	_, err = fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"a probe that started after the failure must still be able to publish")
}

// TestAProviderCustomTargetDoesNotWriteTheDefaultTargetsEvidence is the scope-identity contract.
//
// A delay belongs to a (node, target) pair. The provider's health check may be configured with its
// own url, and the result of that probe was nevertheless registered under the DEFAULT target -
// because the storage call it used took no target at all. A URLTest group that sets no url of its
// own then reads a measurement of a different URL as though it were its own evidence: interval
// skipping, ordering and tolerance all act on a number that answers another question.
func TestAProviderCustomTargetDoesNotWriteTheDefaultTargetsEvidence(t *testing.T) {
	fixture := newProbeFixture(t)
	const tag = "subscription/member"
	var failing atomic.Bool
	fixture.publish(t, probeNodeOutbound("member", &probeNodeOptions{Fail: &failing}))

	_, err := fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)

	defaultScope := mustScope(t, urltest.DefaultURLTestURL)
	customScope := mustScope(t, fixture.server.URL)
	require.NotEqual(t, customScope, defaultScope, "the fixture must use a custom probe target")

	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, defaultScope),
		"a probe of the configured url must not be registered as evidence for the default target")
	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(tag, customScope),
		"the measurement belongs to the target that was actually probed")

	_, loaded := fixture.history.LoadDisplayResultFor(tag, defaultScope)
	require.False(t, loaded,
		"the scoped display result belongs to the probed target as well, not to the default one")
	_, loaded = fixture.history.LoadDisplayResultFor(tag, customScope)
	require.True(t, loaded)

	// The tag-level display entry is still the node's most recent successful measurement.
	require.NotNil(t, fixture.history.LoadURLTestHistory(tag))

	// A FAILURE at the custom target must likewise leave the default target alone: it removes the
	// custom scope's entry (written by the success above) and nothing else.
	fixture.history.StoreHealthHistory(tag, defaultScope, &adapter.URLTestHistory{Time: time.Now(), Delay: 42})
	failing.Store(true)
	_, err = fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(tag, defaultScope),
		"a failed probe of the custom target must not delete the default target's evidence")
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, customScope),
		"the custom target's own stale measurement must be removed by its failure")
}

// TestAProviderInFlightProbeCannotWriteBackAfterItsNodeIsReplaced is the generation contract.
//
// A probe captures the evidence stamps when it STARTS. A same-tag replacement in the meantime drops
// that node's evidence and bumps the tag's epoch, so the probe is measuring an object that is gone:
// its result must be refused rather than written back under the tag the NEW object now owns.
// Otherwise a URLTest group orders the replacement on a dead server's latency, and the node list
// shows a measurement of an object that no longer exists.
//
// The second half pins the other direction: the replacement's own probe captures the NEW stamps and
// publishes normally.
func TestAProviderInFlightProbeCannotWriteBackAfterItsNodeIsReplaced(t *testing.T) {
	fixture := newProbeFixture(t)
	const tag = "subscription/moved"
	gate := make(chan struct{})
	entered := make(chan struct{}, 1)
	fixture.publish(t, probeNodeOutbound("moved", &probeNodeOptions{Gate: gate, Entered: entered}))

	roundDone := make(chan struct{})
	go func() {
		defer close(roundDone)
		_, _ = fixture.adapter.HealthCheck(context.Background())
	}()
	<-entered // the old object's probe has captured its stamps and is at the network

	// Replace the node under the same tag: this drops the tag's evidence and bumps its epoch.
	fixture.publish(t, probeNodeOutbound("moved", &probeNodeOptions{}))
	close(gate) // let the OLD probe finish successfully, so only the ownership can refuse it
	<-roundDone

	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"a probe that started before the replacement must not publish under the replacement's tag")
	_, loaded := fixture.history.LoadDisplayResult(tag)
	require.False(t, loaded,
		"the discarded result must not appear as the replacement's latest completed probe either")

	// The NEW object's own round captures the current stamps and publishes.
	_, err := fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"the replacement's own probe must be able to publish health evidence")
	result, loaded := fixture.history.LoadDisplayResult(tag)
	require.True(t, loaded)
	require.False(t, result.Failed())
}

// TestACancelledProviderRoundIsNotAVerdictAboutTheNode is the cancellation contract.
//
// A round that the caller withdraws (provider shutdown, a cancelled manual check) did not measure
// anything: the probe was ended by our own context, not by the node. Treating its error as a probe
// failure would delete a valid measurement and put a timeout on screen - a fact about the core read
// as a fact about the node. The same applies to the process closing a transport underneath a probe.
func TestACancelledProviderRoundIsNotAVerdictAboutTheNode(t *testing.T) {
	fixture := newProbeFixture(t)
	const tag = "subscription/member"
	gate := make(chan struct{})
	entered := make(chan struct{}, 1)
	fixture.publish(t, probeNodeOutbound("member", &probeNodeOptions{Gate: gate, Entered: entered}))
	fixture.history.StoreHealthHistory(tag, fixture.providerScope,
		&adapter.URLTestHistory{Time: time.Now(), Delay: 11})

	ctx, cancel := context.WithCancel(context.Background())
	roundDone := make(chan struct{})
	go func() {
		defer close(roundDone)
		_, _ = fixture.adapter.HealthCheck(ctx)
	}()
	<-entered
	cancel() // the caller withdraws; the blocked dial reports context.Canceled
	<-roundDone

	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"a cancelled round must not delete the node's health evidence")
	_, loaded := fixture.history.LoadDisplayResult(tag)
	require.False(t, loaded,
		"a cancelled round must not be recorded as a failed probe")
}

// queuePassedNodes publishes eleven probe nodes, starts one round, and waits until the batch has all
// but one of them at the network. It returns the nodes, a finish function that releases the held
// dials and yields the round's result, the entered signals, and the index of the node whose work item
// is still QUEUED.
//
// The provider batches ten at a time, so with eleven nodes exactly one item waits for a slot. That
// queued item is the object this file's queue tests replace or remove: at the moment they change the
// configuration it has not captured anything yet, and the defect was that it captured the
// replacement's epoch when it finally ran.
func queuePassedNodes(t *testing.T, fixture *probeFixture, tags ...string) ([]option.Outbound, func() map[string]uint16, []chan struct{}, int) {
	t.Helper()
	gate := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(gate) })
	}
	nodes := make([]option.Outbound, 0, len(tags))
	entered := make([]chan struct{}, 0, len(tags))
	for _, tag := range tags {
		signal := make(chan struct{}, 1)
		nodes = append(nodes, probeNodeOutbound(tag, &probeNodeOptions{Gate: gate, Entered: signal}))
		entered = append(entered, signal)
	}
	require.NoError(t, fixture.adapter.UpdateNodes(nodes))
	roundResult := make(chan map[string]uint16, 1)
	roundDone := make(chan struct{})
	go func() {
		defer close(roundDone)
		result, _ := fixture.adapter.HealthCheck(context.Background())
		roundResult <- result
	}()
	t.Cleanup(func() {
		release()
		<-roundDone
	})
	require.Eventually(t, func() bool {
		active := 0
		for _, signal := range entered {
			active += len(signal)
		}
		return active == 10
	}, time.Second, time.Millisecond, "ten probes must be at the network and one must still be queued")
	queued := -1
	for index, signal := range entered {
		if len(signal) == 0 {
			queued = index
			break
		}
	}
	require.NotEqual(t, -1, queued, "one work item must still be waiting for a batch slot")
	require.Equal(t, 11, len(nodes))
	finish := func() map[string]uint16 {
		release()
		<-roundDone
		return <-roundResult
	}
	return nodes, finish, entered, queued
}

// TestAQueuedProbeCannotPublishAfterItsNodeIsReplaced is the QUEUE half of the ownership contract.
//
// The round decides what to measure, then hands the work to a ten-slot batch; an eleventh item can
// wait while a refresh replaces the object it was queued for. The defect was that the item captured
// its evidence stamps only after it obtained a slot, i.e. AFTER the replacement had dropped the tag's
// evidence and bumped the epoch: the old object's latency was then stored as the NEW object's
// measurement, and a URLTest group selected a node that had just been pointed at a dead server.
//
// The queued item must neither dial the retired object nor report a delay for the replacement. The
// replacement's own rounds then produce its negative and its positive result independently, so the
// fix does not turn the tag into a permanently unmeasurable node.
func TestAQueuedProbeCannotPublishAfterItsNodeIsReplaced(t *testing.T) {
	fixture := newProbeFixture(t)
	nodes, finish, entered, queued := queuePassedNodes(t, fixture, "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k")
	tag := "subscription/" + nodes[queued].Tag
	documentTag := nodes[queued].Tag
	before, found := fixture.adapter.Outbound(tag)
	require.True(t, found)
	require.Zero(t, len(entered[queued]), "the queued item must not have dialed its object yet")

	// The replacement is a failing object: a result published for the old object would show the
	// replacement as healthy, which is exactly the misleading state the defect produced.
	var replacementFails atomic.Bool
	replacementFails.Store(true)
	nodes[queued] = probeNodeOutbound(documentTag, &probeNodeOptions{Fail: &replacementFails})
	require.NoError(t, fixture.adapter.UpdateNodes(nodes))
	after, found := fixture.adapter.Outbound(tag)
	require.True(t, found)
	require.NotSame(t, before, after, "the fixture must have replaced the object under the same tag")
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"the replacement starts unmeasured")

	round := finish()
	require.NotContains(t, round, tag,
		"a probe queued for the replaced object must not report a delay for the replacement")
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"a probe queued for the replaced object must not store health evidence for the replacement")
	_, loaded := fixture.history.LoadDisplayResult(tag)
	require.False(t, loaded,
		"a probe queued for the replaced object must not leave a display result for the replacement")

	// The replacement's own round records its failure as the target's terminal state.
	result, err := fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	require.NotContains(t, result, tag)
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope))
	display, loaded := fixture.history.LoadDisplayResultFor(tag, fixture.providerScope)
	require.True(t, loaded, "the replacement's failed probe is its own terminal result")
	require.True(t, display.Failed())

	// ... and its own success afterwards, so the tag is measurable by the new object.
	replacementFails.Store(false)
	result, err = fixture.adapter.HealthCheck(context.Background())
	require.NoError(t, err)
	require.Contains(t, result, tag, "the replacement's own successful probe must be reported")
	require.NotNil(t, fixture.history.LoadURLTestHistoryFor(tag, fixture.providerScope),
		"the replacement's own successful probe must be stored")
	display, loaded = fixture.history.LoadDisplayResultFor(tag, fixture.providerScope)
	require.True(t, loaded)
	require.False(t, display.Failed())
}

// TestAQueuedProbeCannotPublishAfterItsNodeIsRemoved is the REMOVAL half: the tag is gone from the
// manager and the provider's publication, and the queued item must not recreate evidence for it (a
// later subscription may reuse the tag for an unrelated object).
func TestAQueuedProbeCannotPublishAfterItsNodeIsRemoved(t *testing.T) {
	fixture := newProbeFixture(t)
	nodes, finish, entered, queued := queuePassedNodes(t, fixture, "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k")
	removedTag := "subscription/" + nodes[queued].Tag
	remaining := make([]option.Outbound, 0, len(nodes)-1)
	remaining = append(remaining, nodes[:queued]...)
	remaining = append(remaining, nodes[queued+1:]...)
	require.NoError(t, fixture.adapter.UpdateNodes(remaining))
	_, found := fixture.adapter.Outbound(removedTag)
	require.False(t, found, "the removed node must no longer be published")

	round := finish()
	require.NotContains(t, round, removedTag,
		"a probe queued for a removed object must not report a delay for its freed tag")
	require.Nil(t, fixture.history.LoadURLTestHistoryFor(removedTag, fixture.providerScope))
	_, loaded := fixture.history.LoadDisplayResult(removedTag)
	require.False(t, loaded,
		"a probe queued for a removed object must not leave a display result behind")
	require.Zero(t, len(entered[queued]), "the queued item must not dial the removed object")
}
