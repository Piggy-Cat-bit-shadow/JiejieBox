#!/usr/bin/env bash
# Behaviour tests for the explicit iOS-only TestFlight candidate source.
#
# Usage: scripts/ci/test-apple-tf-candidate.sh
#
# Everything here runs offline: a fixture git repository, a real Libbox artefact packed by the
# producer's own packer, a mock `gh` that only serves the exact read endpoints and records every
# call, and a `release-apple.sh` shim that records (and fails) if the verification-only path ever
# reaches signing/upload. No certificate, profile, App Store Connect session or network is used.
#
# The positive case drives the REAL scripts/publish-apple-beta.sh with --libbox-source candidate
# --verify-only. The negative cases change exactly one identity fact each and require a refusal
# BEFORE the signing exit can run. This is the executable proof that the candidate branch is wired
# to an actual verification exit and that the default/preflight paths never call signing/upload.
set -uo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

pass=0
failed=0
ok() { pass=$((pass + 1)); printf 'PASS  %s\n' "$1"; }
bad() { failed=$((failed + 1)); printf 'FAIL  %s\n' "$1" >&2; [ -n "${2:-}" ] && printf '      %s\n' "$2" >&2; return 0; }

# ---------------------------------------------------------------------------
# fixture repository: real publish + verification scripts, fake signing exit
# ---------------------------------------------------------------------------
REPO="$work/repo"
mkdir -p "$REPO"
(
  cd "$REPO" || exit 1
  git init -q .
  git config user.email fixture@example.invalid
  git config user.name fixture
  git config commit.gpgsign false
  mkdir -p scripts/ci release
  printf '0.1.99\n' > release/JIEJIE_VERSION
  printf '/build/\n' > .gitignore
  printf 'APPLE_CLIENT_REPOSITORY=https://github.com/example/apple\nAPPLE_CLIENT_BRANCH=main\n' > release/apple-client-refs.env
  cp "$repo_root/scripts/publish-apple-beta.sh" scripts/publish-apple-beta.sh
  for f in apple-release.py apple-libbox-artifact.sh lib.sh version.sh apple-ci-job-gate.py; do
    cp "$repo_root/scripts/ci/$f" "scripts/ci/$f"
  done
  cat > scripts/release-apple.sh <<'SHIM'
#!/usr/bin/env bash
# Sentinel: the candidate --verify-only path must never reach signing/upload.
printf '%s\n' "$*" >> "${MOCK_SIGN_SENTINEL:?}"
exit 91
SHIM
  chmod +x scripts/release-apple.sh
  git add -A
  git commit -q -m fixture
  git remote add origin https://github.com/example/core.git
) || { echo "FATAL: fixture repository could not be created" >&2; exit 1; }

KERNEL="$(git -C "$REPO" rev-parse HEAD)"
APPLE_SHA="3333333333333333333333333333333333333333"
RUN_ID=424242
ATTEMPT=1
IDENTITY_NAME="jiejiebox-apple-release-$KERNEL"
LIBBOX_NAME="jiejiebox-libbox-$KERNEL"

# ---------------------------------------------------------------------------
# real Libbox fixture, packed by the producer's packer, then bound to the identity
# ---------------------------------------------------------------------------
PKG="$work/pkg/Libbox"
mkdir -p "$PKG/Sources/Libbox" "$PKG/CLibbox.xcframework/ios-arm64" "$PKG/CLibbox.xcframework/macos-arm64"
printf '// swift-tools-version: 6.0\n' > "$PKG/Package.swift"
printf '// generated\n' > "$PKG/Sources/Libbox/Bindings.swift"
printf 'ios-slice\n' > "$PKG/CLibbox.xcframework/ios-arm64/libCLibbox.a"
printf 'macos-slice\n' > "$PKG/CLibbox.xcframework/macos-arm64/libCLibbox.a"

