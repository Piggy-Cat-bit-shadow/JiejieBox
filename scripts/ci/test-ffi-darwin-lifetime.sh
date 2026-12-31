#!/usr/bin/env bash
# Darwin-only A/B lifetime probe for the real generated SwiftPM DispatchProbe package.
#
# What it does, once per official sing-ffi version:
#   1. verifies the official module's zip/GoMod sums with `go mod download -json`;
#   2. runs the official generator (`go run .../cmd/sing-ffi@<version> build ...`)
#      over the fixture in testdata/ffi-darwin-lifetime for the host macOS arch,
#      producing a real SwiftPM package with an XCFramework and generated Swift;
#   3. builds and runs the Swift harness (fixture consumer) against that package.
#
# The harness keeps the original NSError trigger:
#   NSError(domain: "probe", code: 1,
#           userInfo: [NSLocalizedDescriptionKey: "Not implemented",
#                      "TrackedBox": TrackedBox()])
# and enters the generated Swift call -> Go Call -> synchronous _dispatch ->
# _Input.fail -> error bytes -> _check round trip. Every measured call checks the
# error text "Not implemented". Success bytes, plain Swift error, cancellation and
# deadline are checked once before warmup.
#
# It also exercises the same generated callback bridge from a real Go worker
# goroutine (`callFromWorker`, started by CallFromWorker in dispatchprobe.go):
# success/NSError semantics plus an independent small NSError lifetime loop whose
# TrackedBox must deinit inside the call on beta8. This is separate from the
# Swift-initiated synchronous measurement.
#
# The pre-registered discriminating experiment is the default: 30000 warmup,
# 120000 measured calls at 250-call spacing (480 preallocated dense samples,
# printed only after the single outer pool drains). The unchanged least-squares
# thresholds (0.05 blocks/call, 16 B/call) gate the dense overall slope and the
# corrected descending-state cycle peak/trough slopes; a derived 1000-call
# coarse subsample (every 4th dense sample) is printed and computed only for
# comparison. deinit/worker criteria are unchanged; no purge or early drain.
#
# beta8 (fix) must exit 0: NSError text/bytes unchanged, TrackedBox deinit delta
# covers the measured calls, dense overall/peak/trough curve checks pass, and the
# Go worker NSError loop deinits promptly.
# beta7 (baseline) must exit 2: semantics still pass, but TrackedBox objects stay
# alive inside the single outer probe pool, live malloc use grows, the dense
# curve fails and the worker lifetime loop fails. This script treats beta7's
# non-zero exit as success ONLY when those markers and positive growth /
# sustained-live values are all present; a beta7 pass or an unrelated failure is
# a script failure.
#
# After the main A/B probe, the official beta8 Darwin-only TestSwiftPackage from
# the untouched module cache is run in a temporary writable copy. It generates
# the Catalog fixture and runs its real SwiftPM consumer (await callbacks,
# cancellation, store/resolver lifetime and callback release). This is a real
# generated async gate, not a source grep or a Windows shim.
#
# Not run on Windows/Linux: it requires macOS, Xcode (xcrun/xcodebuild) and Swift.
# No Xcode project, signing identity, device, push, dispatch or release is used.
#
# Environment overrides:
#   FFI_DARWIN_OUT             artifact/log dir (default <repo>/build/ffi-darwin-lifetime)
#   FFI_DARWIN_WARMUP          warmup NSError calls (default 30000)
#   FFI_DARWIN_ITERATIONS      measured NSError calls (default 120000)
#   FFI_DARWIN_BATCHES         measured dense batches/samples (default 480)
#   FFI_DARWIN_WORKER_CALLS    Go worker-goroutine NSError lifetime calls (default 2000)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
FIXTURE="$ROOT/scripts/ci/testdata/ffi-darwin-lifetime"
OUT="${FFI_DARWIN_OUT:-$ROOT/build/ffi-darwin-lifetime}"
WARMUP="${FFI_DARWIN_WARMUP:-30000}"
ITERATIONS="${FFI_DARWIN_ITERATIONS:-120000}"
BATCHES="${FFI_DARWIN_BATCHES:-480}"
WORKER_CALLS="${FFI_DARWIN_WORKER_CALLS:-2000}"

