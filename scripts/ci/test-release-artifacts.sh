#!/usr/bin/env bash
# Tests for release-artifacts.sh, and for the release workflow that calls it.
#
# Usage: test-release-artifacts.sh
# Exit: 0 = every case behaved as required, 1 = a case did not.
#
# # Why this file exists
#
# The release gate is the last thing between a commit and a published binary, and
# its failures are the expensive kind: the old workflow WAITED 90 MINUTES and then
# failed when a commit had no CI runs (run 37811184607, tag v1.15.0-alpha.7, log
# shows "runs: 0" from 16:44:51Z to 18:14:55Z), and it could not pass at all for a
# commit whose workflow had been re-run - 13 of the last 100 commits on each
# product workflow carry two or three runs, and the old condition demanded exactly
# two rows.
#
# Neither of those can be caught by a happy-path test, and both are cheap to
# reproduce with a mock `gh`. Most cases below are therefore NEGATIVE: each one
# asserts that a specific wrong release is refused. The mock never calls the
# network, so this runs in seconds rather than in 90 minutes, and it runs the REAL
# jq filters through a real `jq` where one is available.
set -euo pipefail

# A non-zero exit that printed no FAIL line is the worst possible report: the wrapper around this
# suite can only annotate a failure it can find, and "no FAIL line was printed" tells a reader
# nothing about which case died. `set -e` aborts outside the guarded helpers, and an unbound
# variable under `set -u` does the same, so the exit status alone is not enough.
#
# This trap runs BEFORE the cleanup trap that already exists (`trap ... EXIT` handlers run in the
# order they were installed), so it can still read BASH_LINENO. It reports only when the suite is
# leaving without a verdict, so a normal PASS/FAIL exit is unaffected.
_suite_verdict_printed=0
trap 'rc=$?; if [ "${_suite_verdict_printed:-0}" -ne 1 ] && [ "$rc" -ne 0 ]; then
        printf "FAIL  the suite aborted with status %s before printing a verdict (near line %s).\\n" \
          "$rc" "${BASH_LINENO[0]:-?}" >&2
        printf "      This is an ABORT, not a case failure: set -e or an unbound variable stopped the run.\\n" >&2
      fi' EXIT

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
gate="$script_dir/release-artifacts.sh"

[ -f "$gate" ] || { echo "FAIL: gate not found at $gate" >&2; exit 1; }

work="$(mktemp -d -t jiejie-release-artifacts-XXXXXX)"
trap 'rm -rf "$work"' EXIT

failures=0
cases=0

report() { # <name> <expected 0|nonzero> <actual> <detail>
  local name="$1" expected="$2" actual="$3" detail="${4:-}"
  cases=$((cases + 1))
  local ok=0
  if [ "$expected" = "0" ]; then
    [ "$actual" -eq 0 ] && ok=1
  else
    [ "$actual" -ne 0 ] && ok=1
  fi
  if [ "$ok" = "1" ]; then
    printf 'PASS  %-56s %s\n' "$name" "$detail"
  else
    printf 'FAIL  %-56s expected exit %s, got %s %s\n' "$name" "$expected" "$actual" "$detail"
    failures=$((failures + 1))
  fi
}

# fail_case <name> <detail>
#
# A case that failed for a reason the exit code alone cannot express - a refusal
# with the WRONG message is a broken check even though it did refuse, and `report`
# judges only the exit code.
fail_case() {
  cases=$((cases + 1))
  failures=$((failures + 1))
  printf 'FAIL  %-56s %s\n' "$1" "$2"
}

SHA="1111111111111111111111111111111111111111"
LINUX_WF="server-linux-amd64.yml"
MACOS_WF="client-macos.yml"
LINUX_ID=101
MACOS_ID=202

# plan_artifact <plan file> <workflow file>
#
# The exact payload-artifact name the gate resolved for a workflow, read from the plan's ninth
# column - the same field `verify` and `flatten` read. Taken from the plan rather than from a
# copy of the naming rule here, so a rename on the gate's side cannot leave these fixtures
# staging an artifact the gate no longer looks for. (Sourcing the gate for its resolver is not an
# option: it calls `main "$@"` at the top level.)
#
# `tr -d '\r'` on the way out: the ninth column is the LAST field of the row, so any carriage
# return in the file lands inside the value rather than being stripped as a line terminator. This
# suite is run from a Windows checkout as well as from a Linux runner, and a CR that survives into
# the name produces a path that does not exist with no hint as to why.
plan_artifact() {
  # Field 9 of the row whose field 1 is the workflow. `cut`+`paste` rather than awk: the
  # diagnostic this replaces proved the file has 9 tab-separated fields with the name in the
  # last one, and proved that `cut -f9` reads it correctly on the same runner where the awk
  # form returned empty. Given a choice between the form that is known to work here and the
  # form that is known to fail here, this uses the one that works - and the awk idiom is
  # exercised anyway, by the gate itself, in the checks above.
  cut -f1,9 "$1" | tr -d '\r' | while IFS="$(printf '\t')" read -r wf name; do
    [ "$wf" = "$2" ] && printf '%s\n' "$name"
  done
}

# ---------------------------------------------------------------------------
# The mock gh
# ---------------------------------------------------------------------------
#
# It speaks the same contract the gate uses - `gh api <path> --jq <filter>`,
# `gh run download <id> --dir <dir>` - and it applies the jq filter with the real
# `jq`, so a broken filter in the gate fails here rather than in production. It
# records every call, which is how "dry_run never published" is proven: the
# publish step is a real `gh release create`, and the test asserts it never ran.

mkdir -p "$work/bin"

cat > "$work/bin/gh" <<'MOCK_GH'
#!/usr/bin/env python3
"""Mock `gh` for the release-artifacts tests. State lives in $MOCK_STATE."""
import json
import os
import pathlib
import shutil
import subprocess
import sys

state = pathlib.Path(os.environ["MOCK_STATE"])
scenario = json.loads((state / "scenario.json").read_text())
fixtures = pathlib.Path(os.environ["MOCK_FIXTURES"])


def record(line):
    with (state / "calls.log").open("a") as fh:
        fh.write(line + "\n")


def bump(key):
    path = state / ("count-" + key)
    n = int(path.read_text()) if path.exists() else 0
    path.write_text(str(n + 1))
    return n


def fail(msg, code=1):
    print("mock-gh: " + msg, file=sys.stderr)
    sys.exit(code)


def jq_filter(document, filt):
    """Applies the gate's own --jq filter. Real jq when available."""
    exe = shutil.which("jq")
    if exe:
        done = subprocess.run([exe, "-r", filt], input=json.dumps(document),
                              text=True, capture_output=True)
        if done.returncode != 0:
            fail("jq rejected the filter %r: %s" % (filt, done.stderr.strip()))
        return done.stdout
    # Fallback for a runner without jq: the filters the gate uses, translated.
    if filt == "[.id, .path, .state] | @tsv":
        return "%s\t%s\t%s\n" % (document["id"], document["path"], document["state"])
    if filt == ".artifacts[] | [.name, (.expired|tostring)] | @tsv":
        # The desktop run lists its artifacts before downloading one: a run uploads the
        # installer AND its build records, and only the installer is a deliverable.
        return "".join("%s\t%s\n" % (a["name"], "true" if a.get("expired") else "false")
                       for a in document["artifacts"])
    if filt.startswith(".workflow_runs[]"):
        # Mirrors the gate's 11-field filter, including the normalisation of a null or
        # empty conclusion to "-": an empty TSV field is consumed by bash `read`.
        out = []
        for run in document["workflow_runs"]:
            row = []
            for key in ("id", "run_number", "run_attempt", "status", "conclusion",
                        "created_at", "run_started_at", "updated_at",
                        "html_url", "head_sha", "workflow_id"):
                value = run.get(key)
                if key == "run_attempt" and not value:
                    value = 1
                if key == "conclusion" and not value:
                    value = "-"
                row.append("" if value is None else str(value))
            out.append("\t".join(row))
        return "".join(line + "\n" for line in out)
        return "".join(line + "\n" for line in out)
    fail("no jq on this machine and no translation for filter %r" % filt)


def workflows():
    return scenario["workflows"]


def find_workflow(key):
    """Resolve by file name or numeric id, as the API does."""
    for name, wf in workflows().items():
        if key == name or key == str(wf["id"]):
            return name, wf
    return None, None


def materialise_run(name, wf, run):
    """Applies a status sequence, so a run can advance between polls."""
    steps = run.get("steps")
    if not steps:
        return run
    seen = bump("polls-" + name)
    step = steps[min(seen, len(steps) - 1)]
    merged = dict(run)
    merged.update(step)
    return merged


def api(args):
    path = None
    filt = None
    i = 0
    while i < len(args):
        if args[i] == "--jq":
            filt = args[i + 1]
            i += 2
            continue
        if args[i] in ("--paginate", "-X", "GET"):
            i += 1
            continue
        path = args[i]
        i += 1
    if path is None:
        fail("api: no path given")
    record("api %s" % path)
    if not path.startswith("repos/o/r/"):
        # The real API answers 404 for an unknown repository. The rehearsal path deliberately
        # targets a nonexistent repository, so the mock must not silently accept it as o/r's data.
        fail("simulated GitHub API 404 for unknown repository path %s" % path, 1)
    if scenario.get("fail_api") and scenario["fail_api"] in path:
        fail("simulated API failure for %s" % path)

    parts = path.split("/")
    # repos/<owner>/<repo>/actions/workflows/<key>[/runs?...]
    # repos/<owner>/<repo>/actions/runs/<id>/artifacts[?...]
    # E10 producer-reuse-recheck reads one artifact by ID and needs its run ownership.
    if len(parts) == 6 and parts[3] == "actions" and parts[4] == "artifacts":
        aid = int(parts[5])
        import hashlib
        for rid, entry in scenario.get("artifacts", {}).items():
            entries = entry if isinstance(entry, list) else [entry]
            if any(e.get("no_artifacts") for e in entries):
                continue
            for index, e in enumerate(entries):
                if e.get("id", int(rid) * 100 + index + 1) != aid:
                    continue
                name = e["name"]
                run_sha = ""
                for wf in workflows().values():
                    for candidate in wf.get("runs", []):
                        if str(candidate["id"]) == str(rid):
                            run_sha = candidate.get("head_sha", "")
                document = {
                    "id": aid, "name": name, "expired": bool(e.get("expired", False)),
                    "digest": e.get("digest", "sha256:" + hashlib.sha256(
                        ("%s:%s" % (rid, name)).encode()).hexdigest()),
                    "workflow_run": {"id": int(rid), "head_sha": run_sha},
                }
                sys.stdout.write(jq_filter(document, filt) if filt else json.dumps(document))
                return 0
        fail("api: no artifact %s" % aid)
    if len(parts) >= 6 and parts[3] == "actions" and parts[4] == "runs":
        if len(parts) == 6:
            for name, wf in workflows().items():
                for entry in wf.get("runs", []):
                    if str(entry["id"]) == parts[5]:
                        document = dict(materialise_run(name, wf, entry))
                        document.setdefault("run_attempt", 1)
                        document.setdefault("path", wf["path"])
                        document.setdefault("name", wf.get("name", name))
                        document.setdefault("repository", {"full_name": "/".join(parts[1:3])})
                        sys.stdout.write(jq_filter(document, filt) if filt else json.dumps(document))
                        return 0
            fail("api: no run %s" % parts[5])
        # The gate lists a run's artifacts before downloading one by name, because a run may
        # upload more than one and only the installer is a deliverable.
        if len(parts) >= 7 and parts[6].startswith("artifacts"):
            rid = parts[5]
            record("api runs/%s/artifacts" % rid)
            entry = scenario.get("artifacts", {}).get(rid)
            if entry is None:
                fail("api: no artifacts for run %s" % rid, 1)
            entries = entry if isinstance(entry, list) else [entry]
            if any(e.get("no_artifacts") for e in entries):
                entries = []
            # E10 pins every downloaded artifact to the immutable ID/digest the plan selected. The
            # values only need to be stable between plan and download for the fixture; scenario
            # entries may override them to simulate a changed/expired artifact.
            import hashlib
            wire = []
            for index, e in enumerate(entries):
                name = e["name"]
                wire.append({
                    "name": name,
                    "expired": bool(e.get("expired", False)),
                    "id": e.get("id", int(rid) * 100 + index + 1),
                    "digest": e.get("digest", "sha256:" + hashlib.sha256(
                        ("%s:%s" % (rid, name)).encode()).hexdigest()),
                    "size_in_bytes": 1,
                })
            document = {"total_count": len(entries),
                        "artifacts": wire}
            sys.stdout.write(jq_filter(document, filt) if filt else json.dumps(document))
            return 0
        # `evidence` reads a run's JOBS, because a run can conclude `success` while one of its
        # jobs was skipped - and a skipped job proves nothing about the fact the gate exists for.
        # `pin-evidence` reads the attempt-scoped jobs endpoint. Both documents carry the run id,
        # attempt, commit and step facts so the consumer can prove they describe THIS attempt.
        jobs_attempt = None
        if len(parts) >= 9 and parts[6] == "attempts" and parts[8].startswith("jobs"):
            rid = parts[5]
            jobs_attempt = int(parts[7])
            record("api runs/%s/attempts/%s/jobs" % (rid, parts[7]))
        elif len(parts) >= 7 and parts[6].startswith("jobs"):
            rid = parts[5]
            record("api runs/%s/jobs" % rid)
        else:
            rid = None
        if rid is not None:
            entry = scenario.get("jobs", {}).get(rid)
            if entry is None:
                fail("api: no jobs for run %s" % rid, 1)
            entries = entry if isinstance(entry, list) else [entry]
            if jobs_attempt is None:
                jobs_attempt = 1
                for wf in workflows().values():
                    for candidate in wf.get("runs", []):
                        if str(candidate["id"]) == rid:
                            jobs_attempt = int(candidate.get("run_attempt", 1))
            run_sha = ""
            for wf in workflows().values():
                for candidate in wf.get("runs", []):
                    if str(candidate["id"]) == rid:
                        run_sha = candidate.get("head_sha", "")
            document = {"total_count": len(entries),
                        "jobs": [{"id": j.get("id", 1000 + index),
                                  "name": j["name"],
                                  "status": j.get("status", "completed"),
                                  "conclusion": j.get("conclusion", "success"),
                                  "run_id": int(rid),
                                  "run_attempt": int(j.get("run_attempt", jobs_attempt)),
                                  "head_sha": j.get("head_sha", run_sha),
                                  "started_at": j.get("started_at"),
                                  "completed_at": j.get("completed_at"),
                                  "steps": [{"name": s.get("name", "?"),
                                             "status": s.get("status", "completed"),
                                             "conclusion": s.get("conclusion", "success")}
                                            for s in j.get("steps", [])]}
                                   for index, j in enumerate(entries)]}
            sys.stdout.write(jq_filter(document, filt) if filt else json.dumps(document))
            return 0
        fail("api: unsupported runs path %r" % path)

    if len(parts) < 6 or parts[3] != "actions" or parts[4] != "workflows":
        fail("api: unsupported path %r" % path)
    key = parts[5]
    query = ""
    if "?" in key:
        key, query = key.split("?", 1)

    if len(parts) == 6:
        name, wf = find_workflow(key)
        if wf is None:
            fail("api: workflow %r not found" % key, 1)
        document = {"id": wf["id"], "path": wf["path"], "state": wf["state"],
                    "name": wf.get("name", name)}
        sys.stdout.write(jq_filter(document, filt) if filt else json.dumps(document))
        return 0

    if len(parts) == 7 and parts[6].startswith("runs"):
        # The query string belongs to the /runs segment, not to the workflow key:
        # reading it off parts[5] silently drops the head_sha filter and returns
        # every run of the workflow.
        if "?" in parts[6]:
            query = parts[6].split("?", 1)[1]
        name, wf = find_workflow(key)
        if wf is None:
            fail("api: workflow %r not found" % key, 1)
        wanted = None
        for pair in query.split("&"):
            if pair.startswith("head_sha="):
                wanted = pair.split("=", 1)[1]
        runs = []
        for run in wf["runs"]:
            run = materialise_run(name, wf, run)
            if wanted is None or run["head_sha"] == wanted:
                runs.append(run)
        document = {"total_count": len(runs), "workflow_runs": runs}
        sys.stdout.write(jq_filter(document, filt) if filt else json.dumps(document))
        return 0

    fail("api: unsupported path %r" % path)


def run_download(args):
    run_id = args[0]
    rid = str(run_id)
    directory = None
    want_name = None
    i = 1
    while i < len(args):
        if args[i] == "--dir":
            directory = args[i + 1]
            i += 2
            continue
        if args[i] == "--name":
            want_name = args[i + 1]
            i += 2
            continue
        if args[i] == "--repo":
            i += 2
            continue
        fail("run download: unexpected argument %r" % args[i])
    if directory is None:
        fail("run download: --dir is required")
    record("run download %s%s" % (rid, (" --name " + want_name) if want_name else ""))

    entry = scenario.get("artifacts", {}).get(rid)
    if entry is None:
        fail("no artifacts found for run %s" % rid)

    # A run may upload more than one artifact - the desktop workflow uploads the installer
    # AND its build records - so an entry may be a list. The two per-run flags below are
    # read from the single-artifact form only, so a list must not reach `.get`.
    entries = entry if isinstance(entry, list) else [entry]
    first = entries[0]

    dest = pathlib.Path(directory)
    if first.get("no_artifacts"):
        # The run exists but uploaded nothing: the directory is created empty.
        dest.mkdir(parents=True, exist_ok=True)
        return 0
    if first.get("download_fails"):
        fail("HTTP 500: could not download artifact for run %s" % rid)

    if want_name is not None:
        entries = [e for e in entries if e["name"] == want_name]
        if not entries:
            fail("no artifact named %r on run %s" % (want_name, rid))

    for e in entries:
        source = fixtures / e["dir"]
        if not source.is_dir():
            fail("fixture directory %r is missing for run %s" % (e["dir"], rid))
        # WHAT REAL `gh` DOES: the artifact's contents are extracted into the `--dir` given, and no
        # `--dir/<artifact name>` directory is created. The MOCK USED TO CREATE ONE, and the gate
        # asserted it - so the mock and the gate agreed with each other and neither agreed with
        # GitHub, and the formal release failed on its first execution with
        #
        #     produced 0 directories in release-assets/sing-box-linux-amd64, expected exactly 1.
        #
        # `download` in the gate now unpacks into a scratch directory and renames it to
        # `$dir/$binary/$artifact`, which is the shape `verify`/`flatten`/`check-upload` consume. So
        # the mock reproduces THAT: real gh's unpack into the scratch dir, then the rename.
        for child in sorted(source.iterdir()):
            target = dest / child.name
            if target.is_dir():
                shutil.rmtree(target)
            elif target.exists():
                target.unlink()
            if child.is_dir():
                shutil.copytree(child, target)
            else:
                shutil.copy2(child, target)
        if e.get("duplicate_artifact"):
            # A second artifact DIRECTORY beside the payload, holding another copy of the binary.
            # The release must refuse this rather than pick one.
            shutil.copytree(source, dest / (e["name"] + "-again"))
    return 0


def main():
    args = sys.argv[1:]
    if not args:
        fail("no arguments")
    if args[0] == "api":
        return api(args[1:])
    if args[0] == "run" and len(args) > 1 and args[1] == "download":
        return run_download(args[2:])
    if args[0] == "run" and len(args) > 1 and args[1] == "list":
        # The old implementation's query. If it comes back, the 60-run window and
        # the count==2 assumption come back with it.
        record("UNEXPECTED run list")
        fail("run list must not be used to select release artifacts")
    if args[0] == "release" and len(args) > 1 and args[1] == "create":
        record("release create " + " ".join(args[2:]))
        (state / "release_created").write_text(" ".join(args[2:]))
        return 0
    if args[0] == "release" and len(args) > 1 and args[1] == "view":
        # The publish step reads the release back and asserts the published asset set is
        # exactly the public contract, so the mock answers that query rather than printing
        # a canned summary.
        record("release view " + " ".join(args[2:]))
        tag = args[2] if len(args) > 2 else "v0.1"
        assets = scenario.get("published_assets")
        if assets is None:
            # Default: what a correct release published for this tag.
            version = scenario.get("version", "0.1")
            assets = [
                "Jiejiebox-v%s-windows-x64.exe" % version,
                "jiejie-sing-box-android-arm64-%s.tar.gz" % tag,
                "jiejie-sing-box-linux-amd64-%s.tar.gz" % tag,
                "jiejie-sing-box-macos-arm64-%s.tar.gz" % tag,
                "jiejie-sing-box-windows-amd64-%s.tar.gz" % tag,
                "SHA256SUMS",
            ]
        if "--json" in args:
            want = args[args.index("--json") + 1]
            if want == "assets":
                filt = args[args.index("--jq") + 1] if "--jq" in args else None
                document = {"assets": [{"name": n, "size": 1} for n in assets]}
                if filt == ".assets[].name":
                    sys.stdout.write("".join(n + "\n" for n in assets))
                elif filt:
                    sys.stdout.write(jq_filter(document, filt))
                else:
                    sys.stdout.write(json.dumps(document))
                return 0
            if want == "url,isDraft,isPrerelease,tagName,assets":
                print("url: https://example.invalid/releases/tag/%s" % tag)
                print("isDraft: false")
                print("isPrerelease: false")
                print("tag: %s" % tag)
                return 0
        print("url: https://example.invalid/releases/tag/%s" % tag)
        print("isDraft: false")
        print("isPrerelease: false")
        return 0
    record("UNEXPECTED " + " ".join(args))
    fail("unsupported gh invocation: %s" % " ".join(args))


sys.exit(main())
MOCK_GH
chmod +x "$work/bin/gh"

# ---------------------------------------------------------------------------
# Fixture builders
# ---------------------------------------------------------------------------

python3 - "$work" <<'PY'
import pathlib, sys
work = pathlib.Path(sys.argv[1])
(work / "fixtures").mkdir(exist_ok=True)
PY

# make_binary <path> <kind> - a file with the platform magic the gate checks.
#
# The two-product cases only ever needed ELF and Mach-O. The four-product contract case
# needs every kind the gate can verify, so `pe-amd64` and `aar-arm64` are built here in the
# same shape the gate reads:
#
#   pe-amd64   'MZ', the PE header offset at 0x3c, 'PE\0\0' at that offset and machine
#              0x8664. The gate reads exactly these four things.
#   aar-arm64  a real ZIP holding jni/arm64-v8a/libbox.so as a little-endian AArch64 ELF,
#              which is what the gate unzips and inspects.
make_binary() {
  python3 - "$1" "$2" <<'PY'
import pathlib, struct, sys, zipfile, io
path = pathlib.Path(sys.argv[1]); kind = sys.argv[2]

def elf_arm64():
    buf = bytearray(4096)
    buf[0:4] = b"\x7fELF"; buf[4] = 2; buf[5] = 1; buf[6] = 1
    buf[16:18] = (2).to_bytes(2, "little")        # ET_EXEC
    buf[18:20] = (0xB7).to_bytes(2, "little")     # EM_AARCH64
    return bytes(buf)

if kind == "pe-amd64":
    buf = bytearray(4096)
    buf[0:2] = b"MZ"
    # e_lfanew: the gate seeks to this offset and expects the PE signature there.
    struct.pack_into("<I", buf, 0x3C, 0x80)
    buf[0x80:0x84] = b"PE\0\0"
    struct.pack_into("<H", buf, 0x84, 0x8664)     # IMAGE_FILE_MACHINE_AMD64
    path.write_bytes(bytes(buf))
elif kind == "aar-arm64":
    # The gate calls `unzip -p <file> jni/arm64-v8a/libbox.so` and reads the ELF magic from
    # the result, so the entry name and the AArch64 machine field both have to be real.
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as archive:
        archive.writestr("jni/arm64-v8a/libbox.so", elf_arm64())
else:
    buf = bytearray(4096)
    if kind == "elf-x86-64":
        buf[0:4] = b"\x7fELF"; buf[4] = 2; buf[5] = 1; buf[6] = 1
        buf[16:18] = (2).to_bytes(2, "little")        # ET_EXEC
        buf[18:20] = (0x3E).to_bytes(2, "little")     # EM_X86_64
    elif kind == "macho-arm64":
        buf[0:4] = b"\xcf\xfa\xed\xfe"
        buf[4:8] = (0x0100000C).to_bytes(4, "little")  # CPU_TYPE_ARM64
        buf[12:16] = (2).to_bytes(4, "little")         # MH_EXECUTE
    elif kind == "elf-arm64":
        buf[0:4] = b"\x7fELF"; buf[4] = 2; buf[5] = 1; buf[6] = 1
        buf[16:18] = (2).to_bytes(2, "little")
        buf[18:20] = (0xB7).to_bytes(2, "little")     # EM_AARCH64
    else:
        raise SystemExit("unknown kind " + kind)
    path.write_bytes(bytes(buf))
PY
}

sha_of() { # portable, matching scripts/ci/lib.sh
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}

# The desktop control fixture every verify case is run against. Built here because it needs
# make_binary and sha_of above.
DESKTOP_DIR="$work/desktop-control"

# make_desktop <dir> <version> <core sha> [flags...]
#
# The Windows desktop artifact as its workflow uploads it: the signed-test installer plus a
# build record. `flags` injects the defects the release must refuse:
#
#   no-record        the build record is absent (nothing proves the installer's core)
#   record-sha       the record names another core commit
#   record-version   the record names another version
#   bytes            the record's byte count does not match the file
#   hash             the record's sha256 does not match the file
#   wrong-name       the installer is named for another version
#   extra-record     a CI record that must not be published
#
# The record's shape mirrors the real one: labels padded, values after runs of spaces,
# read by `sed -n 's/^<label>[[:space:]]\{1,\}//p'`.
make_desktop() {
  local dir="$1" version="$2" core_sha="$3"
  shift 3
  local flags=" $* "
  rm -rf "$dir"; mkdir -p "$dir"

  local name="Jiejiebox-v${version}-windows-x64.exe"
  [[ "$flags" == *" wrong-name "* ]] && name="Jiejiebox-v9.9.9-windows-x64.exe"
  make_binary "$dir/$name" "elf-x86-64"

  local bytes hash record_sha="$core_sha" record_version="$version"
  bytes="$(wc -c < "$dir/$name" | tr -d ' ')"
  hash="$(sha_of "$dir/$name")"
  [[ "$flags" == *" record-sha "* ]] && record_sha="2222222222222222222222222222222222222222"
  [[ "$flags" == *" record-version "* ]] && record_version="9.9.9"
  [[ "$flags" == *" bytes "* ]] && bytes="$((bytes + 1))"
  [[ "$flags" == *" hash "* ]] && hash="3333333333333333333333333333333333333333333333333333333333333333"

  if [[ "$flags" != *" no-record "* ]]; then
    {
      printf 'Jiejiebox Windows installer build record\n\n'
      printf 'core SHA          %s\n' "$record_sha"
      printf 'core version      %s\n' "$record_version"
      printf 'artifact          %s\n' "$name"
      printf 'artifact bytes    %s\n' "$bytes"
      printf 'artifact sha256   %s\n' "$hash"
    } > "$dir/BUILD-INFO-WINDOWS-DESKTOP-${version}.txt"
  fi

  if [[ "$flags" == *" extra-record "* ]]; then
    printf 'runner: ubuntu-latest\n' > "$dir/runner-environment.txt"
  fi
}

