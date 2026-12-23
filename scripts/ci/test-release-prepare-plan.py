#!/usr/bin/env python3
"""Behavioural tests for scripts/ci/release-prepare-plan.py (pure fixture inputs, no network)."""

import json
import hashlib
import importlib.util
import os
import pathlib
import shlex
import shutil
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
TOOL = HERE / "release-prepare-plan.py"
SHA = "a" * 40
OTHER = "b" * 40
VERSION = "0.1.99"


def lock(version=VERSION, sing="111111111111", apple="222222222222"):
    return {
        "schema": 1,
        "release_version": version,
        "go_modules": [{
            "module": "github.com/sagernet/sing", "target": "github.com/Piggy-Cat-bit-shadow/sing",
            "pinned": sing, "version": "v0.0.0-" + sing,
        }],
        "clients": [{"path": "clients/apple", "pinned": apple}],
        "nested": [],
        "cronet_native": {},
    }


def evidence(head=SHA, verify="passed", contract="passed", **changes):
    state = {
        "schema": 1, "kind": "live-evidence-state", "repo": "o/r", "head_sha": head,
        "state": "passed", "workflows": [
            {"workflow": "verify.yml", "decision": verify, "run_id": 101, "run_attempt": 1,
             "status": "completed", "conclusion": "success", "problem": ""},
            {"workflow": "release-contract-verify.yml", "decision": contract, "run_id": 202,
             "run_attempt": 2, "status": "completed", "conclusion": "success", "problem": ""},
        ],
    }
    for name, update in changes.items():
        for row in state["workflows"]:
            if row["workflow"] == name:
                row.update(update)
    return state


