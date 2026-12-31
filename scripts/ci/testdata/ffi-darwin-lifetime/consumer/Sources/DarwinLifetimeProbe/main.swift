import Darwin
import DispatchProbe
import Foundation

// Darwin-only A/B lifetime probe for the real generated DispatchProbe package.
//
// The package, its Go static library, the C bridge and the Swift bindings are
// produced by the official sing-ffi generator (v0.1.0-beta.7 or v0.1.0-beta.8)
// by scripts/ci/test-ffi-darwin-lifetime.sh. Nothing here hand-writes or edits
// generated bindings; this file only imports the generated module.
//
//  * Every measured call throws a fresh NSError whose userInfo carries a
//    TrackedBox. Error text, returned bytes and the plain/cancel/deadline
//    mappings are checked through the generated `call`/`callDeadline` entries.
//  * The measured main-thread initiated loop runs inside ONE explicit outer
//    autorelease pool. beta8 generates its own local pool inside _dispatch, so
//    a call's NSError and TrackedBox die inside that call. beta7's _dispatch has
//    no local pool, so the same objects stay alive (userInfo retains TrackedBox)
//    until the outer pool drains after the loop.
//  * A second, independent small NSError loop calls the generated
//    `callFromWorker`, whose Go function invokes Notify/Echo on a real Go worker
//    goroutine and returns over a channel. That callback runs from Go, not
//    synchronously on the Swift caller's stack; beta8's local pool must make its
//    TrackedBox die inside the call too.
//  * Live malloc blocks/bytes come from malloc_zone_statistics(default zone)
//    after a 30000-call warmup, then 120000 calls are measured at 250-call
//    spacing (480 preallocated samples). RAW is printed only after the one
//    outer pool drains; no purge and no early pool drain is performed.
//  * The pre-registered dense experiment is the gate: beta8 must pass the
//    unchanged overall least-squares thresholds (0.05 blocks/call, 16 B/call)
//    AND the corrected cycle-peak/trough slopes (descending state; only a
//    confirmed new rise starts the next cycle). A 1000-call coarse subsample is
//    derived (every fourth dense sample) and printed/computed for comparison
//    only. With fewer than two complete cycles the dense half-maxima rule
//    applies. beta7 must show sustained TrackedBox objects, growing malloc use,
//    failed curve and failed worker lifetime.
//  * The official beta8 Darwin-only TestSwiftPackage (generated Catalog async
//    callbacks, cancellation, await and callback release) is run by the shell
//    script as a separate real-generated async gate.
//
// Exit codes: 0 all assertions pass; 2 semantics pass but lifetime/curve
// assertions fail (the expected beta7 result); 3 a returned value/error contract
// failed. The shell script accepts only exit 0 for beta8 and exit 2 with the
// main lifetime flags clear for beta7.

let blocksSlopeLimit = 0.05   // live malloc blocks per call, after warmup
let sizeSlopeLimit = 16.0     // live malloc bytes per call, after warmup
let deinitToleranceDivisor = 1000

let arguments = CommandLine.arguments
let label = arguments.count > 1 ? arguments[1] : "unlabeled"
let warmupCalls = arguments.count > 2 ? (Int(arguments[2]) ?? 30000) : 30000
let measuredCalls = arguments.count > 3 ? (Int(arguments[3]) ?? 120000) : 120000
let batchCount = arguments.count > 4 ? (Int(arguments[4]) ?? 480) : 480
let workerLifetimeCalls = arguments.count > 5 ? (Int(arguments[5]) ?? 2000) : 2000

precondition(warmupCalls >= 0, "warmup calls must be non-negative")
precondition(measuredCalls > 0 && batchCount >= 2, "measured calls and at least two batches must be positive")
precondition(measuredCalls % batchCount == 0, "measured calls must be divisible by the batch count")
precondition(workerLifetimeCalls >= 0, "worker lifetime calls must be non-negative")
let callsPerBatch = measuredCalls / batchCount

final class DeinitCounter {
    private let lock = NSLock()
    private var value = 0

    func increment() {
        lock.lock()
        value += 1
        lock.unlock()
    }

    var count: Int {
        lock.lock()
        defer { lock.unlock() }
        return value
    }
}

let deinitCounter = DeinitCounter()

final class TrackedBox {
    deinit {
        deinitCounter.increment()
    }
}

