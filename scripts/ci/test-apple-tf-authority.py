#!/usr/bin/env python3
"""Offline behavioural tests for E11 TestFlight authorization and per-platform receipts.

No GitHub calls, certificates, Apple credentials or uploads: subprocess/API boundaries are mocked.
"""
from __future__ import annotations

import argparse
import copy
import datetime as dt
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import zipfile

HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("apple_tf_gate", HERE / "apple-tf-gate.py")
gate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gate)
spec = importlib.util.spec_from_file_location("apple_tf_receipt", HERE / "apple-tf-receipt.py")
receipt = importlib.util.module_from_spec(spec)
spec.loader.exec_module(receipt)

REPO = "owner/core"
KERNEL = "a" * 40
APPLE = "b" * 40
VERSION = "0.1.67"
BUILD = "202612240230"
TAG = "v" + VERSION
NOW = "2026-12-24T02:40:00Z"
ASSETS = ["JiejieBox-0.1.67-arm64-v8a.apk", "JiejieBox-version-metadata.json",
          "JiejieBox-0.1.67-x86_64.apk", "Jiejiebox-v0.1.67-windows-x64.exe",
          "jiejie-ios-selfsign-unsigned-0.1.67.ipa",
          "jiejie-libbox-apple-0.1.67.tar.gz", "SHA256SUMS"]


def identity(source="release"):
    if source == "release":
        return receipt.make_identity(REPO, "release", VERSION, BUILD, KERNEL, kernel_tag=TAG)
    return receipt.make_identity(REPO, "candidate", VERSION, BUILD, KERNEL,
                                 apple_run_id=424242, apple_run_attempt=2,
                                 apple_client_sha=APPLE, producer_ref="testing")


def approval_record(**changes):
    record = {
        "schema": 1, "version": VERSION, "candidate_sha": KERNEL,
        "verdict": "pass", "reviewer": "reviewer", "review_source": "review",
        "workflows": ["kernel-release.yml", "apple-testflight.yml"],
        "client_plan": {"satelite": VERSION, "ios_testflight": VERSION,
                        "macos_testflight": VERSION},
    }
    record.update(changes)
    return record


def release_document(**changes):
    document = {
        "tagName": TAG, "isDraft": False, "isPrerelease": False,
        "publishedAt": "2026-12-24T02:00:00Z", "body": "Release notes for 0.1.67",
        "assets": [{"name": name} for name in ASSETS],
    }
    document.update(changes)
    return document


def evidence_document(**changes):
    rows = []
    for name in ("verify.yml", "release-contract-verify.yml", "native-macos.yml"):
        rows.append({"workflow": name, "decision": "passed", "run_id": 100, "run_attempt": 1,
                     "head_sha": KERNEL, "problem": ""})
    document = {"schema": 1, "kind": "live-evidence-state", "repo": REPO, "head_sha": KERNEL,
                "checked_at": NOW, "state": "passed", "problems": [], "workflows": rows}
    document.update(changes)
    return document


def asc_readback(**changes):
    document = {
        "schema": 1, "kind": "app-store-connect-build-readback", "checked_at": NOW,
        "app_id": "123456789", "bundle_id": "com.example.app", "platform": "IOS",
        "marketing_version": VERSION, "build_number": BUILD, "build_id": "build-1",
        "processing_state": "VALID", "internal_build_state": "IN_BETA_TESTING",
        "beta_group_ids": ["internal"],
    }
    document.update(changes)
    return document


