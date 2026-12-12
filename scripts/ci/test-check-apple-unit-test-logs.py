#!/usr/bin/env python3
"""Behavioural tests for scripts/ci/check-apple-unit-test-logs.py (AP07).

Every case is a synthetic log directory, because the gate's whole job is to judge records and the
records are the only thing it reads. Each case changes exactly ONE fact and asserts the verdict
flips, so a future edit that turns the gate into an exit-code check - the shape it exists to
replace - fails here instead of passing silently in CI.

Usage: scripts/ci/test-check-apple-unit-test-logs.py
"""

import os
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
TOOL = os.path.join(HERE, "check-apple-unit-test-logs.py")
PYTHON = sys.executable or "python3"

PASSED = 0
FAILED = 0

GOOD_SUMMARY = "Test Suite 'All tests' passed at 2026-12-11 12:00:00.000\n\t Executed %d tests, with %d failures (0 unexpected) in 1.234 (1.234) seconds\n"
#: The OTHER summary XCTest prints, and the one R7 caught this gate mis-reading.
SKIP_SUMMARY = ("Test Suite 'All tests' passed at 2026-12-11 12:00:00.000\n"
                "\t Executed %d tests, with %d tests skipped and %d failures (0 unexpected) in 1.234 (1.234) seconds\n")
BUILD_FAILURE = "error: no such module 'Foundation'\n** BUILD FAILED **\n"


def check(name, condition, detail=""):
    global PASSED, FAILED
    if condition:
        PASSED += 1
        print("PASS  %s" % name)
    else:
        FAILED += 1
        print("FAIL  %s%s" % (name, (": " + detail) if detail else ""))


def write_case(directory, logs, exits):
    """logs/exits map suite name -> content; a missing entry simply writes no file."""
    for name, content in logs.items():
        with open(os.path.join(directory, name + ".log"), "w", encoding="utf-8") as handle:
            handle.write(content)
    for name, content in exits.items():
        with open(os.path.join(directory, name + ".exit"), "w", encoding="utf-8") as handle:
            handle.write(content + "\n")


def run(directory, quiet=True):
    command = [PYTHON, TOOL, "--logs", directory]
    if quiet:
        command.append("--quiet")
    result = subprocess.run(command, capture_output=True, text=True)
    return result.returncode, result.stdout + result.stderr


def green(directory, screen=49, subscription=31, quota=10):
    write_case(
        directory,
        {"screen-state": GOOD_SUMMARY % (screen, 0),
         "subscription-usage": GOOD_SUMMARY % (subscription, 0),
         "quota-caption": GOOD_SUMMARY % (quota, 0)},
        {"screen-state": "0", "subscription-usage": "0", "quota-caption": "0"},
    )


def case(name, mutate, expect_message):
    with tempfile.TemporaryDirectory() as directory:
        green(directory)
        mutate(directory)
        code, output = run(directory)
    check(name, code != 0 and expect_message in output, output.strip()[-400:])


def main():
    # 0. The baseline this gate must accept at all; without it every failure case below would pass
    #    for the wrong reason.
    with tempfile.TemporaryDirectory() as directory:
        green(directory)
        code, output = run(directory)
    check("three green suites pass", code == 0, output.strip()[-400:])

    # 1. A suite that did not build. This is the shape the earlier "false green" finding described,
    #    and the message must name the exit status rather than a missing count.
    def build_failure(directory):
        write_case(directory, {"quota-caption": BUILD_FAILURE}, {"quota-caption": "65"})
    case("a build failure fails the gate", build_failure, "did not build")

    # 2. `swift test` exiting 0 having executed nothing. Exit code alone says pass; the summary says
    #    0 tests. This is the single most important case in the file.
    def zero_executed(directory):
        write_case(directory, {"screen-state": GOOD_SUMMARY % (0, 0), "quota-caption": GOOD_SUMMARY % (0, 0)},
                   {"screen-state": "0", "quota-caption": "0"})
    case("zero executed tests fails the gate", zero_executed, "below the floor")

    # 3. Failures inside a passing build.
    def failures(directory):
        write_case(directory, {"quota-caption": GOOD_SUMMARY % (10, 2)}, {"quota-caption": "0"})
    case("a failing test fails the gate", failures, "test(s) failed")

    # 4. Exit 0 with no summary line at all: no proof the tests were reached.
    def no_summary(directory):
        write_case(directory, {"subscription-usage": "swift-build: Compiling HakoSubscriptionUsage\n"},
                   {"subscription-usage": "0"})
    case("a log without an Executed line fails the gate", no_summary, "no `Executed N tests")

    # 5. A missing exit record is not silently a pass.
    def no_exit(directory):
        os.unlink(os.path.join(directory, "screen-state.exit"))
    case("a missing exit record fails the gate", no_exit, "no screen-state.exit")

    # 6. Coverage that shrank but is still non-zero: 12 executed against a floor of 49.
    def shrunk(directory):
        write_case(directory, {"screen-state": GOOD_SUMMARY % (12, 0)}, {"screen-state": "0"})
    case("coverage below the floor fails the gate", shrunk, "below the floor of 49")

    # 7. Skips are recorded, not fatal: XCTest has no skip counter, so a skipped test still reports
    #    a full executed count and must not red the gate.
    with tempfile.TemporaryDirectory() as directory:
        green(directory)
        write_case(directory,
                   {"screen-state": GOOD_SUMMARY % (49, 0) + "Test Case '-[ScreenStateTests testSkipped]' skipped (0.001 seconds).\n"},
                   {"screen-state": "0"})
        code, output = run(directory)
    check("a recorded skip does not fail the gate", code == 0, output.strip()[-400:])

    # 8. R7's finding, in the form it arrived. A suite that skips anything prints EVERY summary with
    #    the skip clause, so a regex that only knows the plain shape matches no line at all: the
    #    executed count fell back to a per-class line and the failure count stayed 0. These two cases
    #    pin both halves - the shape is read, and a failure inside it is still a failure.
    with tempfile.TemporaryDirectory() as directory:
        green(directory)
        write_case(directory, {"subscription-usage": SKIP_SUMMARY % (66, 5, 0)},
                   {"subscription-usage": "0"})
        code, output = run(directory)
    check("a skip-carrying summary with no failures passes", code == 0, output.strip()[-400:])

    def skip_failure(directory):
        write_case(directory, {"subscription-usage": SKIP_SUMMARY % (66, 5, 2)},
                   {"subscription-usage": "0"})
    case("a skip-carrying summary WITH failures fails the gate", skip_failure, "test(s) failed")

    # 9. The count must be XCTest's own, not a grep of the word "skipped": the real log has five
    #    per-test skip lines plus three summary lines carrying the clause, and the gate reported 13.
    with tempfile.TemporaryDirectory() as directory:
        green(directory)
        log_text = "".join("Test Case '-[X test%d]' skipped (0.001 seconds).\n" % index
                           for index in range(5)) + SKIP_SUMMARY % (66, 5, 0)
        write_case(directory, {"subscription-usage": log_text}, {"subscription-usage": "0"})
        code, output = run(directory, quiet=False)
    check("the skip count is XCTest's number, not the word count",
          code == 0 and " 5 " in output, output.strip()[-400:])

    print()
    print("%d passed, %d failed" % (PASSED, FAILED))
    return 0 if FAILED == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