enum Mode: Sendable {
    case success
    case nsError
    case plainError
    case cancel
}

struct PlainError: LocalizedError, Sendable {
    var errorDescription: String? { "plain-error-文本" }
}

struct Probe: Callback, Sendable {
    let mode: Mode

    func echo(_ text: String) throws -> String {
        switch mode {
        case .success:
            return "echo:" + text
        case .nsError:
            throw NSError(domain: "probe", code: 1, userInfo: [
                NSLocalizedDescriptionKey: "Not implemented",
                "TrackedBox": TrackedBox(),
            ])
        case .plainError:
            throw PlainError()
        case .cancel:
            throw CancellationError()
        }
    }

    func notify(_ title: String) {}
}

struct MallocUse {
    let blocks: UInt64
    let size: UInt64
}

func mallocUse() -> MallocUse {
    var stats = malloc_statistics_t()
    malloc_zone_statistics(malloc_default_zone(), &stats)
    return MallocUse(blocks: UInt64(stats.blocks_in_use), size: UInt64(stats.size_in_use))
}

func leastSquaresSlope(_ values: [Double], at positions: [Double]) -> Double {
    let n = Double(values.count)
    let meanX = positions.reduce(0, +) / n
    let meanY = values.reduce(0, +) / n
    var numerator = 0.0
    var denominator = 0.0
    for index in values.indices {
        let dx = positions[index] - meanX
        numerator += dx * (values[index] - meanY)
        denominator += dx * dx
    }
    return denominator == 0 ? 0 : numerator / denominator
}

struct Sample {
    let blocks: UInt64
    let size: UInt64
    let deinitDelta: Int
}

struct CyclePoint {
    let call: Int
    let blocks: UInt64
    let size: UInt64
}

struct CurveAnalysis {
    let sampleCount: Int
    let blocksSlope: Double
    let sizeSlope: Double
    let peaks: [CyclePoint]
    let troughs: [CyclePoint]
    let peakBlocksSlope: Double
    let peakSizeSlope: Double
    let troughBlocksSlope: Double
    let troughSizeSlope: Double
    let blocksMax: UInt64
    let blocksMaxIndex: Int
    let sizeMax: UInt64
    let firstHalfMaxBlocks: UInt64
    let secondHalfMaxBlocks: UInt64
    let firstHalfMaxSize: UInt64
    let secondHalfMaxSize: UInt64
    let halfMaxOK: Bool
    let curveOK: Bool
    let mode: String
}

// Corrected descending-state detector. A significant drop (>=5% of the
// previous sample and >=64 blocks) records the candidate peak and enters the
// descending phase. Further drops only update the trough: an intermediate
// point of a continuous fall is NEVER recorded as another peak. Only a
// meaningful rise from the trough (>5% of the trough and >=64 blocks) confirms
// a new cycle, records the completed trough, and starts the next rising phase.
// Small allocator jitter is ignored; the final still-rising or still-falling
// tail is not a completed cycle.
func completedCycles(_ samples: [Sample], callsPerBatch: Int) -> (peaks: [CyclePoint], troughs: [CyclePoint]) {
    var peaks: [CyclePoint] = []
    var troughs: [CyclePoint] = []
    guard samples.count > 1 else { return (peaks, troughs) }
    var peakIndex = 0
    var troughIndex = 0
    var descending = false
    for index in 1..<samples.count {
        let previous = samples[index - 1].blocks
        let current = samples[index].blocks
        if !descending {
            let meaningfulDrop = max(UInt64(64), previous / 20)
            if current + meaningfulDrop < previous {
                peaks.append(CyclePoint(call: (peakIndex + 1) * callsPerBatch, blocks: samples[peakIndex].blocks, size: samples[peakIndex].size))
                troughIndex = index
                descending = true
            } else if current >= samples[peakIndex].blocks {
                peakIndex = index
            }
        } else {
            if current < samples[troughIndex].blocks {
                troughIndex = index
            }
            let meaningfulRise = max(UInt64(64), samples[troughIndex].blocks / 20)
            if current > samples[troughIndex].blocks + meaningfulRise {
                troughs.append(CyclePoint(call: (troughIndex + 1) * callsPerBatch, blocks: samples[troughIndex].blocks, size: samples[troughIndex].size))
                descending = false
                peakIndex = index
            }
        }
    }
    return (peaks, troughs)
}