class ApprovalAndEvidenceTests(unittest.TestCase):
    def test_approval_plan_covers_each_selected_platform(self):
        record = approval_record()
        gate.validate_approval_plan(record, VERSION, KERNEL, ["ios", "macos"])
        gate.validate_approval_plan(record, VERSION, KERNEL, ["ios"])
        gate.validate_approval_plan(record, VERSION, KERNEL, ["macos"])

    def test_old_approval_without_apple_testflight_scope_is_not_broadened(self):
        record = approval_record(workflows=["kernel-release.yml"])
        with self.assertRaisesRegex(gate.GateError, "do not cover apple-testflight.yml"):
            gate.validate_approval_plan(record, VERSION, KERNEL, ["ios"])

    def test_client_plan_is_checked_per_platform_not_just_presence(self):
        ios_only = approval_record(client_plan={"satelite": VERSION, "ios_testflight": VERSION})
        gate.validate_approval_plan(ios_only, VERSION, KERNEL, ["ios"])
        with self.assertRaisesRegex(gate.GateError, "macos_testflight"):
            gate.validate_approval_plan(ios_only, VERSION, KERNEL, ["macos"])
        with self.assertRaisesRegex(gate.GateError, "macos_testflight"):
            gate.validate_approval_plan(ios_only, VERSION, KERNEL, ["ios", "macos"])
        macos_only = approval_record(client_plan={"macos_testflight": VERSION})
        gate.validate_approval_plan(macos_only, VERSION, KERNEL, ["macos"])
        with self.assertRaisesRegex(gate.GateError, "ios_testflight"):
            gate.validate_approval_plan(macos_only, VERSION, KERNEL, ["ios"])
        wrong = approval_record(client_plan={"ios_testflight": "0.1.66",
                                             "macos_testflight": VERSION})
        with self.assertRaisesRegex(gate.GateError, "ios_testflight"):
            gate.validate_approval_plan(wrong, VERSION, KERNEL, ["ios"])

    def test_approval_must_match_version_and_candidate_exactly(self):
        with self.assertRaisesRegex(gate.GateError, "version"):
            gate.validate_approval_plan(approval_record(version="0.1.66"), VERSION, KERNEL, ["ios"])
        with self.assertRaisesRegex(gate.GateError, "candidate"):
            gate.validate_approval_plan(approval_record(candidate_sha="c" * 40), VERSION, KERNEL,
                                        ["ios"])

    def test_evidence_state_must_be_strictly_passed_at_the_same_commit(self):
        summary = gate.validate_evidence_state(evidence_document(), KERNEL)
        self.assertEqual(summary["state"], "passed")
        self.assertEqual([row["workflow"] for row in summary["workflows"]],
                         list(gate.SOURCE_GATES))
        for changes in (
            dict(state="failed"),
            dict(state="pending"),
            dict(state="missing"),
            dict(head_sha="c" * 40),
            dict(workflows=[dict(row, decision="failed", problem="new failure")
                            for row in evidence_document()["workflows"]]),
            dict(workflows=evidence_document()["workflows"][:-1]),
        ):
            with self.subTest(changes=changes), self.assertRaises(gate.GateError):
                gate.validate_evidence_state(evidence_document(**changes), KERNEL)

    def test_evidence_state_rejects_missing_run_attempt_and_skipped_row(self):
        rows = evidence_document()["workflows"]
        rows[0] = dict(rows[0], run_attempt=None)
        with self.assertRaisesRegex(gate.GateError, "run/attempt"):
            gate.validate_evidence_state(evidence_document(workflows=rows), KERNEL)
        rows = evidence_document()["workflows"]
        rows[1] = dict(rows[1], decision="pending")
        with self.assertRaisesRegex(gate.GateError, "pending"):
            gate.validate_evidence_state(evidence_document(workflows=rows), KERNEL)


class FormalSourceTests(unittest.TestCase):
    def test_full_public_release_contract_is_required(self):
        summary = gate.validate_release_asset_contract(release_document(), TAG, VERSION, ASSETS)
        self.assertEqual(summary["tagName"], TAG)
        self.assertIn("jiejie-libbox-apple-0.1.67.tar.gz", summary["assets"])

    def test_draft_prerelease_tag_and_empty_body_are_rejected(self):
        for changes, pattern in (
            (dict(isDraft=True), "draft"),
            (dict(isPrerelease=True), "prerelease"),
            (dict(tagName="v0.1.66"), "tagName"),
            (dict(body=""), "body is empty"),
            (dict(body="  \n\t "), "body is empty"),
            (dict(publishedAt=""), "publishedAt"),
        ):
            with self.subTest(changes=changes), self.assertRaisesRegex(gate.GateError, pattern):
                gate.validate_release_asset_contract(release_document(**changes), TAG, VERSION, ASSETS)

    def test_asset_set_is_exact_not_just_a_libbox_prefix(self):
        missing = [asset for asset in release_document()["assets"]
                   if asset["name"] != "JiejieBox-0.1.67-x86_64.apk"]
        with self.assertRaisesRegex(gate.GateError, "missing"):
            gate.validate_release_asset_contract(release_document(assets=missing), TAG, VERSION, ASSETS)
        extra = release_document()["assets"] + [{"name": "jiejie-libbox-apple-extra.tar.gz"}]
        with self.assertRaisesRegex(gate.GateError, "unexpected"):
            gate.validate_release_asset_contract(release_document(assets=extra), TAG, VERSION, ASSETS)
        with self.assertRaisesRegex(gate.GateError, "public asset contract"):
            gate.validate_release_asset_contract(release_document(), TAG, VERSION,
                                                 ["only-the-libbox"])

    def test_verify_release_uses_the_shared_contract_and_checks_tag_tree(self):
        def fake_git(_root, *args):
            if args[0] == "rev-parse":
                return KERNEL
            if args[0] == "show":
                self.assertEqual(args[1], f"{KERNEL}:release/JIEJIE_VERSION")
                return VERSION
            raise AssertionError(args)

        def fake_run(args, cwd=None, env=None):
            if args[:2] == ["git", "rev-parse"]:
                # No local tag: the manual fallback may be at the same commit detached.
                return subprocess.CompletedProcess(args, 1, "", "")
            self.assertIn("gh", args)
            return subprocess.CompletedProcess(args, 0, json.dumps(release_document()), "")

        with patch.object(gate, "_git", side_effect=fake_git), \
             patch.object(gate, "_run", side_effect=fake_run) as run, \
             patch.object(gate, "expected_asset_names", return_value=ASSETS) as expected:
            summary = gate.verify_release(REPO, TAG, VERSION, KERNEL)
        self.assertEqual(summary["version"], VERSION)
        expected.assert_called_once()
        self.assertTrue(any("gh" in call.args[0] for call in run.call_args_list))
        self.assertTrue(any("--json" in call.args[0] for call in run.call_args_list))
        # A tag tree version mismatch must be rejected before any API call.
        def fake_git_bad_version(_root, *args):
            if args[0] == "rev-parse":
                return KERNEL
            return "0.1.66"

        def fake_run_git_only(args, cwd=None, env=None):
            self.assertEqual(args[:2], ["git", "rev-parse"])
            return subprocess.CompletedProcess(args, 1, "", "")

        with patch.object(gate, "_git", side_effect=fake_git_bad_version), \
             patch.object(gate, "_run", side_effect=fake_run_git_only) as run, \
             patch.object(gate, "expected_asset_names") as expected:
            with self.assertRaisesRegex(gate.GateError, "JIEJIE_VERSION"):
                gate.verify_release(REPO, TAG, VERSION, KERNEL)
            self.assertTrue(all(call.args[0][:2] == ["git", "rev-parse"]
                                for call in run.call_args_list))
            expected.assert_not_called()


