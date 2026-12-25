package oomkiller

// Memory-director wiring host comparison (JJB-IOS-MEM-02, M04/M11/M14; DNS holder).
//
// This is a LOCAL HOST comparison, not a device measurement. The footprint sample, the 5
// connection count and the clock are controlled inputs; the DNS router/client/cache/budget
// and its store are REAL objects from package dns, filled through the real LookupFamilies
// path over a fake transport (no network). The adaptiveTimer poll, the single reclaim queue
// and executor, the DNS TrimMemoryCache ledger changes and the planner receipts are all real.
//
// Sequence (mirrors A/lead/minimal-path.md's +31s correction):
//
//	45 MiB Critical edge -> existing crisis pass (its L1 only removes expired entries)
//	+31s 41 MiB (5 connections) -> old drop-triggered idle runs (not swallowed by the new path);
//	     the live DNS entries survive its L1 TrimExpiredCaches and the low-yield pass sets its
//	     existing 30s idle cooldown.
//	resample 41 MiB -> no second idle and no director action: the old cooldown+release throttle
//	     gate the candidate offer; the planner is not handed a candidate while the old path's
//	     opportunity/cooldown is in force.
//	+31s 46 MiB (no drop; old idle cannot fire) -> director Next() selects the real DNS
//	     memory-cache candidate and queues reclaimDirector through the normal path; the
//	     executor really calls router.TrimMemoryCache and the ledger entries/bytes fall.
//	poll applies the owner receipt -> receipt+re-measure are separate Decision fields; a
//	     fresh candidate (the cache was refilled) makes the planner act again; when no
//	     candidate remains the planner returns Stop with a readable reason.
//
// Negative controls are documented at the bottom of this file; evidence contains overlay
// mutations that delete the real TrimMemoryCache call / the receipt mapping and make this
// test fail.

import (
	"context"
	"fmt"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	dnsPkg "github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// memoryDirectorTestNetworkManager is only what dns.NewRouter's context asks of the
// NetworkManager. It deliberately does not implement any trim capability.
type memoryDirectorTestNetworkManager struct {
	adapter.NetworkManager
}

func (m *memoryDirectorTestNetworkManager) NetworkEnvironment() uint64 { return 0 }
func (m *memoryDirectorTestNetworkManager) FlushSystemDNSCache()       {}

// memoryDirectorTestTransport answers A/AAAA from one address. The point is that the real
// DNS client stores the answer in its real cache and charges its real byte budget; no
// network is involved.
type memoryDirectorTestTransport struct {
	adapter.DNSTransport

	access    sync.Mutex
	exchanges int
	// txtStrings > 0 makes each A answer carry one large TXT record as well. The cache
	// charges the whole response (the real estimateDNSResponseBytes walk), so the host
	// comparison can fill the ledger beyond the 6 MiB over-trigger excess without any
	// device or real network.
	txtStrings int
}

func (t *memoryDirectorTestTransport) Type() string                                   { return "memory-director-test" }
func (t *memoryDirectorTestTransport) Tag() string                                    { return "memory-director-test" }
func (t *memoryDirectorTestTransport) Dependencies() []string                         { return nil }
func (t *memoryDirectorTestTransport) Reset()                                         {}
func (t *memoryDirectorTestTransport) Close() error                                   { return nil }
func (t *memoryDirectorTestTransport) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (t *memoryDirectorTestTransport) Exchange(_ context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	t.access.Lock()
	t.exchanges++
	t.access.Unlock()
	response := new(mDNS.Msg)
	response.SetReply(message)
	if len(message.Question) == 0 {
		return response, nil
	}
	question := message.Question[0]
	switch question.Qtype {
	case mDNS.TypeA:
		response.Answer = append(response.Answer, &mDNS.A{
			Hdr: mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 300},
			A:   netip.MustParseAddr("192.0.2.1").AsSlice(),
		})
		if t.txtStrings > 0 {
			txt := make([]string, t.txtStrings)
			for index := range txt {
				txt[index] = strings.Repeat("x", 250)
			}
			response.Answer = append(response.Answer, &mDNS.TXT{
				Hdr: mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeTXT, Class: mDNS.ClassINET, Ttl: 300},
				Txt: txt,
			})
		}
	case mDNS.TypeAAAA:
		response.Answer = append(response.Answer, &mDNS.AAAA{
			Hdr:  mDNS.RR_Header{Name: question.Name, Rrtype: mDNS.TypeAAAA, Class: mDNS.ClassINET, Ttl: 300},
			AAAA: netip.MustParseAddr("2001:db8::1").AsSlice(),
		})
	}
	return response, nil
}

