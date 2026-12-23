#!/usr/bin/env python3
"""Offline behavioural tests: no GitHub calls, certificates or Apple uploads."""
import argparse
import copy
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import plistlib
import subprocess
import tempfile
import unittest
from unittest.mock import patch
import zipfile

spec = importlib.util.spec_from_file_location("apple_release", Path(__file__).with_name("apple-release.py"))
ar = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ar)


def candidate():
    return dict(schema_version=1, repository="owner/core", run_id=123, run_attempt=2,
                parent_sha="a" * 40, jj_version="0.1.36", release_tag="v0.1.36",
                apple_client_sha="b" * 40, apple_client_repository="https://github.com/owner/apple",
                apple_client_source="branch-tip", apple_client_source_mode="latest-main",
                apple_client_ref="main", apple_client_branch="main", build_ios=True, build_macos=True)


def candidate_args(**changes):
    values = dict(apple_sha="b" * 40, apple_repository="https://github.com/owner/apple",
                  apple_source="branch-tip", apple_source_mode="latest-main", apple_ref="main",
                  out="apple-release.json", build_ios="true", build_macos="true")
    values.update(changes)
    return argparse.Namespace(**values)


def manifest(c=None):
    c = c or candidate()
    return dict(parent_sha=c["parent_sha"], jj_version=c["jj_version"], run_id=str(c["run_id"]),
                run_attempt=str(c["run_attempt"]), apple_release=c)


def workflow(**changes):
    r = dict(id=123, run_attempt=2, path=ar.WORKFLOW, event="workflow_dispatch", head_sha="a" * 40,
             head_repository=dict(full_name="owner/core"), status="in_progress")
    r.update(changes)
    return r


def job(name, status="completed", conclusion="success"):
    return dict(name=name, status=status, conclusion=conclusion)


