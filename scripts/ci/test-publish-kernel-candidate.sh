#!/usr/bin/env bash
# Behavioural fixtures for scripts/ci/publish-kernel-candidate.sh, the shared publisher used by
# both kernel-release (candidate mode) and Release (tagged recovery).
#
# Every case runs the REAL publisher, REAL release-artifacts.sh contract/readback, REAL
# release-approval.sh reader and REAL release-notes.py inside a throwaway git repository with a
# bare `origin`. A stateful Python `gh` stands in for GitHub: it keeps releases/assets in a JSON
# file, records every call, and can fail an upload part-way or mutate state between reads. Nothing
# can reach the network.
#
# Covered: missing/blank/wrong-version notes, fresh release, idempotent public rerun, existing
# draft with missing assets (only the missing are uploaded), digest conflict, unexpected extra
# asset, interrupted upload + resume, authority/evidence revoked before promotion, missing /
# wrong-role / wrong-SHA / wrong-bundle recovery approval, a valid recovery, and the full public
# readback (title/body/state/assets/digests/tag target) negative controls.
#
# Run: bash scripts/ci/test-publish-kernel-candidate.sh
set -uo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

pass=0
fail=0
declare -a failures=()

# A stateful fake `gh`. State lives in $E10_STATE/state.json, calls in $E10_GH_CALLS.
cat > "$work/gh" <<'PY'
#!/usr/bin/env python3
import hashlib
import json
import os
import pathlib
import subprocess
import sys

state_path = pathlib.Path(os.environ["E10_STATE"]) / "state.json"
calls_path = pathlib.Path(os.environ["E10_GH_CALLS"])
doc = json.loads(state_path.read_text())
args = sys.argv[1:]


def record():
    with calls_path.open("a") as handle:
        handle.write(" ".join(args) + "\n")


def save():
    state_path.write_text(json.dumps(doc, indent=1))


def fail(message):
    print("mock-gh: " + message, file=sys.stderr)
    sys.exit(1)


def git(*git_args):
    return subprocess.check_output(["git", *git_args], text=True).strip()


def wire(rel):
    """GitHub returns assets as a list; the fixture state stores them by name."""
    out = {key: value for key, value in rel.items() if key != "assets"}
    out["assets"] = [dict({"name": name}, **info) for name, info in rel.get("assets", {}).items()]
    return out


def emit(payload, jq_filter):
    text = json.dumps(payload)
    if jq_filter:
        done = subprocess.run(["jq", "-r", jq_filter], input=text, text=True,
                              capture_output=True)
        if done.returncode != 0:
            fail("jq rejected %r: %s" % (jq_filter, done.stderr.strip()))
        sys.stdout.write(done.stdout)
    else:
        sys.stdout.write(text)
    sys.exit(0)


record()

if args and args[0] == "api":
    rest = args[1:]
    path = None
    jq_filter = None
    slurp = False
    i = 0
    while i < len(rest):
        if rest[i] in ("--paginate", "-X", "GET"):
            i += 1
        elif rest[i] == "--slurp":
            slurp = True
            i += 1
        elif rest[i] == "--jq":
            jq_filter = rest[i + 1]
            i += 2
        elif rest[i] == "--repo":
            i += 2
        else:
            path = rest[i]
            i += 1
    if path is None:
        fail("api: no path")
    if doc.get("api_fail") and doc["api_fail"] in path:
        fail("simulated API failure for " + path)
    if path.startswith("repos/") and "/releases?per_page=100" in path:
        releases = [wire(r) for r in doc["releases"].values()]
        emit([releases] if slurp else {"total_count": len(releases)}, jq_filter)
    if "/releases/tags/" in path:
        tag = path.rsplit("/releases/tags/", 1)[1]
        if tag not in doc["releases"] or doc["releases"][tag].get("draft"):
            fail("release %s not found" % tag)
        emit(wire(doc["releases"][tag]), jq_filter)
    if "/releases/" in path and path.rsplit("/releases/", 1)[1].isdigit():
        rid = int(path.rsplit("/releases/", 1)[1])
        rel = next((r for r in doc["releases"].values() if r["id"] == rid), None)
        if rel is None:
            fail("release id %s not found" % rid)
        emit(wire(rel), jq_filter)
    if "/git/ref/tags/" in path:
        tag = path.rsplit("/git/ref/tags/", 1)[1]
        try:
            sha = git("rev-parse", "refs/tags/" + tag)
            kind = git("cat-file", "-t", sha)
        except subprocess.CalledProcessError:
            fail("no tag ref for " + tag)
        emit({"object": {"sha": sha, "type": kind}}, jq_filter)
    if "/git/tags/" in path:
        obj = path.rsplit("/git/tags/", 1)[1]
        try:
            peeled = git("rev-parse", obj + "^{commit}")
        except subprocess.CalledProcessError:
            fail("annotated tag object %s cannot be dereferenced" % obj)
        emit({"object": {"sha": peeled, "type": "commit"}}, jq_filter)
    fail("unsupported api path " + path)

if args and args[0] == "release" and len(args) > 1:
    if args[1] == "create":
        tag = args[2]
        if tag in doc["releases"]:
            fail("release %s already exists" % tag)
        if "--draft" not in args:
            fail("create fixture only supports --draft")
        title = args[args.index("--title") + 1] if "--title" in args else tag
        notes = pathlib.Path(args[args.index("--notes-file") + 1]).read_text()
        try:
            git("rev-parse", "refs/tags/" + tag)
        except subprocess.CalledProcessError:
            fail("--verify-tag: tag %s does not exist" % tag)
        doc["next_id"] = doc.get("next_id", 1) + 1
        doc["releases"][tag] = {
            "id": doc["next_id"],
            "tag_name": tag,
            "name": title,
            "body": notes,
            "draft": True,
            "prerelease": False,
            "assets": {},
            "html_url": "https://example.invalid/releases/tag/" + tag,
        }
        save()
        emit({"id": doc["next_id"], "html_url": doc["releases"][tag]["html_url"]}, None)
    if args[1] == "upload":
        tag = args[2]
        if tag not in doc["releases"]:
            fail("release %s not found" % tag)
        paths = [a for a in args[3:] if not a.startswith("--")]
        remaining = doc.get("fail_upload_after")
        for path in paths:
            if remaining == 0:
                doc["fail_upload_after"] = None
                save()
                fail("simulated upload interruption")
            p = pathlib.Path(path)
            data = p.read_bytes()
            doc["releases"][tag]["assets"][p.name] = {
                "digest": "sha256:" + hashlib.sha256(data).hexdigest(),
                "size": len(data),
            }
            if remaining is not None:
                remaining -= 1
                doc["fail_upload_after"] = remaining
        doc["fail_upload_after"] = None
        save()
        emit("", None)
    if args[1] == "edit":
        tag = args[2]
        if tag not in doc["releases"]:
            fail("release %s not found" % tag)
        if "--draft=false" in args:
            doc["releases"][tag]["draft"] = False
        if "--prerelease=false" in args:
            doc["releases"][tag]["prerelease"] = False
        save()
        emit("", None)
    if args[1] == "view":
        tag = args[2]
        if tag not in doc["releases"]:
            fail("release %s not found" % tag)
        emit(wire(doc["releases"][tag]), None)

fail("unsupported gh invocation: " + " ".join(args))
PY
chmod +x "$work/gh"

note_heading="## [v0.1.59](https://example.invalid/releases/tag/v0.1.59) — 2026-12-24"
note_body="Reviewed release notes for 0.1.59.

- Fixed the shared publisher.
- Added the recovery approval binding."