func (t *memoryDirectorTestTransport) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(*mDNS.Msg, error)) {
	go callback(t.Exchange(ctx, message))
}

func (t *memoryDirectorTestTransport) exchangeCount() int {
	t.access.Lock()
	defer t.access.Unlock()
	return t.exchanges
}

type memoryDirectorHostFixture struct {
	*zeroIdleFixture
	router       *dnsPkg.Router
	transport    *memoryDirectorTestTransport
	domainSerial int
}

func newMemoryDirectorHostFixture(t *testing.T, initialEntries int) *memoryDirectorHostFixture {
	t.Helper()
	ctx := singservice.ContextWith[adapter.NetworkManager](context.Background(), &memoryDirectorTestNetworkManager{})
	router, err := dnsPkg.NewRouter(ctx, log.NewNOPFactory(), option.DNSOptions{
		RawDNSOptions: option.RawDNSOptions{
			ReverseMapping: true,
			DNSClientOptions: option.DNSClientOptions{
				CacheCapacity: 4096, // the existing 2048 B/entry derivation reaches its 8 MiB ceiling
			},
		},
	})
	require.NoError(t, err)
	require.NoError(t, router.Start(adapter.StartStateStart, &adapter.Scope{}))

	fixture := &memoryDirectorHostFixture{
		zeroIdleFixture: newZeroIdleFixture(t, 45),
		router:          router,
		transport:       &memoryDirectorTestTransport{txtStrings: 220},
	}
	fixture.conns.count.Store(5)
	require.NoError(t, fixture.fillCache(t, initialEntries))

	timer := fixture.adaptiveTimer
	timer.memoryDirectorDNSStats = router.MemoryCacheStats
	timer.memoryDirectorDNSTrim = router.TrimMemoryCache
	timer.memoryDirectorDNSTrimGeneration = router.TrimMemoryCacheIfGeneration
	timer.memoryDirectorDNSRestore = router.RestoreMemoryCacheBudget
	timer.memoryDirectorBudgetVersion = resourceguard.BudgetVersion(7)
	// The old L1 path stays the real DNS expired-entry trim; the fixture's layer flag is kept
	// so recordedOrder still says "cache".
	originalTrimCaches := timer.trimCaches
	timer.trimCaches = func(ctx context.Context) int {
		trimmed := router.TrimExpiredCaches()
		if originalTrimCaches != nil {
			originalTrimCaches(ctx)
		}
		return trimmed
	}
	return fixture
}

func (h *memoryDirectorHostFixture) fillCache(t *testing.T, count int) error {
	t.Helper()
	for index := 0; index < count; index++ {
		h.domainSerial++
		domain := fmt.Sprintf("memory-director-%03d.example.", h.domainSerial)
		var results []adapter.DNSFamilyResult
		err := h.router.LookupFamilies(context.Background(), domain, adapter.DNSQueryOptions{
			Transport:      h.transport,
			LookupStrategy: C.DomainStrategyIPv4Only,
		}, func(result adapter.DNSFamilyResult) {
			results = append(results, result)
		})
		if err != nil {
			return err
		}
		if len(results) != 1 {
			return fmt.Errorf("lookup for %s returned %d family results", domain, len(results))
		}
	}
	return nil
}

// pollStable makes the runtime goroutine count equal to the previous sample before poll, so
// unrelated scheduler noise cannot become a "connection/goroutine drop" idle opportunity.
// The footprint itself is the fixture's controlled atomic.
func (h *memoryDirectorHostFixture) pollStable() {
	h.adaptiveTimer.access.Lock()
	h.adaptiveTimer.lastGoroutines = runtime.NumGoroutine()
	h.adaptiveTimer.access.Unlock()
	h.adaptiveTimer.poll()
}

func (h *memoryDirectorHostFixture) directorReceiptCount() int {
	h.adaptiveTimer.access.Lock()
	defer h.adaptiveTimer.access.Unlock()
	return len(h.adaptiveTimer.memoryDirectorReceipts)
}

func (h *memoryDirectorHostFixture) waitDirectorExecuted(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return h.adaptiveTimer.executorIdle() && h.directorReceiptCount() > 0
	}, 5*time.Second, time.Millisecond, "director request must finish on the reclaim executor")
}