func pointSlopes(_ points: [CyclePoint]) -> (blockSlope: Double, sizeSlope: Double) {
    guard points.count >= 2 else { return (0, 0) }
    let positions = points.map { Double($0.call) }
    return (leastSquaresSlope(points.map { Double($0.blocks) }, at: positions),
            leastSquaresSlope(points.map { Double($0.size) }, at: positions))
}

// Dense and coarse analyses use the same code. Overall slope is per call;
// the peak/trough slopes regress the completed cycle points against their call
// positions. With >=2 completed peaks the same per-call thresholds gate both
// peak and (when >=2 exist) trough slopes; otherwise the half-maxima rule uses
// the same threshold times the second-half call span. No tolerance is added.
func analyzeCurve(_ samples: [Sample], callsPerBatch: Int) -> CurveAnalysis {
    let count = samples.count
    let positions = (0..<count).map { Double(($0 + 1) * callsPerBatch) }
    let blocksSlope = leastSquaresSlope(samples.map { Double($0.blocks) }, at: positions)
    let sizeSlope = leastSquaresSlope(samples.map { Double($0.size) }, at: positions)
    let cycles = completedCycles(samples, callsPerBatch: callsPerBatch)
    let peakSlopes = pointSlopes(cycles.peaks)
    let troughSlopes = pointSlopes(cycles.troughs)

    var blocksMax: UInt64 = 0
    var blocksMaxIndex = 0
    var sizeMax: UInt64 = 0
    for (index, sample) in samples.enumerated() {
        if sample.blocks > blocksMax {
            blocksMax = sample.blocks
            blocksMaxIndex = index
        }
        if sample.size > sizeMax {
            sizeMax = sample.size
        }
    }

    let half = count / 2
    let firstHalf = samples[0..<half]
    let secondHalf = samples[half..<count]
    let firstHalfMaxBlocks = firstHalf.map { $0.blocks }.max() ?? 0
    let secondHalfMaxBlocks = secondHalf.map { $0.blocks }.max() ?? 0
    let firstHalfMaxSize = firstHalf.map { $0.size }.max() ?? 0
    let secondHalfMaxSize = secondHalf.map { $0.size }.max() ?? 0
    let secondHalfCalls = Double((count - half) * callsPerBatch)
    let halfMaxOK = Double(secondHalfMaxBlocks) <= Double(firstHalfMaxBlocks) + blocksSlopeLimit * secondHalfCalls
        && Double(secondHalfMaxSize) <= Double(firstHalfMaxSize) + sizeSlopeLimit * secondHalfCalls

    var curveOK = halfMaxOK
    var mode = "half_max"
    if cycles.peaks.count >= 2 {
        let peakOK = peakSlopes.blockSlope <= blocksSlopeLimit && peakSlopes.sizeSlope <= sizeSlopeLimit
        if cycles.troughs.count >= 2 {
            let troughOK = troughSlopes.blockSlope <= blocksSlopeLimit && troughSlopes.sizeSlope <= sizeSlopeLimit
            curveOK = peakOK && troughOK
            mode = "cycle_peaks_troughs"
        } else {
            curveOK = peakOK
            mode = "cycle_peaks_only"
        }
    }

    return CurveAnalysis(sampleCount: count, blocksSlope: blocksSlope, sizeSlope: sizeSlope,
                         peaks: cycles.peaks, troughs: cycles.troughs,
                         peakBlocksSlope: peakSlopes.blockSlope, peakSizeSlope: peakSlopes.sizeSlope,
                         troughBlocksSlope: troughSlopes.blockSlope, troughSizeSlope: troughSlopes.sizeSlope,
                         blocksMax: blocksMax, blocksMaxIndex: blocksMaxIndex, sizeMax: sizeMax,
                         firstHalfMaxBlocks: firstHalfMaxBlocks, secondHalfMaxBlocks: secondHalfMaxBlocks,
                         firstHalfMaxSize: firstHalfMaxSize, secondHalfMaxSize: secondHalfMaxSize,
                         halfMaxOK: halfMaxOK, curveOK: curveOK, mode: mode)
}

func flag(_ value: Bool) -> Int { value ? 1 : 0 }

var passedChecks = 0
var semanticFailures = 0

func semanticFailure(_ message: String) {
    semanticFailures += 1
    print("SEMANTIC_FAIL label=\(label) \(message)")
}