class AuthorizationOrchestrationTests(unittest.TestCase):
    def call(self, tmp, *, approval=None, evidence=None, candidate=None, source="release",
             platform="ios", **overrides):
        values = dict(repo=REPO, source=source, version=VERSION, candidate_sha=KERNEL,
                      platform=platform, out=str(Path(tmp) / "auth"), root=__import__("pathlib").Path(tmp),
                      apple_run_id="424242" if source == "candidate" else None,
                      apple_run_attempt="2" if source == "candidate" else None,
                      apple_client_sha=APPLE if source == "candidate" else "",
                      producer_ref="testing" if source == "candidate" else "")
        values.update(overrides)
        approval = approval if approval is not None else approval_record()
        evidence = evidence if evidence is not None else {"state": "passed"}
        candidate = candidate if candidate is not None else {"latest_at_kernel": True}
        evidence_effect = evidence if isinstance(evidence, Exception) else None
        candidate_effect = candidate if isinstance(candidate, Exception) else None
        with patch.object(gate, "_git", return_value=VERSION), \
             patch.object(gate, "_check_approval", return_value=approval) as check_approval, \
             patch.object(gate, "_check_evidence", **(
                 dict(side_effect=evidence_effect) if evidence_effect else dict(return_value=evidence)
             )) as check_evidence, \
             patch.object(gate, "_check_candidate_evidence", **(
                 dict(side_effect=candidate_effect) if candidate_effect
                 else dict(return_value=candidate)
             )) as check_candidate:
            try:
                result = gate.authorize(values.pop("repo"), values.pop("source"),
                                        values.pop("version"), values.pop("candidate_sha"),
                                        values.pop("platform"), values.pop("out"), **values)
                return result, check_approval, check_evidence, check_candidate
            except gate.GateError as error:
                auth = json.loads((Path(tmp) / "auth" / "authorization.json").read_text())
                return error, check_approval, check_evidence, check_candidate, auth

    def test_valid_release_and_candidate_authorizations_pass(self):
        with tempfile.TemporaryDirectory() as tmp:
            result, _, evidence, candidate = self.call(tmp)
            self.assertEqual(result["state"], "passed")
            evidence.assert_called_once()
            candidate.assert_not_called()
            self.assertTrue((Path(tmp) / "auth/authorization.json").is_file())
        with tempfile.TemporaryDirectory() as tmp:
            result, _, evidence, candidate = self.call(tmp, source="candidate")
            self.assertEqual(result["state"], "passed")
            evidence.assert_called_once()
            candidate.assert_called_once()

    def test_missing_or_mismatched_approval_fails_before_evidence_or_signing(self):
        for approval, pattern in (
            (gate.GateError("missing approval"), "missing approval"),
            (approval_record(workflows=["kernel-release.yml"]), "do not cover"),
            (approval_record(client_plan={"satelite": VERSION, "ios_testflight": VERSION}),
             "ios_testflight"),
        ):
            with tempfile.TemporaryDirectory() as tmp:
                if isinstance(approval, Exception):
                    with patch.object(gate, "_check_approval", side_effect=approval), \
                         patch.object(gate, "_git", return_value=VERSION), \
                         patch.object(gate, "_check_evidence") as check_evidence:
                        with self.assertRaisesRegex(gate.GateError, pattern):
                            gate.authorize(REPO, "release", VERSION, KERNEL, "ios",
                                           str(Path(tmp) / "auth"), root=Path(tmp))
                        check_evidence.assert_not_called()
                else:
                    with tempfile.TemporaryDirectory() as tmp2:
                        result, _, check_evidence, candidate, auth = self.call(
                            tmp2, approval=approval, platform="both")
                        self.assertIsInstance(result, gate.GateError)
                        self.assertRegex(str(result), "client_plan|do not cover")
                        check_evidence.assert_not_called()
                        candidate.assert_not_called()
                        self.assertEqual(auth["state"], "failed")
                        self.assertIn("error", auth)

    def test_candidate_requires_approval_and_rejects_macos_or_stale_producer(self):
        for platform in ("macos", "both"):
            with tempfile.TemporaryDirectory() as tmp, \
                 patch.object(gate, "_check_approval") as approval:
                with self.assertRaisesRegex(gate.GateError, "iOS-only"):
                    gate.authorize(REPO, "candidate", VERSION, KERNEL, platform,
                                   str(Path(tmp) / "auth"), apple_run_id=1,
                                   apple_run_attempt=2, apple_client_sha=APPLE,
                                   producer_ref="testing", root=Path(tmp))
                approval.assert_not_called()
        with tempfile.TemporaryDirectory() as tmp, \
             patch.object(gate, "_git", return_value=VERSION), \
             patch.object(gate, "_check_approval", side_effect=gate.GateError("no approval")), \
             patch.object(gate, "_check_evidence") as evidence:
            with self.assertRaisesRegex(gate.GateError, "no approval"):
                gate.authorize(REPO, "candidate", VERSION, KERNEL, "ios", str(Path(tmp) / "auth"),
                               apple_run_id=1, apple_run_attempt=2, apple_client_sha=APPLE,
                               producer_ref="testing", root=Path(tmp))
            evidence.assert_not_called()
        with tempfile.TemporaryDirectory() as tmp:
            err, _, _, _, auth = self.call(tmp, source="candidate",
                                           candidate=gate.GateError("stale producer"))
            self.assertIsInstance(err, gate.GateError)
            self.assertIn("stale producer", str(err))
            self.assertEqual(auth["state"], "failed")

    def test_later_failed_or_pending_evidence_revokes_an_existing_approval(self):
        for message in ("latest verify attempt failed", "latest contract attempt pending",
                        "latest native attempt missing"):
            with tempfile.TemporaryDirectory() as tmp:
                with patch.object(gate, "_git", return_value=VERSION), \
                     patch.object(gate, "_check_approval", return_value=approval_record()), \
                     patch.object(gate, "_check_evidence", side_effect=gate.GateError(message)):
                    with self.assertRaisesRegex(gate.GateError, message):
                        gate.authorize(REPO, "release", VERSION, KERNEL, "ios",
                                       str(Path(tmp) / "atomic"), root=Path(tmp))
                    failed = json.loads((Path(tmp) / "atomic" / "authorization.json").read_text())
                self.assertEqual(failed["state"], "failed")
                self.assertIn(message, failed["error"])


