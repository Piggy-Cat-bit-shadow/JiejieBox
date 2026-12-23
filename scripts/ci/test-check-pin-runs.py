#!/usr/bin/env python3
"""Behavioural tests for scripts/ci/check-pin-runs.py.

Every case builds a throwaway repository with real `git`, a real source lock and a real run
record, then drives the gate through its CLI. The negatives are the point: a binding gate that
passes on a moved pin, on a cancelled run, on a run of a commit the clone does not have, on a
diverged fork, or on a compensating job that no longer checks the submodule out would be worse
than no gate at all, because it would turn prose about evidence into a green check.

Usage: scripts/ci/test-check-pin-runs.py
"""

import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile

HERE = os.path.dirname(os.path.abspath(__file__))
TOOL = os.path.join(HERE, "check-pin-runs.py")
PYTHON = sys.executable or "python3"

PASSED = 0
FAILED = 0

PIN_ONE = "1" * 40
PIN_NATIVE = "2" * 40
PIN_CLIENT = "3" * 40
PIN_NESTED = "4" * 40


def check(name, condition, detail=""):
    global PASSED, FAILED
    if condition:
        PASSED += 1
        print("PASS  %s" % name)
    else:
        FAILED += 1
        print("FAIL  %s%s" % (name, (": " + detail) if detail else ""))
    return condition


def sh(args, cwd):
    result = subprocess.run(args, cwd=cwd, capture_output=True, text=True)
    if result.returncode != 0:
        raise RuntimeError("command failed (%d): %s\nstdout: %s\nstderr: %s"
                           % (result.returncode, " ".join(args),
                              result.stdout.strip(), result.stderr.strip()))
    return result


def force_rmtree(path):
    if not os.path.exists(path):
        return
    if os.name == "nt":
        for base, _dirs, files in os.walk(path):
            for name in files:
                try:
                    os.chmod(os.path.join(base, name), stat.S_IWRITE)
                except OSError:
                    pass
    shutil.rmtree(path, ignore_errors=True)


def manifest():
    return {
        "schema": 1,
        "go_modules": [
            {"module": "example.com/one", "slug": "owner/one", "branch": "main",
             "policy": "update"},
        ],
        "cronet_native": {"module_prefix": "example.com/native/", "slug": "owner/native",
                          "expected_modules": 2, "policy": "controlled"},
        "clients": [
            {"path": "clients/app", "slug": "owner/app", "branch": "main", "policy": "update"},
        ],
        "nested": [
            {"parent": "clients/app", "path": "dashboard", "slug": "owner/dash",
             "branch": "main", "policy": "report"},
        ],
    }


def lock(client_pin=PIN_CLIENT):
    return {
        "schema": 1,
        "release_version": "9.9.9",
        "go_modules": [
            {"module": "example.com/one", "pinned": PIN_ONE, "target": "github.com/owner/one",
             "version": "v0.0.0-20260101000000-" + PIN_ONE},
        ],
        "cronet_native": {"modules": 2, "policy": "controlled", "shas": [PIN_NATIVE]},
        "clients": [{"path": "clients/app", "pinned": client_pin}],
        "nested": [{"parent": "clients/app", "path": "dashboard", "pinned": PIN_NESTED}],
    }


def observed_tips(dash_relation="behind"):
    return [
        {"repo": "owner/one", "branch": "main", "tip": PIN_ONE, "pin": PIN_ONE,
         "relation": "identical", "policy": "update", "observed_at": "2026-11-12"},
        {"repo": "owner/native", "branch": None, "tip": PIN_NATIVE, "pin": PIN_NATIVE,
         "relation": "identical", "policy": "controlled", "observed_at": "2026-11-12"},
        {"repo": "owner/app", "branch": "main", "tip": PIN_CLIENT, "pin": PIN_CLIENT,
         "relation": "identical", "policy": "update", "observed_at": "2026-11-12"},
        {"repo": "owner/dash", "branch": "main", "tip": "5" * 40, "pin": PIN_NESTED,
         "relation": dash_relation, "policy": "report", "observed_at": "2026-11-12"},
    ]


def observation_report(client_pin=PIN_CLIENT):
    """The shape of `release-freeze.py check --json` for the fixture (post-apply pins)."""
    return {
        "go_modules": [
            {"module": "example.com/one", "slug": "owner/one", "branch": "main",
             "policy": "update", "pinned": PIN_ONE, "resolved": PIN_ONE,
             "relation": "identical"},
            {"module": "example.com/native/lib/one", "slug": "owner/native", "branch": None,
             "policy": "controlled", "pinned": PIN_NATIVE, "resolved": PIN_NATIVE,
             "relation": "identical"},
        ],
        "clients": [
            {"path": "clients/app", "slug": "owner/app", "branch": "main", "policy": "update",
             "pinned": client_pin, "resolved": client_pin, "relation": "identical"},
        ],
        "nested": [
            {"parent": "clients/app", "path": "dashboard", "slug": "owner/dash",
             "branch": "main", "policy": "report", "pinned": PIN_NESTED,
             "resolved": PIN_NESTED, "relation": "identical"},
        ],
    }


WORKFLOW_SUBMODULES = """name: Kernel release
on:
  workflow_dispatch:
jobs:
  freeze:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          submodules: recursive
  verify:
    runs-on: ubuntu-latest
    steps:
      - run: echo verify
"""

WORKFLOW_NO_SUBMODULES = """name: Kernel release
on:
  workflow_dispatch:
jobs:
  freeze:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
  verify:
    runs-on: ubuntu-latest
    steps:
      - run: echo verify
"""


