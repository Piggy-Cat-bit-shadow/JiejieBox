//go:build with_naive_outbound

package naive

// MEM-01 against the REAL pinned engine: a mounted node holds no engine, the first real CONNECT
// starts exactly one, teardown is final, and the idle walk releases the engine and lets the next
// demand rebuild it.
//
// # Why the real engine matters here
//
// The unit tests in engine_lifecycle_test.go pin the decisions; only the pinned native artifact can
// show that those decisions correspond to a real Chromium network-stack lifetime. A "lazy" start
// that still called Engine().Version() or allocated an engine at construction would pass a fake and
// fail the product. These tests run against the production inbound on loopback (its own TLS and
// HTTP/2 server), so every assertion about "the first dial worked" is a real CONNECT through the
// real engine.
//
// The archive is loaded from PATH or the executable directory (cronet-go's purego loader). A host
// without it skips with the stated reason, and the skip is not a pass - see the evidence columns.

import (
	"context"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// newLazyNaiveOutbound builds one production outbound against the loopback inbound, without any
// engine: Start no longer starts one, and the fixture deliberately stops at the same stage the box
// does.
func newLazyNaiveOutbound(t *testing.T, port uint16, certificate string, configure func(*option.NaiveOutboundOptions)) (*Outbound, *adapter.Scope) {
	t.Helper()
	ctx := service.ContextWithDefaultRegistry(context.Background())
	ctx = service.ContextWith[adapter.DNSRouter](ctx, &carrierDNSRouter{})
	options := option.NaiveOutboundOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Username:      naiveCarrierUser,
		Password:      naiveCarrierPassword,
		OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
			TLS: &option.OutboundTLSOptions{
				Enabled:     true,
				ServerName:  "localhost",
				Certificate: []string{certificate},
			},
		},
	}
	if configure != nil {
		configure(&options)
	}
	created, err := NewOutbound(ctx, nil, log.NewNOPFactory().NewLogger("lazy-engine"), "lazy-engine", options)
	if isMissingNativeLibrary(err) {
		t.Skipf("the native Cronet archive is not installed on this host (%v); "+
			"the lazy engine lifecycle cannot be exercised here", err)
	}
	require.NoError(t, err)
	outbound, isOutbound := created.(*Outbound)
	require.True(t, isOutbound)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().NewLogger("lazy-engine-scope"))
	require.NoError(t, outbound.Start(adapter.StartStateStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return outbound, scope
}

// TestAMountedNaiveNodeHoldsNoEngineUntilTheFirstRealDial is the MEM-01a headline.
//
// # The measured shape
//
//   - N nodes are constructed and started through the same stage the box runs: 0 engines, 0 starts,
//     and no growth in the process's goroutine count per node (a warm node is the baseline, so the
//     assertion is about the marginal cost of mounting one more node).
//   - The contract answers honestly for a cold node: not resident, no version, 0 generations.
//   - The first real CONNECT through the production inbound starts exactly one engine, and the
//     contract then reports the loaded engine's own version.
//   - The sibling nodes stay cold: a node is not started because another node dialled.
//
// # The old behaviour it contrasts with
//
// Before this change Start called client.Start for every node, so the same fixture reported N
// resident engines and N network stacks before any traffic existed. That is the counterexample: run
// this test against the previous Start and the "cold" assertions fail at the first node.
func TestAMountedNaiveNodeHoldsNoEngineUntilTheFirstRealDial(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})

	// The first node is the warm-up for the baseline: its construction loads the pinned library,
	// which is a one-time process cost and not the per-node cost this test is about.
	first, _ := newLazyNaiveOutbound(t, port, certificate, nil)
	baselineGoroutines := runtime.NumGoroutine()
	warmThreads, haveThreadCensus := processThreadCount()

	const extraNodes = 15
	nodes := make([]*Outbound, 0, extraNodes+1)
	nodes = append(nodes, first)
	for index := 0; index < extraNodes; index++ {
		node, _ := newLazyNaiveOutbound(t, port, certificate, nil)
		nodes = append(nodes, node)
	}
	coldGoroutines := runtime.NumGoroutine()
	coldThreads, _ := processThreadCount()
	t.Logf("MEASURED mounted-but-cold nodes=%d goroutines %d -> %d threads %d -> %d (census=%v)",
		len(nodes), baselineGoroutines, coldGoroutines, warmThreads, coldThreads, haveThreadCensus)
	require.LessOrEqual(t, coldGoroutines, baselineGoroutines,
		"%d mounted-but-never-dialled Naive nodes added goroutines: a cold node must be a "+
			"description, not a running network stack", extraNodes)
	if haveThreadCensus {
		require.LessOrEqual(t, coldThreads, warmThreads+4,
			"mounting %d more cold nodes added %d OS threads (native engine threads)",
			extraNodes, coldThreads-warmThreads)
	}

	for index, node := range nodes {
		require.Nil(t, node.Client(), "node %d started an engine at mount", index)
		startCounters := node.primary.stats()
		require.Zero(t, startCounters.starts, "node %d attempted an engine start at mount", index)
		contract := node.NativeContract()
		require.False(t, contract.EngineResident, "node %d reports a resident engine", index)
		require.Empty(t, contract.EngineVersion, "node %d reports an engine version it does not have", index)
		require.Zero(t, contract.EngineGenerations)
	}

	conn := naiveRoundTrip(t, nodes[0], "first-real-dial")
	require.NoError(t, conn.Close())
	dialedThreads, _ := processThreadCount()
	t.Logf("MEASURED threads after the first real CONNECT: %d -> %d (census=%v)",
		coldThreads, dialedThreads, haveThreadCensus)
	// The thread count is deliberately NOT asserted here as "the dial started native threads", and
	// the two measured facts behind that are why (2026-12-01, windows/amd64):
	//
	//   - the FIRST engine start in a process creates Cronet's process-wide network pool and adds
	//     ~9 threads (11 -> 20); every later generation adds 2 (41 -> 43) and gives 2 back on
	//     release (43 -> 41). So the same event is +9 or +2 depending on process history, and an
	//     assertion tuned to +9 fails 19/20 times under -count=N;
	//   - the pinned Cronet keeps that pool after Engine.Destroy (outbound.go's CloseIdleConnections
	//     comment records the same measurement), so "threads went up" is neither necessary nor
	//     sufficient for "this dial started an engine".
	//
	// What IS an oracle for that, and is asserted below, is the contract read from the loaded
	// library (resident, exactly one generation, a non-empty version) plus the CONNECT above, which
	// carried bytes through the production inbound. The invariant a thread count CAN answer - "a
	// new generation adds no PERSISTENT thread" - is asserted where it is observable, across two
	// completed release cycles, in TestIdleReleaseReturnsTheRealEngineToZeroAndTheNextDialRebuildsIt.

	contract := nodes[0].NativeContract()
	require.True(t, contract.EngineResident, "the first real CONNECT did not leave an engine running")
	require.EqualValues(t, 1, contract.EngineGenerations, "the first real CONNECT started more than one engine")
	require.NotEmpty(t, contract.EngineVersion, "the started engine did not report its own version")
	require.NotNil(t, nodes[0].Client())
	require.EqualValues(t, 1, nodes[0].primary.stats().starts)

	for index := 1; index < len(nodes); index++ {
		require.Nil(t, nodes[index].Client(), "node %d started because another node dialled", index)
		require.Zero(t, nodes[index].primary.stats().starts)
	}
}

