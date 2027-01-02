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
       LIBBOX_BUILD_TAGS="with_quic,with_utls,with_naive_outbound,with_xhttp,with_trusttunnel,with_clash_api,badlinkname,tfogo_checklinkname0,grpcnotrace,http2legacy" \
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
      repos/example/core/git/ref/heads/testing) printf '%s\n' '{"ref":"refs/heads/testing","object":{"type":"commit","sha":"1111111111111111111111111111111111111111"}}' ;;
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
write_json "$work/run-feature-unreviewed.json" "{\"id\": $RUN_ID, \"run_attempt\": $ATTEMPT, \"path\": \".github/workflows/client-apple.yml\", \"event\": \"workflow_dispatch\", \"head_sha\": \"$KERNEL\", \"head_branch\": \"feature/unreviewed\", \"head_repository\": {\"full_name\": \"example/core\"}, \"status\": \"completed\", \"conclusion\": \"success\"}"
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

# X01 T03 counterexample: run.head_branch == input == an unreviewed feature branch. Equality
# with the caller's input is not trust; the producer branch must be on the maintenance allowlist.
RUN_JSON="$work/run-feature-unreviewed.json" \
  expect_refused untrusted-feature-producer-ref --libbox-source candidate --verify-only --platform ios \
  --kernel-sha "$KERNEL" --apple-run-id "$RUN_ID" --apple-run-attempt "$ATTEMPT" \
  --apple-client-sha "$APPLE_SHA" --producer-ref feature/unreviewed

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
python3 - "$repo_root/.github/workflows/apple-testflight.yml" "$repo_root/scripts/publish-apple-beta.sh" "$repo_root/scripts/ci/apple-release.py" <<'PY'
import importlib.util, sys, yaml
doc = yaml.safe_load(open(sys.argv[1], encoding="utf-8"))
on = doc.get(True) or doc.get("on")
inputs = on["workflow_dispatch"]["inputs"]
assert inputs["source"]["default"] == "release"
assert inputs["mode"]["default"] == "preflight"
assert set(inputs["mode"]["options"]) == {"preflight", "verify", "upload"}
jobs = doc["jobs"]
steps = jobs["testflight"]["steps"]
names = [s.get("name", "") for s in steps]
assert jobs["testflight"].get("needs") == "authorize"
assert "inputs.mode != 'verify'" in jobs["testflight"].get("if", "")
assert "needs.authorize.outputs.needs_signing == 'true'" in jobs["testflight"].get("if", "")

# E11: source verification and the protected approval/live-evidence gate run on a hosted,
# secret-free runner BEFORE the signing Mac can be allocated. The Mac rechecks authorization
# immediately before unlocking a keychain; verify-only stays in the no-secret verify job.
authorize = jobs["authorize"]
assert authorize["runs-on"] == "ubuntu-latest"
assert authorize["if"] == "${{ inputs.mode != 'verify' }}"
assert authorize["permissions"].get("actions") == "read"
asteps = authorize["steps"]
anames = [s.get("name", "") for s in asteps]
assert "verify the selected source with no signing credentials" in anames
ahosted = next(s for s in asteps if s.get("name") == "verify the selected source with no signing credentials")
assert "--verify-only" in ahosted["run"]
assert "require the protected approval and live source evidence" in anames
aauth = next(s for s in asteps if s.get("name") == "require the protected approval and live source evidence")
assert "apple-tf-gate.py authorize" in aauth["run"]
assert "secrets." not in "\\n".join(str(s.get("run", "")) for s in asteps)
check_index = names.index("recheck the protected approval and live evidence before touching the signing environment")
unlock_index = names.index("unlock the dedicated signing keychain")
assert check_index < unlock_index, (check_index, unlock_index)
assert "verify the frozen candidate before touching the signing environment" not in names
for name in ("install the App Store profiles for this run", "sign, export and upload"):
    step = next(s for s in steps if s.get("name") == name)
    assert step.get("if") == "inputs.mode == 'upload'", (name, step.get("if"))
release_step = next(s for s in steps if s.get("name") == "the release must already be public")
assert release_step.get("if") == "inputs.source == 'release'"

# BLOCKER 1 regression: the trusted tooling must be checked out from GITHUB_SHA for a candidate.
# Never `ref: inputs.kernel_sha` (an old kernel's publish-apple-beta.sh predates candidate flags).
checkout = next(s for s in steps if s.get("uses") == "actions/checkout@v5")
ref = checkout["with"]["ref"]
assert "github.sha" in ref and "inputs.kernel_tag" in ref, ref
assert "inputs.kernel_sha" not in ref, ref