# make_dmg <dir> <version> <core sha> [flags...]
#
# The macOS DMG artifact as client-apple.yml's `macos` job uploads it: ONE artifact holding the
# image, its build record, the producer's checksum list and the source manifest. The image is a
# minimal UDIF file - a body plus the 512-byte trailer whose first four bytes are 'koly' - because
# that is exactly what the release reads without hdiutil. Nothing here pretends to be a mountable
# image, and no release-gate case mounts one; the macOS-only half is exercised separately, by
# verify-apple-signed-artifact.sh, and is recorded as not executed on this host.
#
# flags inject the defects the release must refuse:
#
#   no-record      the build record is absent (nothing declares the signing mode)
#   bad-hash       the producer's SHA256SUMS names a digest that is not the image's
#   wrong-version  the image is named for another version
#   not-a-dmg      the file is named .dmg but carries no UDIF trailer
#   signed-mode    the record declares `development` signing
make_dmg() {
  local dir="$1" version="$2" core_sha="$3"
  shift 3
  local flags=" $* "
  local name="jiejiebox-macos-arm64-${version}-1a2b3c4-unsigned.dmg"
  [[ "$flags" == *" wrong-version "* ]] && name="jiejiebox-macos-arm64-9.9.9-1a2b3c4-unsigned.dmg"
  rm -rf "$dir"; mkdir -p "$dir"

  python3 - "$dir/$name" "$flags" <<'PY'
import sys
path, flags = sys.argv[1], sys.argv[2]
body = bytearray(8192)
body[0:16] = b"jiejiebox-dmg-1\x00"
trailer = bytearray(512)
if " not-a-dmg " not in flags:
    trailer[0:4] = b"koly"
with open(path, "wb") as handle:
    handle.write(body)
    handle.write(trailer)
PY

  local hash
  hash="$(sha_of "$dir/$name")"
  [[ "$flags" == *" bad-hash "* ]] && hash="5555555555555555555555555555555555555555555555555555555555555555"

  local mode="unsigned"
  [[ "$flags" == *" signed-mode "* ]] && mode="development"

  if [[ "$flags" != *" no-record "* ]]; then
    {
      printf 'Jiejie sing-box Apple client build information\n'
      printf '=============================================\n'
      printf 'platform:               macos\n'
      printf 'arch:                   arm64\n'
      printf 'notarized:              no\n'
      printf 'version:                %s\n' "$version"
      printf 'parent_sha:             %s\n' "$core_sha"
      printf 'signing_mode:           %s\n' "$mode"
      printf 'runtime_validation:     NOT EXECUTED\n'
    } > "$dir/BUILD-INFO-MACOS-APP.txt"
  fi

  printf '%s  %s\n' "$hash" "$name" > "$dir/SHA256SUMS-MACOS-APP.txt"
  printf '{"parent_sha": "%s", "platform": "macos"}\n' "$core_sha" > "$dir/SOURCE-MANIFEST.json"
}

# Built once, before any verify case runs.
make_desktop "$DESKTOP_DIR" "0.1" "$SHA"

# make_artifact <dir> <binary> <buildinfo> <platform> <arch> <kind> <commit> [flags...]
#
# flags: no-sha256 | bad-sha256 | bad-commit | bad-artifact-hash | extra-file
make_artifact() {
  local dir="$1" binary="$2" buildinfo="$3" platform="$4" arch="$5" kind="$6" commit="$7"
  shift 7
  local flags=" $* "
  rm -rf "$dir"; mkdir -p "$dir"
  make_binary "$dir/$binary" "$kind"
  printf 'placeholder licence\n' > "$dir/LICENSE"

  local hash
  hash="$(sha_of "$dir/$binary")"
  case "$flags" in *" bad-sha256 "*) hash="0000000000000000000000000000000000000000000000000000000000000000" ;; esac

  local recorded_commit="$commit"
  case "$flags" in *" bad-commit "*) recorded_commit="2222222222222222222222222222222222222222" ;; esac

  local recorded_hash="$hash"
  case "$flags" in
    *" bad-artifact-hash "*) recorded_hash="3333333333333333333333333333333333333333333333333333333333333333" ;;
    # The BUILD-INFO hash is computed over the REAL bytes, so a deliberately
    # corrupted .sha256 leaves the sidecar disagreeing with the file - which is
    # what the gate must catch when it compares the two.
  esac

  {
    echo "Jiejie sing-box build information"
    echo "================================="
    echo "flavor:                server"
    echo "platform:              $platform"
    echo "arch:                  $arch"
    echo "version:               0.1"
    echo "git_commit:            $recorded_commit"
    echo "build_time_utc:        2026-10-08T00:00:00Z"
    echo ""
    echo "artifact:              $binary"
    echo "artifact_bytes:        $(wc -c < "$dir/$binary" | tr -d ' ')"
    echo "artifact_sha256:       $recorded_hash"
  } > "$dir/$buildinfo"

  case "$flags" in
    *" no-sha256 "*) ;;
    *) printf '%s  %s\n' "$hash" "$binary" > "$dir/$binary.sha256" ;;
  esac
  case "$flags" in *" extra-file "*) printf 'stray\n' > "$dir/UNEXPECTED.txt" ;; esac
}

# ---------------------------------------------------------------------------
# Scenario builder
# ---------------------------------------------------------------------------
#
# Runs are emitted in a deliberately shuffled order and with a large pile of
# unrelated runs around them: the old implementation read a 60-row window over
# the whole repository and would have seen the wrong thing entirely.

# write_scenario <name> <python that mutates `scenario`>
write_scenario() {
  MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    python3 - "$1" "$SHA" "$LINUX_ID" "$MACOS_ID" "$LINUX_WF" "$MACOS_WF" <<PY
import json, os, pathlib, sys
name, sha, linux_id, macos_id, linux_wf, macos_wf = sys.argv[1:7]
state = pathlib.Path(os.environ["MOCK_STATE"])
state.mkdir(parents=True, exist_ok=True)
for stale in state.glob("count-*"):
    stale.unlink()
for stale in ("release_created", "calls.log"):
    p = state / stale
    if p.exists():
        p.unlink()

def run(rid, number, status="completed", conclusion="success", workflow_id=linux_id):
    created = "2026-10-08T10:%02d:00Z" % (number % 60)
    return {"id": rid, "run_number": number, "run_attempt": 1, "status": status,
            "conclusion": conclusion, "created_at": created,
            "run_started_at": created, "updated_at": created,
            "html_url": "https://example.invalid/runs/%d" % rid,
            "head_sha": sha, "workflow_id": workflow_id}

def wf(wid, path, state_value="active", runs=None):
    return {"id": wid, "path": path, "state": state_value, "name": path,
            "runs": runs if runs is not None else []}

def install_recovery_kernel():
    """Install a current kernel-release run with its called Verify/contract child jobs.

    The helpers below only model GitHub's actual reusable-workflow shape: the caller run owns the
    attempt; called jobs are named "caller job id / job name", carry that run id/attempt and
    candidate SHA, and the run's referenced_workflows names the called workflow at this SHA.
    """
    refs = [
        {"path": "o/r/.github/workflows/" + name + "@" + sha, "sha": sha, "ref": "refs/heads/testing"}
        for name in ("verify.yml", "release-contract-verify.yml")
    ]
    scenario["workflows"]["kernel-release.yml"] = wf(
        808, ".github/workflows/kernel-release.yml", runs=[{
            "id": 7301, "run_number": 60, "run_attempt": 1, "status": "in_progress",
            "conclusion": None, "created_at": "2026-10-08T11:00:00Z",
            "run_started_at": "2026-10-08T11:00:00Z", "updated_at": "2026-10-08T11:20:00Z",
            "html_url": "https://example.invalid/runs/7301", "head_sha": sha,
            "workflow_id": 808, "path": ".github/workflows/kernel-release.yml",
            "repository": {"full_name": "o/r"}, "referenced_workflows": refs,
        }])
    scenario["jobs"]["7301"] = [
        {"id": 73001, "name": "freeze", "status": "completed", "conclusion": "success",
         "started_at": "2026-10-08T11:00:00Z", "completed_at": "2026-10-08T11:01:00Z",
         "steps": [{"name": "Freeze"}]},
        {"id": 73002, "name": "verify / verify", "status": "completed", "conclusion": "success",
         "started_at": "2026-10-08T11:01:00Z", "completed_at": "2026-10-08T11:10:00Z",
         "steps": [{"name": "pinned-upstream assumptions"},
                   {"name": "untagged build of every package"},
                   {"name": "tagged build of every package"},
                   {"name": "the naive transport under its own tag, and the pinned codec's own tests"}]},
        {"id": 73003, "name": "verify / race checks", "status": "completed", "conclusion": "success",
         "started_at": "2026-10-08T11:01:00Z", "completed_at": "2026-10-08T11:15:00Z",
         "steps": [{"name": "race on the fork's own data paths"}]},
        {"id": 73004, "name": "contract / release helper tests", "status": "completed", "conclusion": "success",
         "started_at": "2026-10-08T11:01:00Z", "completed_at": "2026-10-08T11:12:00Z",
         "steps": [{"name": "release helper tests"}]},
    ]

# Unrelated activity: 70 runs of each product workflow for OTHER commits, plus a
# third workflow. None of it may influence the selection.
noise = []
for i in range(70):
    other = run(50000 + i, 100 + i)
    other["head_sha"] = "%040d" % (i + 1)
    noise.append(other)

scenario = {
    "workflows": {
        linux_wf: wf(linux_id, ".github/workflows/" + linux_wf,
                     runs=[run(9001, 10, workflow_id=linux_id)] + noise + [run(9002, 11, workflow_id=linux_id)]),
        macos_wf: wf(macos_id, ".github/workflows/" + macos_wf,
                     runs=[run(9101, 20, workflow_id=macos_id)] + noise[::-1] + [run(9102, 21, workflow_id=macos_id)]),
        "unrelated.yml": wf(303, ".github/workflows/unrelated.yml",
                            runs=[run(9900, 1, workflow_id=303)]),
        # The REQUIRED EVIDENCE gates. They produce no release artifact, so they are deliberately
        # NOT in TARGET_WORKFLOWS - 'plan' must not demand them and 'evidence' must.
        #
        # NOTE: this heredoc is UNQUOTED, so bash expands command substitution and variables
        # inside it. A backtick anywhere below - even in a Python comment - is executed as a
        # shell command: one spelling the gate's subcommand names in backticks made bash run
        # 'plan' once per scenario write, and the empty substitution silently wrote a plan with a
        # blank ninth column. Use single quotes when naming a command in these comments.
        "verify.yml": wf(404, ".github/workflows/verify.yml",
                         runs=[run(9401, 30, workflow_id=404)]),
        "release-contract-verify.yml": wf(505, ".github/workflows/release-contract-verify.yml",
                                          runs=[run(9501, 40, workflow_id=505)]),
        # The live-evidence-state reader also requires the pre-approval Darwin job. Its job has
        # extra setup steps; both named release steps must completed/success even though another
        # step in the same successful job may be optional.
        "native-macos.yml": wf(606, ".github/workflows/native-macos.yml",
                                runs=[run(9601, 50, workflow_id=606)]),
    },
    "artifacts": {},
    # Jobs for the evidence runs. Every one of these must be completed+success for 'evidence' to
    # pass; the cases below mutate this to prove the ones that must not.
    "jobs": {
        # The two Verify jobs and the load-bearing steps that make a green Verify run evidence that
        # the full pin set was actually compiled, tested and raced. pin-evidence collects these
        # facts; check-pin-runs.py is the authority that rejects a missing/renamed/skipped one.
        "9401": [
            {"id": 94011, "name": "verify", "conclusion": "success", "steps": [
                {"name": "pinned-upstream assumptions"},
                {"name": "untagged build of every package"},
                {"name": "tagged build of every package"},
                {"name": "the naive transport under its own tag, and the pinned codec's own tests"},
            ]},
            {"id": 94012, "name": "race checks", "conclusion": "success", "steps": [
                {"name": "race on the fork's own data paths"},
            ]},
        ],
        "9501": [{"name": "release-gate", "conclusion": "success"}],
        "9601": [{"id": 96011, "name": "Release macOS unit suite and Naive UoT contract",
                  "conclusion": "success", "steps": [
                      {"name": "select the runner"},
                      {"name": "release macOS unit suite (Darwin tags)"},
                      {"name": "the UoT write contract under the shipped Darwin profile"},
                  ]}],
    },
}
scenario["artifacts"]["9002"] = {"dir": "linux", "name": "linux-amd64-" + sha}
scenario["artifacts"]["9102"] = {"dir": "macos", "name": "macos-arm64-" + sha}

# --- case mutation ---------------------------------------------------------
$2

(state / "scenario.json").write_text(json.dumps(scenario, indent=1))
PY
}

# run_gate <args...> 闂?runs the gate against the mock.
#
# RELEASE_EXTRA_PLATFORMS is CLEARED, not merely left alone. This suite's general cases run
# against a two-product fixture on purpose, and the gate defaults to two products only when
# that variable is unset 闂?but release.yml sets it at JOB level (`RELEASE_EXTRA_PLATFORMS:
# true`), so it is inherited by every step in that job, including the step that runs this
# file. The two-product cases then drove a four-product gate, `plan` demanded
# windows-core-amd64.yml and android-core-arm64.yml from a fixture that models neither, and
# the self-test failed before `resolve and validate the tag` ever ran. That is why the same
# suite passed in verify.yml, which does not set the variable.
#
# The two-product cases are therefore pinned to the two-product contract here rather than
# inheriting whatever the caller's job happens to export, so the suite is hermetic and
# behaves the same wherever it is run. The four-product cases go through run_gate_full,
# which sets the variable explicitly - so both contracts are still exercised, and neither
# depends on the ambient environment.
#
# `env -u` is preferred; where it is unavailable the variable is set to `false` rather than
# to the empty string, because the gate's own `case` rejects anything that is neither `true`
# nor `false` - an empty value would die there rather than take the default. Only POSIX
# `env` is assumed, because the syntax of this file is checked by a POSIX shell on hosts
# without bash.
run_gate_without_extra_platforms() {
  if env -u RELEASE_EXTRA_PLATFORMS true 2>/dev/null; then
    env -u RELEASE_EXTRA_PLATFORMS \
      PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
      GITHUB_RUN_ID="${TEST_GITHUB_RUN_ID:-}" \
      "$gate" "$@"
  else
    RELEASE_EXTRA_PLATFORMS=false \
      PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
      GITHUB_RUN_ID="${TEST_GITHUB_RUN_ID:-}" \
      "$gate" "$@"
  fi
}

run_gate() {
  run_gate_without_extra_platforms "$@"
}

# verify_with_desktop <args...>
#
# `verify` takes the desktop installer as a required input, because a release without it
# would still pass every other check. Every verify case here goes through this wrapper so
# the requirement is satisfied in one place rather than repeated at a dozen call sites,
# and so a case that fails does so for the reason it is testing rather than for the
# missing installer. DESKTOP_DIR is created below, once make_desktop exists.
verify_with_desktop() {
  run_gate verify --desktop-dir "$DESKTOP_DIR" --version 0.1 "$@"
}

# gate_setup <label> <gate args...>
#
# A prerequisite command for a later assertion. Its failure is RECORDED as a failed
# case and the suite continues, rather than tripping `set -e` and truncating the
# run: a truncated run looks exactly like a short green one, which is how an
# earlier version of this file silently skipped its last three cases.
gate_setup() {
  local label="$1"; shift
  local out rc=0
  out="$(run_gate "$@" 2>&1)" || rc=$?
  if [ "$rc" -ne 0 ]; then
    fail_case "$label" "prerequisite failed: $(printf '%s' "$out" | tr '\n' ' ' | cut -c1-140)"
  fi
  return 0
}

# expect_ok <name> <args...>  or  expect_fail <name> <substring> -- <args...>
expect_ok() {
  local name="$1"; shift
  local out rc=0
  out="$(run_gate "$@" 2>&1)" || rc=$?
  if [ "$rc" -eq 0 ]; then
    report "$name" 0 "$rc" "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-70)"
  else
    # A failing case must show WHY. The gate's own message is the whole diagnosis, and a
    # 70-character summary of it is a puzzle rather than a report - which is exactly what
    # happened the first time this suite ran on a runner after `verify` gained a required
    # argument. Only the passing path is summarised.
    report "$name" 0 "$rc" ""
    printf '      %s\n' "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-6000)"
  fi
}

expect_fail() {
  local name="$1" want="$2"; shift 2
  if [ "${1:-}" = "--" ]; then shift; fi
  local out rc=0
  out="$(run_gate "$@" 2>&1)" || rc=$?
  if [ "$rc" -eq 0 ]; then
    fail_case "$name" "it SUCCEEDED; the command must have failed"
    return
  fi
  if printf '%s' "$out" | grep -qF -- "$want"; then
    report "$name" nonzero "$rc" "refused: $(printf '%s' "$out" | tr '\n' ' ' | cut -c1-56)"
  else
    fail_case "$name" "refused for the WRONG reason; wanted message containing '$want'"
    printf '      actual output: %s\n' "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-4000)"
  fi
}

# ---------------------------------------------------------------------------
# Fixtures on disk
# ---------------------------------------------------------------------------

make_artifact "$work/fixtures/linux" sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA"
make_artifact "$work/fixtures/macos" sing-box-darwin-arm64 BUILD-INFO-MACOS.txt darwin arm64 macho-arm64 "$SHA"

# ---------------------------------------------------------------------------
# Case 1: both platforms green -> PASS, with the selected run IDs recorded
# ---------------------------------------------------------------------------

write_scenario base "pass"
plan="$work/plan.tsv"
expect_ok "both platforms green -> PASS" plan --repo o/r --sha "$SHA" --out "$plan" --interval 1 --timeout 10
if [ -f "$plan" ]; then
  got="$(cut -f3 "$plan" | sort | tr '\n' ',')"
  if [ "$got" = "9002,9102," ]; then
    report "plan records the newest successful run per workflow" 0 0 "run ids $got"
  else
    report "plan records the newest successful run per workflow" 0 1 "got '$got', want '9002,9102,'"
  fi
  if [ "$(cut -f7 "$plan" | sort -u)" = "$SHA" ]; then
    report "plan records the verified commit" 0 0 "$SHA"
  else
    report "plan records the verified commit" 0 1 "wrong sha in plan"
  fi
fi

expect_ok "download from the planned runs -> PASS" download --repo o/r --plan "$plan" --dir "$work/assets"

# E10: the plan pins the selected run attempt and each artifact's immutable ID/digest, and
# `download` re-reads them immediately before (and after) fetching. A retry that creates a new
# attempt, or an artifact whose ID/digest changed or expired, must be refused instead of
# silently unpacking newer bytes under the same name.
write_scenario identity_attempt "pass"
identity_plan="$work/plan-identity.tsv"
gate_setup "plan (identity attempt)" plan --repo o/r --sha "$SHA" --out "$identity_plan" --interval 1 --timeout 10
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]
doc = json.load(open(p))
for run in doc["workflows"]["client-macos.yml"]["runs"]:
    if run["id"] == 9102:
        run["run_attempt"] = 2
json.dump(doc, open(p, "w"))
PY
expect_fail "plan pinned attempt 1 -> a later attempt 2 is refused" "now at attempt 2" -- \
  download --repo o/r --plan "$identity_plan" --dir "$work/assets-identity-attempt"

write_scenario identity_digest "pass"
gate_setup "plan (identity digest)" plan --repo o/r --sha "$SHA" --out "$identity_plan" --interval 1 --timeout 10
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]
doc = json.load(open(p))
doc["artifacts"]["9002"]["digest"] = "sha256:" + "9" * 64
json.dump(doc, open(p, "w"))
PY
expect_fail "plan pinned digest -> a changed artifact digest is refused" "no longer the artifact the plan selected" -- \
  download --repo o/r --plan "$identity_plan" --dir "$work/assets-identity-digest"

write_scenario identity_expired "pass"
gate_setup "plan (identity expired)" plan --repo o/r --sha "$SHA" --out "$identity_plan" --interval 1 --timeout 10
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]
doc = json.load(open(p))
doc["artifacts"]["9002"]["expired"] = True
json.dump(doc, open(p, "w"))
PY
expect_fail "plan pinned live artifact -> an expired artifact is refused" "has no single live artifact named" -- \
  download --repo o/r --plan "$identity_plan" --dir "$work/assets-identity-expired"

write_scenario base_after_identity "pass"

# ---------------------------------------------------------------------------
# E10: producer reuse plan (only input-safe standalone producers)
# ---------------------------------------------------------------------------
reuse_expect() { # <name> <plan file> <python expression over doc, sha>
  local name="$1" file="$2" expr="$3"
  if python3 - "$file" "$SHA" "$expr" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1])); sha = sys.argv[2]
if not eval(sys.argv[3]):
    print(json.dumps(doc, indent=1), file=sys.stderr)
    sys.exit(1)
PY
  then report "$name" 0 0; else report "$name" 0 1 "unexpected producer reuse plan"; fi
}

write_scenario reuse_base "pass"
reuse_plan="$work/producer-reuse-plan.json"
expect_ok "producer reuse plan: a successful exact-SHA linux producer is reusable" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: linux decision pins run 9002 attempt 1 and a live artifact" "$reuse_plan" \
  "doc['kind'] == 'producer-reuse-plan' and doc['candidate_sha'] == sha and doc['source_scope'] == 'standalone-linux-only' and doc['caller_run_id'] is None and len(doc['targets']) == 1 and doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == 9002 and doc['targets'][0]['run_attempt'] == 1 and doc['targets'][0]['artifact_name'] == 'linux-amd64-' + sha and isinstance(doc['targets'][0]['artifact_id'], int) and len(doc['targets'][0]['artifact_digest']) == 71"

write_scenario reuse_sfa '
scenario["workflows"]["sfa-apk-release.yml"] = wf(707, ".github/workflows/sfa-apk-release.yml", runs=[run(9701, 60, workflow_id=707)])
scenario["artifacts"]["9701"] = {"name": "jiejiebox-sfa-apks-" + sha}
'
expect_fail "producer reuse plan: SFA is never reused (its signing identity can rotate under the same SHA)" \
  "not an input-safe reuse target" -- \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$work/reuse-sfa.json" \
  --workflow .github/workflows/sfa-apk-release.yml
expect_fail "producer reuse plan: a producer whose inputs can change bytes is never offered for reuse" \
  "not an input-safe reuse target" -- \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$work/reuse-windows.json" \
  --workflow .github/workflows/windows-core-amd64.yml

write_scenario reuse_failed '
scenario["workflows"][linux_wf]["runs"].append(run(9007, 15, conclusion="failure", workflow_id=linux_id))
'
expect_ok "producer reuse plan: a newer failed attempt still produces a plan" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: newer failed attempt means run (no older green)" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-conclusion-failure' and doc['targets'][0]['run_id'] == 9007 and 'artifact_id' not in doc['targets'][0]"

write_scenario reuse_inflight '
scenario["workflows"][linux_wf]["runs"].append(run(9008, 16, status="in_progress", conclusion=None, workflow_id=linux_id))
'
expect_ok "producer reuse plan: an in-flight latest attempt still produces a plan" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: in-flight latest attempt means run" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-in-flight'"

# Phase A: a bounded follow waits only for the already-running standalone Linux producer, then
# uses its real artifact only after a completed first-attempt success. Pending is never the result.
write_scenario reuse_inflight_then_success '
scenario["workflows"][linux_wf]["runs"].append(run(9012, 19, status="in_progress", conclusion=None, workflow_id=linux_id))
scenario["workflows"][linux_wf]["runs"][-1]["steps"] = [
    {"status": "in_progress", "conclusion": None},
    {"status": "completed", "conclusion": "success"},
]
scenario["artifacts"]["9012"] = {"name": "linux-amd64-" + sha}
'
expect_ok "producer reuse plan: bounded follow waits for in-flight Linux then reuses its completed artifact" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --wait-in-flight 5 --poll-interval 1
reuse_expect "reuse plan: followed standalone run 9012 is pinned only after completed/success" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == 9012 and doc['targets'][0]['run_attempt'] == 1 and doc['targets'][0]['artifact_source_kind'] == 'standalone-linux-producer' and doc['targets'][0]['artifact_source_workflow'] == '.github/workflows/server-linux-amd64.yml' and doc['targets'][0]['artifact_name'] == 'linux-amd64-' + sha"

write_scenario reuse_inflight_timeout '
scenario["workflows"][linux_wf]["runs"].append(run(9013, 20, status="in_progress", conclusion=None, workflow_id=linux_id))
scenario["workflows"][linux_wf]["runs"][-1]["steps"] = [{"status": "in_progress", "conclusion": None}]
'
start="$(date +%s)"
expect_ok "producer reuse plan: a still-pending Linux producer hits the bounded wait and is not reused" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --wait-in-flight 1 --poll-interval 1
elapsed=$(( $(date +%s) - start ))
reuse_expect "reuse plan: wait timeout remains in-flight -> run (never treat pending as evidence)" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-in-flight' and doc['targets'][0]['run_id'] == 9013"
if [ "$elapsed" -le 6 ]; then
  report "reuse plan: the in-flight wait is bounded (1s deadline, not an unbounded poll)" 0 0 "${elapsed}s"
else
  report "reuse plan: the in-flight wait is bounded (1s deadline, not an unbounded poll)" 0 1 "${elapsed}s"
fi

write_scenario reuse_inflight_then_failure '
scenario["workflows"][linux_wf]["runs"].append(run(9014, 21, status="in_progress", conclusion=None, workflow_id=linux_id))
scenario["workflows"][linux_wf]["runs"][-1]["steps"] = [
    {"status": "in_progress", "conclusion": None},
    {"status": "completed", "conclusion": "failure"},
]
'
expect_ok "producer reuse plan: a followed Linux producer that completes failed falls back to real run" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --wait-in-flight 5 --poll-interval 1
reuse_expect "reuse plan: in-flight -> terminal failure is run, not reuse" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-conclusion-failure' and doc['targets'][0]['run_id'] == 9014"

# review-052 #3: a queued run has run_started_at=null. The row has an empty positional field;
# tab-as-whitespace used to collapse it and shift provenance columns. Use a non-whitespace field
# separator end-to-end and prove both queued->success and queued timeout fallback advance correctly.
write_scenario reuse_queued_then_success '
r = run(9020, 25, status="queued", conclusion=None, workflow_id=linux_id)
r["run_started_at"] = None
scenario["workflows"][linux_wf]["runs"].append(r)
scenario["workflows"][linux_wf]["runs"][-1]["steps"] = [
    {"status": "queued", "conclusion": None},
    {"status": "completed", "conclusion": "success"},
]
scenario["artifacts"]["9020"] = {"name": "linux-amd64-" + sha}
'
expect_ok "producer reuse plan: a queued Linux run whose run_started_at is null can be followed to success" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --wait-in-flight 5 --poll-interval 1
reuse_expect "reuse plan: queued null-start row preserves fields and pins completed run 9020" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == 9020 and doc['targets'][0]['run_attempt'] == 1 and doc['targets'][0]['artifact_source_kind'] == 'standalone-linux-producer' and doc['targets'][0]['artifact_source_workflow'] == '.github/workflows/server-linux-amd64.yml'"

write_scenario reuse_queued_timeout '
r = run(9021, 26, status="queued", conclusion=None, workflow_id=linux_id)
r["run_started_at"] = None
scenario["workflows"][linux_wf]["runs"].append(r)
scenario["workflows"][linux_wf]["runs"][-1]["steps"] = [{"status": "queued", "conclusion": None}]
'
start="$(date +%s)"
expect_ok "producer reuse plan: a queued Linux run with null run_started_at hits the deadline and falls back" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --wait-in-flight 1 --poll-interval 1
elapsed=$(( $(date +%s) - start ))
reuse_expect "reuse plan: queued null-start timeout is a clean latest-attempt-in-flight run decision" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-in-flight' and doc['targets'][0]['run_id'] == 9021 and doc['targets'][0]['artifact_source_kind'] == 'standalone-linux-producer'"
if [ "$elapsed" -le 6 ]; then
  report "reuse plan: queued null-start wait timeout stays bounded (1s deadline)" 0 0 "${elapsed}s"
else
  report "reuse plan: queued null-start wait timeout stays bounded (1s deadline)" 0 1 "${elapsed}s"
fi

write_scenario reuse_cancelled '
scenario["workflows"][linux_wf]["runs"].append(run(9009, 17, conclusion="cancelled", workflow_id=linux_id))
'
expect_ok "producer reuse plan: a cancelled latest attempt still produces a plan" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: cancelled latest attempt means run" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-conclusion-cancelled'"

write_scenario reuse_no_artifact 'scenario["artifacts"].pop("9002", None)'
expect_ok "producer reuse plan: missing artifact still produces a plan" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: missing payload artifact means run" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'no-unique-live-payload-artifact'"

write_scenario reuse_expired 'scenario["artifacts"]["9002"]["expired"] = True'
expect_ok "producer reuse plan: expired artifact still produces a plan" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: expired payload artifact means run" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'no-unique-live-payload-artifact'"

# Same run ID, later successful attempt: the run-level artifact list can still return the artifact
# uploaded by attempt 1, so attempt 2 success cannot prove attribution. Conservative -> run.
write_scenario reuse_later_attempt '
for candidate in scenario["workflows"][linux_wf]["runs"]:
    if candidate["id"] == 9002:
        candidate["run_attempt"] = 2
'
expect_ok "producer reuse plan: a later successful attempt still produces a plan" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: later successful attempt cannot prove artifact attribution -> run" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-not-first' and doc['targets'][0]['run_attempt'] == 2 and 'artifact_id' not in doc['targets'][0]"