new_case() {
  CASE="$1"
  FIXTURE="$work/$CASE"
  STATE="$FIXTURE/state"
  GHCALLS="$FIXTURE/gh-calls.log"
  EVIDENCE_LOG="$FIXTURE/evidence-calls.log"
  mkdir -p "$FIXTURE/release" "$FIXTURE/upload" "$FIXTURE/scripts/ci" "$STATE" "$FIXTURE/bin"
  cp "$repo_root/scripts/ci/lib.sh" "$FIXTURE/scripts/ci/lib.sh"
  cp "$repo_root/scripts/ci/release-artifacts.sh" "$FIXTURE/scripts/ci/release-artifacts-real.sh"
  cp "$repo_root/scripts/ci/release-approval.sh" "$FIXTURE/scripts/ci/release-approval.sh"
  cp "$repo_root/scripts/ci/release-notes.py" "$FIXTURE/scripts/ci/release-notes.py"
  cp "$repo_root/scripts/ci/publish-kernel-candidate.sh" "$FIXTURE/scripts/ci/publish-kernel-candidate.sh"
  cp "$work/gh" "$FIXTURE/bin/gh"

  # The real evidence-state reader is exercised by test-release-artifacts.sh (E09). Here it is
  # replaced by a stub that records the call and can fail on a chosen invocation, which is how
  # "a later same-SHA failure appeared after the draft was uploaded" is simulated.
  cat > "$FIXTURE/scripts/ci/release-artifacts.sh" <<'WRAP'
#!/usr/bin/env bash
if [ "${1:-}" = "evidence-state" ]; then
  printf 'evidence-state %s\n' "$*" >> "${E10_EVIDENCE_LOG:?}"
  rec_run=""; rec_attempt=""; prev=""
  for a in "$@"; do
    case "$prev" in
      --recovery-run) rec_run="$a" ;;
      --recovery-attempt) rec_attempt="$a" ;;
    esac
    prev="$a"
  done
  if [ -n "${E10_EXPECT_RECOVERY_RUN:-}" ] && { [ "$rec_run" != "$E10_EXPECT_RECOVERY_RUN" ] || [ "$rec_attempt" != "${E10_EXPECT_RECOVERY_ATTEMPT:-}" ]; }; then
    echo "FAIL: evidence-state: recovery identity mismatch (got run='$rec_run' attempt='$rec_attempt', expected '$E10_EXPECT_RECOVERY_RUN'/'${E10_EXPECT_RECOVERY_ATTEMPT:-}')" >&2
    exit 1
  fi
  if [ "${E10_FORBID_RECOVERY_ARGS:-}" = 1 ] && { [ -n "$rec_run" ] || [ -n "$rec_attempt" ]; }; then
    echo "FAIL: evidence-state: recovery args are not valid for a tagged recovery" >&2
    exit 1
  fi
  n=0
  [ -f "${E10_STATE:?}/evidence-count" ] && n="$(cat "$E10_STATE/evidence-count")"
  n=$((n + 1))
  printf '%s\n' "$n" > "$E10_STATE/evidence-count"
  if [ -n "${E10_EVIDENCE_FAIL_ON:-}" ] && [ "$n" = "$E10_EVIDENCE_FAIL_ON" ]; then
    echo "FAIL: evidence-state: ${E10_EVIDENCE_FAIL_TEXT:-simulated latest-attempt failure}" >&2
    exit 1
  fi
  # Simulate a newer same-SHA Linux failure arriving while this evidence-state query runs:
  # evidence-state still succeeds, but the frozen-plan re-check that follows must revoke reuse.
  if [ -n "${E10_EVIDENCE_REVOKE_PLAN_ON:-}" ] && [ "$n" = "$E10_EVIDENCE_REVOKE_PLAN_ON" ]; then
    printf 'revoked\n' > "$E10_STATE/reuse-plan-revoked"
  fi
  out=""
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --out) out="$2"; shift 2 ;;
      *) shift ;;
    esac
  done
  [ -z "$out" ] || printf '%s\n' '{"schema":1,"kind":"live-evidence-state","workflows":[]}' > "$out"
  exit 0
fi
if [ "${1:-}" = "producer-reuse-recheck" ]; then
  printf 'producer-reuse-recheck %s\n' "$*" >> "${E10_EVIDENCE_LOG:?}"
  n=0
  [ -f "${E10_STATE:?}/reuse-plan-count" ] && n="$(cat "$E10_STATE/reuse-plan-count")"
  n=$((n + 1))
  printf '%s\n' "$n" > "$E10_STATE/reuse-plan-count"
  if [ -f "${E10_STATE:?}/reuse-plan-revoked" ]; then
    echo "FAIL: producer-reuse-recheck: simulated latest exact-SHA failure" >&2
    exit 1
  fi
  if [ -n "${E10_REUSE_PLAN_FAIL_ON:-}" ] && [ "$n" = "$E10_REUSE_PLAN_FAIL_ON" ]; then
    echo "FAIL: producer-reuse-recheck: simulated latest exact-SHA failure" >&2
    exit 1
  fi
  if [ -n "${E10_REUSE_PLAN_EXPECT:-}" ] && ! printf '%s' "$*" | grep -Fq -- "$E10_REUSE_PLAN_EXPECT"; then
    echo "FAIL: producer-reuse-recheck: expected the frozen plan path in args: $*" >&2
    exit 1
  fi
  echo "PASS: producer-reuse-recheck stub"
  exit 0
fi
exec bash "$(dirname "$0")/release-artifacts-real.sh" "$@"
WRAP
  chmod +x "$FIXTURE/scripts/ci/release-artifacts.sh" "$FIXTURE/scripts/ci/release-artifacts-real.sh" \
    "$FIXTURE/scripts/ci/release-approval.sh" "$FIXTURE/scripts/ci/publish-kernel-candidate.sh" \
    "$FIXTURE/scripts/ci/release-notes.py"

  printf '0.1.59\n' > "$FIXTURE/release/JIEJIE_VERSION"
  printf '{"schema":1,"release_version":"0.1.59"}\n' > "$FIXTURE/release/source-lock.json"
  printf 'linux payload\n' > "$FIXTURE/upload/jiejie-sing-box-linux-amd64-v0.1.59.tar.gz"
  printf 'macos payload\n' > "$FIXTURE/upload/jiejie-sing-box-macos-arm64-v0.1.59.tar.gz"
  printf 'windows payload\n' > "$FIXTURE/upload/Jiejiebox-v0.1.59-windows-x64.exe"
  (cd "$FIXTURE/upload" && sha256sum \
    jiejie-sing-box-linux-amd64-v0.1.59.tar.gz \
    jiejie-sing-box-macos-arm64-v0.1.59.tar.gz \
    Jiejiebox-v0.1.59-windows-x64.exe > SHA256SUMS)
  {
    printf '# Changelog\n\n'
    printf '%s\n\n%s\n\n' "$note_heading" "$note_body"
    printf '## [v0.1.58](https://example.invalid/releases/tag/v0.1.58) — 2026-12-01\n\nOlder notes.\n'
  } > "$FIXTURE/CHANGELOG.md"

  git -C "$FIXTURE" init -q
  git -C "$FIXTURE" config user.email fixture@example.invalid
  git -C "$FIXTURE" config user.name fixture
  git -C "$FIXTURE" config commit.gpgsign false
  git -C "$FIXTURE" config tag.gpgsign false
  git -C "$FIXTURE" add -A
  git -C "$FIXTURE" commit -qm fixture
  git -C "$FIXTURE" init -q --bare "$FIXTURE/remote.git"
  git -C "$FIXTURE" remote add origin "$FIXTURE/remote.git"
  SHA="$(git -C "$FIXTURE" rev-parse HEAD)"
  BUNDLE="$(sha256sum "$FIXTURE/upload/SHA256SUMS" | cut -d' ' -f1)"
  : > "$FIXTURE/gh-calls.log"
  : > "$FIXTURE/evidence-calls.log"
  printf '{"schema":1,"releases":{},"next_id":0}\n' > "$STATE/state.json"
}

# add_release_tag pushes v0.1.59 at the fixture commit (tagged recovery needs an existing tag).
add_release_tag() {
  git -C "$FIXTURE" tag -a v0.1.59 -m "fixture release" "$SHA"
  git -C "$FIXTURE" push -q origin refs/tags/v0.1.59
}