materialize = next(s for s in steps if s.get("name") == "materialize the candidate kernel build context with trusted tooling")
assert materialize.get("if") == "inputs.source == 'candidate' && inputs.mode == 'upload'"
m_index = names.index(materialize["name"])
sign_index = names.index("sign, export and upload")
assert check_index < m_index < sign_index, (check_index, m_index, sign_index)
mtext = materialize["run"]
assert 'git worktree add --detach "$candidate_root" "$KERNEL_SHA"' in mtext
assert 'rm -rf "$candidate_root/scripts"' in mtext
assert 'cp -a "$GITHUB_WORKSPACE/scripts" "$candidate_root/scripts"' in mtext
assert "APPLE_TRUSTED_TOOLING_SHA=$GITHUB_SHA" in mtext
assert "submodule update --init clients/apple" in mtext
sign_text = next(s for s in steps if s.get("name") == "sign, export and upload")["run"]
assert 'cd "$CANDIDATE_BUILD_ROOT"' in sign_text
assert 'rm -rf "$CANDIDATE_BUILD_ROOT"' in sign_text
cleanup_text = next(s for s in steps if s.get("name") == "remove the profiles installed for this run, and the signed build products")["run"]
assert 'git worktree remove --force "$candidate_root"' in cleanup_text
assert "git worktree prune" in cleanup_text

verify = jobs["verify-candidate"]
assert verify["runs-on"] == "ubuntu-latest"
assert verify["permissions"].get("actions") == "read"
assert verify["env"].get("PLATFORM") == "${{ inputs.platform }}"
vsteps = verify["steps"]
guard = vsteps[0]
assert guard.get("name") == "validate the verify request before any download"
assert "if" not in guard, "the verify-mode platform guard must run unconditionally"
assert 'if [ "$PLATFORM" != "ios" ]' in guard["run"]
assert "exit 1" in guard["run"]
vcheckout = next(s for s in vsteps if s.get("uses") == "actions/checkout@v5")
assert vcheckout["with"].get("ref") == "${{ github.sha }}"
text = open(sys.argv[1], encoding="utf-8").read()
verify_text = text[text.index("  verify-candidate:"):]
assert "secrets." not in verify_text
assert "--verify-only" in verify_text
assert '--platform "$PLATFORM"' in verify_text
assert "--platform ios" not in verify_text, "verify job must not hard-code the target platform"
assert "secrets.APPLE_RUNNER_TOKEN" in text
assert 'git merge-base --is-ancestor "$KERNEL_SHA" "$GITHUB_SHA"' in text
assert doc["concurrency"] == {"group": "apple-testflight", "cancel-in-progress": False}

# X01 T03 trust gap: producer_ref must be a trusted maintenance branch, not merely equal to
# run.head_branch (a feature branch could name itself). Both the signing and verify paths guard
# before the checkout/download; the Python policy is the authoritative allowlist.
assert doc["env"]["CANDIDATE_TRUSTED_PRODUCER_REFS"] == "testing"
spec = importlib.util.spec_from_file_location("apple_release_policy", sys.argv[3])
policy = importlib.util.module_from_spec(spec)
spec.loader.exec_module(policy)
assert policy.CANDIDATE_TRUSTED_REFS == {"testing"}
assert set(doc["env"]["CANDIDATE_TRUSTED_PRODUCER_REFS"].split()) == set(policy.CANDIDATE_TRUSTED_REFS)
validate_step = next(s for s in steps if s.get("name") == "validate the requested source and its confirmation")
assert "CANDIDATE_TRUSTED_PRODUCER_REFS" in validate_step["run"]
assert "GITHUB_REF" in validate_step["run"]
assert "refs/heads/$PRODUCER_REF" in validate_step["run"]
assert "CANDIDATE_TRUSTED_PRODUCER_REFS" in guard["run"]
assert "GITHUB_REF" in guard["run"]
assert "refs/heads/$PRODUCER_REF" in guard["run"]
publish = open(sys.argv[2], encoding="utf-8").read()
assert "--libbox-source candidate" in publish
branch = publish[publish.index("2a. explicit candidate source"):]
assert branch.index("CANDIDATE VERIFIED") < branch.index(
    'APPLE_USE_PREBUILT_LIBBOX=1 ./scripts/release-apple.sh "$testflight_mode"')
print("workflow structure assertions passed")
PY
if [ $? -eq 0 ]; then ok "workflow defaults and candidate no-signing boundary"; else bad "workflow defaults/no-signing assertions"; fi

