#!/usr/bin/env bash
#
# run-pinned-module-tests.sh - execute a test that lives in a DEPENDENCY module, at the revision
# this tree actually resolves.
#
# ---------------------------------------------------------------------------------------------
# Why this exists
# ---------------------------------------------------------------------------------------------
# The release gate runs the ROOT module's tests. A fix that ships inside a replaced dependency is
# therefore executed by nothing: `verify.yml` runs `./protocol/mieru/...`, which imports the module
# but never runs its tests. The root-side observation of the mieru underlay-close defect is
# probabilistic - `protocol/mieru/cancel_budget_e2e_test.go` passed 100/100 against a source that
# provably still had the defect on windows/amd64 - so the only deterministic guard for it is
# `pkg/protocol/underlay_close_unblock_test.go` INSIDE the dependency. This script is that
# executor.
#
# ---------------------------------------------------------------------------------------------
# What it deliberately does not do
# ---------------------------------------------------------------------------------------------
#   * It does not name a path. The directory comes from `go list -m -f '{{.Dir}}'`, i.e. from the
#     resolution the build itself uses, so a moved pin is tested at its new revision and a pin that
#     is not downloaded fails instead of silently testing a stale local checkout.
#   * It does not run the test inside GOMODCACHE. The module cache is read-only (Go refuses
#     overlays beneath it, and a test that writes next to its own source would poison the cache
#     for every other job on the machine), so the module is copied to a temp dir first.
#   * It does not treat "no output" as success. `go test -run <pattern>` exits 0 and prints
#     "[no tests to run]" when the pattern matches nothing, which is the same shape as the
#     check-libbox-abi.sh failure this round: a gate that returns success without judging. Every
#     run must show at least one `=== RUN   Test` line, or this script exits 6.
#   * It does not inherit the caller's `-mod` mode. `-mod=readonly` is passed explicitly on every
#     `go` invocation: a command-line flag wins over GOFLAGS, so a machine or job that exports
#     GOFLAGS=-mod=mod does not (a) break module resolution under `GOWORK` (Go rejects -mod=mod in
#     workspace mode) and (b) silently rewrite the copied go.mod instead of failing on an
#     incomplete go.sum. Build tags in GOFLAGS are left alone - they are not replaced.
#   * It does not run the copy inside the caller's workspace. Resolution deliberately inherits
#     GOWORK - that is how the resolver follows the same environment the build uses, and it is what
#     lets a workspace replace a dependency with another directory (used to prove this gate has
#     teeth) - but the copied module is a STANDALONE module, so `go test` runs with GOWORK=off.
#     Inheriting it makes every test fail with "not one of the workspace modules" for a module that
#     is not in the workspace, which reads like a code failure and is not.
#
# ---------------------------------------------------------------------------------------------
# Exit codes
# ---------------------------------------------------------------------------------------------
#   0  the test ran and passed
#   2  usage / missing prerequisite (git or go not on PATH)
#   3  the module did not resolve to a directory (not downloaded, or replaced by a directory path)
#   4  the temp copy could not be made
#   5  the test ran and failed
#   6  the test did not run at all (pattern matched nothing, or the package has no tests) - NOT a pass
#
# ---------------------------------------------------------------------------------------------
# Usage
# ---------------------------------------------------------------------------------------------
#   bash scripts/ci/run-pinned-module-tests.sh \
#       --module github.com/enfein/mieru/v3 \
#       --package ./pkg/protocol \
#       --run '^(TestStreamUnderlayCloseClosesTheSocketWhileTheReaderIsBlocked|TestStreamUnderlayCloseCannotBeOutrunByARearmedDeadline)$' \
#       --timeout 5m
#
#   bash scripts/ci/run-pinned-module-tests.sh --self-test
#
# `--self-test` proves the no-tests-ran guard works: it runs the same machinery with a pattern that
# cannot match and requires exit 6. A guard that returns 0 there is the defect it exists to catch,
# so the self-test fails if that happens.
#
# The script is invoked as `bash <path>` from CI rather than `<path>` so it does not depend on the
# executable bit, which a Windows checkout does not carry.
#
# ADD THIS FILE WITH THE EXECUTABLE BIT:
#
#   git add --chmod=+x scripts/ci/run-pinned-module-tests.sh
#
# `scripts/ci/check-release-workflows.py` fails a RELEASE gate on any tracked `scripts/ci/*.sh`
# whose INDEX mode is not 100755, and it reads the index rather than the filesystem on purpose
# ("what CI checks out is the index mode"). On a Windows checkout `core.filemode=false`, so a
# plain `git add` records 100644 and the gate fails later, in release-contract-verify, for a reason
# that has nothing to do with this script's behaviour.

set -u -o pipefail

readonly EXIT_USAGE=2
readonly EXIT_RESOLVE=3
readonly EXIT_COPY=4
readonly EXIT_TEST=5
readonly EXIT_NO_TEST=6

MODULE=''
PACKAGE=''
RUN_PATTERN=''
TIMEOUT='10m'
TAGS=''
REPO_ROOT=''
KEEP=0
SELF_TEST=0

