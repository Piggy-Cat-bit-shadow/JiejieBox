#!/usr/bin/env python3
"""Pin <-> executed-run binding for the sources a release consumes (audit Q42).

# The gap this closes

`release-freeze.py verify` proves that the pins in the tree are the pins `release/source-lock.json`
records. That is a statement about CONSISTENCY, and a consistent pin can still be one that nothing
ever built. The audit's finding had exactly that shape: the lock names a parent revision, three
client gitlinks, eight Go forks and one nested gitlink, and nothing tied any of them to a run - a
workflow DECLARATION is not a run, and a run of a different commit proves nothing about these pins.

So there are two records, and this gate compares them:

  release/source-lock.json   what the tree will build (derived by `release-freeze.py snapshot`)
  release/pin-runs.json      what was executed against that same pin set (run ids, commits, results)

A run counts as evidence only when `release/source-lock.json` AT THE RUN'S COMMIT has the same pin
projection as the lock now. Reading that commit - instead of trusting a field that asserts "these
are the pins" - is what makes the claim falsifiable: move a pin without a new run and every
recorded run stops covering it, on the next push, offline.

# What else it checks, and why each one is a real failure mode

  * every repository whose branch tip the lock is measured against has a dated observation
    (`observed_tips`), and that observation records the tip as a FULL 40-character commit id - the
    same standard `head_sha` is held to. A 12-character pin can be compared by prefix, but a
    truncated tip names no commit at all (the record held a 38-character value that `identical`
    accepted). Shape cannot detect a fabricated 40-character tail, so a tip must be copied from
    `git ls-remote`, never typed; the record's one fabricated tail was corrected from the fork.
    "The pin is identical / lags by two / is controlled" is therefore a recorded fact rather than an
    assumption, and `diverged`/`missing` fail closed;
  * a pin this gate cannot read - the nested Desktop dashboard gitlink, because `verify.yml`
    checks out no submodules - must be declared in `not_covered` together with the workflow+job
    that does read it, and that job must actually check the submodule out. A compensating gate
    that was deleted fails here instead of leaving an empty section nobody notices.

# What it deliberately does not do

  * It does not fetch by default. A recorded run at a commit this clone does not contain is a
    failure, not a silent pass: the point is that the pins are re-readable where the check runs.
    `--fetch-missing` exists for the CI case - `verify.yml` checks out one commit, so the recorded
    run commits are absent and fetching exactly those commits (depth 1) is cheaper than cloning
    history. It fetches only the missing ids and says how many it fetched.
  * It does not claim a client built its own source: a parent run covers the gitlink the parent
    builds, which is the parent-repo consumption gate. A client's own CI run can be recorded in
    `child_runs` and is validated when present, but its absence is not invented as a pass.

Usage:
  scripts/ci/check-pin-runs.py --evidence build/pin-evidence.json --repository OWNER/REPO
                                                 # strict at the checked-out candidate
  scripts/ci/check-pin-runs.py --fetch-missing --preflight --repository OWNER/REPO
                                                 # Verify push preflight (usually PENDING)
  scripts/ci/check-pin-runs.py --at CANDIDATE --repository OWNER/REPO \
      --evidence build/pin-evidence.json         # strict final acceptance at one candidate
  scripts/ci/check-pin-runs.py --preflight --fetch-missing --repository OWNER/REPO
  scripts/ci/check-pin-runs.py --update-observations build/freeze-after.json
                                                 # preparation: sync observed_tips for moved pins
  scripts/ci/check-pin-runs.py --json build/pin-runs.json

# Preflight and strict are the two lifecycle states of the SAME static assertions, but only one
# kind of fact may ever create completion coverage: a structured pin-evidence document.

`--preflight` runs all static/record checks (lock projection, manifest, observations, declared gaps,
recorded run identity and reachability). With no trusted completion evidence for the candidate it
reports a structured `pending` result and exits 0 so Verify can actually compile, test, race and
consume the candidate. Pending is not a final pass and never becomes one from the in-progress run's
own presence. Any contradiction in the record still exits 1. `verify.yml` passes no --evidence, so
its normal first or repeated preflight is PENDING; only a strict final/publish gate collects
completion evidence.

Completion coverage comes ONLY from `--evidence FILE`: the structured GitHub Actions facts read by
`release-artifacts.sh pin-evidence` (workflow id/path, repo, run id, run attempt, exact head SHA,
all jobs and key build/race/consumer steps), re-checked here against source-lock.json at the run's
commit. The default strict mode binds that evidence to the checked-out HEAD; `--at SHA` reads the
lock/record/manifest/workflows from SHA and requires the evidence run at that exact candidate. A
successful `Maintenance ledger`, `Upstream merge guard` or single-platform producer run is never
completion coverage; neither is a legacy `Verify` row in `release/pin-runs.json`.

`release/pin-runs.json` parent_runs remain valid AUDIT/static-consistency data: missing/malformed
fields, wrong repo/workflow/URL/SHA, unreachable commits, duplicate ids, lock projections,
observations and declared gaps are still checked and contradictions still fail. But a matching
legacy row (even workflow `Verify`, conclusion success) never enters `covering_runs`; it is
reported in `record_claims` with `accepted_as_coverage: false`. Strict with no --evidence therefore
rejects even a fully green historical record. There is no historical exemption. No
self-referential pin-runs.json evidence commit is needed: the collector reads a completed run's
real facts from GitHub, and the live collector (not this offline script) sees a later failing
run/attempt for an already-green exact SHA.

`--update-observations REPORT` is the one preparation-time record update: when release-freeze has
just lifted a behind pin, the fresh report's resolved tip replaces that repository's stale
observed_tips row. It never changes parent_runs/evidence, never rewrites an observation whose pin
did not move, and is a no-op for an idempotent re-run.

Exit status: 0 pass (strict or preflight pending), 1 a claim is contradicted or strict coverage is
absent, 2 input or environment error.
"""

import argparse
import datetime
import hashlib
import json
import os
import re
import subprocess
import sys

LOCK_PATH = "release/source-lock.json"
RUNS_PATH = "release/pin-runs.json"
MANIFEST_PATH = "release/dependencies.json"

REL_IDENTICAL = "identical"
REL_BEHIND = "behind"
REL_AHEAD = "ahead"
REL_DIVERGED = "diverged"
REL_MISSING = "missing"
REL_NOT_COMPARED = "not-compared"
RELATIONS = (REL_IDENTICAL, REL_BEHIND, REL_AHEAD, REL_DIVERGED, REL_MISSING, REL_NOT_COMPARED)

POLICIES = ("update", "controlled", "report")

# Only a completed success is evidence. `cancelled` is the interesting one: the parent repository
# cancels superseded runs on the same ref, so a cancelled run is not a failure of the pins - it is
# not evidence at all, and the record has to name a run that completed.
COVERING_CONCLUSION = "success"