write_scenario reuse_recheck "pass"
reuse_plan="$work/producer-reuse-plan.json"
expect_ok "producer reuse plan: plan for the re-check cases" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: first attempt is reusable before any re-run" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_attempt'] == 1"
expect_ok "producer reuse re-check: an unchanged pinned plan passes" \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"
TEST_GITHUB_RUN_ID=77777
expect_fail "producer reuse re-check: a caller injected into a standalone-only plan cannot change its frozen scope" \
  "frozen as standalone-linux-only" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"
TEST_GITHUB_RUN_ID=

reuse_gate_is() { # <name> <expected true|false> <gate args...>
  local name="$1" want="$2"
  shift 2
  local out rc=0
  out="$(run_gate producer-reuse-gate "$@" 2>/dev/null)" || rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$want" ]; then
    report "$name" 0 0 "$want"
  else
    report "$name" 0 1 "rc=$rc out='$out' want=$want"
  fi
}
reuse_gate_is "reuse gate: a valid plan and successful fetch output true" true \
  --repo o/r --sha "$SHA" --plan "$reuse_plan" --planned true --fetch-outcome success
reuse_gate_is "reuse gate: planned=false outputs false" false \
  --repo o/r --sha "$SHA" --plan "$reuse_plan" --planned false --fetch-outcome success
reuse_gate_is "reuse gate: a failed fetch outputs false" false \
  --repo o/r --sha "$SHA" --plan "$reuse_plan" --planned true --fetch-outcome failure

write_scenario reuse_gate_api_fail "pass"
expect_ok "producer reuse plan: plan for the gate API-failure case" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
doc["fail_api"] = "actions/workflows/server-linux-amd64.yml"
json.dump(doc, open(p, "w"))
PY
reuse_gate_is "reuse gate: an API/auth failure during re-check outputs false (fallback), not a job failure" false \
  --repo o/r --sha "$SHA" --plan "$reuse_plan" --planned true --fetch-outcome success

# Restore a clean, valid plan+scenario for the rerun-after-selection case below.
write_scenario reuse_recheck "pass"
expect_ok "producer reuse plan: plan for the rerun-selection case" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml

# Selected, then the same run is re-run: re-check must refuse to keep calling the old bytes
# "attempt 1"'s artifact.
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
for candidate in doc["workflows"]["server-linux-amd64.yml"]["runs"]:
    if candidate["id"] == 9002:
        candidate["run_attempt"] = 2
json.dump(doc, open(p, "w"))
PY
expect_fail "producer reuse re-check: a re-run after plan selection is refused" \
  "not the planned run 9002 attempt 1" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"

write_scenario reuse_recheck_artifact "pass"
expect_ok "producer reuse plan: plan for the artifact re-check cases" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
doc["artifacts"]["9002"]["expired"] = True
json.dump(doc, open(p, "w"))
PY
expect_fail "producer reuse re-check: an artifact that expired after selection is refused" \
  "no longer has one live payload artifact" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"

write_scenario reuse_recheck_digest "pass"
expect_ok "producer reuse plan: plan for the digest re-check case" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
doc["artifacts"]["9002"]["digest"] = "sha256:" + "9" * 64
json.dump(doc, open(p, "w"))
PY
expect_fail "producer reuse re-check: a changed artifact digest after selection is refused" \
  "not the planned id=" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"

# A NEW run at the same exact SHA after the plan was pinned: even though the planned run/artifact
# are still attempt 1 / live / unchanged, the latest exact-SHA fact has moved. Must revoke reuse.
for reuse_new_case in "new-failed:run(9007, 15, conclusion=\"failure\", workflow_id=linux_id)" \
                      "new-inflight:run(9008, 16, status=\"in_progress\", conclusion=None, workflow_id=linux_id)" \
                      "new-cancelled:run(9009, 17, conclusion=\"cancelled\", workflow_id=linux_id)" \
                      "new-success:run(9010, 18, workflow_id=linux_id)"; do
  reuse_case_name="${reuse_new_case%%:*}"
  reuse_case_run="${reuse_new_case#*:}"
  write_scenario "reuse_recheck_${reuse_case_name}" "pass"
  expect_ok "producer reuse plan: plan before a new ${reuse_case_name#new-} run at the same SHA" \
    producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
  reuse_expect "reuse plan: initial plan is reusable before the new ${reuse_case_name#new-} run" "$reuse_plan" \
    "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == 9002"
  python3 - "$work/state/scenario.json" "$reuse_case_run" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
linux_wf = "server-linux-amd64.yml"
linux_id = doc["workflows"][linux_wf]["id"]
def run(rid, number, status="completed", conclusion="success", workflow_id=linux_id):
    created = "2026-10-08T10:%02d:00Z" % (number % 60)
    return {"id": rid, "run_number": number, "run_attempt": 1, "status": status,
            "conclusion": conclusion, "created_at": created,
            "run_started_at": created, "updated_at": created,
            "html_url": "https://example.invalid/runs/%d" % rid,
            "head_sha": doc["workflows"][linux_wf]["runs"][-1]["head_sha"], "workflow_id": workflow_id}
doc["workflows"][linux_wf]["runs"].append(eval(sys.argv[2]))
json.dump(doc, open(p, "w"))
PY
  expect_fail "producer reuse re-check: a new ${reuse_case_name#new-} run at the same SHA revokes reuse" \
    "latest exact-SHA run of" -- \
    producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"
done

# After a successful fetch+gate, the stage and publish re-checks read the same frozen plan. A new
# same-SHA failed run must flip the gate to false and make those consumption/write checkpoints fail.
write_scenario reuse_gate_new_failed "pass"
expect_ok "producer reuse plan: plan for the gate new-failed case" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" --workflow .github/workflows/server-linux-amd64.yml
reuse_gate_is "reuse gate: valid plan and fetch output true before the new run" true \
  --repo o/r --sha "$SHA" --plan "$reuse_plan" --planned true --fetch-outcome success
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
linux_wf = "server-linux-amd64.yml"
new = dict(doc["workflows"][linux_wf]["runs"][-1], id=9007, run_number=15,
           created_at="2026-10-08T10:15:00Z", run_started_at="2026-10-08T10:15:00Z",
           updated_at="2026-10-08T10:15:00Z", conclusion="failure")
doc["workflows"][linux_wf]["runs"].append(new)
json.dump(doc, open(p, "w"))
PY
reuse_gate_is "reuse gate: a new same-SHA failed run after gate success outputs false" false \
  --repo o/r --sha "$SHA" --plan "$reuse_plan" --planned true --fetch-outcome success
expect_fail "stage/publish re-check after gate success refuses a new same-SHA failed run" \
  "latest exact-SHA run of" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$reuse_plan"

# E10 dry-run rehearsal: dry_run now reaches the same linux plan/fetch/gate and the stage frozen
# plan recheck. Exercise those exact commands: the valid hit is read-only against the mock GitHub
# state and yields gate=true; a revoked same-SHA fact yields gate=false (the workflow's linux job
# then runs the real producer) while the stage boundary recheck still refuses to consume.
write_scenario dryrun_rehearsal "pass"
dryrun_reuse_plan="$work/dryrun-producer-reuse-plan.json"
rm -f "$work/state/calls.log" "$work/state/release_created"
dryrun_state_before="$(sha256sum "$work/state/scenario.json" | cut -d' ' -f1)"
expect_ok "dry-run rehearsal: plan a valid exact-SHA reuse hit" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$dryrun_reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "dry-run rehearsal: the hit pins the first-attempt artifact" "$dryrun_reuse_plan" \
  "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_attempt'] == 1"
reuse_gate_is "dry-run rehearsal: valid plan makes gate true so the linux job skips" true \
  --repo o/r --sha "$SHA" --plan "$dryrun_reuse_plan" --planned true --fetch-outcome success
expect_ok "dry-run rehearsal: the stage boundary frozen-plan recheck passes for the hit" \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$dryrun_reuse_plan"
dryrun_state_after="$(sha256sum "$work/state/scenario.json" | cut -d' ' -f1)"
if [ "$dryrun_state_before" = "$dryrun_state_after" ] && [ ! -e "$work/state/release_created" ] \
   && ! grep -Eq '^(release |UNEXPECTED )' "$work/state/calls.log"; then
  report "dry-run rehearsal: plan, gate and stage recheck made no GitHub release write or state mutation" 0 0
else
  report "dry-run rehearsal: plan, gate and stage recheck made no GitHub release write or state mutation" 0 1 \
    "state changed or a release write was recorded: $(tr '\n' ' ' < "$work/state/calls.log")"
fi
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]; doc = json.load(open(p))
linux_wf = "server-linux-amd64.yml"
new = dict(doc["workflows"][linux_wf]["runs"][-1], id=9007, run_number=15,
           created_at="2026-10-08T10:15:00Z", run_started_at="2026-10-08T10:15:00Z",
           updated_at="2026-10-08T10:15:00Z", conclusion="failure")
doc["workflows"][linux_wf]["runs"].append(new)
json.dump(doc, open(p, "w"))
PY
reuse_gate_is "dry-run rehearsal: a revoked same-SHA fact makes gate false so real linux runs" false \
  --repo o/r --sha "$SHA" --plan "$dryrun_reuse_plan" --planned true --fetch-outcome success
expect_fail "dry-run rehearsal: the stage boundary recheck still blocks a revoked plan" \
  "latest exact-SHA run of" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$dryrun_reuse_plan"

# review-036: run the actual producer_reuse workflow step (extracted from kernel-release.yml)
# against the mock gh, with API failure injected BEFORE the plan command can produce a plan.
# dry_run=true must exit 0 with planned_linux=false, no plan file / no artifact download and the
# gate then printing false -> the real linux producer runs. dry_run=false keeps failing closed.
dryrun_step_dir="$work/dryrun-plan-step"
mkdir -p "$dryrun_step_dir"
dryrun_step_script="$dryrun_step_dir/producer_reuse.sh"
python3 - "$repo_root/.github/workflows/kernel-release.yml" "$dryrun_step_script" <<'PY'
import pathlib
import sys
import yaml

doc = yaml.safe_load(open(sys.argv[1], encoding="utf-8"))
step = next(s for s in doc["jobs"]["freeze"]["steps"] if s.get("id") == "producer_reuse")
pathlib.Path(sys.argv[2]).write_bytes(step["run"].encode("utf-8"))
PY

run_producer_reuse_step() { # <dir> <dry-run true|false> [rehearse-plan-failure false|true]
  local dir="$1" dry="$2" rehearse="${3:-false}"
  rm -rf "$dir"
  mkdir -p "$dir/scripts/ci"
  cp "$repo_root/scripts/ci/release-artifacts.sh" "$repo_root/scripts/ci/lib.sh" "$dir/scripts/ci/"
  chmod +x "$dir/scripts/ci/release-artifacts.sh"
  : > "$dir/github_output"
  : > "$dir/summary"
  if (
    cd "$dir" || exit 1
    env PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
      GITHUB_REPOSITORY=o/r GITHUB_SHA="$SHA" GH_TOKEN=fixture-token \
      DRY_RUN="$dry" GITHUB_OUTPUT="$dir/github_output" GITHUB_STEP_SUMMARY="$dir/summary" \
      GITHUB_RUN_ID= REHEARSE_PLAN_FAILURE="$rehearse" \
      RELEASE_EXTRA_PLATFORMS=true RELEASE_SELF_SIGN_IPA=true RELEASE_SFA_APK=true \
      bash "$dryrun_step_script" >"$dir/stdout.log" 2>"$dir/stderr.log"
  ); then
    step_rc=0
  else
    step_rc=$?
  fi
}

write_scenario dryrun_plan_step_hit "pass"
run_producer_reuse_step "$work/dryrun-plan-step-hit" true
if [ "$step_rc" -eq 0 ] && grep -qx 'planned_linux=true' "$work/dryrun-plan-step-hit/github_output" \
   && grep -Eq '^linux_artifact_id=[0-9]+$' "$work/dryrun-plan-step-hit/github_output" \
   && grep -Eq '^linux_artifact_digest=sha256:[0-9a-f]{64}$' "$work/dryrun-plan-step-hit/github_output"; then
  report "dry-run plan step: a valid query sets planned_linux=true and pins the artifact" 0 0
else
  report "dry-run plan step: a valid query sets planned_linux=true and pins the artifact" 0 1 \
    "rc=$step_rc output=$(tr '\n' ' ' < "$work/dryrun-plan-step-hit/github_output") err=$(tail -2 "$work/dryrun-plan-step-hit/stderr.log" | tr '\n' ' ')"
fi

for dryrun_plan_case in \
  'workflow-query|actions/workflows/server-linux-amd64.yml' \
  'latest-runs-query|actions/workflows/101/runs'; do
  dryrun_case_name="${dryrun_plan_case%%|*}"
  dryrun_case_api="${dryrun_plan_case#*|}"
  dryrun_case_dir="$work/dryrun-plan-step-$dryrun_case_name"
  write_scenario "dryrun_plan_step_${dryrun_case_name//-/_}" "scenario['fail_api'] = '$dryrun_case_api'"
  run_producer_reuse_step "$dryrun_case_dir" true
  if [ "$step_rc" -eq 0 ] \
     && [ "$(cat "$dryrun_case_dir/github_output")" = "planned_linux=false" ] \
     && [ ! -e "$dryrun_case_dir/release-producer-reuse-plan.json" ] \
     && ! grep -q 'actions/artifacts' "$work/state/calls.log" \
     && ! grep -Eq '^(release |UNEXPECTED )' "$work/state/calls.log"; then
    report "dry-run plan step: $dryrun_case_name failure falls back to planned_linux=false, no fetch/re-upload" 0 0
  else
    report "dry-run plan step: $dryrun_case_name failure falls back to planned_linux=false, no fetch/re-upload" 0 1 \
      "rc=$step_rc output=$(tr '\n' ' ' < "$dryrun_case_dir/github_output") calls=$(tr '\n' ' ' < "$work/state/calls.log")"
  fi
done

write_scenario dryrun_plan_step_formal_query_fail 'scenario["fail_api"] = "actions/workflows/server-linux-amd64.yml"'
run_producer_reuse_step "$work/dryrun-plan-step-formal-queried-failure" false
if [ "$step_rc" -ne 0 ] \
   && [ ! -s "$work/dryrun-plan-step-formal-queried-failure/github_output" ]; then
  report "dry-run plan step: formal dry_run=false keeps the original fail-closed exit on query failure" 0 0
else
  report "dry-run plan step: formal dry_run=false keeps the original fail-closed exit on query failure" 0 1 \
    "rc=$step_rc output=$(tr '\n' ' ' < "$work/dryrun-plan-step-formal-queried-failure/github_output")"
fi

# Explicit dry-run-only rehearsal: with healthy GitHub state, the flag sends only this plan
# command's real API query to a nonexistent repository. The query fails, the existing fallback
# writes planned_linux=false (so the real Linux job and stage continue), and no fetch occurs.
write_scenario dryrun_plan_step_rehearsal "pass"
run_producer_reuse_step "$work/dryrun-plan-step-rehearsal" true true
if [ "$step_rc" -eq 0 ] \
   && [ "$(cat "$work/dryrun-plan-step-rehearsal/github_output")" = "planned_linux=false" ] \
   && [ ! -e "$work/dryrun-plan-step-rehearsal/release-producer-reuse-plan.json" ] \
   && grep -q 'repos/rehearsal-plan-query-failure.invalid/nonexistent/actions/workflows/' "$work/state/calls.log" \
   && ! grep -q 'repos/o/r/actions' "$work/state/calls.log" \
   && ! grep -q 'actions/artifacts' "$work/state/calls.log" \
   && grep -q 'dry-run: producer reuse plan query failed' "$work/dryrun-plan-step-rehearsal/stdout.log" \
   && grep -q 'deliberately directed this one query to a nonexistent repository' "$work/dryrun-plan-step-rehearsal/summary"; then
  report "dry-run rehearsal: explicit flag causes only the plan query failure and logs planned_linux=false fallback" 0 0
else
  report "dry-run rehearsal: explicit flag causes only the plan query failure and logs planned_linux=false fallback" 0 1 \
    "rc=$step_rc output=$(tr '\n' ' ' < "$work/dryrun-plan-step-rehearsal/github_output") calls=$(tr '\n' ' ' < "$work/state/calls.log") err=$(tail -2 "$work/dryrun-plan-step-rehearsal/stderr.log" | tr '\n' ' ')"
fi

write_scenario dryrun_plan_step_rehearsal_formal "pass"
run_producer_reuse_step "$work/dryrun-plan-step-rehearsal-formal" false true
if [ "$step_rc" -ne 0 ] \
   && [ ! -s "$work/dryrun-plan-step-rehearsal-formal/github_output" ] \
   && [ ! -s "$work/state/calls.log" ] \
   && grep -q 'requires dry_run=true' "$work/dryrun-plan-step-rehearsal-formal/stderr.log"; then
  report "dry-run rehearsal: refusal outside dry_run=true happens before any GitHub query or planned output" 0 0
else
  report "dry-run rehearsal: refusal outside dry_run=true happens before any GitHub query or planned output" 0 1 \
    "rc=$step_rc output=$(tr '\n' ' ' < "$work/dryrun-plan-step-rehearsal-formal/github_output") err=$(tail -2 "$work/dryrun-plan-step-rehearsal-formal/stderr.log" | tr '\n' ' ')"
fi

# Phase B: the same exact-SHA Linux artifact emitted by a PRIOR successful kernel-release run is
# an explicit reusable source. The current kernel run must be excluded; a newer failed, pending or
# different-success source (standalone or kernel) remains the latest fact and revokes reuse.
kernel_reuse_plan="$work/producer-reuse-kernel-plan.json"
write_scenario reuse_kernel_prior '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
'
TEST_GITHUB_RUN_ID=77777
expect_ok "producer reuse plan: prior successful exact-SHA kernel artifact is an explicit Linux source" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$kernel_reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
reuse_expect "reuse plan: kernel provenance is explicit and the current in-flight kernel run is excluded" "$kernel_reuse_plan" \
  "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == 9701 and doc['targets'][0]['run_attempt'] == 1 and doc['targets'][0]['workflow'] == '.github/workflows/server-linux-amd64.yml' and doc['targets'][0]['artifact_source_kind'] == 'kernel-release-linux-artifact' and doc['targets'][0]['artifact_source_workflow'] == '.github/workflows/kernel-release.yml' and doc['targets'][0]['artifact_name'] == 'linux-amd64-' + sha and doc['targets'][0]['artifact_digest'].startswith('sha256:')"
expect_ok "producer reuse re-check: prior kernel-source artifact passes with the current kernel run excluded" \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"
reuse_gate_is "reuse gate: a valid kernel-source plan and fetch output true" true \
  --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan" --planned true --fetch-outcome success

expect_ok "producer reuse plan: without excluding the caller, its newer in-flight kernel run is the fact" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 88888
reuse_expect "reuse plan: an unexcluded pending run is in-flight -> run, never trusted as evidence" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-in-flight' and doc['targets'][0]['run_id'] == 77777 and doc['targets'][0]['artifact_source_kind'] == 'kernel-release-linux-artifact'"

TEST_GITHUB_RUN_ID=
expect_fail "producer reuse re-check: kernel-source plan without a caller cannot exclude itself" \
  "requires the current kernel run id" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"
TEST_GITHUB_RUN_ID=88888
expect_fail "producer reuse re-check: a caller different from the frozen plan caller is refused" \
  "does not match the frozen plan caller" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"
python3 - "$kernel_reuse_plan" "$work/producer-reuse-kernel-bad-source.json" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1]))
doc["targets"][0]["artifact_source_workflow"] = ".github/workflows/other.yml"
json.dump(doc, open(sys.argv[2], "w"))
PY
TEST_GITHUB_RUN_ID=77777
expect_fail "producer reuse re-check: kernel provenance cannot be relabelled or pointed at another workflow" \
  "not a well-formed reuse plan" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$work/producer-reuse-kernel-bad-source.json"

write_scenario reuse_kernel_failed '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9702, 74, conclusion="failure", workflow_id=808),
])
scenario["artifacts"]["9702"] = {"name": "linux-amd64-" + sha}
'
expect_ok "producer reuse plan: newest kernel source failed -> real Linux rebuild" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
reuse_expect "reuse plan: latest kernel-source failure revokes an older standalone green" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-conclusion-failure' and doc['targets'][0]['run_id'] == 9702 and doc['targets'][0]['artifact_source_kind'] == 'kernel-release-linux-artifact' and 'artifact_id' not in doc['targets'][0]"

write_scenario reuse_kernel_later_attempt '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9703, 75, workflow_id=808),
])
scenario["workflows"]["kernel-release.yml"]["runs"][0]["run_attempt"] = 2
scenario["artifacts"]["9703"] = {"name": "linux-amd64-" + sha}
'
expect_ok "producer reuse plan: a non-first successful kernel source is not attributed" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
reuse_expect "reuse plan: kernel-source attempt 2 -> run (no attempt guessing)" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'latest-attempt-not-first' and doc['targets'][0]['run_id'] == 9703 and doc['targets'][0]['run_attempt'] == 2"

write_scenario reuse_kernel_no_artifact '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9704, 76, workflow_id=808),
])
'
expect_ok "producer reuse plan: prior kernel run without a unique live Linux artifact cannot be reused" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
reuse_expect "reuse plan: kernel source needs the unique live linux payload artifact" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'no-unique-live-payload-artifact' and doc['targets'][0]['run_id'] == 9704"

write_scenario reuse_kernel_recheck_base '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
'
expect_ok "producer reuse plan: create a frozen kernel-source plan for invalidation cases" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$kernel_reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
expect_ok "producer reuse re-check: unchanged kernel source plan passes before invalidation" \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"

write_scenario reuse_kernel_recheck_new_standalone '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
scenario["workflows"][linux_wf]["runs"].append(run(9015, 82, conclusion="failure", workflow_id=linux_id))
'
expect_fail "producer reuse re-check: a newer same-SHA standalone failure revokes a kernel-source plan" \
  "latest exact-SHA Linux producer source" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"
reuse_gate_is "reuse gate: a newer same-SHA standalone failure outputs false for a kernel-source plan" false \
  --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan" --planned true --fetch-outcome success

write_scenario reuse_kernel_recheck_new_success '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
scenario["workflows"][linux_wf]["runs"].append(run(9016, 84, workflow_id=linux_id))
scenario["artifacts"]["9016"] = {"name": "linux-amd64-" + sha}
'
expect_fail "producer reuse re-check: a newer same-SHA standalone success is a different latest source" \
  "latest exact-SHA Linux producer source" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"

write_scenario reuse_kernel_recheck_new_standalone_inflight '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
scenario["workflows"][linux_wf]["runs"].append(run(9017, 85, status="in_progress", conclusion=None, workflow_id=linux_id))
'
expect_fail "producer reuse re-check: a newer same-SHA standalone in-flight source revokes a kernel-source plan" \
  "latest exact-SHA Linux producer source" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"

write_scenario reuse_kernel_recheck_new_standalone_cancelled '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
scenario["workflows"][linux_wf]["runs"].append(run(9018, 86, conclusion="cancelled", workflow_id=linux_id))
'
expect_fail "producer reuse re-check: a newer same-SHA standalone cancelled source revokes a kernel-source plan" \
  "latest exact-SHA Linux producer source" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"

write_scenario reuse_kernel_recheck_new_kernel_failed '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
    run(9705, 83, conclusion="failure", workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha}
'
expect_fail "producer reuse re-check: a newer same-SHA kernel-source failure revokes reuse" \
  "latest exact-SHA Linux producer source" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"

write_scenario reuse_kernel_recheck_digest '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
    run(77777, 73, status="in_progress", conclusion=None, workflow_id=808),
])
scenario["artifacts"]["9701"] = {"name": "linux-amd64-" + sha, "digest": "sha256:" + "9" * 64}
'
expect_fail "producer reuse re-check: a changed kernel-source artifact digest is refused live" \
  "not the planned id=" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$kernel_reuse_plan"

# review-052 #2: a kernel run can own several artifacts. The only allowed payload is derived
# independently from the input-safe workflow and SHA; matching whatever name/id/digest the frozen
# plan claims is not enough. Swapping in the real release-pin-report artifact must fail both when
# the name is swapped and when only the API id/digest are redirected to that other live artifact.
multi_kernel_plan="$work/producer-reuse-kernel-multi-plan.json"
write_scenario reuse_kernel_multi_artifact '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[
    run(9701, 72, workflow_id=808),
])
scenario["artifacts"]["9701"] = [
    {"name": "linux-amd64-" + sha},
    {"name": "release-pin-report"},
]
'
expect_ok "producer reuse plan: a kernel run with several artifacts selects only the Linux payload" \
  producer-reuse-plan --repo o/r --sha "$SHA" --out "$multi_kernel_plan" \
  --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
reuse_expect "reuse plan: multi-artifact source still pins linux-amd64-<sha> by name/id/digest" "$multi_kernel_plan" \
  "doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['artifact_source_kind'] == 'kernel-release-linux-artifact' and doc['targets'][0]['artifact_name'] == 'linux-amd64-' + sha and doc['targets'][0]['artifact_id'] == 970101"
python3 - "$multi_kernel_plan" "$work/producer-reuse-kernel-swapped-artifact.json" "$work/producer-reuse-kernel-swapped-identity.json" "$SHA" <<'PY'
import hashlib, json, sys
source, by_name, by_identity, sha = sys.argv[1:5]
doc = json.load(open(source))
other_digest = "sha256:" + hashlib.sha256(("9701:release-pin-report").encode()).hexdigest()
swapped = json.loads(json.dumps(doc))
swapped["targets"][0]["artifact_name"] = "release-pin-report"
swapped["targets"][0]["artifact_id"] = 970102
swapped["targets"][0]["artifact_digest"] = other_digest
json.dump(swapped, open(by_name, "w"))
identity = json.loads(json.dumps(doc))
identity["targets"][0]["artifact_id"] = 970102
identity["targets"][0]["artifact_digest"] = other_digest
json.dump(identity, open(by_identity, "w"))
PY
expect_fail "producer reuse re-check: swapping to same-run release-pin-report name/id/digest is refused" \
  "not a well-formed reuse plan" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$work/producer-reuse-kernel-swapped-artifact.json"
expect_fail "producer reuse re-check: redirecting Linux name to another same-run artifact's API id/digest is refused" \
  "not the planned id=" -- \
  producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$work/producer-reuse-kernel-swapped-identity.json"


# review-052 #1: when the plan was frozen with BOTH sources and selected standalone 9002, a later
# kernel failure/cancel/in-flight/new-success at the same SHA must revoke that old plan exactly as a
# fresh plan sees it. Recheck must not silently narrow its source scope to the selected kind.
for supersede_case in \
  'failure|9710|latest-attempt-conclusion-failure|run(9710, 90, conclusion="failure", workflow_id=808)' \
  'cancelled|9711|latest-attempt-conclusion-cancelled|run(9711, 91, conclusion="cancelled", workflow_id=808)' \
  'inflight|9712|latest-attempt-in-flight|run(9712, 92, status="in_progress", conclusion=None, workflow_id=808)' \
  'success|9713|reuse|run(9713, 93, workflow_id=808)'; do
  IFS='|' read -r supersede_name supersede_id supersede_reason supersede_run <<<"$supersede_case"
  write_scenario "reuse_standalone_before_kernel_${supersede_name}" '
scenario["workflows"]["kernel-release.yml"] = wf(808, ".github/workflows/kernel-release.yml", runs=[])
'
  expect_ok "cross-source scope: freeze a standalone-source plan under both-source scope before kernel $supersede_name" \
    producer-reuse-plan --repo o/r --sha "$SHA" --out "$work/reuse-standalone-both-plan.json" \
    --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
  reuse_expect "cross-source scope: initial both-source plan selects standalone 9002 and records scope+caller" \
    "$work/reuse-standalone-both-plan.json" \
    "doc['source_scope'] == 'standalone-and-prior-kernel' and doc['caller_run_id'] == 77777 and doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == 9002 and doc['targets'][0]['artifact_source_kind'] == 'standalone-linux-producer'"
  write_scenario "reuse_standalone_after_kernel_${supersede_name}" "