func pass(_ message: String) {
    passedChecks += 1
    print("PASS label=\(label) \(message)")
}

print("ENV label=\(label) warmup_calls=\(warmupCalls) measured_calls=\(measuredCalls) batches=\(batchCount) calls_per_batch=\(callsPerBatch) worker_lifetime_calls=\(workerLifetimeCalls)")

// 1. Success round trip through the generated Go Call and Swift call wrapper.
//    NUL, non-ASCII and an astral character check the UTF-8 byte copy.
do {
    let payload = "東京\0🌙"
    let echoed = try call(Probe(mode: .success), payload)
    if echoed == "echo:" + payload {
        pass("success returned_bytes=\(echoed.utf8.count) input_bytes=\(payload.utf8.count) content=echo:payload")
    } else {
        semanticFailure("success returned_bytes=\(echoed.utf8.count) input_bytes=\(payload.utf8.count) content_mismatch")
    }
} catch {
    semanticFailure("success threw \(type(of: error))")
}

// 2. Foundation's own description of the NSError trigger is the expected text.
//    Both sides must keep the original message, not a replacement constant.
let expectedNSError = NSError(domain: "probe", code: 1, userInfo: [
    NSLocalizedDescriptionKey: "Not implemented",
]).localizedDescription
if expectedNSError != "Not implemented" {
    semanticFailure("foundation expected NSError text drifted: bytes=\(expectedNSError.utf8.count)")
}
print("NSERROR_TRIGGER expected_text=\"\(expectedNSError)\" bytes=\(expectedNSError.utf8.count)")

do {
    _ = try call(Probe(mode: .nsError), "ignored")
    semanticFailure("NSError call did not throw")
} catch let error as DispatchProbeError {
    if error.message == expectedNSError, error.message == "Not implemented", !error.isDeadlineExceeded {
        pass("ns_error failed=1 message=\"\(error.message)\" deadline=false")
    } else {
        semanticFailure("ns_error message mismatch bytes=\(error.message.utf8.count) deadline=\(error.isDeadlineExceeded)")
    }
} catch {
    semanticFailure("ns_error threw \(type(of: error))")
}

// 3. Plain Swift LocalizedError text survives Go -> Swift serialization.
do {
    _ = try call(Probe(mode: .plainError), "ignored")
    semanticFailure("plain error call did not throw")
} catch let error as DispatchProbeError {
    if error.message == PlainError().localizedDescription, error.message == "plain-error-文本", !error.isDeadlineExceeded {
        pass("plain_error message=\"\(error.message)\" deadline=false")
    } else {
        semanticFailure("plain_error message mismatch bytes=\(error.message.utf8.count) deadline=\(error.isDeadlineExceeded)")
    }
} catch {
    semanticFailure("plain_error threw \(type(of: error))")
}

// 4. CancellationError maps to failed=2 and back to CancellationError.
do {
    _ = try call(Probe(mode: .cancel), "ignored")
    semanticFailure("cancel call did not throw")
} catch is CancellationError {
    pass("cancel failed=2 mapped back to CancellationError")
} catch {
    semanticFailure("cancel threw \(type(of: error))")
}

// 5. Go's context.DeadlineExceeded crosses the generated failed=3 mapping and
//    comes back as DispatchProbeError(isDeadlineExceeded: true) with its text.
//    (An importing consumer cannot construct that error itself: its memberwise
//    initializer is internal, so a Go-returned deadline is the public route.)
do {
    _ = try callDeadline(Probe(mode: .cancel), "ignored")
    semanticFailure("deadline call did not throw")
} catch let error as DispatchProbeError {
    if error.message == "context deadline exceeded", error.isDeadlineExceeded {
        pass("deadline failed=3 message=\"\(error.message)\" deadline=true")
    } else {
        semanticFailure("deadline message mismatch bytes=\(error.message.utf8.count) deadline=\(error.isDeadlineExceeded)")
    }
} catch {
    semanticFailure("deadline threw \(type(of: error))")
}