# The one workflow that proves the WHOLE pin set was compiled and tested. Other workflows are real
# evidence for their own scope, but a Maintenance ledger or Upstream merge guard success cannot
# stand in for the build/race/consumer gate. Historical records name the workflow by its display
# name; accept the path as well for records written from API facts.
VERIFY_WORKFLOW_PATH = ".github/workflows/verify.yml"
VERIFY_WORKFLOW_NAMES = ("Verify", "verify.yml", VERIFY_WORKFLOW_PATH)

PIN_EVIDENCE_SCHEMA = 1
PIN_EVIDENCE_KIND = "pin-run-evidence"

# The full-pin-set claim in Verify rests on these jobs and steps actually having run. The set is
# deliberately small and load-bearing: both build profiles, the pinned-assumption tests, a real
# consumer test and the race leg. `test-check-pin-runs.py` reads verify.yml and must fail if this
# list drifts from the workflow (for example after a rename or an `if:` is put on a key step).
PIN_COVERAGE_JOBS = {
    "verify": (
        "pinned-upstream assumptions",
        "untagged build of every package",
        "tagged build of every package",
        "the naive transport under its own tag, and the pinned codec's own tests",
    ),
    "race checks": (
        "race on the fork's own data paths",
    ),
}


class InputError(Exception):
    """The record or the tree cannot be read: exit status 2."""


def say(message=""):
    print(message, flush=True)


def git(repo, *args):
    return subprocess.run(["git", "-C", repo] + list(args), capture_output=True, text=True,
                          encoding="utf-8", errors="replace")


def load_json(path, what):
    try:
        with open(path, "r", encoding="utf-8") as handle:
            return json.load(handle)
    except FileNotFoundError:
        raise InputError("%s is missing: %s" % (what, path))
    except ValueError as error:
        raise InputError("%s is not valid JSON (%s): %s" % (what, error, path))


def load_json_at(repo, sha, path, what):
    """Read a JSON input from a commit, the same way lock_at_commit reads the lock."""
    relative = str(path).replace("\\", "/")
    result = git(repo, "show", "%s:%s" % (sha, relative))
    if result.returncode != 0:
        raise InputError("%s is missing at %s: %s" % (what, sha[:12], relative))
    try:
        return json.loads(result.stdout)
    except ValueError as error:
        raise InputError("%s at %s is not valid JSON (%s): %s"
                         % (what, sha[:12], error, relative))


def positive_int(value):
    """True only for a real positive integer (bool is an int subclass in Python)."""
    return isinstance(value, int) and not isinstance(value, bool) and value > 0


def repository_from_url(url):
    """Return OWNER/REPO from a GitHub repository/run URL, or None when the shape is not one."""
    if not isinstance(url, str):
        return None
    text = url.strip()
    match = re.match(r"^https?://(?:www\.)?[^/]+/([^/]+/[^/]+?)(?:\.git)?/?$", text)
    if match:
        return match.group(1)
    match = re.match(r"^(?:ssh://)?git@[^:]+:([^/]+/[^/]+?)(?:\.git)?/?$", text)
    if match:
        return match.group(1)
    return None


def repository_from_origin(repo):
    """Infer OWNER/REPO from origin when --repository was not passed. None is not a guess."""
    result = git(repo, "remote", "get-url", "origin")
    if result.returncode != 0:
        return None
    return repository_from_url(result.stdout.strip())


def run_url_problem(where, entry, expected_repo, attempt):
    """Check the recorded GitHub run URL against repo/run id/attempt; return text or None."""
    url = entry.get("url")
    if not isinstance(url, str) or not url:
        return "%s: no url, so the repository and run identity cannot be checked" % where
    match = re.match(
        r"^https://github\.com/([^/]+/[^/]+)/actions/runs/(\d+)(?:/attempts/(\d+))?/?$", url)
    if match is None:
        return "%s: url %r is not a GitHub Actions run URL for one repository and run" % (where, url)
    url_repo, url_run, url_attempt = match.groups()
    if entry.get("repo") != url_repo:
        return "%s: repo is %r but its run URL names %r" % (where, entry.get("repo"), url_repo)
    if expected_repo is not None and url_repo != expected_repo:
        return "%s: the run is from repository %r, not this repository %r" % (
            where, url_repo, expected_repo)
    if str(entry.get("run_id")) != url_run:
        return "%s: run_id is %r but its URL names run %s" % (
            where, entry.get("run_id"), url_run)
    if url_attempt is not None:
        if attempt is None:
            return "%s: its URL names attempt %s but the record carries no run_attempt" % (
                where, url_attempt)
        if str(attempt) != url_attempt:
            return "%s: run_attempt is %r but its URL names attempt %s" % (
                where, attempt, url_attempt)
    return None


# ------------------------------------------------------------------------------------------------
# The pin projection: the part of the lock that names a source
# ------------------------------------------------------------------------------------------------

def projection(lock):
    """Return the pin-bearing part of a lock, canonically ordered.

    Deliberately excludes `release_version` and `schema`: bumping the version does not change which
    sources are built, and a run that exercised these pins still covers them. Everything that names
    a source IS included, including the cronet-native aggregate.
    """
    go = sorted(({"module": row.get("module"), "pinned": row.get("pinned"),
                  "version": row.get("version")} for row in lock.get("go_modules", [])),
                key=lambda row: row["module"] or "")
    native = lock.get("cronet_native") or {}
    clients = sorted(({"path": row.get("path"), "pinned": row.get("pinned")}
                      for row in lock.get("clients", [])), key=lambda row: row["path"] or "")
    nested = sorted(({"parent": row.get("parent"), "path": row.get("path"),
                      "pinned": row.get("pinned")} for row in lock.get("nested", [])),
                    key=lambda row: (row["parent"] or "", row["path"] or ""))
    shas = sorted(native.get("shas") or [])
    return {
        "go_modules": go,
        # module_shas belongs in the projection: a reduced-generation lock can keep the same
        # unordered SHA set while assigning one module to another already-recorded generation.
        # Without the exact module->SHA map, that swap would leave the digest unchanged and an
        # old run would wrongly keep covering the changed pin set.
        "cronet_native": {"modules": native.get("modules"),
                          "shas": shas,
                          # Only a mixed generation needs its per-module map in the digest. A
                          # single-generation lock may predate module_shas; omitting the
                          # all-equal map keeps that legacy lock's projection equal to the new
                          # lock describing the same single generation (Codex recheck
                          # compatibility follow-up). Mixed-generation locks still carry the
                          # exact map, so swapping two recorded SHAs changes the digest.
                          "module_shas": (dict(sorted((native.get("module_shas") or {}).items()))
                                          if len(shas) > 1 else {})},
        "clients": clients,
        "nested": nested,
    }