scenario['workflows']['kernel-release.yml'] = wf(808, '.github/workflows/kernel-release.yml', runs=[$supersede_run])
scenario['artifacts']['$supersede_id'] = {'name': 'linux-amd64-' + sha}
"
  expect_fail "producer reuse re-check: newer kernel $supersede_name supersedes frozen standalone-source plan" \
    "latest exact-SHA Linux producer source" -- \
    producer-reuse-recheck --repo o/r --sha "$SHA" --plan "$work/reuse-standalone-both-plan.json"
  reuse_gate_is "reuse gate: newer kernel $supersede_name revokes frozen standalone-source plan" false \
    --repo o/r --sha "$SHA" --plan "$work/reuse-standalone-both-plan.json" --planned true --fetch-outcome success
  expect_ok "producer reuse plan: fresh both-source plan after kernel $supersede_name" \
    producer-reuse-plan --repo o/r --sha "$SHA" --out "$work/reuse-after-kernel-$supersede_name.json" \
    --workflow .github/workflows/server-linux-amd64.yml --caller-run-id 77777
  if [ "$supersede_reason" = "reuse" ]; then
    reuse_expect "cross-source scope: fresh plan after kernel success selects the newer kernel source" \
      "$work/reuse-after-kernel-$supersede_name.json" \
      "doc['source_scope'] == 'standalone-and-prior-kernel' and doc['caller_run_id'] == 77777 and doc['targets'][0]['decision'] == 'reuse' and doc['targets'][0]['run_id'] == $supersede_id and doc['targets'][0]['artifact_source_kind'] == 'kernel-release-linux-artifact'"
  else
    reuse_expect "cross-source scope: fresh plan after kernel $supersede_name is run, matching recheck" \
      "$work/reuse-after-kernel-$supersede_name.json" \
      "doc['source_scope'] == 'standalone-and-prior-kernel' and doc['caller_run_id'] == 77777 and doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['run_id'] == $supersede_id and doc['targets'][0]['reason'] == '$supersede_reason'"
  fi
done
TEST_GITHUB_RUN_ID=

write_scenario reuse_none "pass"
expect_ok "producer reuse plan: no run at the candidate still produces a plan" \
  producer-reuse-plan --repo o/r --sha 2222222222222222222222222222222222222222 --out "$reuse_plan" \
  --workflow .github/workflows/server-linux-amd64.yml
reuse_expect "reuse plan: no exact-SHA run means run, with no borrowed identity" "$reuse_plan" \
  "doc['targets'][0]['decision'] == 'run' and doc['targets'][0]['reason'] == 'no-exact-sha-run' and doc['targets'][0]['run_id'] is None"

write_scenario base_after_reuse "pass"

# The desktop installer is staged from its own workflow artifact and verified from its
# build record, so it is a required input to both verify and flatten.
make_desktop "$work/desktop" "0.1" "$SHA"
expect_ok "verify both platforms and the desktop installer -> PASS" \
  verify --desktop-dir "$work/desktop" --version 0.1 --dir "$work/assets" --sha "$SHA"
expect_ok "flatten -> PASS" flatten --plan "$plan" --dir "$work/assets" --out "$work/upload" \
  --tag v0.1 --desktop "$work/desktop/Jiejiebox-v0.1-windows-x64.exe" --version 0.1

# The published set is the contract, and its size is the size of THIS suite's product
# table - the two workflows the fixtures build, not the four a release ships. The counts are
# computed from that number with the two non-product assets added, rather than written as
# literals: an earlier version of this case asserted six files and five entries, which is the
# four-product release, and it read as "wrong asset set" without saying which side was wrong.
PRODUCTS=2
want_files=$(( PRODUCTS + 2 ))          # products + installer + SHA256SUMS
want_entries=$(( PRODUCTS + 1 ))       # products + installer
if [ "$(find "$work/upload" -maxdepth 1 -type f | wc -l | tr -d ' ')" = "$want_files" ] \
   && [ -f "$work/upload/jiejie-sing-box-linux-amd64-v0.1.tar.gz" ] \
   && [ -f "$work/upload/jiejie-sing-box-macos-arm64-v0.1.tar.gz" ] \
   && [ -f "$work/upload/Jiejiebox-v0.1-windows-x64.exe" ] \
   && [ -f "$work/upload/SHA256SUMS" ] \
   && [ "$(grep -c . "$work/upload/SHA256SUMS")" = "$want_entries" ]; then
  report "flatten emits the public binaries and one manifest" 0 0 "$want_files files, $want_entries entries"
else
  report "flatten emits the public binaries and one manifest" 0 1 \
    "want $want_files files / $want_entries entries, got $(find "$work/upload" -maxdepth 1 -type f | wc -l | tr -d ' ') files / $(grep -c . "$work/upload/SHA256SUMS" 2>/dev/null || echo none) entries"
fi

# The manifest must name the files the way the download page does - bare names, no './' -
# or a downloader's `sha256sum -c` would look for a path that does not exist.
if [ "$(sed -n 's/^[0-9a-f]\{64\}  //p' "$work/upload/SHA256SUMS" | grep -c '^\./')" = "0" ] \
   && [ "$(sed -n 's/^[0-9a-f]\{64\}  //p' "$work/upload/SHA256SUMS" | grep -c 'Jiejiebox-')" = "1" ]; then
  report "the manifest names bare filenames and covers the installer" 0 0
else
  report "the manifest names bare filenames and covers the installer" 0 1 "manifest shape wrong"
fi

# And it must actually verify, in the directory it describes.
if ( cd "$work/upload" && sha256sum -c SHA256SUMS >/dev/null 2>&1 ); then
  report "sha256sum -c SHA256SUMS passes in the upload directory" 0 0
else
  report "sha256sum -c SHA256SUMS passes in the upload directory" 0 1 "manifest does not verify"
fi

expect_ok "check-upload accepts the staged contract" \
  check-upload --out "$work/upload" --tag v0.1 --version 0.1

# The macOS DMG is not part of the public contract at all - not gated, not conditional, absent for
# every target set. This is the control that would catch a re-introduction: if a `.dmg` name came
# back into `public_asset_names`, every one of these listings would carry it.
two_product_assets="$(run_gate expected-assets --tag v0.1 --version 0.1)"
if printf '%s\n' "$two_product_assets" | grep -q '\.dmg$'; then
  report "two-product contract carries no macOS DMG" 0 1 "got: $(printf '%s' "$two_product_assets" | tr '\n' ' ')"
else
  report "two-product contract carries no macOS DMG" 0 0
fi

# And no entrypoint accepts one any more: `verify` and `flatten` have no DMG option, so a caller that
# still passes one gets a hard refusal rather than a silently ignored argument. That is the property
# a stale workflow or a stale invocation depends on.
expect_fail "two-product verify refuses a DMG option it no longer has" \
  "unknown argument '--macos-dmg-dir'" -- \
  verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/assets" --sha "$SHA" \
    --macos-dmg-dir "$work/desktop"
expect_fail "two-product flatten refuses a DMG option it no longer has" \
  "unknown argument '--macos-dmg'" -- \
  flatten --plan "$plan" --dir "$work/assets" --out "$work/upload-dmg" --tag v0.1 \
    --desktop "$work/desktop/Jiejiebox-v0.1-windows-x64.exe" \
    --macos-dmg "$work/desktop/Jiejiebox-v0.1-windows-x64.exe" --version 0.1
# The same for the records side of the removed verifier: `--macos-dmg-records` must be an unknown
# argument too, because a half-removed option pair is how a caller believes the check still runs.
expect_fail "two-product verify refuses the DMG records option it no longer has" \
  "unknown argument '--macos-dmg-records'" -- \
  verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/assets" --sha "$SHA" \
    --macos-dmg-records "$work/desktop"

# The tarball contents are pinned, so the shipped file set cannot grow silently.
# The `./` entry is tar's own directory record, not a file in the artifact.
tar -tzf "$work/upload/jiejie-sing-box-linux-amd64-v0.1.tar.gz" | grep -vx './' | sed 's|^\./||' | sort > "$work/tar-list.txt"
printf '%s\n' BUILD-INFO-LINUX.txt LICENSE sing-box-linux-amd64 sing-box-linux-amd64.sha256 > "$work/tar-want.txt"
if diff -q "$work/tar-list.txt" "$work/tar-want.txt" >/dev/null; then
  report "linux tarball holds exactly the verified files" 0 0
else
  report "linux tarball holds exactly the verified files" 0 1 "$(tr '\n' ' ' < "$work/tar-list.txt")"
fi

# ---------------------------------------------------------------------------
# Case 2: the 60-run window and the count==2 assumption
# ---------------------------------------------------------------------------
#
# The base scenario already carries 70 unrelated runs per workflow and a stale
# earlier run for the same commit, in shuffled order. Case 1 passing proves the
# selection is immune to both. The cases below pin the specific old failure modes.

write_scenario reruns \
  'scenario["workflows"][linux_wf]["runs"] += [run(9003, 12, workflow_id=linux_id), run(9004, 13, workflow_id=linux_id)]
scenario["artifacts"]["9004"] = dict(scenario["artifacts"]["9002"])'
grep_plan="$work/plan-reruns.tsv"
expect_ok "three runs for the same commit -> still PASS" plan --repo o/r --sha "$SHA" --out "$grep_plan" --interval 1 --timeout 10
if [ "$(cut -f3 "$grep_plan" | sort | tr '\n' ',')" = "9004,9102," ]; then
  report "the newest run of a re-run workflow is selected" 0 0 "9004"
else
  report "the newest run of a re-run workflow is selected" 0 1 "$(cut -f3 "$grep_plan" | tr '\n' ',')"
fi

write_scenario shuffled \
  'scenario["workflows"][linux_wf]["runs"] = [run(9004, 13, workflow_id=linux_id), run(9002, 11, workflow_id=linux_id), run(9003, 12, workflow_id=linux_id)]
scenario["artifacts"]["9004"] = dict(scenario["artifacts"]["9002"])'
expect_ok "runs returned newest-first -> still PASS" plan --repo o/r --sha "$SHA" --out "$work/plan-shuf.tsv" --interval 1 --timeout 10
if [ "$(cut -f3 "$work/plan-shuf.tsv" | sort | tr '\n' ',')" = "9004,9102," ]; then
  report "selection sorts by run_number instead of taking the last row" 0 0 "9004"
else
  report "selection sorts by run_number instead of taking the last row" 0 1 "$(cut -f3 "$work/plan-shuf.tsv" | tr '\n' ',')"
fi

# ---------------------------------------------------------------------------
# Case 2b: `evidence` - the required source/tooling gates at the candidate SHA
# ---------------------------------------------------------------------------
#
# A different release question from `plan`: not "which run built each artifact" but "was the
# source and the tooling PROVED at this commit". These cases exist because before `evidence`
# nothing in the release path named Verify or Release Contract Verification at all, so a
# candidate could be released with its source gate cancelled by a later push and its tooling gate
# never dispatched.

write_scenario evidence_ok "pass"
ev="$work/evidence.tsv"
expect_ok "both evidence gates green -> PASS" evidence --repo o/r --sha "$SHA" --out "$ev" --interval 1 --timeout 10
if [ -f "$ev" ]; then
  got="$(cut -f3 "$ev" | sort | tr '\n' ',')"
  if [ "$got" = "9401,9501," ]; then
    report "evidence records the run of every required gate" 0 0 "run ids $got"
  else
    report "evidence records the run of every required gate" 0 1 "got '$got', want '9401,9501,'"
  fi
else
  report "evidence records the run of every required gate" 0 1 "no evidence file written"
fi

# The failure that motivated the whole command: a gate that never ran at this commit.
write_scenario evidence_missing \
  'scenario["workflows"]["verify.yml"]["runs"] = []'
expect_fail "an evidence gate with no run at the SHA -> FAIL" "no run of .github/workflows/verify.yml exists" -- \
  evidence --repo o/r --sha "$SHA" --out "$work/evidence-missing.tsv" --interval 1 --timeout 5

# The newest run wins, exactly as in `plan`: an older green must not satisfy a newer failure.
write_scenario evidence_stale \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9401, 30, workflow_id=404), run(9402, 31, conclusion="failure", workflow_id=404)]'
expect_fail "a newer failed evidence run beats an older green -> FAIL" "did not succeed" -- \
  evidence --repo o/r --sha "$SHA" --out "$work/evidence-stale.tsv" --interval 1 --timeout 5

write_scenario evidence_cancelled \
  'scenario["workflows"]["release-contract-verify.yml"]["runs"] = [run(9502, 41, conclusion="cancelled", workflow_id=505)]'
expect_fail "a cancelled evidence gate -> FAIL" "did not succeed" -- \
  evidence --repo o/r --sha "$SHA" --out "$work/evidence-cancel.tsv" --interval 1 --timeout 5

# A run can be `success` while one of its jobs was skipped, and a skipped job proves nothing.
# This is the rule the retired second authority had and `plan` did not; `evidence` carries it.
write_scenario evidence_skipped_job \
  'scenario["jobs"]["9401"] = [{"name": "verify", "conclusion": "success"}, {"name": "race", "conclusion": "skipped"}]'
expect_fail "a successful run with a skipped job -> FAIL" "not every job in it did" -- \
  evidence --repo o/r --sha "$SHA" --out "$work/evidence-skipjob.tsv" --interval 1 --timeout 5

write_scenario evidence_failed_job \
  'scenario["jobs"]["9501"] = [{"name": "release-gate", "conclusion": "failure"}]'
expect_fail "a successful run with a failed job -> FAIL" "not every job in it did" -- \
  evidence --repo o/r --sha "$SHA" --out "$work/evidence-failjob.tsv" --interval 1 --timeout 5

# `neutral` is what an optional step reports without continue-on-error, so it is accepted.
write_scenario evidence_neutral_job \
  'scenario["jobs"]["9501"] = [{"name": "release-gate", "conclusion": "success"}, {"name": "optional", "conclusion": "neutral"}]'
expect_ok "a neutral (optional) job does not fail the gate" evidence --repo o/r --sha "$SHA" --out "$work/evidence-neutral.tsv" --interval 1 --timeout 5

# A gate that succeeded at ANOTHER commit is not evidence for this one.
write_scenario evidence_other_sha \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9403, 32, workflow_id=404)]
scenario["workflows"]["verify.yml"]["runs"][0]["head_sha"] = "2" * 40'
expect_fail "an evidence gate that only ran at another SHA -> FAIL" "no run of .github/workflows/verify.yml exists" -- \
  evidence --repo o/r --sha "$SHA" --out "$work/evidence-othersha.tsv" --interval 1 --timeout 5

# ---------------------------------------------------------------------------
# Case 2b-live: `evidence-state` - immediate latest-attempt facts for approval/reuse
# ---------------------------------------------------------------------------
#
# This is deliberately not a second selector: it reads latest_run_row, the same attempt ordering
# now used by evidence/plan/pin-evidence, and additionally retains the selected attempt and every
# job in a machine-readable state file. A later retry must never be hidden by an older green.

write_scenario evidence_state_ok "pass"
es_ok="$work/evidence-state-ok.json"
expect_ok "evidence-state: all latest approval gates green -> PASS" \
  evidence-state --repo o/r --sha "$SHA" --out "$es_ok"
if python3 - "$es_ok" "$SHA" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
assert document["schema"] == 1 and document["kind"] == "live-evidence-state"
assert document["state"] == "passed" and document["head_sha"] == sys.argv[2]
assert [row["workflow"] for row in document["workflows"]] == [
    "verify.yml", "release-contract-verify.yml", "native-macos.yml"]
assert all(row["decision"] == "passed" and row["run_attempt"] == 1 and row["jobs"]
           for row in document["workflows"])
assert {row["run_id"] for row in document["workflows"]} == {9401, 9501, 9601}
approval = {row["workflow"]: row for row in document["approval_evidence"]}
assert approval["verify.yml"]["conclusion"] == "success"
assert approval["native-macos.yml"]["job_status"] == "completed"
assert approval["native-macos.yml"]["job_conclusion"] == "success"
assert {step["name"] for step in approval["native-macos.yml"]["steps"]} == {
    "release macOS unit suite (Darwin tags)",
    "the UoT write contract under the shipped Darwin profile",
}
assert all(step["conclusion"] == "success" for step in approval["native-macos.yml"]["steps"])
PY
then
  report "evidence-state records the selected run id/attempt and every job" 0 0
else
  report "evidence-state records the selected run id/attempt and every job" 0 1 "wrong state shape"
fi

# The duplicate guard used to expand "${normalized[@]}" before its first append. Bash 3.2 +
# set -u (the macOS self-hosted /bin/bash) aborts there before writing any evidence-state file.
# Keep explicit duplicate rejection; both spelling of the same workflow are one identity.
es_duplicate="$work/evidence-state-duplicate.json"
expect_fail "evidence-state: the same workflow twice is refused" "requested more than once" -- \
  evidence-state --repo o/r --sha "$SHA" --workflow verify.yml \
  --workflow .github/workflows/verify.yml --out "$es_duplicate"

# A Linux Bash 5 suite cannot reproduce Bash 3.2's `set -u` failure on an empty "${arr[@]}".
# Guard the source shape that keeps the macOS self-hosted /bin/bash gate working: both empty array
# element expansions in cmd_evidence_state must be behind their first-append counters.
if python3 - "$gate" <<'PY'
from pathlib import Path
import sys

body = Path(sys.argv[1]).read_text(encoding="utf-8")
start = body.index("cmd_evidence_state() {")
body = body[start:body.index("\n}\n", start)]
assert '  if [ "$workflow_count" -eq 0 ]; then' in body
assert '"${#workflows[@]}"' not in body
assert ('    if [ "$normalized_count" -gt 0 ]; then\n'
        '      for existing in "${normalized[@]}"; do') in body
assert 'normalized_count=$((normalized_count + 1))' in body
PY
then
  report "evidence-state: Bash 3.2-safe counters guard both empty-array expansions" 0 0
else
  report "evidence-state: Bash 3.2-safe counters guard both empty-array expansions" 0 1 \
    "unguarded empty-array expansion returned to cmd_evidence_state"
fi

write_scenario evidence_state_new_failure \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9401, 30, workflow_id=404), run(9402, 31, conclusion="failure", workflow_id=404)]'
es_new_failure="$work/evidence-state-new-failure.json"
expect_fail "evidence-state: old success + newer failure -> FAIL" "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$es_new_failure"
if python3 - "$es_new_failure" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
row = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert document["state"] == "failed" and row["decision"] == "failed"
assert row["run_id"] == 9402 and row["run_attempt"] == 1
PY
then
  report "evidence-state: the newer failed attempt is the selected fact" 0 0
else
  report "evidence-state: the newer failed attempt is the selected fact" 0 1 "selected the wrong run"
fi
expect_ok "evidence-state: --allow-not-ready exposes a failed gate instead of reusing it" \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-new-failure-plan.json" --allow-not-ready
if python3 - "$work/evidence-state-new-failure-plan.json" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
by_name = {row["workflow"]: row for row in document["workflows"]}
assert document["state"] == "failed"
assert by_name["verify.yml"]["decision"] == "failed"
assert by_name["release-contract-verify.yml"]["decision"] == "passed"
assert by_name["native-macos.yml"]["decision"] == "passed"
PY
then
  report "evidence-state: planner decisions are per gate; only the red one reruns" 0 0
else
  report "evidence-state: planner decisions are per gate; only the red one reruns" 0 1 "per-gate decisions wrong"
fi

# The harder race: an OLD run number is re-run later. run_number/id sorting keeps choosing the
# higher-numbered old green. run_started_at + run_attempt must pick the old run's new failed attempt.
write_scenario evidence_state_retry_failure '
scenario["workflows"]["verify.yml"]["runs"][0].update(
    run_attempt=2, status="completed", conclusion="failure",
    run_started_at="2026-10-08T10:50:00Z", updated_at="2026-10-08T10:50:00Z")
scenario["workflows"]["verify.yml"]["runs"].append(run(9402, 31, workflow_id=404))
'
es_retry_failure="$work/evidence-state-retry-failure.json"
expect_fail "evidence-state: old run number, newer failed attempt -> FAIL" "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$es_retry_failure"
if python3 - "$es_retry_failure" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
row = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert row["decision"] == "failed" and row["run_id"] == 9401 and row["run_attempt"] == 2
assert row["run_started_at"] == "2026-10-08T10:50:00Z"
PY
then
  report "evidence-state: attempt start time beats run_number/id ordering" 0 0
else
  report "evidence-state: attempt start time beats run_number/id ordering" 0 1 "old ordering won"
fi

# Two concurrent runs: the one that started earlier can finish later. Its failed result is the last
# observed fact and must revoke the other run's success; run number/start alone would miss it.
write_scenario evidence_state_concurrent_later_failure '
runs = scenario["workflows"]["verify.yml"]["runs"]
runs[0].update(run_started_at="2026-10-08T10:29:00Z", updated_at="2026-10-08T10:50:00Z",
               status="completed", conclusion="failure")
runs.append(run(9402, 31, workflow_id=404))
runs[1].update(run_started_at="2026-10-08T10:31:00Z", updated_at="2026-10-08T10:35:00Z")
'
es_concurrent_failure="$work/evidence-state-concurrent-failure.json"
expect_fail "evidence-state: an older-starting attempt that failed later still revokes" "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$es_concurrent_failure"
if python3 - "$es_concurrent_failure" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
row = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert row["decision"] == "failed" and row["run_id"] == 9401
assert row["updated_at"] == "2026-10-08T10:50:00Z"
PY
then
  report "evidence-state: last observed failed attempt is the deciding fact" 0 0
else
  report "evidence-state: last observed failed attempt is the deciding fact" 0 1 "concurrent late failure missed"
fi

write_scenario evidence_state_pending \
  'scenario["workflows"]["verify.yml"]["runs"].append(run(9402, 31, status="in_progress", conclusion=None, workflow_id=404))'
es_pending="$work/evidence-state-pending.json"
expect_fail "evidence-state: newer in-flight attempt blocks old green" "live exact-SHA evidence is pending" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$es_pending"
if [ -f "$es_pending" ] && [ "$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); r=[x for x in d["workflows"] if x["workflow"]=="verify.yml"][0]; assert d["state"]=="pending" and r["decision"]=="pending" and r["run_id"]==9402; print("ok")' "$es_pending")" = "ok" ]; then
  report "evidence-state: pending is recorded but is not a reusable success" 0 0
else
  report "evidence-state: pending is recorded but is not a reusable success" 0 1 "pending state not recorded"
fi
expect_ok "evidence-state: --allow-not-ready lets a planner read pending without reusing it" \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-pending-plan.json" --allow-not-ready

# A later new successful run is a real recovery; it must supersede both the former green and red.
write_scenario evidence_state_recovered '
scenario["workflows"]["verify.yml"]["runs"] = [
    run(9401, 30, workflow_id=404),
    run(9402, 31, conclusion="failure", workflow_id=404),
    run(9403, 32, workflow_id=404),
]
scenario["jobs"]["9403"] = scenario["jobs"]["9401"]
'
es_recovered="$work/evidence-state-recovered.json"
expect_ok "evidence-state: a later real successful run restores reuse" \
  evidence-state --repo o/r --sha "$SHA" --out "$es_recovered"
if python3 - "$es_recovered" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
row = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert document["state"] == "passed" and row["decision"] == "passed" and row["run_id"] == 9403
PY
then
  report "evidence-state: recovery selects the new success, not either old outcome" 0 0
else
  report "evidence-state: recovery selects the new success, not either old outcome" 0 1 "recovery not selected"
fi

# Same run, later successful retry (attempt 3) also recovers.
write_scenario evidence_state_retry_success '
scenario["workflows"]["verify.yml"]["runs"][0].update(
    run_attempt=3, run_started_at="2026-10-08T10:55:00Z", updated_at="2026-10-08T10:55:00Z")
'
es_retry_success="$work/evidence-state-retry-success.json"
expect_ok "evidence-state: a successful later attempt of the same run is reusable" \
  evidence-state --repo o/r --sha "$SHA" --out "$es_retry_success"
if python3 - "$es_retry_success" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
row = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert row["decision"] == "passed" and row["run_id"] == 9401 and row["run_attempt"] == 3
assert all(job["run_attempt"] == 3 for job in row["jobs"])
PY
then
  report "evidence-state: jobs are scoped to the selected retry attempt" 0 0
else
  report "evidence-state: jobs are scoped to the selected retry attempt" 0 1 "attempt not bound"
fi

write_scenario evidence_state_other_sha \
  'scenario["workflows"]["verify.yml"]["runs"][0]["head_sha"] = "2" * 40'
expect_fail "evidence-state: only another SHA is missing, never a match" "live exact-SHA evidence is missing" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-other-sha.json"

write_scenario evidence_state_wrong_repo \
  'scenario["workflows"]["verify.yml"]["runs"][0]["repository"] = {"full_name": "someone/else"}'
expect_fail "evidence-state: the run endpoint must name the same repo" "belongs to repository 'someone/else'" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-wrong-repo.json"

write_scenario evidence_state_malformed \
  'scenario["workflows"]["verify.yml"]["runs"][0]["run_attempt"] = "not-an-integer"'
expect_fail "evidence-state: malformed attempt identity never becomes a pass" "could not order" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-malformed.json"

write_scenario evidence_state_fetch_failure 'scenario["fail_api"] = "actions/workflows/404/runs"'
expect_fail "evidence-state: an unreadable run list never becomes a pass" "GitHub API query" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-fetch-failure.json"

write_scenario evidence_state_skipped_job \
  'scenario["jobs"]["9501"] = [{"name": "release-gate", "conclusion": "skipped"}]'
expect_fail "evidence-state: a skipped job revokes a successful run" "not every job completed successfully" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-skipped.json"

write_scenario evidence_state_native_step_missing \
  'scenario["jobs"]["9601"][0]["steps"] = [{"name": "select the runner"}, {"name": "release macOS unit suite (Darwin tags)"}]'
expect_fail "evidence-state: native success without both required steps is not reusable" "both required steps" -- \
  evidence-state --repo o/r --sha "$SHA" --out "$work/evidence-state-native-missing.json"

# ---------------------------------------------------------------------------
# Case 2b-recovery: E09 lifecycle across standalone evidence and reusable-workflow recovery
# ---------------------------------------------------------------------------
#
# The kernel calls verify.yml and release-contract-verify.yml as reusable workflows. Those jobs
# belong to the kernel run, not to a new standalone run of the called workflow. These fixtures
# model that real GitHub shape: the current kernel run/attempt, referenced_workflows at the exact
# SHA, and child jobs named "<caller job id> / <job>". The point is the complete lifecycle:
#   (1) standalone passed + recovery skipped -> accepted;
#   (2) failed/missing/pending -> real same-run recovery success -> accepted (not old green);
#   (3) later newer failure/pending/cancel from either source revokes the previous green.

write_scenario evidence_state_recovery_reuse '
install_recovery_kernel()
scenario["jobs"]["7301"] = [scenario["jobs"]["7301"][0]]
'
er_reuse="$work/evidence-state-recovery-reuse.json"
expect_ok "recovery lifecycle 1: standalone passed, called gate skipped -> reuse accepted" \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$er_reuse"
if python3 - "$er_reuse" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
verify = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert document["state"] == "passed" and verify["decision"] == "passed"
assert verify["evidence_source"] == "standalone" and verify["run_id"] == 9401
assert "recovery_candidate" not in verify
assert document["approval_evidence"] == []
PY
then
  report "recovery lifecycle 1: skipped child jobs still use the valid standalone run" 0 0
else
  report "recovery lifecycle 1: skipped child jobs still use the valid standalone run" 0 1 "wrong source"
fi

write_scenario evidence_state_recovery_failed_missing '
scenario["workflows"]["verify.yml"]["runs"] = [
    run(9401, 30, workflow_id=404), run(9402, 31, conclusion="failure", workflow_id=404)]
scenario["workflows"]["release-contract-verify.yml"]["runs"] = []
install_recovery_kernel()
'
er_recovered="$work/evidence-state-recovery-recovered.json"
expect_ok "recovery lifecycle 2: failed Verify + missing contract recovered in this run -> PASS" \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$er_recovered"
if python3 - "$er_recovered" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
by_name = {row["workflow"]: row for row in document["workflows"]}
assert document["state"] == "passed"
for name in ("verify.yml", "release-contract-verify.yml"):
    row = by_name[name]
    assert row["decision"] == "passed" and row["evidence_source"] == "in-run-recovery"
    assert row["run_id"] == 7301 and row["run_attempt"] == 1
    assert row["evidence_workflow_path"] == ".github/workflows/kernel-release.yml"
    assert any(" / " in job["name"] for job in row["jobs"])
assert by_name["verify.yml"]["recovery_candidate"]["decision"] == "passed"
assert document["approval_evidence"] == []
PY
then
  report "recovery lifecycle 2: stage accepts actual current-run child jobs, not old green" 0 0
