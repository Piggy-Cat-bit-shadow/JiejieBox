package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/stretchr/testify/require"
)

// The daemon sink implements the observer's optional out-of-band loss interface and merges the
// report into the recorder's loss ledger. The report needs no diagnostic queue slot and is
// rendered into samplingStats.diagnosticLosses by Close with the source sequence/time/class span.
func TestOOMDiagnosticLossSinkWritesObserverLedgerIntoPowerReportArchive(t *testing.T) {
	basePath := t.TempDir()
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(powerreport.Options{
		BasePath: basePath, Logger: log.NewNOPFactory().Logger(),
		SampleInterval: time.Hour, FlushInterval: time.Hour,
	}))
	t.Cleanup(func() { _ = manager.Close() })
	sink := oomMemoryDiagnosticSink{manager: manager, generation: "box-loss-ledger"}
	var _ oomkiller.MemoryDiagnosticLossSink = sink

	first := time.Now().Add(-2 * time.Second)
	last := first.Add(time.Second)
	require.True(t, sink.RecordMemoryDiagnosticLoss(oomkiller.MemoryDiagnosticLossReport{
		Entry: oomkiller.MemoryDiagnosticLossPendingFull, Records: 1, Observations: 3,
		FirstAt: first, LastAt: last,
		FirstEventSequence: 129, LastEventSequence: 131,
		FirstObservationSequence: 500, LastObservationSequence: 502,
		Classes: map[string]uint64{"offer": 1},
	}))
	require.False(t, sink.RecordMemoryDiagnosticLoss(oomkiller.MemoryDiagnosticLossReport{
		Entry: "unknown-entry", Records: 1,
	}), "only the fixed observer entries are accepted")
	require.NoError(t, manager.Close())

	reportsRoot := filepath.Join(basePath, powerreport.ReportsDirectoryName)
	entries, err := os.ReadDir(reportsRoot)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	content, err := os.ReadFile(filepath.Join(reportsRoot, entries[0].Name(), "metadata.json"))
	require.NoError(t, err)
	var document struct {
		SamplingStats struct {
			DiagnosticLosses map[string]struct {
				Records             uint64            `json:"records"`
				Observations        uint64            `json:"observations"`
				ObservedAtMin       string            `json:"observedAtMin"`
				ObservedAtMax       string            `json:"observedAtMax"`
				ObservationSeqMin   uint64            `json:"observationSeqMin"`
				ObservationSeqMax   uint64            `json:"observationSeqMax"`
				ObservationSeqKnown uint64            `json:"observationSeqKnown"`
				EventSeqMin         uint64            `json:"eventSeqMin"`
				EventSeqMax         uint64            `json:"eventSeqMax"`
				EventSeqKnown       uint64            `json:"eventSeqKnown"`
				Classes             map[string]uint64 `json:"classes"`
			} `json:"diagnosticLosses"`
		} `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(content, &document))
	require.Contains(t, document.SamplingStats.DiagnosticLosses, "observerPendingFull")
	loss := document.SamplingStats.DiagnosticLosses["observerPendingFull"]
	require.EqualValues(t, 1, loss.Records)
	require.EqualValues(t, 3, loss.Observations)
	require.Equal(t, first.UTC().Format(time.RFC3339Nano), loss.ObservedAtMin)
	require.Equal(t, last.UTC().Format(time.RFC3339Nano), loss.ObservedAtMax)
	require.EqualValues(t, 500, loss.ObservationSeqMin)
	require.EqualValues(t, 502, loss.ObservationSeqMax)
	require.EqualValues(t, 1, loss.ObservationSeqKnown)
	require.EqualValues(t, 129, loss.EventSeqMin)
	require.EqualValues(t, 131, loss.EventSeqMax)
	require.EqualValues(t, 1, loss.EventSeqKnown)
	require.Equal(t, map[string]uint64{"offer": 1}, loss.Classes)
	_, exists := document.SamplingStats.DiagnosticLosses["queueFull"]
	require.False(t, exists, "no queue-full loss was reported in this fixture")
}

// The sink freezes the raw-observation span before the event enters the PowerReport queue: a
// sealed OOM aggregate stands for Count observations with first/last event sequence, time and
// observation sequence, and an offer without an envelope sequence still yields its payload
// observation sequence. This is what makes an aggregate tail rejected by the queue countable.
func TestOOMDiagnosticSinkFreezesSourceSpanForLossLedger(t *testing.T) {
	last := time.Now().Add(-time.Second)
	first := last.Add(-2 * time.Second)
	aggregate := oomkiller.MemoryDiagnosticEvent{
		Kind: oomkiller.MemoryDiagnosticEventOffer, EventSequence: 120, At: first,
		Aggregation: &oomkiller.MemoryDiagnosticAggregate{
			FirstEventSequence: 120, LastEventSequence: 125, FirstAt: first, LastAt: last, Count: 6,
			FirstObservationSequence: 800, LastObservationSequence: 805,
		},
		Offer: &oomkiller.MemoryDiagnosticOffer{ObservationSequence: 800},
	}
	span := oomMemoryDiagnosticSourceSpan(aggregate)
	require.NotNil(t, span)
	require.EqualValues(t, 6, span.Observations)
	require.Equal(t, first, span.FirstObservedAt)
	require.Equal(t, last, span.LastObservedAt)
	require.EqualValues(t, 120, span.FirstEventSequence)
	require.EqualValues(t, 125, span.LastEventSequence)
	require.EqualValues(t, 800, span.FirstObservationSeq)
	require.EqualValues(t, 805, span.LastObservationSeq)

	plain := oomMemoryDiagnosticSourceSpan(oomkiller.MemoryDiagnosticEvent{
		Kind: oomkiller.MemoryDiagnosticEventOffer, EventSequence: 44, At: last,
		Offer: &oomkiller.MemoryDiagnosticOffer{ObservationSequence: 77},
	})
	require.EqualValues(t, 1, plain.Observations)
	require.EqualValues(t, 44, plain.FirstEventSequence)
	require.EqualValues(t, 44, plain.LastEventSequence)
	require.EqualValues(t, 77, plain.FirstObservationSeq)
	require.EqualValues(t, 77, plain.LastObservationSeq)
	require.Equal(t, last, plain.FirstObservedAt)
	require.Equal(t, last, plain.LastObservedAt)
	require.EqualValues(t, 77, oomMemoryDiagnosticObservationSeq(oomkiller.MemoryDiagnosticEvent{
		Kind:  oomkiller.MemoryDiagnosticEventOffer,
		Offer: &oomkiller.MemoryDiagnosticOffer{ObservationSequence: 77},
	}))
}