# add_approval <candidate|recovery> [workflows-json] [bundle-override] [candidate-sha-override]
add_approval() {
  local kind="$1"
  local workflows="${2:-}" bundle="${3:-$BUNDLE}" candidate="${4:-$SHA}"
  python3 - "$FIXTURE" "$kind" "$workflows" "$bundle" "$candidate" <<'PY'
import json
import pathlib
import subprocess
import sys

fixture, kind, workflows, bundle, candidate = sys.argv[1:6]
sha = candidate
evidence = [
    {"workflow": "verify.yml", "run_id": 11, "run_attempt": 1, "head_sha": sha,
     "conclusion": "success"},
    {"workflow": "release-contract-verify.yml", "run_id": 12, "run_attempt": 1,
     "head_sha": sha, "conclusion": "success"},
    {"workflow": "native-macos.yml", "run_id": 13, "run_attempt": 1, "head_sha": sha,
     "conclusion": "success", "job_id": 131, "job_name": "Release macOS unit suite and Naive UoT contract",
     "job_conclusion": "success", "job_status": "completed",
     "steps": [
         {"name": "release macOS unit suite (Darwin tags)", "conclusion": "success", "status": "completed"},
         {"name": "the UoT write contract under the shipped Darwin profile", "conclusion": "success", "status": "completed"},
     ]},
]
blob = subprocess.check_output(
    ["git", "-C", fixture, "rev-parse", "HEAD:release/source-lock.json"], text=True).strip()
record = {
    "schema": 1,
    "version": "0.1.59",
    "candidate_sha": candidate,
    "source_lock_blob": blob,
    "verdict": "pass",
    "reviewer": "fixture-reviewer",
    "review_source": "review fixture",
    "approved_at": "2026-12-24T00:00:00Z",
    "workflows": json.loads(workflows) if workflows else
                 (["release.yml"] if kind == "recovery" else ["kernel-release.yml", "apple-testflight.yml"]),
    "evidence": evidence,
    "client_plan": {"satelite": "0.1.59", "ios_testflight": "0.1.59", "macos_testflight": "0.1.59"},
}
if kind == "recovery":
    record.update({
        "kind": "recovery",
        "tag": "v0.1.59",
        "tag_sha": candidate,
        "bundle_sha256": bundle,
    })
    ref = "release-approval/recovery-v0.1.59"
else:
    ref = "release-approval/v0.1.59"
path = pathlib.Path(fixture) / (kind + "-record.json")
path.write_text(json.dumps(record))
PY
  if [ "$kind" = recovery ]; then
    git -C "$FIXTURE" tag -a "release-approval/recovery-v0.1.59" -F "$FIXTURE/recovery-record.json"
    git -C "$FIXTURE" push -q origin refs/tags/release-approval/recovery-v0.1.59
  else
    git -C "$FIXTURE" tag -a "release-approval/v0.1.59" -F "$FIXTURE/candidate-record.json"
    git -C "$FIXTURE" push -q origin refs/tags/release-approval/v0.1.59
  fi
}

# run_publisher <candidate|recovery> [extra ENV=VALUE ...]
run_publisher() {
  local mode="$1"
  shift
  local -a extra=("$@")
  OUT="$(
    cd "$FIXTURE" || exit 1
    env -u RELEASE_EXTRA_PLATFORMS -u RELEASE_SFA_APK \
      PATH="$FIXTURE/bin:$PATH" \
      GITHUB_REPOSITORY=owner/repo \
      GITHUB_SHA="$SHA" \
      VERSION=0.1.59 \
      BUNDLE_HASHES="$BUNDLE" \
      GITHUB_STEP_SUMMARY="$FIXTURE/step-summary.txt" \
      RELEASE_SELF_SIGN_IPA=false \
      E10_STATE="$STATE" \
      E10_GH_CALLS="$GHCALLS" \
      E10_EVIDENCE_LOG="$EVIDENCE_LOG" \
      ${extra[@]+"${extra[@]}"} \
      bash scripts/ci/publish-kernel-candidate.sh --mode "$mode" 2>&1
    printf '\nexit=%d\n' "$?"
  )"
  CODE="$(printf '%s\n' "$OUT" | sed -n 's/^exit=\([0-9][0-9]*\)$/\1/p' | tail -1)"
}

ok_case() {
  local name="$1"
  pass=$((pass + 1))
  printf 'ok   %s\n' "$name"
}

bad_case() {
  local name="$1" detail="$2"
  fail=$((fail + 1))
  failures+=("$name")
  printf 'FAIL %s\n    %s\n' "$name" "$detail" >&2
  printf '%s\n' "$OUT" | tail -8 | sed 's/^/    | /' >&2
}

expect_exit() { # <name> <want> <text>
  local name="$1" want="$2" text="$3"
  if [ "$CODE" != "$want" ]; then
    bad_case "$name" "wanted exit $want, got ${CODE:-<none>}"
    return
  fi
  if [ "$text" != "-" ] && [[ "$OUT" != *"$text"* ]]; then
    bad_case "$name" "wanted text '$text'"
    return
  fi
  ok_case "$name"
}

expect_gh_has() { # <name> <text>
  if grep -qF -- "$2" "$GHCALLS"; then ok_case "$1"; else bad_case "$1" "gh call log lacks '$2': $(tr '\n' '|' < "$GHCALLS")"; fi
}

expect_gh_lacks() { # <name> <text>
  if grep -qF -- "$2" "$GHCALLS"; then bad_case "$1" "gh call log unexpectedly has '$2': $(tr '\n' '|' < "$GHCALLS")"; else ok_case "$1"; fi
}

# assert_state <name> <python expression over `doc` (state), `fixture`, `sha`, `bundle`>
assert_state() {
  local name="$1" expr="$2"
  if python3 - "$STATE/state.json" "$FIXTURE" "$SHA" "$BUNDLE" "$expr" <<'PY'
import json
import hashlib
import pathlib
import sys

doc = json.loads(pathlib.Path(sys.argv[1]).read_text())
fixture = pathlib.Path(sys.argv[2])
sha = sys.argv[3]
bundle = sys.argv[4]
rel = doc["releases"].get("v0.1.59")
upload = fixture / "upload"
parts = (fixture / "CHANGELOG.md").read_text().split("## [v0.1.59]", 1)
if len(parts) == 2:
    notes = parts[1].split("\n", 1)[1].split("\n## [", 1)[0].strip() + "\n"
else:
    # Historical-notes fixtures have no CHANGELOG section for this version; assertions that need
    # the body use a literal instead of `notes`.
    notes = ""
def digest(name):
    return "sha256:" + hashlib.sha256((upload / name).read_bytes()).hexdigest()
ok = eval(sys.argv[5])
if not ok:
    print("state assertion failed; release=%r body=%r" % (rel, rel.get("body") if rel else None), file=sys.stderr)
    sys.exit(1)
PY
  then ok_case "$name"; else bad_case "$name" "state assertion failed: $expr"; fi
}

echo "publish-kernel-candidate shared-publisher fixtures"
echo

# ---------------------------------------------------------------------------
# 1. Notes gate: missing section, blank section, wrong version — no gh call at all.
# ---------------------------------------------------------------------------
new_case notes-missing
add_approval candidate
python3 - "$FIXTURE/CHANGELOG.md" <<'PY'
import sys, pathlib
p = pathlib.Path(sys.argv[1])
p.write_text("# Changelog\n\n## [v0.1.58](x) — 2026-12-01\n\nOlder notes.\n")
PY
run_publisher candidate
expect_exit "notes: missing section refused before any gh call" 1 "has no '## [v0.1.59]"
if [ -s "$GHCALLS" ]; then bad_case "notes: missing section made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "notes: missing section made no GitHub call"; fi