func (h *memoryDirectorHostFixture) report(t *testing.T) memoryDirectorReport {
	t.Helper()
	produced := h.adaptiveTimer.memoryDirectorMetadata()
	require.NotNil(t, produced)
	report, ok := produced.(memoryDirectorReport)
	require.True(t, ok)
	return report
}

func memoryDirectorEventsFor(report memoryDirectorReport, actionID string) []memoryDirectorEvent {
	var events []memoryDirectorEvent
	for _, event := range report.Events {
		if event.ActionID == actionID {
			events = append(events, event)
		}
	}
	return events
}

func TestMemoryDirectorWiringHost45To41To46WithRealDNSCache(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer

	initial := host.router.MemoryCacheStats()
	t.Logf("initial DNS stats: %+v exchanges=%d", initial, host.transport.exchangeCount())
	require.True(t, initial.Available)
	require.Greater(t, initial.UsedBytes, int64(0))
	require.Greater(t, initial.ExactEntries, 0)
	require.Greater(t, initial.UsedBytes, int64(6*1024*1024),
		"fixture must fill beyond the 46 MiB over-40 MiB trigger excess so a second candidate remains")
	require.Greater(t, host.transport.exchangeCount(), 0)

	// ---- 45 MiB: first Critical edge -> existing crisis pass, no director action yet -----
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	crisisSnapshot := host.observer.snapshot(*host.clock)
	require.Equal(t, uint64(1), crisisSnapshot.Actions)
	require.Equal(t, uint64(1), crisisSnapshot.CrisisActions)
	require.Zero(t, crisisSnapshot.IdleActions)
	firstReport := host.report(t)
	require.NotEqual(t, MemoryDirectorDecisionAction, firstReport.LastDecision.Kind,
		"the trigger edge belongs to the existing crisis pass")
	_, pending := timer.memoryDirector.PendingAction()
	require.False(t, pending, "no director action may be pending after the crisis edge poll")
	afterCrisis := host.router.MemoryCacheStats()
	require.Equal(t, initial.UsedBytes, afterCrisis.UsedBytes,
		"the crisis L1 TrimExpiredCaches must not evict live DNS entries")

	// Same 45 MiB sample again, immediately: the old crisis pass (and its 30s cooldown) already
	// covered this pressure episode, so neither old path nor director repeats anything.
	host.pollStable()
	require.Equal(t, uint64(1), host.actions())
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// ---- +31s: 41 MiB with 5 connections -> old drop-triggered idle (not swallowed) -------
	host.advance(31 * time.Second)
	host.setUsage(41)
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	after41 := host.observer.snapshot(*host.clock)
	require.Equal(t, uint64(2), after41.Actions)
	require.Equal(t, uint64(1), after41.CrisisActions)
	require.Equal(t, uint64(1), after41.IdleActions,
		"the legacy 41 MiB drop opportunity must still run exactly one ordinary idle pass")
	require.True(t, timer.executorIdle())
	after41DNS := host.router.MemoryCacheStats()
	require.Equal(t, initial.UsedBytes, after41DNS.UsedBytes,
		"old idle L1 is TrimExpiredCaches (expired only): live ledger entries remain for the new holder")
	require.Contains(t, host.recordedOrder(), "pools", "the old idle pass really ran its layer walk")

	// Resample the same 41 MiB sample: old idle set its existing low-yield idle cooldown; the
	// director's canOffer gate honours it and the queue is not offered a candidate. No repeat.
	host.pollStable()
	require.Equal(t, uint64(2), host.actions())
	require.True(t, timer.executorIdle())
	resampleReport := host.report(t)
	require.NotEqual(t, MemoryDirectorDecisionAction, resampleReport.LastDecision.Kind)
	require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// ---- +31s: 46 MiB (no drop) -> the director selects the real DNS cache holder ---------
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind,
		"46 MiB sustained Triggered must produce the next action after 41's old idle cooldown")
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, selected.LastDecision.Action.Kind)
	require.Equal(t, memoryDirectorDNSCandidateID, selected.LastDecision.Action.CandidateID)
	require.Equal(t, memoryDirectorDNSOwner, selected.LastDecision.Action.Owner)
	require.Equal(t, memoryDirectorDNSCandidateID, selected.LastDecision.Action.SharedGroup)
	require.Equal(t, resourceguard.BudgetVersion(7), selected.LastDecision.Action.BudgetVersion)
	require.NotZero(t, selected.LastDecision.Action.Generation)
	require.NotEmpty(t, selected.LastDecision.ActionID)
	require.NotEmpty(t, selected.LastDecision.DedupKey)
	require.Greater(t, selected.LastDecision.Action.RemainingEstimateBytes, uint64(0))
	firstActionID := selected.LastDecision.ActionID

	// It really went through the normal reclaim executor and called the real owner.
	host.waitDirectorExecuted(t)
	afterDNSTrim := host.router.MemoryCacheStats()
	require.Less(t, afterDNSTrim.UsedBytes, initial.UsedBytes,
		"the real DNS ledger bytes must drop after the planner-selected TrimMemoryCache")
	require.Less(t, afterDNSTrim.ExactEntries, initial.ExactEntries,
		"real entries must be evicted, not just a limit field")
	require.Zero(t, afterDNSTrim.ExcessReleases)

	// The receipt and the re-measure are a separate decision from the selection.
	host.pollStable()
	afterReceipt := host.report(t)
	require.True(t, afterReceipt.LastDecision.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, afterReceipt.LastDecision.Outcome)
	require.Equal(t, firstActionID, afterReceipt.LastDecision.Receipt.ActionID)
	require.Equal(t, uint64(initial.UsedBytes-afterDNSTrim.UsedBytes), afterReceipt.LastDecision.CreditedBytes,
		"only the actual (believed) evicted bytes reported by the owner are credited")
	require.Equal(t, MemoryDirectorDecisionAction, afterReceipt.LastDecision.Kind,
		"after the real ledger drop a still-available candidate makes the same Next continue")
	require.NotEqual(t, firstActionID, afterReceipt.LastDecision.ActionID)
	secondActionID := afterReceipt.LastDecision.ActionID

	// The action selected, queued, started and completed are distinct journal facts.
	events := memoryDirectorEventsFor(afterReceipt, firstActionID)
	var names []string
	for _, event := range events {
		names = append(names, event.Event)
	}
	require.Contains(t, names, "queued")
	require.Contains(t, names, "started")
	require.Contains(t, names, "completed")
	completed := false
	for _, event := range events {
		if event.Event == "completed" && event.ActualReleasedBytes > 0 {
			completed = true
		}
	}
	require.True(t, completed, "completion must carry the owner's actual evicted bytes")

	// ---- the continued action is the planner's again: the fresh stats drive the last trim ---
	host.waitDirectorExecuted(t)
	afterSecondTrim := host.router.MemoryCacheStats()
	require.Less(t, afterSecondTrim.UsedBytes, afterDNSTrim.UsedBytes)
	require.Zero(t, afterSecondTrim.UsedBytes)

	host.pollStable()
	finalReport := host.report(t)
	require.True(t, finalReport.LastDecision.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeSuccess, finalReport.LastDecision.Outcome)
	require.Equal(t, secondActionID, finalReport.LastDecision.Receipt.ActionID)
	require.Equal(t, MemoryDirectorDecisionStop, finalReport.LastDecision.Kind)
	require.Contains(t, finalReport.LastDecision.Reason, "no candidate offered")
	require.Equal(t, uint64(initial.UsedBytes), finalReport.LastDecision.CreditedBytes)
	require.Equal(t, uint64(initial.UsedBytes), timer.memoryDirector.CreditedBytes())

	// The bounded decision history contains the action rows and the receipts/stop rows; every
	// action row is chainable by ActionID to its receipt and to the next decision.
	seenAction, seenReceipt := false, false
	for _, decision := range finalReport.Decisions {
		if decision.Kind == MemoryDirectorDecisionAction && decision.ActionID == firstActionID {
			seenAction = true
			require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
			require.Equal(t, memoryDirectorDNSOwner, decision.Action.Owner)
		}
		if decision.ReceiptApplied && decision.Receipt.ActionID == firstActionID {
			seenReceipt = true
			require.Equal(t, firstActionID, decision.Receipt.ActionID)
			require.Equal(t, uint64(initial.UsedBytes-afterDNSTrim.UsedBytes), decision.CreditedBytes)
		}
	}
	require.True(t, seenAction)
	require.True(t, seenReceipt)
}