BETA7_SUM='h1:qcwF39YiijtvslnHBylCHoFuiVrH/9jx+8/lavTfn4U='
BETA8_SUM='h1:bN/TDh7gG0dGpPyV4qVhSKGEkHY+gYvYNSnVFHjAxgk='
MOD_SUM='h1:VBhmK+uGF8gCrDmiBNoyfKcP3GmRuXTOFsl8Coxumxk='

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

[ "$(uname -s)" = "Darwin" ] || fail "this probe requires macOS (uname -s=$(uname -s)); it is not a Windows/Linux test"
for tool in go swift xcrun xcodebuild; do
  command -v "$tool" >/dev/null 2>&1 || fail "required tool is not on PATH: $tool"
done
case "$WARMUP$ITERATIONS$BATCHES$WORKER_CALLS" in
  ''|*[!0-9]*) fail "FFI_DARWIN_WARMUP, FFI_DARWIN_ITERATIONS, FFI_DARWIN_BATCHES and FFI_DARWIN_WORKER_CALLS must be non-negative integers" ;;
esac
[ "$ITERATIONS" -gt 0 ] || fail "FFI_DARWIN_ITERATIONS must be positive"
[ "$BATCHES" -ge 2 ] || fail "FFI_DARWIN_BATCHES must be at least 2 so the curve guard can compare halves"
[ $((ITERATIONS % BATCHES)) -eq 0 ] || fail "FFI_DARWIN_ITERATIONS must be divisible by FFI_DARWIN_BATCHES"

arch="$(go env GOARCH)"
case "$arch" in
  arm64|amd64) ;;
  *) fail "unsupported host macOS GOARCH for the probe: $arch" ;;
esac

mkdir -p "$OUT"
work="$(mktemp -d "${TMPDIR:-/tmp}/ffi-darwin-lifetime.XXXXXX")"
trap 'rm -rf "$work"' EXIT

{
  echo "== host: $(uname -a)"
  echo "== host arch: $(uname -m) (go GOARCH=$arch, target=macos/$arch)"
  echo "== swift: $(swift --version 2>&1 | tr '\n' ' ')"
  echo "== go: $(go version)"
  echo "== warmup=$WARMUP measured=$ITERATIONS batches=$BATCHES calls_per_sample=$((ITERATIONS / BATCHES)) worker_lifetime=$WORKER_CALLS"
  echo "== fixture: $FIXTURE"
} | tee "$OUT/environment.log"

run_version() {
  local label="$1"
  local version="$2"
  local sum="$3"
  local base="$work/$label"
  local gen_log="$OUT/$label-generator.log"
  local probe_log="$OUT/$label-probe.log"

  mkdir -p "$base/provenance"
  cp -R "$FIXTURE" "$base/fixture"

  # The versioned module sums pin the exact official tags reviewed in ffi-lane.
  {
    echo "== official generator github.com/sagernet/sing-ffi@$version"
    (
      cd "$base/provenance"
      GO111MODULE=on GOWORK=off go mod init ffi-darwin-lifetime-provenance >/dev/null 2>&1 || true
      GOWORK=off go mod download -json "github.com/sagernet/sing-ffi@$version"
    )
  } > "$gen_log" 2>&1
  grep -Fq "\"Version\": \"$version\"" "$gen_log" || fail "$label provenance: go mod download did not report $version"
  grep -Fq "\"Sum\": \"$sum\"" "$gen_log" || fail "$label provenance: zip sum differs from the reviewed official $version sum"
  grep -Fq "\"GoModSum\": \"$MOD_SUM\"" "$gen_log" || fail "$label provenance: go.mod sum differs from the reviewed official $version sum"

  {
    echo "== generating and building DispatchProbe with official $version for macos/$arch"
    (
      cd "$base"
      GOWORK=off go run "github.com/sagernet/sing-ffi/cmd/sing-ffi@$version" build "$base/fixture" \
        --platform apple --target "macos/$arch" --set "OUT=$base/generated"
    )
  } >> "$gen_log" 2>&1 || {
    cat "$gen_log"
    fail "$label: official generator failed"
  }
  cat "$gen_log"

  local generated="$base/generated/DispatchProbe"
  [ -f "$generated/Sources/DispatchProbe/Bindings.swift" ] || fail "$label: generated Bindings.swift is missing at $generated"
  [ -f "$generated/Package.swift" ] || fail "$label: generated Package.swift is missing at $generated"
  cp "$generated/Sources/DispatchProbe/Bindings.swift" "$OUT/$label-Bindings.swift"
  cp "$generated/Package.swift" "$OUT/$label-Package.swift"

  echo "== building and running the Swift lifecycle harness against $label generated DispatchProbe"
  set +e
  swift run --package-path "$base/fixture/consumer" -c release DarwinLifetimeProbe \
    "$label" "$WARMUP" "$ITERATIONS" "$BATCHES" "$WORKER_CALLS" > "$probe_log" 2>&1
  local rc=$?
  set -e
  cat "$probe_log"
  printf '%s\n' "$rc" > "$OUT/$label-exit-code.txt"
  return 0
}