new_case notes-blank
add_approval candidate
python3 - "$FIXTURE/CHANGELOG.md" <<'PY'
import sys, pathlib
p = pathlib.Path(sys.argv[1])
p.write_text("# Changelog\n\n## [v0.1.59](https://example.invalid/releases/tag/v0.1.59) — 2026-12-24\n   \n\t\n\n## [v0.1.58](x)\n\nold\n")
PY
run_publisher candidate
expect_exit "notes: blank section refused" 1 "has no body"
if [ -s "$GHCALLS" ]; then bad_case "notes: blank section made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "notes: blank section made no GitHub call"; fi

new_case notes-wrong-version
python3 - "$FIXTURE/CHANGELOG.md" <<'PY'
import sys, pathlib
p = pathlib.Path(sys.argv[1])
p.write_text("# Changelog\n\n## [v0.1.58](x) — 2026-12-01\n\nOnly the old version is here.\n")
PY
add_approval candidate
run_publisher candidate
expect_exit "notes: wrong version (only v0.1.58) refused" 1 "has no '## [v0.1.59]"
if [ -s "$GHCALLS" ]; then bad_case "notes: wrong version made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "notes: wrong version made no GitHub call"; fi

# Direct extractor controls: the body is the reviewed section without its heading; --check
# accepts that exact text and refuses another; duplicate sections are refused.
if python3 - "$work" "$repo_root" <<'PY'
import pathlib, subprocess, sys
work = pathlib.Path(sys.argv[1]); root = pathlib.Path(sys.argv[2])
changelog = work / "extractor.md"; out = work / "extracted.md"
changelog.write_text("# Changelog\n\n## [v0.1.59](x) — 2026-12-24\n\nLine one.\n\n- Item.\n\n## [v0.1.58](y) — 2026-12-01\n\nOld.\n")
tool = str(root / "scripts/ci/release-notes.py")
r = subprocess.run([sys.executable, tool, "--changelog", str(changelog), "--version", "0.1.59", "--out", str(out)], capture_output=True, text=True)
assert r.returncode == 0, r.stderr
body = out.read_text()
assert body == "Line one.\n\n- Item.\n", repr(body)
assert "## [v0.1.59]" not in body
r = subprocess.run([sys.executable, tool, "--changelog", str(changelog), "--version", "0.1.59", "--check", str(out)], capture_output=True, text=True)
assert r.returncode == 0, r.stderr
bad = work / "bad-notes.md"; bad.write_text("unrelated notes\n")
r = subprocess.run([sys.executable, tool, "--changelog", str(changelog), "--version", "0.1.59", "--check", str(bad)], capture_output=True, text=True)
assert r.returncode != 0 and "does not match" in r.stderr, (r.returncode, r.stderr)
changelog.write_text("# Changelog\n\n## [v0.1.59](x)\n\nOne.\n\n## [v0.1.59](x)\n\nTwo.\n")
r = subprocess.run([sys.executable, tool, "--changelog", str(changelog), "--version", "0.1.59"], capture_output=True, text=True)
assert r.returncode != 0 and "exactly one" in r.stderr, (r.returncode, r.stderr)
PY
then ok_case "notes: extractor returns the section body without heading, --check compares it, duplicates refused"; else bad_case "notes: extractor controls" "see stderr"; fi

# ---------------------------------------------------------------------------
# 2. Fresh candidate release, idempotent public rerun.
# ---------------------------------------------------------------------------
new_case candidate-happy
add_approval candidate
run_publisher candidate
expect_exit "candidate: fresh release publishes" 0 "PASS: the published release v0.1.59"
if grep -q -- '--recovery-run' "$EVIDENCE_LOG"; then
  bad_case "candidate: standalone evidence is checked without inventing an in-run recovery identity" "$(cat "$EVIDENCE_LOG")"
else
  ok_case "candidate: standalone evidence is checked without inventing an in-run recovery identity"
fi
assert_state "candidate: public stable release has notes, exact assets and digests" \
  "rel and rel['draft'] is False and rel['prerelease'] is False and rel['name'] == 'v0.1.59' and rel['body'].strip() == notes.strip() and set(rel['assets']) == {'jiejie-sing-box-linux-amd64-v0.1.59.tar.gz','jiejie-sing-box-macos-arm64-v0.1.59.tar.gz','Jiejiebox-v0.1.59-windows-x64.exe','SHA256SUMS'} and all(rel['assets'][n]['digest'] == digest(n) for n in rel['assets'])"
expect_gh_has "candidate: draft was created once" "release create v0.1.59"
expect_gh_has "candidate: assets were uploaded" "release upload v0.1.59"
expect_gh_has "candidate: draft was promoted" "release edit v0.1.59 --draft=false --prerelease=false"
if grep -q -- "--clobber" "$GHCALLS"; then bad_case "candidate: never overwrites assets" "clobber present"; else ok_case "candidate: never overwrites assets"; fi
if grep -q "gh release delete" "$OUT"; then bad_case "candidate: never deletes assets" "delete present"; else ok_case "candidate: never deletes assets"; fi

: > "$GHCALLS"
run_publisher candidate
expect_exit "candidate: rerun on a public release is idempotent" 0 "already exists and is public"
if grep -qE "release (create|upload|edit)" "$GHCALLS"; then bad_case "candidate: idempotent rerun writes nothing" "calls: $(tr '\n' '|' < "$GHCALLS")"; else ok_case "candidate: idempotent rerun writes nothing"; fi

# 2b. E10 review-028: the frozen producer reuse plan is part of the candidate-mode publisher
# authority check — before the first write and again immediately before gh release edit --draft=false.
new_case candidate-reuse-plan
add_approval candidate
printf '{"schema":1}\n' > "$FIXTURE/reuse-plan.json"
run_publisher candidate RELEASE_REUSE_PLAN="$FIXTURE/reuse-plan.json" E10_REUSE_PLAN_EXPECT="$FIXTURE/reuse-plan.json"
expect_exit "reuse-plan: a candidate with a valid frozen reuse plan still publishes" 0 "PASS: the published release v0.1.59"
if [ "$(grep -c '^producer-reuse-recheck' "$EVIDENCE_LOG")" -eq 2 ]; then
  ok_case "reuse-plan: publisher re-checked the frozen plan before its first write and before promotion"
else
  bad_case "reuse-plan: publisher re-checked the frozen plan before its first write and before promotion" "$(cat "$EVIDENCE_LOG")"
fi
if [ "$(awk '{print $1}' "$EVIDENCE_LOG" | paste -sd' ' -)" = "evidence-state producer-reuse-recheck evidence-state producer-reuse-recheck" ]; then
  ok_case "reuse-plan: each authority check runs evidence-state first, then the frozen-plan re-check"
else
  bad_case "reuse-plan: each authority check runs evidence-state first, then the frozen-plan re-check" "$(cat "$EVIDENCE_LOG")"
fi

new_case candidate-reuse-plan-first-fails
add_approval candidate
printf '{"schema":1}\n' > "$FIXTURE/reuse-plan.json"
run_publisher candidate RELEASE_REUSE_PLAN="$FIXTURE/reuse-plan.json" E10_REUSE_PLAN_FAIL_ON=1
expect_exit "reuse-plan: a revoked plan at the first authority check blocks before any tag or draft write" 1 "simulated latest exact-SHA failure"
if [ -s "$GHCALLS" ]; then bad_case "reuse-plan: first-check revocation made no GitHub write" "calls: $(cat "$GHCALLS")"; else ok_case "reuse-plan: first-check revocation made no GitHub write"; fi

new_case candidate-reuse-plan-revoked
add_approval candidate
printf '{"schema":1}\n' > "$FIXTURE/reuse-plan.json"
run_publisher candidate RELEASE_REUSE_PLAN="$FIXTURE/reuse-plan.json" E10_REUSE_PLAN_FAIL_ON=2
expect_exit "reuse-plan: a new same-SHA failure after the draft was written blocks promotion" 1 "simulated latest exact-SHA failure"
assert_state "reuse-plan: a revoked plan keeps the draft unpublished (draft preserved, not deleted)" "rel and rel['draft'] is True and rel['prerelease'] is False and len(rel['assets']) == 4"
expect_gh_has "reuse-plan: the draft had already been written before revocation" "release upload v0.1.59"
if grep -qF "release edit" "$GHCALLS"; then bad_case "reuse-plan: a revoked plan never promotes the draft" "release edit was called"; else ok_case "reuse-plan: a revoked plan never promotes the draft"; fi
if grep -q "gh release delete" "$OUT"; then bad_case "reuse-plan: a revoked plan never deletes the draft" "delete present"; else ok_case "reuse-plan: a revoked plan never deletes the draft"; fi