// TestConcurrentFirstRealDialsStartTheEngineExactlyOnce: 16 simultaneous CONNECTs on a cold node.
// Exactly one engine start, every flow carries bytes. The failure this rules out is the
// one-engine-per-first-dial storm a naive lazy implementation has.
func TestConcurrentFirstRealDialsStartTheEngineExactlyOnce(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, nil)

	const dialers = 16
	start := make(chan struct{})
	type dialResult struct {
		conn net.Conn
		err  error
	}
	results := make(chan dialResult, dialers)
	for index := 0; index < dialers; index++ {
		go func() {
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), naiveCarrierSettle)
			defer cancel()
			conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
			results <- dialResult{conn: conn, err: err}
		}()
	}
	close(start)
	for index := 0; index < dialers; index++ {
		result := <-results
		require.NoError(t, result.err, "a concurrent first dial failed")
		require.NotNil(t, result.conn)
		_ = result.conn.Close()
	}
	require.EqualValues(t, 1, outbound.primary.stats().starts,
		"concurrent first dials attempted more than one engine start")
	require.EqualValues(t, 1, outbound.NativeContract().EngineGenerations,
		"concurrent first dials published more than one engine")
}

// TestIdleReleaseReturnsTheRealEngineToZeroAndTheNextDialRebuildsIt is the MEM-01b headline.
//
// After the only flow closes, the idle walk must release the engine; the contract must say the
// engine is gone (not stale); and the next real CONNECT must build a new generation and carry bytes.
// The release is only meaningful if the second dial actually works - a release that left the
// outbound unusable would pass a "Close was called" assertion and fail the product.
func TestIdleReleaseReturnsTheRealEngineToZeroAndTheNextDialRebuildsIt(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, nil)

	conn := naiveRoundTrip(t, outbound, "before-the-idle-walk")
	require.NoError(t, conn.Close())
	require.True(t, outbound.NativeContract().EngineResident)
	firstVersion := outbound.NativeContract().EngineVersion
	require.NotEmpty(t, firstVersion)

	threadsBeforeRelease, haveThreadCensus := processThreadCount()
	releaseStarted := time.Now()
	outbound.CloseIdleConnections()
	releaseElapsed := time.Since(releaseStarted)
	threadsAfterRelease, _ := processThreadCount()
	t.Logf("MEASURED idle engine release: %d us; threads %d -> %d (census=%v)",
		releaseElapsed.Microseconds(), threadsBeforeRelease, threadsAfterRelease, haveThreadCensus)
	if haveThreadCensus {
		// Measured boundary, not an assertion: the engine OBJECT is gone at this point (Client()
		// is nil and the contract says not resident), but the pinned Cronet keeps its process-wide
		// network thread pool after Engine.Destroy. Only a few threads are returned; the pool itself
		// is not. A never-dialled profile never creates it, which is where the startup saving is.
		// The accumulation question - whether REPEATED generations lift that baseline - is a
		// separate measurement with its own test: TestRepeatedEngineGenerationsDoNotAccumulateThreads.
		time.Sleep(100 * time.Millisecond)
		threadsSettled, _ := processThreadCount()
		t.Logf("MEASURED threads 100ms after release: %d (was %d before release)",
			threadsSettled, threadsBeforeRelease)
	}

	require.Nil(t, outbound.Client(), "the idle walk left the engine resident")
	require.False(t, outbound.NativeContract().EngineResident)
	require.Empty(t, outbound.NativeContract().EngineVersion,
		"a released engine must not keep reporting a version")
	require.EqualValues(t, 1, outbound.NativeContract().EngineGenerations,
		"the generation history must survive the release")
	require.EqualValues(t, 1, outbound.primary.stats().releases)

	// A repeated walk on the empty slot does nothing.
	outbound.CloseIdleConnections()
	require.EqualValues(t, 1, outbound.primary.stats().releases)
	require.Zero(t, outbound.primary.stats().starts-uint64(1))

	conn = naiveRoundTrip(t, outbound, "after-the-idle-walk")
	require.NoError(t, conn.Close())
	contract := outbound.NativeContract()
	require.True(t, contract.EngineResident)
	require.EqualValues(t, 2, contract.EngineGenerations, "the next demand did not rebuild the engine")
	require.Equal(t, firstVersion, contract.EngineVersion,
		"the rebuilt engine must be the same pinned artifact")
	require.EqualValues(t, 2, outbound.primary.stats().starts)

	outbound.CloseIdleConnections()
	require.EqualValues(t, 2, outbound.primary.stats().releases)
}

