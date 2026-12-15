#!/usr/bin/env bash
#
# Regression test for the sing-ffi libbox binding gate.
#
# Two halves are exercised offline:
#
#   1. the client gitlink pin gate (--pin-only) accepts a correct android/apple pair and fails
#      closed when one gitlink is missing - the same contract the retired StringBox gate had;
#   2. the ffi.json contract checker accepts the repository file and refuses each class of drift
#      (missing platform, re-enabled gVisor, wrong output name, Apple target drift).
#
# The `go tool sing-ffi build --dry-run` layer is exercised by verify.yml on a runner with the
# module graph available; it is not repeated here because it needs the sing-ffi tool module.
#
# Run from the repository root: ./scripts/ci/test-check-libbox-abi.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$here/../.." && pwd)"
gate="$repo_root/scripts/ci/check-libbox-abi.sh"
contract_check="$repo_root/scripts/ci/libbox-ffi-contract.py"
config="$repo_root/experimental/libbox/ffi.json"

for path in "$gate" "$contract_check" "$config"; do
  [ -f "$path" ] || { printf 'FAIL: missing %s\n' "$path" >&2; exit 1; }
done

android_sha="$(sed -n 's/^VERIFIED_ANDROID_SHA="\([0-9a-f]*\)"/\1/p' "$gate")"
apple_sha="$(sed -n 's/^VERIFIED_APPLE_SHA="\([0-9a-f]*\)"/\1/p' "$gate")"
for pair in "android:$android_sha" "apple:$apple_sha"; do
  name="${pair%%:*}"
  sha="${pair#*:}"
  if [ "${#sha}" -ne 40 ]; then
    printf 'FAIL: cannot read the verified %s SHA from %s\n' "$name" "$gate" >&2
    exit 1
  fi
  case "$sha" in
    *[!0-9a-f]*)
      printf 'FAIL: the verified %s SHA is not hexadecimal: %s\n' "$name" "$sha" >&2
      exit 1
      ;;
  esac
done

# --- the repository ffi.json must satisfy the contract ------------------------
if ! python3 "$contract_check" config "$config" >/dev/null; then
  printf 'FAIL: the checked-in ffi.json does not satisfy its own contract\n' >&2
  exit 1
fi

# A mutated copy must fail: this is what proves the checker judges the content rather than
# accepting any file.
sandbox="$(mktemp -d)"
trap 'rm -rf "$sandbox"' EXIT
mutate() {
  local name="$1" python="$2"
  python3 - "$config" "$sandbox/ffi.json" <<PY
import json, sys
doc = json.load(open(sys.argv[1], encoding="utf-8"))
$python
json.dump(doc, open(sys.argv[2], "w", encoding="utf-8"))
PY
  if python3 "$contract_check" config "$sandbox/ffi.json" >/dev/null 2>&1; then
    printf 'FAIL: the contract checker accepted a mutated ffi.json (%s)\n' "$name" >&2
    exit 1
  fi
}

mutate "with_gvisor re-enabled" 'doc["build"]["tags"].append("with_gvisor")'
mutate "android-legacy output renamed" 'doc["platforms"][1]["output"] = "${OUT}/legacy.aar"'
mutate "apple platform removed" 'doc["platforms"] = [p for p in doc["platforms"] if p["id"] != "apple"]'
mutate "apple gains com.apple simulator target" 'doc["platforms"][2]["targets"].append("ios/simulator/arm64")'
mutate "legacy stops removing naive" 'doc["platforms"][1]["tags_remove"] = []'
mutate "NDK pin drifts" 'doc["platforms"][0]["ndk_version"] = "27.0.12077973"'

# --- the gitlink pin gate ----------------------------------------------------
mkdir -p "$sandbox/scripts/ci"
cp "$gate" "$sandbox/scripts/ci/check-libbox-abi.sh"
printf '# fixture\n' > "$sandbox/README.md"

git -C "$sandbox" init -q
git_commit() {
  git -C "$sandbox" -c user.name=abi-gate-test -c user.email=abi-gate-test@example.invalid \
    -c commit.gpgsign=false commit -q -m "$1"
}
git -C "$sandbox" add README.md
git_commit base

# A gitlink is an index entry; the submodule itself never needs to be checked out for the pin gate.
git -C "$sandbox" update-index --add --cacheinfo 160000 "$apple_sha" clients/apple
git -C "$sandbox" update-index --add --cacheinfo 160000 "$android_sha" clients/android
git_commit "correct pins"

out="$sandbox/pin.out"
if ! (cd "$sandbox" && bash scripts/ci/check-libbox-abi.sh --pin-only) >"$out" 2>&1; then
  cat "$out" >&2
  printf 'FAIL: the pin gate rejected a correct android/apple pair\n' >&2
  exit 1
fi

git -C "$sandbox" rm --cached -q clients/apple
git_commit "missing apple gitlink"

if (cd "$sandbox" && bash scripts/ci/check-libbox-abi.sh --pin-only) >"$out" 2>&1; then
  cat "$out" >&2
  printf 'FAIL: a missing client gitlink was reported as PASS\n' >&2
  exit 1
fi

if ! grep -q 'FAIL: apple: no gitlink at clients/apple' "$out"; then
  cat "$out" >&2
  printf 'FAIL: the missing-gitlink failure did not name the missing client\n' >&2
  exit 1
fi

printf 'PASS: the ffi.json contract rejects drift and the gitlink pin gate fails closed.\n'