# review-029: a newer same-SHA Linux failure that appears while the second evidence-state query is
# running must still be caught. evidence-state succeeds (it knows nothing about the Linux run), and
# the frozen-plan re-check placed AFTER it is the last check before promotion must fail.
new_case candidate-reuse-plan-revoked-during-evidence
add_approval candidate
printf '{"schema":1}\n' > "$FIXTURE/reuse-plan.json"
run_publisher candidate RELEASE_REUSE_PLAN="$FIXTURE/reuse-plan.json" E10_EVIDENCE_REVOKE_PLAN_ON=2
expect_exit "reuse-plan: a Linux failure during evidence-state blocks promotion" 1 "simulated latest exact-SHA failure"
assert_state "reuse-plan: a revocation during evidence-state keeps the draft unpublished" "rel and rel['draft'] is True and rel['prerelease'] is False and len(rel['assets']) == 4"
expect_gh_has "reuse-plan: the draft had already been written before the evidence-state revocation" "release upload v0.1.59"
if grep -qF "release edit" "$GHCALLS"; then bad_case "reuse-plan: a revocation during evidence-state never promotes" "release edit was called"; else ok_case "reuse-plan: a revocation during evidence-state never promotes"; fi
if grep -q "gh release delete" "$OUT"; then bad_case "reuse-plan: a revocation during evidence-state never deletes the draft" "delete present"; else ok_case "reuse-plan: a revocation during evidence-state never deletes the draft"; fi
if [ "$(wc -l < "$EVIDENCE_LOG")" -eq 4 ] && [ "$(awk '{print $1}' "$EVIDENCE_LOG" | paste -sd' ' -)" = "evidence-state producer-reuse-recheck evidence-state producer-reuse-recheck" ]; then
  ok_case "reuse-plan: evidence-state succeeded before the last pre-promotion frozen-plan re-check"
else
  bad_case "reuse-plan: evidence-state succeeded before the last pre-promotion frozen-plan re-check" "$(cat "$EVIDENCE_LOG")"
fi

# 3. Live evidence re-check before promotion: a later same-SHA failure revokes green.
new_case evidence-revoked
add_approval candidate
run_publisher candidate E10_EVIDENCE_FAIL_ON=2
expect_exit "evidence: later failure before promotion blocks publication" 1 "simulated latest-attempt failure"
assert_state "evidence: failed recheck leaves the release a draft" "rel and rel['draft'] is True and rel['prerelease'] is False"
if grep -qF "release edit" "$GHCALLS"; then bad_case "evidence: revoked green never promotes" "edit was called"; else ok_case "evidence: revoked green never promotes"; fi
if [ "$(grep -c '^evidence-state' "$EVIDENCE_LOG")" -ge 2 ]; then ok_case "evidence: authority was re-read immediately before promotion"; else bad_case "evidence: authority re-read before promotion" "only $(wc -l < "$EVIDENCE_LOG") call(s)"; fi

new_case evidence-first-fails
add_approval candidate
run_publisher candidate E10_EVIDENCE_FAIL_ON=1
expect_exit "evidence: failure at first check blocks before any GitHub write" 1 "simulated latest-attempt failure"
if [ -s "$GHCALLS" ]; then bad_case "evidence: no gh call before first evidence pass" "calls: $(cat "$GHCALLS")"; else ok_case "evidence: no gh call before first evidence pass"; fi
if git -C "$FIXTURE" ls-remote --exit-code --refs origin refs/tags/v0.1.59 >/dev/null 2>&1; then bad_case "evidence: no tag was pushed before evidence passed" "tag exists"; else ok_case "evidence: no tag was pushed before evidence passed"; fi

# ---------------------------------------------------------------------------
# 4. Existing draft: only missing assets are added; conflicts/extras never overwritten.
# ---------------------------------------------------------------------------
new_case draft-resume
add_approval candidate
python3 - "$FIXTURE" "$STATE/state.json" <<'PY'
import json, pathlib, sys, hashlib
fixture = pathlib.Path(sys.argv[1]); state = pathlib.Path(sys.argv[2])
doc = json.loads(state.read_text())
# one correct asset already present (computed from the real upload)
p = fixture / "upload" / "jiejie-sing-box-linux-amd64-v0.1.59.tar.gz"
doc["releases"]["v0.1.59"] = {"id": 7, "tag_name": "v0.1.59", "name": "v0.1.59",
    "body": "Reviewed release notes for 0.1.59.\n\n- Fixed the shared publisher.\n- Added the recovery approval binding.\n",
    "draft": True, "prerelease": False, "assets": {
        p.name: {"digest": "sha256:" + hashlib.sha256(p.read_bytes()).hexdigest(), "size": p.stat().st_size}},
    "html_url": "https://example.invalid/releases/tag/v0.1.59"}
state.write_text(json.dumps(doc))
PY
run_publisher candidate
expect_exit "draft: existing partial draft resumes to public" 0 "PASS: the published release v0.1.59"
assert_state "draft: final release carries the complete asset set" "rel and rel['draft'] is False and len(rel['assets']) == 4"
upload_line="$(grep -F 'release upload v0.1.59' "$GHCALLS" | tail -1)"
if [[ "$upload_line" != *"jiejie-sing-box-linux-amd64-v0.1.59.tar.gz"* ]]; then ok_case "draft: existing asset was not uploaded again"; else bad_case "draft: only missing assets uploaded" "$upload_line"; fi
if [[ "$upload_line" == *"Jiejiebox-v0.1.59-windows-x64.exe"* ]]; then ok_case "draft: missing installers were uploaded"; else bad_case "draft: missing assets were uploaded" "$upload_line"; fi
expect_gh_lacks "draft: an existing draft is not recreated" "release create"

new_case draft-digest-conflict
add_approval candidate
python3 - "$STATE/state.json" <<'PY'
import json, pathlib, sys
state = pathlib.Path(sys.argv[1]); doc = json.loads(state.read_text())
doc["releases"]["v0.1.59"] = {"id": 7, "tag_name": "v0.1.59", "name": "v0.1.59", "body": "Reviewed release notes for 0.1.59.\n\n- Fixed the shared publisher.\n- Added the recovery approval binding.\n", "draft": True, "prerelease": False,
    "assets": {"jiejie-sing-box-linux-amd64-v0.1.59.tar.gz": {"digest": "sha256:" + "0" * 64, "size": 1}},
    "html_url": "https://example.invalid/releases/tag/v0.1.59"}
state.write_text(json.dumps(doc))
PY
run_publisher candidate
expect_exit "draft: conflicting digest refuses without overwrite" 1 "has digest sha256:0000"
expect_gh_lacks "draft: digest conflict uploads nothing" "release upload"
expect_gh_lacks "draft: digest conflict does not promote" "release edit"

new_case draft-extra-asset
add_approval candidate
python3 - "$STATE/state.json" <<'PY'
import json, pathlib, sys
state = pathlib.Path(sys.argv[1]); doc = json.loads(state.read_text())
doc["releases"]["v0.1.59"] = {"id": 7, "tag_name": "v0.1.59", "name": "v0.1.59", "body": "Reviewed release notes for 0.1.59.\n\n- Fixed the shared publisher.\n- Added the recovery approval binding.\n", "draft": True, "prerelease": False,
    "assets": {"stale-artifact.bin": {"digest": "sha256:" + "1" * 64, "size": 1}},
    "html_url": "https://example.invalid/releases/tag/v0.1.59"}