// TestRepeatedEngineGenerationsDoNotAccumulateThreads is the thread-leak oracle for the lazy
// lifecycle. Its shape is a SPAN OVER MANY GENERATIONS, not an equality over two, and this comment
// is the judgement that shape encodes.
//
// # Resident vs leak
//
//	RESIDENT - a thread the engine's process-wide pool owns after the last Engine.Destroy. It is
//	           created once per process by the FIRST engine start and is not returned by later
//	           ones; a profile that never dials never creates it. It does not grow with
//	           generations, so its presence says nothing about leaks.
//	LEAK     - threads that survive a completed release and ACCUMULATE: every generation adds its
//	           own survivors, so the settled count after generation N is N times the per-generation
//	           footprint above where it started.
//
// # Why not "one more generation must not raise the count"
//
// Because the probe is the PROCESS's thread count and therefore includes the Go runtime's. A
// goroutine entering a blocking syscall takes a new M and that thread stays for the process's
// lifetime, so the count moves in steps that have nothing to do with the engine. Measured on
// windows/amd64 (20 consecutive invocations of this fixture): 19 of 20 consecutive-settled pairs
// were exactly equal, 1 differed by 1, and occasionally a +2 step appears and persists through the
// following releases. Those steps are bounded - they do not repeat with generations - while a leak
// repeats exactly once per generation.
//
// # Why these numbers, and what this oracle cannot see
//
// The engine's measured per-generation footprint is 2 threads while resident (41 -> 43, and 43 -> 41
// back on release), so a leaking implementation lands at 2 x (generations in the span) above where it
// started. The first generation is a warm-up and not part of the span: the process-wide pool is still
// being completed during it.
//
// The drift budget used to be 4, and that was measured - not reasoned - to be too tight. Six fresh
// processes on windows/amd64 (2026-12-01) produced these settled series over generations 2..12:
//
//	[17 19 19 19 19 20 20 20 20 20 21]   span +4
//	[16 19 19 19 19 20 20 20 20 20 20]   span +4
//	[17 19 19 19 19 19 20 20 20 21 21]   span +4
//	[19 19 19 19 19 20 20 20 20 20 20]   span +1
//	[16 18 18 18 18 18 19 19 19 19 19]   span +3
//	[17 19 19 19 19 19 20 20 20 20 21]   span +4
//
// A nine-generation span in the previous configuration reached +5. The independent reviewer then ran
// this fixture in SIXTEEN fresh single-run processes and measured spans of
// +6 +2 +3 +2 +4 +2 +3 +2 +3 +3 +2 +2 +1 +4 +3 +4 - min +1, **max +6** - so the real non-engine
// drift is larger than these six runs suggested, and it is the reviewer's number that the budget has
// to clear. The budget is 8 for an 11-generation span, which leaves 2 threads of headroom above the
// worst measured non-leak span. The signal stays far above it: one surviving thread per generation
// measured +13 and two per generation +21 in the same fresh-process configuration.
//
// A SHAPE assertion was tried and rejected: "the tail must be level, because the runtime's steps
// settle and a leak never flattens". The measured series falsify it - the runtime steps as late as
// generation 12 - so a level tail is not a property of the healthy case either, and the reviewer
// confirmed that reverting the fix still shows +6, which a tail check would flag as a leak.
//
// What this oracle therefore cannot see: one thread surviving every SECOND generation measured +6 and
// passes, so a leak slower than about one thread per two generations is indistinguishable from the Go
// runtime's own M retention on this probe. It is a thread-count oracle, not a memory oracle; MEM-01's
// other half (the engine must be released and rebuilt) is asserted deterministically above, per
// generation, on every platform.
func TestRepeatedEngineGenerationsDoNotAccumulateThreads(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, nil)

	const (
		generations       = 12
		threadCensusDrift = 8
	)
	if _, haveThreadCensus := processThreadCount(); !haveThreadCensus {
		t.Log("MEASURED no process thread census on this platform: the thread span is NOT checked here")
	}

	settledSeries := make([]int, 0, generations)
	for generation := 1; generation <= generations; generation++ {
		conn := naiveRoundTrip(t, outbound, "generation")
		require.NoError(t, conn.Close())
		require.EqualValues(t, generation, outbound.NativeContract().EngineGenerations,
			"generation %d did not publish exactly one engine", generation)
		require.True(t, outbound.NativeContract().EngineResident,
			"generation %d did not leave an engine resident", generation)

		outbound.CloseIdleConnections()
		require.EqualValues(t, generation, outbound.primary.stats().releases,
			"generation %d was not released exactly once", generation)
		require.Nil(t, outbound.Client(), "generation %d left the engine resident after the idle walk", generation)

		settled, measured := settledThreadCount(t)
		if !measured {
			continue
		}
		t.Logf("MEASURED settled threads after generation %d: %d", generation, settled)
		settledSeries = append(settledSeries, settled)
	}

	if len(settledSeries) < 4 {
		// The census either does not exist on this platform or never settled. The per-generation
		// contract assertions above still ran; the thread half is not pretended - say so, because a
		// silent return here reads exactly like a checked span.
		t.Logf("MEASURED only %d settled thread samples: the thread half of MEM-01 is NOT checked here", len(settledSeries))
		return
	}
	// The first settled sample is the warm-up generation.
	settledSeries = settledSeries[1:]
	settledFirst := settledSeries[0]
	settledLast := settledSeries[len(settledSeries)-1]
	t.Logf("MEASURED thread series over generations 2..%d: %v (span %+d, budget %d)",
		generations, settledSeries, settledLast-settledFirst, threadCensusDrift)

	require.LessOrEqual(t, settledLast, settledFirst+threadCensusDrift,
		"engine generations 2..%d lifted the settled thread count from %d to %d, above the %d-thread "+
			"budget for non-engine drift: a per-generation leak would be 2 threads each",
		generations, settledFirst, settledLast, threadCensusDrift)
}