// TestMemoryDirectorWiringDNSCandidateFromStats checks the pure stats->candidate derivation:
// the target follows the owner's UsedBytes and the timer's already-existing trigger (no new
// threshold). No owner is called here.
func TestMemoryDirectorWiringDNSCandidateFromStats(t *testing.T) {
	const used = int64(8 * 1024 * 1024)
	stats := adapter.MemoryCacheStats{Available: true, UsedBytes: used}

	// 46 MiB with a 40 MiB trigger: over-trigger excess is 6 MiB; the target leaves 2 MiB.
	candidate, ok := memoryDirectorDNSCacheCandidate(stats, 46*1024*1024, 40*1024*1024, 9)
	require.True(t, ok)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, candidate.Kind)
	require.Equal(t, memoryDirectorDNSCandidateID, candidate.ID)
	require.Equal(t, memoryDirectorDNSOwner, candidate.Owner)
	require.Equal(t, uint64(9), candidate.Generation)
	require.Equal(t, memoryDirectorDNSCandidateID, candidate.SharedGroup)
	require.True(t, candidate.Available)
	require.Equal(t, uint64(2*1024*1024), candidate.TargetBytes)
	require.Equal(t, uint64(6*1024*1024), candidate.EstimateBytes)

	// Excess >= used: target zero (evict the rebuildable ledger down to nothing).
	candidate, ok = memoryDirectorDNSCacheCandidate(adapter.MemoryCacheStats{Available: true, UsedBytes: 1024}, 46*1024*1024, 40*1024*1024, 1)
	require.True(t, ok)
	require.Zero(t, candidate.TargetBytes)
	require.Equal(t, uint64(1024), candidate.EstimateBytes)

	// Triggered hysteresis band (footprint <= trigger): bounded half step from UsedBytes.
	candidate, ok = memoryDirectorDNSCacheCandidate(stats, 37*1024*1024, 40*1024*1024, 1)
	require.True(t, ok)
	require.Equal(t, uint64(4*1024*1024), candidate.TargetBytes)
	require.Equal(t, uint64(4*1024*1024), candidate.EstimateBytes)

	// No available cache, no used bytes, or no release to ask for -> no candidate.
	_, ok = memoryDirectorDNSCacheCandidate(adapter.MemoryCacheStats{Available: false, UsedBytes: used}, 46*1024*1024, 40*1024*1024, 1)
	require.False(t, ok)
	_, ok = memoryDirectorDNSCacheCandidate(adapter.MemoryCacheStats{Available: true, UsedBytes: 0}, 46*1024*1024, 40*1024*1024, 1)
	require.False(t, ok)
	_, ok = memoryDirectorDNSCacheCandidate(adapter.MemoryCacheStats{Available: true, UsedBytes: -1}, 46*1024*1024, 40*1024*1024, 1)
	require.False(t, ok)
}

