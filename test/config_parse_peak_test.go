package main

// RS07 - the configuration-processing heap peak, measured with the collector OFF.
//
// # Why this exists
//
// HAKO_SCALE_ARCHITECTURE_AUDIT_2026-10-17 item 6 (streaming top-level config decode) was left
// open because "no measurement in this round showed the config parse path to be a problem". The
// existing benchmarks report bytes and allocations PER OPERATION (BenchmarkAnalyzeConfig /
// BenchmarkCheckConfig in experimental/libbox), which is a rate, not the transient a start has to
// survive: the document and the option tree are alive at the same time, and the default collector
// may reclaim the transient before a sampler ever sees it.
//
// This test measures both static entries the way route/rule's rule-set census measures a load -
// with GC disabled for the measured window, so nothing the operation allocates can be reclaimed
// and the heap delta across the call IS the total allocation, i.e. the exact peak. It deliberately
// builds no Box for the parse half and closes the throwaway Box for the check half: that is the
// definition of the two entries, not a shortcut.
//
// The assertion is relational rather than a byte budget: a budget needs a reviewed baseline, and a
// number invented here would be asserted against itself. What the test DOES prove is that the
// measurement responds to the input (a 10x larger rule set costs more) and that CheckConfig - which
// also builds and closes a Box - costs more than the parse alone. Those two relations are what make
// the logged numbers evidence instead of a plausible-looking constant.

import (
	"context"
	"fmt"
	"runtime"
	"runtime/debug"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// configPeakRules is the K axis: rule count, with a unique domain per rule so the compiler builds
// a full domain matcher rather than deduplicating identical rules away.
const (
	configPeakSmallRules = 200
	configPeakLargeRules = 2000
)

// buildConfigPeakDocument renders a valid configuration document of the requested rule count.
//
// It is built as JSON rather than as option structs on purpose: the entry under test is the
// DECODE of a document, and handing it a pre-built option tree would skip the half being measured.
func buildConfigPeakDocument(rules int) []byte {
	document := `{"log":{"level":"warning"},"inbounds":[{"type":"socks","tag":"in","listen":"127.0.0.1","listen_port":10080}],"outbounds":[`
	const outboundCount = 16
	for index := range outboundCount {
		if index > 0 {
			document += ","
		}
		document += fmt.Sprintf(`{"type":"direct","tag":"out-%d"}`, index)
	}
	document += `],"route":{"rules":[`
	for index := range rules {
		if index > 0 {
			document += ","
		}
		document += fmt.Sprintf(`{"domain":["d%d.example"],"action":"route","outbound":"out-%d"}`,
			index, index%outboundCount)
	}
	document += `]}}`
	return []byte(document)
}

// measureConfigPeak returns the heap the operation allocated while the collector was disabled.
//
// # Why the collector is disabled
//
// The peak this test exists for is a transient: for CheckConfig the document, the option tree, the
// compiled router and the runtime are alive at different moments inside one call, and the default
// collector is free to reclaim the early ones before the call returns. A sampler reading live heap
// would then report what SURVIVED, which is the steady state, not the peak. With GC off nothing can
// be reclaimed, so the HeapAlloc delta across the call is every byte the operation allocated.
//
// The flag is process-global, so it is restored by a defer and the measured window is one call.
func measureConfigPeak(t *testing.T, work func()) uint64 {
	t.Helper()
	// Two collections before the baseline: the first promotes what is reachable and runs
	// finalisers, the second reclaims what the first made unreachable. That is the same
	// convention route/rule's collect uses, and it keeps the baseline comparable.
	runtime.GC()
	runtime.GC()
	previous := debug.SetGCPercent(-1)
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	defer debug.SetGCPercent(previous)
	work()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	require.GreaterOrEqual(t, after.HeapAlloc, before.HeapAlloc,
		"HeapAlloc cannot fall while the collector is disabled; a decrease means another "+
			"goroutine forced a collection and the measurement is not a peak")
	return after.HeapAlloc - before.HeapAlloc
}

// parseConfigOnly is the ParseConfig half: decode the document into the option tree and nothing
// else. The tree and the measured peak are returned so the compiler cannot prove the result dead
// and elide the allocation.
func parseConfigOnly(t *testing.T, ctx context.Context, document []byte) (option.Options, uint64) {
	t.Helper()
	var options option.Options
	var parseErr error
	peak := measureConfigPeak(t, func() {
		options, parseErr = singjson.UnmarshalExtendedContext[option.Options](ctx, document)
	})
	require.NoError(t, parseErr)
	return options, peak
}

// checkConfigPeak is the CheckConfig half: parse, build a throwaway Box, close it. It mirrors the
// public entry's body (experimental/libbox.CheckConfig and daemon.StartedService.CheckConfig both
// parse and then box.New/Close), without the platform stub neither of those needs here.
func checkConfigPeak(t *testing.T, ctx context.Context, document []byte) uint64 {
	t.Helper()
	var checkErr error
	peak := measureConfigPeak(t, func() {
		options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, document)
		if err != nil {
			checkErr = err
			return
		}
		instance, err := box.New(box.Options{Context: ctx, Options: options})
		if err != nil {
			checkErr = err
			return
		}
		checkErr = instance.Close()
	})
	require.NoError(t, checkErr)
	return peak
}

// TestConfigProcessingHeapPeak is the RS07 controlled case.
func TestConfigProcessingHeapPeak(t *testing.T) {
	// The test package's init already built the service registry context that a product start
	// uses; the same context is what the entries are measured against.
	ctx := globalCtx

	smallDocument := buildConfigPeakDocument(configPeakSmallRules)
	largeDocument := buildConfigPeakDocument(configPeakLargeRules)
	require.Greater(t, len(largeDocument), len(smallDocument))

	smallOptions, smallParsePeak := parseConfigOnly(t, ctx, smallDocument)
	largeOptions, largeParsePeak := parseConfigOnly(t, ctx, largeDocument)
	smallCheckPeak := checkConfigPeak(t, ctx, smallDocument)
	largeCheckPeak := checkConfigPeak(t, ctx, largeDocument)

	// Keep the trees reachable until after the peaks are taken: a tree the compiler can prove
	// dead before the final measurement would make the parse half look free.
	require.Len(t, smallOptions.Route.Rules, configPeakSmallRules)
	require.Len(t, largeOptions.Route.Rules, configPeakLargeRules)

	t.Logf("config_peak rules=%d document_bytes=%d parse_peak_bytes=%d check_peak_bytes=%d",
		configPeakSmallRules, len(smallDocument), smallParsePeak, smallCheckPeak)
	t.Logf("config_peak rules=%d document_bytes=%d parse_peak_bytes=%d check_peak_bytes=%d",
		configPeakLargeRules, len(largeDocument), largeParsePeak, largeCheckPeak)

	require.Positive(t, smallParsePeak, "the parse of a non-empty document must allocate")
	require.Positive(t, smallCheckPeak,
		"CheckConfig must allocate; a zero here means the window was not measured")
	require.Greater(t, largeParsePeak, smallParsePeak,
		"a 10x larger rule set must cost more to decode; if it does not, the measurement is "+
			"reading a constant rather than the operation")
	require.Greater(t, largeCheckPeak, smallCheckPeak,
		"CheckConfig must also respond to the larger document")
	require.Greater(t, largeCheckPeak, largeParsePeak,
		"CheckConfig includes the parse AND a Box construction/close, so with the collector "+
			"disabled its allocation cannot be below the parse alone")
}