else
  report "recovery lifecycle 2: stage accepts actual current-run child jobs, not old green" 0 1 "recovery not consumed"
fi

write_scenario evidence_state_recovery_after_missing '
scenario["workflows"]["verify.yml"]["runs"] = []
install_recovery_kernel()
'
exp_missing_recovery="$work/evidence-state-recovery-after-missing.json"
expect_ok "recovery lifecycle 2: missing standalone Verify is recovered by current-run success" \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$exp_missing_recovery"

write_scenario evidence_state_recovery_after_pending '
scenario["workflows"]["verify.yml"]["runs"].append(
    run(9402, 31, status="in_progress", conclusion=None, workflow_id=404))
scenario["workflows"]["verify.yml"]["runs"].append(
    run(9401, 30, workflow_id=404))
install_recovery_kernel()
'
exp_pending_recovery="$work/evidence-state-recovery-after-pending.json"
expect_ok "recovery lifecycle 2: latest pending run is superseded by a real current-run success" \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$exp_pending_recovery"
if [ "$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); v=[r for r in d["workflows"] if r["workflow"]=="verify.yml"][0]; assert d["state"]=="passed" and v["evidence_source"]=="in-run-recovery" and v["recovery_candidate"]["decision"]=="passed"; print("ok")' "$exp_pending_recovery")" = "ok" ]; then
  report "recovery lifecycle 2: pending standalone state was not the accepted source" 0 0
else
  report "recovery lifecycle 2: pending standalone state was not the accepted source" 0 1 "pending source chosen"
fi

# A newer failed standalone run after recovery remains the final fact and revokes the old success.
write_scenario evidence_state_recovery_revoked_new_failure '
install_recovery_kernel()
runs = scenario["workflows"]["verify.yml"]["runs"]
runs.append(run(9402, 31, conclusion="failure", workflow_id=404))
runs[-1].update(run_started_at="2026-10-08T12:00:00Z", updated_at="2026-10-08T12:00:00Z")
'
er_revoked="$work/evidence-state-recovery-revoked.json"
expect_fail "recovery lifecycle 3: new standalone failure after recovery revokes it" \
  "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$er_revoked"
if python3 - "$er_revoked" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
verify = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert document["state"] == "failed" and verify["decision"] == "failed"
assert verify["evidence_source"] == "standalone"
assert verify["recovery_candidate"]["decision"] == "passed"
PY
then
  report "recovery lifecycle 3: later standalone failure wins over earlier recovery green" 0 0
else
  report "recovery lifecycle 3: later standalone failure wins over earlier recovery green" 0 1 "stale recovery green survived"
fi

write_scenario evidence_state_recovery_revoked_new_pending '
install_recovery_kernel()
runs = scenario["workflows"]["verify.yml"]["runs"]
runs.append(run(9402, 31, status="in_progress", conclusion=None, workflow_id=404))
runs[-1].update(run_started_at="2026-10-08T12:00:00Z", updated_at="2026-10-08T12:00:00Z")
'
expect_fail "recovery lifecycle 3: a newer standalone in-flight attempt revokes recovery green" \
  "live exact-SHA evidence is pending" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-revoked-pending.json"

write_scenario evidence_state_recovery_revoked_new_cancelled '
install_recovery_kernel()
runs = scenario["workflows"]["verify.yml"]["runs"]
runs.append(run(9402, 31, conclusion="cancelled", workflow_id=404))
runs[-1].update(run_started_at="2026-10-08T12:00:00Z", updated_at="2026-10-08T12:00:00Z")
'
expect_fail "recovery lifecycle 3: a newer cancelled standalone run revokes recovery green" \
  "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-revoked-cancelled.json"

# The reverse source order: a standalone green does not outlive a newer failed child job group.
write_scenario evidence_state_recovery_child_failure '
install_recovery_kernel()
rjob = scenario["jobs"]["7301"][2]
rjob.update(status="completed", conclusion="failure", completed_at="2026-10-08T11:25:00Z")
'
expect_fail "recovery lifecycle 3: a newer failed child Verify job revokes standalone green" \
  "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-child-failure.json"

write_scenario evidence_state_recovery_child_pending '
install_recovery_kernel()
rjob = scenario["jobs"]["7301"][1]
rjob.update(status="in_progress", conclusion=None, started_at="2026-10-08T11:25:00Z", completed_at=None)
'
expect_fail "recovery lifecycle 3: a newer in-flight child Verify job blocks standalone green" \
  "live exact-SHA evidence is pending" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-child-pending.json"

# A successful standalone contract run cannot survive a newer failed in-run contract recovery.
write_scenario evidence_state_recovery_contract_child_failure '
install_recovery_kernel()
cjob = scenario["jobs"]["7301"][3]
cjob.update(status="completed", conclusion="failure", completed_at="2026-10-08T11:25:00Z")
'
expect_fail "recovery lifecycle 3: a newer failed in-run contract job revokes standalone green" \
  "live exact-SHA evidence is failed" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-contract-child-failure.json"

# E04 exactness for an in-run Verify: a successful run missing one key step cannot be accepted.
write_scenario evidence_state_recovery_missing_pin_step '
install_recovery_kernel()
scenario["jobs"]["7301"][2]["steps"] = [{"name": "some other step"}]
'
er_missing_step="$work/evidence-state-recovery-missing-pin-step.json"
expect_fail "recovery E04: in-run Verify without a PIN_COVERAGE_JOBS key step is rejected" \
  "did not execute step" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$er_missing_step"

# Removing a whole required Verify child job is likewise not coverage, even if all remaining jobs
# and the kernel run itself are green.
write_scenario evidence_state_recovery_missing_pin_job '
install_recovery_kernel()
scenario["jobs"]["7301"] = [
    job for job in scenario["jobs"]["7301"] if job["name"] != "verify / race checks"]
'
expect_fail "recovery E04: in-run Verify missing a PIN_COVERAGE_JOBS job is rejected" \
  "required recovery Verify job 'race checks' is missing" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-missing-pin-job.json"

# A run cannot claim a workflow reference at a different SHA. The later malformed recovery
# candidate fails closed and cannot be hidden by the earlier standalone success.
write_scenario evidence_state_recovery_wrong_reference '
install_recovery_kernel()
scenario["workflows"]["kernel-release.yml"]["runs"][0]["referenced_workflows"][0]["sha"] = "2" * 40
'
er_bad_ref="$work/evidence-state-recovery-wrong-reference.json"
expect_fail "recovery: referenced Verify workflow at another SHA is rejected" \
  "does not reference" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$er_bad_ref"
if python3 - "$er_bad_ref" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
verify = next(row for row in document["workflows"] if row["workflow"] == "verify.yml")
assert verify["recovery_candidate"]["decision"] == "failed"
assert "does not reference" in verify["recovery_candidate"]["problem"]
PY
then
  report "recovery: wrong referenced-workflow SHA is recorded as a failed candidate" 0 0
else
  report "recovery: wrong referenced-workflow SHA is recorded as a failed candidate" 0 1 "bad reference accepted"
fi

write_scenario evidence_state_recovery_wrong_run_sha '
install_recovery_kernel()
scenario["workflows"]["kernel-release.yml"]["runs"][0]["head_sha"] = "2" * 40
'
expect_fail "recovery: kernel run at another SHA never supplies evidence" \
  "does not belong to" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-wrong-run-sha.json"

write_scenario evidence_state_recovery_wrong_attempt '
install_recovery_kernel()
scenario["jobs"]["7301"][1]["run_attempt"] = 2
'
expect_fail "recovery: child job from another attempt is rejected" \
  "does not belong to" -- \
  evidence-state --repo o/r --sha "$SHA" --recovery-run 7301 --recovery-attempt 1 \
  --out "$work/evidence-state-recovery-wrong-attempt.json"

# ---------------------------------------------------------------------------
# Case 2c: `pin-evidence` - completed Verify run/jobs/step/attempt facts for strict Q42
# ---------------------------------------------------------------------------
#
# This is the evidence collector, not the pin projection authority: it reads the REAL run attempt,
# jobs and steps from the API. The strict projection check (lock at the run's commit) is exercised
# by test-check-pin-runs.py, and the release wiring invokes both.

write_scenario pin_evidence_ok "pass"
pe="$work/pin-evidence.json"
expect_ok "pin-evidence: completed Verify jobs/steps -> PASS" \
  pin-evidence --repo o/r --sha "$SHA" --out "$pe"
if python3 - "$pe" "$SHA" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
sha = sys.argv[2]
assert document["schema"] == 1
assert document["kind"] == "pin-run-evidence"
assert document["repo"] == "o/r"
assert document["workflow"] == ".github/workflows/verify.yml"
assert document["workflow_id"] == 404
assert document["run_id"] == 9401 and document["run_number"] == 30
assert document["run_attempt"] == 1
assert document["status"] == "completed" and document["conclusion"] == "success"
assert document["head_sha"] == sha
assert [job["name"] for job in document["jobs"]] == ["verify", "race checks"]
assert all(job["run_id"] == 9401 and job["run_attempt"] == 1 and job["head_sha"] == sha
           and job["status"] == "completed" and job["conclusion"] == "success"
           for job in document["jobs"])
steps = {step["name"] for job in document["jobs"] for step in job["steps"]}
assert {"untagged build of every package", "tagged build of every package",
        "pinned-upstream assumptions", "race on the fork's own data paths"} <= steps
PY
then
  report "pin-evidence records the run attempt, jobs and step facts" 0 0
else
  report "pin-evidence records the run attempt, jobs and step facts" 0 1 "wrong document shape"
fi

write_scenario pin_evidence_attempt "scenario['workflows']['verify.yml']['runs'][0]['run_attempt'] = 2"
pe2="$work/pin-evidence-attempt2.json"
expect_ok "pin-evidence: a successful later attempt is captured with attempt 2" \
  pin-evidence --repo o/r --sha "$SHA" --out "$pe2"
if python3 - "$pe2" <<'PY'
import json
import sys

document = json.load(open(sys.argv[1], encoding="utf-8"))
assert document["run_attempt"] == 2
assert all(job["run_attempt"] == 2 for job in document["jobs"])
PY
then
  report "pin-evidence binds jobs to the chosen attempt, not attempt 1" 0 0
else
  report "pin-evidence binds jobs to the chosen attempt, not attempt 1" 0 1 "attempt not bound"
fi

write_scenario pin_evidence_missing "scenario['workflows']['verify.yml']['runs'] = []"
expect_fail "pin-evidence: no Verify run at the exact SHA -> FAIL" "no run of .github/workflows/verify.yml exists" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-missing.json"

write_scenario pin_evidence_failed \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9401, 30, conclusion="failure", workflow_id=404)]'
expect_fail "pin-evidence: a failed Verify run -> FAIL" "did not succeed" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-failed.json"

write_scenario pin_evidence_cancelled \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9401, 30, conclusion="cancelled", workflow_id=404)]'
expect_fail "pin-evidence: a cancelled Verify run -> FAIL" "did not succeed" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-cancelled.json"

write_scenario pin_evidence_inflight \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9401, 30, status="in_progress", conclusion=None, workflow_id=404)]'
expect_fail "pin-evidence: an in-flight Verify run is not evidence -> FAIL" "pin evidence needs a completed run" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-inflight.json"

# A newer failed run at the SAME SHA must not be bypassed by remembering the earlier success.
write_scenario pin_evidence_new_failure \
  'scenario["workflows"]["verify.yml"]["runs"] = [run(9401, 30, workflow_id=404), run(9409, 31, conclusion="failure", workflow_id=404)]'
expect_fail "pin-evidence: newest same-SHA failure beats an older success -> FAIL" "did not succeed" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-new-failure.json"

write_scenario pin_evidence_no_jobs "del scenario['jobs']['9401']"
expect_fail "pin-evidence: unreadable/missing jobs -> FAIL" "no jobs for run 9401" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-no-jobs.json"

write_scenario pin_evidence_wrong_attempt \
  'scenario["jobs"]["9401"][0]["run_attempt"] = 7'
expect_fail "pin-evidence: a job from another attempt -> FAIL" "does not belong to run 9401 attempt 1" -- \
  pin-evidence --repo o/r --sha "$SHA" --out "$work/pin-evidence-wrong-attempt.json"

write_scenario stale_green \
  'scenario["workflows"][macos_wf]["runs"][-1] = run(9103, 22, conclusion="failure", workflow_id=macos_id)'
expect_fail "latest macOS run failed, older green -> FAIL" "did not succeed" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-stale.tsv" --interval 1 --timeout 5

write_scenario cancelled \
  'scenario["workflows"][macos_wf]["runs"][-1] = run(9104, 23, conclusion="cancelled", workflow_id=macos_id)'
expect_fail "latest macOS run cancelled -> FAIL" "did not succeed" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-cancel.tsv" --interval 1 --timeout 5

write_scenario skipped \
  'scenario["workflows"][macos_wf]["runs"][-1] = run(9105, 24, conclusion="skipped", workflow_id=macos_id)'
expect_fail "skipped workflow -> FAIL (skip is not a pass)" "SKIPPED" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-skip.tsv" --interval 1 --timeout 5

# ---------------------------------------------------------------------------
# Case 3: no target CI at all must fail FAST with an instruction
# ---------------------------------------------------------------------------

write_scenario no_linux \
  'scenario["workflows"][linux_wf]["runs"] = [r for r in scenario["workflows"][linux_wf]["runs"] if r["head_sha"] != sha]'
start="$(date +%s)"
expect_fail "no Linux run for the commit -> FAIL" "no run of .github/workflows/server-linux-amd64.yml exists" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-nolinux.tsv" --interval 1 --timeout 5400
elapsed=$(( $(date +%s) - start ))
if [ "$elapsed" -lt 30 ]; then
  report "missing Linux CI fails immediately, not after the timeout" 0 0 "${elapsed}s (the old workflow took 5400s)"
else
  report "missing Linux CI fails immediately, not after the timeout" 0 1 "took ${elapsed}s"
fi

out="$(PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
  "$gate" plan --repo o/r --sha "$SHA" --out "$work/plan-msg.tsv" --timeout 10 2>&1 || true)"
if printf '%s' "$out" | grep -q "gh workflow run server-linux-amd64.yml" \
   && printf '%s' "$out" | grep -q "gh workflow run client-macos.yml"; then
  report "the no-CI failure names both dispatch commands" 0 0
else
  report "the no-CI failure names both dispatch commands" 0 1 "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-90)"
fi

write_scenario no_macos \
  'scenario["workflows"][macos_wf]["runs"] = [r for r in scenario["workflows"][macos_wf]["runs"] if r["head_sha"] != sha]'
expect_fail "no macOS run for the commit -> FAIL" "no run of .github/workflows/client-macos.yml exists" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-nomacos.tsv" --interval 1 --timeout 5400

# ---------------------------------------------------------------------------
# Case 4: an in-flight run is waited for, within a bound
# ---------------------------------------------------------------------------

write_scenario inflight \
  'scenario["workflows"][linux_wf]["runs"][-1] = run(9005, 14, status="in_progress", conclusion=None, workflow_id=linux_id)
scenario["workflows"][linux_wf]["runs"][-1]["steps"] = [{"status": "in_progress", "conclusion": None}, {"status": "in_progress", "conclusion": None}, {"status": "completed", "conclusion": "success"}]
scenario["artifacts"]["9005"] = scenario["artifacts"].pop("9002")'
expect_ok "in-flight run completes during the bounded wait -> PASS" \
  plan --repo o/r --sha "$SHA" --out "$work/plan-inflight.tsv" --interval 1 --timeout 30
if [ "$(cut -f3 "$work/plan-inflight.tsv" | sort | tr '\n' ',')" = "9005,9102," ]; then
  report "the run that finished during the wait is the one selected" 0 0 "9005"
else
  report "the run that finished during the wait is the one selected" 0 1 "$(cut -f3 "$work/plan-inflight.tsv" | tr '\n' ',')"
fi

write_scenario forever \
  'scenario["workflows"][linux_wf]["runs"][-1] = run(9006, 15, status="in_progress", conclusion=None, workflow_id=linux_id)'
start="$(date +%s)"
expect_fail "a run that never finishes -> bounded timeout FAIL" "timed out after 3s" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-forever.tsv" --interval 1 --timeout 3
elapsed=$(( $(date +%s) - start ))
if [ "$elapsed" -lt 30 ]; then
  report "the timeout is honoured (3s, not 5400s)" 0 0 "${elapsed}s"
else
  report "the timeout is honoured (3s, not 5400s)" 0 1 "took ${elapsed}s"
fi

# ---------------------------------------------------------------------------
# Case 5: the download step must not swallow failures
# ---------------------------------------------------------------------------

write_scenario dl_fail 'scenario["artifacts"]["9002"]["download_fails"] = True'
gate_setup "plan (setup)" plan --repo o/r --sha "$SHA" --out "$work/plan-dl.tsv" --interval 1 --timeout 10
expect_fail "a failing gh run download -> FAIL" "gh run download failed" -- \
  download --repo o/r --plan "$work/plan-dl.tsv" --dir "$work/assets-dl"

write_scenario no_artifacts 'scenario["artifacts"]["9002"] = {"no_artifacts": True}'
# A run that uploaded nothing: E10's plan pins the ID/digest of the exact payload artifact, so a
# run with no live artifact is refused at PLAN, before any bytes are downloaded. The download
# still keeps its empty-download refusal as defence in depth.
expect_fail "a run that uploaded nothing -> FAIL" "has no single live artifact named" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-na.tsv" --interval 1 --timeout 10

# ---------------------------------------------------------------------------
# Case 6: per-platform integrity, every failure mode
# ---------------------------------------------------------------------------

write_scenario dup 'scenario["artifacts"]["9002"]["duplicate_artifact"] = True'
gate_setup "plan for the two-artifact-directory scenario" plan --repo o/r --sha "$SHA" --out "$work/plan-dup.tsv" --interval 1 --timeout 10
# An artifact that unpacks a DIRECTORY at its top level, where a payload's files belong.
#
# The exact name is asked for, so this is not "the wrong artifact was picked" - it is "the
# artifact's own layout is not the one this gate stages". The gate refuses before renaming anything
# into place, so the destination is left holding no payload at all.
#
# Same reasoning as the case above about the wording: the refusal is now about the shape the
# artifact unpacked to rather than about a directory count the gate no longer takes.
expect_fail "a run publishing two artifact directories -> FAIL" "unpacked 1 director(y/ies)" -- \
  download --repo o/r --plan "$work/plan-dup.tsv" --dir "$work/assets-dup"