state.write_text(json.dumps(doc))
PY
run_publisher candidate
expect_exit "draft: unexpected existing asset refuses" 1 "carries asset(s) the public contract does not produce"
expect_gh_lacks "draft: unexpected asset uploads nothing" "release upload"
expect_gh_lacks "draft: unexpected asset does not promote" "release edit"

# ---------------------------------------------------------------------------
# 5. Interrupted upload leaves a draft; the next invocation adds only the remainder.
# ---------------------------------------------------------------------------
new_case interrupted-draft
add_approval candidate
python3 - "$STATE/state.json" <<'PY'
import json, pathlib, sys
p = pathlib.Path(sys.argv[1]); doc = json.loads(p.read_text()); doc["fail_upload_after"] = 1; p.write_text(json.dumps(doc))
PY
run_publisher candidate
expect_exit "interrupted: upload failure exits non-zero" 1 "simulated upload interruption"
assert_state "interrupted: a resumable draft remains, not public" "rel and rel['draft'] is True and len(rel['assets']) == 1"
: > "$GHCALLS"
run_publisher candidate
expect_exit "interrupted: rerun completes the draft" 0 "PASS: the published release v0.1.59"
assert_state "interrupted: complete public release after resume" "rel and rel['draft'] is False and len(rel['assets']) == 4"
upload_line="$(grep -F 'release upload v0.1.59' "$GHCALLS" | tail -1)"
if [[ "$upload_line" != *"release upload v0.1.59 upload/jiejie-sing-box-linux-amd64-v0.1.59.tar.gz"* ]]; then ok_case "interrupted: resume does not re-upload the already-present asset"; else bad_case "interrupted: resume uploads only remaining assets" "$upload_line"; fi
expect_gh_lacks "interrupted: resume does not recreate the draft" "release create"

# ---------------------------------------------------------------------------
# 6. Reading the public release back: every member of the contract is checked.
# ---------------------------------------------------------------------------
new_case readback-negative
add_approval candidate
run_publisher candidate
expect_exit "readback: baseline publisher success" 0 "PASS: the published release v0.1.59"
python3 "$repo_root/scripts/ci/release-notes.py" --changelog "$FIXTURE/CHANGELOG.md" --version 0.1.59 --out "$FIXTURE/notes.md"
cp "$STATE/state.json" "$work/readback-good.json"
# mutate <python snippet>; expected exit, expected text
readback_case() {
  local name="$1" snippet="$2" text="$3"
  python3 - "$work/readback-good.json" "$STATE/state.json" "$snippet" <<'PY'
import json, pathlib, sys
doc = json.loads(pathlib.Path(sys.argv[1]).read_text())
rel = doc["releases"]["v0.1.59"]
exec(sys.argv[3])
pathlib.Path(sys.argv[2]).write_text(json.dumps(doc))
PY
  local out rc=0
  out="$(cd "$FIXTURE" && env -u RELEASE_EXTRA_PLATFORMS -u RELEASE_SFA_APK PATH="$FIXTURE/bin:$PATH" E10_STATE="$STATE" E10_GH_CALLS="$GHCALLS" \
    RELEASE_SELF_SIGN_IPA=false \
    bash scripts/ci/release-artifacts-real.sh verify-public-release --repo owner/repo --tag v0.1.59 \
      --version 0.1.59 --dir upload --notes-file notes.md --expect-draft false --tag-sha "$SHA" \
      --release-id "$(jq -r '.releases["v0.1.59"].id' "$STATE/state.json")" 2>&1)" || rc=$?
  if [ "$rc" -eq 0 ]; then bad_case "$name" "it SUCCEEDED; must fail"; return; fi
  if [[ "$out" != *"$text"* ]]; then
    printf '%s\n' "$out" | tail -3 >&2
    bad_case "$name" "refused for the wrong reason; wanted '$text'"
    return
  fi
  ok_case "$name"
}
readback_case "readback: empty body refused" "rel['body'] = '   '" "body is empty"
readback_case "readback: wrong body refused" "rel['body'] = 'not the reviewed notes'" "does not match the reviewed release notes"
readback_case "readback: wrong title refused" "rel['name'] = 'v0.1.58'" "has title 'v0.1.58'"
readback_case "readback: draft state mismatch refused" "rel['draft'] = True" "is draft=true, expected draft=false"
readback_case "readback: prerelease refused" "rel['prerelease'] = True" "prerelease=true"
readback_case "readback: missing asset refused" "rel['assets'].pop('Jiejiebox-v0.1.59-windows-x64.exe')" "is missing asset(s)"
readback_case "readback: unexpected asset refused" "rel['assets']['extra.bin'] = {'digest': 'sha256:' + '2'*64, 'size': 1}" "carries asset(s) the public contract does not produce"
readback_case "readback: digest mismatch refused" "rel['assets']['Jiejiebox-v0.1.59-windows-x64.exe']['digest'] = 'sha256:' + '3'*64" "has digest sha256:3333"
readback_case "readback: missing API digest refused" "rel['assets']['Jiejiebox-v0.1.59-windows-x64.exe']['digest'] = None" "has no API SHA256 digest"
# wrong tag target: same release, but the expected tag commit is another SHA
cp "$work/readback-good.json" "$STATE/state.json"
rc=0
out="$(cd "$FIXTURE" && env -u RELEASE_EXTRA_PLATFORMS -u RELEASE_SFA_APK PATH="$FIXTURE/bin:$PATH" E10_STATE="$STATE" E10_GH_CALLS="$GHCALLS" \
  RELEASE_SELF_SIGN_IPA=false \
  bash scripts/ci/release-artifacts-real.sh verify-public-release --repo owner/repo --tag v0.1.59 \
    --version 0.1.59 --dir upload --notes-file notes.md --expect-draft false --tag-sha 0000000000000000000000000000000000000000 2>&1)" || rc=$?
if [[ "${out:-}" == *"resolves to commit"* ]]; then ok_case "readback: tag pointing at another commit refused"; else bad_case "readback: tag target refused" "${out:-<none>}"; fi

# ---------------------------------------------------------------------------
# 7. Tagged recovery authorization.
# ---------------------------------------------------------------------------
new_case recovery-missing-approval
add_release_tag
add_approval candidate
run_publisher recovery
expect_exit "recovery: missing recovery approval fails closed" 1 "no recovery approval record"
if [ -s "$GHCALLS" ]; then bad_case "recovery: missing approval made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "recovery: missing approval made no GitHub call"; fi

new_case recovery-wrong-role
add_release_tag
add_approval recovery '["verify.yml"]'
run_publisher recovery
expect_exit "recovery: approval without release.yml role refused" 1 "does not cover release.yml"

new_case recovery-wrong-sha
add_release_tag
add_approval recovery '["release.yml"]' "$BUNDLE" "1111111111111111111111111111111111111111"
run_publisher recovery
expect_exit "recovery: approval for another candidate SHA refused" 1 "covers candidate"
if [ -s "$GHCALLS" ]; then bad_case "recovery: wrong-SHA approval made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "recovery: wrong-SHA approval made no GitHub call"; fi

new_case recovery-wrong-bundle
add_release_tag
add_approval recovery '["release.yml"]' "0000000000000000000000000000000000000000000000000000000000000000"
run_publisher recovery
expect_exit "recovery: approval bound to another bundle digest refused" 1 "does not bind tag v0.1.59"
if [ -s "$GHCALLS" ]; then bad_case "recovery: wrong-bundle approval made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "recovery: wrong-bundle approval made no GitHub call"; fi

