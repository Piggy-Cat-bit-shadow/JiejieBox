#!/usr/bin/env python3
"""Self-test for check-analysis-budget.py.

A budget gate that cannot fail is decoration, so this drives the real checker with synthetic
`go test -bench` output and asserts every decision it must make:

  1. every entry inside its threshold                                  -> exit 0
  2. one entry at twice its threshold                                  -> exit 1, names the entry
  3. one budgeted benchmark missing                                   -> exit 1, refuses to pass
  4. thresholds widened by --scale                                    -> exit 0
  5. thresholds tightened by --scale                                  -> exit 1
  6. input that is not benchmark output                               -> exit 2
  7. analyze/check over the NEW-OB-01 cap                             -> exit 1
  8. a measured benchmark with no budget row                          -> exit 2
  9. benchmark output with none of the budgeted entries               -> exit 2

The raw stdout/stderr of every case is printed, so a failing self-test carries the checker's own
explanation rather than only an assertion. No third-party imports, no network, no Go toolchain: the
self-test proves the gate's logic, not the machine's speed. The workflow runs it before the real
measurement, so a broken gate is reported as a gate bug rather than as a performance regression.
"""
import importlib.util
import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
CHECKER = os.path.join(HERE, "check-analysis-budget.py")

SPEC = importlib.util.spec_from_file_location("check_analysis_budget", CHECKER)
BUDGET = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(BUDGET)

BENCH_LINE = "%-40s %5d %16d ns/op\t   1.00 MB/s %12d B/op %10d allocs/op"

failures = []


def write_fixture(directory, name, values, extra_lines=()):
    path = os.path.join(directory, name)
    lines = [
        "goos: linux",
        "goarch: amd64",
        "pkg: github.com/sagernet/sing-box/experimental/libbox",
        "cpu: self-test",
    ]
    for (benchmark, size), ns in sorted(values.items()):
        lines.append(BENCH_LINE % ("%s/%s-8" % (benchmark, size), 3, int(ns), 1024, 11))
    lines.extend(extra_lines)
    lines.append("PASS")
    lines.append("ok  \tgithub.com/sagernet/sing-box/experimental/libbox\t1.000s")
    with open(path, "w", encoding="utf-8") as handle:
        handle.write("\n".join(lines) + "\n")
    return path


def run_checker(*arguments):
    completed = subprocess.run(
        [sys.executable, CHECKER, *arguments],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        universal_newlines=True,
    )
    return completed.returncode, completed.stdout, completed.stderr


def check(name, code, stdout, stderr, want_code, want_stdout=(), want_stderr=()):
    print("=== %s" % name)
    print("exit=%d" % code)
    print("--- stdout ---")
    print(stdout.rstrip())
    print("--- stderr ---")
    print(stderr.rstrip())
    print()
    if code != want_code:
        failures.append("%s: exit %d, want %d" % (name, code, want_code))
        return
    for fragment in want_stdout:
        if fragment not in stdout:
            failures.append("%s: stdout does not contain %r" % (name, fragment))
    for fragment in want_stderr:
        if fragment not in stderr:
            failures.append("%s: stderr does not contain %r" % (name, fragment))


def inside_budget():
    """Every entry at half of its ceiling: unambiguously inside, with room for the ratio cases."""
    return {
        (benchmark, size): budget_ms * 1e6 * 0.5
        for (benchmark, size), budget_ms in BUDGET.BUDGET_MS.items()
    }


SKIP_LINES = [
    "BenchmarkInstantiateConfig",
    "    analysis_bench_test.go:188: no InstantiateConfig entry exists at e61e7dd26",
    "--- SKIP: BenchmarkInstantiateConfig",
]
RATIO_LINE = (
    "BenchmarkCheckAgainstAnalyze-16   \t       3\t 760831567 ns/op\t"
    "         1.780 analyze/check\t         0.5618 check/analyze"
)