usage() {
    cat >&2 <<'EOF'
usage: run-pinned-module-tests.sh --module <path> --package <./pkg> --run <regexp>
                                  [--timeout 10m] [--tags <build tags>]
                                  [--repo-root <dir>] [--keep]
       run-pinned-module-tests.sh --self-test
EOF
    exit "$EXIT_USAGE"
}

while [ $# -gt 0 ]; do
    case "$1" in
        --module)    [ $# -ge 2 ] || usage; MODULE="$2"; shift 2 ;;
        --package)   [ $# -ge 2 ] || usage; PACKAGE="$2"; shift 2 ;;
        --run)       [ $# -ge 2 ] || usage; RUN_PATTERN="$2"; shift 2 ;;
        --timeout)   [ $# -ge 2 ] || usage; TIMEOUT="$2"; shift 2 ;;
        --tags)      [ $# -ge 2 ] || usage; TAGS="$2"; shift 2 ;;
        --repo-root) [ $# -ge 2 ] || usage; REPO_ROOT="$2"; shift 2 ;;
        --keep)      KEEP=1; shift ;;
        --self-test) SELF_TEST=1; shift ;;
        -h|--help)   usage ;;
        *)           echo "run-pinned-module-tests: unknown argument '$1'" >&2; usage ;;
    esac
done

require_tools() {
    if ! command -v git >/dev/null 2>&1; then
        echo "run-pinned-module-tests: FATAL: git is not on PATH (cannot locate the module root)" >&2
        return "$EXIT_USAGE"
    fi
    if ! command -v go >/dev/null 2>&1; then
        echo "run-pinned-module-tests: FATAL: go is not on PATH" >&2
        return "$EXIT_USAGE"
    fi
    if ! command -v mktemp >/dev/null 2>&1; then
        echo "run-pinned-module-tests: FATAL: mktemp is not on PATH" >&2
        return "$EXIT_USAGE"
    fi
    return 0
}

# resolve_repo_root prints the directory the module resolution must be asked from.
resolve_repo_root() {
    if [ -n "$REPO_ROOT" ]; then
        printf '%s\n' "$REPO_ROOT"
        return 0
    fi
    local root
    if ! root="$(git rev-parse --show-toplevel 2>/dev/null)"; then
        echo "run-pinned-module-tests: FATAL: not inside a git work tree, and --repo-root was not given" >&2
        return "$EXIT_RESOLVE"
    fi
    printf '%s\n' "$root"
}