// TestMemoryDirectorWiringDNSReceiptMapping checks the pure owner-receipt mapping: executed
// zero release is not credited, EvictedBytes is the only credited amount, page return stays
// unknown and is not claimed, and a different DNS generation makes the receipt unmatchable
// (so the planner ignores old-generation late evidence).
func TestMemoryDirectorWiringDNSReceiptMapping(t *testing.T) {
	action := MemoryDirectorAction{
		ActionID:      "memory-director-000001",
		Kind:          MemoryDirectorKindDNSCacheTrim,
		CandidateID:   memoryDirectorDNSCandidateID,
		Owner:         memoryDirectorDNSOwner,
		Generation:    4,
		EstimateBytes: 6 * 1024 * 1024,
		TargetBytes:   2 * 1024 * 1024,
		BudgetVersion: resourceguard.BudgetVersion(3),
		LevelEpoch:    1,
	}
	for _, tc := range []struct {
		name        string
		trim        adapter.MemoryCacheTrimReceipt
		credited    uint64
		executed    bool
		expectFresh bool
	}{
		{name: "not executed", trim: adapter.MemoryCacheTrimReceipt{Executed: false, EvictedBytes: 5 * 1024 * 1024, PolicyGeneration: 10, NetworkGeneration: 20}, credited: 0, executed: false, expectFresh: true},
		{name: "executed zero", trim: adapter.MemoryCacheTrimReceipt{Executed: true, EvictedEntries: 0, EvictedBytes: 0, PolicyGeneration: 10, NetworkGeneration: 20}, credited: 0, executed: true, expectFresh: true},
		{name: "executed partial", trim: adapter.MemoryCacheTrimReceipt{Executed: true, EvictedEntries: 2, EvictedBytes: 3 * 1024 * 1024, AtTarget: false, PolicyGeneration: 10, NetworkGeneration: 20}, credited: 3 * 1024 * 1024, executed: true, expectFresh: true},
		{name: "frame generation changed", trim: adapter.MemoryCacheTrimReceipt{Executed: true, EvictedEntries: 2, EvictedBytes: 3 * 1024 * 1024, AtTarget: true, PolicyGeneration: 10, NetworkGeneration: 21}, credited: 3 * 1024 * 1024, executed: true, expectFresh: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			receipt, fresh := memoryDirectorDNSReceipt(action, 10, 20, tc.trim)
			require.Equal(t, tc.expectFresh, fresh)
			require.Equal(t, action.ActionID, receipt.ActionID)
			require.Equal(t, action.CandidateID, receipt.CandidateID)
			require.Equal(t, tc.executed, receipt.Executed)
			require.Equal(t, tc.credited, receipt.ActualReleasedBytes)
			require.False(t, receipt.ObjectRetired, "entry eviction does not retire one object/flow")
			require.False(t, receipt.PagesReturnedKnown, "DNS owner cannot observe page return")
			require.Zero(t, receipt.PagesReturnedBytes)
			require.Equal(t, MemoryDirectorWaitNone, receipt.WaitKind)
			require.False(t, receipt.Replicate)
			if tc.expectFresh {
				require.Equal(t, action.Generation, receipt.Generation)
			} else {
				require.NotEqual(t, action.Generation, receipt.Generation)
			}
		})
	}

	// A generation-mismatched receipt must be ignored by the real planner: apply it to a
	// pending action and check no credit/outcome is produced and the pending action survives.
	planner := MemoryDirectorPlanner{}
	obs := MemoryDirectorObs{
		At:             time.Unix(1800000000, 0).UTC(),
		FootprintBytes: 46 * 1024 * 1024,
		Known:          true,
		Level:          resourceguard.LevelCritical,
		Connections:    5,
		Generation:     4,
		PolicyVersion:  1,
		BudgetEpoch:    1,
		Source:         MemoryDirectorSourceOrdinary,
	}
	candidate := MemoryDirectorCandidate{
		ID:            memoryDirectorDNSCandidateID,
		Kind:          MemoryDirectorKindDNSCacheTrim,
		Owner:         memoryDirectorDNSOwner,
		Generation:    4,
		EstimateBytes: 6 * 1024 * 1024,
		TargetBytes:   2 * 1024 * 1024,
		Confidence:    memoryDirectorDNSCandidateConfidence,
		CostRank:      memoryDirectorDNSCandidateCostRank,
		SharedGroup:   memoryDirectorDNSCandidateID,
		Available:     true,
	}
	first := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, first.ActionID, first.Action.ActionID)

	staleTrim := adapter.MemoryCacheTrimReceipt{Executed: true, EvictedEntries: 3, EvictedBytes: 4 * 1024 * 1024, AtTarget: true, PolicyGeneration: 10, NetworkGeneration: 21}
	staleReceipt, fresh := memoryDirectorDNSReceipt(first.Action, 10, 20, staleTrim)
	require.False(t, fresh)
	afterStale := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{candidate}, []MemoryDirectorReceipt{staleReceipt})
	require.False(t, afterStale.ReceiptApplied)
	require.Zero(t, afterStale.CreditedBytes)
	require.Equal(t, first.ActionID, afterStale.PendingActionID, "stale receipt must not close the pending action")

	freshTrim := adapter.MemoryCacheTrimReceipt{Executed: true, EvictedEntries: 3, EvictedBytes: 4 * 1024 * 1024, AtTarget: true, PolicyGeneration: 10, NetworkGeneration: 20}
	freshReceipt, fresh := memoryDirectorDNSReceipt(first.Action, 10, 20, freshTrim)
	require.True(t, fresh)
	afterFresh := planner.Next(obs.Later(2*time.Second), []MemoryDirectorCandidate{candidate}, []MemoryDirectorReceipt{freshReceipt})
	require.True(t, afterFresh.ReceiptApplied)
	require.Equal(t, uint64(4*1024*1024), afterFresh.CreditedBytes)
}