// 6/7. The same generated callback bridge reached from a real Go worker
//      goroutine (callFromWorker starts it in Go; result returns over a channel).
do {
    let payload = "worker:東京\0🌙"
    let echoed = try callFromWorker(Probe(mode: .success), payload)
    if echoed == "echo:" + payload {
        pass("worker_go_goroutine_success returned_bytes=\(echoed.utf8.count) input_bytes=\(payload.utf8.count) content=echo:payload")
    } else {
        semanticFailure("worker_go_goroutine_success returned_bytes=\(echoed.utf8.count) input_bytes=\(payload.utf8.count) content_mismatch")
    }
} catch {
    semanticFailure("worker_go_goroutine_success threw \(type(of: error))")
}

do {
    _ = try callFromWorker(Probe(mode: .nsError), "ignored")
    semanticFailure("worker_go_goroutine_ns_error did not throw")
} catch let error as DispatchProbeError {
    if error.message == expectedNSError, error.message == "Not implemented", !error.isDeadlineExceeded {
        pass("worker_go_goroutine_ns_error failed=1 message=\"\(error.message)\" deadline=false")
    } else {
        semanticFailure("worker_go_goroutine_ns_error message mismatch bytes=\(error.message.utf8.count) deadline=\(error.isDeadlineExceeded)")
    }
} catch {
    semanticFailure("worker_go_goroutine_ns_error threw \(type(of: error))")
}

// The fixture generates the synchronous-callback _dispatch template: method -1
// (callback.release()) is the control path. Swift cannot observe the C
// registration directly, so every generated call above and below exercises the
// generated release through _Input.deinit. The async-only method -2 cancel path
// is covered separately by the official beta8 TestSwiftPackage in the script.

@inline(never)
func nsErrorCall() {
    do {
        _ = try call(Probe(mode: .nsError), "ignored")
        semanticFailure("measured NSError call returned success")
    } catch let error as DispatchProbeError {
        if error.message != expectedNSError || error.isDeadlineExceeded {
            semanticFailure("measured NSError message mismatch bytes=\(error.message.utf8.count) deadline=\(error.isDeadlineExceeded)")
        }
    } catch {
        semanticFailure("measured NSError threw \(type(of: error))")
    }
}

@inline(never)
func workerNSErrorCall() {
    do {
        _ = try callFromWorker(Probe(mode: .nsError), "ignored")
        semanticFailure("worker measured NSError call returned success")
    } catch let error as DispatchProbeError {
        if error.message != expectedNSError || error.isDeadlineExceeded {
            semanticFailure("worker measured NSError message mismatch bytes=\(error.message.utf8.count) deadline=\(error.isDeadlineExceeded)")
        }
    } catch {
        semanticFailure("worker measured NSError threw \(type(of: error))")
    }
}

var warmupDeinit = 0
var measuredDeinit = 0
var afterPoolDeinit = 0
var warmupUse = MallocUse(blocks: 0, size: 0)
var beforePoolUse = MallocUse(blocks: 0, size: 0)
var afterPoolUse = MallocUse(blocks: 0, size: 0)
// Preallocated before the measurement: no array growth or log output happens
// inside the measured loop, so those allocations cannot distort the curve.
var samples = [Sample](repeating: Sample(blocks: 0, size: 0, deinitDelta: 0), count: batchCount)

// One outer pool for the whole warmup + measurement: it must never drain
// between calls, otherwise a beta7 leak would be hidden by the probe itself.
// Nothing is purged and no pool is drained early inside this block.
autoreleasepool {
    for _ in 0..<warmupCalls {
        nsErrorCall()
    }
    warmupDeinit = deinitCounter.count
    warmupUse = mallocUse()

    for batch in 0..<batchCount {
        for _ in 0..<callsPerBatch {
            nsErrorCall()
        }
        let use = mallocUse()
        let deinitDelta = deinitCounter.count - warmupDeinit
        samples[batch] = Sample(blocks: use.blocks, size: use.size, deinitDelta: deinitDelta)
    }
    measuredDeinit = deinitCounter.count - warmupDeinit
    beforePoolUse = mallocUse()
}
afterPoolDeinit = deinitCounter.count - warmupDeinit
afterPoolUse = mallocUse()

