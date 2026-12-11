#!/usr/bin/env bash
# Runs the Apple client's Swift unit suites and judges what they produced (AP07).
#
# Usage:
#   apple-unit-tests.sh [--client-dir DIR] [--log-dir DIR]
#
# # What this adds over the three run-*-tests.sh scripts
#
# Those scripts are correct about the thing they were fixed for: `set -euo pipefail` plus
# `exec swift test` propagates a BUILD failure as a non-zero exit. What no script did was run them
# anywhere: there was no workflow entry at all, so the suites only ever ran on a developer's Mac.
#
# The assertion half is also not the exit code. `swift test` exits 0 having executed NOTHING when
# its filter matches no target, and "0 命中" is not a pass under this repository's evidence rules.
# scripts/ci/check-apple-unit-test-logs.py reads XCTest's own summary and requires the executed
# count to reach a floor, which is the part an exit status cannot answer.
#
# # Why a throwaway copy
#
# The suites call `scripts/link-test-sources.sh`, which writes symlinks into the client tree. The
# self-hosted runner keeps one workspace between runs and the parent's `git clean` does not recurse
# into the submodule, so running them in place would leave clients/apple dirty for the next job.
# `run-tunnel-takeover-tests.sh` already runs in a copy for exactly this reason and this follows it.
#
# # The gate is keyed on the SUITES, not on the scripts
#
# A client pinned before a suite existed has nothing to run and this step must not pretend
# otherwise: a missing runner script fails here, with a message that says the pin predates it,
# instead of the step quietly doing nothing. Removing a suite therefore cannot make this green.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

client="${APPLE_CLIENT_DIR:-clients/apple}"
log_dir="${APPLE_UNIT_TEST_LOG_DIR:-dist/apple-tests}"

while [ $# -gt 0 ]; do
  case "$1" in
    --client-dir) client="$2"; shift 2 ;;
    --log-dir) log_dir="$2"; shift 2 ;;
    *) echo "apple-unit-tests.sh: unknown argument: $1" >&2; exit 2 ;;
  esac
done

if [ ! -d "$client" ]; then
  echo "FAIL: $client is not a directory. The Apple source was not checked out, so the suites cannot" >&2
  echo "      have run; an empty result here is not a pass." >&2
  exit 1
fi

suites=(
  "screen-state:run-screen-state-tests.sh"
  "subscription-usage:run-subscription-usage-tests.sh"
  "quota-caption:run-quota-caption-tests.sh"
)

for entry in "${suites[@]}"; do
  name="${entry%%:*}"
  script="${entry##*:}"
  if [ ! -x "$client/scripts/$script" ]; then
    echo "FAIL: the client at $client has no executable scripts/$script (suite $name)." >&2
    echo "      Either this pin predates the suite or the runner was removed; both mean the suite" >&2
    echo "      did not run, and AP07 requires all three." >&2
    exit 1
  fi
done

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# The copy keeps the client's own scripts, sources and committed symlinks, which is what makes the
# linked test package compile the files that ship rather than a copy of them.
cp -R "$client" "$work/apple"

mkdir -p "$log_dir"
# A stale log from a previous run must not be read as this run's result: the gate keys on the pair
# (log, exit), and a leftover pair would let a suite that never ran look done.
rm -f "$log_dir"/*.log "$log_dir"/*.exit

overall=0
for entry in "${suites[@]}"; do
  name="${entry%%:*}"
  script="${entry##*:}"
  echo "=== $name ($script)"
  set +e
  "$work/apple/scripts/$script" >"$log_dir/$name.log" 2>&1
  status=$?
  set -e
  printf '%s\n' "$status" > "$log_dir/$name.exit"
  echo "  exit=$status  log=$log_dir/$name.log"
  if [ "$status" -ne 0 ]; then
    echo "  the suite did not succeed; its last lines:" >&2
    tail -40 "$log_dir/$name.log" >&2 || true
    overall=1
  fi
done

python3 scripts/ci/check-apple-unit-test-logs.py --logs "$log_dir" || overall=1

if [ "$overall" -ne 0 ]; then
  echo "apple-unit-tests: FAIL (logs kept in $log_dir)" >&2
  exit 1
fi
echo "apple-unit-tests: PASS (logs in $log_dir)"
