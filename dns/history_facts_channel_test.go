package dns

// WP-DIAG-FACTS (L12) - channel 3 of 3: the DNS HISTORY.
//
// `dns/history_access.go` is the management entry a diagnostic consumer reaches: enable, read back,
// aggregate, clear. The row's question is whether reading a query back through that entry loses facts
// the exchange recorded - and whether the ONE field it does not carry is deliberate rather than a hole.
//
// What the test pins:
//
//	verbatim   every field the history retains is compared field by field with the emitted event
//	deliberate the answer list is absent, because the history subscribes without answers: the bus
//	           strips them for a subscriber that did not ask (dns/events.go emit), which is a budget
//	           decision, not a loss
//	control    a subscriber that DOES ask for answers receives them, so the absence above cannot be
//	           read as "the bus drops answers"

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTheDNSHistoryKeepsEveryQueryFactItRetains(t *testing.T) {
	router := newHistoryTestRouter(t)
	history := router.EnableHistory(HistoryOptions{MaxEntries: 8})
	require.NotNil(t, history)

	emitted := QueryEvent{
		Time:         time.Now().Truncate(time.Millisecond),
		TransportTag: "remote-a",
		Name:         "candidate.example",
		QType:        1,
		Source:       QuerySourceCache,
		RCode:        0,
		Shared:       true,
		DurationMs:   7,
		Answers:      []string{"203.0.113.9", "203.0.113.10"},
		Final:        false,
		Rule:         "route(domain=[\"candidate.example\"],outbound=proxy)",
		DialPath: &DialPathView{
			Steps:           []string{"proxy", "proxy/member-2"},
			Leaf:            "proxy/member-2",
			Revision:        42,
			RevisionKnown:   true,
			TransportMember: "remote-a",
		},
	}
	router.events.emit(emitted)

	var record HistoryRecord
	require.Eventually(t, func() bool {
		records, err := router.QueryHistory(HistoryQuery{Limit: 8})
		if err != nil || len(records) != 1 {
			return false
		}
		record = records[0]
		return true
	}, time.Second, time.Millisecond, "the enabled history must receive the emitted query")

	got := record.Event
	require.Equal(t, emitted.Time, got.Time)
	require.Equal(t, emitted.TransportTag, got.TransportTag)
	require.Equal(t, emitted.Name, got.Name)
	require.Equal(t, emitted.QType, got.QType)
	require.Equal(t, emitted.Source, got.Source)
	require.Equal(t, emitted.RCode, got.RCode)
	require.Equal(t, emitted.Shared, got.Shared)
	require.Equal(t, emitted.DurationMs, got.DurationMs)
	require.Equal(t, emitted.Final, got.Final)
	require.Equal(t, emitted.Rule, got.Rule, "the rule that decided the query must be readable from the history")
	require.NotNil(t, got.DialPath, "the dial-path projection is part of the record")
	require.Equal(t, emitted.DialPath.Steps, got.DialPath.Steps)
	require.Equal(t, emitted.DialPath.Leaf, got.DialPath.Leaf)
	require.Equal(t, emitted.DialPath.Revision, got.DialPath.Revision)
	require.Equal(t, emitted.DialPath.RevisionKnown, got.DialPath.RevisionKnown)
	require.Equal(t, emitted.DialPath.TransportMember, got.DialPath.TransportMember)
	require.Equal(t, emitted.DialPath.Reason, got.DialPath.Reason)

	// The one deliberate omission, named rather than silently tolerated.
	require.Nil(t, got.Answers,
		"the history subscribes without answers; if this ever becomes non-nil, the budget contract changed")
}

func TestADiagnosticSubscriberThatAsksForAnswersReceivesThem(t *testing.T) {
	router := newHistoryTestRouter(t)
	require.NotNil(t, router.EnableHistory(HistoryOptions{MaxEntries: 8}))

	answers, unsubscribe := router.events.Subscribe(true, 4)
	defer unsubscribe()

	emitted := QueryEvent{
		Time:         time.Now(),
		TransportTag: "remote-a",
		Name:         "candidate.example",
		QType:        1,
		Source:       QuerySourceUpstream,
		Answers:      []string{"203.0.113.9"},
	}
	router.events.emit(emitted)

	select {
	case received := <-answers:
		require.Equal(t, emitted.Answers, received.Answers,
			"a subscriber that asked for answers must get them: the history's nil Answers is a choice, not a loss")
	case <-time.After(time.Second):
		t.Fatal("the subscriber asked for answers and received nothing")
	}
}

// TestTheHistoryPaginatesWithoutLosingTheWindowBoundary pins the second half of "readable": the
// management entry reports "more records exist" separately from "the limit was hit", so a consumer
// cannot mistake a bounded page for the end of the window.
func TestTheHistoryPaginatesWithoutLosingTheWindowBoundary(t *testing.T) {
	router := newHistoryTestRouter(t)
	require.NotNil(t, router.EnableHistory(HistoryOptions{MaxEntries: 8}))

	for index := 0; index < 3; index++ {
		emitTestQuery(router, "remote-a", QuerySourceUpstream)
	}
	require.Eventually(t, func() bool {
		stats, _, err := router.HistoryStats()
		return err == nil && stats.Entries == 3
	}, time.Second, time.Millisecond, "all three queries must be recorded")

	first, err := router.QueryHistoryPage(HistoryQuery{Limit: 2})
	require.NoError(t, err)
	require.Len(t, first.Records, 2)
	require.True(t, first.HasMore, "a page that stopped at the limit must say so")

	second, err := router.QueryHistoryPage(HistoryQuery{Since: first.Records[len(first.Records)-1].Sequence, Limit: 2})
	require.NoError(t, err)
	require.Len(t, second.Records, 1)
	require.False(t, second.HasMore, "the second page reached the end of the window")
}
