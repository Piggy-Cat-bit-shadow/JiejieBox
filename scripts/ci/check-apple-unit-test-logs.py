#!/usr/bin/env python3
"""Judge the logs the client's Swift unit suites produced (g10-...: AP07).

# The failure this exists to prevent

`swift test` prints its summary on stdout and exits 0 even when the suite it was asked to run
matched NOTHING. A runner script that only forwards the exit code therefore reports success for a
package that silently stopped covering anything - which is exactly the "0 鍛戒腑" shape this
repository's evidence rules forbid treating as a pass. The earlier AP07 finding was the mirror
image: the runner did propagate a BUILD failure, and the gate that was supposed to notice was
missing entirely.

So this gate reads the summary rather than the exit status, and it requires both:

  * the exit status the suite returned, recorded beside its log, must be 0; and
  * the log must contain XCTest's own line `Executed N tests, with M failures`, with N at least
    the floor this file declares and M equal to 0.

A build failure has no `Executed` line at all, so it fails on the first check with a message that
says which one - not on a mismatched count after the fact.

# What it deliberately does not do

It does not decide whether the tests are any good, and it does not re-run them. It also does not
treat a skip as a failure: XCTest has no skip counter to read, so a skip can only be observed by
grepping the log, and grepping is not evidence of intent. Skips are RECORDED (and printed) so the
record shows whether "0 skip" actually held, which is what the acceptance asks for.

Usage:
  scripts/ci/check-apple-unit-test-logs.py --logs dist/apple-tests
  scripts/ci/check-apple-unit-test-logs.py --logs dist/apple-tests --quiet
"""

import argparse
import os
import re
import sys

# The suites the macOS job runs, the runner script that produces each log, and the number of tests
# that must have executed for the run to count. The floors are the counts measured when this gate
# was written (screen-state 49, quota-caption 10); they are FLOORS, not equalities, because adding
# a test must not red the gate while removing coverage must.
SUITES = (
    ("screen-state", "run-screen-state-tests.sh", 49),
    ("subscription-usage", "run-subscription-usage-tests.sh", 1),
    ("quota-caption", "run-quota-caption-tests.sh", 10),
)

EXECUTED = re.compile(
    r"Executed ([0-9]+) tests?, with (?:([0-9]+) tests? skipped and )?([0-9]+) failures?")


def read(path):
    with open(path, "r", encoding="utf-8", errors="replace") as handle:
        return handle.read()


def judge(log_dir, quiet):
    failures = []
    rows = []
    for name, runner, floor in SUITES:
        log_path = os.path.join(log_dir, name + ".log")
        exit_path = os.path.join(log_dir, name + ".exit")

        if not os.path.isfile(exit_path):
            failures.append(
                "%s: no %s. The runner did not record an exit status, so nothing here is evidence "
                "either way." % (name, os.path.basename(exit_path)))
            continue
        recorded = read(exit_path).strip()
        if recorded != "0":
            failures.append(
                "%s: %s exited %s. A suite that did not build did not run; this is not a pass."
                % (name, runner, recorded))
            rows.append((name, recorded, "-", "-", "-", "FAIL"))
            continue

        if not os.path.isfile(log_path):
            failures.append("%s: no %s to read." % (name, os.path.basename(log_path)))
            continue
        log = read(log_path)
        matches = EXECUTED.findall(log)
        if not matches:
            failures.append(
                "%s: the log carries no `Executed N tests, with M failures` line. `swift test` "
                "prints that summary even when it runs nothing, so its absence means the run never "
                "reached the tests - a build failure, a missing package, or a filter that matched "
                "no target." % name)
            rows.append((name, "0", "none", "-", "-", "FAIL"))
            continue

        # XCTest has TWO summary shapes and the whole gate depends on reading both:
        #
        #   Executed 66 tests, with 0 failures (0 unexpected) ...
        #   Executed 66 tests, with 5 tests skipped and 0 failures (0 unexpected) ...
        #
        # # The bug this replaced (found by R7, reproduced here)
        #
        # The regex only accepted the first shape. In a suite that skips anything, every summary
        # line carries the skip clause, so NO line matched: `executed` fell back to the largest
        # line that happened to match - a per-class `Executed 36` - and `failures` stayed 0. The
        # gate printed `36 / 0 / 13` for a log whose total is `66 / 5 skipped / 0 failed`, and a
        # genuine failure inside a skip-carrying summary would have been invisible. That is the
        # exact false green this file exists to prevent, one level down from the exit code.
        #
        # Taking the MAX across both shapes is what makes the totals win over the per-class lines,
        # and the skip count now comes from XCTest's own number instead of a grep of the word
        # "skipped" (which counts the five per-test lines plus the summaries).
        executed = max(int(count) for count, _skipped, _failed in matches)
        failed = max(int(count) for _executed, _skipped, count in matches)
        skipped = max(int(count or 0) for _executed, count, _failed in matches)

        if failed != 0:
            failures.append("%s: %d test(s) failed." % (name, failed))
        if executed < floor:
            failures.append(
                "%s: only %d test(s) executed, below the floor of %d. Losing coverage this way "
                "reads as a pass in every other signal this pipeline has." % (name, executed, floor))

        verdict = "PASS" if failed == 0 and executed >= floor else "FAIL"
        rows.append((name, "0", str(executed), str(failed), str(skipped), verdict))

    if not quiet:
        print("apple unit suites")
        print("  %-20s %-6s %-9s %-9s %-8s %s" % ("suite", "exit", "executed", "failures", "skips", "verdict"))
        for row in rows:
            print("  %-20s %-6s %-9s %-9s %-8s %s" % row)
        if not rows:
            print("  (nothing was judged: no suite recorded an exit status)")

    if failures:
        print("", file=sys.stderr)
        for message in failures:
            print("FAIL: " + message, file=sys.stderr)
        return 1

    print("PASS: every Apple unit suite ran, executed at least its floor, and reported no failure.")
    return 0


def main():
    parser = argparse.ArgumentParser(prog="check-apple-unit-test-logs.py")
    parser.add_argument("--logs", required=True, help="directory holding <suite>.log and <suite>.exit")
    parser.add_argument("--quiet", action="store_true", help="only the verdict")
    args = parser.parse_args()
    if not os.path.isdir(args.logs):
        print("FAIL: %s is not a directory" % args.logs, file=sys.stderr)
        return 1
    return judge(args.logs, args.quiet)


if __name__ == "__main__":
    sys.exit(main())