class Fixture:
    def __init__(self, workflow=WORKFLOW_SUBMODULES):
        self.dir = tempfile.mkdtemp(prefix="pinruns-")
        self.repo = os.path.join(self.dir, "repo")
        os.makedirs(os.path.join(self.repo, "release"))
        os.makedirs(os.path.join(self.repo, ".github", "workflows"))
        self._write("release/dependencies.json", manifest())
        self._write("release/source-lock.json", lock())
        self._write(".github/workflows/kernel-release.yml", workflow, json_file=False)
        self._write("README.md", "fixture\n", json_file=False)
        sh(["git", "init", "-q", "-b", "testing"], self.repo)
        self.commit("initial")

    def _write(self, relative, data, json_file=True):
        path = os.path.join(self.repo, relative)
        os.makedirs(os.path.dirname(path) or ".", exist_ok=True)
        text = json.dumps(data, indent=2, sort_keys=True) + "\n" if json_file else data
        with open(path, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(text)

    def commit(self, message):
        sh(["git", "add", "-A"], self.repo)
        sh(["git", "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid",
            "commit", "-q", "-m", message], self.repo)
        return sh(["git", "rev-parse", "HEAD"], self.repo).stdout.strip()

    def write_runs(self, runs, tips=None, gaps=None):
        self._write("release/pin-runs.json", {
            "schema": 1,
            "recorded_at": "2026-11-12",
            "parent_runs": runs,
            "child_runs": [],
            "observed_tips": observed_tips() if tips is None else tips,
            "not_covered": gaps if gaps is not None else [
                {"pin": "nested:clients/app:dashboard",
                 "why": "the push gate checks out no submodules",
                 "checked_by": {"workflow": "kernel-release.yml", "job": "freeze"}},
            ],
        })

    def run(self, *args, expect=0):
        result = subprocess.run([PYTHON, TOOL, "--repo", self.repo] + list(args),
                                capture_output=True, text=True)
        if expect is not None and result.returncode != expect:
            print("      command: %s" % " ".join(args))
            print("      exit   : %d (expected %d)" % (result.returncode, expect))
            print("      stdout : %s" % result.stdout.strip()[:3000])
            print("      stderr : %s" % result.stderr.strip()[:1500])
        return result

    def head(self):
        return sh(["git", "rev-parse", "HEAD"], self.repo).stdout.strip()

    def compare_path(self):
        return os.path.join(self.repo, "build", "pin-runs.json")

    def cleanup(self):
        force_rmtree(self.dir)


def parent_run(sha, run_id=1, conclusion="success", workflow="Verify"):
    return {"repo": "owner/kernel", "workflow": workflow, "run_id": run_id, "head_sha": sha,
            "event": "push", "conclusion": conclusion,
            "url": "https://github.com/owner/kernel/actions/runs/%d" % run_id}


def load_tool():
    import importlib.util

    spec = importlib.util.spec_from_file_location("check_pin_runs_under_test", TOOL)
    tool = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(tool)
    return tool


def evidence_document(sha, run_id=9001, attempt=1, repo="owner/kernel"):
    """A completed Verify completion-evidence document with every key job and step present."""
    jobs = []
    for index, (job_name, required_steps) in enumerate(load_tool().PIN_COVERAGE_JOBS.items(), 1):
        jobs.append({
            "id": 7000 + index,
            "name": job_name,
            "status": "completed",
            "conclusion": "success",
            "run_id": run_id,
            "run_attempt": attempt,
            "head_sha": sha,
            "steps": [{"name": name, "status": "completed", "conclusion": "success"}
                      for name in required_steps],
        })
    return {
        "schema": 1,
        "kind": "pin-run-evidence",
        "repo": repo,
        "workflow": ".github/workflows/verify.yml",
        "workflow_id": 404,
        "run_id": run_id,
        "run_number": 30,
        "run_attempt": attempt,
        "status": "completed",
        "conclusion": "success",
        "head_sha": sha,
        "html_url": "https://github.com/%s/actions/runs/%s" % (repo, run_id),
        "jobs": jobs,
    }


def case_shallow_checkout_fetches_only_the_recorded_commit():
    """A one-commit Verify checkout still validates recorded lock claims, then reports PENDING."""
    fixture = Fixture()
    try:
        sha = fixture.head()
        fixture.write_runs([parent_run(sha, 31)])
        fixture.commit("record the run")
        shallow = os.path.join(fixture.dir, "shallow")
        sh(["git", "clone", "-q", "--depth", "1", "file:///" + fixture.repo.replace(os.sep, "/"),
            shallow], fixture.dir)
        result = subprocess.run([PYTHON, TOOL, "--repo", shallow], capture_output=True, text=True,
                                encoding="utf-8", errors="replace")
        # The recorded run commit is one commit behind the recorder, so the depth-1 clone lacks it.
        check("shallow: without --fetch-missing a missing run commit fails closed",
              result.returncode == 1 and "does not contain" in result.stdout,
              "returncode=%d %s" % (result.returncode, result.stdout[-500:]))
        result = subprocess.run([PYTHON, TOOL, "--repo", shallow, "--preflight",
                                 "--fetch-missing", "--repository", "owner/kernel"],
                                capture_output=True, text=True, encoding="utf-8", errors="replace")
        check("shallow: --fetch-missing fetches the recorded commit, then preflight is PENDING",
              result.returncode == 0 and "fetched 1 recorded commit" in result.stdout
              and "PENDING" in result.stdout,
              "returncode=%d %s" % (result.returncode, result.stdout[-600:]))
    finally:
        fixture.cleanup()


def case_covered_pin_set_passes():
    fixture = Fixture()
    try:
        candidate = fixture.head()
        fixture.write_runs([parent_run(candidate, 11)])
        fixture._write("build/pin-evidence.json",
                       evidence_document(candidate, run_id=9001, attempt=1))
        result = fixture.run("--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json",
                             "--json", "build/pin-runs.json", expect=0)
        check("covered: trusted run facts at the candidate pass strict", "PASS" in result.stdout,
              result.stdout[-400:])
        with open(fixture.compare_path(), "r", encoding="utf-8") as handle:
            report = json.load(handle)
        check("covered: the report names every pin and its trusted run",
              len(report["pins"]) == 4
              and all(row["covered_by"] == [9001] for row in report["pins"]),
              json.dumps(report["pins"]))
        check("covered: a matching legacy Verify row stays audit-only",
              report["record_claims"]
              and report["record_claims"][0]["run_id"] == 11
              and report["record_claims"][0]["workflow_is_verify"] is True
              and report["record_claims"][0]["accepted_as_coverage"] is False,
              json.dumps(report.get("record_claims")))
        check("covered: the declared gap is carried into the report",
              report["pins"][3].get("gap", {}).get("checked_by", {}).get("job") == "freeze",
              json.dumps(report["pins"][3]))
    finally:
        fixture.cleanup()


def case_legacy_parent_run_is_audit_only():
    """A matching, exact-candidate Verify parent_run is history, not trusted completion evidence."""
    fixture = Fixture()
    try:
        first = fixture.head()
        fixture.write_runs([parent_run(first, 77)])
        candidate = fixture.commit("candidate carrying the legacy Verify claim")
        result = fixture.run("--repository", "owner/kernel",
                             "--json", "build/legacy-strict.json", expect=1)
        check("legacy: a same-pin Verify parent_run is still not strict coverage",
              "as trusted completion evidence" in result.stdout
              and "parent_runs are audit records only" in result.stdout
              and "PASS:" not in result.stdout, result.stdout[-600:])
        with open(os.path.join(fixture.repo, "build", "legacy-strict.json"),
                  "r", encoding="utf-8") as handle:
            report = json.load(handle)
        check("legacy: the report keeps the claim for audit but never as covering_runs",
              report["status"] == "fail" and report["covering_runs"] == []
              and report["pending"] is None
              and len(report["record_claims"]) == 1
              and report["record_claims"][0]["run_id"] == 77
              and report["record_claims"][0]["workflow_is_verify"] is True
              and report["record_claims"][0]["accepted_as_coverage"] is False
              and all(pin["covered_by"] == [] for pin in report["pins"]),
              json.dumps({"covering": report["covering_runs"],
                          "claims": report["record_claims"]}))

        result = fixture.run("--preflight", "--repository", "owner/kernel",
                             "--json", "build/legacy-preflight.json", expect=0)
        with open(os.path.join(fixture.repo, "build", "legacy-preflight.json"),
                  "r", encoding="utf-8") as handle:
            preflight = json.load(handle)
        check("legacy: preflight with only a historical Verify row is PENDING, not PASS",
              "PENDING" in result.stdout and preflight["status"] == "pending"
              and preflight["covering_runs"] == []
              and len(preflight["record_claims"]) == 1,
              result.stdout[-500:])

        result = fixture.run("--at", candidate, "--repository", "owner/kernel",
                             "--json", "build/legacy-at.json", expect=1)
        check("legacy: --at exact SHA does not exempt a legacy parent_run from the evidence rule",
              "as trusted completion evidence" in result.stdout,
              result.stdout[-500:])

        fixture._write("build/pin-evidence.json",
                       evidence_document(candidate, run_id=9001, attempt=1))
        result = fixture.run("--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json",
                             "--json", "build/legacy-evidence.json", expect=0)
        with open(os.path.join(fixture.repo, "build", "legacy-evidence.json"),
                  "r", encoding="utf-8") as handle:
            final = json.load(handle)
        # Default strict binds the evidence to the checked-out HEAD; a real evidence file turns the
        # same candidate green while the legacy claim stays audit-only.
        check("legacy: real evidence makes the exact candidate pass and the record stays audit",
              "PASS:" in result.stdout and final["status"] == "pass"
              and [row["run_id"] for row in final["covering_runs"]] == [9001]
              and len(final["record_claims"]) == 1
              and final["record_claims"][0]["accepted_as_coverage"] is False,
              json.dumps({"covering": final["covering_runs"],
                          "claims": final["record_claims"]}))
    finally:
        fixture.cleanup()


def case_tip_shape_controls():
    """The observed tip must be a full 40-character commit id: positive and negative controls.

    The rule exists because a prefix comparison against a 12-character pin cannot tell a real commit
    from a fabricated tail, and one 38-character tip passed as `identical` before it. The fixtures
    were migrated to 40 characters, but that only proves the HAPPY path keeps its shape; without a
    truncated case, relaxing the rule back to a prefix would not turn this suite red. The positive
    half is the same record with a legal tip, so a rejection cannot be blamed on the fixture.
    """
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run(fixture.head(), 41)])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=0)
        check("tip shape: a full 40-hex tip passes static preflight (PENDING, not PASS)",
              "PENDING" in result.stdout and "PASS:" not in result.stdout,
              result.stdout[-400:])

        tips = observed_tips()
        tips[1] = dict(tips[1], tip=PIN_NATIVE[:38])
        fixture.write_runs([parent_run(fixture.head(), 42)], tips=tips)
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("tip shape: a truncated 38-hex tip fails",
              "the observed tip is not a full 40-character commit id" in result.stdout,
              result.stdout[-500:])

        tips = observed_tips()
        tips[1] = dict(tips[1], tip=PIN_NATIVE + "0")
        fixture.write_runs([parent_run(fixture.head(), 43)], tips=tips)
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("tip shape: a 41-character tip fails",
              "the observed tip is not a full 40-character commit id" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_moved_pin_without_a_run_fails():
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run(fixture.head(), 12)])
        moved = lock(client_pin="6" * 40)
        fixture._write("release/source-lock.json", moved)
        fixture.commit("move a client pin without a run")
        result = fixture.run(expect=1)
        check("moved-pin: a pin moved with no new run fails closed",
              "no recorded run carries the current pin set" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_cancelled_run_is_not_evidence():
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run(fixture.head(), 13, conclusion="cancelled")])
        result = fixture.run(expect=1)
        check("cancelled: a cancelled run is not a pass",
              "cancelled" in result.stdout and "FAILED" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_unreachable_run_commit_fails():
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run("f" * 40, 14)])
        result = fixture.run(expect=1)
        check("unreachable: a run commit the clone does not contain fails",
              "does not contain" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_duplicate_run_id_fails():
    fixture = Fixture()
    try:
        sha = fixture.head()
        fixture.write_runs([parent_run(sha, 15), parent_run(sha, 15, workflow="Mobile")])
        result = fixture.run(expect=1)
        check("duplicate: one run cannot be cited twice",
              "recorded twice" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_diverged_fork_fails():
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run(fixture.head(), 16)],
                           tips=observed_tips(dash_relation="diverged"))
        result = fixture.run(expect=1)
        check("diverged: a diverged fork stops the gate",
              "diverged" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_missing_observation_fails():
    fixture = Fixture()
    try:
        tips = [row for row in observed_tips() if row["repo"] != "owner/one"]
        fixture.write_runs([parent_run(fixture.head(), 17)], tips=tips)
        result = fixture.run(expect=1)
        check("observation: a repository with no recorded tip fails",
              "owner/one" in result.stdout and "no branch tip is recorded" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_identical_claim_that_disagrees_fails():
    fixture = Fixture()
    try:
        tips = observed_tips()
        tips[0] = dict(tips[0], tip="7" * 40, relation="identical")
        fixture.write_runs([parent_run(fixture.head(), 18)], tips=tips)
        result = fixture.run(expect=1)
        check("identical: pin != tip under a claimed identical fails",
              "identical" in result.stdout and "differ" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_gap_points_at_a_job_that_cannot_read_it():
    fixture = Fixture(workflow=WORKFLOW_NO_SUBMODULES)
    try:
        fixture.write_runs([parent_run(fixture.head(), 19)])
        result = fixture.run(expect=1)
        check("gap: a compensating job without submodules fails",
              "does not check out" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_gap_points_at_a_job_that_does_not_exist():
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run(fixture.head(), 20)], gaps=[
            {"pin": "nested:clients/app:dashboard", "why": "not read here",
             "checked_by": {"workflow": "kernel-release.yml", "job": "no-such-job"}}])
        result = fixture.run(expect=1)
        check("gap: a compensating job that does not exist fails",
              "does not exist" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_gap_must_name_a_real_pin_and_a_reason():
    fixture = Fixture()
    try:
        fixture.write_runs([parent_run(fixture.head(), 21)], gaps=[
            {"pin": "nested:clients/app:not-a-pin", "why": "x",
             "checked_by": {"workflow": "kernel-release.yml", "job": "freeze"}},
            {"pin": "module:example.com/one",
             "checked_by": {"workflow": "kernel-release.yml", "job": "freeze"}},
        ])
        result = fixture.run(expect=1)
        check("gap: an unknown pin is rejected",
              "is not a pin in the lock" in result.stdout, result.stdout[-600:])
        check("gap: a pin with no reason is rejected",
              "states no reason" in result.stdout, result.stdout[-600:])
    finally:
        fixture.cleanup()


def case_undeclared_pin_fails():
    fixture = Fixture()
    try:
        data = lock()
        data["go_modules"].append({"module": "example.com/two", "pinned": "8" * 40,
                                   "target": "github.com/owner/two",
                                   "version": "v0.0.0-20260101000000-" + "8" * 40})
        fixture._write("release/source-lock.json", data)
        fixture.commit("add a pin the manifest does not describe")
        fixture.write_runs([parent_run(fixture.head(), 25)])
        result = fixture.run(expect=1)
        check("undeclared: a pin outside the manifest fails",
              "does not describe this pin" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_moved_gitlink_and_stale_observation_fails():
    """A client gitlink that moved while the recorded observation still names the old pin.

    The run record is refreshed here on purpose, so the digest check is satisfied and the only
    thing left to catch the move is the observation: the branch tip this project measured was
    about a different revision than the one the lock now ships. That is a real failure mode -
    `clients/desktop` sat one commit behind exactly this way before v0.1.33 - and it must not
    pass just because a run exists.
    """
    fixture = Fixture()
    try:
        data = lock()
        data["clients"][0]["pinned"] = "9" * 40
        fixture._write("release/source-lock.json", data)
        fixture.commit("client gitlink moved without a fresh observation")
        fixture._write("build/pin-evidence.json",
                       evidence_document(fixture.head(), run_id=9001, attempt=1))
        fixture.write_runs([parent_run(fixture.head(), 26)])
        result = fixture.run("--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json", expect=1)
        check("client: a moved gitlink with a stale observation fails",
              "owner/app" in result.stdout and "the lock now pins" in result.stdout,
              result.stdout[-500:])
        tips = observed_tips()
        tips[2] = dict(tips[2], pin="9" * 40, tip="9" * 40)
        fixture.write_runs([parent_run(fixture.head(), 27)], tips=tips)
        result = fixture.run("--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json", expect=0)
        check("client: the refreshed observation makes the same lock pass",
              "PASS" in result.stdout, result.stdout[-400:])
    finally:
        fixture.cleanup()




def case_preflight_reports_pending_without_self_coverage():
    """A new pin set may be verified for the first time: pending is not a final pass."""
    fixture = Fixture()
    try:
        fixture.write_runs([])
        result = fixture.run("--preflight", "--repository", "owner/kernel",
                             "--json", "build/preflight.json", expect=0)
        check("preflight: no coverage returns PENDING, not PASS",
              "PENDING" in result.stdout and "PASS:" not in result.stdout, result.stdout[-500:])
        report_path = os.path.join(fixture.repo, "build", "preflight.json")
        with open(report_path, "r", encoding="utf-8") as handle:
            report = json.load(handle)
        check("preflight: the result is a structured pending with the lock digest and next entry",
              report["mode"] == "preflight" and report["status"] == "pending"
              and report["covering_runs"] == []
              and report["pending"]["pin_digest"] == report["lock_digest"]
              and "Verify" in report["pending"]["missing"]
              and "--evidence" in report["pending"]["next"]
              and report["pending"]["workflow"] == ".github/workflows/verify.yml",
              json.dumps(report.get("pending")))

        result = fixture.run("--repository", "owner/kernel",
                             "--json", "build/strict.json", expect=1)
        with open(os.path.join(fixture.repo, "build", "strict.json"),
                  "r", encoding="utf-8") as handle:
            strict = json.load(handle)
        check("strict: the same pending pin set is still a hard failure",
              "no recorded run carries the current pin set" in result.stdout
              and strict["status"] == "fail" and strict["pending"] is None,
              result.stdout[-500:])

        sha = fixture.head()
        fixture.write_runs([
            parent_run(sha, 81, workflow="Maintenance ledger"),
            parent_run(sha, 82, workflow="Android Core ARM64"),
        ])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=0)
        check("preflight: ledger/producer successes at the same pin set are not Verify coverage",
              "PENDING" in result.stdout and "not the Verify source gate" in result.stdout,
              result.stdout[-500:])
        result = fixture.run("--repository", "owner/kernel", expect=1)
        check("strict: ledger/producer successes still do not cover the pin set",
              "no recorded run carries the current pin set" in result.stdout, result.stdout[-500:])

        fixture.write_runs([parent_run(sha, 83, conclusion="failure")])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("preflight: a recorded Verify failure is a contradiction, not pending",
              "conclusion is 'failure'" in result.stdout and "PENDING:" not in result.stdout,
              result.stdout[-500:])

        fixture.write_runs([parent_run(sha, 84, conclusion="success"),
                            parent_run(sha, 85, conclusion="failure")])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("preflight: a later recorded Verify failure is not hidden by an earlier success",
              "conclusion is 'failure'" in result.stdout and "FAILED:" in result.stdout,
              result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_preflight_keeps_real_record_errors_fatal():
    """Only the temporal missing-coverage state is pending; lies about facts stay failures."""
    fixture = Fixture()
    try:
        sha = fixture.head()
        tips = observed_tips()
        tips[0] = dict(tips[0], tip="7" * 40, relation="identical")
        fixture.write_runs([], tips=tips)
        result = fixture.run("--preflight", "--repository", "owner/kernel",
                             "--json", "build/preflight-bad.json", expect=1)
        with open(os.path.join(fixture.repo, "build", "preflight-bad.json"),
                  "r", encoding="utf-8") as handle:
            report = json.load(handle)
        check("preflight: an untrue observed tip still fails",
              "identical" in result.stdout and "differ" in result.stdout
              and report["status"] == "fail" and report["pending"] is None,
              result.stdout[-500:])

        wrong_repo = parent_run(sha, 86)
        wrong_repo["repo"] = "owner/other"
        wrong_repo["url"] = "https://github.com/owner/other/actions/runs/86"
        fixture.write_runs([wrong_repo])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("preflight: a Verify record from another repository still fails",
              "not this repository" in result.stdout, result.stdout[-500:])

        bad_attempt = parent_run(sha, 87)
        bad_attempt["run_attempt"] = 0
        fixture.write_runs([bad_attempt])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("preflight: a non-positive recorded run_attempt still fails",
              "run_attempt is 0" in result.stdout, result.stdout[-500:])

        no_url = parent_run(sha, 88)
        del no_url["url"]
        fixture.write_runs([no_url])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("preflight: a record with no run URL still fails identity checking",
              "no url" in result.stdout, result.stdout[-500:])

        mismatched_url = parent_run(sha, 89)
        mismatched_url["url"] = "https://github.com/owner/other/actions/runs/89"
        fixture.write_runs([mismatched_url])
        result = fixture.run("--preflight", "--repository", "owner/kernel", expect=1)
        check("preflight: a run URL naming another repository fails",
              "run URL names" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_completion_evidence_avoids_backfill_and_requires_exact_sha():
    """A completed Verify run at the candidate covers strictly without editing pin-runs.json."""
    fixture = Fixture()
    try:
        fixture.write_runs([])
        candidate = fixture.commit("candidate with the pin record and no Verify coverage")
        fixture._write("build/pin-evidence.json",
                       evidence_document(candidate, run_id=9001, attempt=2))
        args = ["--at", candidate, "--repository", "owner/kernel",
                "--evidence", "build/pin-evidence.json", "--json", "build/report.json"]
        result = fixture.run(*args, expect=0)
        with open(os.path.join(fixture.repo, "build", "report.json"),
                  "r", encoding="utf-8") as handle:
            report = json.load(handle)
        row = report["covering_runs"][0] if report["covering_runs"] else {}
        check("evidence: completed Verify run facts satisfy strict final acceptance",
              "PASS:" in result.stdout and report["status"] == "pass"
              and row.get("run_id") == 9001 and row.get("run_attempt") == 2
              and row.get("head_sha") == candidate
              and row.get("source") == "github-actions-pin-evidence"
              and all(pin["covered_by"] == [9001] for pin in report["pins"]),
              result.stdout[-600:])
        with open(os.path.join(fixture.repo, "release", "pin-runs.json"),
                  "r", encoding="utf-8") as handle:
            record = json.load(handle)
        check("evidence: no release/pin-runs.json backfill commit was needed",
              record["parent_runs"] == [], json.dumps(record["parent_runs"])[:300])

        second = fixture.run(*args, expect=0)
        with open(os.path.join(fixture.repo, "build", "report.json"),
                  "r", encoding="utf-8") as handle:
            report_again = json.load(handle)
        with open(os.path.join(fixture.repo, "release", "pin-runs.json"),
                  "r", encoding="utf-8") as handle:
            record_again = json.load(handle)
        check("evidence: repeated strict validation is identical and writes no record",
              "PASS:" in second.stdout and report == report_again
              and record_again == record, second.stdout[-400:])

        without = fixture.run("--at", candidate, "--repository", "owner/kernel", expect=1)
        check("strict: a green current run does not self-cover without completion evidence",
              "no recorded run carries the current pin set" in without.stdout,
              without.stdout[-400:])
    finally:
        fixture.cleanup()

    fixture = Fixture()
    try:
        first = fixture.head()
        fixture.write_runs([])
        candidate = fixture.commit("candidate with the same pins")
        fixture._write("build/pin-evidence.json",
                       evidence_document(first, run_id=9002, attempt=1))
        result = fixture.run("--at", candidate, "--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json", expect=1)
        check("evidence: same-pin evidence from another commit fails the exact-SHA final gate",
              "is not this candidate" in result.stdout
              and "final coverage must come from a completed Verify run at the candidate"
              in result.stdout, result.stdout[-500:])
        result = fixture.run("--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json", expect=1)
        check("evidence: default strict binds evidence to the checked-out candidate too",
              "is not this candidate" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_completion_evidence_rejects_false_or_incomplete_run_facts():
    """The evidence document is judged field by field; none of these is a green run's coverage."""
    fixture = Fixture()
    try:
        fixture.write_runs([])
        candidate = fixture.commit("candidate for evidence negatives")
        base = evidence_document(candidate, run_id=9001, attempt=2)

        def reject(name, mutate, expected):
            document = json.loads(json.dumps(base))
            mutate(document)
            fixture._write("build/pin-evidence.json", document)
            result = fixture.run("--at", candidate, "--repository", "owner/kernel",
                                 "--evidence", "build/pin-evidence.json", expect=1)
            check(name, expected in result.stdout, result.stdout[-600:])

        reject("evidence: another repository fails",
               lambda doc: doc.update(repo="owner/other"),
               "is for repository 'owner/other', not 'owner/kernel'")
        def other_candidate(doc):
            doc["head_sha"] = "e" * 40
            for job in doc["jobs"]:
                job["head_sha"] = "e" * 40

        reject("evidence: a run at another candidate fails",
               other_candidate, "is not this candidate")
        reject("evidence: another workflow fails",
               lambda doc: doc.update(workflow=".github/workflows/maintenance-ledger.yml"),
               "not the source verification workflow")
        reject("evidence: attempt 0 is not evidence",
               lambda doc: doc.update(run_attempt=0), "run_attempt is 0")
        reject("evidence: an in-flight run fails",
               lambda doc: doc.update(status="in_progress"), "run status is 'in_progress'")
        reject("evidence: a failed conclusion fails",
               lambda doc: doc.update(conclusion="failure"), "run conclusion is 'failure'")
        reject("evidence: a missing required job fails",
               lambda doc: doc["jobs"].__setitem__(
                   slice(None), [job for job in doc["jobs"] if job["name"] != "race checks"]),
               "required job 'race checks' is missing")

        def skip_race_step(doc):
            for job in doc["jobs"]:
                if job["name"] == "race checks":
                    job["steps"][0]["conclusion"] = "skipped"

        reject("evidence: a skipped key step fails", skip_race_step, "completed/skipped")
        reject("evidence: a job from another attempt fails",
               lambda doc: doc["jobs"][0].update(run_attempt=1),
               "reports run_attempt 1, not 2")
        reject("evidence: a job reporting another SHA fails",
               lambda doc: doc["jobs"][0].update(head_sha="e" * 40), "reports head_sha")
        reject("evidence: a job reporting another run id fails",
               lambda doc: doc["jobs"][0].update(run_id=9999), "reports run_id")
        reject("evidence: duplicate job names are ambiguous and fail",
               lambda doc: doc["jobs"][1].update(name="verify"), "appears twice")
        reject("evidence: an empty job list fails",
               lambda doc: doc.update(jobs=[]), "the run carries no jobs")

        def remove_key_step(doc):
            doc["jobs"][0]["steps"] = [step for step in doc["jobs"][0]["steps"]
                                       if step["name"] != "tagged build of every package"]

        reject("evidence: a missing key build step fails", remove_key_step,
               "did not execute the key step")

        result = fixture.run("--at", candidate, "--evidence", "build/pin-evidence.json", expect=1)
        check("evidence: without an expected repository the repo cannot be bound",
              "no expected repository was supplied" in result.stdout, result.stdout[-500:])
    finally:
        fixture.cleanup()


def case_evidence_must_have_the_current_pin_projection():
    fixture = Fixture()
    try:
        fixture.write_runs([])
        fixture._write("release/source-lock.json", lock(client_pin="6" * 40))
        other_pins = fixture.commit("a candidate with a different pin set")
        fixture._write("release/source-lock.json", lock())
        candidate = fixture.commit("restore the current pins with the empty run record")
        fixture._write("build/pin-evidence.json",
                       evidence_document(other_pins, run_id=9003, attempt=1))
        result = fixture.run("--at", candidate, "--repository", "owner/kernel",
                             "--evidence", "build/pin-evidence.json", expect=1)
        check("evidence: a completed Verify run at a different pin set fails",
              "built pin set" in result.stdout and "FAILED:" in result.stdout,
              result.stdout[-600:])
    finally:
        fixture.cleanup()


def case_update_observations_refreshes_only_moved_pins():
    """Preparation lifts a behind pin: carry the fresh tip observation, nothing else."""
    import copy

    tool = load_tool()
    fixture = Fixture()
    try:
        fixture.write_runs([])
        record_path = os.path.join(fixture.repo, "release", "pin-runs.json")
        with open(record_path, "r", encoding="utf-8") as handle:
            record = json.load(handle)
        before = copy.deepcopy(record)
        moved_pin = "9" * 40
        changed, summary = tool.update_observations(
            record, lock(client_pin=moved_pin), manifest(),
            observation_report(moved_pin), today="2026-12-24")
        app = next((row for row in record["observed_tips"] if row["repo"] == "owner/app"), {})
        one = next((row for row in record["observed_tips"] if row["repo"] == "owner/one"), {})
        old_app = next(row for row in before["observed_tips"] if row["repo"] == "owner/app")
        one_before = next(row for row in before["observed_tips"] if row["repo"] == "owner/one")
        check("observations: a moved pin's fresh resolved tip replaces the stale observation",
              changed and app.get("pin") == moved_pin and app.get("tip") == moved_pin
              and app.get("relation") == "identical"
              and app.get("observed_at") == "2026-12-24"
              and app.get("note") == old_app.get("note")
              and any("owner/app" in line for line in summary),
              json.dumps(app))
        check("observations: untouched pins keep their row, observed_at and note byte-for-byte",
              one == one_before, json.dumps(one))
        check("observations: parent_runs and every other coverage field are untouched",
              record["parent_runs"] == before["parent_runs"]
              and record["not_covered"] == before["not_covered"]
              and record["recorded_at"] == before["recorded_at"])

        after_first = copy.deepcopy(record)
        changed_again, summary_again = tool.update_observations(
            record, lock(client_pin=moved_pin), manifest(),
            observation_report(moved_pin), today="2026-12-24")
        check("observations: a second run with the same result is a no-op",
              changed_again is False and summary_again == [] and record == after_first)

        missing = observation_report(moved_pin)
        missing["clients"] = []
        try:
            tool.update_observations(copy.deepcopy(after_first), lock(client_pin=moved_pin),
                                     manifest(), missing)
            refused = False
        except tool.InputError as error:
            refused = "no row at the lock's pin" in str(error)
        check("observations: an observation report that does not describe the lock is refused",
              refused)

        conflicting = observation_report(moved_pin)
        conflicting["clients"].append(dict(conflicting["clients"][0], resolved="a" * 40))
        try:
            tool.update_observations(copy.deepcopy(after_first), lock(client_pin=moved_pin),
                                     manifest(), conflicting)
            refused = False
        except tool.InputError as error:
            refused = "disagrees with itself" in str(error)
        check("observations: conflicting tips for one repository are refused", refused)

        without_dash = copy.deepcopy(after_first)
        without_dash["observed_tips"] = [row for row in without_dash["observed_tips"]
                                         if row["repo"] != "owner/dash"]
        added, _ = tool.update_observations(
            without_dash, lock(client_pin=moved_pin), manifest(),
            observation_report(moved_pin), today="2026-12-24")
        dash = next((row for row in without_dash["observed_tips"]
                     if row["repo"] == "owner/dash"), {})
        check("observations: a new repository gets its first truthful row",
              added and dash.get("pin") == PIN_NESTED and dash.get("tip") == PIN_NESTED
              and dash.get("relation") == "identical", json.dumps(dash))

        # CLI path used by release-prepare: read the report file, write pin-runs.json, then the
        # preflight for the new pin set is pending (not blocked by a stale observation).
        fixture._write("release/source-lock.json", lock(client_pin=moved_pin))
        fixture._write("build/freeze-after.json", observation_report(moved_pin))
        cli = fixture.run("--update-observations", "build/freeze-after.json", expect=0)
        with open(record_path, "r", encoding="utf-8") as handle:
            written = json.load(handle)
        cli_app = next((row for row in written["observed_tips"]
                        if row["repo"] == "owner/app"), {})
        check("observations: the CLI writes the refreshed record",
              "refreshed" in cli.stdout and cli_app.get("pin") == moved_pin
              and cli_app.get("tip") == moved_pin, cli.stdout[-300:])
        preflight = fixture.run("--preflight", "--repository", "owner/kernel", expect=0)
        check("observations: after the sync the moved pin preflight is pending, not a stale-record "
              "failure",
              "PENDING" in preflight.stdout and "observation is about pin" not in preflight.stdout,
              preflight.stdout[-500:])
        again = fixture.run("--update-observations", "build/freeze-after.json", expect=0)
        check("observations: the CLI is idempotent when nothing moved",
              "no record change" in again.stdout, again.stdout[-300:])
    finally:
        fixture.cleanup()


def case_verify_workflow_matches_the_coverage_contract():
    """The required job/step names are facts about verify.yml, not a second stale list."""
    try:
        import yaml
    except ImportError as error:  # pragma: no cover - the release-tooling image has PyYAML
        check("contract: PyYAML is available to check verify.yml", False, str(error))
        return
    tool = load_tool()
    workflow_path = os.path.join(os.path.dirname(os.path.dirname(HERE)),
                                 ".github", "workflows", "verify.yml")
    with open(workflow_path, "r", encoding="utf-8") as handle:
        workflow = yaml.safe_load(handle)
    jobs = workflow.get("jobs") or {}
    api_names = {job_id: str(job.get("name") or job_id)
                 for job_id, job in jobs.items()}
    check("contract: the coverage contract names exactly Verify's jobs",
          set(api_names.values()) == set(tool.PIN_COVERAGE_JOBS),
          "workflow jobs=%s contract=%s"
          % (sorted(api_names.values()), sorted(tool.PIN_COVERAGE_JOBS)))
    for job_id, api_name in api_names.items():
        job = jobs[job_id]
        steps = job.get("steps") or []
        for required in tool.PIN_COVERAGE_JOBS.get(api_name, ()):
            check("contract: %s has the required step %r" % (api_name, required),
                  any(step.get("name") == required for step in steps))
        conditional = [step.get("name") for step in steps
                       if step.get("if") is not None or step.get("continue-on-error")]
        check("contract: %s has no conditional/optional step that could silently skip coverage"
              % api_name, not conditional, "conditional=%s" % conditional)


def case_projection_includes_module_shas():
    """Two locks with the same unordered SHA set but a flipped module->generation map must not
    share a digest: otherwise a run made before the swap would keep covering the changed pins."""
    import copy
    import importlib.util

    spec = importlib.util.spec_from_file_location("check_pin_runs_under_test", TOOL)
    tool = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(tool)
    before = {
        "go_modules": [], "clients": [], "nested": [],
        "cronet_native": {"modules": 2, "shas": ["a" * 12, "b" * 12],
                          "module_shas": {"owner/native/lib/one": "a" * 12,
                                          "owner/native/lib/two": "b" * 12}},
    }
    after = copy.deepcopy(before)
    after["cronet_native"]["module_shas"] = {
        "owner/native/lib/one": "b" * 12, "owner/native/lib/two": "a" * 12}
    check("projection: the same shas set with a flipped module mapping changes the digest",
          tool.digest(tool.projection(before)) != tool.digest(tool.projection(after)),
          json.dumps(tool.projection(before), sort_keys=True))
    check("projection: module_shas is part of the canonical pin projection",
          "module_shas" in tool.projection(before)["cronet_native"])
    legacy = {"go_modules": [], "clients": [], "nested": [],
              "cronet_native": {"modules": 2, "shas": ["a" * 12]}}
    modern = copy.deepcopy(legacy)
    modern["cronet_native"]["module_shas"] = {"owner/native/lib/one": "a" * 12,
                                               "owner/native/lib/two": "a" * 12}
    check("projection: a legacy single-generation lock equals the same lock with an all-equal map",
          tool.digest(tool.projection(legacy)) == tool.digest(tool.projection(modern)),
          json.dumps(tool.projection(modern), sort_keys=True))
    versioned = copy.deepcopy(before)
    versioned["release_version"] = "99.99.99"
    versioned["schema"] = 2
    check("projection: version/schema metadata is not part of the pin identity",
          tool.digest(tool.projection(before)) == tool.digest(tool.projection(versioned)))


def main():
    cases = [
        case_shallow_checkout_fetches_only_the_recorded_commit,
        case_covered_pin_set_passes,
        case_legacy_parent_run_is_audit_only,
        case_tip_shape_controls,
        case_moved_pin_without_a_run_fails,
        case_cancelled_run_is_not_evidence,
        case_unreachable_run_commit_fails,
        case_duplicate_run_id_fails,
        case_diverged_fork_fails,
        case_missing_observation_fails,
        case_identical_claim_that_disagrees_fails,
        case_gap_points_at_a_job_that_cannot_read_it,
        case_gap_points_at_a_job_that_does_not_exist,
        case_gap_must_name_a_real_pin_and_a_reason,
        case_undeclared_pin_fails,
        case_moved_gitlink_and_stale_observation_fails,
        case_preflight_reports_pending_without_self_coverage,
        case_preflight_keeps_real_record_errors_fatal,
        case_completion_evidence_avoids_backfill_and_requires_exact_sha,
        case_completion_evidence_rejects_false_or_incomplete_run_facts,
        case_evidence_must_have_the_current_pin_projection,
        case_update_observations_refreshes_only_moved_pins,
        case_verify_workflow_matches_the_coverage_contract,
        case_projection_includes_module_shas,
    ]
    for case in cases:
        print("--- %s" % case.__name__)
        try:
            case()
        except Exception as error:  # noqa: BLE001 - a case that raises is a failed case
            check(case.__name__ + " (raised)", False, "%s: %s" % (type(error).__name__, error))
    print()
    print("%d passed, %d failed" % (PASSED, FAILED))
    return 1 if FAILED else 0


if __name__ == "__main__":
    sys.exit(main())