// RAW is printed only after the measurement, from the preallocated samples.
// deinit_missing is against the calls performed so far, not the total.
print("RAW label=\(label) phase=warmup calls=\(warmupCalls) blocks_in_use=\(warmupUse.blocks) size_in_use=\(warmupUse.size) deinit_total=\(warmupDeinit)")
for batch in 0..<batchCount {
    let sample = samples[batch]
    let cumulativeCalls = (batch + 1) * callsPerBatch
    print("RAW label=\(label) phase=measured batch=\(batch + 1) cum_calls=\(cumulativeCalls) blocks_in_use=\(sample.blocks) size_in_use=\(sample.size) deinit_delta=\(sample.deinitDelta) deinit_missing=\(cumulativeCalls - sample.deinitDelta)")
}
print("AFTER_POOL label=\(label) blocks_before_pool=\(beforePoolUse.blocks) blocks_after_pool=\(afterPoolUse.blocks) size_before_pool=\(beforePoolUse.size) size_after_pool=\(afterPoolUse.size) deinit_before_pool=\(measuredDeinit) deinit_after_pool=\(afterPoolDeinit) after_pool_use_blocks=\(afterPoolUse.blocks) after_pool_use_size=\(afterPoolUse.size)")

// Dense is the gate; coarse is the old 1000-call sampling derived by taking
// every fourth dense sample (250-call spacing * 4 = 1000 calls). Both are
// printed and computed by the same corrected detector for direct comparison.
let dense = analyzeCurve(samples, callsPerBatch: callsPerBatch)
let coarseStride = max(1, 1000 / callsPerBatch)
let coarseIndices = stride(from: coarseStride - 1, to: batchCount, by: coarseStride).map { $0 }
let coarseSamples = coarseIndices.map { samples[$0] }
let coarse = coarseSamples.count >= 2 ? analyzeCurve(coarseSamples, callsPerBatch: callsPerBatch * coarseStride) : dense
let blocksSlope = dense.blocksSlope
let sizeSlope = dense.sizeSlope
let curveOK = dense.curveOK

func printCurve(_ analysis: CurveAnalysis, sampling: String) {
    for (index, peak) in analysis.peaks.enumerated() {
        print("PEAK label=\(label) sampling=\(sampling) index=\(index + 1) call=\(peak.call) blocks=\(peak.blocks) size=\(peak.size)")
    }
    for (index, trough) in analysis.troughs.enumerated() {
        print("TROUGH label=\(label) sampling=\(sampling) index=\(index + 1) call=\(trough.call) blocks=\(trough.blocks) size=\(trough.size)")
    }
    print("OVERALL label=\(label) sampling=\(sampling) samples=\(analysis.sampleCount) blocks_slope=\(String(format: "%.9f", analysis.blocksSlope)) size_slope=\(String(format: "%.9f", analysis.sizeSlope)) blocks_slope_limit=\(blocksSlopeLimit) size_slope_limit=\(sizeSlopeLimit)")
    print("CURVE label=\(label) sampling=\(sampling) curve_ok=\(flag(analysis.curveOK)) mode=\(analysis.mode) samples=\(analysis.sampleCount) completed_cycle_peaks=\(analysis.peaks.count) completed_cycle_troughs=\(analysis.troughs.count) peak_blocks_slope=\(String(format: "%.9f", analysis.peakBlocksSlope)) peak_size_slope=\(String(format: "%.9f", analysis.peakSizeSlope)) trough_blocks_slope=\(String(format: "%.9f", analysis.troughBlocksSlope)) trough_size_slope=\(String(format: "%.9f", analysis.troughSizeSlope)) blocks_max=\(analysis.blocksMax) blocks_max_batch=\(analysis.blocksMaxIndex + 1) size_max=\(analysis.sizeMax) first_half_max_blocks=\(analysis.firstHalfMaxBlocks) second_half_max_blocks=\(analysis.secondHalfMaxBlocks) first_half_max_size=\(analysis.firstHalfMaxSize) second_half_max_size=\(analysis.secondHalfMaxSize) half_max_ok=\(flag(analysis.halfMaxOK))")
}
printCurve(dense, sampling: "dense")
printCurve(coarse, sampling: "coarse")

// Independent Go worker-goroutine NSError lifetime loop. The callback executes
// on the goroutine started by CallFromWorker, not synchronously on the Swift
// caller's stack. An outer pool is still held in case Go schedules the worker
// on the calling thread; a beta7 object therefore stays alive inside it, while
// on a Go-created thread without any pool beta7 simply never reaches deinit.
var workerDeinitInside = 0
var workerDeinitAfterPool = 0
let workerDeinitStart = deinitCounter.count
let workerStartUse = mallocUse()
var workerEndUse = MallocUse(blocks: 0, size: 0)
autoreleasepool {
    for _ in 0..<workerLifetimeCalls {
        workerNSErrorCall()
    }
    workerDeinitInside = deinitCounter.count - workerDeinitStart
    workerEndUse = mallocUse()
}
workerDeinitAfterPool = deinitCounter.count - workerDeinitStart