// TestMemoryDirectorWiringSupersededAndClaimMissAreNotCredited checks the queue/claim
// outcomes that must never look like a release: an action superseded before execution and
// a claim-missed automatic pass both return Executed=false to the planner, which books a
// failure backoff and credits nothing. The original action stays uncredited and the next
// decision is a Wait.
func TestMemoryDirectorWiringSupersededAndClaimMissAreNotCredited(t *testing.T) {
	base := time.Unix(1800000000, 0).UTC()
	obs := MemoryDirectorObs{
		At:             base,
		FootprintBytes: 46 * 1024 * 1024,
		Known:          true,
		Level:          resourceguard.LevelCritical,
		Connections:    5,
		Generation:     1,
		PolicyVersion:  memoryDirectorWiringPolicyVersion,
		BudgetEpoch:    1,
		Source:         MemoryDirectorSourceOrdinary,
	}
	candidate, ok := memoryDirectorDNSCacheCandidate(adapter.MemoryCacheStats{Available: true, UsedBytes: 8 * 1024 * 1024}, 46*1024*1024, 40*1024*1024, 1)
	require.True(t, ok)

	// A queued director action superseded by crisis before it starts.
	first := &adaptiveTimer{timerConfig: timerConfig{policyMode: policyModeNetworkExtension}}
	decision := first.memoryDirector.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	request := &reclaimRequest{kind: reclaimDirector, directorAction: decision.Action}
	first.access.Lock()
	first.memoryDirectorSupersededLocked(request, reclaimCrisis)
	first.access.Unlock()
	require.Len(t, first.memoryDirectorReceipts, 1)
	require.False(t, first.memoryDirectorReceipts[0].Executed)
	after := first.memoryDirector.Next(obs.Later(time.Second), []MemoryDirectorCandidate{candidate}, first.memoryDirectorReceipts)
	require.True(t, after.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, after.Outcome)
	require.Zero(t, after.CreditedBytes)
	require.Equal(t, MemoryDirectorDecisionWait, after.Kind)
	require.Zero(t, first.memoryDirector.CreditedBytes())

	// The same non-executed state is booked when the shared claim was busy.
	second := &adaptiveTimer{timerConfig: timerConfig{policyMode: policyModeNetworkExtension}}
	decision = second.memoryDirector.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind)
	request = &reclaimRequest{kind: reclaimDirector, directorAction: decision.Action}
	second.memoryDirectorNotExecuted(request, "shared reclaim claim busy")
	require.Len(t, second.memoryDirectorReceipts, 1)
	require.False(t, second.memoryDirectorReceipts[0].Executed)
	after = second.memoryDirector.Next(obs.Later(time.Second), []MemoryDirectorCandidate{candidate}, second.memoryDirectorReceipts)
	require.True(t, after.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeNotExecuted, after.Outcome)
	require.Zero(t, after.CreditedBytes)
	require.Equal(t, MemoryDirectorDecisionWait, after.Kind)
	require.Zero(t, second.memoryDirector.CreditedBytes())
}

