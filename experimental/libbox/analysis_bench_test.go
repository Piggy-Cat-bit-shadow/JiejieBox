package libbox

// CT08 / NEW-OB-01 - the configuration-preview entries, measured rather than remembered.
//
// # Why this file exists
//
// The record for CT08 was a one-off measurement (`ct08_measure.go`, 2026-12-04): 36 KB and 1.08 MB
// documents, four entry points, five samples each. It proved the shapes were measurable, but the
// numbers lived in a log and could not be compared with anything the repository ran afterwards.
// NEW-OB-01 is the surprise inside that record: `AnalyzeConfig`, documented as the parse-only,
// no-Box preview, was about 1.9x SLOWER than `CheckConfig`, which parses the same document AND
// builds a throwaway Box. The reverse-order control (`ct08_measure_order.go`, M fixture) reproduced
// it: Check 316 ms, Analyze 588 ms, so it was not an ordering or warm-cache artefact.
//
// This file turns both into benchmarks that run in CI. It adds no production code and changes no
// semantics; the corpus builder is the same one the one-off used, copied so the two measurements
// stay directly comparable.
//
// # The corpus
//
// Two tiers, byte-for-byte the documents `ct08_measure.go` built:
//
//	36 KB    100 outbounds /   500 route rules / 20 DNS servers
//	1.08 MB  800 outbounds / 16000 route rules / 160 DNS servers
//
// The documents are generated in the test from counts, not committed: a 1 MB JSON file in the tree
// would be reviewed by nobody and would drift from the builder silently. `TestAnalysisBenchmarkCorpus`
// pins the sizes so a change in the builder cannot quietly change what the budget measures.
//
// # The entries
//
//	BenchmarkAnalyzeConfig        libbox.AnalyzeConfig (parse + declaration/object/effective analysis)
//	BenchmarkCheckConfig          libbox.CheckConfig (parse + build and immediately close a Box)
//	BenchmarkInstantiateConfig    no such entry exists at this baseline; documented in the skip
//	BenchmarkServiceChangePreview daemon.StartedService.PlanServiceChange (the ServiceChange preview)
//	BenchmarkCheckAgainstAnalyze  NEW-OB-01's control: the Check/Analyze ratio, asserted
//
// `InstantiateConfig` is in the dispatch, not in the source. There is no symbol by that name
// (`git grep InstantiateConfig` = 0 hits at e61e7dd26); the closest built entry is
// `CheckConfig`, which is already measured above. The benchmark skips instead of silently measuring
// a different function, so a future entry with that name cannot be mistaken for this one.
//
// `ServiceChange` preview is benchmarked through `daemon.PlanServiceChange` with a StartedService that
// was never started, exactly as `ct08_measure.go` did: the preview parses the candidate and compares
// it with the (absent) running document, which is the pure preview cost. Constructing and starting a
// Box first would measure the Box, not the preview.
//
// # Running it
//
//	go test -mod=readonly -tags "$(cat release/DEFAULT_BUILD_TAGS_WINDOWS)" \
//	    -bench . -benchtime 3x -run '^$' ./experimental/libbox
//
// On Linux CI the tag profile is release/DEFAULT_BUILD_TAGS_OTHERS. `-benchtime 3x` keeps the step
// wall-clock bounded; one iteration is enough to produce the number, three give the budget script a
// reading that is not a single cold-start sample.
//
// scripts/ci/check-analysis-budget.py consumes the output of that command and fails when any
// measured entry exceeds its recorded budget. The budgets and their provenance are in the script's
// docstring, next to the numbers, so a threshold cannot be changed without the record moving.

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
)

// analysisBenchCorpus is one fixture size. The counts are the ones ct08_measure.go used.
type analysisBenchCorpus struct {
	name   string
	nOut   int
	nRules int
	nDNS   int
	// wantBytes is the exact document size the one-off measured (ct08_measure.log: "document
	// 36486 bytes" and "document 1084282 bytes"). It is asserted by
	// TestAnalysisBenchmarkCorpus so a builder edit cannot silently move the budget's input.
	wantBytes int
}