let deinitTolerance = measuredCalls / deinitToleranceDivisor
let deinitMissing = max(0, measuredCalls - measuredDeinit)
let deinitOK = measuredDeinit >= measuredCalls - deinitTolerance
let mallocOK = blocksSlope <= blocksSlopeLimit && sizeSlope <= sizeSlopeLimit
let semanticOK = semanticFailures == 0

let workerTolerance = workerLifetimeCalls == 0 ? 0 : max(1, workerLifetimeCalls / deinitToleranceDivisor)
let workerMissing = max(0, workerLifetimeCalls - workerDeinitInside)
let workerDeinitOK = workerDeinitInside >= workerLifetimeCalls - workerTolerance
let verdict = semanticOK && deinitOK && mallocOK && curveOK && workerDeinitOK ? "PASS" : "FAIL"

print("WORKER label=\(label) path=go_worker_goroutine calls=\(workerLifetimeCalls) deinit_delta=\(workerDeinitInside) deinit_missing=\(workerMissing) deinit_after_outer_pool=\(workerDeinitAfterPool) deinit_tolerance=\(workerTolerance) worker_deinit_ok=\(flag(workerDeinitOK)) blocks_before=\(workerStartUse.blocks) blocks_after=\(workerEndUse.blocks) size_before=\(workerStartUse.size) size_after=\(workerEndUse.size)")
print("LIFETIME_SUMMARY label=\(label) passed_checks=\(passedChecks) semantic_failures=\(semanticFailures) warmup_deinit_total=\(warmupDeinit) measured_deinit_delta=\(measuredDeinit) expected_deinit=\(measuredCalls) deinit_missing=\(deinitMissing) deinit_after_pool_delta=\(afterPoolDeinit) deinit_tolerance=\(deinitTolerance) blocks_start=\(samples.first?.blocks ?? 0) blocks_end=\(samples.last?.blocks ?? 0) size_start=\(samples.first?.size ?? 0) size_end=\(samples.last?.size ?? 0) blocks_slope_per_call=\(String(format: "%.9f", blocksSlope)) size_slope_per_call=\(String(format: "%.9f", sizeSlope)) blocks_slope_limit=\(blocksSlopeLimit) size_slope_limit=\(sizeSlopeLimit) curve_ok=\(flag(curveOK)) worker_deinit_delta=\(workerDeinitInside) worker_deinit_expected=\(workerLifetimeCalls) worker_deinit_ok=\(flag(workerDeinitOK)) dense_samples=\(dense.sampleCount) coarse_samples=\(coarse.sampleCount) coarse_blocks_slope=\(String(format: "%.9f", coarse.blocksSlope)) coarse_size_slope=\(String(format: "%.9f", coarse.sizeSlope)) coarse_curve_ok=\(flag(coarse.curveOK)) before_pool_blocks=\(beforePoolUse.blocks) after_pool_blocks=\(afterPoolUse.blocks)")
print("PROBE_VERDICT label=\(label) verdict=\(verdict) semantic_ok=\(flag(semanticOK)) deinit_ok=\(flag(deinitOK)) malloc_ok=\(flag(mallocOK)) curve_ok=\(flag(curveOK)) worker_deinit_ok=\(flag(workerDeinitOK)) deinit_delta=\(measuredDeinit) deinit_expected=\(measuredCalls) deinit_missing=\(deinitMissing) deinit_after_pool=\(afterPoolDeinit) blocks_slope=\(String(format: "%.9f", blocksSlope)) size_slope=\(String(format: "%.9f", sizeSlope)) blocks_slope_limit=\(blocksSlopeLimit) size_slope_limit=\(sizeSlopeLimit) worker_deinit_delta=\(workerDeinitInside) worker_deinit_expected=\(workerLifetimeCalls) dense_samples=\(dense.sampleCount) coarse_samples=\(coarse.sampleCount) coarse_curve_ok=\(flag(coarse.curveOK))")

if !semanticOK {
    exit(3)
}
if !deinitOK || !mallocOK || !curveOK || !workerDeinitOK {
    exit(2)
}
exit(0)