def digest(proj):
    text = json.dumps(proj, sort_keys=True, separators=(",", ":"), ensure_ascii=True)
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def same_revision(left, right):
    """Are these the same revision? The lock records 12-character SHAs, observations 40.

    Comparing the strings directly would report "4abfaed41727 != 4abfaed41727e43d..." and turn
    every correct record into a failure; comparing only the shorter one's length is the honest
    reading of "one names the other". A prefix of seven characters is the shortest Git allows, and
    a mismatch of length is still a mismatch.
    """
    if not left or not right:
        return False
    left, right = str(left).lower(), str(right).lower()
    short, long_ = (left, right) if len(left) <= len(right) else (right, left)
    return len(short) >= 7 and long_.startswith(short)


def lock_at_commit(repo, sha):
    """Read release/source-lock.json out of a commit, not out of the working tree."""
    result = git(repo, "show", "%s:%s" % (sha, LOCK_PATH))
    if result.returncode != 0:
        return None, result.stderr.strip() or "no %s at %s" % (LOCK_PATH, sha[:12])
    try:
        return json.loads(result.stdout), ""
    except ValueError as error:
        return None, "the lock at %s is not valid JSON: %s" % (sha[:12], error)


# ------------------------------------------------------------------------------------------------
# Pin identities, so a gap or an observation can name one thing
# ------------------------------------------------------------------------------------------------

def native_id(manifest):
    prefix = (manifest.get("cronet_native") or {}).get("module_prefix")
    return "native:%s*" % (prefix or "cronet-go/lib/")


def pin_ids(lock, manifest):
    ids = ["module:%s" % row.get("module") for row in lock.get("go_modules", [])]
    if (lock.get("cronet_native") or {}).get("modules"):
        ids.append(native_id(manifest))
    ids += ["client:%s" % row.get("path") for row in lock.get("clients", [])]
    ids += ["nested:%s:%s" % (row.get("parent"), row.get("path"))
            for row in lock.get("nested", [])]
    return ids


def pin_sha(lock, pin, manifest):
    """The pinned SHA a pin identity names.

    A single-generation cronet-native aggregate has one SHA. A mixed-generation reduced consumer
    set has no single representative SHA: report the actual recorded mapping (SHA x module count)
    instead of arbitrarily picking shas[0].
    """
    for row in lock.get("go_modules", []):
        if "module:%s" % row.get("module") == pin:
            return row.get("pinned")
    if pin == native_id(manifest):
        native = lock.get("cronet_native") or {}
        shas = native.get("shas") or []
        if len(shas) <= 1:
            return shas[0] if shas else None
        counts = {}
        for sha in (native.get("module_shas") or {}).values():
            counts[sha] = counts.get(sha, 0) + 1
        if counts:
            return "mixed(" + ",".join("%s x%d" % (sha, counts[sha]) for sha in sorted(counts)) + ")"
        return "mixed(" + ",".join(sorted(shas)) + ")"
    for row in lock.get("clients", []):
        if "client:%s" % row.get("path") == pin:
            return row.get("pinned")
    for row in lock.get("nested", []):
        if "nested:%s:%s" % (row.get("parent"), row.get("path")) == pin:
            return row.get("pinned")
    return None


def required_repositories(lock, manifest):
    """Every repository this lock consumes, derived from the ONE statement of intent.

    The lock says where a pin lands (a module path, a gitlink), not which repository it came from;
    `release/dependencies.json` is the single mapping, so the repository set comes from there and a
    pin with no manifest entry is itself a defect.
    """
    repos = {}

    def add(slug, branch, policy, pin):
        entry = repos.setdefault(slug, {"branch": branch, "policy": policy, "pins": []})
        entry["pins"].append(pin)

    go_by_module = {row["module"]: row for row in manifest.get("go_modules", [])}
    for row in lock.get("go_modules", []):
        declared = go_by_module.get(row.get("module"))
        if declared is not None:
            add(declared["slug"], declared["branch"], declared["policy"],
                "module:%s" % row.get("module"))
    native = manifest.get("cronet_native") or {}
    if native.get("slug") and (lock.get("cronet_native") or {}).get("modules"):
        add(native["slug"], None, native.get("policy"), native_id(manifest))
    clients = {row["path"]: row for row in manifest.get("clients", [])}
    for row in lock.get("clients", []):
        declared = clients.get(row.get("path"))
        if declared is not None:
            add(declared["slug"], declared["branch"], declared["policy"],
                "client:%s" % row.get("path"))
    nested = {(row.get("parent"), row.get("path")): row for row in manifest.get("nested", [])}
    for row in lock.get("nested", []):
        declared = nested.get((row.get("parent"), row.get("path")))
        if declared is not None:
            add(declared["slug"], declared["branch"], declared["policy"],
                "nested:%s:%s" % (row.get("parent"), row.get("path")))
    return repos


def undeclared_pins(lock, manifest):
    """Pins the manifest does not describe; they cannot be observed or policy-checked."""
    declared = set()
    for slug, info in required_repositories(lock, manifest).items():
        del slug
        declared.update(info["pins"])
    return [pin for pin in pin_ids(lock, manifest) if pin not in declared]


# ------------------------------------------------------------------------------------------------
# Workflow facts: does the compensating job exist, and does it check the submodule out?
# ------------------------------------------------------------------------------------------------

def workflow_job(repo, workflow, job, at=None):
    """Return one job's text from a workflow file, or None if it is not there.

    Job ids sit at two spaces of indentation under `jobs:`; that is enough to isolate a job without
    a YAML parser, and this script keeps its zero third-party imports.
    """
    if at is not None:
        result = git(repo, "show", "%s:.github/workflows/%s" % (at, workflow))
        if result.returncode != 0:
            return None
        text = result.stdout
    else:
        path = os.path.join(repo, ".github", "workflows", workflow)
        if not os.path.exists(path):
            return None
        with open(path, "r", encoding="utf-8") as handle:
            text = handle.read()
    match = re.search(r"^  %s:\s*$" % re.escape(job), text, re.MULTILINE)
    if match is None:
        return None
    rest = text[match.end():]
    following = re.search(r"^  [A-Za-z0-9_-]+:\s*$", rest, re.MULTILINE)
    return rest[:following.start()] if following else rest


def checks_out_submodules(job_text):
    return bool(re.search(r"^\s+submodules:\s*recursive\s*$", job_text, re.MULTILINE))


# ------------------------------------------------------------------------------------------------
# Evaluation
# ------------------------------------------------------------------------------------------------