# ---------------------------------------------------------------------------
# BLOCKER 1: the workflow must run the TRUSTED revision's tools. A real old candidate kernel
# (9d8b3875, predating the candidate source) has no --kernel-sha/--verify-only/verify-candidate
# in its own tree. This is the exact failure the pre-fix workflow would hit after checking out
# the candidate kernel. It is reproduced from an archive of the real old commit, then the
# TRUSTED current script (what the fixed workflow actually executes) is asked to verify it.
# ---------------------------------------------------------------------------
echo "== old kernel 9d8: trusted tools verify the frozen candidate; old kernel script cannot =="
OLD_SHA="${APPLE_TF_OLD_KERNEL_SHA:-9d8b38751b78f3de88616bfc5e5769474698455c}"
old_tree="$work/old-kernel-tree"
mkdir -p "$old_tree"
old_tree_ready=0
if git -C "$repo_root" cat-file -e "$OLD_SHA^{commit}" 2>/dev/null; then
  git -C "$repo_root" archive "$OLD_SHA" | tar -x -C "$old_tree"
  old_tree_ready=1
elif [ -n "${APPLE_TF_OLD_KERNEL_TREE:-}" ] && [ -f "$APPLE_TF_OLD_KERNEL_TREE/scripts/publish-apple-beta.sh" ]; then
  cp -a "$APPLE_TF_OLD_KERNEL_TREE/." "$old_tree/"
  old_tree_ready=1
fi

if [ "$old_tree_ready" = 1 ] && [ -f "$old_tree/scripts/publish-apple-beta.sh" ]; then
  old_version="$(tr -d '[:space:]' < "$old_tree/release/JIEJIE_VERSION")"
  if ! grep -q -- '--kernel-sha' "$old_tree/scripts/publish-apple-beta.sh" \
     && ! grep -q -- '--verify-only' "$old_tree/scripts/publish-apple-beta.sh" \
     && ! grep -q 'verify-candidate' "$old_tree/scripts/ci/apple-release.py"; then
    ok "old kernel $OLD_SHA tools predate the candidate source (control: old tree really is old)"
  else
    bad "old kernel tooling control" "the archived old kernel unexpectedly already supports candidate options"
  fi
  ( cd "$old_tree" && bash ./scripts/publish-apple-beta.sh --libbox-source candidate \
      --platform ios --verify-only --kernel-sha "$OLD_SHA" --apple-run-id "$RUN_ID" \
      --apple-run-attempt "$ATTEMPT" --apple-client-sha "$APPLE_SHA" --producer-ref testing ) \
    > "$work/out-old-kernel-script.log" 2>&1
  old_script_rc=$?
  if [ "$old_script_rc" -eq 2 ] && grep -q 'unknown argument' "$work/out-old-kernel-script.log"; then
    ok "the old kernel checkout's own script fails on candidate flags (the pre-fix workflow failure)"
  else
    bad "old kernel script failure control" "rc=$old_script_rc $(tail -2 "$work/out-old-kernel-script.log" | tr '\n' ' ')"
  fi

  # The trusted current tree (the fixed workflow's GITHUB_SHA checkout) must verify the old
  # kernel candidate using the real entry point and mocked GitHub metadata for that old SHA.
  old_dir="$work/old-artifacts"
  mkdir -p "$old_dir/identity" "$old_dir/libbox"
  cp -a "$work/libbox/." "$old_dir/libbox/"
  python3 - "$work/identity.json" "$old_dir/identity/apple-release.json" \
    "$old_dir/libbox/manifest.json" "$OLD_SHA" "$old_version" <<'PY'
