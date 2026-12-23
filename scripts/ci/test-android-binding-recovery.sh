#!/usr/bin/env bash
# Tests for the binding-aware tagged-recovery path: `plan --binding`, `download --binding` and
# `verify --binding` in scripts/ci/release-artifacts.sh.
#
# Usage: test-android-binding-recovery.sh
# Exit: 0 = every case behaved as required, 1 = a case did not.
#
# # Why this file exists
#
# `test-release-artifacts.sh` covers every case where the release and the producer are the same
# commit. The frozen-producer path is the one place where they are not, and an independent review
# found the whole recovery chain stopping before it ever read the binding: plan asked the TAG SHA for
# an Android run, which a tagged recovery does not have. The same review noted that two green gates -
# the full kernel release dry run and the contract suite - both missed it, because neither executes
# `plan`/`download`/`verify` with a binding. A gate that does not run the changed path is not
# evidence about it, so the path gets its own cases here and this file is wired into
# `release-contract-verify.yml`.
#
# The cases are NEGATIVE first, in the same spirit as the release suite: the failure that reached
# review was a refusal, not a wrong byte, so the assertions are about which identity is selected and
# which is refused.
set -euo pipefail

_suite_verdict_printed=0
trap 'rc=$?; if [ "${_suite_verdict_printed:-0}" -ne 1 ] && [ "$rc" -ne 0 ]; then
        printf "FAIL  the suite aborted with status %s before printing a verdict.\n" "$rc" >&2
      fi' EXIT

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
gate="$script_dir/release-artifacts.sh"
[ -f "$gate" ] || { echo "FAIL: gate not found at $gate" >&2; exit 1; }

work="$(mktemp -d -t jiejie-binding-recovery-XXXXXX)"
trap 'rm -rf "$work"' EXIT

# The Android target is one of the EXTRA workflows: the default set is Linux and macOS, and the
# release adds Windows, Android and Apple with this flag. A recovery run sets it too, so the cases
# have to, or the binding branch is never reached.
export RELEASE_EXTRA_PLATFORMS=true

failures=0
cases=0

report() { # <name> <expected 0|nonzero> <actual> <detail>
  local name="$1" expected="$2" actual="$3" detail="${4:-}"
  cases=$((cases + 1))
  local ok=0
  if [ "$expected" = "0" ]; then [ "$actual" -eq 0 ] && ok=1; else [ "$actual" -ne 0 ] && ok=1; fi
  if [ "$ok" = "1" ]; then
    printf 'PASS  %-62s %s\n' "$name" "$detail"
  else
    printf 'FAIL  %-62s expected exit %s, got %s %s\n' "$name" "$expected" "$actual" "$detail"
    failures=$((failures + 1))
  fi
}

# `gh` is mocked as a python script so the cases never touch the network. It answers exactly the
# three shapes the gate asks for, and it RECORDS what it was asked, which is how "plan never queried
# the tag SHA for Android" becomes an assertion instead of a hope.
mkdir -p "$work/bin"
cat > "$work/bin/gh" <<'MOCK_GH'
#!/usr/bin/env python3
import json, os, pathlib, sys

state = pathlib.Path(os.environ["MOCK_STATE"])
scenario = json.loads((state / "scenario.json").read_text())
tag_sha = scenario["tag_sha"]
producer_run = str(scenario["producer_run"])
producer_commit = scenario["producer_commit"]

args = sys.argv[1:]
with (state / "calls.log").open("a") as fh:
    fh.write(" ".join(args) + "\n")

def emit(text):
    sys.stdout.write(text)
    sys.exit(0)

if args and args[0] == "run" and len(args) > 2 and args[1] == "download":
    def opt(flag, default=""):
        return args[args.index(flag) + 1] if flag in args else default
    name = opt("--name")
    dest = opt("--dir")
    if not name or not dest:
        print("mock-gh: run download needs --name and --dir", file=sys.stderr)
        sys.exit(93)
    os.makedirs(dest, exist_ok=True)
    with open(os.path.join(dest, "payload-from-" + name[:40]), "w") as fh:
        fh.write("payload")
    emit("")