// settledThreadCount waits for the process's thread count to stop moving, then returns it.
//
// A Chromium Engine.Destroy returns before every thread that engine started has exited, so a single
// sample taken immediately after CloseIdleConnections measures the transient. Comparing two release
// cycles therefore needs two SETTLED samples: poll until the count has been unchanged for three
// consecutive 50 ms samples (bounded at 3 s) and return that value. Three, not two, because a count
// that pauses for one sample on its way down is common and would otherwise be recorded as settled.
// The bound is a ceiling on waiting, not on the count, so a per-cycle leak still shows up as two
// different settled values.
func settledThreadCount(t *testing.T) (int, bool) {
	t.Helper()
	previous, ok := processThreadCount()
	if !ok {
		return 0, false
	}
	stable := 1
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		current, ok := processThreadCount()
		if !ok {
			return 0, false
		}
		if current == previous {
			stable++
			if stable >= 3 {
				return current, true
			}
			continue
		}
		previous = current
		stable = 1
	}
	return previous, true
}

// TestIdleReleaseSparesALiveRealTunnel: the same walk, with the flow still open. The engine must
// stay, the tunnel must still carry bytes AFTER the walk, and only the later close makes the next
// walk release it. This is the counterexample to "release on the first zero count": the count is
// only zero because the check did not include the open CONNECT.
func TestIdleReleaseSparesALiveRealTunnel(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, nil)

	conn := naiveRoundTrip(t, outbound, "flow-before-the-walk")

	outbound.CloseIdleConnections()
	require.NotNil(t, outbound.Client(), "the idle walk closed the engine with a live tunnel")
	require.True(t, outbound.NativeContract().EngineResident)
	require.Zero(t, outbound.primary.stats().releases)

	_ = conn.SetDeadline(time.Now().Add(naiveCarrierSettle))
	_, err := conn.Write([]byte("after-the-walk"))
	require.NoError(t, err)
	echoed := make([]byte, len("after-the-walk"))
	_, err = io.ReadFull(conn, echoed)
	require.NoError(t, err)
	require.Equal(t, "after-the-walk", string(echoed))

	require.NoError(t, conn.Close())
	outbound.CloseIdleConnections()
	require.Nil(t, outbound.Client())
	require.EqualValues(t, 1, outbound.primary.stats().releases)
}

