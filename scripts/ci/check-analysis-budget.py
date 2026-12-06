#!/usr/bin/env python3
"""Fails when the libbox analysis/preview benchmarks exceed their recorded budget.

Reads `go test -bench` output (``--bench-log PATH``, or stdin) and compares every measured
``ns/op`` with the ceiling in ``BUDGET_MS``. Missing, renamed or newly added benchmarks fail the
gate: a budget that silently stops covering an entry is worse than no budget, because the green
check still claims the entry was measured.

Threshold provenance
--------------------
CT08's original record (``.debt-2026-12-04/evidence/g13-obct/ct08_measure.go``, 2026-12-04) only
existed in a log: analysis 78 ms / 553 ms / 1573 ms, format 62 / 494 / 1287, plan 33 / 267 / 712,
check 42 / 334 ms for the 36 KB / 278 KB / 1.08 MB documents (check bounded to <=4000 rules).
Nothing in the repository could re-run those numbers.

The ceilings below were re-measured for this gate on 2026-12-06 at e61e7dd26 with:

    go test -mod=readonly -tags "$(cat release/DEFAULT_BUILD_TAGS_WINDOWS)" \\
        -bench . -benchtime 3x -run '^$' ./experimental/libbox

on Windows/amd64 (Ryzen 7 4800H, GOMAXPROCS=16); the raw output is W2-B2/logs/bench-3x.log.
Measured ns/op and the ceiling (measured x 5, rounded up to the next whole millisecond):

    entry                         36 KB measured   ceiling   1.08 MB measured   ceiling
    BenchmarkAnalyzeConfig            50.996 ms       255 ms       1274.218 ms      6371 ms
    BenchmarkCheckConfig              24.682 ms       124 ms        618.328 ms      3092 ms
    BenchmarkServiceChangePreview     18.574 ms        93 ms        506.733 ms      2534 ms

The coefficient is 5, not 1: an absolute nanosecond ceiling is a property of the machine as much
as of the code, and the CI runner is a shared Ubuntu VM that may be slower than this development
host. 5x keeps the gate a REGRESSION BACKSTOP (it catches "this became many times worse") without
turning normal runner variance into a red build. It is not a performance target. A deliberate
optimisation does not need to edit the table; a deliberate regression does.

NEW-OB-01 is the one relational debt: AnalyzeConfig is documented as the parse-only projection, yet
it costs more than CheckConfig, which parses the same document AND builds a throwaway Box. That
ordering is hardware-independent, so it is checked as a ratio: analyze/check must stay <= 3.0 at
both corpus tiers (measured 2.07 at 36 KB and 2.06 at 1.08 MB on 2026-12-06; the reverse-order M
control in ct08_measure_order.go was 1.86). The observed ratio is printed on every run so the
remaining gap stays visible. The cap is deliberately wide because the ratio is what NEW-OB-01 asks
to make reproducible, not proof that the gap is already closed; closing it needs a production
change outside this batch's write surface.

InstantiateConfig
-----------------
The dispatch lists ``InstantiateConfig`` as a fourth entry. No such symbol exists at e61e7dd26
(``git grep InstantiateConfig`` is empty), so the benchmark is a documented ``b.Skip`` with the
search result in its message. It has no budget row; the checker accepts its bare header and
``--- SKIP:`` lines, and a future entry that starts measuring must add itself to BUDGET_MS or be
rejected as an unbudgeted benchmark.

Exit codes:
  0  every budgeted entry was measured and is inside its ceiling, and both ratios are inside the cap
  1  an entry is over budget, a budgeted entry is missing, or the analyze/check ratio is over the cap
  2  the input is not benchmark output this gate can read, or contains an unbudgeted measurement
"""
import argparse
import json
import re
import sys

# Nanoseconds expressed as whole milliseconds. Each ceiling is the 2026-12-06 measured ns/op x 5,
# rounded up; the derivation is in the module docstring next to the raw numbers. Keep the two
# together: a threshold without its measurement is how the original CT08 figures became
# unreproducible.
BUDGET_MS = {
    ("BenchmarkAnalyzeConfig", "36KB"): 255,    # 50.996 ms x 5 = 254.98 -> 255
    ("BenchmarkAnalyzeConfig", "1.08MB"): 6371,  # 1274.218 ms x 5 = 6371.09 -> 6371
    ("BenchmarkCheckConfig", "36KB"): 124,      # 24.682 ms x 5 = 123.41 -> 124
    ("BenchmarkCheckConfig", "1.08MB"): 3092,   # 618.328 ms x 5 = 3091.64 -> 3092
    ("BenchmarkServiceChangePreview", "36KB"): 93,    # 18.574 ms x 5 = 92.87 -> 93
    ("BenchmarkServiceChangePreview", "1.08MB"): 2534,  # 506.733 ms x 5 = 2533.67 -> 2534
}