if not args or args[0] != "api":
    print("mock-gh: unsupported command %r" % (args,), file=sys.stderr)
    sys.exit(97)

rest = [a for a in args[1:] if a not in ("--paginate", "--jq")]
rest = [a for i, a in enumerate(rest) if not (i > 0 and rest[i - 1] == "--jq")]
path = rest[0]

# E09 made every run-row consumer read the chronologically latest attempt, so the workflow runs
# list returns the same 11-field shape as the real API:
# id, run_number, run_attempt, status, conclusion, created_at, run_started_at, updated_at, html_url,
# head_sha, workflow_id. The previous 8-field row made `newest_run` reject every plan at baseline.
# The single-run detail path keeps the 8-field shape the pinned/bound branches select with `--jq`.
ROW = "%s\t%s\t%s\tcompleted\tsuccess\t2026-12-07T00:00:00Z\t2026-12-07T00:00:00Z\t2026-12-07T00:00:00Z\t%s\t%s\t%s"
ROW8 = "%s\t%s\tcompleted\tsuccess\t2026-12-07T00:00:00Z\t%s\t%s\t%s"

if "/actions/workflows/" in path:
    tail = path.split("/actions/workflows/", 1)[1]
    if tail.endswith("/runs?head_sha=%s&per_page=100" % tag_sha):
        wfid = tail.split("/runs?", 1)[0]
        # The tag's commit has runs of every workflow EXCEPT Android: recovery does not build the
        # AAR, so an Android run at the tag SHA is exactly what does not exist.
        if wfid == scenario["android_wfid"]:
            emit("")
        row = ROW % (scenario["runs"][wfid]["id"], scenario["runs"][wfid]["number"], 1,
                     "https://example.invalid/%s" % wfid, tag_sha, wfid)
        emit(row + "\n")
    if "/runs?" in tail:
        emit("")
    name = tail.split("/", 1)[0]
    for wf_file, wfid in scenario["workflow_ids"].items():
        if wf_file == name:
            emit("%s\t.github/workflows/%s\tactive\n" % (wfid, name))
    print("mock-gh: unknown workflow %r" % name, file=sys.stderr)
    sys.exit(96)

if "/actions/runs/" in path:
    rest = path.rsplit("/actions/runs/", 1)[1]
    # E10: plan pins each artifact's immutable ID/digest by listing the selected run's artifacts.
    # Answer the metadata for every run the plan selected (not only the bound Android producer),
    # with deterministic values that stay equal between plan and download.
    if "/artifacts" in rest:
        import hashlib
        rid = rest.split("/", 1)[0]
        wfid = None
        for candidate_wfid, run in scenario["runs"].items():
            if str(run["id"]) == rid:
                wfid = candidate_wfid
        if wfid is None and rid == producer_run:
            wfid = scenario["android_wfid"]
        if wfid is None:
            print("mock-gh: no workflow for run %r" % rid, file=sys.stderr)
            sys.exit(95)
        wf_file = next((f for f, i in scenario["workflow_ids"].items() if i == wfid), None)
        names = []
        if wf_file == "android-core-arm64.yml":
            main = "android-core-arm64-" + producer_commit
            names = [main, main + "-records"]
        elif wf_file == "server-linux-amd64.yml":
            names = ["linux-amd64-" + tag_sha]
        elif wf_file == "client-macos.yml":
            names = ["macos-arm64-" + tag_sha]
        elif wf_file == "windows-core-amd64.yml":
            names = ["windows-core-amd64-" + tag_sha]
        elif wf_file == "client-apple.yml":
            names = ["jiejiebox-libbox-" + tag_sha]
        if not names:
            print("mock-gh: unknown target workflow %r" % wf_file, file=sys.stderr)
            sys.exit(95)
        artifacts = [{"name": name, "expired": False,
                      "id": 7000000 + int(rid) * 10 + index,
                      "digest": "sha256:" + hashlib.sha256(("%s:%s" % (rid, name)).encode()).hexdigest()}
                     for index, name in enumerate(names)]
        emit(json.dumps({"total_count": len(artifacts), "artifacts": artifacts}))
    rid = rest
    # The gate asks twice about the same run: once for the row, once for `.run_attempt`. Answering
    # the second with the row is what made plan compare a workflow id against the binding's attempt.
    if "run_attempt" in " ".join(args):
        if rid == producer_run:
            emit("%d\n" % scenario["producer_attempt"])
        if any(str(run["id"]) == rid for run in scenario["runs"].values()):
            emit("1\n")
        print("mock-gh: unknown run %r" % rid, file=sys.stderr)
        sys.exit(95)
    if rid == producer_run:
        emit(ROW8 % (rid, scenario["producer_number"], scenario["producer_url"],
                     producer_commit, scenario["android_wfid"]) + "\n")
    print("mock-gh: unknown run %r" % rid, file=sys.stderr)
    sys.exit(95)