// Negative controls for the wiring host test (executable overlays live under
// A/memory-director/wiring/evidence/mutation):
//
//	(a) In runDirectorReclaim replace `trim := t.memoryDirectorDNSTrim(int64(action.TargetBytes))`
//	    with a fake "successful" trim receipt (or delete the call). The real DNS ledger never
//	    drops, so TestMemoryDirectorWiringHost45To41To46WithRealDNSCache fails at
//	    `require.Less(afterDNSTrim.UsedBytes, initial.UsedBytes)` / entries. Merely returning a
//	    receipt without the owner's real eviction must not be credited as a release.
//	(b) Replace memoryDirectorDNSReceipt's mapping with an Executed=false receipt (or zero the
//	    ActualReleasedBytes mapping). The host test's ReceiptApplied/Outcome/CreditedBytes
//	    assertions fail: the planner sees not-executed/low-yield instead of the real release.
//	(c) The legacy-idle/crisis cooldown separation is pinned separately by
//	    TestDirectorGateIgnoresLegacyIdleCooldownButKeepsCrisisCooldown and
//	    TestDirectorOffersDNSCandidateInsideLegacyIdleCooldownAfterCrisisCooldown. Restoring the
//	    old idleCooldownUntil comparison makes both fail (the legacy cooldown blocks the gate and
//	    the 2 s-after-idle offer disappears); the legacy idle ladder still honours its own
//	    cooldown through idleOpportunityLocked.
//	(d) Delete the planner-pending cleanup at the end of memoryDirectorStepLocked or delete
//	    the `receipt.Generation = ^action.Generation` stale mapping: either a cancelled queued
//	    action still executes or an old-generation receipt is applied to the new generation.
//