// TestRepeatedHealthCheckDialsReuseTheOneEngine is the health-check shape: the periodic probe dials
// and closes a CONNECT every interval, without any idle walk in between. The engine must be started
// by the first probe and then reused - a start per probe would be a handshake storm with extra
// Chromium stacks, and a start at mount would make the probe cheap but every never-probed node
// expensive.
func TestRepeatedHealthCheckDialsReuseTheOneEngine(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, nil)

	const probes = 5
	for index := 0; index < probes; index++ {
		conn := naiveRoundTrip(t, outbound, "health-probe")
		require.NoError(t, conn.Close())
	}
	counters := outbound.primary.stats()
	require.EqualValues(t, 1, counters.starts, "the probes started more than one engine")
	require.EqualValues(t, 1, counters.generations)
	require.True(t, counters.resident, "the engine must stay between probes; only the idle walk releases it")

	outbound.CloseIdleConnections()
	require.EqualValues(t, 1, outbound.primary.stats().releases)
}

// TestUoTFirstDialStartsThePrimaryEngineOnceAndIdleReleaseTearsItDown: UoT is one session inside one
// CONNECT through the same primary engine, so it must use the same lazy start and the same release
// bookkeeping. A UoT-specific engine (or a session that keeps the engine pinned after the session
// closed) would show up as a second generation or a resident engine after the trim.
func TestUoTFirstDialStartsThePrimaryEngineOnceAndIdleReleaseTearsItDown(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	router := &udpEchoRouter{naiveCarrierRouter: naiveCarrierRouter{target: echo}}
	port, certificate := startNaiveCarrierInbound(t, router)
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, func(options *option.NaiveOutboundOptions) {
		options.UDPOverTCP = &option.UDPOverTCPOptions{Enabled: true}
	})

	require.Nil(t, outbound.Client())
	sessionCtx, cancel := context.WithTimeout(context.Background(), naiveCarrierSettle)
	defer cancel()
	packetConn, err := outbound.ListenPacket(sessionCtx, M.ParseSocksaddr("udp-echo.test:5353"))
	require.NoError(t, err)
	require.EqualValues(t, 1, outbound.NativeContract().EngineGenerations,
		"the first UoT session did not start exactly one engine")

	destination := M.ParseSocksaddr("udp-echo.test:5353")
	packetWriter, isPacketConn := packetConn.(N.PacketConn)
	require.True(t, isPacketConn)
	payload := []byte("uot-fixture-payload")
	// Sized from the writer's declared headroom: the pinned UoT writer prepends the address and
	// length in place, so a zero-headroom fixture buffer is a caller bug, not a product one.
	sendBuffer := newPacketForWriter(packetWriter, payload)
	require.NoError(t, packetWriter.WritePacket(sendBuffer, destination))
	reply := buf.NewSize(len(payload))
	defer reply.Release()
	_ = packetConn.SetReadDeadline(time.Now().Add(naiveCarrierSettle))
	_, err = packetWriter.ReadPacket(reply)
	require.NoError(t, err)
	require.Equal(t, payload, reply.Bytes())

	require.NoError(t, packetConn.Close())
	outbound.CloseIdleConnections()
	require.Nil(t, outbound.Client(), "the UoT session left the engine resident after it closed")
	require.EqualValues(t, 1, outbound.primary.stats().releases)
}