print("mock-gh: unhandled api path %r" % path, file=sys.stderr)
sys.exit(94)
MOCK_GH
chmod +x "$work/bin/gh"
export PATH="$work/bin:$PATH"
export MOCK_STATE="$work"

TAG_SHA=1111111111111111111111111111111111111111
PRODUCER=113d92880ff8a9f7856f42d744feb8209a2a27b6
PRODUCER_RUN=47765991293
MAIN_ARTIFACT="android-core-arm64-$PRODUCER"

python3 - "$work" "$TAG_SHA" "$PRODUCER" "$PRODUCER_RUN" <<'PY'
import json, sys, pathlib
work, tag_sha, producer, producer_run = sys.argv[1:5]
state = pathlib.Path(work)
workflow_ids = {
    "server-linux-amd64.yml": "1001",
    "client-macos.yml": "1002",
    "windows-core-amd64.yml": "1003",
    "android-core-arm64.yml": "1004",
    "client-apple.yml": "1005",
}
runs = {wfid: {"id": 50000 + i, "number": 10 + i} for i, wfid in enumerate(sorted(workflow_ids.values()))}
scenario = {
    "tag_sha": tag_sha,
    "producer_run": int(producer_run),
    "producer_commit": producer,
    "producer_number": 77,
    "producer_attempt": 1,
    "producer_url": "https://example.invalid/producer",
    "android_wfid": workflow_ids["android-core-arm64.yml"],
    "workflow_ids": workflow_ids,
    "runs": runs,
}
(state / "scenario.json").write_text(json.dumps(scenario))
PY

write_binding() { # <path> <run> <commit> [artifact]
  python3 - "$@" <<'PY'
import json, sys
path, run, commit = sys.argv[1:4]
artifact = sys.argv[4] if len(sys.argv) > 4 else "android-core-arm64-" + commit
binding = {
    "schema_version": 1,
    "producer": {
        "commit": commit,
        "run_id": int(run),
        "run_attempt": 1,
        "artifacts": [
            {"variant": "android-main", "artifact": artifact, "file": "libbox.aar", "bytes": 10},
            {"variant": "android-legacy", "artifact": artifact + "-legacy", "file": "libbox-legacy.aar", "bytes": 20},
        ],
        "manifest": {"artifact": artifact + "-records", "file": "android-libbox-manifest.json"},
    },
    "consumer": {"path": "clients/android", "commit": commit, "lock_sha256": "0" * 64},
    "build_inputs": {"digest": "1" * 64, "source_digest": "2" * 64},
}
open(path, "w", encoding="utf-8").write(json.dumps(binding))
PY
}

BINDING="$work/binding.json"
write_binding "$BINDING" "$PRODUCER_RUN" "$PRODUCER"
: > "$work/calls.log"