import json, sys
src_identity, out_identity, manifest_path, old_sha, old_version = sys.argv[1:6]
c = json.load(open(src_identity, encoding="utf-8"))
c["parent_sha"] = old_sha
c["jj_version"] = old_version
c["release_tag"] = "v" + old_version
json.dump(c, open(out_identity, "w", encoding="utf-8"), indent=2)
m = json.load(open(manifest_path, encoding="utf-8"))
m["parent_sha"] = old_sha
m["jj_version"] = old_version
m["apple_release"] = c
json.dump(m, open(manifest_path, "w", encoding="utf-8"), indent=2)
PY
  write_zip "$old_dir/identity.zip" "$old_dir/identity"
  write_zip "$old_dir/libbox.zip" "$old_dir/libbox"
  write_json "$work/old-run.json" "{\"id\": $RUN_ID, \"run_attempt\": $ATTEMPT, \"path\": \".github/workflows/client-apple.yml\", \"event\": \"workflow_dispatch\", \"head_sha\": \"$OLD_SHA\", \"head_branch\": \"testing\", \"head_repository\": {\"full_name\": \"example/core\"}, \"status\": \"completed\", \"conclusion\": \"success\"}"
  write_json "$work/old-artifacts.json" "{\"total_count\":2,\"artifacts\":[{\"id\":7001,\"name\":\"jiejiebox-apple-release-$OLD_SHA\",\"expired\":false},{\"id\":7002,\"name\":\"jiejiebox-libbox-$OLD_SHA\",\"expired\":false}]}"
  driver_before="$(sha256sum "$repo_root/scripts/publish-apple-beta.sh" | awk '{print $1}')"
  RUN_JSON="$work/old-run.json" ARTIFACTS_JSON="$work/old-artifacts.json" \
  IDENTITY_ZIP="$old_dir/identity.zip" LIBBOX_ZIP="$old_dir/libbox.zip" \
  expect_ok old-kernel-9d8-trusted-verify --libbox-source candidate --verify-only --platform ios \
    --kernel-sha "$OLD_SHA" --apple-run-id "$RUN_ID" --apple-run-attempt "$ATTEMPT" \
    --apple-client-sha "$APPLE_SHA" --producer-ref testing

  # The trusted script must be byte-identical before/after; the old tree's script was never run
  # as the driver and cannot replace the trusted one.
  after="$(sha256sum "$repo_root/scripts/publish-apple-beta.sh" | awk '{print $1}')"
  if [ "$driver_before" = "$after" ] && [ "$(sha256sum "$old_tree/scripts/publish-apple-beta.sh" | awk '{print $1}')" != "$after" ]; then
    ok "old kernel tree did not overwrite the trusted driver"
  else
    bad "trusted driver overwritten by old kernel tree"
  fi

  # If this checkout can create a git worktree, exercise the exact narrow dirty-gate allowance
  # used by the upload step: candidate tree + scripts from trusted GITHUB_SHA, nothing else.
  if git -C "$repo_root" rev-parse --git-dir >/dev/null 2>&1; then
    old_ctx="$work/old-context"
    git -C "$repo_root" worktree add --detach "$old_ctx" "$OLD_SHA" >/dev/null 2>&1
    rm -rf "$old_ctx/scripts"
    cp -a "$repo_root/scripts" "$old_ctx/scripts"
    trusted_sha="$(git -C "$repo_root" rev-parse HEAD)"
    python3 - "$repo_root/scripts/publish-apple-beta.sh" "$work/overlay-fn.sh" <<'PY'
import sys
text = open(sys.argv[1], encoding="utf-8").read()
start = text.index("trusted_candidate_tooling_overlay() {")
end = text.index("\n}\n", start) + 3
open(sys.argv[2], "w", encoding="utf-8", newline="\n").write(text[start:end])
PY
    overlay_probe() {
      ( cd "$old_ctx" && env candidate_kernel_sha="$OLD_SHA" APPLE_TRUSTED_TOOLING_SHA="$trusted_sha" \
          bash -c '. "$1"; trusted_candidate_tooling_overlay' _ "$work/overlay-fn.sh" )
    }
    if overlay_probe; then
      ok "trusted-tooling overlay: candidate kernel + trusted scripts is the accepted build context"
    else
      bad "trusted-tooling overlay was not accepted"
    fi
    printf '\n# probe edit outside scripts\n' >> "$old_ctx/release/JIEJIE_VERSION"
    if overlay_probe; then
      bad "overlay accepted an edit outside scripts/"
    else
      ok "overlay refuses an edit outside scripts/"
    fi
    git -C "$old_ctx" checkout -- release/JIEJIE_VERSION
    : > "$old_ctx/untracked-outside-scripts.txt"
    if overlay_probe; then
      bad "overlay accepted an untracked file outside scripts/"
    else
      ok "overlay refuses an untracked file outside scripts/"
    fi
    rm -f "$old_ctx/untracked-outside-scripts.txt"
    git -C "$repo_root" worktree remove --force "$old_ctx" >/dev/null 2>&1 || true
    git -C "$repo_root" worktree prune >/dev/null 2>&1 || true
  else
    echo "SKIP  trusted-tooling overlay check (local git cannot read this worktree's .git pointer; CI checkout runs it)"
  fi
else
  bad "old kernel $OLD_SHA fixture" "old kernel tree unavailable (need full git history or APPLE_TF_OLD_KERNEL_TREE)"
fi

echo
echo "test-apple-tf-candidate: $pass passed, $failed failed"
[ "$failed" -eq 0 ]