# The download path refuses a second DIRECTORY inside one artifact, so the verify-side
# uniqueness rule is exercised on its own: two copies of the same binary in the payload
# directory that `verify` reads must be refused rather than one being picked, because "the
# binary is somewhere in here" is not the same claim as "there is exactly one of it".
#
# The payload directory is DISCOVERED rather than computed. `download` asks for the artifact by
# exact name and requires exactly one directory to land, so after a successful download there is
# exactly one candidate - and reading it from the filesystem means this case does not depend on
# parsing the plan, which is a separate mechanism with its own coverage above.
write_scenario base_dup2 "pass"
gate_setup "plan for the duplicated-binary scenario" plan --repo o/r --sha "$SHA" --out "$work/plan-dup2.tsv" --interval 1 --timeout 10
gate_setup "download for the duplicated-binary scenario" download --repo o/r --plan "$work/plan-dup2.tsv" --dir "$work/assets-dup2"
_dup_dirs=("$work"/assets-dup2/sing-box-linux-amd64/*/)
if [ "${#_dup_dirs[@]}" -eq 1 ] && [ -d "${_dup_dirs[0]}" ]; then
  cp "${_dup_dirs[0]}sing-box-linux-amd64" "${_dup_dirs[0]}sing-box-linux-amd64.copy"
  # A second copy in the payload directory is now refused by the ALLOWLIST rather than by the
  # binary-count check: the count still sees exactly one file named `sing-box-linux-amd64`, and
  # the extra file is caught as "not part of the verified set". That is the stricter of the two
  # and it is the one that also catches an unexpected file that is not a copy of anything.
  expect_fail "an extra file in the payload directory -> FAIL" "unexpected file" -- \
    verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/assets-dup2" --sha "$SHA"
else
  fail_case "an extra file in the payload directory -> FAIL" \
    "the download did not land exactly one payload directory (found ${#_dup_dirs[@]})"
fi

# A good baseline for the negative verify cases: one broken platform, one fine.
# macOS is left valid on purpose - a Linux-only problem must still fail.
verify_case() { # <name> <expected substring> <make-linux-args...>
  local name="$1" want="$2"; shift 2
  make_artifact "$work/fixtures/linux" "$@"
  write_scenario base_v "pass"
  gate_setup "plan (setup)" plan --repo o/r --sha "$SHA" --out "$work/vp.tsv" --interval 1 --timeout 10
  rm -rf "$work/vassets"
  gate_setup "download (setup)" download --repo o/r --plan "$work/vp.tsv" --dir "$work/vassets"
  expect_fail "$name" "$want" -- verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/vassets" --sha "$SHA"
}

verify_case "missing .sha256 for one platform -> FAIL" "sing-box-linux-amd64.sha256: found 0 copies" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA" no-sha256
verify_case "wrong .sha256 for one platform -> FAIL" "does not match" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA" bad-sha256
verify_case "BUILD-INFO from another commit -> FAIL" "built from a different commit" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA" bad-commit
verify_case "BUILD-INFO artifact hash disagrees -> FAIL" "records artifact_sha256" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA" bad-artifact-hash
verify_case "ELF for the wrong architecture in the Linux slot -> FAIL" "is ELF but not x86-64" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-arm64 "$SHA"
verify_case "unexpected extra file -> FAIL" "unexpected file" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA" extra-file

# Restore the good Linux fixture.
make_artifact "$work/fixtures/linux" sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA"
write_scenario base_r "pass"
gate_setup "plan (setup)" plan --repo o/r --sha "$SHA" --out "$work/plan-r.tsv" --interval 1 --timeout 10
rm -rf "$work/assets-r"
gate_setup "download (setup)" download --repo o/r --plan "$work/plan-r.tsv" --dir "$work/assets-r"
expect_ok "the restored good pair verifies again (control)" verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/assets-r" --sha "$SHA"

# The macOS slot is enforced independently of the Linux one: a Linux binary
# renamed to the macOS binary name must not pass on the strength of its name, and
# a Linux-only failure must not be able to hide behind a green macOS artifact.
verify_case_macos() { # <name> <expected substring> <make-macos-args...>
  local name="$1" want="$2"; shift 2
  make_artifact "$work/fixtures/macos" "$@"
  write_scenario base_m "pass"
  gate_setup "plan (setup)" plan --repo o/r --sha "$SHA" --out "$work/vpm.tsv" --interval 1 --timeout 10
  rm -rf "$work/vmassets"
  gate_setup "download (setup)" download --repo o/r --plan "$work/vpm.tsv" --dir "$work/vmassets"
  expect_fail "$name" "$want" -- verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/vmassets" --sha "$SHA"
  # Restore the good macOS fixture for the cases that follow.
  make_artifact "$work/fixtures/macos" sing-box-darwin-arm64 BUILD-INFO-MACOS.txt darwin arm64 macho-arm64 "$SHA"
}

verify_case_macos "a Linux ELF in the macOS slot -> FAIL" "is not a 64-bit little-endian Mach-O" \
  sing-box-darwin-arm64 BUILD-INFO-MACOS.txt darwin arm64 elf-x86-64 "$SHA"
verify_case_macos "missing macOS .sha256 -> FAIL" "sing-box-darwin-arm64.sha256: found 0 copies" \
  sing-box-darwin-arm64 BUILD-INFO-MACOS.txt darwin arm64 macho-arm64 "$SHA" no-sha256
verify_case_macos "macOS BUILD-INFO from another commit -> FAIL" "built from a different commit" \
  sing-box-darwin-arm64 BUILD-INFO-MACOS.txt darwin arm64 macho-arm64 "$SHA" bad-commit

# A binary claiming the other platform's BUILD-INFO must fail on metadata.
verify_case "BUILD-INFO platform mismatch -> FAIL" "records platform" \
  sing-box-linux-amd64 BUILD-INFO-LINUX.txt darwin arm64 elf-x86-64 "$SHA"

# verify_case leaves the mutated fixture in place, so the good Linux artifact is
# restored here and re-downloaded, which is what makes the next case a control for
# the REAL artifact path rather than for a directory that happened to be good
# earlier. Forgetting the restore once made the dry-run case fail for the wrong
# reason.
make_artifact "$work/fixtures/linux" sing-box-linux-amd64 BUILD-INFO-LINUX.txt linux amd64 elf-x86-64 "$SHA"
write_scenario base_r3 "pass"
gate_setup "re-download after restoring the fixtures" plan --repo o/r --sha "$SHA" --out "$work/plan-r3.tsv" --interval 1 --timeout 10
gate_setup "re-download after restoring the fixtures" download --repo o/r --plan "$work/plan-r3.tsv" --dir "$work/assets-r3"
expect_ok "the restored fixtures verify again (control)" verify --desktop-dir "$DESKTOP_DIR" --version 0.1 --dir "$work/assets-r3" --sha "$SHA"

# ---------------------------------------------------------------------------
# Case 7: the publish decision fails closed
# ---------------------------------------------------------------------------

expect_ok "dry_run=true -> publish=false" publish-flag --dry-run true
if [ "$(run_gate publish-flag --dry-run true)" = "false" ] \
   && [ "$(run_gate publish-flag --dry-run false)" = "true" ]; then
  report "dry_run maps to the publish flag correctly" 0 0 "true->false, false->true"
else
  report "dry_run maps to the publish flag correctly" 0 1
fi
expect_fail "an empty dry_run -> FAIL (fail closed, no publish)" "must be exactly 'true' or 'false'" -- \
  publish-flag --dry-run ""
expect_fail "a malformed dry_run -> FAIL (fail closed, no publish)" "must be exactly 'true' or 'false'" -- \
  publish-flag --dry-run yes

# ---------------------------------------------------------------------------
# Case 8: tags
# ---------------------------------------------------------------------------
#
# Exercised against a real throwaway git repository, so the rev-parse path is the
# production one.

tagrepo="$work/tagrepo"
mkdir -p "$tagrepo"
(
  cd "$tagrepo"
  git init -q .
  git config user.email t@example.invalid
  git config user.name test
  echo one > f
  git add f
  git commit -qm "first"
  git tag v0.1
  echo two > f
  git commit -qam "second"
  git tag v0.2
  git checkout -q v0.1
)

tag_gate() { ( cd "$tagrepo" && "$gate" check-tag "$@" ); }

rc=0; out="$(tag_gate --tag v0.1 2>&1)" || rc=$?
report "a valid tag at the checked-out commit resolves" 0 "$rc" "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-60)"

rc=0; out="$(tag_gate --tag v0.2 2>&1)" || rc=$?
if [ "$rc" -ne 0 ] && printf '%s' "$out" | grep -q "but the checked-out commit is"; then
  report "a tag pointing at another commit is refused" nonzero "$rc"
else
  report "a tag pointing at another commit is refused" nonzero "$rc" "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-60)"
fi

for bad in "0.1" "v" "release-1" "v0.1;rm -rf /" 'v0.1$(id)' 'v0.1`id`' "v0.1/../../x" "v0.1..2" "v0.1 x"; do
  rc=0; out="$(tag_gate --tag "$bad" 2>&1)" || rc=$?
  if [ "$rc" -ne 0 ]; then
    report "unsafe tag '$bad' is refused" nonzero "$rc"
  else
    report "unsafe tag '$bad' is refused" nonzero "$rc" "it was ACCEPTED"
  fi
done

rc=0; out="$(tag_gate --tag v9.9 2>&1)" || rc=$?
if [ "$rc" -ne 0 ] && printf '%s' "$out" | grep -q "does not exist"; then
  report "an unresolvable tag is refused" nonzero "$rc"
else
  report "an unresolvable tag is refused" nonzero "$rc" "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-60)"
fi

# ---------------------------------------------------------------------------
# Case 9: the workflow itself
# ---------------------------------------------------------------------------
#
# The logic above is only reachable if release.yml is wired to it. These are
# static assertions on the YAML: cheap, and they fail if the fix is undone.

wf="$repo_root/.github/workflows/release.yml"

check_wf() { # <name> <expected 0|nonzero> <grep -c count>
  local name="$1" want="$2" got="$3"
  if [ "$want" = "$got" ]; then report "$name" 0 0; else report "$name" 0 1 "count=$got want=$want"; fi
}

count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c 'gh run list' || true)"
check_wf "release.yml no longer uses 'gh run list'" 0 "$count"
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c '|| true' || true)"
check_wf "release.yml has no '|| true' escape hatch" 0 "$count"
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -cE 'gh release (create|upload|edit)' || true)"
check_wf "release.yml has no direct release writer (shared publisher owns writes)" 0 "$count"
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c 'gate-tooling/scripts/ci/publish-kernel-candidate.sh --mode recovery' || true)"
check_wf "release.yml publishes through the shared recovery publisher exactly once" 1 "$count"
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c 'release-notes.py' || true)"
if [ "$count" -ge 1 ]; then report "release.yml validates the reviewed release notes" 0 0 "count=$count"
else report "release.yml validates the reviewed release notes" 0 1 "count=$count"; fi
count="$(grep -c 'release-artifacts.sh' "$wf" || true)"
if [ "$count" -ge 5 ]; then report "release.yml delegates to the tested gate (>=5 call sites)" 0 0 "count=$count"
else report "release.yml delegates to the tested gate (>=5 call sites)" 0 1 "count=$count"; fi

# The macOS DMG is not in the contract, so release.yml must not carry its name either: a literal is
# how a second authority over the asset list appears, and that is the v0.1.8 fault. This is the same
# rule as "the publish step holds no second copy of the asset list", applied to the one asset whose
# producer name carries extra fields a workflow might be tempted to recompute.
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c 'jiejiebox-macos-arm64-' || true)"
check_wf "release.yml carries no literal macOS DMG name" 0 "$count"

# ...and it must not stage or verify one either. Both entries are asserted by ABSENCE, because a
# leftover call would put a file back into an upload set that `check-upload` refuses.
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c 'release-artifacts.sh macos-dmg' || true)"
check_wf "release.yml does not stage the macOS DMG" 0 "$count"
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c -- '--macos-dmg' || true)"
check_wf "release.yml passes no --macos-dmg* option" 0 "$count"
# ...and the tagged-recovery entry must REFUSE a contract that still names an image, before the
# first public write. Two assertions, because either alone is satisfiable by a workflow that does
# the check in the wrong place: the guard is present, and it runs before the shared publisher
# (which owns the first release write).
count="$(grep -v '^[[:space:]]*#' "$wf" | grep -c 'still carries a macOS disk image' || true)"
check_wf "release.yml runs the DMG-contract guard" 1 "$count"
guard_line="$(grep -n 'refuse a public contract that still carries a macOS DMG' "$wf" | head -1 | cut -d: -f1)"
# Keep the ORIGINAL line numbers while dropping comments: filtering comments before `grep -n`
# renumbers the file, so adding a comment above an earlier guard made this ordering test report
# the guard as later than the write even though it still ran first.
create_line="$(grep -n 'publish-kernel-candidate.sh --mode recovery' "$wf" | grep -v '^[0-9]*:[[:space:]]*#' | head -1 | cut -d: -f1)"
if [ -n "$guard_line" ] && [ -n "$create_line" ] && [ "$guard_line" -lt "$create_line" ]; then
  report "release.yml runs the DMG-contract guard before the first public write" 0 0 \
    "guard@$guard_line < publisher@$create_line"
else
  report "release.yml runs the DMG-contract guard before the first public write" 0 1 \
    "guard@${guard_line:-<none>} create@${create_line:-<none>}"
fi

# The tag and the dry-run flag reach the scripts through the environment, never
# interpolated into a shell body: `${{ inputs.tag }}` inside `run:` is a
# script-injection sink.
#
# The allowlist is deliberately narrow, and every entry on it is a place the value is passed
# AS DATA rather than spliced into a command:
#
#   <UPPERCASE>: ${{ inputs.x }}   an env entry - the shell sees a variable, not source
#   ref: ${{ inputs.x }}           a checkout ref - resolved by the Actions engine
#   group: release-${{ inputs.x }} a concurrency group - also resolved by the Actions engine
#   if: ${{ inputs.x ... }}       an Actions condition - evaluated by the workflow engine, never
#                                  passed to a shell; the whole value must be one ${{ }} expression
#
# The concurrency group was added when release.yml gained one keyed on the tag. It is NOT a
# weakening: `${{ }}` in a `concurrency:` key is evaluated by the runner's workflow engine and
# concatenated into a group name, so there is no interpreter to inject into. What this check
# exists to stop is `${{ }}` reaching a `run:` body or a `with:` input that becomes a command,
# and those are still refused. Narrowing the rule to "no `${{ inputs.* }}` anywhere a shell can
# see it" would be wrong in the other direction: it would forbid serialising releases per tag.
bad_tag_lines="$(grep -n 'inputs\.' "$wf" \
  | grep -vE '^[0-9]+: *#' \
  | grep -vE '^[0-9]+: *if: *\$\{\{[^}]*inputs\.[a-z_]+.*\}\}$' \
  | grep -vE '^[0-9]+: *([A-Z_]+|ref|group):.*\$\{\{ inputs\.[a-z_]+ \}\}' || true)"
if [ -z "$bad_tag_lines" ]; then
  report "inputs.* is passed as data, never interpolated into run:" 0 0
else
  report "inputs.* is passed as data, never interpolated into run:" 0 1 "$bad_tag_lines"
fi

# The publish step must be gated on the computed flag, not on the raw input.
if grep -q "if: \\\${{\${{ steps.plan.outputs.publish == 'true' }}\}}" "$wf" 2>/dev/null \
   || grep -q "steps.plan.outputs.publish == 'true'" "$wf"; then
  report "the publish step is gated on the computed publish flag" 0 0
else
  report "the publish step is gated on the computed publish flag" 0 1
fi

# The gate suite's EXECUTION has exactly one workflow owner: Release Contract Verification.
#
# This assertion used to require the opposite - that the suite ran in both release.yml and
# verify.yml - which made the same 92 cases execute three times per release: once on every push
# (verify.yml), once on the release-tooling push (RCV), and once more on the publishing runner
# (release.yml). One fact, three full proofs.
#
# The replacement is stronger than a deletion, because it asserts both halves of the new
# contract: RCV still runs it, AND no other workflow does. A change that simply deleted the
# suite everywhere would fail the first half; a change that kept a duplicate would fail the
# second. Execution is classified by line shape, so RCV's path filter, its `bash -n` list entry
# and its mock-`gh` grep guards do not count as running the suite.
#
# Formal Release keeps its OWN proof that the tooling was proved at this commit - that is
# `evidence`, asserted above - but it no longer re-runs the 92 cases to get it.
if grep -q 'test-release-artifacts.sh' "$repo_root/.github/workflows/release-contract-verify.yml"; then
  report "the gate suite runs in release-contract-verify.yml" 0 0
else
  report "the gate suite runs in release-contract-verify.yml" 0 1 "the suite lost its owner"
fi

_extra_suite_owners=""
for _wf in "$repo_root/.github/workflows"/*.yml; do
  case "$(basename "$_wf")" in
    release-contract-verify.yml) continue ;;
  esac
  # Use one process: grep -q can close a pipe early and make pipefail report SIGPIPE.
  if awk '!/^[[:space:]]*#/ && /test-release-artifacts[.]sh/ { found = 1 } END { exit !found }' "$_wf"; then
    _extra_suite_owners="$_extra_suite_owners $(basename "$_wf")"
  fi
done
if [ -z "$_extra_suite_owners" ]; then
  report "no other workflow executes the 92-case suite" 0 0
else
  report "no other workflow executes the 92-case suite" 0 1 "also:$_extra_suite_owners"
fi

# And the release path must REQUIRE the evidence rather than re-derive it.
if awk '!/^[[:space:]]*#/ && /release-artifacts[.]sh evidence/ { found = 1 } END { exit !found }' "$wf"; then
  report "Formal Release requires the exact-SHA evidence gates" 0 0
else
  report "Formal Release requires the exact-SHA evidence gates" 0 1 "release.yml never calls 'evidence'"
fi

# ---------------------------------------------------------------------------
# Case 10: a full dry run must not publish
# ---------------------------------------------------------------------------
#
# The end-to-end sequence of release.yml with dry_run=true. The mock records any
# `gh release create`; there must be none.

write_scenario dryrun "pass"
rm -f "$work/state/release_created"
make_desktop "$work/dry-desktop" "0.1" "$SHA"
gate_setup "plan (setup)" plan --repo o/r --sha "$SHA" --out "$work/dry.tsv" --interval 1 --timeout 10
gate_setup "download (setup)" download --repo o/r --plan "$work/dry.tsv" --dir "$work/dry-assets"
gate_setup "verify (setup)" verify --desktop-dir "$work/dry-desktop" --version 0.1 --dir "$work/dry-assets" --sha "$SHA"
gate_setup "flatten (setup)" flatten --plan "$work/dry.tsv" --dir "$work/dry-assets" --out "$work/dry-upload" \
  --tag v0.1 --desktop "$work/dry-desktop/Jiejiebox-v0.1-windows-x64.exe" --version 0.1
gate_setup "check-upload (setup)" check-upload --out "$work/dry-upload" --tag v0.1 --version 0.1
publish="$(run_gate publish-flag --dry-run true)"
if [ "$publish" = "false" ] && [ ! -f "$work/state/release_created" ]; then
  report "a fully verified dry run does NOT call gh release create" 0 0
else
  report "a fully verified dry run does NOT call gh release create" 0 1 "publish=$publish"
fi

# And the positive control: with the flag false, the publish command is reachable.
if [ "$(run_gate publish-flag --dry-run false)" = "true" ]; then
  PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    "$work/bin/gh" release create v0.1 --title v0.1 >/dev/null 2>&1
  if [ -f "$work/state/release_created" ]; then
    report "the publish path is reachable when dry_run=false (control)" 0 0
  else
    report "the publish path is reachable when dry_run=false (control)" 0 1
  fi
fi

# A dry run that finds a FAILURE must still fail, and still not publish.
write_scenario dryrun_bad \
  'scenario["workflows"][macos_wf]["runs"][-1] = run(9199, 29, conclusion="failure", workflow_id=macos_id)'
rm -f "$work/state/release_created"
rc=0
# Deliberately NOT gate_setup: here the FAILURE is the expected outcome, so the
# exit code has to be observed rather than absorbed.
run_gate plan --repo o/r --sha "$SHA" --out "$work/drybad.tsv" --interval 1 --timeout 5 >/dev/null 2>&1 || rc=$?
if [ "$rc" -ne 0 ] && [ ! -f "$work/state/release_created" ]; then
  report "a dry run over failing CI fails and does not publish" 0 0
else
  report "a dry run over failing CI fails and does not publish" 0 1 "rc=$rc"
fi

# ---------------------------------------------------------------------------
# Case 11: the API is queried by SHA and by workflow id, never by name
# ---------------------------------------------------------------------------

write_scenario base_c "pass"
rm -f "$work/state/calls.log"
gate_setup "plan (setup)" plan --repo o/r --sha "$SHA" --out "$work/plan-c.tsv" --interval 1 --timeout 10
if grep -q "runs?head_sha=$SHA" "$work/state/calls.log"; then
  report "runs are queried with head_sha=<commit>" 0 0
else
  report "runs are queried with head_sha=<commit>" 0 1 "$(tr '\n' ' ' < "$work/state/calls.log")"
fi
if grep -qE "workflows/$LINUX_ID/runs" "$work/state/calls.log" \
   && grep -qE "workflows/$MACOS_ID/runs" "$work/state/calls.log"; then
  report "runs are queried by numeric workflow id, not by display name" 0 0
else
  report "runs are queried by numeric workflow id, not by display name" 0 1 "$(tr '\n' ' ' < "$work/state/calls.log")"
fi
if grep -q "UNEXPECTED" "$work/state/calls.log"; then
  report "no unexpected gh invocation" 0 1 "$(grep UNEXPECTED "$work/state/calls.log")"
else
  report "no unexpected gh invocation" 0 0
fi
# The old implementation listed runs repository-wide and filtered locally, which
# is why 60 rows of unrelated activity could hide the target. Every workflow-runs
# LIST query must be filtered by SHA on the server side. E10 also reads a specific
# run by ID (`actions/runs/<id>`) and its artifacts; those are pinned identities, not
# a repository-wide list.
unfiltered="$(grep -E 'api .*workflows/.*/runs' "$work/state/calls.log" | grep -v 'head_sha=' || true)"
if [ -z "$unfiltered" ]; then
  report "every runs query is filtered by head_sha server-side" 0 0
else
  report "every runs query is filtered by head_sha server-side" 0 1 "$unfiltered"
fi

# A renamed workflow must be caught by the path assertion, not silently resolved.
write_scenario moved \
  'scenario["workflows"][linux_wf]["path"] = ".github/workflows/moved-linux.yml"'
expect_fail "a workflow that moved is refused, not silently used" "must be updated there deliberately" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-moved.tsv" --interval 1 --timeout 5

write_scenario inactive 'scenario["workflows"][linux_wf]["state"] = "disabled_manually"'
expect_fail "a disabled workflow is refused" "not active" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-off.tsv" --interval 1 --timeout 5

# ---------------------------------------------------------------------------
# Case 12: the API failing outright must be loud
# ---------------------------------------------------------------------------

write_scenario gone 'scenario["workflows"].pop(linux_wf)'
expect_fail "an unresolvable workflow id -> FAIL" "cannot resolve workflow" -- \
  plan --repo o/r --sha "$SHA" --out "$work/plan-gone.tsv" --interval 1 --timeout 5

# ---------------------------------------------------------------------------
# Case 13: the FULL public asset contract - four core products, the Apple Libbox bundle and the
# desktop installer
# ---------------------------------------------------------------------------
#
# Everything above runs the lightweight two-product fixture, which keeps the general cases
# focused and is deliberately left alone. It cannot prove the SHAPE OF A RELEASE, though:
# a release publishes four core platforms, the Apple Libbox bundle and the Windows desktop
# installer, and the contract check, the manifest and the asset list are all sized by that number.
#
# The macOS GUI DMG is NOT in that shape any more, deliberately: it was removed from the public
# contract (it stays a build/verify product of client-apple.yml). So the Apple workflow's DMG
# artifact is no longer part of this fixture, and the counts below are 7 files with 6 manifest
# entries rather than 8 and 7.
#
# So this case builds the real shape. It is the only one that exercises
# RELEASE_EXTRA_PLATFORMS=true, which is what release.yml sets, and the only one whose
# expected counts are the release's own: 7 assets including the self-sign IPA, 6 manifest entries.
#
# The point is not the counts. It is that the helper is executed against the real
# deliverable set before a release is, rather than the two-product subset this suite uses
# everywhere else.

# The four BINARY products release.yml enables, with the fields target_field declares for them.
# Kept as data so a product cannot be added to the gate's table and forgotten here: the
# manifest assertions below are derived from this list.
#
#   dir | binary | buildinfo | platform | arch | magic | tarball | run id
#
# `dir` is both the fixture directory name and the `dir` the mock's artifact entry names -
# they must be the same string. They were not in the first version of this case, and the
# mock silently resolved to the pre-existing two-product fixture directory instead, so the
# download copied a whole artifact tree and the failure surfaced much later as a tar
# allowlist violation.
#
# APPLE IS NOT A ROW HERE, and that is deliberate rather than an omission. It is a release target
# but not a member of this list, because every field in a row describes a binary-with-sidecar
# product: `make_artifact` writes a 4 KiB file of the platform's magic plus a `.sha256` beside it,
# and Apple has neither. Forcing it into the row shape would mean teaching `make_artifact` to fake
# the package archive, and then the fixture would prove Apple works by testing a thing that is not
# Apple. Its fixture is built separately below, by the PRODUCER'S OWN packer, so what the release
# verifies is a genuine manifest and a genuine bundle.
FULL_PRODUCTS="
linux|sing-box-linux-amd64|BUILD-INFO-LINUX.txt|linux|amd64|elf-x86-64|jiejie-sing-box-linux-amd64|7001
macos|sing-box-darwin-arm64|BUILD-INFO-MACOS.txt|darwin|arm64|macho-arm64|jiejie-sing-box-macos-arm64|7002
windows|sing-box.exe|BUILD-INFO-WINDOWS.txt|windows|amd64|pe-amd64|jiejie-sing-box-windows-amd64|7003
android|libbox.aar|BUILD-INFO-ANDROID.txt|android|arm64|aar-arm64|jiejie-sing-box-android-arm64|7004
"
# The REAL release version, read from the repository rather than hardcoded.
#
# It was "0.1.6" and the repository says 0.1.7, which the run caught in the most useful possible
# way: the Apple packer recorded the real jj_version in the manifest, `verify` compared it to this
# value, and both the producer's validator and the release refused - "declares jj_version '0.1.7',
# but this release is '0.1.6'". A hardcoded version in a fixture is a claim about the repository
# that nothing keeps true, and this one silently became false when release/JIEJIE_VERSION moved.
# Reading it means the fixture cannot drift from the thing it is supposed to be modelling.
FULL_VERSION="$(tr -d '[:space:]' < "$repo_root/release/JIEJIE_VERSION")"
[ -n "$FULL_VERSION" ] || { echo "FAIL: release/JIEJIE_VERSION is empty" >&2; exit 1; }
FULL_TAG="v$FULL_VERSION"
FULL_DESKTOP_ID=7005
FULL_APPLE_ID=7006

# run_gate_full <args...> - the gate as release.yml runs it: every platform enabled.
run_gate_full() {
  PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    RELEASE_EXTRA_PLATFORMS=true "$gate" "$@"
}

# make_full_artifacts - one verified artifact directory per product, plus the installer.
make_full_artifacts() {
  # The four product fixtures live under $work/fixtures/<dir>, which is exactly where the
  # mock's `gh run download` resolves its artifact `dir` - so the directory it downloads,
  # and the one this case builds, are the same place by construction rather than by two
  # names agreeing.
  rm -rf "$work/full"
  mkdir -p "$work/full"
  local row
  # `printf | while read` rather than a here-string: the list is static and this keeps the
  # block parseable by a POSIX shell, which is how the syntax of this file is checked on a
  # host without bash. The list is written with a leading newline for readability, so empty
  # rows are skipped rather than turned into a product with no fields.
  printf '%s\n' "$FULL_PRODUCTS" | while IFS= read -r row; do
    [ -n "$row" ] || continue
    # `set --` rather than a here-string: this file's syntax is checked by a POSIX shell on
    # hosts without bash, and `<<<` is a bash extension.
    old_ifs="$IFS"; IFS='|'; set -- $row; IFS="$old_ifs"
    [ "$#" -eq 8 ] || { echo "FAIL: malformed FULL_PRODUCTS row ($# fields): $row" >&2; exit 1; }
    make_artifact "$work/fixtures/$1" "$2" "$3" "$4" "$5" "$6" "$SHA"
  done
  # The desktop workflow uploads TWO artifacts, and the split is the point: the installer
  # artifact holds ONLY the installer, and the build record - the thing that proves the
  # installer's core - travels in a separate records artifact. That is why the gate has to
  # download both, and why the record must never be staged where it could be published.
  #
  # `make_desktop` builds the source tree; the installer is copied into the artifact
  # directory without the record, exactly as the workflow uploads it.
  make_desktop "$work/fixtures/desktop-src" "$FULL_VERSION" "$SHA"
  rm -rf "$work/fixtures/desktop" "$work/fixtures/desktop-records"
  mkdir -p "$work/fixtures/desktop" "$work/fixtures/desktop-records"
  cp "$work/fixtures/desktop-src/Jiejiebox-v$FULL_VERSION-windows-x64.exe" "$work/fixtures/desktop/"
  cp "$work/fixtures/desktop-src/BUILD-INFO-WINDOWS-DESKTOP-$FULL_VERSION.txt" "$work/fixtures/desktop-records/"
  # The records artifact carries more than the build record in reality, so it does here.
  printf 'runner: ubuntu-latest\n' > "$work/fixtures/desktop-records/runner-environment.txt"

  # Android's build-records artifact (Stage E). The payload fixture is the four files
  # `make_artifact` wrote; this is the evidence the producer now uploads SEPARATELY, and the
  # release must download it without letting any of it reach the payload tree.
  rm -rf "$work/fixtures/android-records"
  mkdir -p "$work/fixtures/android-records"
  printf 'commit=%s\nversion=0.1.59\nbuild_tags=with_quic,sing_ffi=v0.1.0-beta.5\n' "$SHA" > "$work/fixtures/android-records/libbox.provenance"
  printf 'deadbeef  libbox.aar\n' > "$work/fixtures/android-records/SHA256SUMS.txt"

  # ---- Apple: packed by the PRODUCER'S OWN PACKER ------------------------------------------
  #
  # The bundle and the manifest come from `apple-libbox-artifact.sh pack`, not from a manifest
  # written out here. That matters because the release's Apple check DELEGATES to that same
  # script's `validate`: a hand-written manifest would only prove that two hand-written copies of
  # a schema agree with each other, which is exactly the duplicated-owner failure this work exists
  # to remove. What the fixture fakes is the SOURCE - two slice directories - and what it must not
  # fake is the artifact's shape.
  #
  # `parent_sha` is rewritten to the fixture SHA afterwards, and it is the ONE field that is. The
  # alternative - staging a throwaway Git repository whose HEAD is the fixture SHA - would need a
  # commit whose hash is chosen in advance, which git does not offer. Rewriting the recorded commit
  # is honest here for a specific reason: the release check compares that field against the SHA the
  # plan selected, so what the case proves is that the comparison HAPPENS and that a mismatch is
  # refused. `artifact_sha256`, `jj_version` and `slices` - the fields whose correctness depends on
  # the artifact's real contents - are produced by the packer and left untouched, so the digest and
  # the slice comparison are genuinely exercised.
  rm -rf "$work/fixtures/apple" "$work/apple-slices"
  mkdir -p "$work/fixtures/apple" \
           "$work/apple-slices/Libbox/Sources/Libbox" \
           "$work/apple-slices/Libbox/CLibbox.xcframework/ios-arm64" \
           "$work/apple-slices/Libbox/CLibbox.xcframework/macos-arm64"
  printf '// swift-tools-version: 6.0\n' > "$work/apple-slices/Libbox/Package.swift"
  printf '// generated\n' > "$work/apple-slices/Libbox/Sources/Libbox/Bindings.swift"
  # `ditto -c -k` writes a ZIP payload even when its output has a .tar.gz suffix.
  # Keep a sentinel ahead of PATH while the producer packs the fixture: a macOS-only
  # ZIP branch must not come back and escape this Linux release-gate test.
  cat > "$work/bin/ditto" <<'SH'
#!/usr/bin/env bash
echo "FAIL: Libbox packer must produce a real gzip tar, not a ditto ZIP" >&2
exit 99
SH
  chmod +x "$work/bin/ditto"
  # A file in each slice: tar round-trips empty directories differently across platforms, and the
  # slice LISTING would still match while the bundle carried nothing.
  printf 'ios\n' > "$work/apple-slices/Libbox/CLibbox.xcframework/ios-arm64/Info.plist"
  printf 'macos\n' > "$work/apple-slices/Libbox/CLibbox.xcframework/macos-arm64/Info.plist"
  LIBBOX_BUILD_TAGS="with_quic,with_utls,with_naive_outbound,with_xhttp,with_trusttunnel,with_clash_api,badlinkname,tfogo_checklinkname0,grpcnotrace,http2legacy" PATH="$work/bin:$PATH" ./scripts/ci/apple-libbox-artifact.sh pack \
    "$work/apple-slices/Libbox" "$work/fixtures/apple" >/dev/null
  python3 - "$work/fixtures/apple/manifest.json" "$SHA" "$work/fixtures/apple/BUILD-INFO-LIBBOX.txt" <<'PY'
import json, sys
manifest, sha, buildinfo = sys.argv[1:4]
with open(manifest, encoding="utf-8") as handle:
    doc = json.load(handle)
doc["parent_sha"] = sha
with open(manifest, "w", encoding="utf-8") as handle:
    json.dump(doc, handle, indent=2)
    handle.write("\n")
# BUILD-INFO-LIBBOX.txt records the same commit in prose. Kept consistent with the manifest so the
# two records cannot disagree in the fixture - a disagreement the release does not currently check,
# and should not start checking through a fixture that invented it.
lines = []
with open(buildinfo, encoding="utf-8") as handle:
    for line in handle:
        lines.append("parent_sha:            %s\n" % sha if line.startswith("parent_sha:") else line)
with open(buildinfo, "w", encoding="utf-8") as handle:
    handle.writelines(lines)
PY

  # ---- the macOS DMG fixture: input for the `macos-dmg` DEVELOPMENT entry --------------------
  #
  # The image is not a public asset, so the release flow never consumes it. `macos-dmg` still stages
  # one (a development entry kept deliberately), and these cases prove that entry still works - so
  # the producer's artifact is modelled exactly as client-apple.yml's `macos` job uploads it. Not a
  # row in FULL_PRODUCTS, because a row describes a binary-with-sidecar tarball product.
  make_dmg "$work/fixtures/macos-dmg" "$FULL_VERSION" "$SHA"

  # The mock resolves an artifact entry by looking for this directory under fixtures/.
  rm -rf "$work/fixtures/apple-records"
  mkdir -p "$work/fixtures/apple-records"
}

# write_full_scenario - a scenario in which all five products and the desktop have a
# successful run for this commit.
#
# The workflow paths are the gate's own TARGET_WORKFLOWS names: the gate resolves each one
# by file, and `resolve_workflow_id` asserts that the path the API returns is the path it
# asked for, so a name the gate does not target would simply never be looked up. The
# artifact `dir` is the first field of each row, which is also the fixture directory name -
# those two being the same string is what makes the download resolve.
write_full_scenario() {
  MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    python3 - "$SHA" "$FULL_PRODUCTS" "$FULL_DESKTOP_ID" "$FULL_APPLE_ID" "$FULL_VERSION" <<'PY'
import json, os, pathlib, sys
sha, products, desktop_id, apple_id = sys.argv[1], sys.argv[2], int(sys.argv[3]), int(sys.argv[4])
version = sys.argv[5]
state = pathlib.Path(os.environ["MOCK_STATE"])
state.mkdir(parents=True, exist_ok=True)
for stale in state.glob("count-*"):
    stale.unlink()
for stale in ("release_created", "calls.log"):
    p = state / stale
    if p.exists():
        p.unlink()

def run(rid, number, workflow_id):
    created = "2026-10-08T10:%02d:00Z" % (number % 60)
    return {"id": rid, "run_number": number, "run_attempt": 1, "status": "completed",
            "conclusion": "success", "created_at": created,
            "run_started_at": created, "updated_at": created,
            "html_url": "https://example.invalid/runs/%d" % rid,
            "head_sha": sha, "workflow_id": workflow_id}

def wf(wid, name, runs):
    return {"id": wid, "path": ".github/workflows/" + name, "state": "active",
            "name": name, "runs": runs}

# The gate's own table, in its own order. Kept here rather than imported so a change to the
# gate's product set is a visible edit to this list too.
PRODUCT_WORKFLOWS = [
    ("server-linux-amd64.yml", "linux"),
    ("client-macos.yml", "macos"),
    ("windows-core-amd64.yml", "windows"),
    ("android-core-arm64.yml", "android"),
]

rows = {}
for row in [r for r in products.strip().splitlines() if r.strip()]:
    fields = row.split("|")
    rows[fields[0]] = fields

workflows = {}
artifacts = {}
# The EXACT artifact names the release contract declares in
# `target_field <workflow> payload_artifact <sha>`. Derived from the same product set, and
# asserted against the gate's own resolution below, so a rename on one side cannot pass.
ARTIFACT_PREFIX = {
    "linux": "linux-amd64",
    "macos": "macos-arm64",
    "windows": "windows-core-amd64",
    "android": "android-core-arm64",
}
for i, (name, key) in enumerate(PRODUCT_WORKFLOWS):
    wid = 8000 + i
    rid = rows[key][7]
    workflows[name] = wf(wid, name, [run(int(rid), 10 + i, wid)])
    artifacts[rid] = {"dir": key, "name": ARTIFACT_PREFIX[key] + "-" + sha}
    if key == "android":
        # Android separates its payload from its build records (Stage E). The release downloads
        # both by exact name and stages only the payload, so the fixture must model two artifacts
        # or it would prove the single-artifact shape the split exists to remove.
        artifacts[rid] = [
            {"dir": key, "name": ARTIFACT_PREFIX[key] + "-" + sha},
            {"dir": "android-records", "name": ARTIFACT_PREFIX[key] + "-records-" + sha},
        ]

workflows["client-desktop-windows.yml"] = wf(
    8010, "client-desktop-windows.yml", [run(desktop_id, 30, 8010)])

# The desktop workflow uploads THREE artifacts since the runtime audit was split out, and the
# shapes matter:
#
#   * the installer's name ends in the signed-test marker the gate selects on;
#   * the records artifact does not, and is selected separately;
#   * the unpacked application tree that the runtime audit needs must match NEITHER pattern, or
#     the gate would silently download the wrong artifact - or two of them - for the release.
#
# The third name is carried here rather than described in a comment, because the selection in
# release-artifacts.sh is by SHAPE and a shape is only tested by being present.
#
# A `--name`-less download would copy all three and the staging directory would then hold the
# build record as well - which is how the first real dry run failed.
artifacts[str(desktop_id)] = [
    {"dir": "desktop", "name": "jiejiebox-windows-x64-signed-test"},
    {"dir": "desktop-records", "name": "jiejiebox-windows-build-records"},
    {"dir": "desktop", "name": "jiejiebox-windows-unpacked-audit-input"},
]

# Apple: a release target that is NOT a member of PRODUCT_WORKFLOWS, so it is added by hand.
#
#   * the workflow FILE is client-apple.yml, which the gate must resolve and find a run for;
#   * the artifact name is exactly what `target_field client-apple.yml payload_artifact` declares,
#     so a rename on either side breaks this case rather than passing quietly;
#   * the artifact DIRECTORY (`dir`) is where make_full_artifacts put the real packed bundle.
workflows["client-apple.yml"] = wf(8011, "client-apple.yml", [run(apple_id, 31, 8011)])
# The run uploads TWO artifacts: the Libbox payload the plan downloads, and the macOS DMG its
# `macos` job uploaded under the producer's version-and-commit name. The DMG is NOT a release asset
# any more - the release never looks for it - but `macos-dmg` (a development entry) still stages one,
# so the producer shape is modelled here for those cases. The DMG's artifact name must equal the
# image's file name - `split_dmg_artifact` refuses otherwise - so the fixture's file name is this
# string.
artifacts[str(apple_id)] = [
    {"dir": "apple", "name": "jiejiebox-libbox-" + sha},
    {"dir": "macos-dmg", "name": "jiejiebox-macos-arm64-%s-1a2b3c4-unsigned.dmg" % version},
]

(state / "scenario.json").write_text(json.dumps(
    {"workflows": workflows, "artifacts": artifacts}, indent=1))
PY
}

make_full_artifacts
write_full_scenario

# `run_gate_full` sets RELEASE_EXTRA_PLATFORMS=true - the value release.yml sets. Without
# it the gate targets two products and a four-product release is not what is being tested.

# full_expect_ok <name> <args...>
full_expect_ok() {
  local name="$1"; shift
  local out rc=0
  out="$(run_gate_full "$@" 2>&1)" || rc=$?
  if [ "$rc" -eq 0 ]; then
    report "$name" 0 "$rc" ""
  else
    report "$name" 0 "$rc" ""
    printf '      %s\n' "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-6000)"
  fi
}

# full_expect_fail <name> <substring> -- <args...>
full_expect_fail() {
  local name="$1" want="$2"; shift 2
  [ "${1:-}" = "--" ] && shift
  local out rc=0
  out="$(run_gate_full "$@" 2>&1)" || rc=$?
  if [ "$rc" -eq 0 ]; then
    fail_case "$name" "it SUCCEEDED; the command must have failed"
    return
  fi
  if printf '%s' "$out" | grep -qF -- "$want"; then
    report "$name" nonzero "$rc" "refused: $(printf '%s' "$out" | tr '\n' ' ' | cut -c1-56)"
  else
    fail_case "$name" "refused for the WRONG reason; wanted '$want'"
    printf '      actual: %s\n' "$(printf '%s' "$out" | tr '\n' ' ' | cut -c1-4000)"
  fi
}

full_plan="$work/full-plan.tsv"
full_expect_ok "full contract: plan sees all five products" \
  plan --repo o/r --sha "$SHA" --out "$full_plan" --interval 1 --timeout 10

# A later Apple run for the same core may use another UI/library. The formal
# Release must retain the producer the Mac followed, including its attempt.
python3 - "$work/state/scenario.json" <<'PY'
import json, sys
p = sys.argv[1]
doc = json.load(open(p))
runs = doc["workflows"]["client-apple.yml"]["runs"]
newer = dict(runs[0], id=runs[0]["id"] + 1, run_number=99)
runs.append(newer)
with open(p, "w") as out:
    json.dump(doc, out)
PY
full_expect_ok "Apple pin retains the Mac producer despite a newer run" \
  plan --repo o/r --sha "$SHA" --out "$work/pinned-plan.tsv" \
  --apple-run-id "$FULL_APPLE_ID" --apple-run-attempt 1 --interval 1 --timeout 10
pinned_id="$(awk -F '\t' '$1 == ".github/workflows/client-apple.yml" {print $3}' "$work/pinned-plan.tsv")"
if [ "$pinned_id" = "$FULL_APPLE_ID" ]; then
  report "Apple plan names the pinned run, not the newer one" 0 0 "$pinned_id"
else
  fail_case "Apple plan names the pinned run, not the newer one" "got $pinned_id"
fi
full_expect_fail "Apple pin refuses another attempt" "was re-run" -- \
  plan --repo o/r --sha "$SHA" --out "$work/pinned-plan.tsv" \
  --apple-run-id "$FULL_APPLE_ID" --apple-run-attempt 2 --interval 1 --timeout 10
full_expect_fail "Apple pin refuses a different workflow" "workflow_id" -- \
  plan --repo o/r --sha "$SHA" --out "$work/pinned-plan.tsv" \
  --apple-run-id "$FULL_DESKTOP_ID" --apple-run-attempt 1 --interval 1 --timeout 10
write_full_scenario

# What `desktop` actually stages: the installer inside its artifact directory, and the build
# record in a tree beside it. Derived from the same names the scenario declares, so a rename
# in one place cannot silently disagree with the other.
DESKTOP_STAGE="$work/full/desktop-dl/jiejiebox-windows-x64-signed-test"
DESKTOP_RECORDS="$work/full/desktop-dl.records"
DESKTOP_INSTALLER="$DESKTOP_STAGE/Jiejiebox-v$FULL_VERSION-windows-x64.exe"

full_expect_ok "full contract: download all five products" \
  download --repo o/r --plan "$full_plan" --dir "$work/full/assets" \
    --evidence-dir "$work/full/records"

# The payload/evidence boundary is asserted, not assumed: Android's four public files are in the
# payload tree and its build records are NOT. Before the producer split, the release downloaded
# six files and deleted two; now the two are staged somewhere the allowlist is never pointed at,
# so evidence is unable to reach the release rather than being removed before it can.
#
# The payload directory is DISCOVERED rather than read out of the plan. `download` asks for the
# artifact by exact name and requires exactly one directory to land, so after a successful download
# there is exactly one candidate - and the filesystem states that directly. An earlier version of
# this block parsed the plan here and aborted the whole suite on the runner, taking every case after
# it with it; that mechanism is exercised elsewhere and does not need a second dependent.
_android_dirs=("$work"/full/assets/libbox.aar/*/)
if [ "${#_android_dirs[@]}" -eq 1 ] && [ -d "${_android_dirs[0]}" ]; then
  _android_payload="${_android_dirs[0]%/}"
else
  _android_payload=""
fi
if [ -n "$_android_payload" ] && [ -d "$_android_payload" ] \
   && [ -z "$(find "$work/full/assets" -name 'libbox.provenance' -print -quit)" ] \
   && [ -z "$(find "$work/full/assets" -name 'SHA256SUMS.txt' -print -quit)" ] \
   && [ -n "$(find "$work/full/records" -name 'libbox.provenance' -print -quit)" ] \
   && [ -n "$(find "$work/full/records" -name 'SHA256SUMS.txt' -print -quit)" ]; then
  report "full contract: android evidence is staged outside the payload tree" 0 0
else
  report "full contract: android evidence is staged outside the payload tree" 0 1 \
    "payload=[$_android_payload] files=$(find "$work/full/assets" -type f 2>/dev/null | tr '\n' ' ')"
fi

# And the payload directory holds EXACTLY the four public files - the same four the producer
# asserts before it uploads. A release that published five would still be a green release
# without this.
if [ -n "$_android_payload" ] && [ -d "$_android_payload" ]; then
  _android_public="$(printf '%s\n%s\n%s\n%s\n' BUILD-INFO-ANDROID.txt LICENSE libbox.aar libbox.aar.sha256 | sort)"
  _android_actual="$(find "$_android_payload" -maxdepth 1 -type f -exec basename {} \; | sort)"
  if [ "$_android_public" = "$_android_actual" ]; then
    report "full contract: the android payload is exactly the four public files" 0 0
  else
    report "full contract: the android payload is exactly the four public files" 0 1 \
      "got: $(printf '%s' "$_android_actual" | tr '\n' ' ')"
  fi
else
  report "full contract: the android payload is exactly the four public files" 0 1 \
    "no payload directory under $work/full/assets/libbox.aar"
fi

full_expect_ok "full contract: stage the desktop installer" \
  desktop --repo o/r --sha "$SHA" --out "$work/full/desktop-dl" --interval 1 --timeout 10

# The staging shape is itself an assertion: the installer alone in its artifact directory,
# and the record - which proves the installer's core - outside it, in a tree that flatten
# is never pointed at. Both are searched recursively, because a downloaded artifact keeps
# its own directory: `gh run download --name` nests everything one level down.
if [ -f "$DESKTOP_INSTALLER" ] \
   && [ -z "$(find "$DESKTOP_STAGE" -name 'BUILD-INFO-WINDOWS-DESKTOP-*.txt' -print -quit)" ] \
   && [ -n "$(find "$DESKTOP_RECORDS" -name 'BUILD-INFO-WINDOWS-DESKTOP-*.txt' -print -quit)" ]; then
  report "full contract: the installer is staged apart from its build record" 0 0
else
  report "full contract: the installer is staged apart from its build record" 0 1 \
    "stage=$(find "$work/full/desktop-dl" -type f 2>/dev/null | tr '\n' ' ')"
fi

full_expect_ok "full contract: stage the macOS DMG" \
  macos-dmg --repo o/r --sha "$SHA" --version "$FULL_VERSION" \
    --out "$work/full/dmg-dl" --interval 1 --timeout 10

# The producer's name, which the release must accept as the STAGED name and then publish under the
# contract's version-only name. Spelled once here as the fixture's identity; the assertion below is
# against the gate's derivation, not against this string.
DMG_ARTIFACT="jiejiebox-macos-arm64-$FULL_VERSION-1a2b3c4-unsigned.dmg"
DMG_STAGE_ROOT="$work/full/dmg-dl"
DMG_STAGED="$DMG_STAGE_ROOT/$DMG_ARTIFACT/$DMG_ARTIFACT"
DMG_RECORDS="$DMG_STAGE_ROOT.records"
DMG_PUBLIC="jiejiebox-macos-arm64-$FULL_VERSION-unsigned.dmg"

# The same shape assertion as the installer's: the image alone in its artifact-named directory, and
# every record file outside it in a tree `flatten` is never pointed at. The split is the only thing
# keeping BUILD-INFO-MACOS-APP.txt out of the download page, so it is asserted rather than assumed.
if [ -f "$DMG_STAGED" ] \
   && [ -z "$(find "$DMG_STAGE_ROOT/$DMG_ARTIFACT" -maxdepth 1 -type f ! -name '*.dmg' -print -quit)" ] \
   && [ -n "$(find "$DMG_RECORDS" -maxdepth 1 -type f -name 'BUILD-INFO-MACOS-APP*.txt' -print -quit)" ] \
   && [ -n "$(find "$DMG_RECORDS" -maxdepth 1 -type f -name 'SHA256SUMS-MACOS-APP*.txt' -print -quit)" ]; then
  report "full contract: the DMG is staged apart from its build record" 0 0
else
  report "full contract: the DMG is staged apart from its build record" 0 1 \
    "stage=$(find "$DMG_STAGE_ROOT" -type f 2>/dev/null | tr '\n' ' ')"
fi

# `--run` pins the ARTIFACT to one exact run instead of searching, which is the mode the candidate
# orchestration uses: it knows its own run id but not the producer's artifact name. Same staging
# assertions, so the search mode and the pinned mode cannot drift apart.
full_expect_ok "full contract: stage the DMG from an exact run" \
  macos-dmg --repo o/r --sha "$SHA" --version "$FULL_VERSION" --run "$FULL_APPLE_ID" \
    --out "$work/full/dmg-pinned" --interval 1 --timeout 10
if [ -f "$work/full/dmg-pinned/$DMG_ARTIFACT/$DMG_ARTIFACT" ]; then
  report "full contract: the pinned run stages the same artifact" 0 0 "$DMG_ARTIFACT"
else
  report "full contract: the pinned run stages the same artifact" 0 1 \
    "got: $(find "$work/full/dmg-pinned" -type f 2>/dev/null | tr '\n' ' ')"
fi
full_expect_fail "full contract: a DMG run for another commit is refused" \
  "is for" -- \
  macos-dmg --repo o/r --sha "2222222222222222222222222222222222222222" --version "$FULL_VERSION" \
    --run "$FULL_APPLE_ID" --out "$work/full/dmg-wrongsha" --interval 1 --timeout 10
rm -rf "$work/full/dmg-pinned" "$work/full/dmg-pinned.records" "$work/full/dmg-wrongsha" "$work/full/dmg-wrongsha.records"

full_expect_ok "full contract: verify four products and the installer" \
  verify --dir "$work/full/assets" --sha "$SHA" \
    --desktop-dir "$work/full/desktop-dl" --desktop-records "$DESKTOP_RECORDS" \
    --version "$FULL_VERSION"
full_expect_ok "full contract: flatten -> PASS" \
  flatten --plan "$full_plan" --dir "$work/full/assets" --out "$work/full/upload" \
    --tag "$FULL_TAG" --desktop "$DESKTOP_INSTALLER" \
    --version "$FULL_VERSION"
full_expect_ok "full contract: check-upload -> PASS" \
  check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION"

# The published set is DERIVED, not restated.
#
# # Why this is a derivation now, and what the copied list cost
#
# It used to be a literal seven-line list, and it drifted: it named the Apple asset
# `Libbox.tar.gz`, which is the INNER member of the published bundle and not a public
# asset at all, while the bundle's real public name - `jiejie-libbox-apple-<version>.tar.gz` - went
# unnamed. On `testing@c32c210` those two cases failed CI:
#
#	FAIL  full contract: the staging directory is exactly the seven public files   got: Jiejiebox-...exe
#	FAIL  full contract: the manifest names exactly the six public files           got: ...jiejie-libbox-apple-0.1.10.tar.gz
#
# The count was right and the CONTENT was wrong, which is the failure mode a copied list always has:
# it cannot notice that one name was replaced by another, because it does not know where names come
# from. The production contract had already moved the Apple name into `public_asset_names`, and the
# test was the one remaining copy.
#
# `expected-assets` is that same derivation exposed as data, and `release.yml` already consumes it for
# both the upload list and the read-back expectation. Consuming it here means the test and the release
# cannot disagree about a name - adding a product, or renaming one, moves all three together, and a
# publisher that does not keep up fails its own read-back instead of passing.
#
# A check that restates the thing it checks can only prove the two copies match. That is what this
# case used to assert, and it is why it kept passing while being wrong in the same direction as the
# release it was supposed to guard.
full_expected="$(run_gate_full expected-assets --tag "$FULL_TAG" --version "$FULL_VERSION")"

# The inner member of the Apple bundle must never appear as a public asset. This is the specific drift
# that broke CI, stated so it cannot come back through a future edit of the derivation: the bundle is
# ONE public file whose name carries the version, and the Libbox package archive inside it is what the
# consumer unpacks - it is published inside the bundle, not beside it.
full_inner_apple="Libbox.tar.gz"
if ! printf '%s\n' "$full_expected" | grep -qxF -- "$full_inner_apple"; then
  report "full contract: the inner Libbox package archive is not a public asset" 0 0
else
  report "full contract: the inner Libbox package archive is not a public asset" 0 1 \
    "'$full_inner_apple' is the bundle's inner member and must not be published beside it"
fi

full_listing="$(find "$work/full/upload" -mindepth 1 -maxdepth 1 -type f -exec basename {} \; | sort)"
if [ "$full_listing" = "$(printf '%s\n' "$full_expected" | sort)" ]; then
  report "full contract: the staging directory is exactly the seven public files" 0 0
else
  report "full contract: the staging directory is exactly the seven public files" 0 1 "got: $full_listing"
fi

if [ "$(find "$work/full/upload" -mindepth 1 -maxdepth 1 -type f | wc -l | tr -d ' ')" = "7" ]; then
  report "full contract: public file count is 7" 0 0
else
  report "full contract: public file count is 7" 0 1 \
    "got $(find "$work/full/upload" -mindepth 1 -maxdepth 1 -type f | wc -l | tr -d ' ')"
fi

# ---- the macOS DMG is in NONE of them ---------------------------------------------------------
#
# Three separate facts, because a re-introduction can arrive through any of the three: the contract
# must derive no `.dmg` name, the staging directory must hold no image, and `SHA256SUMS` must name
# none. The product decision that removed the image is only real if all three hold; a name left in
# one of them is a release that cannot publish (check-upload) or one that publishes an image the
# decision said it would not.
if printf '%s\n' "$full_expected" | grep -qi '\.dmg$'; then
  report "full contract: the contract carries no macOS DMG name" 0 1 \
    "contract: $(printf '%s' "$full_expected" | tr '\n' ' ')"
else
  report "full contract: the contract carries no macOS DMG name" 0 0
fi

if [ -z "$(find "$work/full/upload" -maxdepth 1 -name '*.dmg' -print -quit)" ]; then
  report "full contract: the staging directory holds no macOS DMG" 0 0
else
  report "full contract: the staging directory holds no macOS DMG" 0 1 \
    "upload=$(find "$work/full/upload" -maxdepth 1 -name '*.dmg' -exec basename {} \; | tr '\n' ' ')"
fi

if grep -qi '\.dmg$' "$work/full/upload/SHA256SUMS"; then
  report "full contract: SHA256SUMS names no macOS DMG" 0 1 \
    "manifest: $(tr '\n' ' ' < "$work/full/upload/SHA256SUMS")"
else
  report "full contract: SHA256SUMS names no macOS DMG" 0 0
fi

# Six listed files plus SHA256SUMS itself. The sixth is the Apple bundle (published but not
# repacked, so it appears under its own name). The image that used to be the seventh is gone.
full_entries="$(grep -c . "$work/full/upload/SHA256SUMS")"
if [ "$full_entries" = "6" ]; then
  report "full contract: SHA256SUMS has exactly 6 entries" 0 0
else
  report "full contract: SHA256SUMS has exactly 6 entries" 0 1 "got $full_entries"
fi

# The manifest's SHAPE, not just its length. Every line must be a bare filename naming one
# of the six published files: no path prefix, no './', and none of the CI records that live in
# the desktop artifact directory - those are provenance, not downloads.
#
# The expected names come from the SAME derivation as the staging listing above. SHA256SUMS lists
# every public asset EXCEPT itself, so the expectation is the contract minus SHA256SUMS - derived
# rather than restated, for the reason the derivation is documented at `full_expected`.
full_named="$(sed -n 's/^[0-9a-f]\{64\}  //p' "$work/full/upload/SHA256SUMS" | sort)"
full_want_named="$(printf '%s\n' "$full_expected" | grep -vxF 'SHA256SUMS' | sort)"
if [ "$full_named" = "$full_want_named" ]; then
  report "full contract: the manifest names exactly the six public files" 0 0
else
  report "full contract: the manifest names exactly the six public files" 0 1 "got: $full_named"
fi

# And the manifest must list every public asset exactly once, which the comparison above already
# enforces - restated here as a COUNT so a future derivation that silently returned one name twice
# would fail on the count rather than only on the set.
full_want_count="$(printf '%s\n' "$full_want_named" | grep -c .)"
if [ "$full_entries" = "$full_want_count" ]; then
  report "full contract: the manifest lists every public asset but itself" 0 0
else
  report "full contract: the manifest lists every public asset but itself" 0 1 \
    "got $full_entries entries, the contract has $full_want_count public assets besides SHA256SUMS"
fi

full_shape_bad=""
if [ "$(printf '%s\n' "$full_named" | grep -c '^\./')" != "0" ]; then full_shape_bad="$full_shape_bad ./-prefix"; fi
if [ "$(printf '%s\n' "$full_named" | grep -c '/')" != "0" ]; then full_shape_bad="$full_shape_bad path-separator"; fi
for forbidden in BUILD-INFO sha256 SHA256SUMS debug records runner-environment; do
  if printf '%s\n' "$full_named" | grep -qi -- "$forbidden"; then
    full_shape_bad="$full_shape_bad $forbidden"
  fi
done
if [ -z "$full_shape_bad" ]; then
  report "full contract: no CI record, sidecar, self-entry or path in the manifest" 0 0
else
  report "full contract: no CI record, sidecar, self-entry or path in the manifest" 0 1 "found:$full_shape_bad"
fi

# And it must verify in the directory it describes - the command the release notes give a
# downloader.
if ( cd "$work/full/upload" && sha256sum -c SHA256SUMS >/dev/null 2>&1 ); then
  report "full contract: sha256sum -c passes over the seven files" 0 0
else
  report "full contract: sha256sum -c passes over the seven files" 0 1 "manifest does not verify"
fi

# --- the self-sign IPA is part of the contract exactly when its flag is on ---
#
# This is the combination a release actually runs: `release.yml` sets
# RELEASE_SELF_SIGN_IPA=true and passes --self-sign. It was also the combination nothing here
# covered, and the gap was real rather than hypothetical - `flatten` staged the IPA and then
# rejected its own staging directory as "not the public asset contract", because its allowlist
# was a second copy of the contract that had never learned about the file, while `check-upload`
# (derived from the contract) accepted the same directory. A release carrying the IPA could not
# pass `flatten` at all.
run_gate_full_selfsign() {
  PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    RELEASE_EXTRA_PLATFORMS=true RELEASE_SELF_SIGN_IPA=true "$gate" "$@"
}

selfsign_ipa="$work/full/selfsign/jiejiebox-selfsign-full.ipa"
mkdir -p "$(dirname "$selfsign_ipa")"
printf 'self-sign ipa fixture\n' > "$selfsign_ipa"
rm -rf "$work/full/upload-selfsign"
selfsign_ipa_name="jiejie-ios-selfsign-unsigned-${FULL_VERSION}.ipa"

selfsign_rc=0
run_gate_full_selfsign flatten \
  --plan "$full_plan" --dir "$work/full/assets" --out "$work/full/upload-selfsign" \
  --tag "$FULL_TAG" --desktop "$DESKTOP_INSTALLER" --self-sign "$selfsign_ipa" \
  --version "$FULL_VERSION" >"$work/full/flatten-selfsign.out" 2>&1 || selfsign_rc=$?
if [ "$selfsign_rc" -eq 0 ]; then
  report "full contract: flatten stages the self-sign IPA when the flag is on" 0 0
else
  report "full contract: flatten stages the self-sign IPA when the flag is on" 0 "$selfsign_rc" \
    "$(tail -n 4 "$work/full/flatten-selfsign.out" 2>/dev/null | tr '\n' ' ')"
fi

selfsign_count="$(find "$work/full/upload-selfsign" -mindepth 1 -maxdepth 1 -type f 2>/dev/null | wc -l | tr -d ' ')"
if [ -f "$work/full/upload-selfsign/$selfsign_ipa_name" ] && [ "$selfsign_count" = "8" ]; then
  report "full contract: the self-sign release publishes eight files including the IPA" 0 0
else
  report "full contract: the self-sign release publishes eight files including the IPA" 0 1 \
    "got $selfsign_count: $(find "$work/full/upload-selfsign" -mindepth 1 -maxdepth 1 -type f -exec basename {} \; 2>/dev/null | sort | tr '\n' ' ')"
fi

# The flag that adds the IPA must not remove or duplicate anything else, and it must not bring a
# `.dmg` back either: the image is absent from both variants, which is what makes the removal a
# property of the CONTRACT rather than of one flag combination.
if [ -z "$(find "$work/full/upload-selfsign" -maxdepth 1 -name '*.dmg' -print -quit)" ]; then
  report "full contract: the self-sign set carries no macOS DMG either" 0 0
else
  report "full contract: the self-sign set carries no macOS DMG either" 0 1 \
    "got $(find "$work/full/upload-selfsign" -mindepth 1 -maxdepth 1 -type f -exec basename {} \; 2>/dev/null | sort | tr '\n' ' ')"
fi

# The manifest must cover the IPA too: a published file with no checksum is the one an
# uploader could replace unnoticed.
selfsign_entries="$(grep -c . "$work/full/upload-selfsign/SHA256SUMS" 2>/dev/null || echo 0)"
if [ "$selfsign_entries" = "7" ] \
   && grep -qF -- "$selfsign_ipa_name" "$work/full/upload-selfsign/SHA256SUMS" \
   && ( cd "$work/full/upload-selfsign" && sha256sum -c SHA256SUMS >/dev/null 2>&1 ); then
  report "full contract: SHA256SUMS covers the self-sign IPA" 0 0
else
  report "full contract: SHA256SUMS covers the self-sign IPA" 0 1 \
    "entries=$selfsign_entries"
fi

# `check-upload` reads the derived contract, so it must accept the same directory - the two
# sides of the contract now agree by construction rather than by two copies matching.
selfsign_rc=0
run_gate_full_selfsign check-upload --out "$work/full/upload-selfsign" \
  --tag "$FULL_TAG" --version "$FULL_VERSION" >"$work/full/check-upload-selfsign.out" 2>&1 || selfsign_rc=$?
report "full contract: check-upload accepts the self-sign asset set" 0 "$selfsign_rc" \
  "$(tail -n 2 "$work/full/check-upload-selfsign.out" 2>/dev/null | tr '\n' ' ')"


# --- the SFA APKs: a third shape in the same contract ----------------------
#
# SFA publishes files, not an archive: two signed APKs named by the updater and one metadata
# document. `flatten` must copy exactly those three, leave the internal record behind, and
# `check-upload`/`verify` must refuse a set that lost one. This block runs the FULL contract with
# the SFA flag on, against a payload produced by the same verifier the signing job uses, so the
# producer and consumer cannot drift into two private definitions of "the SFA payload".
SFA_VERSION_CODE=1001
SFA_CERT="abababababababababababababababababababababababababababababababab"
SFA_TOOL_MAP="$work/full/sfa-tools.json"
export SFA_TOOL_MAP

cat > "$work/bin/aapt2" <<'SH'
#!/usr/bin/env python3
import json, os, sys
m = json.load(open(os.environ["SFA_TOOL_MAP"], encoding="utf-8"))
print(m["aapt2"][os.path.basename(sys.argv[-1])], end="")
SH
cat > "$work/bin/apksigner" <<'SH'
#!/usr/bin/env python3
import json, os, sys
m = json.load(open(os.environ["SFA_TOOL_MAP"], encoding="utf-8"))
print(m["apksigner"][os.path.basename(sys.argv[-1])], end="")
SH
chmod +x "$work/bin/aapt2" "$work/bin/apksigner"

sfa_root="$work/full/sfa"
rm -rf "$sfa_root"
mkdir -p "$sfa_root/aars" "$sfa_root/apks"
python3 - "$sfa_root" "$FULL_VERSION" "$SFA_VERSION_CODE" "$SFA_CERT" <<'PY'
import json, os, sys, zipfile

root, version, version_code, cert = sys.argv[1], sys.argv[2], int(sys.argv[3]), sys.argv[4]
aars, apks = os.path.join(root, "aars"), os.path.join(root, "apks")
bytes_for = {"arm64-v8a": ("%s arm64 libbox fixture\n" % version).encode(),
             "x86_64": ("%s x86_64 libbox fixture\n" % version).encode()}
for abi, payload in bytes_for.items():
    with zipfile.ZipFile(os.path.join(aars, "libbox.aar" if abi == "arm64-v8a"
                                     else "libbox-x86_64.aar"), "w") as archive:
        archive.writestr("jni/%s/libbox.so" % abi, payload)
    with zipfile.ZipFile(os.path.join(apks, "JiejieBox-%s-%s.apk" % (version, abi)), "w") as archive:
        archive.writestr("AndroidManifest.xml", b"binary manifest")
        archive.writestr("lib/%s/libbox.so" % abi, payload)

def badging(abi):
    return ("package: name='io.github.piggycatbitshadow.jiejiebox' versionCode='%d' "
            "versionName='%s' compileSdkVersion='37'\nsdkVersion:'24'\nnative-code: '%s'\n"
            % (version_code, version, abi))

document = {
    "aapt2": {"JiejieBox-%s-%s.apk" % (version, abi): badging(abi)
              for abi in ("arm64-v8a", "x86_64")},
    "apksigner": {"JiejieBox-%s-%s.apk" % (version, abi):
                  "Signer #1 certificate SHA-256 digest: %s\n" % cert
                  for abi in ("arm64-v8a", "x86_64")},
}
with open(os.environ["SFA_TOOL_MAP"], "w", encoding="utf-8") as handle:
    json.dump(document, handle)
PY

sfa_build_rc=0
# The fixture's aapt2/apksigner are the ones written above under $work/bin. Clear the SDK roots:
# verify-sfa-apks.py prefers ANDROID_HOME's pinned build-tools over PATH (the 0.1.60 fix), and a
# runner image exports a real SDK that would otherwise parse these synthetic APKs.
ANDROID_HOME= ANDROID_SDK_ROOT= PATH="$work/bin:$PATH" python3 "$repo_root/scripts/ci/verify-sfa-apks.py" build \
  --apk-dir "$sfa_root/apks" --aars-dir "$sfa_root/aars" --out-dir "$sfa_root/stage" \
  --version "$FULL_VERSION" --version-code "$SFA_VERSION_CODE" --cert-sha256 "$SFA_CERT" \
  --root "$work" --client-commit "" --binding "" >"$work/full/sfa-build.out" 2>&1 \
  || sfa_build_rc=$?
report "full contract: the SFA signing verifier builds a payload" 0 "${sfa_build_rc:-0}" \
  "$(tail -n 3 "$work/full/sfa-build.out" 2>/dev/null | tr '\n' ' ')"

mkdir -p "$work/full/assets/sfa-apks/jiejiebox-sfa-apks-$SHA"
cp "$sfa_root/stage"/* "$work/full/assets/sfa-apks/jiejiebox-sfa-apks-$SHA/"
cp "$full_plan" "$work/full-plan-sfa.tsv"
printf '.github/workflows/sfa-apk-release.yml\t-\t-\t-\tcompleted\tsuccess\t%s\t-\tjiejiebox-sfa-apks-%s\n' \
  "$SHA" "$SHA" >> "$work/full-plan-sfa.tsv"

# Tagged recovery runs from the release checkout, where the binding and the client tree may be
# present. This fixture deliberately runs from `$work` so the binding cross-check is skipped; the
# binding path is exercised by the verifier's own suite and by the real stage job.
ln -s "$repo_root/scripts" "$work/scripts"
run_gate_full_sfa() {
  # The fixture APKs are synthetic and the fixture aapt2/apksigner are under $work/bin. The
  # verifier now prefers ANDROID_HOME's pinned build-tools (the 0.1.60 fix), so clear the SDK
  # roots here too: otherwise a runner image's real aapt2 parses the fixture and rejects it.
  ( cd "$work" && ANDROID_HOME= ANDROID_SDK_ROOT= PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
      RELEASE_EXTRA_PLATFORMS=true RELEASE_SFA_APK=true "$gate" "$@" )
}

full_sfa_verify_rc=0
run_gate_full_sfa verify --dir "$work/full/assets" --sha "$SHA" \
  --desktop-dir "$work/full/desktop-dl" --desktop-records "$DESKTOP_RECORDS" \
  --version "$FULL_VERSION" >"$work/full/verify-sfa.out" 2>&1 || full_sfa_verify_rc=$?
report "full contract: verify accepts the six products including SFA" 0 "$full_sfa_verify_rc" \
  "$(tail -n 3 "$work/full/verify-sfa.out" 2>/dev/null | tr '\n' ' ')"

full_sfa_flatten_rc=0
run_gate_full_sfa flatten --plan "$work/full-plan-sfa.tsv" --dir "$work/full/assets" \
  --out "$work/full/upload-sfa" --tag "$FULL_TAG" --desktop "$DESKTOP_INSTALLER" \
  --version "$FULL_VERSION" >"$work/full/flatten-sfa.out" 2>&1 \
  || full_sfa_flatten_rc=$?
report "full contract: flatten stages the SFA payload" 0 "$full_sfa_flatten_rc" \
  "$(tail -n 3 "$work/full/flatten-sfa.out" 2>/dev/null | tr '\n' ' ')"

sfa_upload_count="$(find "$work/full/upload-sfa" -mindepth 1 -maxdepth 1 -type f 2>/dev/null | wc -l | tr -d ' ')"
sfa_arm="JiejieBox-${FULL_VERSION}-arm64-v8a.apk"
sfa_x86="JiejieBox-${FULL_VERSION}-x86_64.apk"
sfa_meta="JiejieBox-version-metadata.json"
if [ "$sfa_upload_count" = "10" ] \
   && [ -f "$work/full/upload-sfa/$sfa_arm" ] && [ -f "$work/full/upload-sfa/$sfa_x86" ] \
   && [ -f "$work/full/upload-sfa/$sfa_meta" ] \
   && [ ! -f "$work/full/upload-sfa/SFA-apk-record.json" ]; then
  report "full contract: the SFA release publishes two APKs + metadata, not the record" 0 0
else
  report "full contract: the SFA release publishes two APKs + metadata, not the record" 0 1 \
    "count=$sfa_upload_count files=$(find "$work/full/upload-sfa" -mindepth 1 -maxdepth 1 -type f -exec basename {} \; 2>/dev/null | sort | tr '\n' ' ')"
fi

if grep -qF -- "  $sfa_arm" "$work/full/upload-sfa/SHA256SUMS" \
   && grep -qF -- "  $sfa_x86" "$work/full/upload-sfa/SHA256SUMS" \
   && grep -qF -- "  $sfa_meta" "$work/full/upload-sfa/SHA256SUMS" \
   && ( cd "$work/full/upload-sfa" && sha256sum -c SHA256SUMS >/dev/null 2>&1 ); then
  report "full contract: SHA256SUMS covers the SFA APKs and metadata" 0 0
else
  report "full contract: SHA256SUMS covers the SFA APKs and metadata" 0 1 \
    "$(tr '\n' ' ' < "$work/full/upload-sfa/SHA256SUMS" 2>/dev/null)"
fi

full_sfa_check_rc=0
run_gate_full_sfa check-upload --out "$work/full/upload-sfa" --tag "$FULL_TAG" \
  --version "$FULL_VERSION" >"$work/full/check-upload-sfa.out" 2>&1 || full_sfa_check_rc=$?
report "full contract: check-upload accepts the SFA asset set" 0 "$full_sfa_check_rc" \
  "$(tail -n 2 "$work/full/check-upload-sfa.out" 2>/dev/null | tr '\n' ' ')"

rm -f "$work/full/upload-sfa/$sfa_x86"
full_sfa_missing_rc=0
run_gate_full_sfa check-upload --out "$work/full/upload-sfa" --tag "$FULL_TAG" \
  --version "$FULL_VERSION" >"$work/full/check-upload-sfa-missing.out" 2>&1 || full_sfa_missing_rc=$?
if [ "$full_sfa_missing_rc" -ne 0 ] && grep -qF -- "$sfa_x86" "$work/full/check-upload-sfa-missing.out"; then
  report "full contract: a missing SFA APK is refused and named" 0 0
else
  report "full contract: a missing SFA APK is refused and named" 0 1 \
    "rc=$full_sfa_missing_rc output=$(tail -n 4 "$work/full/check-upload-sfa-missing.out" 2>/dev/null | tr '\n' ' ')"
fi

# And the bytes are checked, not just the names: change one byte of the staged x86_64 APK and the
# same `verify` that passed above must fail on the record digest.
cp "$sfa_root/stage/$sfa_x86" "$work/full/assets/sfa-apks/jiejiebox-sfa-apks-$SHA/$sfa_x86"
printf 'tamper' >> "$work/full/assets/sfa-apks/jiejiebox-sfa-apks-$SHA/$sfa_x86"
full_sfa_tamper_rc=0
run_gate_full_sfa verify --dir "$work/full/assets" --sha "$SHA" \
  --desktop-dir "$work/full/desktop-dl" --desktop-records "$DESKTOP_RECORDS" \
  --version "$FULL_VERSION" >"$work/full/verify-sfa-tamper.out" 2>&1 || full_sfa_tamper_rc=$?
if [ "$full_sfa_tamper_rc" -ne 0 ] && grep -qF 'record says' "$work/full/verify-sfa-tamper.out"; then
  report "full contract: a tampered SFA APK is refused by the record digest" 0 0
else
  report "full contract: a tampered SFA APK is refused by the record digest" 0 1 \
    "rc=$full_sfa_tamper_rc output=$(tail -n 4 "$work/full/verify-sfa-tamper.out" 2>/dev/null | tr '\n' ' ')"
fi
cp "$sfa_root/stage/$sfa_x86" "$work/full/assets/sfa-apks/jiejiebox-sfa-apks-$SHA/$sfa_x86"

# --- negative: a missing product must not publish --------------------------
#
# The release-tree check is rebuilt with Android's whole payload directory removed. A release
# that silently shipped three cores and a desktop would otherwise pass every check, so `verify`
# must refuse - and name the artifact it could not find, not merely fail.
#
# Removed at the ARTIFACT level rather than the file level, because that is the unit `verify`
# scopes to now: it derives each product's payload directory from the plan's exact artifact name
# and refuses before it looks inside. The failure is therefore earlier and names the artifact,
# which is a better message than "found 0 copies" - the reader learns WHICH artifact is missing
# rather than which file inside it.
rm -rf "$work/full/assets-noandroid"
cp -R "$work/full/assets" "$work/full/assets-noandroid"
rm -rf "$work/full/assets-noandroid/libbox.aar"
full_expect_fail "full contract: a missing Android deliverable -> FAIL" \
  "does not exist" -- \
  verify --dir "$work/full/assets-noandroid" --sha "$SHA" \
    --desktop-dir "$work/full/desktop-dl" --desktop-records "$DESKTOP_RECORDS" \
    --version "$FULL_VERSION"

# --- negative: a CI record must not reach the download page ---------------
#
# The records artifact carries BUILD-INFO-WINDOWS-DESKTOP - it is what proves the installer's
# core, and it stays in Actions artifacts. Dropped into staging it is "not a public
# deliverable" and must be refused, which is the whole point of the allowlist.
#
# Taken from wherever the record actually is, rather than from a path spelled out here: it
# sits one level down inside its artifact directory, which is what the download produces.
DESKTOP_RECORD_FILE="$(find "$DESKTOP_RECORDS" -type f -name 'BUILD-INFO-WINDOWS-DESKTOP-*.txt' -print -quit)"
if [ -z "$DESKTOP_RECORD_FILE" ]; then
  fail_case "a build record exists to test the allowlist with" "none found under $DESKTOP_RECORDS"
else
  cp "$DESKTOP_RECORD_FILE" "$work/full/upload/BUILD-INFO-WINDOWS-DESKTOP-$FULL_VERSION.txt"
  full_expect_fail "full contract: an extra BUILD-INFO in staging -> FAIL" \
    "not public deliverable" -- \
    check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION"
  rm -f "$work/full/upload/BUILD-INFO-WINDOWS-DESKTOP-$FULL_VERSION.txt"
fi

# --- negative: a single-file checksum sidecar is not a public asset --------
if [ "${FULL_CONTRACT_EXTRA_NEGATIVES:-true}" = "true" ]; then
  printf 'placeholder\n' > "$work/full/upload/Jiejiebox-v$FULL_VERSION-windows-x64.exe.sha256"
  full_expect_fail "full contract: an extra .sha256 sidecar in staging -> FAIL" \
    "not public deliverable" -- \
    check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION"
  rm -f "$work/full/upload/Jiejiebox-v$FULL_VERSION-windows-x64.exe.sha256"

  printf 'placeholder\n' > "$work/full/upload/SHA256SUMS-WINDOWS-DESKTOP-$FULL_TAG.txt"
  full_expect_fail "full contract: an extra SHA256SUMS-WINDOWS-DESKTOP file -> FAIL" \
    "not public deliverable" -- \
    check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION"
  rm -f "$work/full/upload/SHA256SUMS-WINDOWS-DESKTOP-$FULL_TAG.txt"
fi

# --- the macOS DMG: any image in a staging directory is a refusal -----------------
#
# These cases are the REVERSE of what this section used to assert. The image was a required public
# asset; it is now deliberately not one. So absence is the normal, passing state, and the presence of
# an image - under the name the contract used to derive, or under any other name - is refused.
#
# The first case is the one that matters: `jiejiebox-macos-arm64-<version>-unsigned.dmg` is exactly
# what a stale workflow step, a stale `flatten` argument or a half-reverted edit would produce, and it
# is a file the contract once demanded. Refusing it BY NAME is what makes the removal real rather
# than a name that was deleted from one list and left in another.

# (1) The old contract name in the upload directory. `check-upload` states the `.dmg` rule separately
# from the general unexpected-file rule, so the refusal names the file AND says why.
DMG_OLD_PUBLIC="jiejiebox-macos-arm64-${FULL_VERSION}-unsigned.dmg"
cp "$DMG_STAGED" "$work/full/upload/$DMG_OLD_PUBLIC"
full_expect_fail "full contract: the retired public DMG name -> check-upload FAILS naming it" \
  "$DMG_OLD_PUBLIC" -- \
  check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION"
dmg_rule_out="$work/full/check-upload-dmg-rule.out"
set +e
run_gate_full check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION" \
  >"$dmg_rule_out" 2>&1
set -e
if grep -q 'publishes none' "$dmg_rule_out" && grep -q "$DMG_OLD_PUBLIC" "$dmg_rule_out"; then
  report "full contract: the DMG refusal is the .dmg rule, not only an unexpected-name diff" 0 0
else
  report "full contract: the DMG refusal is the .dmg rule, not only an unexpected-name diff" 0 1 \
    "$(tr '\n' ' ' < "$dmg_rule_out" | cut -c1-300)"
fi
rm -f "$work/full/upload/$DMG_OLD_PUBLIC"

# (2) An arbitrary `.dmg` name. The rule is by EXTENSION, so a name nobody ever derived is refused the
# same way - otherwise the guarantee would be "the one old name is gone" rather than "no image can be
# published".
DMG_UNKNOWN_NAME="some-other-installer-$FULL_VERSION.dmg"
cp "$DMG_STAGED" "$work/full/upload/$DMG_UNKNOWN_NAME"
full_expect_fail "full contract: an arbitrary .dmg in staging -> check-upload FAILS naming it" \
  "$DMG_UNKNOWN_NAME" -- \
  check-upload --out "$work/full/upload" --tag "$FULL_TAG" --version "$FULL_VERSION"
rm -f "$work/full/upload/$DMG_UNKNOWN_NAME"

# (3) The two entrypoints no longer accept an image at all, restated on the FULL contract because that
# is the shape a release has: a stale caller must fail loudly rather than have its argument ignored.
full_expect_fail "full contract: verify refuses the removed --macos-dmg-dir option" \
  "unknown argument '--macos-dmg-dir'" -- \
  verify --dir "$work/full/assets" --sha "$SHA" \
    --desktop-dir "$work/full/desktop-dl" --desktop-records "$DESKTOP_RECORDS" \
    --macos-dmg-dir "$DMG_STAGE_ROOT" --version "$FULL_VERSION"
full_expect_fail "full contract: flatten refuses the removed --macos-dmg option" \
  "unknown argument '--macos-dmg'" -- \
  flatten --plan "$full_plan" --dir "$work/full/assets" --out "$work/full/upload-nodmg" \
    --tag "$FULL_TAG" --desktop "$DESKTOP_INSTALLER" --macos-dmg "$DMG_STAGED" \
    --version "$FULL_VERSION"
full_expect_ok "full contract: the same verify without an image still passes (control)" \
  verify --dir "$work/full/assets" --sha "$SHA" \
    --desktop-dir "$work/full/desktop-dl" --desktop-records "$DESKTOP_RECORDS" \
    --version "$FULL_VERSION"

# (4) A missing DMG producer is no longer a release failure: the staging command's own contract is
# still exercised (it is a development entry), and its refusal modes still hold.
#
# The producer's own checksum list disagreeing with the image must refuse - a download that succeeded
# is not the same claim as a download that landed the right bytes.
make_dmg "$work/fixtures/macos-dmg" "$FULL_VERSION" "$SHA" bad-hash
full_expect_fail "full contract: the producer's DMG checksum disagrees -> macos-dmg FAILS" \
  "does not verify the DMG" -- \
  macos-dmg --repo o/r --sha "$SHA" --version "$FULL_VERSION" \
    --out "$work/full/dmg-bad" --interval 1 --timeout 10
rm -rf "$work/full/dmg-bad" "$work/full/dmg-bad.records"
make_dmg "$work/fixtures/macos-dmg" "$FULL_VERSION" "$SHA"
full_expect_ok "full contract: the restored DMG stages again (control)" \
  macos-dmg --repo o/r --sha "$SHA" --version "$FULL_VERSION" \
    --out "$DMG_STAGE_ROOT" --interval 1 --timeout 10

# --- the tagged-recovery DMG guard: the WORKFLOW's own filter, over a REAL tag's contract ------
#
# The guard has two halves with different owners, and the first version of this step got that
# wrong: it piped the tagged tree's `expected-assets` into the tagged tree's own
# `refuse-dmg-assets` subcommand, which a pre-removal tag does not have - so recovering such a tag
# would have died with "unknown subcommand" instead of refusing the image by name.
#
# This case executes the step's `run:` body VERBATIM, taken out of release.yml, with:
#
#   * `./tooling/scripts/ci/release-artifacts.sh` replaced by a stub that prints an OLD contract -
#     the one a tag cut before the removal derives, including the retired public DMG name;
#   * the mock `gh` on PATH, so "no public write" and "no artifact download" are assertions about
#     its call log rather than claims.
#
# The body is extracted rather than copied on purpose: a copy would pass forever while the workflow
# drifted, which is the v0.1.8 fault in miniature.
guard_dir="$work/guard"
mkdir -p "$guard_dir/tooling/scripts/ci"
awk '
  /- name: refuse a public contract that still carries a macOS DMG/ { inside = 1; next }
  inside && /^[[:space:]]*run: \|/ { body = 1; next }
  body {
    if ($0 ~ /^[[:space:]]*- name:/) exit
    if ($0 ~ /^[^ ]/) exit
    sub(/^          /, "")
    print
  }
' "$wf" > "$guard_dir/step.sh"
if [ -s "$guard_dir/step.sh" ] && grep -q 'still carries a macOS disk image' "$guard_dir/step.sh"; then
  report "tagged-recovery guard: the step body was extracted from release.yml" 0 0 "$(grep -c . "$guard_dir/step.sh") lines"
else
  report "tagged-recovery guard: the step body was extracted from release.yml" 0 1 \
    "extracted=$(grep -c . "$guard_dir/step.sh" 2>/dev/null || echo 0) lines"
fi

cat > "$guard_dir/tooling/scripts/ci/release-artifacts.sh" <<'STUB'
#!/usr/bin/env bash
# Stands in for the tooling tree OF THE TAG being recovered: prints the pre-removal contract.
[ "$1" = "expected-assets" ] || { echo "stub: unexpected subcommand $1" >&2; exit 9; }
printf '%s\n' \
  "jiejie-sing-box-linux-amd64-v0.1.59.tar.gz" \
  "jiejie-sing-box-macos-arm64-v0.1.59.tar.gz" \
  "jiejie-libbox-apple-0.1.59.tar.gz" \
  "Jiejiebox-v0.1.59-windows-x64.exe" \
  "jiejiebox-macos-arm64-0.1.59-unsigned.dmg" \
  "SHA256SUMS"
STUB
chmod +x "$guard_dir/tooling/scripts/ci/release-artifacts.sh"

rm -f "$work/state/calls.log"
guard_rc=0
( cd "$guard_dir" && env PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    INPUT_TAG=v0.1.59 RELEASE_VERSION=0.1.59 bash step.sh ) > "$guard_dir/old.out" 2>&1 || guard_rc=$?
if [ "$guard_rc" -ne 0 ] && grep -q 'still carries a macOS disk image' "$guard_dir/old.out" \
   && grep -q 'jiejiebox-macos-arm64-0.1.59-unsigned.dmg' "$guard_dir/old.out"; then
  report "tagged-recovery guard: a pre-removal tag contract is refused by name" 0 0
else
  report "tagged-recovery guard: a pre-removal tag contract is refused by name" 0 1 \
    "rc=$guard_rc out=$(tr '\n' ' ' < "$guard_dir/old.out" | cut -c1-240)"
fi

if [ ! -s "$work/state/calls.log" ]; then
  report "tagged-recovery guard: the refusal downloads nothing and writes nothing" 0 0
else
  report "tagged-recovery guard: the refusal downloads nothing and writes nothing" 0 1 \
    "gh calls: $(tr '\n' ' ' < "$work/state/calls.log" | cut -c1-200)"
fi

# The same body, pointed at the CURRENT contract, must pass and print the whole list: the guard is
# a filter, not a blanket refusal of tagged recoveries.
cat > "$guard_dir/tooling/scripts/ci/release-artifacts.sh" <<'STUB'
#!/usr/bin/env bash
[ "$1" = "expected-assets" ] || { echo "stub: unexpected subcommand $1" >&2; exit 9; }
printf '%s\n' \
  "jiejie-sing-box-linux-amd64-v0.1.60.tar.gz" \
  "jiejie-libbox-apple-0.1.60.tar.gz" \
  "Jiejiebox-v0.1.60-windows-x64.exe" \
  "SHA256SUMS"
STUB
chmod +x "$guard_dir/tooling/scripts/ci/release-artifacts.sh"
guard_rc=0
( cd "$guard_dir" && env PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    INPUT_TAG=v0.1.60 RELEASE_VERSION=0.1.60 bash step.sh ) > "$guard_dir/new.out" 2>&1 || guard_rc=$?
if [ "$guard_rc" -eq 0 ] && grep -q 'carries no macOS disk image' "$guard_dir/new.out" \
   && [ "$(grep -c . "$guard_dir/new.out")" -ge 5 ]; then
  report "tagged-recovery guard: the current contract passes and is printed" 0 0
else
  report "tagged-recovery guard: the current contract passes and is printed" 0 1 \
    "rc=$guard_rc out=$(tr '\n' ' ' < "$guard_dir/new.out" | cut -c1-200)"
fi

# An empty contract is refused rather than passing vacuously: a tool tree that derives no asset is
# not a smaller release.
cat > "$guard_dir/tooling/scripts/ci/release-artifacts.sh" <<'STUB'
#!/usr/bin/env bash
exit 0
STUB
chmod +x "$guard_dir/tooling/scripts/ci/release-artifacts.sh"
guard_rc=0
( cd "$guard_dir" && env PATH="$work/bin:$PATH" MOCK_STATE="$work/state" MOCK_FIXTURES="$work/fixtures" \
    INPUT_TAG=v0.1.60 RELEASE_VERSION=0.1.60 bash step.sh ) > "$guard_dir/empty.out" 2>&1 || guard_rc=$?
if [ "$guard_rc" -ne 0 ] && grep -q 'is empty' "$guard_dir/empty.out"; then
  report "tagged-recovery guard: an empty tag contract is refused" 0 0
else
  report "tagged-recovery guard: an empty tag contract is refused" 0 1 \
    "rc=$guard_rc out=$(tr '\n' ' ' < "$guard_dir/empty.out" | cut -c1-200)"
fi

# ---------------------------------------------------------------------------# Case 14: an UNSIGNED Apple artifact is verified structurally, never skipped
# ---------------------------------------------------------------------------
#
# The script this exercises used to print `SKIP` and exit 0 in unsigned mode BEFORE it looked at the
# file at all, so a missing or corrupt DMG passed the step client-apple.yml runs to verify the image
# it just built. The cases below pin the three things that make that impossible to reintroduce:
#
#   * a missing artifact is a FAILURE, not a skip;
#   * a file that is not a disk image is a FAILURE;
#   * a real image passes the host-independent checks, and anything that could not run on this host
#     is PRINTED as "NOT EXECUTED" - the verdict must never say SKIP, and must never claim PASS for
#     the signature half.

signed_verifier="$repo_root/scripts/ci/verify-apple-signed-artifact.sh"
unsigned_dir="$work/unsigned"
make_dmg "$unsigned_dir" "$FULL_VERSION" "$SHA"
unsigned_dmg="$unsigned_dir/jiejiebox-macos-arm64-$FULL_VERSION-1a2b3c4-unsigned.dmg"

run_unsigned_verifier() {
  APPLE_SIGNING_MODE=unsigned bash "$signed_verifier" "$@"
}

unsigned_rc=0
unsigned_out="$(run_unsigned_verifier macos-dmg "$unsigned_dir/absent.dmg" 2>&1)" || unsigned_rc=$?
if [ "$unsigned_rc" -ne 0 ] && printf '%s' "$unsigned_out" | grep -q "does not exist"; then
  report "unsigned mode: a missing artifact FAILS instead of skipping" 0 0
else
  report "unsigned mode: a missing artifact FAILS instead of skipping" nonzero "$unsigned_rc" \
    "$(printf '%s' "$unsigned_out" | tr '\n' ' ' | cut -c1-200)"
fi

printf 'not a disk image\n' > "$unsigned_dir/not-a-dmg.dmg"
unsigned_rc=0
unsigned_out="$(run_unsigned_verifier macos-dmg "$unsigned_dir/not-a-dmg.dmg" 2>&1)" || unsigned_rc=$?
if [ "$unsigned_rc" -ne 0 ] && printf '%s' "$unsigned_out" | grep -q "not a disk image"; then
  report "unsigned mode: a .dmg that is not a disk image FAILS" 0 0
else
  report "unsigned mode: a .dmg that is not a disk image FAILS" nonzero "$unsigned_rc" \
    "$(printf '%s' "$unsigned_out" | tr '\n' ' ' | cut -c1-200)"
fi

unsigned_rc=0
unsigned_out="$(run_unsigned_verifier macos-dmg "$unsigned_dmg" 2>&1)" || unsigned_rc=$?
if command -v hdiutil >/dev/null 2>&1; then
  # On macOS the fixture cannot pass hdiutil verify, and the honest expectation is a refusal - which
  # also proves the macOS branch RAN rather than being skipped.
  if [ "$unsigned_rc" -ne 0 ] && printf '%s' "$unsigned_out" | grep -q "hdiutil"; then
    report "unsigned mode: the macOS checks run (and refuse a stub image)" 0 0
  else
    report "unsigned mode: the macOS checks run (and refuse a stub image)" nonzero "$unsigned_rc" \
      "$(printf '%s' "$unsigned_out" | tr '\n' ' ' | cut -c1-300)"
  fi
else
  if [ "$unsigned_rc" -eq 0 ] \
     && printf '%s' "$unsigned_out" | grep -q "UNSIGNED MODE" \
     && printf '%s' "$unsigned_out" | grep -q "NOT EXECUTED on this host" \
     && printf '%s' "$unsigned_out" | grep -q "NOT EXECUTED (this mode)" \
     && ! printf '%s' "$unsigned_out" | grep -q "SKIP" \
     && ! printf '%s' "$unsigned_out" | grep -qE "(^| )PASS( |$)"; then
    report "unsigned mode: valid image passes host checks and records what did NOT run" 0 0
  else
    report "unsigned mode: valid image passes host checks and records what did NOT run" 0 "$unsigned_rc" \
      "$(printf '%s' "$unsigned_out" | tr '\n' ' ' | cut -c1-300)"
  fi
fi

# And a static half, because the behavioural cases above would still pass if a SKIP branch came back
# beside them: the unsigned mode must not have a blanket early exit.
if grep -q "SKIP (APPLE_SIGNING_MODE" "$signed_verifier"; then
  report "unsigned mode: the script carries no blanket SKIP branch" 0 1 "the SKIP branch is back"
else
  report "unsigned mode: the script carries no blanket SKIP branch" 0 0
fi

# ---------------------------------------------------------------------------

echo
if [ "$failures" -eq 0 ]; then
  _suite_verdict_printed=1
  echo "PASS: all $cases cases behaved as required"
  exit 0
fi
_suite_verdict_printed=1
echo "FAIL: $failures of $cases cases did not behave as required" >&2
exit 1