# --- 1. the helper the three subcommands share ------------------------------------------------
out="$(bash -c 'source "$1" >/dev/null 2>&1; binding_android_fields "$2"' _ "$gate" "$BINDING" 2>/dev/null || true)"
# Sourcing the gate runs its argument parser, so the helper is exercised the way the gate uses it:
# through `plan`. The assertion below is about the observable plan row instead.

# --- 2. plan selects the producer and never queries the tag SHA for Android -------------------
plan="$work/plan.tsv"
rc=0
bash "$gate" plan --repo owner/repo --sha "$TAG_SHA" --out "$plan" \
  --interval 1 --timeout 5 --binding "$BINDING" > "$work/plan.log" 2>&1 || rc=$?
report "plan with a binding succeeds where the tag SHA has no Android run" 0 "$rc" "$(tail -1 "$work/plan.log")"

android_row="$(awk -F'\t' '$1 ~ /android-core-arm64/ {print}' "$plan" 2>/dev/null || true)"
if [ -n "$android_row" ]; then
  report "the plan row names the producer run" 0 0 "$(printf '%s' "$android_row" | cut -f3)"
  [ "$(printf '%s' "$android_row" | cut -f3)" = "$PRODUCER_RUN" ] \
    || { echo "FAIL  the plan row run is $(printf '%s' "$android_row" | cut -f3), expected $PRODUCER_RUN"; failures=$((failures+1)); }
  [ "$(printf '%s' "$android_row" | cut -f7)" = "$PRODUCER" ] \
    || { echo "FAIL  the plan row commit is $(printf '%s' "$android_row" | cut -f7), expected $PRODUCER"; failures=$((failures+1)); }
  [ "$(printf '%s' "$android_row" | cut -f9)" = "$MAIN_ARTIFACT" ] \
    || { echo "FAIL  the plan row artifact is $(printf '%s' "$android_row" | cut -f9), expected $MAIN_ARTIFACT"; failures=$((failures+1)); }
else
  report "the plan carries an Android row" 0 1 "no android row in $plan"
fi
cases=$((cases + 2))

# The tag SHA must not have been asked for an Android run: that query is what stopped recovery.
if grep -q "workflows/1004/runs?head_sha=$TAG_SHA" "$work/calls.log"; then
  printf 'FAIL  %-62s plan queried the tag SHA for an Android run\n' "android is never looked up at the tag SHA"
  failures=$((failures + 1))
else
  printf 'PASS  %-62s the producer run is the only Android lookup\n' "android is never looked up at the tag SHA"
fi
cases=$((cases + 1))

# --- 2b. download materialises the producer's directory, not the tag SHA's ---------------------
assets="$work/release-assets"
down_rc=0
bash "$gate" download --repo owner/repo --plan "$plan" --dir "$assets" \
  --evidence-dir "$work/evidence" --binding "$BINDING" > "$work/download.log" 2>&1 || down_rc=$?
report "download with a binding succeeds" 0 "$down_rc" "$(tail -1 "$work/download.log")"
if [ -d "$assets/libbox.aar/$MAIN_ARTIFACT" ]; then
  printf 'PASS  %-62s %s\n' "download materialises the producer directory" "$MAIN_ARTIFACT"
else
  printf 'FAIL  %-62s no %s under %s (saw: %s)\n' "download materialises the producer directory" \
    "$MAIN_ARTIFACT" "$assets/libbox.aar" "$(ls "$assets/libbox.aar" 2>/dev/null | tr '\n' ' ')"
  failures=$((failures + 1))
fi
cases=$((cases + 1))
if [ -e "$assets/libbox.aar/android-core-arm64-$TAG_SHA" ]; then
  printf 'FAIL  %-62s a tag-SHA directory exists\n' "no tag-SHA directory is created"
  failures=$((failures + 1))