if ! ( cd "$REPO" && GITHUB_RUN_ID="$RUN_ID" GITHUB_RUN_ATTEMPT="$ATTEMPT" \
       GITHUB_WORKFLOW_REF="example/core/.github/workflows/client-apple.yml@refs/heads/testing" \
       LIBBOX_BUILD_TAGS="with_quic,with_trusttunnel,with_awg" \
       bash ./scripts/ci/apple-libbox-artifact.sh pack "$PKG" "$work/libbox" >/dev/null 2>&1 ); then
  echo "FATAL: the producer packer could not build the fixture Libbox" >&2
  exit 1
fi

python3 - "$work/identity.json" "$KERNEL" "$APPLE_SHA" "$RUN_ID" "$ATTEMPT" <<'PY'
import json, sys
path, kernel, apple, run_id, attempt = sys.argv[1:6]
record = {
    "schema_version": 1, "repository": "example/core",
    "run_id": int(run_id), "run_attempt": int(attempt),
    "parent_sha": kernel, "jj_version": "0.1.99", "release_tag": "v0.1.99",
    "apple_client_sha": apple,
    "apple_client_repository": "https://github.com/example/apple",
    "apple_client_source": "override", "apple_client_source_mode": "explicit-input",
    "apple_client_ref": "", "apple_client_branch": "",
    "build_ios": True, "build_macos": False,
}
with open(path, "w", encoding="utf-8") as handle:
    json.dump(record, handle, indent=2)
    handle.write("\n")
PY

if ! ( cd "$REPO" && python3 scripts/ci/apple-release.py bind \
         --candidate "$work/identity.json" --manifest "$work/libbox/manifest.json" ); then
  echo "FATAL: could not bind the fixture identity to the Libbox manifest" >&2
  exit 1
fi