// TestInterfaceUpdatedOnAColdRealNodeStartsNothing: a network change on a never-dialled node is a
// no-op, and it must not confuse the fallback bookkeeping either. Before this change the node had an
// engine at Start and this path closed its pool; the lazy version must not turn the same call into a
// start.
func TestInterfaceUpdatedOnAColdRealNodeStartsNothing(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, nil)

	outbound.InterfaceUpdated(context.Background())
	require.Nil(t, outbound.Client())
	require.Zero(t, outbound.primary.stats().starts)

	conn := naiveRoundTrip(t, outbound, "first-dial-after-network-change")
	require.NoError(t, conn.Close())
	require.EqualValues(t, 1, outbound.NativeContract().EngineGenerations)
}

// TestTeardownAfterARealDialLeavesNoEngine: scope.Close is final. The engine is gone, and a dial
// afterwards terminates without starting a new one - the "resurrected after shutdown" regression.
func TestTeardownAfterARealDialLeavesNoEngine(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, scope := newLazyNaiveOutbound(t, port, certificate, nil)

	conn := naiveRoundTrip(t, outbound, "before-teardown")
	require.NoError(t, conn.Close())

	require.NoError(t, scope.Close())
	require.Nil(t, outbound.Client())
	require.False(t, outbound.NativeContract().EngineResident)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dialed, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	if dialed != nil {
		_ = dialed.Close()
	}
	require.ErrorIs(t, err, net.ErrClosed, "a dial after teardown must terminate, got %v", err)
	require.Empty(t, outbound.Client())
	require.EqualValues(t, 1, outbound.primary.stats().starts,
		"a dial after teardown started an engine")
}