def evidence_coverage(repo, lock, manifest, evidence, expected_repo, current,
                      expected_sha, fetch_missing=False):
    """Judge one `release-artifacts.sh pin-evidence` document against the real run facts.

    The collector reads a real workflow run, its attempt, jobs and steps from the Actions API. This
    function does not trust a pre-computed digest in that file: it reads source-lock.json at the
    run's head_sha itself and re-derives the projection. Structural claims about the run (repo,
    workflow file, ids, attempt, status, conclusion, all jobs and the key build/race/consumer
    steps) are checked here as well, so a green run of another workflow, a skipped job, a failed
    attempt or a run at another pin set cannot become coverage.
    """
    problems = []
    notes = []
    fetched = []
    covering = []

    def bad(message):
        problems.append("pin evidence: " + message)

    if not isinstance(evidence, dict):
        return [], ["pin evidence: the document is not a JSON object"], [], []
    if evidence.get("schema") != PIN_EVIDENCE_SCHEMA:
        bad("schema is %r; expected %d" % (evidence.get("schema"), PIN_EVIDENCE_SCHEMA))
    if evidence.get("kind") != PIN_EVIDENCE_KIND:
        bad("kind is %r; expected %r" % (evidence.get("kind"), PIN_EVIDENCE_KIND))

    evidence_repo = evidence.get("repo")
    if not isinstance(evidence_repo, str) or evidence_repo.count("/") != 1:
        bad("repo is %r; expected one OWNER/REPO" % (evidence_repo,))
    elif expected_repo is None:
        bad("no expected repository was supplied (--repository), so this evidence's repo cannot "
            "be checked against the repository being released")
    elif evidence_repo != expected_repo:
        bad("is for repository %r, not %r" % (evidence_repo, expected_repo))

    if evidence.get("workflow") != VERIFY_WORKFLOW_PATH:
        bad("workflow is %r, not the source verification workflow %r"
            % (evidence.get("workflow"), VERIFY_WORKFLOW_PATH))
    for key in ("workflow_id", "run_id", "run_number", "run_attempt"):
        if not positive_int(evidence.get(key)):
            bad("%s is %r, not a positive integer" % (key, evidence.get(key)))
    if evidence.get("status") != "completed":
        bad("run status is %r; an in-flight or otherwise unfinished run is not evidence"
            % evidence.get("status"))
    if evidence.get("conclusion") != COVERING_CONCLUSION:
        bad("run conclusion is %r; only a completed success is evidence"
            % evidence.get("conclusion"))

    head_sha = evidence.get("head_sha")
    sha_ok = isinstance(head_sha, str) and re.match(r"^[0-9a-f]{40}$", head_sha) is not None
    if not sha_ok:
        bad("head_sha is %r, not a full 40-character commit id" % (head_sha,))
    elif expected_sha and head_sha != expected_sha:
        bad("run head_sha %s is not this candidate %s; final coverage must come from a "
            "completed Verify run at the candidate"
            % (head_sha[:12], expected_sha[:12]))

    html_url = evidence.get("html_url")
    run_id_for_url = evidence.get("run_id")
    if not isinstance(html_url, str) or (
            isinstance(evidence_repo, str) and not html_url.startswith(
                "https://github.com/%s/actions/runs/%s" % (evidence_repo, run_id_for_url))):
        bad("html_url %r is not the GitHub run URL for repository %r run %r"
            % (html_url, evidence_repo, run_id_for_url))

    # Every job in the run must be completed and successful, and the job objects must themselves
    # belong to this run attempt and SHA. A list with a missing/skipped job is not coverage.
    jobs = evidence.get("jobs")
    by_name = {}
    if not isinstance(jobs, list) or not jobs:
        bad("the run carries no jobs; a green workflow conclusion alone proves nothing")
    else:
        for index, job in enumerate(jobs):
            if not isinstance(job, dict):
                bad("job %d is not an object" % index)
                continue
            name = job.get("name")
            if not isinstance(name, str) or not name:
                bad("job %d has no name" % index)
                continue
            if name in by_name:
                bad("job %r appears twice; the job set is ambiguous" % name)
                continue
            by_name[name] = job
            where = "job %r" % name
            if job.get("run_id") != evidence.get("run_id"):
                bad("%s reports run_id %r, not %r"
                    % (where, job.get("run_id"), evidence.get("run_id")))
            if job.get("run_attempt") != evidence.get("run_attempt"):
                bad("%s reports run_attempt %r, not %r"
                    % (where, job.get("run_attempt"), evidence.get("run_attempt")))
            if job.get("head_sha") != head_sha:
                bad("%s reports head_sha %r, not %r" % (where, job.get("head_sha"), head_sha))
            if job.get("status") != "completed":
                bad("%s status is %r; a job that did not complete is not evidence"
                    % (where, job.get("status")))
            if job.get("conclusion") != COVERING_CONCLUSION:
                bad("%s conclusion is %r; every job in the coverage run must succeed"
                    % (where, job.get("conclusion")))
            if not positive_int(job.get("id")):
                bad("%s id is %r, not a positive integer" % (where, job.get("id")))
            steps = job.get("steps")
            if not isinstance(steps, list):
                bad("%s has no readable steps list" % where)
                continue
            for step in steps:
                if not isinstance(step, dict) or not isinstance(step.get("name"), str) \
                        or not step.get("name"):
                    bad("%s has an unnamed or malformed step" % where)
                    continue
                if step.get("status") != "completed" \
                        or step.get("conclusion") != COVERING_CONCLUSION:
                    bad("%s step %r is %s/%s; every step of a coverage job must complete "
                        "successfully (skipped and failed steps are not evidence)"
                        % (where, step.get("name"), step.get("status"), step.get("conclusion")))

    for job_name, required_steps in PIN_COVERAGE_JOBS.items():
        job = by_name.get(job_name)
        if job is None:
            bad("required job %r is missing from the completed run" % job_name)
            continue
        steps = job.get("steps")
        names = [step.get("name") for step in (steps if isinstance(steps, list) else [])
                 if isinstance(step, dict)]
        for step_name in required_steps:
            matches = [step for step in (steps if isinstance(steps, list) else [])
                       if isinstance(step, dict) and step.get("name") == step_name]
            if not matches:
                bad("required job %r did not execute the key step %r" % (job_name, step_name))
                continue
            for step in matches:
                if step.get("status") != "completed" \
                        or step.get("conclusion") != COVERING_CONCLUSION:
                    bad("required job %r step %r is %s/%s, not completed/success"
                        % (job_name, step_name, step.get("status"), step.get("conclusion")))

    if sha_ok:
        present = git(repo, "cat-file", "-e", "%s^{commit}" % head_sha).returncode == 0
        if not present:
            if fetch_missing:
                run = git(repo, "fetch", "--no-tags", "--depth=1", "origin", head_sha)
                if run.returncode == 0:
                    fetched.append(head_sha)
                    present = True
                else:
                    bad("the clone does not contain the evidence commit %s and fetching it "
                        "failed: %s" % (head_sha[:12],
                                         (run.stderr or "").strip()[:200]))
            else:
                bad("the clone does not contain the evidence commit %s, so its lock cannot be "
                    "re-read here" % head_sha[:12])
        if present:
            theirs, why = lock_at_commit(repo, head_sha)
            if theirs is None:
                bad(why)
            else:
                their_digest = digest(projection(theirs))
                if their_digest != current:
                    bad("completed Verify run %r at %s built pin set %s, but the current lock "
                        "projects to %s"
                        % (evidence.get("run_id"), head_sha[:12], their_digest[:12], current[:12]))
                elif not problems:
                    covering.append({
                        "repo": evidence_repo,
                        "workflow": "Verify",
                        "workflow_path": VERIFY_WORKFLOW_PATH,
                        "workflow_id": evidence.get("workflow_id"),
                        "run_id": evidence.get("run_id"),
                        "run_number": evidence.get("run_number"),
                        "run_attempt": evidence.get("run_attempt"),
                        "head_sha": head_sha,
                        "url": html_url,
                        "source": "github-actions-pin-evidence",
                    })
                    notes.append("pin evidence: completed successful Verify run %s attempt %s at "
                                 "%s covers pin set %s"
                                 % (evidence.get("run_id"), evidence.get("run_attempt"),
                                    head_sha[:12], current[:12]))

    return covering, problems, notes, fetched