# Official beta8 Darwin-only TestSwiftPackage: real generated Catalog package and
# its real SwiftPM consumer (await async callbacks, cancellation, callback
# release). Run from a writable temp copy of the untouched module cache; only the
# temp copy's target list is adapted on an amd64 host (upstream declares arm64).
run_beta8_upstream_swiftpackage() {
  local log="$OUT/upstream-swiftpackage-beta8.log"
  local upstream="$work/upstream-beta8"
  local modcache upstream_src

  modcache="$(go env GOMODCACHE)"
  upstream_src="$modcache/github.com/sagernet/sing-ffi@v0.1.0-beta.8"
  [ -d "$upstream_src" ] || fail "official beta8 module is not in the Go module cache at $upstream_src"
  cp -R "$upstream_src" "$upstream"
  chmod -R u+w "$upstream"
  if [ "$arch" = "amd64" ]; then
    sed -i '' 's|"macos/arm64"|"macos/amd64"|' "$upstream/cmd/sing-ffi/testdata/ffi.json"
  fi

  echo "== running official beta8 Darwin TestSwiftPackage (generated Catalog async callbacks/cancel/release)"
  set +e
  (
    cd "$upstream"
    GOWORK=off go test ./cmd/sing-ffi -run '^TestSwiftPackage$' -count=1 -v
  ) > "$log" 2>&1
  local rc=$?
  set -e
  cat "$log"
  [ "$rc" -eq 0 ] || fail "official beta8 TestSwiftPackage (generated Catalog async callbacks/cancel/release) failed rc=$rc; see $log"
  grep -Fq -- '--- PASS: TestSwiftPackage' "$log" || fail "official beta8 TestSwiftPackage did not report PASS; see $log"
  echo "PASS beta8 upstream TestSwiftPackage: generated Catalog async callbacks/cancel/release (Darwin-only upstream test)"
}

run_version beta8 v0.1.0-beta.8 "$BETA8_SUM"
run_version beta7 v0.1.0-beta.7 "$BETA7_SUM"

# ---- beta8 (official fix): strict pass -------------------------------------
b8_rc="$(cat "$OUT/beta8-exit-code.txt")"
[ "$b8_rc" -eq 0 ] || fail "beta8 probe exited $b8_rc, expected 0; see $OUT/beta8-probe.log"
grep -Fq 'PROBE_VERDICT label=beta8 verdict=PASS semantic_ok=1 deinit_ok=1 malloc_ok=1 curve_ok=1 worker_deinit_ok=1 ' "$OUT/beta8-probe.log" \
  || fail "beta8 did not report semantic_ok=1 deinit_ok=1 malloc_ok=1 curve_ok=1 worker_deinit_ok=1 (see $OUT/beta8-probe.log)"
grep -Fq 'CURVE label=beta8 sampling=dense curve_ok=1 ' "$OUT/beta8-probe.log" \
  || fail "beta8 did not report a passing dense curve guard (see $OUT/beta8-probe.log)"
grep -Fq 'CURVE label=beta8 sampling=coarse ' "$OUT/beta8-probe.log" \
  || fail "beta8 did not report the coarse subsample comparison (see $OUT/beta8-probe.log)"