// TestTheH2FallbackEngineIsReleasedAndRebuiltWithTheRealEngine is the MEM-01c headline, on the real
// engine: the fallback engine is created on the first fallback, released with the primary by the
// idle walk, and rebuilt by the next fallback. The H2-only inbound is what forces the H3 attempt to
// fail at the transport, so the fallback path is the production one.
func TestTheH2FallbackEngineIsReleasedAndRebuiltWithTheRealEngine(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, func(options *option.NaiveOutboundOptions) {
		options.QUIC = true
		options.QUICFallbackToH2 = true
	})
	require.NotNil(t, outbound.h2Fallback)

	conn := naiveRoundTrip(t, outbound, "first-fallback-flow")
	require.NoError(t, conn.Close())
	require.EqualValues(t, 1, outbound.primary.stats().generations)
	fallbackStats := outbound.h2Fallback.stats()
	require.EqualValues(t, 1, fallbackStats.generations, "the first fallback did not create its engine")
	require.True(t, fallbackStats.resident)

	outbound.CloseIdleConnections()
	require.False(t, outbound.NativeContract().EngineResident)
	require.False(t, outbound.h2Fallback.stats().resident, "the idle walk left the fallback engine resident")
	require.EqualValues(t, 1, outbound.primary.stats().releases)
	require.EqualValues(t, 1, outbound.h2Fallback.stats().releases)

	conn = naiveRoundTrip(t, outbound, "second-fallback-flow")
	require.NoError(t, conn.Close())
	// The idle walk above released both engines but it does not reopen the H3 window: the cooldown
	// armed by the first fallback is still running, and 1f364a02b made a cooldown hit a flow that is
	// served by the standalone H2 WITHOUT acquiring the primary at all. So "rebuilt by the next
	// fallback" is a statement about the FALLBACK engine, which is what the next two assertions own;
	// asserting a second primary generation here would demand that the flow pay for the engine whose
	// window already says it will not answer.
	require.EqualValues(t, 1, outbound.primary.stats().generations,
		"a cooldown hit started the primary engine")
	fallbackStats = outbound.h2Fallback.stats()
	require.EqualValues(t, 2, fallbackStats.generations, "the second fallback did not rebuild its engine")
	require.True(t, fallbackStats.resident)

	outbound.CloseIdleConnections()
	require.Nil(t, outbound.Client())
	require.Nil(t, outbound.h2Fallback.peek())
	require.EqualValues(t, 2, outbound.h2Fallback.stats().releases)
}

// TestIdleReleaseSparesALiveRealH2FallbackTunnel: the fallback engine has the same live-flow
// protection as the primary. An implementation that only guarded the primary would close the
// fallback engine under the tunnel that exists because the primary could not serve H3.
func TestIdleReleaseSparesALiveRealH2FallbackTunnel(t *testing.T) {
	echo := startNaiveCarrierEcho(t)
	port, certificate := startNaiveCarrierInbound(t, &naiveCarrierRouter{target: echo})
	outbound, _ := newLazyNaiveOutbound(t, port, certificate, func(options *option.NaiveOutboundOptions) {
		options.QUIC = true
		options.QUICFallbackToH2 = true
	})

	conn := naiveRoundTrip(t, outbound, "live-fallback-flow")
	require.True(t, outbound.h2Fallback.stats().resident)

	outbound.CloseIdleConnections()
	require.True(t, outbound.h2Fallback.stats().resident,
		"the idle walk closed the fallback engine under a live tunnel")
	require.Zero(t, outbound.h2Fallback.stats().releases)
	require.True(t, outbound.NativeContract().EngineResident)

	_ = conn.SetDeadline(time.Now().Add(naiveCarrierSettle))
	_, err := conn.Write([]byte("fallback-after-walk"))
	require.NoError(t, err)
	echoed := make([]byte, len("fallback-after-walk"))
	_, err = io.ReadFull(conn, echoed)
	require.NoError(t, err)
	require.Equal(t, "fallback-after-walk", string(echoed))

	require.NoError(t, conn.Close())
	outbound.CloseIdleConnections()
	require.False(t, outbound.h2Fallback.stats().resident)
	require.EqualValues(t, 1, outbound.h2Fallback.stats().releases)
}