else
  printf 'PASS  %-62s %s\n' "no tag-SHA directory is created" "absent"
fi
cases=$((cases + 1))

# --- 3. a binding that names no producer run is refused, not ignored ---------------------------
bad_binding="$work/binding-no-run.json"
python3 - "$BINDING" "$bad_binding" <<'PY'
import json, sys
d = json.load(open(sys.argv[1], encoding="utf-8"))
d["producer"]["run_id"] = 0
open(sys.argv[2], "w", encoding="utf-8").write(json.dumps(d))
PY
bad_rc=0
bash "$gate" plan --repo owner/repo --sha "$TAG_SHA" --out "$work/plan-bad.tsv" \
  --interval 1 --timeout 5 --binding "$bad_binding" > "$work/plan-bad.log" 2>&1 || bad_rc=$?
report "plan refuses a binding that names no producer run" 1 "$bad_rc"

# --- 4. verify's payload DIRECTORY agrees with what download materialised ---------------------
# A full `verify` needs valid payloads for every target ahead of Android, which is the job of the
# release suite; what this file has to pin is the agreement that was broken - the directory name.
# The function is extracted from the gate and exercised directly, so the assertion is about the
# real code rather than a copy of it.
eval "$(sed -n '/^verify_payload_name()/,/^}/p' "$gate")"
eval "$(sed -n '/^binding_android_fields()/,/^}/p' "$gate")"

got="$(verify_payload_name .github/workflows/android-core-arm64.yml "$TAG_SHA" "$BINDING")"
if [ "$got" = "$MAIN_ARTIFACT" ]; then
  printf 'PASS  %-62s %s\n' "verify names the producer directory" "$got"
else
  printf 'FAIL  %-62s verify said %s, download stages %s\n' "verify names the producer directory" "$got" "$MAIN_ARTIFACT"
  failures=$((failures + 1))
fi
cases=$((cases + 1))

# The helper the three subcommands share must read the binding once, coherently.
fields="$(binding_android_fields "$BINDING")"
expected="$PRODUCER_RUN 1 $PRODUCER $MAIN_ARTIFACT $MAIN_ARTIFACT-legacy $MAIN_ARTIFACT-records"
if [ "$fields" = "$expected" ]; then
  printf 'PASS  %-62s %s\n' "the binding helper is one source of identity" "$fields"
else
  printf 'FAIL  %-62s got %s\n' "the binding helper is one source of identity" "$fields"
  failures=$((failures + 1))
fi
cases=$((cases + 1))

# --- the OTHER entry: no binding at all -------------------------------------------------------
# The task book asks both entry points to be covered, and this is the one that is easy to lose:
# without a binding the gate must fall back to the tag-SHA lookup and refuse with something an
# operator can act on. What it must never do is abort inside the shell - `set -u` on an unset
# binding variable is the exact failure that took the staging path down once already.
rc=0
bash "$gate" plan --repo owner/repo --sha "$TAG_SHA" --out "$work/plan-nobind.tsv" \
  --interval 1 --timeout 5 > "$work/plan-nobind.log" 2>&1 || rc=$?
nobind_log="$(cat "$work/plan-nobind.log" 2>/dev/null || true)"
if [ "$rc" -ne 0 ] && [ -n "$nobind_log" ] && ! printf '%s' "$nobind_log" | grep -qiE 'unbound variable|parameter not set'; then
  printf 'PASS  %-62s exit %s: %s\n' "plan without a binding refuses without a shell abort" "$rc" "$(tail -1 "$work/plan-nobind.log")"
else
  printf 'FAIL  %-62s exit %s log=%s\n' "plan without a binding refuses without a shell abort" "$rc" "$nobind_log"
  failures=$((failures + 1))
fi
cases=$((cases + 1))

printf '\n%d passed, %d failed\n' "$((cases - failures))" "$failures"
_suite_verdict_printed=1
[ "$failures" -eq 0 ] || exit 1
exit 0