def evaluate(repo, lock, record, manifest, fetch_missing=False, preflight=False,
             evidence=None, expected_repo=None, at=None):
    problems = []
    notes = []
    covering = []
    record_claims = []
    fetched = []

    proj = projection(lock)
    current = digest(proj)
    candidate = at or git(repo, "rev-parse", "HEAD").stdout.strip()

    # -- 1. legacy executed-run claims: AUDIT ONLY, never completion evidence -------------------
    # release/pin-runs.json was the old gate's input. It has no run-attempt/job/key-step facts and
    # can be edited by a normal commit, so a matching parent_run is a historical claim, not proof
    # for a final decision. Keep validating every claim (false identities/locks/observations still
    # fail), but do not append any of it to `covering`; coverage comes only from --evidence below.
    runs = record.get("parent_runs") or []
    if not runs:
        notes.append("no parent run is recorded in release/pin-runs.json")
    seen = set()
    for entry in runs:
        where = "parent run %s" % entry.get("run_id", "?")
        missing = [key for key in ("repo", "workflow", "run_id", "head_sha", "conclusion")
                   if entry.get(key) in (None, "")]
        if missing:
            problems.append("%s: missing %s" % (where, ", ".join(missing)))
            continue
        if not re.match(r"^[0-9a-f]{40}$", str(entry["head_sha"])):
            problems.append("%s: head_sha is not a full commit id (%r)" % (where, entry["head_sha"]))
            continue
        if entry["run_id"] in seen:
            problems.append("%s: recorded twice; one run is one piece of evidence" % where)
        seen.add(entry["run_id"])
        sha = entry["head_sha"]
        if git(repo, "cat-file", "-e", "%s^{commit}" % sha).returncode != 0:
            if fetch_missing:
                # A CI checkout is one commit deep. Fetching exactly the recorded commit (depth 1)
                # brings its tree, which is all this gate reads; a full-history clone would pay for
                # 6,000 commits to answer the same question.
                run = git(repo, "fetch", "--no-tags", "--depth=1", "origin", sha)
                if run.returncode == 0:
                    fetched.append(sha)
                else:
                    problems.append("%s: the clone does not contain %s and fetching it failed: %s"
                                    % (where, sha[:12], (run.stderr or "").strip()[:200]))
                    continue
            else:
                problems.append("%s: this clone does not contain %s, so the pins it ran against "
                                "cannot be re-read here; cite a run at a reachable commit (or run "
                                "with --fetch-missing in a one-commit CI checkout)"
                                % (where, sha[:12]))
                continue
        theirs, why = lock_at_commit(repo, sha)
        if theirs is None:
            problems.append("%s: %s" % (where, why))
            continue
        their_digest = digest(projection(theirs))
        if their_digest != current:
            notes.append("%s (%s at %s) ran against a different pin set (lock %s, now %s)"
                         % (where, entry["workflow"], sha[:12], their_digest[:12], current[:12]))
            continue
        record_claims.append({
            "workflow": entry["workflow"],
            "run_id": entry["run_id"],
            "run_attempt": entry.get("run_attempt"),
            "head_sha": sha,
            "repo": entry.get("repo"),
            "conclusion": entry.get("conclusion"),
            "workflow_is_verify": entry["workflow"] in VERIFY_WORKFLOW_NAMES,
            "accepted_as_coverage": False,
        })
        if entry["workflow"] not in VERIFY_WORKFLOW_NAMES:
            notes.append("%s (%s at %s) carries the current pin set, but it is not the Verify "
                         "source gate: its success proves only its own scope, not the whole pin "
                         "set compiled, tested and raced by Verify"
                         % (where, entry["workflow"], sha[:12]))
            continue
        attempt = entry.get("run_attempt")
        if attempt is not None and not positive_int(attempt):
            problems.append("%s: run_attempt is %r, not a positive integer" % (where, attempt))
            continue
        url_problem = run_url_problem(where, entry, expected_repo, attempt)
        if url_problem:
            problems.append(url_problem)
            continue
        if entry["conclusion"] != COVERING_CONCLUSION:
            problems.append("%s: conclusion is %r; only a completed success is evidence"
                            % (where, entry["conclusion"]))
            continue
        notes.append("%s (Verify at %s) is only a legacy release/pin-runs.json claim: it has no "
                     "verified run attempt, job or key-step facts here, so it is audit data and "
                     "does not cover the pin set for final acceptance"
                     % (where, sha[:12]))

    # -- 1a. completion evidence read from real Actions run/jobs/step facts ---------------------
    if evidence is not None:
        extra, evidence_problems, evidence_notes, extra_fetched = evidence_coverage(
            repo, lock, manifest, evidence, expected_repo, current,
            expected_sha=candidate, fetch_missing=fetch_missing)
        problems.extend(evidence_problems)
        notes.extend(evidence_notes)
        fetched.extend(extra_fetched)
        covering.extend(extra)

    if not covering:
        if not preflight:
            # Legacy parent_runs/Verify successes above are audit records only. A final decision
            # needs structured run/attempt/jobs/key-step facts for THIS candidate; no amount of
            # historical success text may silently become that evidence.
            problems.append(
                "no recorded run carries the current pin set as trusted completion evidence: "
                "release/pin-runs.json parent_runs are audit records only (they carry no "
                "verified run/attempt/jobs/key-step facts) and cannot cover a release. Collect "
                "the completed Verify run with release-artifacts.sh pin-evidence and pass its "
                "JSON with --evidence (final gates also pass --at <candidate> --repository "
                "<owner/repo>).")

    if fetched:
        notes.append("fetched %d recorded commit(s) at depth 1 to read their locks: %s"
                     % (len(fetched), ", ".join(sha[:12] for sha in fetched)))

    # -- 1b. optional per-client runs ----------------------------------------------------------
    child_runs = record.get("child_runs") or []
    for entry in child_runs:
        where = "child run %s" % entry.get("run_id", "?")
        missing = [key for key in ("repo", "workflow", "run_id", "head_sha", "conclusion", "pin")
                   if entry.get(key) in (None, "")]
        if missing:
            problems.append("%s: missing %s" % (where, ", ".join(missing)))
            continue
        expected = pin_sha(lock, entry["pin"], manifest)
        if expected is None:
            problems.append("%s: pin %r is not in the lock" % (where, entry["pin"]))
        elif entry["head_sha"] != expected:
            problems.append("%s: ran at %s but the lock pins %s at %s"
                            % (where, entry["head_sha"][:12], entry["pin"], expected[:12]))
        elif entry["conclusion"] != COVERING_CONCLUSION:
            problems.append("%s: conclusion is %r" % (where, entry["conclusion"]))

    # -- 2. branch-tip observations -------------------------------------------------------------
    tips = {}
    for row in record.get("observed_tips") or []:
        if row.get("repo") in tips:
            problems.append("observed_tips: %s is observed twice" % row.get("repo"))
        tips[row.get("repo")] = row
    for slug, info in sorted(required_repositories(lock, manifest).items()):
        row = tips.get(slug)
        if row is None:
            problems.append("%s: no branch tip is recorded, so the pin cannot be placed against "
                            "the branch this project tracks" % slug)
            continue
        relation = row.get("relation")
        if relation not in RELATIONS:
            problems.append("%s: relation %r is not one of %s"
                            % (slug, relation, ", ".join(RELATIONS)))
            continue
        # The tip is an OBSERVATION of a real commit, so it is held to the same standard as a
        # recorded run's head_sha. A short value is not a commit and a prefix comparison against
        # the 12-character pin cannot tell a real commit from a fabricated tail: before this
        # check, `identical` accepted one 38-character tip and one 40-character value whose last
        # 28 characters were invented behind the correct pin prefix.
        tip = row.get("tip")
        if tip in (None, ""):
            if relation != REL_NOT_COMPARED:
                problems.append("%s: no branch tip is recorded, so the %r claim names no commit"
                                % (slug, relation))
        elif not re.match(r"^[0-9a-f]{40}$", str(tip)):
            problems.append("%s: the observed tip is not a full 40-character commit id (%r)"
                            % (slug, tip))
        expected_pin = pin_sha(lock, info["pins"][0], manifest)
        if row.get("pin") and expected_pin and not same_revision(row["pin"], expected_pin):
            problems.append("%s: the observation is about pin %s but the lock now pins %s"
                            % (slug, row["pin"][:12], expected_pin[:12]))
        if relation == REL_IDENTICAL and row.get("pin") and row.get("tip"):
            if not same_revision(row["pin"], row["tip"]):
                problems.append("%s: recorded as identical but pin %s and tip %s differ"
                                % (slug, row["pin"][:12], row["tip"][:12]))
        if relation in (REL_DIVERGED, REL_MISSING):
            problems.append("%s: the fork is %s; a release must not proceed until a human has "
                            "resolved it in that repository" % (slug, relation))
        if relation == REL_BEHIND and info["policy"] == "update":
            notes.append("%s: the pin is behind its tracked branch; release preparation lifts it "
                         "with `release-freeze.py apply`, and the lift still has to pass the "
                         "build, ABI and module gates" % slug)
        if relation == REL_NOT_COMPARED and not row.get("reason"):
            problems.append("%s: recorded as not-compared without a reason" % slug)
    for pin in undeclared_pins(lock, manifest):
        problems.append("%s: the dependency manifest does not describe this pin, so no branch "
                        "observation and no policy can apply to it" % pin)

    # -- 3. pins this gate cannot read ---------------------------------------------------------
    gaps = {}
    for entry in record.get("not_covered") or []:
        pin = entry.get("pin")
        if not pin:
            problems.append("not_covered: an entry names no pin")
            continue
        if pin in gaps:
            problems.append("not_covered: %s is listed twice" % pin)
        gaps[pin] = entry
        if pin not in pin_ids(lock, manifest):
            problems.append("not_covered: %s is not a pin in the lock" % pin)
        if not entry.get("why"):
            problems.append("not_covered: %s states no reason" % pin)
        checked_by = entry.get("checked_by") or {}
        workflow, job = checked_by.get("workflow"), checked_by.get("job")
        if not workflow or not job:
            problems.append("not_covered: %s names no compensating workflow+job" % pin)
            continue
        job_text = workflow_job(repo, workflow, job, at=at)
        if job_text is None:
            problems.append("not_covered: %s points at %s:%s, which does not exist"
                            % (pin, workflow, job))
            continue
        if pin.startswith("nested:") and not checks_out_submodules(job_text):
            problems.append("not_covered: %s points at %s:%s, but that job does not check out "
                            "submodules, so it cannot read the nested gitlink either"
                            % (pin, workflow, job))

    pins = []
    for pin in pin_ids(lock, manifest):
        entry = {"pin": pin, "pin_sha": pin_sha(lock, pin, manifest),
                 "covered_by": [row["run_id"] for row in covering]}
        if pin in gaps:
            entry["gap"] = {"why": gaps[pin].get("why"),
                            "checked_by": gaps[pin].get("checked_by")}
        pins.append(entry)

    pending = None
    if preflight and not covering and not problems:
        repository = expected_repo or "<owner/repo>"
        command_sha = candidate or "<candidate-sha>"
        pending = {
            "pin_digest": current,
            "missing": "a trusted completed successful Verify run (all required jobs and key "
                       "steps) for this candidate, supplied as pin-evidence JSON; legacy "
                       "release/pin-runs.json parent_runs are audit-only",
            "workflow": VERIFY_WORKFLOW_PATH,
            "required_jobs": {name: list(steps)
                              for name, steps in PIN_COVERAGE_JOBS.items()},
            "candidate_sha": candidate,
            "next": ("after Verify finishes: scripts/ci/release-artifacts.sh pin-evidence "
                     "--repo %s --sha %s --out build/pin-evidence.json, then "
                     "scripts/ci/check-pin-runs.py --repo . --at %s --repository %s "
                     "--evidence build/pin-evidence.json"
                     % (repository, command_sha, command_sha, repository)),
        }

    status = "fail" if problems else ("pending" if pending is not None else "pass")
    return {
        "schema": 1,
        "mode": "preflight" if preflight else "strict",
        "status": status,
        "repository": expected_repo,
        "candidate_sha": candidate,
        "lock": LOCK_PATH,
        "lock_digest": current,
        "covering_runs": [{"workflow": row["workflow"], "run_id": row["run_id"],
                           "head_sha": row["head_sha"], "repo": row["repo"],
                           "run_attempt": row.get("run_attempt"),
                           "source": row.get("source")} for row in covering],
        "record_claims": record_claims,
        "pins": pins,
        "observations": [tips[slug] for slug in sorted(tips)],
        "pending": pending,
        "problems": problems,
        "notes": notes,
    }