def main():
    with tempfile.TemporaryDirectory() as directory:
        good = write_fixture(directory, "in-budget.log", inside_budget(), SKIP_LINES + [RATIO_LINE])
        code, stdout, stderr = run_checker("--bench-log", good)
        check(
            "1. inside every threshold (PASS)",
            code,
            stdout,
            stderr,
            0,
            want_stdout=("PASS: every budgeted", "analyze/check at 36KB"),
            want_stderr=(),
        )

        over_values = inside_budget()
        over_values[("BenchmarkAnalyzeConfig", "1.08MB")] = (
            BUDGET.BUDGET_MS[("BenchmarkAnalyzeConfig", "1.08MB")] * 1e6 * 2
        )
        over = write_fixture(directory, "over-budget.log", over_values, SKIP_LINES + [RATIO_LINE])
        code, stdout, stderr = run_checker("--bench-log", over)
        check(
            "2. one entry at twice its threshold (FAIL, names entry/measured/threshold/multiple)",
            code,
            stdout,
            stderr,
            1,
            want_stderr=(
                "BenchmarkAnalyzeConfig/1.08MB measured",
                "threshold",
                "2.00x over the threshold",
            ),
        )

        missing_values = inside_budget()
        del missing_values[("BenchmarkServiceChangePreview", "1.08MB")]
        missing = write_fixture(
            directory, "missing.log", missing_values, SKIP_LINES + [RATIO_LINE]
        )
        code, stdout, stderr = run_checker("--bench-log", missing)
        check(
            "3. a budgeted benchmark missing (FAIL, no silent pass)",
            code,
            stdout,
            stderr,
            1,
            want_stderr=("BenchmarkServiceChangePreview/1.08MB was not measured",),
        )

        code, stdout, stderr = run_checker(
            "--bench-log", over, "--scale", "10", "--require-ratio", "100"
        )
        check(
            "4. thresholds widened 10x (PASS)",
            code,
            stdout,
            stderr,
            0,
            want_stdout=("PASS: every budgeted",),
        )

        code, stdout, stderr = run_checker("--bench-log", good, "--scale", "0.4")
        check(
            "5. thresholds tightened to 40% (FAIL)",
            code,
            stdout,
            stderr,
            1,
            want_stderr=("measured", "over the threshold"),
        )

        garbage = os.path.join(directory, "garbage.log")
        with open(garbage, "w", encoding="utf-8") as handle:
            handle.write("this is a test log, not benchmark output\n")
        code, stdout, stderr = run_checker("--bench-log", garbage)
        check(
            "6. not benchmark output (FAIL, exit 2)",
            code,
            stdout,
            stderr,
            2,
            want_stderr=("no budgeted `go test -bench` measurement lines",),
        )

        skewed_values = inside_budget()
        # Both entries stay under their absolute ceilings; only the ratio is absurd (20x).
        skewed_values[("BenchmarkAnalyzeConfig", "36KB")] = 200e6
        skewed_values[("BenchmarkCheckConfig", "36KB")] = 10e6
        skewed = write_fixture(directory, "skewed.log", skewed_values, SKIP_LINES + [RATIO_LINE])
        code, stdout, stderr = run_checker("--bench-log", skewed)
        check(
            "7. analyze/check over the NEW-OB-01 cap (FAIL)",
            code,
            stdout,
            stderr,
            1,
            want_stderr=("analyze/check at 36KB is", "cap 3.00x"),
        )

        unbudgeted = write_fixture(
            directory,
            "unbudgeted.log",
            inside_budget(),
            SKIP_LINES + [RATIO_LINE, "BenchmarkFormatConfig/36KB-8   3   1000000 ns/op"],
        )
        code, stdout, stderr = run_checker("--bench-log", unbudgeted)
        check(
            "8. a measured benchmark with no budget row (FAIL, exit 2)",
            code,
            stdout,
            stderr,
            2,
            want_stderr=("no budget row", "BenchmarkFormatConfig/36KB"),
        )

        no_budgeted = write_fixture(
            directory,
            "no-budgeted.log",
            {},
            SKIP_LINES + [RATIO_LINE],
        )
        code, stdout, stderr = run_checker("--bench-log", no_budgeted)
        check(
            "9. benchmark output with no budgeted entry (FAIL, exit 2)",
            code,
            stdout,
            stderr,
            2,
            want_stderr=("no budgeted `go test -bench` measurement lines",),
        )

    if failures:
        for failure in failures:
            print("FAIL: " + failure, file=sys.stderr)
        return 1
    print(
        "PASS: the analysis budget gate passes, fails on over-budget/tightened thresholds, "
        "refuses missing data, and refuses input it cannot account for"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