class ReceiptStateTests(unittest.TestCase):
    def new(self, source="release", platforms=("ios", "macos")):
        return receipt.new_receipt(identity(source), list(platforms))

    def test_new_receipt_does_not_claim_upload_or_processing(self):
        document = self.new()
        self.assertEqual(document["asc"]["state"], "not-checked")
        for platform in ("ios", "macos"):
            self.assertEqual(document["platforms"][platform]["state"], "not-uploaded")
        decision = receipt.decide(document, ["ios", "macos"])
        self.assertEqual(decision["action"], "sign")
        self.assertTrue(decision["needs_signing"])
        self.assertEqual(decision["platforms"]["ios"]["action"], "upload")
        self.assertIn("`not-checked`", receipt.summary_text(document))

    def test_upload_is_only_recorded_from_an_in_progress_attempt_and_cannot_be_downgraded(self):
        document = self.new()
        with self.assertRaisesRegex(receipt.ReceiptError, "only an in-progress upload"):
            receipt.mark_builder_state(document, "ios", "uploaded")
        receipt.record_intent(document, ["ios", "macos"])
        self.assertEqual(document["platforms"]["ios"]["state"], "uploading")
        receipt.mark_builder_state(document, "ios", "not-uploaded")
        receipt.mark_builder_state(document, "ios", "uploading")
        receipt.mark_builder_state(document, "ios", "uploaded", bundle_id="com.example.ios",
                                   upload_exit=0)
        self.assertEqual(document["platforms"]["ios"]["state"], "uploaded")
        self.assertEqual(document["platforms"]["ios"]["attempts"], 1)
        for state in ("uploading", "not-uploaded", "upload-uncertain"):
            with self.subTest(state=state), self.assertRaises(receipt.ReceiptError):
                receipt.mark_builder_state(document, "ios", state)
        decision = receipt.decide(document, ["ios", "macos"])
        self.assertEqual(decision["platforms"]["ios"]["action"], "skip-uploaded")
        self.assertEqual(decision["blocked"], ["macos"])
        self.assertEqual(decision["action"], "blocked")
        self.assertFalse(decision["needs_signing"])

    def test_partial_platform_success_retries_only_the_missing_platform(self):
        document = self.new()
        receipt.record_intent(document, ["ios", "macos"])
        receipt.mark_builder_state(document, "ios", "not-uploaded")
        receipt.mark_builder_state(document, "ios", "uploading")
        receipt.mark_builder_state(document, "ios", "uploaded", upload_exit=0)
        receipt.mark_builder_state(document, "macos", "not-uploaded")
        # macOS archive failed before uploading: its state is retryable, iOS is already accepted.
        decision = receipt.decide(document, ["ios", "macos"])
        self.assertEqual(decision["platforms"]["ios"]["action"], "skip-uploaded")
        self.assertEqual(decision["platforms"]["macos"]["action"], "upload")
        self.assertTrue(decision["needs_signing"])
        self.assertEqual(decision["blocked"], [])
        receipt.record_intent(document, ["ios", "macos"])
        self.assertEqual(document["platforms"]["ios"]["state"], "uploaded")  # untouched
        self.assertEqual(document["platforms"]["macos"]["state"], "uploading")
        receipt.mark_builder_state(document, "macos", "not-uploaded")
        receipt.mark_builder_state(document, "macos", "uploading")
        receipt.mark_builder_state(document, "macos", "uploaded", upload_exit=0)
        self.assertEqual(receipt.decide(document, ["ios", "macos"])["action"], "skip")
        self.assertFalse(receipt.decide(document, ["ios", "macos"])["needs_signing"])

    def test_uncertain_upload_blocks_and_never_retries_blindly(self):
        document = self.new()
        receipt.record_intent(document, ["ios"])
        receipt.mark_builder_state(document, "ios", "not-uploaded")
        receipt.mark_builder_state(document, "ios", "uploading")
        receipt.mark_builder_state(document, "ios", "upload-uncertain", upload_exit=1)
        decision = receipt.decide(document, ["ios"])
        self.assertEqual(decision["platforms"]["ios"]["action"], "block-upload-uncertain")
        self.assertEqual(decision["action"], "blocked")
        self.assertFalse(decision["needs_signing"])
        with self.assertRaisesRegex(receipt.ReceiptError, "refusing to start an upload"):
            receipt.mark_builder_state(document, "ios", "uploading")
        with self.assertRaisesRegex(receipt.ReceiptError, "unresolved upload state"):
            receipt.record_intent(document, ["ios"])

    def test_asc_evidence_distinguishes_processing_processed_and_internal_testing(self):
        cases = [
            (dict(processing_state="PROCESSING", internal_build_state=None), "processing",
             "skip-processing"),
            (dict(processing_state="VALID", internal_build_state="PROCESSING"), "processed",
             "skip-processed"),
            (dict(processing_state="VALID", internal_build_state="IN_BETA_TESTING"),
             "internal-testing", "skip-internal-testing"),
            (dict(processing_state="FAILED", internal_build_state="IN_BETA_TESTING"), "failed",
             "block-failed"),
            (dict(processing_state="INVALID", internal_build_state=None), "failed", "block-failed"),
        ]
        for changes, state, action in cases:
            document = self.new()
            evidence = asc_readback(**changes)
            raw = json.dumps(evidence).encode()
            receipt.import_asc_readback(document, evidence, raw)
            self.assertEqual(document["platforms"]["ios"]["state"], state, changes)
            self.assertEqual(document["asc"]["state"], "checked")
            self.assertEqual(receipt.action_for(document, "ios"), action)
            if state in ("processing", "processed", "internal-testing"):
                self.assertEqual(receipt.decide(document, ["ios"])["action"], "skip")
                self.assertFalse(receipt.decide(document, ["ios"])["needs_signing"])
        self.assertIn("not-uploaded", receipt.summary_text(self.new()))

    def test_asc_readback_must_match_identity_enum_and_time(self):
        for changes, pattern in (
            (dict(marketing_version="0.1.66"), "version"),
            (dict(build_number="202612240231"), "build"),
            (dict(processing_state="MAYBE"), "processing_state"),
            (dict(platform="WATCHOS"), "platform"),
            (dict(kind="other"), "app-store-connect-build-readback"),
            (dict(checked_at="yesterday"), "RFC 3339|checked_at"),
            (dict(build_id=""), "build_id"),
        ):
            document = self.new()
            evidence = asc_readback(**changes)
            with self.subTest(changes=changes), self.assertRaises(receipt.ReceiptError):
                receipt.import_asc_readback(document, evidence, json.dumps(evidence).encode())
        document = self.new()
        newer = asc_readback(checked_at="2026-12-24T03:00:00Z", processing_state="PROCESSING",
                             internal_build_state=None)
        receipt.import_asc_readback(document, newer, json.dumps(newer).encode())
        older = asc_readback(checked_at=NOW, processing_state="VALID")
        with self.assertRaisesRegex(receipt.ReceiptError, "older"):
            receipt.import_asc_readback(document, older, json.dumps(older).encode())

    def test_receipt_cannot_mix_sources_or_candidate_tuples(self):
        release_doc = self.new("release")
        with self.assertRaisesRegex(receipt.ReceiptError, "refusing to mix source paths"):
            receipt.validate_receipt(release_doc, identity("candidate"))
        candidate_doc = self.new("candidate", ("ios",))
        receipt.validate_receipt(candidate_doc, identity("candidate"))
        other = receipt.make_identity(REPO, "candidate", VERSION, BUILD, KERNEL,
                                      apple_run_id=424243, apple_run_attempt=2,
                                      apple_client_sha=APPLE, producer_ref="testing")
        with self.assertRaisesRegex(receipt.ReceiptError, "refusing to mix source paths"):
            receipt.validate_receipt(candidate_doc, other)

    def test_finalize_success_requires_uploaded_states_and_post_proof(self):
        document = self.new()
        receipt.record_intent(document, ["ios", "macos"])
        for platform in ("ios", "macos"):
            receipt.mark_builder_state(document, platform, "not-uploaded")
            receipt.mark_builder_state(document, platform, "uploading")
            receipt.mark_builder_state(document, platform, "uploaded", upload_exit=0)
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for stage in ("pre", "post"):
                auth = root / "auth" / stage
                auth.mkdir(parents=True)
                (auth / "authorization.json").write_text(json.dumps(
                    {"schema": 1, "kind": "testflight-authorization", "state": "passed",
                     "checked_at": NOW, "candidate_sha": KERNEL, "version": VERSION,
                     "platforms": ["ios", "macos"]}))
                (auth / "evidence-state.json").write_text(json.dumps(evidence_document()))
            receipt_path = root / "receipt.json"
            receipt.save_receipt(receipt_path, document)
            args = argparse.Namespace(receipt=str(receipt_path), version=VERSION,
                                      build_number=BUILD, platforms="both", workflow_run="777",
                                      attempt="1", sign_outcome="success",
                                      auth_dir=str(root / "auth"), out=str(root / "final"))
            self.assertEqual(receipt.finalize(args), 0)
            final = json.loads((root / "final/receipt.json").read_text())
            self.assertEqual(final["authorization"]["pre"]["state"], "passed")
            self.assertEqual(final["authorization"]["post"]["state"], "passed")
            self.assertTrue((root / "final/post-evidence-state.json").is_file())
            self.assertFalse(receipt.decide(final, ["ios", "macos"])["needs_signing"])

    def test_finalize_failure_converts_uploading_to_uncertain_and_keeps_the_good_platform(self):
        document = self.new()
        receipt.record_intent(document, ["ios", "macos"])
        receipt.mark_builder_state(document, "ios", "not-uploaded")
        receipt.mark_builder_state(document, "ios", "uploading")
        receipt.mark_builder_state(document, "ios", "uploaded", upload_exit=0)
        # macOS was interrupted after the pre-upload intent: still `uploading`.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            auth = root / "auth" / "pre"
            auth.mkdir(parents=True)
            (auth / "authorization.json").write_text(json.dumps(
                {"schema": 1, "kind": "testflight-authorization", "state": "passed",
                 "checked_at": NOW, "candidate_sha": KERNEL, "version": VERSION,
                 "platforms": ["ios", "macos"]}))
            receipt_path = root / "receipt.json"
            receipt.save_receipt(receipt_path, document)
            args = argparse.Namespace(receipt=str(receipt_path), version=VERSION,
                                      build_number=BUILD, platforms="both", workflow_run="777",
                                      attempt="1", sign_outcome="failure",
                                      auth_dir=str(root / "auth"), out=str(root / "final"))
            self.assertEqual(receipt.finalize(args), 0)
            final = json.loads((root / "final/receipt.json").read_text())
            self.assertEqual(final["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(final["platforms"]["macos"]["state"], "upload-uncertain")
            self.assertEqual(final["last_run"]["sign_outcome"], "failure")
            self.assertEqual(receipt.decide(final, ["ios", "macos"])["action"], "blocked")

    def test_finalize_success_fails_when_post_authorization_failed(self):
        document = self.new()
        receipt.record_intent(document, ["ios"])
        receipt.mark_builder_state(document, "ios", "not-uploaded")
        receipt.mark_builder_state(document, "ios", "uploading")
        receipt.mark_builder_state(document, "ios", "uploaded", upload_exit=0)
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            for stage, state in (("pre", "passed"), ("post", "failed")):
                auth = root / "auth" / stage
                auth.mkdir(parents=True)
                (auth / "authorization.json").write_text(json.dumps(
                    {"schema": 1, "kind": "testflight-authorization", "state": state,
                     "checked_at": NOW, "candidate_sha": KERNEL, "version": VERSION,
                     "platforms": ["ios"], "error": "later same-SHA failure"}))
            receipt_path = root / "receipt.json"
            receipt.save_receipt(receipt_path, document)
            args = argparse.Namespace(receipt=str(receipt_path), version=VERSION,
                                      build_number=BUILD, platforms="ios", workflow_run="777",
                                      attempt="1", sign_outcome="success",
                                      auth_dir=str(root / "auth"), out=str(root / "final"))
            self.assertEqual(receipt.finalize(args), 4)
            final = json.loads((root / "final/receipt.json").read_text())
            self.assertEqual(final["authorization"]["post"]["state"], "failed")
            self.assertEqual(final["platforms"]["ios"]["state"], "uploaded")


class ReceiptArtifactTests(unittest.TestCase):
    def test_artifact_names_bind_identity_run_attempt_and_phase(self):
        name = receipt.artifact_name(identity(), 777, 2, "post")
        self.assertTrue(name.startswith("testflight-receipt-release-0.1.67-202612240230-aaaaaaaaaaaa-"))
        self.assertTrue(name.endswith("-run777-attempt2-post"))
        self.assertEqual(receipt.artifact_prefix(identity()),
                         "testflight-receipt-release-0.1.67-202612240230-aaaaaaaaaaaa-")

    def test_load_prior_selects_newest_active_and_validates_workflow_and_identity(self):
        document = receipt.new_receipt(identity(), ["ios"])
        artifacts = [
            {"id": 10, "name": receipt.artifact_name(identity(), 700, 1, "pre"),
             "created_at": "2026-12-24T02:40:00Z", "expired": False, "workflow_run_id": 700},
            {"id": 12, "name": receipt.artifact_name(identity(), 700, 1, "post"),
             "created_at": "2026-12-24T02:50:00Z", "expired": False, "workflow_run_id": 700},
            {"id": 20, "name": receipt.artifact_name(identity(), 800, 1, "pre"),
             "created_at": "2026-12-24T03:00:00Z", "expired": True, "workflow_run_id": 800},
        ]
        with patch.object(receipt, "list_receipt_artifacts", return_value=artifacts), \
             patch.object(receipt, "validate_artifact_workflow") as validate, \
             patch.object(receipt, "download_receipt", return_value=document) as download:
            loaded = receipt.load_prior_receipt(REPO, identity())
        self.assertEqual(loaded["identity"], identity())
        validate.assert_called_once_with(REPO, 700)
        self.assertEqual(download.call_args.args[1]["id"], 12)
        # Expired-only history blocks instead of silently allowing a duplicate upload.
        with patch.object(receipt, "list_receipt_artifacts", return_value=[artifacts[2]]), \
             patch.object(receipt, "validate_artifact_workflow"), \
             patch.object(receipt, "download_receipt") as download:
            with self.assertRaisesRegex(receipt.ReceiptError, "expired"):
                receipt.load_prior_receipt(REPO, identity())
            download.assert_not_called()
        # No matching receipt is a new build, not a guessed state.
        with patch.object(receipt, "list_receipt_artifacts", return_value=[]):
            self.assertIsNone(receipt.load_prior_receipt(REPO, identity()))
        # A receipt with a different identity is refused, never reused by prefix alone.
        with patch.object(receipt, "list_receipt_artifacts", return_value=artifacts[:1]), \
             patch.object(receipt, "validate_artifact_workflow"), \
             patch.object(receipt, "download_receipt", return_value=receipt.new_receipt(
                 identity("candidate"), ["ios"])):
            with self.assertRaisesRegex(receipt.ReceiptError, "refusing to mix"):
                receipt.load_prior_receipt(REPO, identity())

    def test_artifact_workflow_must_be_apple_testflight_in_the_same_repo(self):
        for path, repo, ok in (
            (".github/workflows/apple-testflight.yml", "owner/core", True),
            (".github/workflows/release.yml", "owner/core", False),
            (".github/workflows/apple-testflight.yml", "attacker/core", False),
        ):
            with self.subTest(path=path, repo=repo), \
                 patch.object(receipt, "_gh", return_value=f"{path}\t{repo}\n"):
                if ok:
                    receipt.validate_artifact_workflow(REPO, 700)
                else:
                    with self.assertRaises(receipt.ReceiptError):
                        receipt.validate_artifact_workflow(REPO, 700)
        with patch.object(receipt, "_gh", return_value="apple-testflight.yml\towner/core\n"):
            with self.assertRaises(receipt.ReceiptError):
                receipt.validate_artifact_workflow(REPO, 700)

    def test_receipt_uploaded_is_not_rendered_as_processing_or_test_group(self):
        document = receipt.new_receipt(identity(), ["ios"])
        document["platforms"]["ios"]["state"] = "uploaded"
        text = receipt.summary_text(document)
        self.assertIn("`uploaded`", text)
        self.assertIn("processing NOT checked", text)
        self.assertIn("App Store Connect: `not-checked`", text)
        self.assertIn("**ios**: `uploaded`", text)
        self.assertNotIn("`internal-testing` —", text)


@unittest.skipIf(os.name == "nt", "uses a POSIX fake gh executable")
class ReceiptFetchCliTests(unittest.TestCase):
    def test_fetch_uses_the_newest_artifact_and_retries_only_the_missing_platform(self):
        document = receipt.new_receipt(identity(), ["ios", "macos"])
        document["platforms"]["ios"]["state"] = "uploaded"
        document["platforms"]["ios"]["uploaded_at"] = NOW
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            archive = root / "receipt.zip"
            with zipfile.ZipFile(archive, "w") as bundle:
                bundle.writestr("receipt.json", json.dumps(document))
                bundle.writestr("pre-authorization.json", "{}")
            bin_dir = root / "bin"
            bin_dir.mkdir()
            gh = bin_dir / "gh"
            gh.write_text(
                "#!/usr/bin/env bash\n"
                "case \"$*\" in\n"
                "  *'actions/artifacts?per_page=100'*)\n"
                "    printf '12\\ttestflight-receipt-release-0.1.67-202612240230-"
                "aaaaaaaaaaaa-run700-attempt1-post\\t2026-12-24T02:50:00Z\\tfalse\\t700\\n'\n"
                "    ;;\n"
                "  *'actions/runs/700'*)\n"
                "    printf '.github/workflows/apple-testflight.yml\\towner/core\\n'\n"
                "    ;;\n"
                "  *'actions/artifacts/12/zip'*)\n"
                "    cat \"$MOCK_RECEIPT_ZIP\"\n"
                "    ;;\n"
                "  *) echo \"unexpected gh: $*\" >&2; exit 1 ;;\n"
                "esac\n", encoding="utf-8")
            gh.chmod(0o755)
            env = os.environ.copy()
            env["PATH"] = str(bin_dir) + os.pathsep + env.get("PATH", "")
            env["MOCK_RECEIPT_ZIP"] = str(archive)
            out = root / "receipt.json"
            state = root / "state.json"
            github_output = root / "github-output.txt"
            result = subprocess.run(
                [sys.executable, str(HERE / "apple-tf-receipt.py"), "fetch",
                 "--repo", REPO, "--source", "release", "--version", VERSION,
                 "--build-number", BUILD, "--kernel-sha", KERNEL, "--kernel-tag", TAG,
                 "--platform", "both", "--mode", "upload", "--out", str(out),
                 "--state-out", str(state), "--github-output", str(github_output)],
                env=env, text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertIn("skip-uploaded", result.stdout)
            decision = json.loads(state.read_text())["decision"]
            self.assertEqual(decision["action"], "sign")
            self.assertTrue(decision["needs_signing"])
            self.assertEqual(decision["platforms"]["ios"]["action"], "skip-uploaded")
            self.assertEqual(decision["platforms"]["macos"]["action"], "upload")
            self.assertEqual(decision["blocked"], [])
            wrote = github_output.read_text()
            self.assertIn("needs_signing=true", wrote)
            self.assertIn("upload_action=sign", wrote)

    def test_fetch_reports_skip_when_both_platforms_are_already_uploaded(self):
        document = receipt.new_receipt(identity(), ["ios", "macos"])
        for platform in ("ios", "macos"):
            document["platforms"][platform]["state"] = "uploaded"
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            archive = root / "receipt.zip"
            with zipfile.ZipFile(archive, "w") as bundle:
                bundle.writestr("receipt.json", json.dumps(document))
            bin_dir = root / "bin"
            bin_dir.mkdir()
            gh = bin_dir / "gh"
            gh.write_text(
                "#!/usr/bin/env bash\n"
                "case \"$*\" in\n"
                "  *'actions/artifacts?per_page=100'*)\n"
                "    printf '13\\ttestflight-receipt-release-0.1.67-202612240230-"
                "aaaaaaaaaaaa-run700-attempt1-post\\t2026-12-24T02:50:00Z\\tfalse\\t700\\n'\n"
                "    ;;\n"
                "  *'actions/runs/700'*)\n"
                "    printf '.github/workflows/apple-testflight.yml\\towner/core\\n'\n"
                "    ;;\n"
                "  *'actions/artifacts/13/zip'*)\n"
                "    cat \"$MOCK_RECEIPT_ZIP\"\n"
                "    ;;\n"
                "  *) echo \"unexpected gh: $*\" >&2; exit 1 ;;\n"
                "esac\n", encoding="utf-8")
            gh.chmod(0o755)
            env = os.environ.copy()
            env["PATH"] = str(bin_dir) + os.pathsep + env.get("PATH", "")
            env["MOCK_RECEIPT_ZIP"] = str(archive)
            github_output = root / "github-output.txt"
            result = subprocess.run(
                [sys.executable, str(HERE / "apple-tf-receipt.py"), "fetch",
                 "--repo", REPO, "--source", "release", "--version", VERSION,
                 "--build-number", BUILD, "--kernel-sha", KERNEL, "--kernel-tag", TAG,
                 "--platform", "both", "--mode", "upload", "--out", str(root / "receipt.json"),
                 "--state-out", str(root / "state.json"), "--github-output", str(github_output)],
                env=env, text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            wrote = github_output.read_text()
            self.assertIn("needs_signing=false", wrote)
            self.assertIn("upload_action=skip", wrote)
            self.assertIn("Decision: **skip**", result.stdout)
            self.assertIn("skip-uploaded", result.stdout)


if __name__ == "__main__":
    unittest.main(verbosity=2)