def report_rows(result, lock, record, manifest):
    covering = result["covering_runs"]
    covered_by = ("run(s) %s" % ", ".join(str(row["run_id"]) for row in covering)
                  if covering else "NONE")
    gaps = {entry.get("pin"): entry for entry in record.get("not_covered") or []}
    rows = []
    for pin in pin_ids(lock, manifest):
        sha = pin_sha(lock, pin, manifest)
        if pin in gaps:
            entry = gaps[pin]
            checked_by = entry.get("checked_by") or {}
            coverage = "not read by this gate (%s); checked by %s:%s" % (
                entry.get("why", "?"), checked_by.get("workflow", "?"), checked_by.get("job", "?"))
        else:
            coverage = covered_by
        shown = (sha or "?")[:12] if not (sha or "").startswith("mixed(") else sha
        rows.append((pin, shown, coverage))
    return rows


def update_observations(record, lock, manifest, report, today=None):
    """Refresh observed_tips for repositories whose lock pin actually moved.

    A release preparation resolves every branch tip and may lift a behind pin to that tip. The
    lock then names the new pin, but release/pin-runs.json's observation still names the old pin;
    preflight would (correctly) reject that stale static record on the first Verify. This fold
    carries the fresh branch observation from release-freeze's own report into the record, ONLY
    for a repository whose canonical pin changed (or one with no row yet), so a run where nothing
    moved changes nothing and does not trigger metadata-only commits. Coverage claims, notes,
    observed_at of untouched rows, gaps and every other field are preserved.

    Returns (changed, summary rows).
    """
    if not isinstance(report, dict):
        raise InputError("the observation report is not a JSON object")
    by_slug = {}
    for section in ("go_modules", "clients", "nested"):
        rows = report.get(section)
        if rows is None:
            continue
        if not isinstance(rows, list):
            raise InputError("the observation report's %s is not a list" % section)
        for row in rows:
            if isinstance(row, dict) and row.get("slug"):
                by_slug.setdefault(row["slug"], []).append(row)

    day = today or datetime.date.today().isoformat()
    observed = record.get("observed_tips")
    if observed is None:
        observed = []
        record["observed_tips"] = observed
    if not isinstance(observed, list):
        raise InputError("release/pin-runs.json observed_tips is not a list")
    existing = {}
    for index, row in enumerate(observed):
        if isinstance(row, dict):
            existing[row.get("repo")] = index

    changed = False
    summary = []
    for slug, info in sorted(required_repositories(lock, manifest).items()):
        expected_pin = pin_sha(lock, info["pins"][0], manifest)
        if not expected_pin or expected_pin.startswith("mixed("):
            raise InputError("%s: cannot refresh an observation for a pin without one commit "
                             "(%r)" % (slug, expected_pin))
        candidates = [row for row in by_slug.get(slug, [])
                      if row.get("resolved")
                      and same_revision(row.get("pinned") or "", expected_pin)]
        if not candidates:
            raise InputError("%s: the observation report has no row at the lock's pin %s, so it "
                             "cannot refresh observed_tips (was the report built from this tree?)"
                             % (slug, expected_pin))
        seen = {(row.get("resolved"), row.get("relation")) for row in candidates}
        if len(seen) != 1:
            raise InputError("%s: the observation report disagrees with itself about the tip/"
                             "relation (%s)" % (slug, sorted(seen)))
        source = candidates[0]
        tip = source.get("resolved")
        relation = source.get("relation")
        if not re.match(r"^[0-9a-f]{40}$", str(tip or "")):
            raise InputError("%s: the resolved tip %r is not a full 40-character commit id"
                             % (slug, tip))
        if relation not in RELATIONS:
            raise InputError("%s: the report relation %r is not one of %s"
                             % (slug, relation, ", ".join(RELATIONS)))
        branch = info.get("branch") or source.get("branch")
        policy = info.get("policy") or source.get("policy")
        index = existing.get(slug)
        old = observed[index] if index is not None else None
        if isinstance(old, dict):
            # Pin did not move: leave the row (and its observed_at/note) byte-for-byte alone. A
            # stale row for an unchanged pin is a static error the verifier should report, not a
            # reason for preparation to churn metadata on every upstream branch move.
            if same_revision(old.get("pin") or "", expected_pin):
                continue
        new_row = {
            "repo": slug,
            "branch": branch,
            "tip": tip,
            "pin": expected_pin,
            "relation": relation,
            "policy": policy,
            "observed_at": day,
        }
        if isinstance(old, dict) and old.get("note"):
            # Keep the human observation note as history; it described an earlier observation
            # and is not a verified claim (the fields above are).
            new_row["note"] = old.get("note")
        if index is None:
            observed.append(new_row)
            existing[slug] = len(observed) - 1
        else:
            observed[index] = new_row
        changed = True
        summary.append("%s: %s -> %s (%s)" % (slug, (old or {}).get("pin", "?"), expected_pin,
                                              relation))
    return changed, summary