grep -Fq 'AFTER_POOL label=beta8 ' "$OUT/beta8-probe.log" \
  || fail "beta8 did not report malloc use after the outer pool drained (see $OUT/beta8-probe.log)"
grep -Fq 'WORKER label=beta8 path=go_worker_goroutine ' "$OUT/beta8-probe.log" \
  || fail "beta8 did not report the Go worker-goroutine NSError lifetime loop (see $OUT/beta8-probe.log)"

verdict_field() {
  printf '%s\n' "$2" | tr ' ' '\n' | awk -F= -v key="$1" '$1 == key { print $2; exit }'
}
b8_line="$(grep -F 'PROBE_VERDICT label=beta8 ' "$OUT/beta8-probe.log" | tail -n 1)"
b8_missing="$(verdict_field deinit_missing "$b8_line")"
b8_expected="$(verdict_field deinit_expected "$b8_line")"
awk -v missing="$b8_missing" -v expected="$b8_expected" 'BEGIN { exit !(missing + 0 <= int(expected / 1000)) }' \
  || fail "beta8 deinit_missing=$b8_missing exceeds 0.1% of deinit_expected=$b8_expected"

# ---- beta7 (official baseline): must reproduce the lifetime failure --------
b7_rc="$(cat "$OUT/beta7-exit-code.txt")"
[ "$b7_rc" -eq 2 ] || fail "beta7 baseline exited $b7_rc, expected 2 (semantics pass, lifetime assertions fail); expected-failure evidence was NOT established"
grep -Fq 'PROBE_VERDICT label=beta7 verdict=FAIL semantic_ok=1 deinit_ok=0 malloc_ok=0 curve_ok=0 worker_deinit_ok=0 ' "$OUT/beta7-probe.log" \
  || fail "beta7 did not report the expected failure semantic_ok=1 deinit_ok=0 malloc_ok=0 curve_ok=0 worker_deinit_ok=0 (see $OUT/beta7-probe.log)"

b7_line="$(grep -F 'PROBE_VERDICT label=beta7 ' "$OUT/beta7-probe.log" | tail -n 1)"
b7_delta="$(verdict_field deinit_delta "$b7_line")"
b7_expected="$(verdict_field deinit_expected "$b7_line")"
b7_after="$(verdict_field deinit_after_pool "$b7_line")"
b7_blocks_slope="$(verdict_field blocks_slope "$b7_line")"
b7_size_slope="$(verdict_field size_slope "$b7_line")"
awk -v delta="$b7_delta" -v expected="$b7_expected" -v after="$b7_after" -v bs="$b7_blocks_slope" -v ss="$b7_size_slope" 'BEGIN {
  if (delta + 0 >= expected + 0) exit 1    # TrackedBox must still be alive at the end of measured calls
  if (after + 0 <= delta + 0) exit 1       # and must be released only when the outer pool drains
  if (bs + 0 <= 0) exit 1                  # live malloc blocks must grow per call
  if (ss + 0 <= 0) exit 1                  # live malloc bytes must grow per call
  exit 0
}' || fail "beta7 reported FAIL but did not show sustained-live TrackedBoxes plus growing malloc use (deinit_delta=$b7_delta expected=$b7_expected after_pool=$b7_after blocks_slope=$b7_blocks_slope size_slope=$b7_size_slope)"

# ---- beta8 async generated coverage: official Darwin-only TestSwiftPackage --
run_beta8_upstream_swiftpackage

{
  echo "PASS beta8: official v0.1.0-beta.8 generated DispatchProbe passed the strict dense lifetime/curve/worker probe (exit 0)"
  echo "PASS beta7: official v0.1.0-beta.7 generated DispatchProbe reproduced the expected lifetime failure (exit 2): deinit_delta=$b7_delta/$b7_expected after_outer_pool=$b7_after blocks_slope=$b7_blocks_slope size_slope=$b7_size_slope"
  echo "PASS beta8 async/release: official Darwin-only TestSwiftPackage (generated Catalog await callbacks/cancellation/callback release)"
  echo "DARWIN_FFI_LIFETIME_PROBE_OK"
} | tee "$OUT/summary.log"