var analysisBenchCorpora = []analysisBenchCorpus{
	{"36KB", 100, 500, 20, 36486},
	{"1.08MB", 800, 16000, 160, 1084282},
}

// analysisBenchRatioCorpus is the M fixture from the reverse-order control. It is not one of the two
// budget tiers: it is the exact document the 316 ms vs 588 ms comparison was taken on, kept only for
// NEW-OB-01's ratio control.
var analysisBenchRatioCorpus = analysisBenchCorpus{"278KB", 400, 4000, 80, 278330}

// buildAnalysisBenchConfig is ct08_measure.go's builder, unchanged. Keeping the string spelling
// identical is what keeps the document sizes (and therefore the comparability with the one-off)
// intact.
func buildAnalysisBenchConfig(corpus analysisBenchCorpus) string {
	var b strings.Builder
	b.WriteString(`{"log":{"level":"warn"},"dns":{"servers":[`)
	for i := 0; i < corpus.nDNS; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"type":"local","tag":"dns-%d"}`, i)
	}
	b.WriteString(`],"rules":[`)
	for i := 0; i < corpus.nDNS; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"domain_suffix":["d%d.example"],"server":"dns-%d"}`, i, i)
	}
	b.WriteString(`]},"inbounds":[{"type":"mixed","tag":"mixed-in","listen":"127.0.0.1","listen_port":18080}],"outbounds":[`)
	for i := 0; i < corpus.nOut; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"type":"direct","tag":"out-%d"}`, i)
	}
	b.WriteString(`],"route":{"rules":[`)
	for i := 0; i < corpus.nRules; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		switch i % 3 {
		case 0:
			fmt.Fprintf(&b, `{"domain_suffix":["s%d.example","alt%d.example"],"outbound":"out-%d"}`, i, i, i%corpus.nOut)
		case 1:
			fmt.Fprintf(&b, `{"ip_cidr":["10.%d.%d.0/24"],"outbound":"out-%d"}`, i%256, i%256, i%corpus.nOut)
		default:
			fmt.Fprintf(&b, `{"protocol":"tls","domain_keyword":["kw%d"],"outbound":"out-%d"}`, i, i%corpus.nOut)
		}
	}
	fmt.Fprintf(&b, `],"final":"out-0"}}`)
	return b.String()
}

// TestAnalysisBenchmarkCorpus pins the fixtures. A benchmark whose input silently changed size is a
// budget pointed at a different workload; this test is the tripwire for that.
func TestAnalysisBenchmarkCorpus(t *testing.T) {
	for _, corpus := range append(append([]analysisBenchCorpus{}, analysisBenchCorpora...), analysisBenchRatioCorpus) {
		config := buildAnalysisBenchConfig(corpus)
		if len(config) != corpus.wantBytes {
			t.Fatalf("%s fixture is %d bytes, want %d (the size ct08_measure.go measured)", corpus.name, len(config), corpus.wantBytes)
		}
	}
}

// BenchmarkAnalyzeConfig measures the parse-only preview: parse, declarations, object graph,
// effective defaults. It builds no Box.
func BenchmarkAnalyzeConfig(b *testing.B) {
	for _, corpus := range analysisBenchCorpora {
		config := buildAnalysisBenchConfig(corpus)
		b.Run(corpus.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(config)))
			for i := 0; i < b.N; i++ {
				if _, err := AnalyzeConfig(config); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkCheckConfig measures the full static validation: parse, construct a throwaway Box, close
// it. It is the entry the "Check vs Analyze" ratio is taken against.
func BenchmarkCheckConfig(b *testing.B) {
	for _, corpus := range analysisBenchCorpora {
		config := buildAnalysisBenchConfig(corpus)
		b.Run(corpus.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(config)))
			for i := 0; i < b.N; i++ {
				if err := CheckConfig(config); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkInstantiateConfig is the dispatch's fourth entry, which does not exist at this baseline.
//
// It is deliberately a skip, not a renamed measurement of CheckConfig: a benchmark that quietly
// measures a different function is worse than a missing one, because its number looks like evidence.
// The skip text names the search that establishes the absence and the closest built entry.
func BenchmarkInstantiateConfig(b *testing.B) {
	b.Skip("no InstantiateConfig entry exists at e61e7dd26 " +
		"(`git grep 'func InstantiateConfig'` and `git grep InstantiateConfig` are both empty); " +
		"the closest built entry is CheckConfig, measured by BenchmarkCheckConfig")
}

// BenchmarkServiceChangePreview measures the ServiceChange preview: parse the candidate, compare it
// with the running document, and return the plan. The service is never started, so no Box is built
// and the measurement is the preview itself rather than a start.
func BenchmarkServiceChangePreview(b *testing.B) {
	service := daemon.NewStartedService(daemon.ServiceOptions{Context: baseContext(nil)})
	b.Cleanup(service.Close)
	for _, corpus := range analysisBenchCorpora {
		config := buildAnalysisBenchConfig(corpus)
		b.Run(corpus.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(config)))
			for i := 0; i < b.N; i++ {
				if _, err := service.PlanServiceChange(config, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// analysisBenchMaxAnalyzeOverCheck is NEW-OB-01's wide band: Analyze may cost up to 3x Check before
// this gate fails.
//
// It is wide on purpose and it does NOT claim convergence. The recorded control is 588/316 = 1.86x
// (reverse order) and the forward order in ct08_measure.log is 553/334 = 1.66x, so the measured band
// is 1.66-1.86x. A 3x ceiling catches a regression that makes the documented "parse-only" path
// dramatically worse than the path that also builds a Box, without failing on a loaded runner where
// the two allocations are collected at different points. Closing the gap itself (Analyze <= Check)
// needs a production change in analysis_objects.go / analysis_effective.go, which is outside this
// batch's write surface; that debt stays open and is named in the hand-off report.
const analysisBenchMaxAnalyzeOverCheck = 3.0

// BenchmarkCheckAgainstAnalyze is NEW-OB-01's reproducible control.
//
// It runs both entries on the M fixture, in the same process, one after the other, and reports the
// median Analyze/Check ratio. The per-iteration ratio (not one aggregate) is what makes a single GC
// pause or scheduler preemption unable to flip the verdict; the median over b.N iterations absorbs
// it. The assertion is the wide ceiling above, not a claim that the two are converged.
func BenchmarkCheckAgainstAnalyze(b *testing.B) {
	config := buildAnalysisBenchConfig(analysisBenchRatioCorpus)
	// Warm both paths and refuse a broken fixture before anything is timed.
	if _, err := AnalyzeConfig(config); err != nil {
		b.Fatal(err)
	}
	if err := CheckConfig(config); err != nil {
		b.Fatal(err)
	}
	ratios := make([]float64, 0, b.N)
	for i := 0; i < b.N; i++ {
		analyzeStart := time.Now()
		if _, err := AnalyzeConfig(config); err != nil {
			b.Fatal(err)
		}
		analyzeElapsed := time.Since(analyzeStart)
		checkStart := time.Now()
		if err := CheckConfig(config); err != nil {
			b.Fatal(err)
		}
		checkElapsed := time.Since(checkStart)
		ratios = append(ratios, float64(analyzeElapsed)/float64(checkElapsed))
	}
	sort.Float64s(ratios)
	median := ratios[len(ratios)/2]
	b.ReportMetric(median, "analyze/check")
	b.ReportMetric(1/median, "check/analyze")
	if median > analysisBenchMaxAnalyzeOverCheck {
		b.Fatalf("AnalyzeConfig is %.2fx CheckConfig on the %s fixture, above the %.2fx ceiling (NEW-OB-01)",
			median, analysisBenchRatioCorpus.name, analysisBenchMaxAnalyzeOverCheck)
	}
}