# -- the remote readback (NEW-E-02) --------------------------------------------
#
# `evaluate` judges the RECORD against ITSELF. It checks that a tip is a full 40-hex commit and that
# `identical` really means pin == tip - but "the branch tip" is a claim about a REMOTE, and a record
# cannot confirm its own claim. A tip that was copied correctly on the day and never refreshed is
# still internally consistent, which is the state this gate found: rows named tips that were commits
# behind, and nothing failed.
#
# So this comparison asks the remote. It is opt-in because it needs network and the push gate runs
# offline; when it runs, a recorded tip that is not the branch's current tip is a FAILURE, because the
# record would be stating something it never observed.
#
# `not-compared` rows are skipped: they declare, with a reason that `evaluate` already requires, that
# no tip was observed at all. Inventing one here would be worse than recording none.
def verify_remote_tips(record):
    problems = []
    for row in record.get("observed_tips") or []:
        if row.get("relation") == REL_NOT_COMPARED:
            continue
        slug = row.get("repo") or ""
        branch = row.get("branch") or ""
        tip = row.get("tip") or ""
        url = "https://github.com/%s" % slug
        completed = subprocess.run(["git", "ls-remote", "--heads", url, "refs/heads/%s" % branch],
                                   capture_output=True, text=True, encoding="utf-8")
        if completed.returncode != 0:
            tail = (completed.stderr or "").strip().splitlines()
            problems.append("%s: the remote readback failed, so the recorded tip is unverified: %s"
                            % (slug, tail[-1] if tail else "git ls-remote exited non-zero"))
            continue
        remote = ""
        for line in completed.stdout.splitlines():
            parts = line.split()
            if len(parts) == 2 and parts[1] == "refs/heads/%s" % branch:
                remote = parts[0]
        if not remote:
            problems.append("%s: refs/heads/%s does not exist on the remote, so no observed tip for "
                            "it can be right" % (slug, branch))
        elif remote != tip:
            problems.append("%s: the record says %s is the tip of %s, but the remote says %s; the "
                            "observation is stale and must be refreshed, not left in place"
                            % (slug, tip[:12], branch, remote[:12]))
    return problems