# ---------------------------------------------------------------------------
# mock GitHub CLI: only the read endpoints the verifier is allowed to use; every call is logged
# ---------------------------------------------------------------------------
mkdir -p "$work/bin"
cat > "$work/bin/gh" <<'GH'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${MOCK_GH_LOG:?}"
case "${1:-}" in
  auth) exit 0 ;;
  repo) printf 'example/core\n'; exit 0 ;;
  api)
    case "${2:-}" in
      repos/example/core/actions/runs/424242) cat "${MOCK_RUN_JSON:?}" ;;
      repos/example/core/actions/runs/424242/attempts/*/jobs*) cat "${MOCK_JOBS_JSON:?}" ;;
      repos/example/core/actions/runs/424242/artifacts*) cat "${MOCK_ARTIFACTS_JSON:?}" ;;
      repos/example/core/actions/artifacts/7001/zip) cat "${MOCK_IDENTITY_ZIP:?}" ;;
      repos/example/core/actions/artifacts/7002/zip) cat "${MOCK_LIBBOX_ZIP:?}" ;;
      *) echo "mock gh: unexpected api ${2:-}" >&2; exit 1 ;;
    esac
    ;;
  *) echo "mock gh: unexpected command $*" >&2; exit 1 ;;
esac
GH
chmod +x "$work/bin/gh"

# ---------------------------------------------------------------------------
# network fixtures (JSON) and artifact zips
# ---------------------------------------------------------------------------
write_json() {
  python3 - "$@" <<'PY'
import json, sys
path = sys.argv[1]
data = json.loads(sys.argv[2])
with open(path, "w", encoding="utf-8") as handle:
    json.dump(data, handle, indent=2)
PY
}

write_zip() {
  # write_zip <out.zip> <dir>...
  python3 - "$@" <<'PY'
import sys, zipfile
out, dirs = sys.argv[1], sys.argv[2:]
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as bundle:
    for directory in dirs:
        import os
        for name in sorted(os.listdir(directory)):
            full = os.path.join(directory, name)
            if os.path.isfile(full):
                bundle.write(full, name)
PY
}

mkdir -p "$work/identity-artifact"
cp "$work/identity.json" "$work/identity-artifact/apple-release.json"
write_zip "$work/identity.zip" "$work/identity-artifact"
write_zip "$work/libbox.zip" "$work/libbox"

write_json "$work/run.json" "{\"id\": $RUN_ID, \"run_attempt\": $ATTEMPT, \"path\": \".github/workflows/client-apple.yml\", \"event\": \"workflow_dispatch\", \"head_sha\": \"$KERNEL\", \"head_branch\": \"testing\", \"head_repository\": {\"full_name\": \"example/core\"}, \"status\": \"completed\", \"conclusion\": \"success\"}"
write_json "$work/jobs.json" '{"total_count":3,"jobs":[{"name":"libbox","status":"completed","conclusion":"success"},{"name":"ios","status":"completed","conclusion":"success"},{"name":"macos","status":"completed","conclusion":"skipped"}]}'
write_json "$work/artifacts.json" "{\"total_count\":2,\"artifacts\":[{\"id\":7001,\"name\":\"$IDENTITY_NAME\",\"expired\":false,\"workflow_run\":{\"id\":$RUN_ID,\"head_sha\":\"$KERNEL\"}},{\"id\":7002,\"name\":\"$LIBBOX_NAME\",\"expired\":false,\"workflow_run\":{\"id\":$RUN_ID,\"head_sha\":\"$KERNEL\"}}]}"

# Variants: exactly one changed identity fact each.
write_json "$work/jobs-ios-skipped.json" '{"total_count":3,"jobs":[{"name":"libbox","status":"completed","conclusion":"success"},{"name":"ios","status":"completed","conclusion":"skipped"},{"name":"macos","status":"completed","conclusion":"skipped"}]}'
write_json "$work/run-wrong-sha.json" "{\"id\": $RUN_ID, \"run_attempt\": $ATTEMPT, \"path\": \".github/workflows/client-apple.yml\", \"event\": \"workflow_dispatch\", \"head_sha\": \"4444444444444444444444444444444444444444\", \"head_branch\": \"testing\", \"head_repository\": {\"full_name\": \"example/core\"}, \"status\": \"completed\", \"conclusion\": \"success\"}"
write_json "$work/artifacts-duplicate.json" "{\"total_count\":3,\"artifacts\":[{\"id\":7001,\"name\":\"$IDENTITY_NAME\",\"expired\":false},{\"id\":7002,\"name\":\"$LIBBOX_NAME\",\"expired\":false},{\"id\":7003,\"name\":\"$LIBBOX_NAME\",\"expired\":false}]}"
write_json "$work/artifacts-expired.json" "{\"total_count\":2,\"artifacts\":[{\"id\":7001,\"name\":\"$IDENTITY_NAME\",\"expired\":false},{\"id\":7002,\"name\":\"$LIBBOX_NAME\",\"expired\":true}]}"

cp -R "$work/libbox" "$work/libbox-tampered"
printf 'tampered' >> "$work/libbox-tampered/Libbox.tar.gz"
write_zip "$work/libbox-tampered.zip" "$work/libbox-tampered"
cp -R "$work/libbox" "$work/libbox-foreign-identity"
python3 - "$work/libbox-foreign-identity/manifest.json" "$APPLE_SHA" <<'PY'
import json, sys
p = sys.argv[1]
d = json.load(open(p, encoding="utf-8"))
d["apple_release"]["apple_client_sha"] = "5555555555555555555555555555555555555555"
json.dump(d, open(p, "w", encoding="utf-8"), indent=2)
PY
write_zip "$work/libbox-foreign-identity.zip" "$work/libbox-foreign-identity"

# ---------------------------------------------------------------------------
# run one candidate verification against a variant (always --verify-only)
# ---------------------------------------------------------------------------
run_case() {
  local name="$1"; shift
  : > "$work/gh-$name.log"
  rm -f "$work/sign-$name.sentinel"
  local -a envs=(
    "PATH=$work/bin:$PATH"
    "MOCK_GH_LOG=$work/gh-$name.log"
    "MOCK_SIGN_SENTINEL=$work/sign-$name.sentinel"
    "MOCK_RUN_JSON=${RUN_JSON:-$work/run.json}"
    "MOCK_JOBS_JSON=${JOBS_JSON:-$work/jobs.json}"
    "MOCK_ARTIFACTS_JSON=${ARTIFACTS_JSON:-$work/artifacts.json}"
    "MOCK_IDENTITY_ZIP=${IDENTITY_ZIP:-$work/identity.zip}"
    "MOCK_LIBBOX_ZIP=${LIBBOX_ZIP:-$work/libbox.zip}"
  )
  ( cd "$REPO" && env "${envs[@]}" bash ./scripts/publish-apple-beta.sh "$@" ) \
    > "$work/out-$name.log" 2>&1
  CASE_RC=$?
  CASE_SIGNED=0
  [ -f "$work/sign-$name.sentinel" ] && CASE_SIGNED=1
}

candidate_args=(
  --libbox-source candidate --verify-only --platform ios
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" --apple-run-attempt "$ATTEMPT"
  --apple-client-sha "$APPLE_SHA" --producer-ref testing
)

expect_ok() {
  local name="$1"; shift
  run_case "$name" "$@"
  if [ "$CASE_RC" -ne 0 ]; then
    bad "$name" "expected success, got exit $CASE_RC: $(tail -3 "$work/out-$name.log" | tr '\n' ' ')"
  elif [ "$CASE_SIGNED" -ne 0 ]; then
    bad "$name" "verify-only reached release-apple.sh: $(cat "$work/sign-$name.sentinel")"
  elif ! grep -q 'CANDIDATE VERIFIED - NO SIGNING, NO UPLOAD' "$work/out-$name.log"; then
    bad "$name" "did not reach the explicit verify-only exit"
  elif grep -Eq 'release view|run list|run view|workflow run|run download' "$work/gh-$name.log"; then
    bad "$name" "candidate verify-only touched a forbidden gh path: $(cat "$work/gh-$name.log")"
  else
    ok "$name"
  fi
}

expect_refused() {
  local name="$1"; shift
  run_case "$name" "$@"
  if [ "$CASE_RC" -eq 0 ]; then
    bad "$name" "expected refusal, but it succeeded"
  elif [ "$CASE_SIGNED" -ne 0 ]; then
    bad "$name" "a refused candidate still reached release-apple.sh"
  else
    ok "$name"
  fi
}

echo "== candidate verify-only positive path =="
expect_ok positive "${candidate_args[@]}"

# The positive path must not have called the signing shim or any release/tag/dispatch lookup.
if grep -q 'api' "$work/gh-positive.log" && ! grep -q 'release' "$work/gh-positive.log"; then
  ok "positive candidate used only read-only GitHub metadata and artifacts"
else
  bad "positive candidate GitHub calls" "$(cat "$work/gh-positive.log")"
fi

echo "== one-fact identity negatives must be refused before signing =="
expect_refused wrong-apple-sha --libbox-source candidate --verify-only --platform ios \
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" --apple-run-attempt "$ATTEMPT" \
  --apple-client-sha 6666666666666666666666666666666666666666 --producer-ref testing

JOBS_JSON="$work/jobs-ios-skipped.json" \
  expect_refused green-run-ios-skipped "${candidate_args[@]}"

RUN_JSON="$work/run-wrong-sha.json" \
  expect_refused wrong-kernel-sha "${candidate_args[@]}"

expect_refused old-attempt --libbox-source candidate --verify-only --platform ios \
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" --apple-run-attempt 2 \
  --apple-client-sha "$APPLE_SHA" --producer-ref testing

expect_refused wrong-producer-ref --libbox-source candidate --verify-only --platform ios \
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" --apple-run-attempt "$ATTEMPT" \
  --apple-client-sha "$APPLE_SHA" --producer-ref main

ARTIFACTS_JSON="$work/artifacts-duplicate.json" \
  expect_refused duplicate-same-name-artifact "${candidate_args[@]}"

ARTIFACTS_JSON="$work/artifacts-expired.json" \
  expect_refused expired-artifact "${candidate_args[@]}"

LIBBOX_ZIP="$work/libbox-tampered.zip" \
  expect_refused manifest-byte-mismatch "${candidate_args[@]}"

LIBBOX_ZIP="$work/libbox-foreign-identity.zip" \
  expect_refused manifest-identity-mismatch "${candidate_args[@]}"

echo "== malformed or wrong-target inputs fail before any GitHub call =="
expect_refused wrong-platform --libbox-source candidate --verify-only --platform macos \
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" --apple-run-attempt "$ATTEMPT" \
  --apple-client-sha "$APPLE_SHA" --producer-ref testing

expect_refused missing-attempt --libbox-source candidate --verify-only --platform ios \
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" \
  --apple-client-sha "$APPLE_SHA" --producer-ref testing

if [ ! -s "$work/gh-wrong-platform.log" ] && [ ! -s "$work/gh-missing-attempt.log" ]; then
  ok "malformed candidate options stop before gh (and therefore before any signing)"
else
  bad "malformed candidate options reached gh" "$(cat "$work/gh-wrong-platform.log" "$work/gh-missing-attempt.log")"
fi

echo "== formal options remain unchanged / candidate options are not accepted on the formal path =="
run_case candidate-option-on-release --libbox-source release --platform ios --verify-only
if [ "$CASE_RC" -eq 2 ] && ! grep -q . "$work/gh-candidate-option-on-release.log"; then
  ok "candidate-only options are refused for the formal release source before gh"
else
  bad "candidate options accepted on the formal path" "rc=$CASE_RC $(tail -2 "$work/out-candidate-on-release.log")"
fi

echo "== the workflow keeps default/preflight non-uploading and the pure verify job secret-free =="
python3 - "$repo_root/.github/workflows/apple-testflight.yml" "$repo_root/scripts/publish-apple-beta.sh" <<'PY'
import sys, yaml
doc = yaml.safe_load(open(sys.argv[1], encoding="utf-8"))
on = doc.get(True) or doc.get("on")
inputs = on["workflow_dispatch"]["inputs"]
assert inputs["source"]["default"] == "release"
assert inputs["mode"]["default"] == "preflight"
assert set(inputs["mode"]["options"]) == {"preflight", "verify", "upload"}
jobs = doc["jobs"]
steps = jobs["testflight"]["steps"]
names = [s.get("name", "") for s in steps]
assert "verify the frozen candidate before touching the signing environment" in names
check_index = names.index("verify the frozen candidate before touching the signing environment")
unlock_index = names.index("unlock the dedicated signing keychain")
assert check_index < unlock_index, (check_index, unlock_index)
for name in ("install the App Store profiles for this run", "sign, export and upload"):
    step = next(s for s in steps if s.get("name") == name)
    assert step.get("if") == "inputs.mode == 'upload'", (name, step.get("if"))
release_step = next(s for s in steps if s.get("name") == "the release must already be public")
assert release_step.get("if") == "inputs.source == 'release'"
assert jobs["testflight"].get("if") == "${{ inputs.mode != 'verify' }}"
verify = jobs["verify-candidate"]
assert verify["runs-on"] == "ubuntu-latest"
assert verify["permissions"].get("actions") == "read"
text = open(sys.argv[1], encoding="utf-8").read()
verify_text = text[text.index("  verify-candidate:"):]
assert "secrets." not in verify_text
assert "--verify-only" in verify_text
assert "secrets.APPLE_RUNNER_TOKEN" in text
assert 'git merge-base --is-ancestor "$KERNEL_SHA" "$GITHUB_SHA"' in text
assert doc["concurrency"] == {"group": "apple-testflight", "cancel-in-progress": False}
publish = open(sys.argv[2], encoding="utf-8").read()
assert "--libbox-source candidate" in publish
branch = publish[publish.index("2a. explicit candidate source"):]
assert branch.index("CANDIDATE VERIFIED") < branch.index(
    'APPLE_USE_PREBUILT_LIBBOX=1 ./scripts/release-apple.sh "$testflight_mode"')
print("workflow structure assertions passed")
PY
if [ $? -eq 0 ]; then ok "workflow defaults and candidate no-signing boundary"; else bad "workflow defaults/no-signing assertions"; fi

echo
echo "test-apple-tf-candidate: $pass passed, $failed failed"
[ "$failed" -eq 0 ]