# NEW-OB-01: AnalyzeConfig / CheckConfig must not exceed this. The target is 1.0; the cap carries
# headroom for a shared machine, and the observed value is always printed.
ANALYSIS_OVER_CHECK_CAP = 3.0
ANALYSIS_OVER_CHECK_SIZES = ("36KB", "1.08MB")

# Benchmarks that are allowed to report ns/op without a budget row:
#   InstantiateConfig  - a documented skip; the dispatch's entry does not exist at e61e7dd26.
#   CheckAgainstAnalyze - NEW-OB-01's in-process ratio control; its ns/op is one whole
#                         analyze+check iteration, not one entry's cost.
IGNORED_BENCHMARKS = {"BenchmarkInstantiateConfig", "BenchmarkCheckAgainstAnalyze"}

# `BenchmarkAnalyzeConfig/36KB-16   3   50996100 ns/op   0.72 MB/s`
BENCH_LINE = re.compile(
    r"^(?P<name>Benchmark[A-Za-z0-9_]+)(?:/(?P<size>[A-Za-z0-9_.]+))?(?:-\d+)?\s+\d+\s+"
    r"(?P<ns>\d+(?:\.\d+)?)\s+ns/op\b"
)
# A benchmark header printed by `-v`: `BenchmarkAnalyzeConfig/36KB` with no measurement yet.
BARE_BENCH_LINE = re.compile(r"^Benchmark[A-Za-z0-9_/.\-]+$")
# `--- SKIP: BenchmarkInstantiateConfig` and `--- BENCH: BenchmarkX`.
OUTCOME_LINE = re.compile(r"^--- (?:SKIP|BENCH):")


def parse_bench(text):
    """Returns (measured, skipped, unknown, unreadable).

    measured maps (benchmark, size) -> ns/op for budgeted entries only. skipped/unreadable are
    surfaced so the caller can fail on input it cannot account for.
    """
    measured = {}
    skipped = []
    unknown = []
    unreadable = []
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line:
            continue
        if OUTCOME_LINE.match(line):
            skipped.append(line)
            continue
        if not line.startswith("Benchmark"):
            continue
        if BARE_BENCH_LINE.match(line):
            # A -v header, printed before the benchmark's measurement line.
            continue
        match = BENCH_LINE.match(line)
        if match is None:
            unreadable.append(line)
            continue
        key = (match.group("name"), match.group("size"))
        if key in BUDGET_MS:
            measured[key] = float(match.group("ns"))
        elif match.group("name") in IGNORED_BENCHMARKS:
            continue
        else:
            unknown.append(line)
    return measured, skipped, unknown, unreadable


def format_ms(nanoseconds):
    return "%.1f" % (nanoseconds / 1e6)


def read_bench_log(path):
    """Reads a bench log, accepting the UTF-16 that Windows PowerShell's Tee-Object writes.

    CI runs this on Linux where `tee` produces UTF-8, but W5 may re-run the same command on the
    Windows development host and pipe it through PowerShell. Refusing that log on its encoding
    would look like a broken gate, so both byte orders are accepted by their BOM.
    """
    with open(path, "rb") as handle:
        data = handle.read()
    if data.startswith(b"\xff\xfe") or data.startswith(b"\xfe\xff"):
        return data.decode("utf-16", errors="replace")
    return data.decode("utf-8-sig", errors="replace")