def main(argv):
    parser = argparse.ArgumentParser(prog="check-pin-runs.py",
                                     description="Bind the release pins to executed runs.")
    parser.add_argument("--repo", default=os.path.dirname(os.path.dirname(
        os.path.dirname(os.path.abspath(__file__)))), help="repository root")
    parser.add_argument("--lock", default=LOCK_PATH, help="the frozen source lock")
    parser.add_argument("--runs", default=RUNS_PATH, help="the recorded run evidence")
    parser.add_argument("--json", default="", help="write the report as JSON here")
    parser.add_argument("--fetch-missing", action="store_true",
                        help="fetch recorded commits this checkout lacks (depth 1) before judging")
    parser.add_argument("--verify-tips", action="store_true",
                        help="also compare each observed tip with its branch tip on the remote "
                             "(git ls-remote); needs network, so it is off by default")
    parser.add_argument("--preflight", action="store_true",
                        help="Verify preflight: allow a structured pending result when the current "
                             "candidate has no trusted Verify evidence; legacy parent_runs are "
                             "audit-only and all real record contradictions still fail")
    parser.add_argument("--evidence", default="",
                        help="trusted completion evidence (run/attempt/jobs/key steps) written by "
                             "release-artifacts.sh pin-evidence; strict requires this and binds "
                             "it to HEAD (or --at)")
    parser.add_argument("--repository", default="",
                        help="OWNER/REPO being judged; binds evidence and recorded run URLs to the "
                             "repository. Defaults to origin's URL when it can be read")
    parser.add_argument("--at", default="",
                        help="read lock/record/manifest/workflows from this commit and bind "
                             "strict evidence to this exact candidate (final acceptance)")
    parser.add_argument("--update-observations", default="", metavar="REPORT",
                        help="release-preparation helper: carry fresh resolved tips from "
                             "release-freeze.py's check --json report into observed_tips for "
                             "repositories whose lock pin actually moved, then exit")
    args = parser.parse_args(argv)

    repo = os.path.abspath(args.repo)
    if not os.path.exists(os.path.join(repo, ".git")):
        raise InputError("not a git worktree: %s" % repo)

    at = ""
    if args.at:
        resolved = git(repo, "rev-parse", "--verify", "%s^{commit}" % args.at)
        if resolved.returncode != 0:
            raise InputError("--at %s is not a commit in this clone" % args.at)
        at = resolved.stdout.strip()
        lock = load_json_at(repo, at, args.lock, "the source lock")
        record = load_json_at(repo, at, args.runs, "the run record")
        manifest = load_json_at(repo, at, MANIFEST_PATH, "the dependency manifest")
    else:
        lock = load_json(os.path.join(repo, args.lock), "the source lock")
        record = load_json(os.path.join(repo, args.runs), "the run record")
        manifest = load_json(os.path.join(repo, MANIFEST_PATH), "the dependency manifest")

    expected_repo = args.repository.strip() or repository_from_origin(repo)
    if args.repository.strip() and expected_repo.count("/") != 1:
        raise InputError("--repository %r is not one OWNER/REPO" % args.repository)
    evidence = None
    if args.evidence:
        evidence = load_json(os.path.join(repo, args.evidence), "the completed pin evidence")

    if args.update_observations:
        if args.at or args.evidence or args.preflight:
            raise InputError("--update-observations is a preparation-time record update; it "
                             "cannot be combined with --at, --evidence or --preflight")
        report = load_json(os.path.join(repo, args.update_observations),
                           "the release-freeze observation report")
        changed, summary = update_observations(record, lock, manifest, report)
        if changed:
            path = os.path.join(repo, args.runs)
            with open(path, "w", encoding="utf-8", newline="\n") as handle:
                json.dump(record, handle, indent=2)
                handle.write("\n")
            say("pin observations: refreshed %d moved pin(s) from the fresh release-freeze report"
                % len(summary))
            for line in summary:
                say("  %s" % line)
        else:
            say("pin observations: every observed_tip for a moved pin is already current; no "
                "record change")
        return 0

    result = evaluate(repo, lock, record, manifest, fetch_missing=args.fetch_missing,
                      preflight=args.preflight, evidence=evidence,
                      expected_repo=expected_repo, at=at or None)
    if args.verify_tips:
        tips = verify_remote_tips(record)
        if tips:
            result["problems"].extend(tips)
            result["status"] = "fail"

    say("pin -> executed-run binding")
    say("  mode    : %s%s" % (result["mode"],
                             " (a pending result is not a final pass)" if args.preflight else ""))
    say("  repo    : %s" % (expected_repo or "(unknown: pass --repository to bind evidence)"))
    say("  lock    : %s (release %s)" % (args.lock, lock.get("release_version") or "-"))
    say("  record  : %s (%d parent run(s), %d observed tip(s), %d declared gap(s))"
        % (args.runs, len(record.get("parent_runs") or []),
           len(record.get("observed_tips") or []), len(record.get("not_covered") or [])))
    say("  pins    : %d" % len(pin_ids(lock, manifest)))
    say()
    width = max([34] + [len(pin) for pin, _sha, _cov in report_rows(result, lock, record, manifest)])
    for pin, sha, coverage in report_rows(result, lock, record, manifest):
        say("  %-*s  %-12s  %s" % (width, pin, sha, coverage))
    if result["notes"]:
        say()
        for note in result["notes"]:
            say("NOTE: %s" % note)
    if args.json:
        path = os.path.join(repo, args.json)
        parent = os.path.dirname(path)
        if parent:
            os.makedirs(parent, exist_ok=True)
        with open(path, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(result, handle, indent=2, sort_keys=True)
            handle.write("\n")
        say()
        say("report: %s" % args.json)
    if result["problems"]:
        say()
        for problem in result["problems"]:
            say("FAIL: %s" % problem)
        say()
        say("FAILED: %d recorded claim(s) do not hold." % len(result["problems"]))
        return 1
    if result["status"] == "pending":
        pending = result["pending"] or {}
        say()
        say("PENDING: Verify preflight found no completed coverage for the current pin set.")
        say("  pin digest: %s" % pending.get("pin_digest"))
        say("  missing   : %s" % pending.get("missing"))
        say("  workflow  : %s" % pending.get("workflow"))
        say("  candidate : %s" % pending.get("candidate_sha"))
        say("  next      : %s" % pending.get("next"))
        say()
        say("PENDING: this is not a final acceptance/publish pass; the tests below this step "
            "still have to run against this candidate.")
        return 0
    say()
    say("%s: every pin in the lock is carried by an executed Verify run at the same pin set (%s)."
        % ("PASS" if not args.preflight else "PASS (preflight)",
           ", ".join(str(row["run_id"]) for row in result["covering_runs"])))
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main(sys.argv[1:]))
    except InputError as error:
        sys.stderr.write("ERROR: %s\n" % error)
        sys.exit(2)