class PlanTests(unittest.TestCase):
    def run_plan(self, *, candidate=SHA, dry_run="true", pinned=True, before=None, after=None,
                 ev=None, coverage=None, upstream=None, validation="passed", flow_status="success",
                 files=("go.mod", "go.sum", "release/source-lock.json")):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = pathlib.Path(self.tmp.name)
        (root / "after.json").write_text(json.dumps(after or lock()), encoding="utf-8")
        args = [sys.executable, str(TOOL), "--version", VERSION, "--tag", "v" + VERSION,
                "--dry-run", dry_run, "--lock-after", str(root / "after.json"),
                "--out", str(root / "plan.json")]
        if pinned:
            args.append("--pinned")
        if candidate is not None:
            args += ["--candidate-sha", candidate]
        if before is not None:
            (root / "before.json").write_text(json.dumps(before), encoding="utf-8")
            args += ["--lock-before", str(root / "before.json")]
        if files:
            (root / "files.txt").write_text("\n".join(files) + "\n", encoding="utf-8")
            args += ["--changed-files", str(root / "files.txt")]
        if ev is not None:
            (root / "evidence.json").write_text(json.dumps(ev), encoding="utf-8")
            args += ["--evidence-state", str(root / "evidence.json")]
        if coverage is not None:
            (root / "coverage.json").write_text(json.dumps(coverage), encoding="utf-8")
            args += ["--pin-coverage", str(root / "coverage.json")]
        if upstream is not None:
            (root / "upstream.json").write_text(json.dumps(upstream), encoding="utf-8")
            args += ["--upstream-report", str(root / "upstream.json")]
        if validation is not None:
            if validation == "passed":
                validation = {"decision": "passed", "check": "fixture strict check", "problem": ""}
            (root / "validation.json").write_text(json.dumps(validation), encoding="utf-8")
            args += ["--candidate-validation", str(root / "validation.json")]
        args += ["--flow-status", flow_status]
        done = subprocess.run(args, capture_output=True, text=True)
        plan = json.loads((root / "plan.json").read_text(encoding="utf-8"))
        return done, plan

    def test_ready_pinned_candidate_reports_pins_files_and_real_evidence(self):
        before = lock()
        after = lock(sing="999999999999", apple="888888888888")
        done, plan = self.run_plan(before=before, after=after, ev=evidence(),
                                   coverage={"decision": "passed"})
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(plan["schema"], 1)
        self.assertEqual(plan["kind"], "release-preparation-plan")
        self.assertEqual(plan["candidate_sha"], SHA)
        self.assertTrue(plan["candidate_exists"] and plan["pinned"] and plan["dry_run"])
        self.assertEqual(plan["overall_state"], "ready")
        self.assertEqual({p["name"] for p in plan["changed"]["pins"]},
                         {"github.com/sagernet/sing", "clients/apple"})
        self.assertEqual(plan["changed"]["files"],
                         ["go.mod", "go.sum", "release/source-lock.json"])
        self.assertTrue(plan["changed"]["any"])
        self.assertEqual([item["workflow"] for item in plan["needed_evidence"]],
                         ["verify.yml", "release-contract-verify.yml"])
        for item in plan["needed_evidence"]:
            self.assertTrue({"workflow", "decision", "run_id", "run_attempt", "next"} <= set(item))
            self.assertEqual(item["decision"], "passed")
        self.assertEqual(plan["needed_evidence"][1]["run_id"], 202)
        self.assertEqual(plan["needed_evidence"][1]["run_attempt"], 2)
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "passed")
        self.assertEqual(plan["next_action"], "request-release-approval")

    def test_dry_run_without_candidate_is_pending_production_not_a_pass(self):
        done, plan = self.run_plan(candidate=None, dry_run="true", pinned=False,
                                   before=lock(apple="222222222222"),
                                   after=lock(apple="888888888888"), ev=None, files=["clients/apple"])
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIsNone(plan["candidate_sha"])
        self.assertFalse(plan["candidate_exists"])
        self.assertEqual(plan["overall_state"], "pending-production")
        self.assertEqual(plan["next_action"], "produce-candidate")
        self.assertEqual([x["decision"] for x in plan["needed_evidence"]], ["missing", "missing"])
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "not-evaluated")
        self.assertEqual(plan["changed"]["files"], ["clients/apple"])
        self.assertIn("clients/apple", [p["name"] for p in plan["changed"]["pins"]])

    def test_real_candidate_missing_and_pending_evidence_stay_pending(self):
        done, plan = self.run_plan(ev=None)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(plan["overall_state"], "pending-verification")
        self.assertEqual([x["decision"] for x in plan["needed_evidence"]], ["missing", "missing"])
        done, plan = self.run_plan(ev=evidence(
            **{"verify.yml": {"decision": "pending", "status": "in_progress", "conclusion": "-",
                              "run_id": 501, "run_attempt": 3, "problem": "latest attempt is still in_progress"}}))
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(plan["overall_state"], "pending-verification")
        row = plan["needed_evidence"][0]
        self.assertEqual((row["decision"], row["run_id"], row["run_attempt"]),
                         ("pending", 501, 3))
        self.assertIn("wait for", row["next"])
        self.assertEqual(plan["next_action"], "obtain-verification")

    def test_failed_and_skipped_evidence_fail_closed(self):
        done, plan = self.run_plan(ev=evidence(
            **{"verify.yml": {"decision": "failed", "status": "completed",
                              "conclusion": "failure", "problem": "latest attempt did not succeed"}}))
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertEqual(plan["needed_evidence"][0]["decision"], "failed")
        self.assertEqual(plan["next_action"], "fix-blocking-failure")
        done, plan = self.run_plan(ev=evidence(
            **{"release-contract-verify.yml": {
                "decision": "failed", "status": "completed", "conclusion": "success",
                "problem": "not every job completed successfully: release-gate skipped"}}))
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertEqual(plan["needed_evidence"][1]["run_conclusion"], "success")
        self.assertIn("skipped", plan["needed_evidence"][1]["problem"])

    def test_evidence_for_another_sha_cannot_make_plan_ready(self):
        done, plan = self.run_plan(ev=evidence(head=OTHER), coverage={"decision": "passed"})
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertTrue(any("not candidate" in text for text in plan["problems"]))
        self.assertEqual([x["decision"] for x in plan["needed_evidence"]], ["missing", "missing"])

    def test_wrong_version_and_malformed_candidate_fail_closed(self):
        done, plan = self.run_plan(after=lock(version="0.1.98"), ev=evidence(),
                                   coverage={"decision": "passed"})
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertTrue(any("release_version" in text for text in plan["problems"]))
        done, plan = self.run_plan(candidate="../not-a-sha", ev=evidence())
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertTrue(any("candidate_sha" in text for text in plan["problems"]))

    def test_missing_or_failed_strict_pin_coverage_blocks_ready(self):
        done, plan = self.run_plan(ev=evidence(), coverage=None)
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(plan["overall_state"], "pending-verification")
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "not-evaluated")
        done, plan = self.run_plan(ev=evidence(),
                                   coverage={"decision": "failed", "problem": "required step skipped"})
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertIn("required step skipped", plan["strict_pin_coverage"]["problem"])

    def test_failed_candidate_validation_beats_historical_green_ci_evidence(self):
        done, plan = self.run_plan(
            ev=evidence(), coverage={"decision": "passed"},
            validation={"decision": "failed", "check": "release-freeze.py verify --strict",
                        "problem": "source lock no longer matches this candidate tree"})
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertEqual(plan["candidate_validation"]["decision"], "failed")
        self.assertEqual(plan["needed_evidence"][0]["decision"], "passed")
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "passed")
        self.assertTrue(any("candidate validation is failed" in text for text in plan["problems"]))
        # A failed workflow job status is also carried into the plan independently of evidence.
        done, plan = self.run_plan(
            ev=evidence(), coverage={"decision": "passed"},
            validation={"decision": "failed", "check": "fixture", "problem": "tree drift"},
            flow_status="failure")
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertEqual(plan["flow_status"], "failure")

    def test_missing_or_malformed_evidence_file_is_never_a_pass(self):
        root = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(lambda: shutil.rmtree(root, ignore_errors=True))
        (root / "after.json").write_text(json.dumps(lock()), encoding="utf-8")
        (root / "bad.json").write_text("{bad json", encoding="utf-8")
        args = [sys.executable, str(TOOL), "--version", VERSION, "--tag", "v" + VERSION,
                "--candidate-sha", SHA, "--lock-after", str(root / "after.json"),
                "--evidence-state", str(root / "bad.json"), "--out", str(root / "plan.json")]
        done = subprocess.run(args, capture_output=True, text=True)
        self.assertEqual(done.returncode, 1)
        plan = json.loads((root / "plan.json").read_text(encoding="utf-8"))
        self.assertEqual(plan["overall_state"], "failed")
        self.assertTrue(any("cannot read evidence-state" in p for p in plan["problems"]))

    def test_candidate_requires_validation_result(self):
        done, plan = self.run_plan(ev=evidence(), coverage={"decision": "passed"},
                                   validation=None)
        self.assertEqual(done.returncode, 1)
        self.assertEqual(plan["overall_state"], "failed")
        self.assertTrue(any("no candidate validation result" in p for p in plan["problems"]))

    def test_checkout_identity_trusted_branch_and_separate_detached_candidate(self):
        base = [sys.executable, str(TOOL), "check-checkout"]
        trusted = ["--dispatch-ref", "refs/heads/testing", "--dispatch-sha", SHA,
                   "--head", SHA, "--head-branch", "testing"]
        normal = subprocess.run(
            base + trusted, capture_output=True, text=True)
        self.assertEqual(normal.returncode, 0, normal.stderr)
        explicit = subprocess.run(
            base + trusted + ["--candidate", OTHER,
                              "--candidate-head", OTHER, "--candidate-branch", ""],
            capture_output=True, text=True)
        self.assertEqual(explicit.returncode, 0, explicit.stderr)
        detached_normal = subprocess.run(
            base + ["--dispatch-ref", "refs/heads/testing", "--dispatch-sha", SHA,
                    "--head", SHA, "--head-branch", ""], capture_output=True, text=True)
        self.assertNotEqual(detached_normal.returncode, 0)
        wrong_ref = subprocess.run(
            base + ["--dispatch-ref", "refs/heads/feature", "--dispatch-sha", SHA,
                    "--head", SHA, "--head-branch", "testing"], capture_output=True, text=True)
        self.assertNotEqual(wrong_ref.returncode, 0)
        wrong_candidate = subprocess.run(
            base + trusted + ["--candidate", OTHER,
                              "--candidate-head", SHA, "--candidate-branch", ""],
            capture_output=True, text=True)
        self.assertNotEqual(wrong_candidate.returncode, 0)
        attached_candidate = subprocess.run(
            base + trusted + ["--candidate", OTHER,
                              "--candidate-head", OTHER, "--candidate-branch", "testing"],
            capture_output=True, text=True)
        self.assertNotEqual(attached_candidate.returncode, 0)

    def test_repeat_dispatch_marker_enters_pinned_mode_and_unchanged_candidate_is_ready(self):
        plain = "release: some ordinary change\n"
        first = subprocess.run(
            [sys.executable, str(TOOL), "check-marker", "--version", VERSION,
             "--lock-blob", "abc123"], input=plain, capture_output=True, text=True)
        self.assertNotEqual(first.returncode, 0)
        marked = ("release: freeze the dependency sources for v" + VERSION + "\n\n"
                  "Release-Prepared-Candidate: v" + VERSION + "\nRelease-Prepared-Lock: abc123\n")
        repeated = subprocess.run(
            [sys.executable, str(TOOL), "check-marker", "--version", VERSION,
             "--lock-blob", "abc123"], input=marked, capture_output=True, text=True)
        self.assertEqual(repeated.returncode, 0, repeated.stderr)
        wrong_lock = subprocess.run(
            [sys.executable, str(TOOL), "check-marker", "--version", VERSION,
             "--lock-blob", "other"], input=marked, capture_output=True, text=True)
        self.assertNotEqual(wrong_lock.returncode, 0)
        # A second preparation of the same frozen clean tree sees no changed pin/file and the same
        # real evidence; it is ready without presenting a would-be commit as a new candidate.
        done, plan = self.run_plan(before=lock(), after=lock(), ev=evidence(),
                                   coverage={"decision": "passed"}, files=())
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(plan["overall_state"], "ready")
        self.assertFalse(plan["changed"]["any"])
        self.assertEqual(plan["changed"]["files"], [])
        self.assertEqual(plan["candidate_sha"], SHA)

    def test_pinned_candidate_reports_behind_upstream_without_changing_sha(self):
        done, plan = self.run_plan(
            before=lock(), after=lock(sing="999999999999"), ev=evidence(),
            coverage={"decision": "passed"},
            upstream={"behind_updates": ["github.com/sagernet/sing@aaaaaaaaaaaa"],
                      "release_blockers": []})
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(plan["candidate_sha"], SHA)
        self.assertEqual(plan["overall_state"], "ready")
        self.assertEqual(plan["upstream_observation"]["behind_updates"],
                         ["github.com/sagernet/sing@aaaaaaaaaaaa"])
        self.assertIn("NOT applied", plan["next"])
        # The frozen lock reported by this plan is the candidate's own pin, not the observed tip.
        self.assertEqual(plan["changed"]["pins"][0]["to"]["pinned"], "999999999999")
        self.assertEqual(plan["changed"]["pins"][0]["name"], "github.com/sagernet/sing")

    def test_old_candidate_without_new_e08_tools_can_be_audited_by_trusted_helper(self):
        root = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(lambda: shutil.rmtree(root, ignore_errors=True))
        candidate = root / "old-candidate-data"
        (candidate / "release").mkdir(parents=True)
        (candidate / "release" / "source-lock.json").write_text(json.dumps(lock()), encoding="utf-8")
        # This is the shape of a parent candidate that predates E08: it has release data but no
        # release-prepare-plan.py / release-prepare-coverage.sh in its own tree.
        self.assertFalse((candidate / "scripts" / "ci" / "release-prepare-plan.py").exists())
        self.assertFalse((candidate / "scripts" / "ci" / "release-prepare-coverage.sh").exists())
        trusted = root / "trusted-plan-inputs"
        trusted.mkdir()
        for name, value in {
            "before.json": lock(), "evidence.json": evidence(),
            "coverage.json": {"decision": "passed"},
            "validation.json": {"decision": "passed", "check": "trusted strict verify", "problem": ""},
        }.items():
            (trusted / name).write_text(json.dumps(value), encoding="utf-8")
        out = trusted / "plan.json"
        done = subprocess.run([
            sys.executable, str(TOOL), "--version", VERSION, "--tag", "v" + VERSION,
            "--candidate-sha", SHA, "--pinned", "--dry-run", "true",
            "--lock-before", str(trusted / "before.json"),
            "--lock-after", str(candidate / "release" / "source-lock.json"),
            "--evidence-state", str(trusted / "evidence.json"),
            "--pin-coverage", str(trusted / "coverage.json"),
            "--candidate-validation", str(trusted / "validation.json"),
            "--out", str(out),
        ], capture_output=True, text=True)
        self.assertEqual(done.returncode, 0, done.stderr)
        plan = json.loads(out.read_text(encoding="utf-8"))
        self.assertEqual(plan["overall_state"], "ready")
        self.assertEqual(plan["candidate_sha"], SHA)
        self.assertEqual(plan["candidate_validation"]["decision"], "passed")