def main(argv):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument(
        "--bench-log",
        help="file holding `go test -bench` output; stdin when omitted",
    )
    parser.add_argument(
        "--scale",
        type=float,
        default=1.0,
        help="multiply every ceiling (the self-test uses this to prove the gate moves); "
        "1.0 is the only value CI uses",
    )
    parser.add_argument(
        "--require-ratio",
        type=float,
        default=ANALYSIS_OVER_CHECK_CAP,
        help="cap for analyze/check at the measured corpus tiers",
    )
    parser.add_argument(
        "--json",
        dest="json_path",
        help="also write the measurement table as JSON here",
    )
    args = parser.parse_args(argv)

    if not (args.scale > 0 and args.require_ratio > 0):
        print("--scale and --require-ratio must be positive", file=sys.stderr)
        return 2

    if args.bench_log:
        text = read_bench_log(args.bench_log)
    else:
        text = sys.stdin.read()

    measured, skipped, unknown, unreadable = parse_bench(text)
    if not measured:
        print(
            "no budgeted `go test -bench` measurement lines were found; this input cannot pass "
            "the gate",
            file=sys.stderr,
        )
        return 2
    if unreadable:
        print(
            "these benchmark lines could not be read: " + "; ".join(unreadable[:5]),
            file=sys.stderr,
        )
        return 2
    if unknown:
        print(
            "these benchmarks produced a measurement but have no budget row (add them to "
            "BUDGET_MS or IGNORED_BENCHMARKS): " + "; ".join(unknown[:5]),
            file=sys.stderr,
        )
        return 2

    failures = []
    rows = []
    for key, budget_ms in sorted(BUDGET_MS.items()):
        ceiling = budget_ms * 1e6 * args.scale
        value = measured.get(key)
        if value is None:
            failures.append(
                "%s/%s was not measured: the gate refuses to pass on a benchmark that "
                "disappeared" % key
            )
            rows.append({"benchmark": key[0], "size": key[1], "status": "missing"})
            continue
        status = "ok" if value <= ceiling else "over"
        if status == "over":
            failures.append(
                "%s/%s measured %s ms, threshold %s ms, %.2fx over the threshold"
                % (
                    key[0],
                    key[1],
                    format_ms(value),
                    format_ms(ceiling),
                    value / ceiling,
                )
            )
        rows.append(
            {
                "benchmark": key[0],
                "size": key[1],
                "ns_per_op": value,
                "threshold_ns": ceiling,
                "multiple": value / ceiling,
                "status": status,
            }
        )

    ratios = {}
    for size in ANALYSIS_OVER_CHECK_SIZES:
        analysis = measured.get(("BenchmarkAnalyzeConfig", size))
        check = measured.get(("BenchmarkCheckConfig", size))
        if analysis is None or check is None or check <= 0:
            # A missing entry is already a failure above; a ratio over absent data would only
            # duplicate it. Do not let check <= 0 silently pass, though.
            if analysis is not None and check is not None:
                failures.append("analyze/check at %s has a non-positive check measurement" % size)
            continue
        ratio = analysis / check
        ratios[size] = ratio
        if ratio > args.require_ratio:
            failures.append(
                "analyze/check at %s is %.2fx, cap %.2fx (a parse-only projection must not cost "
                "more than the full check)" % (size, ratio, args.require_ratio)
            )

    for row in sorted(rows, key=lambda item: (item["benchmark"], item["size"])):
        if row["status"] == "missing":
            print("%-32s %-6s  MISSING (no measurement in the log)" % (row["benchmark"], row["size"]))
            continue
        print(
            "%-32s %-6s  measured %10s ms  threshold %10s ms  %6.2fx  %s"
            % (
                row["benchmark"],
                row["size"],
                format_ms(row["ns_per_op"]),
                format_ms(row["threshold_ns"]),
                row["multiple"],
                row["status"],
            )
        )
    for size in sorted(ratios):
        print(
            "analyze/check at %-6s %.2fx (cap %.2fx, NEW-OB-01 target 1.00x)"
            % (size, ratios[size], args.require_ratio)
        )
    if skipped:
        print("documented skips: " + "; ".join(skipped))

    if args.json_path:
        with open(args.json_path, "w", encoding="utf-8") as handle:
            json.dump(
                {
                    "rows": rows,
                    "ratios": ratios,
                    "failures": failures,
                    "skipped": skipped,
                    "scale": args.scale,
                },
                handle,
                indent=2,
                sort_keys=True,
            )
            handle.write("\n")

    if failures:
        for failure in failures:
            print("FAIL: " + failure, file=sys.stderr)
        return 1
    print("PASS: every budgeted configuration entry point is inside its threshold")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