class ReleaseTests(unittest.TestCase):
    def test_archive_main_app_and_extension_must_share_release_version_and_build(self):
        with tempfile.TemporaryDirectory() as tmp:
            app = Path(tmp) / "App.app"
            extension = app / "PlugIns/Tunnel.appex"
            extension.mkdir(parents=True)
            fields = dict(CFBundleShortVersionString="0.1.36", CFBundleVersion="456")
            for bundle in (app, extension):
                (bundle / "Info.plist").write_bytes(plistlib.dumps(fields))
            args = argparse.Namespace(app=app, version="0.1.36", build_number="456")
            ar.archive_version(args)
            for field, value in (("CFBundleShortVersionString", "0.1.35"), ("CFBundleVersion", "455")):
                (extension / "Info.plist").write_bytes(plistlib.dumps(dict(fields, **{field: value})))
                with self.subTest(field=field), self.assertRaises(ValueError):
                    ar.archive_version(args)

    def test_candidate_accepts_explicit_identity(self):
        self.assertEqual(ar.validate_candidate(candidate())["jj_version"], "0.1.36")

    def test_candidate_records_the_source_that_selected_the_commit(self):
        cases = [
            (dict(apple_source="branch-tip", apple_source_mode="latest-main", apple_ref="main"),
             dict(apple_client_source="branch-tip", apple_client_source_mode="latest-main",
                  apple_client_ref="main", apple_client_branch="main")),
            (dict(apple_source="override", apple_source_mode="explicit-input", apple_ref=""),
             dict(apple_client_source="override", apple_client_source_mode="explicit-input",
                  apple_client_ref="", apple_client_branch="")),
            (dict(apple_source="override", apple_source_mode="explicit-ref",
                  apple_ref="fix/mac-gui-lifecycle"),
             dict(apple_client_source="override", apple_client_source_mode="explicit-ref",
                  apple_client_ref="fix/mac-gui-lifecycle", apple_client_branch="")),
        ]
        for changes, expected in cases:
            with self.subTest(mode=changes["apple_source_mode"]), tempfile.TemporaryDirectory() as tmp:
                out = Path(tmp) / "apple-release.json"
                previous = os.getcwd()
                os.chdir(tmp)
                try:
                    (Path("release")).mkdir()
                    (Path("release/JIEJIE_VERSION")).write_text("0.1.36\n")
                    with patch.object(ar, "run", return_value="a" * 40), \
                         patch.dict(os.environ, GITHUB_REPOSITORY="owner/core",
                                    GITHUB_RUN_ID="123", GITHUB_RUN_ATTEMPT="2"):
                        ar.candidate(candidate_args(**dict(changes, out=str(out))))
                finally:
                    os.chdir(previous)
                record = ar.read_json(out)
                for key, value in expected.items():
                    self.assertEqual(record[key], value, key)
                self.assertEqual(record["apple_client_sha"], "b" * 40)

    def test_source_record_rejects_contradictions(self):
        bad = [
            # An override must not claim the refs file's branch.
            dict(apple_client_source="override", apple_client_source_mode="explicit-input",
                 apple_client_ref="", apple_client_branch="main"),
            # A branch tip must name the branch it followed in both fields.
            dict(apple_client_source="branch-tip", apple_client_source_mode="latest-main",
                 apple_client_ref="main", apple_client_branch="dev"),
            # explicit-ref without a ref says nothing about what was built.
            dict(apple_client_source="override", apple_client_source_mode="explicit-ref",
                 apple_client_ref="", apple_client_branch=""),
            # A raw SHA records no ref.
            dict(apple_client_source="override", apple_client_source_mode="explicit-sha",
                 apple_client_ref="main", apple_client_branch=""),
            dict(apple_client_source="", apple_client_source_mode="latest-main",
                 apple_client_ref="main", apple_client_branch="main"),
            dict(apple_client_source="override", apple_client_source_mode="guessed",
                 apple_client_ref="", apple_client_branch=""),
            dict(apple_client_source="override", apple_client_source_mode="explicit-ref",
                 apple_client_ref="fix\nEVIL=1", apple_client_branch=""),
        ]
        for changes in bad:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                ar.validate_candidate(dict(candidate(), **changes))

    def test_historical_identity_without_a_source_record_still_validates(self):
        legacy = dict(candidate())
        for key in ("apple_client_source", "apple_client_source_mode", "apple_client_ref"):
            legacy.pop(key)
        self.assertEqual(ar.validate_candidate(legacy)["apple_client_branch"], "main")
        legacy.pop("apple_client_branch")
        with self.assertRaises(ValueError):
            ar.validate_candidate(legacy)

    def test_candidate_rejects_bad_and_missing_fields(self):
        changes = dict(parent_sha="main", apple_client_sha="latest", jj_version="0.1.36+sha",
                       release_tag="v0.1.35", repository="other", run_id="123", run_attempt=0,
                       apple_client_branch="main\nEVIL=1", build_ios="true",
                       apple_client_repository="https://evil.test/apple")
        for key, value in changes.items():
            with self.subTest(key=key), self.assertRaises(ValueError):
                ar.validate_candidate(dict(candidate(), **{key: value}))

    def test_no_platform_is_rejected(self):
        with self.assertRaises(ValueError):
            ar.validate_candidate(dict(candidate(), build_ios=False, build_macos=False))

    def test_run_must_be_the_same_workflow_repo_sha_and_attempt(self):
        changes = [dict(path=".github/workflows/other.yml"), dict(event="push"), dict(id=456),
                   dict(run_attempt=3), dict(head_sha="c" * 40), dict(head_repository=dict(full_name="fork/core"))]
        for changed in changes:
            with self.subTest(changed=changed), patch.object(ar, "api", return_value=workflow(**changed)), self.assertRaises(ValueError):
                ar.check_run("owner/core", 123, 2, "a" * 40)

    def test_live_run_can_supply_library_without_waiting_for_macos(self):
        with patch.object(ar, "api", return_value=workflow()):
            self.assertEqual(ar.check_run("owner/core", 123, 2)["status"], "in_progress")
        self.assertTrue(ar.check_jobs([job("libbox"), job("macos", "in_progress", None)], ["libbox"]))

    def test_ios_does_not_wait_for_or_accept_macos_as_its_gate(self):
        jobs = [job("libbox"), job("ios"), job("macos", conclusion="failure")]
        self.assertTrue(ar.check_jobs(jobs, ["libbox", "ios"]))
        with self.assertRaises(ValueError):
            ar.check_jobs(jobs, ["libbox", "macos"])

    def test_pending_missing_jobs_wait_but_terminal_missing_fails(self):
        self.assertFalse(ar.check_jobs([job("libbox")], ["libbox", "ios"]))
        self.assertFalse(ar.check_jobs([job("ios", "in_progress", None)], ["ios"]))
        with self.assertRaises(ValueError):
            ar.check_jobs([job("libbox")], ["libbox", "ios"], terminal=True)

    def test_job_failures_skips_and_duplicates_are_not_success(self):
        for conclusion in ("failure", "cancelled", "skipped", "timed_out", None):
            with self.subTest(conclusion=conclusion), self.assertRaises(ValueError):
                ar.check_jobs([job("ios", conclusion=conclusion)], ["ios"])
        with self.assertRaises(ValueError):
            ar.check_jobs([job("ios"), job("ios (duplicate)")], ["ios"])

    def test_manifest_identity_includes_version_and_attempt(self):
        for key in ("parent_sha", "jj_version", "run_id", "run_attempt"):
            with self.subTest(key=key), self.assertRaises(ValueError):
                ar.verify_manifest(dict(manifest(), **{key: "wrong"}), candidate())

    def test_bind_preserves_payload_hash_and_binds_client(self):
        with tempfile.TemporaryDirectory() as tmp:
            cp, mp = Path(tmp) / "candidate.json", Path(tmp) / "manifest.json"
            ar.write_json(cp, candidate())
            original = manifest()
            del original["apple_release"]
            original["artifact_sha256"] = "unchanged"
            ar.write_json(mp, original)
            ar.bind(argparse.Namespace(candidate=cp, manifest=mp))
            self.assertEqual(ar.read_json(mp)["artifact_sha256"], "unchanged")
            self.assertEqual(ar.read_json(mp)["apple_release"], candidate())

    def test_build_version_uses_frozen_release_without_a_tag(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "candidate.json"
            c = candidate()
            ar.write_json(path, c)
            args = argparse.Namespace(candidate=path)
            read_text = Path.read_text

            def read_file(file, *args, **kwargs):
                if file == Path("release/JIEJIE_VERSION"):
                    return "0.1.36\n"
                return read_text(file, *args, **kwargs)

            with patch.object(Path, "read_text", read_file), \
                 patch.object(ar, "run", return_value=c["parent_sha"]) as git, \
                 patch("sys.stdout", new_callable=io.StringIO) as output:
                ar.build_version(args)
                self.assertEqual(output.getvalue(), "0.1.36\n")
                git.assert_called_once_with("git", "rev-parse", "HEAD")

                ar.write_json(path, dict(c, jj_version="0.1.35", release_tag="v0.1.35"))
                with self.assertRaisesRegex(ValueError, "checkout's release version"):
                    ar.build_version(args)

                ar.write_json(path, dict(c, parent_sha="c" * 40))
                with self.assertRaisesRegex(ValueError, "different core commit"):
                    ar.build_version(args)

    def test_release_rejects_newest_run_substitution_and_requires_pin(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "manifest.json"
            ar.write_json(path, manifest())
            for rid, attempt, repo in (("", "", "owner/core"), ("124", "2", "owner/core"),
                                       ("123", "3", "owner/core"), ("123", "2", "other/core")):
                with self.subTest(rid=rid, attempt=attempt, repo=repo), self.assertRaises(ValueError):
                    ar.verify_release(argparse.Namespace(manifest=path, run_id=rid, attempt=attempt, repo=repo))
            ar.verify_release(argparse.Namespace(manifest=path, run_id="123", attempt="2", repo="owner/core"))

    def test_unpinned_historical_release_remains_supported(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "manifest.json"
            ar.write_json(path, {})
            args = argparse.Namespace(manifest=path, run_id="", attempt="", repo="")
            ar.verify_release(args)
            args.run_id = "123"
            with self.assertRaises(ValueError):
                ar.verify_release(args)

    def test_legacy_release_uses_frozen_apple_source_and_refuses_wrong_version(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "manifest.json"
            ar.write_json(path, manifest())
            args = argparse.Namespace(manifest=path, sha="a" * 40, version="0.1.36", repo="owner/core",
                                      apple_repository="https://github.com/owner/apple")
            with patch("sys.stdout", new_callable=io.StringIO) as output:
                ar.client_sha(args)
                self.assertEqual(output.getvalue().strip(), "b" * 40)
            args.version = "0.1.35"
            with self.assertRaises(ValueError):
                ar.client_sha(args)

    def test_tag_resolution_uses_peeled_commit(self):
        c = candidate()
        annotated = f"{'c' * 40}\trefs/tags/v0.1.36\n{'a' * 40}\trefs/tags/v0.1.36^{{}}"
        with patch.object(ar, "run", return_value=annotated):
            self.assertTrue(ar.tag_matches(".", c))
        with patch.object(ar, "run", return_value=""):
            self.assertFalse(ar.tag_matches(".", c))
        with patch.object(ar, "run", return_value=f"{'c' * 40}\trefs/tags/v0.1.36"), self.assertRaises(ValueError):
            ar.tag_matches(".", c)

    def test_artifact_selection_refuses_expired_and_duplicate(self):
        for entries in ([dict(name="lib", expired=True)], [dict(name="lib"), dict(name="lib")]):
            with patch.object(ar, "api", return_value=dict(total_count=len(entries), artifacts=entries)), self.assertRaises(ValueError):
                ar.artifact("owner/core", 123, "lib")

    def test_download_by_id_refuses_zip_traversal(self):
        for name in ("../outside", "nested/file", "..\\outside"):
            data = io.BytesIO()
            with zipfile.ZipFile(data, "w") as z:
                z.writestr(name, "bad")
            def downloaded(*args, **kwargs):
                kwargs["stdout"].write(data.getvalue())
            with tempfile.TemporaryDirectory() as tmp, patch.object(ar.subprocess, "run", side_effect=downloaded), self.assertRaises(ValueError):
                ar.download("owner/core", dict(id=7), tmp)

    def test_wait_timeout_is_bounded(self):
        with patch.object(ar.time, "monotonic", side_effect=[0, 100]), self.assertRaises(ValueError):
            ar.wait_for("test", lambda: False, 1, 30)

    def test_follow_never_runs_on_windows_or_dispatches(self):
        with patch.object(ar.sys, "platform", "win32"), self.assertRaises(ValueError):
            ar.follow(argparse.Namespace())

    def test_follow_builds_isolated_frozen_source_while_other_jobs_are_running(self):
        with tempfile.TemporaryDirectory() as tmp:
            controller = Path(tmp)
            calls = []
            def command(*args, **kwargs):
                calls.append(args)
                if args[:3] == ("git", "rev-parse", "--show-toplevel"):
                    return str(controller)
                if args[:3] == ("gh", "repo", "view"):
                    self.assertEqual(args[3], "https://github.com/owner/core.git")
                    return "owner/core"
                if args[:4] == ("git", "remote", "get-url", "origin"):
                    return "https://github.com/owner/core.git"
                if args[:3] == ("git", "worktree", "add"):
                    root = Path(args[4])
                    (root / "release").mkdir(parents=True)
                    (root / "release/JIEJIE_VERSION").write_text("0.1.36\n")
                if args[:2] == ("bash", "scripts/ci/apple-client-source.sh"):
                    return "clients/apple"
                return ""
            def downloaded(repo, item, target):
                target = Path(target)
                target.mkdir(parents=True)
                if item["id"] == 7:
                    ar.write_json(target / "apple-release.json", candidate())
                else:
                    ar.write_json(target / "manifest.json", dict(manifest(), artifact_sha256="hash"))
            def subprocess_run(args, **kwargs):
                calls.append(tuple(args))
                if len(args) > 2 and str(args[1]).endswith("apple-tf-receipt.py"):
                    self.assertIn(args[2], ("prepare", "finish"))
                    if args[2] == "prepare":
                        decision = Path(args[args.index("--state-out") + 1])
                        ar.write_json(decision, {"decision": {"action": "sign"}})
                    return
                if args[1] == "scripts/release-apple.sh":
                    self.assertEqual(args[-1], "testflight-ios")
                    self.assertEqual(kwargs["env"]["APPLE_CLIENT_REF"], "b" * 40)
                    self.assertEqual(kwargs["env"]["APPLE_USE_PREBUILT_LIBBOX"], "1")
                    self.assertTrue(Path(kwargs["env"]["APPLE_RELEASE_CONTEXT"]).exists())
            args = argparse.Namespace(run_id=123, repo=None, platform="ios", interval=1, timeout=10)
            with patch.object(ar.sys, "platform", "darwin"), patch.object(ar, "run", side_effect=command), \
                 patch.object(ar, "check_run", return_value=workflow()), patch.object(ar, "tag_matches", return_value=False), \
                 patch.object(ar, "artifact", side_effect=[dict(id=7), dict(id=8)]), \
                 patch.object(ar, "jobs_for", return_value=[job("libbox"), job("ios", "in_progress", None), job("macos", "in_progress", None)]), \
                 patch.object(ar, "download", side_effect=downloaded), patch.object(ar.subprocess, "run", side_effect=subprocess_run):
                ar.follow(args)
            self.assertTrue(any(call[:3] == ("git", "worktree", "add") for call in calls))
            self.assertFalse(any("workflow" in call or "push" in call for call in calls))
            gate_calls = [call for call in calls
                          if any("apple-tf-gate.py" in str(argument) for argument in call)]
            self.assertEqual(len(gate_calls), 2, "follow must call the write gate before and after")
            self.assertTrue(all("authorize" in call for call in gate_calls))
            helper_calls = [call for call in calls
                            if any("apple-tf-receipt.py" in str(argument) for argument in call)]
            self.assertEqual(len(helper_calls), 2,
                             "follow must prepare and finish the durable receipt")
            self.assertEqual([call[2] for call in helper_calls], ["prepare", "finish"])
            self.assertTrue(list((controller / "build/apple-follow").glob("*/published.json")))
            self.assertFalse(list((controller / "build/apple-follow").glob("*.lock")))

    def test_upload_waits_for_ios_and_tag_then_rechecks_local_source(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            lib = root / "build/apple-follow-libbox"
            lib.mkdir(parents=True)
            (lib / "Libbox.tar.gz").write_bytes(b"library")
            digest = hashlib.sha256(b"library").hexdigest()
            ar.write_json(lib / "manifest.json", dict(manifest(), artifact_sha256=digest))
            context = root / "context.json"
            ar.write_json(context, dict(candidate=candidate(), platforms=["ios"], build_number="456",
                                        artifact_sha256=digest, timeout=100, interval=1))
            def waited(label, poll, *_):
                self.assertFalse(poll())  # CI passed but tag not created yet.
                self.assertTrue(poll())
            with patch.object(ar.Path, "cwd", return_value=root), patch.object(ar, "verify_local") as local, \
                 patch.object(ar, "check_run", return_value=workflow()), \
                 patch.object(ar, "jobs_for", return_value=[job("libbox"), job("ios"), job("macos", "in_progress", None)]), \
                 patch.object(ar, "tag_matches", side_effect=[False, True]), patch.object(ar, "wait_for", side_effect=waited), \
                 patch.dict(os.environ, APPLE_BUILD_NUMBER="456"):
                ar.upload_gate(argparse.Namespace(context=context, platform="ios"))
                self.assertEqual(local.call_count, 2)
            # Tampered bytes are rejected before any CI polling or upload can happen.
            (lib / "Libbox.tar.gz").write_bytes(b"tampered")
            with patch.object(ar.Path, "cwd", return_value=root), patch.object(ar, "verify_local"), \
                 patch.dict(os.environ, APPLE_BUILD_NUMBER="456"), self.assertRaises(ValueError):
                ar.upload_gate(argparse.Namespace(context=context, platform="ios"))


class CandidateVerifyTests(unittest.TestCase):
    """The frozen TestFlight candidate source: pure verification, no signing or upload."""

    KERNEL = "a" * 40
    APPLE = "b" * 40
    IDENTITY_NAME = f"jiejiebox-apple-release-{KERNEL}"
    LIBBOX_NAME = f"jiejiebox-libbox-{KERNEL}"

    def candidate_identity(self, **changes):
        c = candidate()
        c.update(apple_client_sha=self.APPLE, build_ios=True, build_macos=False)
        c.update(changes)
        return c

    def candidate_manifest(self, identity, data):
        return dict(
            schema_version=2, parent_sha=identity["parent_sha"], jj_version=identity["jj_version"],
            run_id=str(identity["run_id"]), run_attempt=str(identity["run_attempt"]),
            artifact="Libbox.tar.gz", artifact_sha256=hashlib.sha256(data).hexdigest(),
            apple_release=copy.deepcopy(identity))

    def candidate_run(self, **changes):
        r = dict(id=123, run_attempt=2, path=ar.WORKFLOW, event="workflow_dispatch",
                 head_sha=self.KERNEL, head_repository=dict(full_name="owner/core"),
                 head_branch="testing", status="completed", conclusion="success")
        r.update(changes)
        return r

    def artifacts(self):
        return [
            dict(id=1, name=self.IDENTITY_NAME, expired=False,
                 workflow_run=dict(id=123, head_sha=self.KERNEL)),
            dict(id=2, name=self.LIBBOX_NAME, expired=False,
                 workflow_run=dict(id=123, head_sha=self.KERNEL)),
        ]

    def verify(self, tmp, *, run=None, jobs=None, artifacts=None, identity=None,
               manifest_doc=None, tar_bytes=b"libbox-bytes", args_changes=None, branch_state="ok"):
        identity = identity if identity is not None else self.candidate_identity()
        if manifest_doc is None:
            manifest_doc = self.candidate_manifest(identity, tar_bytes)
        run_doc = run if run is not None else self.candidate_run()
        jobs_doc = jobs if jobs is not None else [
            job("libbox"), job("ios"), job("macos", conclusion="skipped")]
        artifacts_doc = artifacts if artifacts is not None else self.artifacts()

        def api(_repo, suffix):
            if suffix == "git/ref/heads/testing":
                if branch_state == "missing":
                    raise subprocess.CalledProcessError(1, ["gh", "api", suffix])
                if branch_state == "wrong":
                    return dict(ref="refs/heads/other", object=dict(type="commit", sha=self.KERNEL))
                if branch_state == "tag":
                    return dict(ref="refs/heads/testing", object=dict(type="tag", sha=self.KERNEL))
                return dict(ref="refs/heads/testing", object=dict(type="commit", sha=self.KERNEL))
            if suffix == "actions/runs/123":
                return run_doc
            if suffix == "actions/runs/123/attempts/2/jobs?per_page=100":
                return dict(total_count=len(jobs_doc), jobs=jobs_doc)
            if suffix == "actions/runs/123/artifacts?per_page=100":
                return dict(total_count=len(artifacts_doc), artifacts=artifacts_doc)
            raise AssertionError(f"unexpected API read: {suffix}")

        def download(_repo, item, target):
            target = Path(target)
            target.mkdir(parents=True, exist_ok=True)
            if item["name"] == self.IDENTITY_NAME:
                ar.write_json(target / "apple-release.json", identity)
            else:
                ar.write_json(target / "manifest.json", manifest_doc)
                (target / "Libbox.tar.gz").write_bytes(tar_bytes)

        args = dict(repo="owner/core", run_id=123, attempt=2, kernel_sha=self.KERNEL,
                    apple_client_sha=self.APPLE, ref="testing", platform="ios",
                    apple_repository="https://github.com/owner/apple",
                    download_dir=str(Path(tmp) / "candidate"))
        args.update(args_changes or {})
        with patch.object(ar, "api", side_effect=api), \
             patch.object(ar, "download", side_effect=download), \
             patch.object(ar, "run", side_effect=AssertionError("verify-candidate must not shell out")):
            return ar.verify_candidate(argparse.Namespace(**args))

    def test_positive_candidate_verifies_identity_jobs_and_bytes(self):
        with tempfile.TemporaryDirectory() as tmp:
            context = self.verify(tmp)
            self.assertEqual(context["run_id"], 123)
            self.assertEqual(context["run_attempt"], 2)
            self.assertEqual(context["kernel_sha"], self.KERNEL)
            self.assertEqual(context["apple_client_sha"], self.APPLE)
            self.assertEqual(context["jj_version"], "0.1.36")
            self.assertEqual(context["platform"], "ios")
            written = ar.read_json(Path(tmp) / "candidate/candidate.json")
            self.assertEqual(written, context)

    def test_candidate_rejects_wrong_workflow_repo_ref_event_attempt_or_state(self):
        changes = [
            dict(path=".github/workflows/other.yml"),
            dict(event="push"),
            dict(head_repository=dict(full_name="fork/core")),
            dict(head_branch="main"),
            dict(head_sha="c" * 40),
            dict(run_attempt=3),
            dict(id=456),
            dict(status="in_progress"),
            dict(conclusion="failure"),
            dict(conclusion="cancelled"),
        ]
        for change in changes:
            with self.subTest(change=change), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaises(ValueError):
                self.verify(tmp, run=self.candidate_run(**change))

    def test_candidate_rejects_untrusted_feature_branch_even_when_run_matches_the_input(self):
        # The X01 counterexample: a run actually dispatched on an unreviewed feature branch and
        # --producer-ref naming that same branch. Equality with run.head_branch is not trust.
        with tempfile.TemporaryDirectory() as tmp, \
             self.assertRaisesRegex(ValueError, "not a trusted candidate producer ref"):
            self.verify(tmp, run=self.candidate_run(head_branch="feature/unreviewed"),
                        args_changes={"ref": "feature/unreviewed"})

    def test_candidate_producer_ref_allowlist_is_the_maintenance_branch_only(self):
        self.assertEqual(ar.CANDIDATE_TRUSTED_REFS, frozenset({"testing"}))
        self.assertNotIn("feature/unreviewed", ar.CANDIDATE_TRUSTED_REFS)

    def test_candidate_rejects_missing_or_non_commit_producer_branch(self):
        for state in ("missing", "wrong", "tag"):
            with self.subTest(state=state), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaises(ValueError):
                self.verify(tmp, branch_state=state)

    def test_candidate_rejects_green_run_with_skipped_or_failed_ios_or_libbox(self):
        cases = [
            [job("libbox"), job("ios", conclusion="skipped"), job("macos", conclusion="skipped")],
            [job("libbox", conclusion="skipped"), job("ios"), job("macos", conclusion="skipped")],
            [job("ios"), job("macos", conclusion="skipped")],
            [job("libbox"), job("macos", conclusion="skipped")],
            [job("libbox"), job("ios", conclusion="failure")],
            [job("libbox"), job("ios", "in_progress", None)],
            [job("libbox"), job("ios"), job("ios (duplicate)")],
        ]
        for jobs in cases:
            with self.subTest(jobs=jobs), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaises(ValueError):
                self.verify(tmp, jobs=jobs)

    def test_candidate_rejects_missing_expired_duplicate_or_foreign_artifacts(self):
        identity_only = [dict(self.artifacts()[0])]
        libbox_only = [dict(self.artifacts()[1])]
        expired_identity = [dict(self.artifacts()[0], expired=True), self.artifacts()[1]]
        expired_libbox = [self.artifacts()[0], dict(self.artifacts()[1], expired=True)]
        duplicate = [self.artifacts()[0], self.artifacts()[1], dict(self.artifacts()[1], id=3)]
        other_run = [dict(self.artifacts()[0], workflow_run=dict(id=999, head_sha=self.KERNEL)),
                     self.artifacts()[1]]
        other_sha = [self.artifacts()[0],
                     dict(self.artifacts()[1], workflow_run=dict(id=123, head_sha="c" * 40))]
        for artifacts in (identity_only, libbox_only, expired_identity, expired_libbox,
                          duplicate, other_run, other_sha):
            with self.subTest(artifacts=artifacts), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaises(ValueError):
                self.verify(tmp, artifacts=artifacts)

    def test_candidate_rejects_identity_mismatches(self):
        changes = [
            dict(run_attempt=1),                 # old attempt, even if the run id matches
            dict(parent_sha="c" * 40),            # wrong kernel commit
            dict(apple_client_sha="c" * 40),      # wrong Apple client pin
            dict(repository="fork/core"),
            dict(apple_client_repository="https://github.com/other/apple"),
            dict(build_macos=True),               # not an iOS-only producer run
            dict(build_ios=False),
            dict(jj_version="0.1.35"),            # version/tag contradiction
        ]
        for change in changes:
            with self.subTest(change=change), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaises(ValueError):
                self.verify(tmp, identity=self.candidate_identity(**change))

    def test_candidate_allows_a_wrong_identity_artifact_attempt_only_when_it_matches(self):
        # The artifact metadata has no attempt field; the content must bind the requested attempt.
        with tempfile.TemporaryDirectory() as tmp:
            identity = self.candidate_identity(run_attempt=2)
            self.assertEqual(self.verify(tmp, identity=identity)["run_attempt"], 2)
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(ValueError):
                self.verify(tmp, identity=self.candidate_identity(run_attempt=1))

    def test_candidate_rejects_manifest_identity_and_actual_byte_mismatch(self):
        identity = self.candidate_identity()
        good = self.candidate_manifest(identity, b"libbox-bytes")
        bad_docs = [
            dict(good, parent_sha="c" * 40),
            dict(good, jj_version="0.1.35"),
            dict(good, run_id="999"),
            dict(good, run_attempt="1"),
            dict(good, artifact_sha256="0" * 64),
            dict(good, artifact="../../outside"),
            dict(good, artifact="missing.tar.gz"),
            dict(good, schema_version=1),
            dict(good, apple_release=self.candidate_identity(apple_client_sha="c" * 40)),
        ]
        for manifest_doc in bad_docs:
            with self.subTest(manifest=manifest_doc), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaises(ValueError):
                self.verify(tmp, manifest_doc=manifest_doc)
        # Manifest hash untouched, real bytes tampered.
        with tempfile.TemporaryDirectory() as tmp, self.assertRaises(ValueError):
            self.verify(tmp, manifest_doc=good, tar_bytes=b"tampered-bytes")

    def test_candidate_rejects_bad_inputs_before_any_api_call(self):
        changes = [
            dict(platform="macos"), dict(platform="both"),
            dict(kernel_sha="A" * 40), dict(kernel_sha="a" * 39), dict(kernel_sha=""),
            dict(apple_client_sha="B" * 40), dict(apple_client_sha=""),
            dict(run_id=0), dict(run_id=-1), dict(attempt=0), dict(attempt=-1),
            dict(ref=""), dict(ref="bad ref"), dict(repo="not-a-repo"),
            dict(ref="feature/unreviewed"),
        ]
        for change in changes:
            with self.subTest(change=change), tempfile.TemporaryDirectory() as tmp:
                values = dict(
                    repo="owner/core", run_id=123, attempt=2, kernel_sha=self.KERNEL,
                    apple_client_sha=self.APPLE, ref="testing", platform="ios",
                    apple_repository="https://github.com/owner/apple",
                    download_dir=str(Path(tmp) / "candidate"))
                values.update(change)
                with patch.object(ar, "api", side_effect=AssertionError("API called before input check")), \
                     self.assertRaises(ValueError):
                    ar.verify_candidate(argparse.Namespace(**values))


class CandidateEvidenceTests(unittest.TestCase):
    """The latest-attempt rule for the candidate producer, in addition to pinned tuple checks."""

    KERNEL = "a" * 40
    APPLE = "b" * 40

    def run_doc(self, run_id=123, attempt=2, updated="2026-01-02T00:00:00Z", **changes):
        r = dict(id=run_id, run_attempt=attempt, run_number=run_id, path=ar.WORKFLOW,
                 event="workflow_dispatch", head_sha=self.KERNEL,
                 head_repository=dict(full_name="owner/core"), head_branch="testing",
                 status="completed", conclusion="success", created_at="2026-01-01T00:00:00Z",
                 run_started_at="2026-01-01T00:00:01Z", updated_at=updated)
        r.update(changes)
        return r

    def evidence(self, tmp, runs, jobs=None):
        jobs_doc = jobs if jobs is not None else [
            job("libbox"), job("ios"), job("macos", conclusion="skipped")]

        def api(_repo, suffix):
            if suffix == "git/ref/heads/testing":
                return dict(ref="refs/heads/testing", object=dict(type="commit", sha=self.KERNEL))
            if suffix == "actions/workflows/client-apple.yml/runs?head_sha=" + self.KERNEL + "&per_page=100":
                return dict(total_count=len(runs), workflow_runs=runs)
            if suffix == "actions/runs/123":
                return next(r for r in runs if r["id"] == 123)
            if suffix == "actions/runs/123/attempts/2/jobs?per_page=100":
                return dict(total_count=len(jobs_doc), jobs=jobs_doc)
            raise AssertionError(f"unexpected API read: {suffix}")

        args = argparse.Namespace(repo="owner/core", kernel_sha=self.KERNEL, run_id=123, attempt=2,
                                  apple_client_sha=self.APPLE, ref="testing",
                                  out=str(Path(tmp) / "candidate-evidence.json"))
        with patch.object(ar, "api", side_effect=api):
            return ar.candidate_evidence(args)

    def test_positive_pinned_run_is_the_latest_success_and_output_is_auditable(self):
        runs = [
            self.run_doc(100, 1, updated="2026-01-01T00:05:00Z"),
            self.run_doc(123, 2, updated="2026-01-02T00:00:00Z"),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            result = self.evidence(tmp, runs)
            self.assertTrue(result["latest_at_kernel"])
            self.assertEqual(result["run_id"], 123)
            self.assertEqual(result["run_attempt"], 2)
            self.assertEqual(result["apple_client_sha"], self.APPLE)
            written = ar.read_json(Path(tmp) / "candidate-evidence.json")
            self.assertEqual(written["kind"], "testflight-candidate-evidence")
            self.assertEqual(written["head_branch"], "testing")

    def test_newer_failed_or_cancelled_same_sha_run_revokes_the_pinned_green(self):
        for conclusion in ("failure", "cancelled", "timed_out"):
            runs = [
                self.run_doc(123, 2, updated="2026-01-02T00:00:00Z"),
                self.run_doc(200, 1, updated="2026-01-03T00:00:00Z", conclusion=conclusion),
            ]
            with self.subTest(conclusion=conclusion), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaisesRegex(ValueError, "latest client-apple run"):
                self.evidence(tmp, runs)

    def test_newer_in_flight_same_sha_run_revokes_the_pinned_green(self):
        runs = [
            self.run_doc(123, 2, updated="2026-01-02T00:00:00Z"),
            self.run_doc(200, 1, updated="2026-01-03T00:00:00Z", status="in_progress",
                         conclusion=None),
        ]
        with tempfile.TemporaryDirectory() as tmp, \
             self.assertRaisesRegex(ValueError, "later failure/cancelled/in-flight"):
            self.evidence(tmp, runs)

    def test_newer_success_or_new_attempt_makes_the_pinned_tuple_stale(self):
        cases = [
            [self.run_doc(123, 2, updated="2026-01-02T00:00:00Z"),
             self.run_doc(200, 1, updated="2026-01-03T00:00:00Z")],
            [self.run_doc(123, 3, updated="2026-01-03T00:00:00Z")],
        ]
        for runs in cases:
            with self.subTest(runs=[(r["id"], r["run_attempt"]) for r in runs]), \
                 tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaisesRegex(ValueError, "pinned client-apple run .* is stale"):
                self.evidence(tmp, runs)

    def test_latest_attempt_ordering_is_by_update_time_not_the_first_row(self):
        # The older run is first in the list and has the larger numeric id; the updated time is the
        # fact that makes it older. A newer failure must win and revoke.
        runs = [
            self.run_doc(900, 1, updated="2026-01-01T00:00:00Z"),
            self.run_doc(123, 2, updated="2026-01-02T00:00:00Z"),
        ]
        runs[0]["conclusion"] = "failure"
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(self.evidence(tmp, runs)["run_id"], 123)
        runs.append(self.run_doc(901, 1, updated="2026-01-03T00:00:00Z", conclusion="failure"))
        with tempfile.TemporaryDirectory() as tmp, self.assertRaises(ValueError):
            self.evidence(tmp, runs)

    def test_pinned_latest_must_still_have_ios_and_libbox_success(self):
        runs = [self.run_doc(123, 2)]
        for bad_jobs, pattern in (
            ([job("libbox"), job("ios", conclusion="skipped"),
              job("macos", conclusion="skipped")], "iOS target job gate"),
            ([job("ios"), job("macos", conclusion="skipped")], "iOS target job gate"),
        ):
            with self.subTest(jobs=bad_jobs), tempfile.TemporaryDirectory() as tmp, \
                 self.assertRaisesRegex(ValueError, "iOS target job gate|job gate"):
                self.evidence(tmp, runs, jobs=bad_jobs)


if __name__ == "__main__":
    unittest.main(verbosity=2)