def _run(args, cwd=None, env=None):
    return subprocess.run(args, cwd=cwd, env=env, capture_output=True, text=True,
                          encoding="utf-8", errors="replace")


def _bash():
    """Use a real POSIX bash locally too; the Windows System32 stub is not this shell."""
    if os.name == "nt":
        git_bash = pathlib.Path(os.environ.get("ProgramFiles", r"C:\Program Files")) / (
            "Git/bin/bash.exe")
        if git_bash.exists():
            return str(git_bash)
    return os.environ.get("E08_TEST_BASH") or shutil.which("bash") or "bash"


def _executable(path, text):
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)
    path.chmod(0o755)


def _snapshot(root):
    """Every byte in the candidate tree (including .git) must be identical before/after."""
    result = {}
    for path in sorted(pathlib.Path(root).rglob("*")):
        if not path.is_file():
            continue
        result[path.relative_to(root).as_posix()] = hashlib.sha256(path.read_bytes()).hexdigest()
    return result


def _candidate_evidence(sha, repo="o/r"):
    spec = importlib.util.spec_from_file_location(
        "e08_check_pin_runs_contract", HERE / "check-pin-runs.py")
    tool = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(tool)
    jobs = []
    for index, (job_name, required_steps) in enumerate(tool.PIN_COVERAGE_JOBS.items(), 1):
        jobs.append({
            "id": 7000 + index,
            "name": job_name,
            "status": "completed",
            "conclusion": "success",
            "run_id": 9001,
            "run_attempt": 1,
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
        "run_id": 9001,
        "run_number": 30,
        "run_attempt": 1,
        "status": "completed",
        "conclusion": "success",
        "head_sha": sha,
        "html_url": "https://github.com/%s/actions/runs/9001" % repo,
        "jobs": jobs,
    }


class ReleasePrepareCoverageTests(unittest.TestCase):
    """The strict coverage bridge must keep candidate data read-only and evidence trusted-root."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = pathlib.Path(self.tmp.name)
        self.trusted = self.root / "trusted-workdir"
        self.trusted.mkdir()
        self.tools = self.root / "trusted-tools"
        (self.tools / "scripts" / "ci").mkdir(parents=True)
        shutil.copy2(HERE / "release-prepare-coverage.sh",
                     self.tools / "scripts" / "ci" / "release-prepare-coverage.sh")
        shutil.copy2(HERE / "check-pin-runs.py",
                     self.tools / "scripts" / "ci" / "check-pin-runs.py")

        self.source = self.root / "candidate-source"
        (self.source / "release").mkdir(parents=True)
        self.sha = self._make_source()
        self.lock_path = self.source / "release" / "source-lock.json"
        self.evidence_path = self.root / "mock-evidence.json"
        self.evidence_path.write_text(json.dumps(_candidate_evidence(self.sha),
                                                 indent=2, sort_keys=True) + "\n",
                                      encoding="utf-8")
        bad = _candidate_evidence(self.sha)
        bad["conclusion"] = "failure"
        self.bad_evidence_path = self.root / "mock-evidence-bad.json"
        self.bad_evidence_path.write_text(json.dumps(bad, indent=2, sort_keys=True) + "\n",
                                          encoding="utf-8")

        self.stub_log = self.root / "stub-out.log"
        _executable(self.tools / "scripts" / "ci" / "release-artifacts.sh", "\n".join([
            "#!/usr/bin/env bash",
            "set -euo pipefail",
            'if [ "${1:-}" != "pin-evidence" ]; then echo "stub only supports pin-evidence" >&2; exit 2; fi',
            "shift",
            "out=''",
            "while [ \"$#\" -gt 0 ]; do",
            "  case \"$1\" in",
            "    --out) out=\"${2:?}\"; shift 2 ;;",
            "    --repo|--sha) shift 2 ;;",
            "    *) echo \"stub: unexpected argument $1\" >&2; exit 2 ;;",
            "  esac",
            "done",
            "[ -n \"$out\" ]",
            "printf '%s\\n' \"$out\" >> \"$E08_STUB_LOG\"",
            "case \"${E08_STUB_MODE:-ok}\" in",
            "  ok)",
            "    mkdir -p \"$(dirname \"$out\")\"",
            "    cp \"$E08_STUB_EVIDENCE\" \"$out\"",
            "    ;;",
            "  missing) exit 1 ;;",
            "  *) echo \"unknown stub mode\" >&2; exit 2 ;;",
            "esac",
            "",
        ]))

        self.bin = self.root / "bin"
        self.bin.mkdir()
        # Git Bash on Windows has no python3.exe (only python.exe), and this host may not have
        # jq; wrappers keep the integration test runnable there without changing the production
        # script. On CI the real jq is used.
        _executable(self.bin / "python3", "#!/usr/bin/env bash\nexec %s \"$@\"\n"
                    % shlex.quote(pathlib.Path(sys.executable).as_posix()))
        if not shutil.which("jq"):
            _executable(self.bin / "jq", "\n".join([
                "#!/usr/bin/env bash",
                "exec python3 - \"$@\" <<'PY'",
                "import json, sys",
                "args = sys.argv[1:]",
                "if '--arg' in args:",
                "    i = args.index('--arg')",
                "    value = args[i + 2]",
                "    print(json.dumps({'decision': 'failed', 'problem': value}))",
                "else:",
                "    print(json.dumps({'decision': 'passed', 'problem': ''}))",
                "PY",
                "",
            ]))

        self.evidence_state = self.trusted / "evidence-state.json"
        state = {
            "schema": 1, "kind": "live-evidence-state", "repo": "o/r", "head_sha": self.sha,
            "state": "passed", "workflows": [
                {"workflow": "verify.yml", "decision": "passed", "run_id": 101,
                 "run_attempt": 1, "status": "completed", "conclusion": "success", "problem": ""},
                {"workflow": "release-contract-verify.yml", "decision": "passed", "run_id": 202,
                 "run_attempt": 1, "status": "completed", "conclusion": "success", "problem": ""},
            ],
        }
        self.evidence_state.write_text(json.dumps(state), encoding="utf-8")
        self.validation = self.trusted / "candidate-validation.json"
        self.validation.write_text(json.dumps({
            "decision": "passed", "check": "fixture strict verify", "problem": ""}),
            encoding="utf-8")

    def _make_source(self):
        lock_doc = {
            "schema": 1, "release_version": "1.2.3",
            "go_modules": [{"module": "example.com/one", "target": "github.com/owner/one",
                            "pinned": "1" * 40, "version": "v0.0.0-20260101000000-" + "1" * 40}],
            "cronet_native": {}, "clients": [], "nested": [],
        }
        manifest = {
            "schema": 1,
            "go_modules": [{"module": "example.com/one", "slug": "owner/one", "branch": "main",
                            "policy": "update"}],
            "cronet_native": {}, "clients": [], "nested": [],
        }
        record = {
            "schema": 1, "recorded_at": "2026-12-24", "parent_runs": [], "child_runs": [],
            "observed_tips": [{"repo": "owner/one", "branch": "main", "tip": "1" * 40,
                               "pin": "1" * 40, "relation": "identical", "policy": "update",
                               "observed_at": "2026-12-24"}],
            "not_covered": [],
        }
        for name, data in (("source-lock.json", lock_doc), ("dependencies.json", manifest),
                           ("pin-runs.json", record)):
            (self.source / "release" / name).write_text(
                json.dumps(data, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        done = _run(["git", "init", "-q", "-b", "testing", str(self.source)])
        self.assertEqual(done.returncode, 0, done.stderr)
        done = _run(["git", "-C", str(self.source), "add", "-A"])
        self.assertEqual(done.returncode, 0, done.stderr)
        done = _run(["git", "-C", str(self.source), "-c", "user.name=fixture",
                     "-c", "user.email=fixture@example.invalid", "commit", "-q", "-m",
                     "candidate data without E08 tools or build"])
        self.assertEqual(done.returncode, 0, done.stderr)
        done = _run(["git", "-C", str(self.source), "rev-parse", "HEAD"])
        self.assertEqual(done.returncode, 0, done.stderr)
        return done.stdout.strip()

    def _env(self, **changes):
        env = os.environ.copy()
        env["PATH"] = str(self.bin) + os.pathsep + env.get("PATH", "")
        env["GH_TOKEN"] = "fixture-only-not-a-real-token"
        env["E08_STUB_LOG"] = self.stub_log.as_posix()
        env["E08_STUB_EVIDENCE"] = self.evidence_path.as_posix()
        env["E08_STUB_MODE"] = "ok"
        env.update({key: (value.as_posix() if isinstance(value, pathlib.Path) else value)
                    for key, value in changes.items()})
        return env

    def _run_coverage(self, out, *, evidence=None, mode="ok"):
        env = self._env(E08_STUB_MODE=mode)
        if evidence is not None:
            env["E08_STUB_EVIDENCE"] = evidence.as_posix()
        script = (self.tools / "scripts" / "ci" / "release-prepare-coverage.sh").as_posix()
        return _run([_bash(), script, "o/r", self.sha, out, self.source.as_posix()],
                    cwd=str(self.trusted), env=env)

    def _run_plan(self, coverage):
        out = self.trusted / "build" / "release-prepare-plan.json"
        args = [
            sys.executable, str(TOOL), "--version", "1.2.3", "--tag", "v1.2.3",
            "--dry-run", "true", "--pinned", "--candidate-sha", self.sha,
            "--lock-before", str(self.lock_path), "--lock-after", str(self.lock_path),
            "--evidence-state", str(self.evidence_state),
            "--candidate-validation", str(self.validation),
            "--flow-status", "success", "--out", str(out),
        ]
        if coverage is not None:
            args += ["--pin-coverage", str(coverage)]
        done = _run(args)
        return done, json.loads(out.read_text(encoding="utf-8"))

    def test_coverage_probe_uses_trusted_artifacts_and_reads_source_readonly(self):
        before = _snapshot(self.source)
        done = self._run_coverage("build/pin-coverage.json")
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        coverage = json.loads((self.trusted / "build" / "pin-coverage.json").read_text(
            encoding="utf-8"))
        self.assertEqual(coverage["decision"], "passed")
        self.assertTrue((self.trusted / "build" / "pin-evidence.json").is_file())
        report = json.loads((self.trusted / "build" / "pin-runs.json").read_text(
            encoding="utf-8"))
        self.assertEqual(report["status"], "pass")
        self.assertEqual([row["run_id"] for row in report["covering_runs"]], [9001])
        self.assertEqual(report["record_claims"], [])

        # The evidence path handed to the collector and the report path handed to check-pin-runs
        # must be absolute trusted-root paths, never candidate-relative ones.
        logged = self.stub_log.read_text(encoding="utf-8").splitlines()
        self.assertEqual(len(logged), 1)
        self.assertTrue(logged[0].startswith("/"), logged[0])
        self.assertIn("/build/pin-evidence.json", logged[0])
        self.assertNotIn("/candidate-source/", logged[0])

        self.assertEqual(_snapshot(self.source), before)
        self.assertFalse((self.source / "build").exists())
        self.assertFalse((self.source / "scripts").exists())

        done, plan = self._run_plan(self.trusted / "build" / "pin-coverage.json")
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        self.assertEqual(plan["overall_state"], "ready")
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "passed")
        self.assertEqual(plan["candidate_sha"], self.sha)
        self.assertTrue(plan["pinned"])

    def test_failed_or_missing_strict_evidence_is_not_ready(self):
        before = _snapshot(self.source)
        done = self._run_coverage("build/pin-coverage-failed.json", evidence=self.bad_evidence_path)
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        failed = json.loads((self.trusted / "build" / "pin-coverage-failed.json").read_text(
            encoding="utf-8"))
        self.assertEqual(failed["decision"], "failed")
        self.assertIn("exit 1", failed["problem"])
        _, plan = self._run_plan(self.trusted / "build" / "pin-coverage-failed.json")
        self.assertEqual(plan["overall_state"], "failed")
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "failed")

        done = self._run_coverage("build/pin-coverage-missing.json", mode="missing")
        self.assertEqual(done.returncode, 0, done.stdout + done.stderr)
        missing = json.loads((self.trusted / "build" / "pin-coverage-missing.json").read_text(
            encoding="utf-8"))
        self.assertEqual(missing["decision"], "failed")
        _, plan = self._run_plan(self.trusted / "build" / "pin-coverage-missing.json")
        self.assertNotEqual(plan["overall_state"], "ready")
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "failed")

        # No coverage file at all (not evaluated yet) must not be ready either.
        _, plan = self._run_plan(None)
        self.assertEqual(plan["overall_state"], "pending-verification")
        self.assertEqual(plan["strict_pin_coverage"]["decision"], "not-evaluated")

        self.assertEqual(_snapshot(self.source), before)
        self.assertFalse((self.source / "build").exists())


if __name__ == "__main__":
    unittest.main()