# run_once is the whole body, factored out so --self-test can drive it with a pattern that cannot
# match and observe the exit code instead of exiting from inside.
#
# arguments: <module> <package> <run pattern> <timeout> <tags> <repo root>
run_once() {
    local module="$1" package="$2" pattern="$3" timeout="$4" tags="$5" repo_root="$6"

    local described dir
    if ! described="$(cd "$repo_root" && go list -mod=readonly -m -f '{{.Path}} {{.Version}}{{with .Replace}} => {{.Path}} {{.Version}}{{end}}' "$module" 2>&1)"; then
        echo "run-pinned-module-tests: FATAL: cannot resolve module $module from $repo_root:" >&2
        printf '%s\n' "$described" >&2
        return "$EXIT_RESOLVE"
    fi
    if ! dir="$(cd "$repo_root" && go list -mod=readonly -m -f '{{.Dir}}' "$module" 2>&1)"; then
        echo "run-pinned-module-tests: FATAL: cannot locate the directory of $module:" >&2
        printf '%s\n' "$dir" >&2
        return "$EXIT_RESOLVE"
    fi
    dir="${dir%$'\r'}"
    if [ -z "$dir" ] || [ ! -d "$dir" ] || [ ! -f "$dir/go.mod" ]; then
        # A cold module cache: resolve once more after an explicit download. This is the only
        # network call this script can make, and it is made only when the artifact is missing -
        # the steady state (every job that already built the root module) touches no network.
        echo "run-pinned-module-tests: $module is not in the module cache ('$dir'); downloading it once" >&2
        if ! ( cd "$repo_root" && go mod download "$module" ) >&2; then
            echo "run-pinned-module-tests: FATAL: 'go mod download $module' failed; the pin cannot be tested" >&2
            return "$EXIT_RESOLVE"
        fi
        if ! dir="$(cd "$repo_root" && go list -mod=readonly -m -f '{{.Dir}}' "$module" 2>&1)"; then
            echo "run-pinned-module-tests: FATAL: cannot locate the directory of $module after download:" >&2
            printf '%s\n' "$dir" >&2
            return "$EXIT_RESOLVE"
        fi
        dir="${dir%$'\r'}"
    fi
    if [ -z "$dir" ] || [ ! -d "$dir" ] || [ ! -f "$dir/go.mod" ]; then
        # A replaced module with no version (a local path replacement) resolves to an empty Dir in
        # some Go versions; either way this is "the pin is not a downloaded artifact", not a pass.
        echo "run-pinned-module-tests: FATAL: $module resolved to '$dir', which is not a module directory" >&2
        return "$EXIT_RESOLVE"
    fi

    local want_path got_path
    want_path="$module"
    if ! got_path="$(sed -n 's/^module[[:space:]]\{1,\}//p' "$dir/go.mod" | head -n 1 | tr -d '\r')"; then
        got_path=''
    fi
    if [ -n "$got_path" ] && [ "$got_path" != "$want_path" ]; then
        echo "run-pinned-module-tests: FATAL: $dir/go.mod declares module '$got_path', expected '$want_path'" >&2
        return "$EXIT_RESOLVE"
    fi

    local work log copy status ran failed
    if ! work="$(mktemp -d 2>/dev/null)"; then
        echo "run-pinned-module-tests: FATAL: mktemp failed" >&2
        return "$EXIT_COPY"
    fi
    log="$work/go-test.log"
    copy="$work/module"

    # Copy, do not run in place: the cache is read-only and shared.
    if ! cp -R "$dir" "$copy" 2>"$work/cp.err"; then
        echo "run-pinned-module-tests: FATAL: cannot copy $dir to $work:" >&2
        cat "$work/cp.err" >&2
        [ "$KEEP" = 1 ] && echo "  kept: $work" >&2
        return "$EXIT_COPY"
    fi
    # Module cache files are 0444; a test binary or a coverage file must be able to be written.
    chmod -R u+w "$copy" 2>/dev/null || true

    echo "run-pinned-module-tests: module=$module resolved=$described"
    echo "run-pinned-module-tests: dir=$dir (copied to $copy)"
    echo "run-pinned-module-tests: package=$package run=$pattern timeout=$timeout tags=${tags:-none}"

    local -a args
    args=(-mod=readonly -count=1 "-timeout" "$timeout" "-run" "$pattern" -v)
    if [ -n "$tags" ]; then
        args+=(-tags "$tags")
    fi
    # GOWORK=off for the RUN, not for the resolution: the copy is a standalone module, so the
    # caller's workspace must not claim it (see the header).
    ( cd "$copy" && GOWORK=off go test "${args[@]}" "$package" ) >"$log" 2>&1
    status=$?

    cat "$log"

    ran="$(grep -cE '^=== RUN   Test' "$log" 2>/dev/null || true)"
    failed="$(grep -cE '^--- FAIL' "$log" 2>/dev/null || true)"
    ran="${ran:-0}"
    failed="${failed:-0}"

    if [ "$status" -ne 0 ]; then
        echo "run-pinned-module-tests: FAIL: go test exited $status (failures=$failed, tests-run=$ran)" >&2
        [ "$KEEP" = 1 ] && echo "  kept: $work" >&2
        return "$EXIT_TEST"
    fi
    if [ "$ran" -eq 0 ]; then
        # The silent-pass shape: go test is happy, nothing was judged.
        echo "run-pinned-module-tests: FATAL: no test executed (pattern matched nothing in $package)." >&2
        echo "  This is NOT a pass: the gate would report success without running the fix's guard." >&2
        [ "$KEEP" = 1 ] && echo "  kept: $work" >&2
        return "$EXIT_NO_TEST"
    fi

    echo "run-pinned-module-tests: PASS module=$module tests-run=$ran failures=0"
    if [ "$KEEP" = 1 ]; then
        echo "run-pinned-module-tests: kept $work"
    else
        rm -rf "$work"
    fi
    return 0
}

if [ "$SELF_TEST" = 1 ]; then
    require_tools || exit $?
    repo_root="$(resolve_repo_root)" || exit $?
    module="${MODULE:-github.com/enfein/mieru/v3}"
    package="${PACKAGE:-./pkg/protocol}"
    echo "run-pinned-module-tests: self-test - a pattern that matches nothing MUST exit $EXIT_NO_TEST"
    run_once "$module" "$package" '^TestThisPatternMustMatchNothingAtAll$' '2m' '' "$repo_root"
    code=$?
    if [ "$code" -eq "$EXIT_NO_TEST" ]; then
        echo "run-pinned-module-tests: SELF-TEST PASS (the no-tests-ran guard fired with exit $code)"
        exit 0
    fi
    echo "run-pinned-module-tests: SELF-TEST FAIL: expected exit $EXIT_NO_TEST, got $code." >&2
    echo "  A gate whose negative control passes is not a gate." >&2
    exit 1
fi

[ -n "$MODULE" ] || { echo "run-pinned-module-tests: --module is required" >&2; usage; }
[ -n "$PACKAGE" ] || { echo "run-pinned-module-tests: --package is required" >&2; usage; }
[ -n "$RUN_PATTERN" ] || { echo "run-pinned-module-tests: --run is required" >&2; usage; }

require_tools || exit $?
repo_root="$(resolve_repo_root)" || exit $?
run_once "$MODULE" "$PACKAGE" "$RUN_PATTERN" "$TIMEOUT" "$TAGS" "$repo_root"
exit $?
