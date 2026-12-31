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
//    mappings are checked through the generated `call` entry point.
//  * The measured loop runs inside ONE explicit outer autorelease pool. beta8
//    generates its own local pool inside _dispatch, so a call's NSError and
//    TrackedBox die inside that call. beta7's _dispatch has no local pool, so
//    the same objects stay alive (userInfo retains TrackedBox) until the outer
//    pool drains after the loop.
//  * Live malloc blocks/bytes come from malloc_zone_statistics(default zone)
//    after warmup. beta8 must show no linear growth; beta7 must show both
//    sustained TrackedBox objects and growing malloc use.
//
// Exit codes: 0 all assertions pass; 2 semantics pass but lifetime assertions
// fail (the expected beta7 result); 3 a returned value/error contract failed.
// The shell script accepts only exit 0 for beta8 and exit 2 with both lifetime
// flags clear for beta7.

let blocksSlopeLimit = 0.05   // live malloc blocks per call, after warmup
let sizeSlopeLimit = 16.0     // live malloc bytes per call, after warmup
let deinitToleranceDivisor = 1000

let arguments = CommandLine.arguments
let label = arguments.count > 1 ? arguments[1] : "unlabeled"
let warmupCalls = arguments.count > 2 ? (Int(arguments[2]) ?? 30000) : 30000
let measuredCalls = arguments.count > 3 ? (Int(arguments[3]) ?? 20000) : 20000
let batchCount = arguments.count > 4 ? (Int(arguments[4]) ?? 20) : 20

precondition(warmupCalls >= 0, "warmup calls must be non-negative")
precondition(measuredCalls > 0 && batchCount > 0, "measured calls and batches must be positive")
precondition(measuredCalls % batchCount == 0, "measured calls must be divisible by the batch count")
let callsPerBatch = measuredCalls / batchCount

final class DeinitCounter {
    private var value = 0

    func increment() {
        value += 1
    }

    var count: Int { value }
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

print("ENV label=\(label) warmup_calls=\(warmupCalls) measured_calls=\(measuredCalls) batches=\(batchCount) calls_per_batch=\(callsPerBatch)")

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

// The fixture generates the synchronous-callback _dispatch template: method -1
// (callback.release()) is the control path. Swift cannot observe the C
// registration directly, so every generated call above and below exercises the
// generated release through _Input.deinit; there is no hand-written control call
// or stand-in in this harness. (The async-only method -2 cancel path is not part
// of this fixture; beta7/beta8 generator tests in ffi-lane cover the source
// shape of that branch.)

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

var warmupDeinit = 0
var measuredDeinit = 0
var afterPoolDeinit = 0
var warmupUse = MallocUse(blocks: 0, size: 0)
var samples: [(blocks: UInt64, size: UInt64, deinitDelta: Int)] = []

// One outer pool for the whole warmup + measurement: it must never drain
// between calls, otherwise a beta7 leak would be hidden by the probe itself.
autoreleasepool {
    for _ in 0..<warmupCalls {
        nsErrorCall()
    }
    warmupDeinit = deinitCounter.count
    warmupUse = mallocUse()
    print("RAW label=\(label) phase=warmup calls=\(warmupCalls) blocks_in_use=\(warmupUse.blocks) size_in_use=\(warmupUse.size) deinit_total=\(warmupDeinit)")

    for batch in 0..<batchCount {
        for _ in 0..<callsPerBatch {
            nsErrorCall()
        }
        let use = mallocUse()
        let deinitDelta = deinitCounter.count - warmupDeinit
        let missing = measuredCalls - deinitDelta
        samples.append((blocks: use.blocks, size: use.size, deinitDelta: deinitDelta))
        print("RAW label=\(label) phase=measured batch=\(batch + 1) cum_calls=\((batch + 1) * callsPerBatch) blocks_in_use=\(use.blocks) size_in_use=\(use.size) deinit_delta=\(deinitDelta) deinit_missing=\(missing)")
    }
    measuredDeinit = deinitCounter.count - warmupDeinit
}
afterPoolDeinit = deinitCounter.count - warmupDeinit

let positions = (0..<batchCount).map { Double(($0 + 1) * callsPerBatch) }
let blocksSlope = leastSquaresSlope(samples.map { Double($0.blocks) }, at: positions)
let sizeSlope = leastSquaresSlope(samples.map { Double($0.size) }, at: positions)

let deinitTolerance = measuredCalls / deinitToleranceDivisor
let deinitMissing = max(0, measuredCalls - measuredDeinit)
let deinitOK = measuredDeinit >= measuredCalls - deinitTolerance
let mallocOK = blocksSlope <= blocksSlopeLimit && sizeSlope <= sizeSlopeLimit
let semanticOK = semanticFailures == 0
let verdict = semanticOK && deinitOK && mallocOK ? "PASS" : "FAIL"

print("LIFETIME_SUMMARY label=\(label) passed_checks=\(passedChecks) semantic_failures=\(semanticFailures) warmup_deinit_total=\(warmupDeinit) measured_deinit_delta=\(measuredDeinit) expected_deinit=\(measuredCalls) deinit_missing=\(deinitMissing) deinit_after_pool_delta=\(afterPoolDeinit) deinit_tolerance=\(deinitTolerance) blocks_start=\(samples.first?.blocks ?? 0) blocks_end=\(samples.last?.blocks ?? 0) size_start=\(samples.first?.size ?? 0) size_end=\(samples.last?.size ?? 0) blocks_slope_per_call=\(String(format: "%.9f", blocksSlope)) size_slope_per_call=\(String(format: "%.9f", sizeSlope)) blocks_slope_limit=\(blocksSlopeLimit) size_slope_limit=\(sizeSlopeLimit)")
print("PROBE_VERDICT label=\(label) verdict=\(verdict) semantic_ok=\(flag(semanticOK)) deinit_ok=\(flag(deinitOK)) malloc_ok=\(flag(mallocOK)) deinit_delta=\(measuredDeinit) deinit_expected=\(measuredCalls) deinit_missing=\(deinitMissing) deinit_after_pool=\(afterPoolDeinit) blocks_slope=\(String(format: "%.9f", blocksSlope)) size_slope=\(String(format: "%.9f", sizeSlope)) blocks_slope_limit=\(blocksSlopeLimit) size_slope_limit=\(sizeSlopeLimit)")

if !semanticOK {
    exit(3)
}
if !deinitOK || !mallocOK {
    exit(2)
}
exit(0)