new_case recovery-valid
add_release_tag
add_approval recovery
# The dispatch ref's GITHUB_SHA is the branch head; tagged recovery passes the tag's verified
# peeled commit explicitly as PUBLISH_SHA (exactly what release.yml does).
run_publisher recovery PUBLISH_SHA="$SHA" GITHUB_SHA=0000000000000000000000000000000000000000 E10_FORBID_RECOVERY_ARGS=1
expect_exit "recovery: a valid recovery approval publishes the existing tag" 0 "PASS: the published release v0.1.59"
assert_state "recovery: the shared publisher produced the same public contract" "rel and rel['draft'] is False and rel['prerelease'] is False and rel['body'].strip() == notes.strip() and len(rel['assets']) == 4"
if [ "$(git -C "$FIXTURE" ls-remote origin refs/tags/v0.1.59 | awk '{print $1}')" = "$(git -C "$FIXTURE" rev-parse refs/tags/v0.1.59)" ]; then ok_case "recovery: existing tag was not moved"; else bad_case "recovery: tag unchanged" "tag object changed"; fi
expect_gh_has "recovery: uses the shared draft-first publisher" "release create v0.1.59"
expect_gh_has "recovery: promotes after readback" "release edit v0.1.59 --draft=false --prerelease=false"

new_case recovery-rejects-reuse-plan
add_release_tag
add_approval recovery
printf '{"schema":1}\n' > "$FIXTURE/reuse-plan.json"
run_publisher recovery RELEASE_REUSE_PLAN="$FIXTURE/reuse-plan.json"
expect_exit "reuse-plan: tagged recovery refuses the candidate-only frozen reuse plan env" 1 "RELEASE_REUSE_PLAN is only valid for the kernel candidate mode, not a tagged recovery"
if [ -s "$GHCALLS" ]; then bad_case "reuse-plan: tagged recovery rejects the plan before any GitHub write" "calls: $(cat "$GHCALLS")"; else ok_case "reuse-plan: tagged recovery rejects the plan before any GitHub write"; fi

new_case recovery-tag-missing
add_approval recovery
run_publisher recovery
expect_exit "recovery: an absent release tag is refused (never created)" 1 "recovery requires the existing tag v0.1.59"
if [ -s "$GHCALLS" ]; then bad_case "recovery: absent tag made no GitHub call" "calls: $(cat "$GHCALLS")"; else ok_case "recovery: absent tag made no GitHub call"; fi
if git -C "$FIXTURE" ls-remote origin refs/tags/v0.1.59 | grep -q .; then bad_case "recovery: no tag is created" "tag exists"; else ok_case "recovery: no tag is created"; fi

new_case recovery-revoked
add_release_tag
add_approval recovery
run_publisher recovery E10_EVIDENCE_FAIL_ON=2
expect_exit "recovery: a later same-SHA failure blocks promotion" 1 "simulated latest-attempt failure"
assert_state "recovery: revoked evidence leaves the draft unpublished" "rel and rel['draft'] is True"
if grep -qF "release edit" "$GHCALLS"; then bad_case "recovery: revoked evidence never promotes" "edit was called"; else ok_case "recovery: revoked evidence never promotes"; fi

# ---------------------------------------------------------------------------
# 8. E09 x E10: the kernel run's own recovery-evidence identity through the publisher.
# ---------------------------------------------------------------------------
new_case inrun-recovery-publish
add_approval candidate
run_publisher candidate RELEASE_RECOVERY_RUN=7301 RELEASE_RECOVERY_ATTEMPT=2 E10_EXPECT_RECOVERY_RUN=7301 E10_EXPECT_RECOVERY_ATTEMPT=2
expect_exit "in-run recovery: publisher rechecks accept this kernel run/attempt and publish" 0 "PASS: the published release v0.1.59"
if [ "$(grep -c -- '--recovery-run 7301 --recovery-attempt 2' "$EVIDENCE_LOG")" -eq 2 ]; then
  ok_case "in-run recovery: both authority checks carried run 7301 attempt 2"
else
  bad_case "in-run recovery: both authority checks carried run 7301 attempt 2" "$(cat "$EVIDENCE_LOG")"
fi
assert_state "in-run recovery: the public release is complete" "rel and rel['draft'] is False and len(rel['assets']) == 4"

new_case inrun-recovery-wrong-attempt
add_approval candidate
run_publisher candidate RELEASE_RECOVERY_RUN=7301 RELEASE_RECOVERY_ATTEMPT=1 E10_EXPECT_RECOVERY_RUN=7301 E10_EXPECT_RECOVERY_ATTEMPT=2
expect_exit "in-run recovery: wrong run attempt is rejected by evidence-state" 1 "recovery identity mismatch"
if [ -s "$GHCALLS" ]; then bad_case "in-run recovery: wrong attempt stops before any GitHub write" "calls: $(cat "$GHCALLS")"; else ok_case "in-run recovery: wrong attempt stops before any GitHub write"; fi
if git -C "$FIXTURE" ls-remote --exit-code --refs origin refs/tags/v0.1.59 >/dev/null 2>&1; then bad_case "in-run recovery: wrong attempt never pushes a tag" "tag exists"; else ok_case "in-run recovery: wrong attempt never pushes a tag"; fi

new_case inrun-recovery-wrong-run
add_approval candidate
run_publisher candidate RELEASE_RECOVERY_RUN=9999 RELEASE_RECOVERY_ATTEMPT=2 E10_EXPECT_RECOVERY_RUN=7301 E10_EXPECT_RECOVERY_ATTEMPT=2
expect_exit "in-run recovery: wrong run id is rejected by evidence-state" 1 "recovery identity mismatch"

new_case inrun-recovery-half-identity
add_approval candidate
run_publisher candidate RELEASE_RECOVERY_RUN=7301
expect_exit "in-run recovery: run id without attempt is refused" 1 "must be set together"

new_case recovery-rejects-kernel-identity
add_release_tag
add_approval recovery
run_publisher recovery RELEASE_RECOVERY_RUN=7301 RELEASE_RECOVERY_ATTEMPT=2
expect_exit "recovery: a tagged recovery refuses a kernel-run recovery identity" 1 "only valid for the kernel's own candidate run"

for kind in failure pending cancelled; do
  new_case "promote-revoked-$kind"
  add_approval candidate
  run_publisher candidate RELEASE_RECOVERY_RUN=7301 RELEASE_RECOVERY_ATTEMPT=2 E10_EXPECT_RECOVERY_RUN=7301 E10_EXPECT_RECOVERY_ATTEMPT=2 E10_EVIDENCE_FAIL_ON=2 E10_EVIDENCE_FAIL_TEXT="latest attempt is $kind"
  expect_exit "in-run recovery: later $kind before promotion blocks publish" 1 "latest attempt is $kind"
  assert_state "in-run recovery: later $kind leaves the draft unpublished" "rel and rel['draft'] is True"
  if grep -qF "release edit" "$GHCALLS"; then bad_case "in-run recovery: later $kind never promotes" "edit was called"; else ok_case "in-run recovery: later $kind never promotes"; fi
done

# ---------------------------------------------------------------------------
# 9. Historical tag release notes: manifest-bound, recovery-only.
# ---------------------------------------------------------------------------
notes_tool="$repo_root/scripts/ci/release-notes.py"
hist_dir="$repo_root/scripts/ci/historical-release-notes"
hist_sha="da0687ff6ce7c7f8354a716b40de57b593930471"
hist_changelog="$work/v0167-CHANGELOG.md"
git -C "$repo_root" show v0.1.67:CHANGELOG.md > "$hist_changelog"
if [ -s "$hist_changelog" ] && ! grep -qF '## [v0.1.67]' "$hist_changelog"; then
  ok_case "history notes: the real v0.1.67 tag-tree CHANGELOG has no v0.1.67 section (the defect being bridged)"
else
  bad_case "history notes: v0.1.67 tag-tree CHANGELOG fixture" "tag tag-tree CHANGELOG unexpectedly has a v0.1.67 section"
fi

notes_ok=0
python3 "$notes_tool" --changelog "$hist_changelog" --version 0.1.67 --recovery \
  --history-dir "$hist_dir" --tag v0.1.67 --tag-sha "$hist_sha" \
  --out "$work/v0167-notes.md" 2>"$work/v0167-notes.err" || notes_ok=$?
got_sha="$(sha256sum "$work/v0167-notes.md" 2>/dev/null | cut -d' ' -f1)"
if [ "$notes_ok" -eq 0 ] && [ "$got_sha" = "c49f595b6981fbdfb0dc3168590c98ad16687b1d5b09df008cea773c54a2d03b" ]; then
  ok_case "history notes: real v0.1.67 resolves to the manifest-bound public body sha256"
else
  bad_case "history notes: real v0.1.67 resolves to the manifest-bound public body sha256" "rc=$notes_ok sha=$got_sha $(cat "$work/v0167-notes.err" 2>/dev/null | tail -2)"
fi

expect_notes_fail() {
  local name="$1" text="$2"
  shift 2
  local out rc=0
  out="$(python3 "$notes_tool" "$@" 2>&1)" || rc=$?
  if [ "$rc" -ne 0 ] && [[ "$out" == *"$text"* ]]; then
    ok_case "$name"
  else
    bad_case "$name" "rc=$rc out=$(printf '%s' "$out" | tail -3)"
  fi
}

# This is an intentionally unreleased sentinel, not the next version. Pinning a real upcoming
# version here made the release-contract self-test fail as soon as that version's notes were
# drafted in the repository CHANGELOG.
unreleased_version=999.999.999
expect_notes_fail "history notes: an unreleased version with no section or manifest entry still fails" "no reviewed historical notes entry" \
  --changelog "$repo_root/CHANGELOG.md" --version "$unreleased_version" --recovery --history-dir "$hist_dir" --tag "v$unreleased_version" --tag-sha "$hist_sha"
expect_notes_fail "history notes: a new candidate with no section has no fallback" "has no '## [v$unreleased_version]" \
  --changelog "$repo_root/CHANGELOG.md" --version "$unreleased_version"
expect_notes_fail "history notes: wrong tag SHA is refused" "bind peeled commit" \
  --changelog "$hist_changelog" --version 0.1.67 --recovery --history-dir "$hist_dir" --tag v0.1.67 --tag-sha 1111111111111111111111111111111111111111
expect_notes_fail "history notes: candidate mode may not use the historical fallback" "only accepted with --recovery" \
  --changelog "$hist_changelog" --version 0.1.67 --history-dir "$hist_dir" --tag v0.1.67 --tag-sha "$hist_sha"
printf '# Changelog\n\n## [v0.1.58](x) — 2026-12-01\n\nOlder notes.\n' > "$work/no-current-section-changelog.md"
expect_notes_fail "history notes: an unknown historical tag is refused" "no reviewed historical notes entry" \
  --changelog "$work/no-current-section-changelog.md" --version 0.1.66 --recovery --history-dir "$hist_dir" --tag v0.1.66 --tag-sha "$hist_sha"

cp -r "$hist_dir" "$work/hist-tampered-sha"
python3 - "$work/hist-tampered-sha/manifest.json" <<'PY'
import json, pathlib, sys
p = pathlib.Path(sys.argv[1]); d = json.loads(p.read_text())
d["notes"]["v0.1.67"]["body_sha256"] = "0" * 64
p.write_text(json.dumps(d))
PY
expect_notes_fail "history notes: tampered manifest body_sha256 is refused" "manifest binds" \
  --changelog "$hist_changelog" --version 0.1.67 --recovery --history-dir "$work/hist-tampered-sha" --tag v0.1.67 --tag-sha "$hist_sha"
cp -r "$hist_dir" "$work/hist-tampered-body"
printf 'tampered\n' >> "$work/hist-tampered-body/v0.1.67.txt"
expect_notes_fail "history notes: tampered historical body is refused" "manifest binds" \
  --changelog "$hist_changelog" --version 0.1.67 --recovery --history-dir "$work/hist-tampered-body" --tag v0.1.67 --tag-sha "$hist_sha"
cp -r "$hist_dir" "$work/hist-tampered-tag"
python3 - "$work/hist-tampered-tag/manifest.json" <<'PY'
import json, pathlib, sys
p = pathlib.Path(sys.argv[1]); d = json.loads(p.read_text())
d["notes"]["v0.1.67"]["tag_sha"] = "1" * 40
p.write_text(json.dumps(d))
PY
expect_notes_fail "history notes: manifest tag_sha mismatch is refused" "bind peeled commit" \
  --changelog "$hist_changelog" --version 0.1.67 --recovery --history-dir "$work/hist-tampered-tag" --tag v0.1.67 --tag-sha "$hist_sha"

# Publisher wiring: a fixture tag whose tree has no own CHANGELOG section can publish through
# the manifest-bound historical note; the same fixture's candidate mode must not use it.
prepare_history_fixture() {
  local name="$1"
  new_case "$name"
  python3 - "$FIXTURE/CHANGELOG.md" <<'PY'
import pathlib, sys
pathlib.Path(sys.argv[1]).write_text("# Changelog\n\n## [v0.1.58](x) — 2026-12-01\n\nOlder notes.\n")
PY
  printf 'Historical fixture body for the recovered tag.\n\n- Kept from the public release.\n' > "$FIXTURE/scripts/ci/history-body.md"
  git -C "$FIXTURE" add -A
  git -C "$FIXTURE" commit -qm "historical tag: tag-tree CHANGELOG predates its own version section"
  SHA="$(git -C "$FIXTURE" rev-parse HEAD)"
  add_release_tag
  add_approval recovery
  mkdir -p "$FIXTURE/scripts/ci/historical-release-notes"
  cp "$FIXTURE/scripts/ci/history-body.md" "$FIXTURE/scripts/ci/historical-release-notes/v0.1.59.md"
  python3 - "$FIXTURE/scripts/ci/historical-release-notes" "$SHA" <<'PY'
import hashlib, json, pathlib, sys
directory = pathlib.Path(sys.argv[1]); sha = sys.argv[2]
body = (directory / "v0.1.59.md").read_text(encoding="utf-8").replace("\r\n", "\n").replace("\r", "\n").strip() + "\n"
(directory / "manifest.json").write_text(json.dumps({"schema": 1, "notes": {"v0.1.59": {
    "version": "0.1.59", "tag": "v0.1.59", "tag_sha": sha, "file": "v0.1.59.md",
    "body_sha256": hashlib.sha256(body.encode()).hexdigest()}}}))
PY
}

prepare_history_fixture history-recovery
run_publisher recovery
expect_exit "history: tagged recovery publishes using the manifest-bound historical note" 0 "PASS: the published release v0.1.59"
assert_state "history: the public body is the historical body" "rel and rel['draft'] is False and rel['body'].strip() == 'Historical fixture body for the recovered tag.\n\n- Kept from the public release.'"

: > "$GHCALLS"
run_publisher candidate
expect_exit "history: candidate mode cannot use the historical note" 1 "has no '## [v0.1.59]"
if [ -s "$GHCALLS" ]; then bad_case "history: candidate misuse makes no GitHub write" "calls: $(cat "$GHCALLS")"; else ok_case "history: candidate misuse makes no GitHub write"; fi

prepare_history_fixture history-wrong-sha
python3 - "$FIXTURE/scripts/ci/historical-release-notes/manifest.json" <<'PY'
import json, pathlib, sys
p = pathlib.Path(sys.argv[1]); d = json.loads(p.read_text())
d["notes"]["v0.1.59"]["tag_sha"] = "1" * 40
p.write_text(json.dumps(d))
PY
run_publisher recovery
expect_exit "history: manifest bound to another peeled commit is refused by the publisher" 1 "bind peeled commit"

prepare_history_fixture history-tampered-body
printf 'tampered\n' >> "$FIXTURE/scripts/ci/historical-release-notes/v0.1.59.md"
run_publisher recovery
expect_exit "history: tampered historical body is refused by the publisher" 1 "manifest binds"

echo
printf 'passed %d, failed %d\n' "$pass" "$fail"
if ((fail > 0)); then
  printf 'failed cases: %s\n' "${failures[*]}" >&2
  exit 1
fi
