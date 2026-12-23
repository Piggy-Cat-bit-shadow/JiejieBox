#!/usr/bin/env python3
"""Offline behavioural tests for E11 TestFlight authorization and per-platform receipts.

No GitHub calls, certificates, Apple credentials or uploads: subprocess/API boundaries are mocked.
"""
from __future__ import annotations

import argparse
import copy
import datetime as dt
import hashlib
import importlib.util
import itertools
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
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
        "beta_group_ids": ["internal"], "repository": REPO, "source": "release",
        "identity_sha256": receipt.identity_sha256(identity()),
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
                "  *'git/ref/heads/'*) echo 'Not Found (HTTP 404)' >&2; exit 1 ;;\n"
                "  *'git/matching-refs'*) exit 0 ;;\n"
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
                "  *'git/ref/heads/'*) echo 'Not Found (HTTP 404)' >&2; exit 1 ;;\n"
                "  *'git/matching-refs'*) exit 0 ;;\n"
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
            # Legacy artifact-only skip still needs one signing-job prepare run to seed the durable
            # receipt chain; prepare then skips without signing. Durable skip is tested below.
            self.assertIn("needs_signing=true", wrote)
            self.assertIn("upload_action=skip", wrote)
            self.assertIn("Decision: **skip**", result.stdout)
            self.assertIn("skip-uploaded", result.stdout)


class OnceBarrier:
    """A reusable one-shot barrier: all first N writers meet before the first ref write."""

    def __init__(self, parties):
        self.parties = parties
        self.count = 0
        self.lock = threading.Lock()
        self.event = threading.Event()

    def wait(self):
        with self.lock:
            self.count += 1
            if self.count >= self.parties:
                self.event.set()
        self.event.wait(10)


class FakeGitHubStore:
    """Thread-safe fake of the GitHub Git Data API with real atomic ref semantics."""

    def __init__(self):
        self.lock = threading.RLock()
        self.commits = {}
        self.blobs = {}
        self.trees = {}
        self.refs = {}
        self.counter = 0
        self.write_gate = None
        self.fail_create_once = False
        self.fail_patch_after_apply_once = False

    def _new_sha(self, prefix):
        self.counter += 1
        return hashlib.sha1(f"{prefix}:{self.counter}".encode()).hexdigest()

    def _is_ancestor(self, ancestor, descendant):
        if not descendant:
            return False
        current = descendant
        while current:
            if current == ancestor:
                return True
            commit = self.commits.get(current)
            if not commit:
                return False
            parents = commit.get("parents") or []
            current = parents[0]["sha"] if parents else ""
        return False

    def gh(self, args, binary=False, env=None):
        self.assert_api(args, binary)
        endpoint = next(arg for arg in args if arg.startswith("repos/"))
        if "/git/commits/" in endpoint:
            sha = endpoint.rsplit("/", 1)[1]
            with self.lock:
                commit = self.commits.get(sha)
            if commit is None:
                raise receipt.ReceiptError("gh api failed: Not Found (HTTP 404)")
            return json.dumps(commit)
        if "/git/ref/" in endpoint:
            ref = "refs/" + endpoint.split("/git/ref/", 1)[1]
            with self.lock:
                sha = self.refs.get(ref)
            if not sha:
                raise receipt.ReceiptError("gh api failed: Not Found (HTTP 404)")
            return json.dumps({"ref": ref, "object": {"sha": sha, "type": "commit"}})
        if "/git/blobs/" in endpoint:
            sha = endpoint.rsplit("/", 1)[1]
            with self.lock:
                blob = self.blobs.get(sha)
            if blob is None:
                raise receipt.ReceiptError("gh api failed: Not Found (HTTP 404)")
            return json.dumps({"sha": sha, **blob})
        if "/actions/artifacts?per_page=100" in endpoint:
            return ""  # artifact history is gone/empty; durable reads must carry recovery
        raise AssertionError(f"FakeGitHubStore: unexpected read {args}")

    def gh_json(self, args, payload, env=None):
        self.assert_api(args, False)
        method = args[args.index("--method") + 1] if "--method" in args else "GET"
        endpoint = next(arg for arg in args if arg.startswith("repos/"))
        if method == "POST" and endpoint.endswith("/git/blobs"):
            with self.lock:
                sha = hashlib.sha1(payload["content"].encode("utf-8")).hexdigest()
                self.blobs[sha] = {"content": payload["content"], "encoding": payload["encoding"]}
            return {"sha": sha}
        if method == "POST" and endpoint.endswith("/git/trees"):
            with self.lock:
                sha = self._new_sha("tree")
                self.trees[sha] = {"sha": sha, "tree": payload["tree"]}
            return {"sha": sha}
        if method == "POST" and endpoint.endswith("/git/commits"):
            message = payload["message"]
            with self.lock:
                sha = self._new_sha("commit")
                self.commits[sha] = {
                    "sha": sha, "message": message, "tree": {"sha": payload["tree"]},
                    "parents": [{"sha": p} for p in payload.get("parents", [])],
                }
            return {"sha": sha}
        if method == "POST" and endpoint.endswith("/git/refs"):
            ref = payload["ref"]
            if self.write_gate is not None:
                self.write_gate.wait()
            with self.lock:
                if self.fail_create_once:
                    self.fail_create_once = False
                    raise receipt.ReceiptError(
                        "gh api failed: simulated create failure (HTTP 500)")
                if ref in self.refs:
                    raise receipt.ReceiptError(
                        "gh api failed: Reference already exists (HTTP 422)")
                self.refs[ref] = payload["sha"]
            return {"ref": ref, "object": {"sha": payload["sha"], "type": "commit"}}
        if method == "PATCH" and "/git/refs/" in endpoint:
            assert payload.get("force") is False, "receipt ref updates must never use force"
            ref = "refs/" + endpoint.split("/git/refs/", 1)[1]
            if self.write_gate is not None:
                self.write_gate.wait()
            with self.lock:
                current = self.refs.get(ref)
                if current is None:
                    raise receipt.ReceiptError("gh api failed: Not Found (HTTP 404)")
                # The same commit is an idempotent retry; otherwise only a fast-forward wins.
                if payload["sha"] != current and not self._is_ancestor(current, payload["sha"]):
                    raise receipt.ReceiptError(
                        "gh api failed: Update is not a fast forward (HTTP 422)")
                self.refs[ref] = payload["sha"]
                if self.fail_patch_after_apply_once:
                    self.fail_patch_after_apply_once = False
                    raise receipt.ReceiptError(
                        "gh api failed: simulated lost response after apply (HTTP 502)")
            return {"ref": ref, "object": {"sha": payload["sha"], "type": "commit"}}
        raise AssertionError(f"FakeGitHubStore: unexpected write {args}")

    def assert_api(self, args, binary):
        assert args[0] == "api" and not binary
        assert '"PATCH"' not in " ".join(args[:2])  # actual payload checked above


def prepare_namespace(root, source="release", **changes):
    values = dict(repository=REPO, source=source, version=VERSION, build_number=BUILD,
                  kernel_sha=KERNEL, kernel_tag=TAG if source == "release" else "",
                  apple_run_id="424242" if source == "candidate" else None,
                  apple_run_attempt="2" if source == "candidate" else None,
                  apple_client_sha=APPLE if source == "candidate" else "",
                  producer_ref="testing" if source == "candidate" else "",
                  repo=REPO, receipt=str(Path(root) / "receipt.json"),
                  base_out=str(Path(root) / "intent.json"),
                  state_out=str(Path(root) / "state.json"),
                  platform="both" if source == "release" else "ios",
                  workflow_run="777", attempt="1",
                  auth_dir=str(Path(root) / "auth"))
    values.update(changes)
    return argparse.Namespace(**values)


def finish_namespace(root, source="release", outcome="success", **changes):
    values = dict(repository=REPO, source=source, version=VERSION, build_number=BUILD,
                  kernel_sha=KERNEL, kernel_tag=TAG if source == "release" else "",
                  apple_run_id="424242" if source == "candidate" else None,
                  apple_run_attempt="2" if source == "candidate" else None,
                  apple_client_sha=APPLE if source == "candidate" else "",
                  producer_ref="testing" if source == "candidate" else "",
                  repo=REPO, receipt=str(Path(root) / "receipt.json"),
                  base_receipt=str(Path(root) / "intent.json"),
                  platform="both" if source == "release" else "ios",
                  sign_outcome=outcome, auth_dir=str(Path(root) / "auth"),
                  workflow_run="777", attempt="1", out="")
    values.update(changes)
    return argparse.Namespace(**values)


def write_auth(root, pre="passed", post="passed"):
    for stage, state in (("pre", pre), ("post", post)):
        directory = Path(root) / "auth" / stage
        directory.mkdir(parents=True, exist_ok=True)
        (directory / "authorization.json").write_text(json.dumps({
            "schema": 1, "kind": "testflight-authorization", "state": state,
            "checked_at": NOW, "candidate_sha": KERNEL, "version": VERSION,
            "platforms": ["ios", "macos"], "error": "" if state == "passed" else "revoked",
        }))
        (directory / "evidence-state.json").write_text("{}")


def mark_local_uploaded(root, platforms):
    path = Path(root) / "receipt.json"
    document = receipt.load_receipt(path)
    for platform in platforms:
        if document["platforms"][platform]["state"] == "uploading":
            receipt.mark_builder_state(document, platform, "not-uploaded")
        if document["platforms"][platform]["state"] == "uploaded":
            continue
        receipt.mark_builder_state(document, platform, "uploading")
        receipt.mark_builder_state(document, platform, "uploaded", upload_exit=0,
                                   bundle_id="com.example.app")
    receipt.save_receipt(path, document)


def import_namespace(root, evidence, source="release", **changes):
    values = dict(repository=REPO, source=source, version=VERSION, build_number=BUILD,
                  kernel_sha=KERNEL, kernel_tag=TAG if source == "release" else "",
                  apple_run_id="424242" if source == "candidate" else None,
                  apple_run_attempt="2" if source == "candidate" else None,
                  apple_client_sha=APPLE if source == "candidate" else "",
                  producer_ref="testing" if source == "candidate" else "",
                  receipt=str(Path(root) / "receipt.json") if root else "",
                  evidence=str(evidence))
    values.update(changes)
    return argparse.Namespace(**values)


class DurableReceiptTests(unittest.TestCase):
    def setUp(self):
        self.fake = FakeGitHubStore()
        self.gh = patch.object(receipt, "_gh", side_effect=self.fake.gh)
        self.gh_json = patch.object(receipt, "_gh_json", side_effect=self.fake.gh_json)
        self.gh.start()
        self.gh_json.start()

    def tearDown(self):
        self.gh_json.stop()
        self.gh.stop()

    def thread_results(self, functions):
        results = [None] * len(functions)

        def run(index, function):
            try:
                results[index] = (function(), None)
            except Exception as error:  # captured for assertion, not swallowed
                results[index] = (None, error)

        threads = [threading.Thread(target=run, args=(i, fn)) for i, fn in enumerate(functions)]
        for thread in threads:
            thread.start()
        for thread in threads:
            thread.join(40)
        self.assertFalse(any(thread.is_alive() for thread in threads), "executor thread stuck")
        self.fake.write_gate = None
        return results

    def seed_prepared(self, root, source="release", **overrides):
        write_auth(root)
        namespace = prepare_namespace(root, source=source, **overrides)
        self.assertEqual(receipt.prepare(namespace), 0)
        return namespace

    def seed_uploaded(self, root, source="release"):
        namespace = self.seed_prepared(root, source=source)
        platforms = ["ios", "macos"] if source == "release" else ["ios"]
        mark_local_uploaded(root, platforms)
        write_auth(root)
        self.assertEqual(receipt.finish(finish_namespace(root, source=source)), 0)
        return namespace

    def test_hosted_upload_then_manual_retry_survives_artifact_purge_without_reupload(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            args = self.seed_prepared(root)
            state = json.loads((root / "state.json").read_text())
            self.assertEqual(state["action"], "sign")
            self.assertEqual(state["receipt_source"], "new")
            self.assertEqual(state["durable_sequence"], 1)
            ref = receipt.store_ref(identity())
            self.assertIn(ref, self.fake.refs)
            self.assertEqual(len(self.fake.refs), 1)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            self.assertEqual(receipt.finish(finish_namespace(root)), 0)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["sequence"], 2)
            self.assertEqual(durable["reason"], "upload result: success")
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(durable["receipt"]["platforms"]["macos"]["state"], "uploaded")
            refs_before = dict(self.fake.refs)
            commits_before = dict(self.fake.commits)

            # Artifacts are gone (fake returns an empty list). A later manual prepare for the same
            # release identity/build must use the durable ledger and skip without re-signing.
            manual = prepare_namespace(root, receipt=str(root / "manual-receipt.json"),
                                       base_out=str(root / "manual-intent.json"),
                                       state_out=str(root / "manual-state.json"),
                                       workflow_run="", attempt="")
            self.assertEqual(receipt.prepare(manual), 0)
            state = json.loads((root / "manual-state.json").read_text())
            self.assertEqual(state["action"], "skip")
            self.assertEqual(state["receipt_source"], "durable")
            self.assertEqual(self.fake.refs, refs_before, "a no-op retry must not move the ref")
            self.assertEqual(self.fake.commits, commits_before, "a no-op retry must not add a commit")
            self.assertEqual(receipt.decide(receipt.load_receipt(manual.receipt),
                                            ["ios", "macos"])["action"], "skip")

    def test_partial_platform_state_retries_only_missing_platform_and_requires_prepared_intent(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            mark_local_uploaded(root, ["ios"])
            local = receipt.load_receipt(root / "receipt.json")
            receipt.mark_builder_state(local, "macos", "not-uploaded")
            receipt.save_receipt(root / "receipt.json", local)
            write_auth(root, post="missing")
            self.assertEqual(receipt.finish(finish_namespace(root, outcome="failure")), 0)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(durable["receipt"]["platforms"]["macos"]["state"], "not-uploaded")
            seq = durable["sequence"]

            retry = prepare_namespace(root, receipt=str(root / "retry.json"),
                                      base_out=str(root / "retry-intent.json"),
                                      state_out=str(root / "retry-state.json"))
            self.assertEqual(receipt.prepare(retry), 0)
            state = json.loads((root / "retry-state.json").read_text())
            self.assertEqual(state["action"], "sign")
            retry_doc = receipt.load_receipt(retry.receipt)
            self.assertEqual(retry_doc["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(retry_doc["platforms"]["macos"]["state"], "uploading")
            self.assertEqual(receipt.action_for(retry_doc, "macos", prepared=False), "block-uploading")
            self.assertEqual(receipt.action_for(retry_doc, "macos", prepared=True), "upload")
            self.assertEqual(receipt.action_for(retry_doc, "ios", prepared=True), "skip-uploaded")
            self.assertGreater(receipt.load_durable_receipt(REPO, identity())["sequence"], seq)

            doc = receipt.load_receipt(retry.receipt)
            receipt.mark_builder_state(doc, "macos", "not-uploaded")
            receipt.mark_builder_state(doc, "macos", "uploading")
            receipt.mark_builder_state(doc, "macos", "uploaded", upload_exit=0)
            receipt.save_receipt(retry.receipt, doc)
            write_auth(root)
            retry_finish = finish_namespace(root, receipt=retry.receipt,
                                            base_receipt=retry.base_out)
            self.assertEqual(receipt.finish(retry_finish), 0)
            final = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(final["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(final["receipt"]["platforms"]["macos"]["state"], "uploaded")
            self.assertEqual(receipt.decide(final["receipt"], ["ios", "macos"])["action"], "skip")

    def test_missing_durable_after_intent_and_unverifiable_chain_fail_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            # A missing durable ledger after prepare (lost ref) is not a new build.
            self.fake.refs.clear()
            with self.assertRaisesRegex(receipt.ReceiptError, "durable receipt is missing"):
                receipt.finish(finish_namespace(root))
            # A ref to a commit whose parent/object is missing is unreadable, never "green".
            with tempfile.TemporaryDirectory() as tmp2:
                other = Path(tmp2)
                self.seed_prepared(other)
                mark_local_uploaded(other, ["ios", "macos"])
                write_auth(other)
                self.assertEqual(receipt.finish(finish_namespace(other)), 0)
                head = self.fake.refs[receipt.store_ref(identity())]
                head_env = json.loads(self.fake.commits[head]["message"])
                parent = self.fake.commits[head]["parents"][0]["sha"]
                del self.fake.commits[parent]
                with self.assertRaisesRegex(receipt.ReceiptError, "Not Found|durable receipt"):
                    receipt.load_durable_receipt(REPO, identity())

    def test_tampered_envelope_sequence_identity_and_merge_parent_fail_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            ref = receipt.store_ref(identity())
            head = self.fake.refs[ref]
            original_message = self.fake.commits[head]["message"]
            original_parents = list(self.fake.commits[head]["parents"])

            envelope = json.loads(original_message)
            envelope["sequence"] = 3
            self.fake.commits[head]["message"] = json.dumps(envelope, sort_keys=True,
                                                             separators=(",", ":"))
            with self.assertRaisesRegex(receipt.ReceiptError, "sequence|contiguous|gap"):
                receipt.load_durable_receipt(REPO, identity())

            envelope = json.loads(original_message)
            envelope["identity_sha256"] = "0" * 64
            self.fake.commits[head]["message"] = json.dumps(envelope, sort_keys=True,
                                                             separators=(",", ":"))
            with self.assertRaisesRegex(receipt.ReceiptError, "different source, candidate|identity"):
                receipt.load_durable_receipt(REPO, identity())

            self.fake.commits[head]["message"] = original_message
            self.fake.commits[head]["parents"] = original_parents + [
                {"sha": "c" * 40}, {"sha": "d" * 40}]
            with self.assertRaisesRegex(receipt.ReceiptError, "more than one parent|linear"):
                receipt.load_durable_receipt(REPO, identity())
            self.fake.commits[head]["parents"] = original_parents

    def test_cross_candidate_source_and_kernel_identities_conflict_while_new_build_recovers(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_auth(root)
            self.assertEqual(receipt.prepare(prepare_namespace(root, source="candidate")), 0)
            other = receipt.make_identity(REPO, "candidate", VERSION, BUILD, KERNEL,
                                          apple_run_id=999, apple_run_attempt=1,
                                          apple_client_sha=APPLE, producer_ref="testing")
            with self.assertRaisesRegex(receipt.ReceiptError,
                                        "different source, candidate or kernel identity"):
                receipt.load_durable_receipt(REPO, other)
            release_view = receipt.make_identity(REPO, "release", VERSION, BUILD, KERNEL,
                                                 kernel_tag=TAG)
            with self.assertRaisesRegex(receipt.ReceiptError,
                                        "different source, candidate or kernel identity"):
                receipt.load_durable_receipt(REPO, release_view)
            different_kernel = receipt.make_identity(
                REPO, "candidate", VERSION, BUILD, "d" * 40, apple_run_id=424242,
                apple_run_attempt=2, apple_client_sha=APPLE, producer_ref="testing")
            with self.assertRaisesRegex(receipt.ReceiptError,
                                        "different source, candidate or kernel identity"):
                receipt.load_durable_receipt(REPO, different_kernel)
            new_build = prepare_namespace(root, source="candidate", build_number="202612240299",
                                           receipt=str(root / "new-receipt.json"),
                                           base_out=str(root / "new-intent.json"),
                                           state_out=str(root / "new-state.json"))
            self.assertEqual(receipt.prepare(new_build), 0)
            state = json.loads((root / "new-state.json").read_text())
            self.assertEqual(state["action"], "sign")
            self.assertEqual(state["durable_sequence"], 1)

    def test_uncertain_upload_is_durable_and_blocks_blind_retry(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            document = receipt.load_receipt(root / "receipt.json")
            for platform in ("ios", "macos"):
                receipt.mark_builder_state(document, platform, "not-uploaded")
                receipt.mark_builder_state(document, platform, "uploading")
                receipt.mark_builder_state(document, platform, "upload-uncertain", upload_exit=1)
            receipt.save_receipt(root / "receipt.json", document)
            write_auth(root, post="missing")
            self.assertEqual(receipt.finish(finish_namespace(root, outcome="failure")), 0)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "upload-uncertain")
            self.assertEqual(durable["receipt"]["platforms"]["macos"]["state"], "upload-uncertain")
            refs = dict(self.fake.refs)
            retry = prepare_namespace(root, receipt=str(root / "retry.json"),
                                      base_out=str(root / "retry-intent.json"),
                                      state_out=str(root / "retry-state.json"))
            self.assertEqual(receipt.prepare(retry), 3)
            state = json.loads((root / "retry-state.json").read_text())
            self.assertEqual(state["action"], "blocked")
            self.assertEqual(self.fake.refs, refs, "blocked retry must not move the ref")

    def test_finish_refuses_a_concurrent_durable_change_and_legacy_artifacts_seed_the_store(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            intent = receipt.load_receipt(root / "intent.json")
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            # Another writer advances the durable sequence after our prepare.
            other = copy.deepcopy(intent)
            other["events"].append({"at": NOW, "platform": "ios", "state": "uploaded",
                                    "note": "concurrent writer"})
            receipt.store_append(REPO, other, expected_sequence=1, reason="concurrent test")
            with self.assertRaisesRegex(receipt.ReceiptError, "changed since prepare|stale"):
                receipt.finish(finish_namespace(root))

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.fake.refs.clear()
            self.fake.commits.clear()
            self.fake.blobs.clear()
            self.fake.trees.clear()
            write_auth(root)
            legacy = receipt.new_receipt(identity(), ["ios", "macos"])
            for platform in ("ios", "macos"):
                legacy["platforms"][platform]["state"] = "uploaded"
            legacy["platforms"]["ios"]["uploaded_at"] = NOW
            self.assertTrue(all(not ref for ref in self.fake.refs))
            with patch.object(receipt, "load_prior_receipt", return_value=legacy):
                args = prepare_namespace(root)
                self.assertEqual(receipt.prepare(args), 0)
            state = json.loads((root / "state.json").read_text())
            self.assertEqual(state["action"], "skip")
            self.assertEqual(state["receipt_source"], "artifacts")
            self.assertEqual(state["durable_sequence"], 1)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(durable["reason"], "import legacy artifact receipt")
            self.assertEqual(durable["receipt"]["authorization"]["pre"]["state"], "passed")
            refs_before = dict(self.fake.refs)
            with patch.object(receipt, "load_prior_receipt",
                              side_effect=AssertionError("artifact fallback must not be read")):
                args = prepare_namespace(root, receipt=str(root / "again.json"),
                                         base_out=str(root / "again-intent.json"),
                                         state_out=str(root / "again-state.json"))
                self.assertEqual(receipt.prepare(args), 0)
            self.assertEqual(json.loads((root / "again-state.json").read_text())["action"], "skip")
            self.assertEqual(self.fake.refs, refs_before)

    def test_lost_patch_response_is_retried_idempotently_not_duplicated(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            self.fake.fail_patch_after_apply_once = True
            self.assertEqual(receipt.finish(finish_namespace(root)), 0)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["sequence"], 2)
            self.assertEqual(len(self.fake.refs), 1)
            self.assertEqual(self.fake.refs[receipt.store_ref(identity())], durable["commit"])

    def test_snapshots_do_not_drift_when_the_clock_advances_between_calls(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            ticks = itertools.count()
            origin = dt.datetime(2026, 12, 24, tzinfo=dt.timezone.utc)

            def advancing_now():
                return (origin + dt.timedelta(seconds=next(ticks))).strftime("%Y-%m-%dT%H:%M:%SZ")

            write_auth(root)
            with patch.object(receipt, "utcnow", side_effect=advancing_now):
                ns = prepare_namespace(root)
                self.assertEqual(receipt.prepare(ns), 0)
                durable = receipt.load_durable_receipt(REPO, identity())
                self.assertEqual(durable["receipt"], receipt.load_receipt(root / "intent.json"))
                self.assertEqual(durable["receipt"], receipt.load_receipt(root / "receipt.json"))
                mark_local_uploaded(root, ["ios", "macos"])
                write_auth(root)
                self.assertEqual(receipt.finish(finish_namespace(root)), 0)
                durable = receipt.load_durable_receipt(REPO, identity())
                self.assertEqual(durable["sequence"], 2)
                self.assertEqual(durable["receipt"], receipt.load_receipt(root / "receipt.json"))

    def test_failed_uncommitted_prepare_leaves_no_lock_and_next_executor_takes_over(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_auth(root)
            first = prepare_namespace(root, receipt=str(root / "first-receipt.json"),
                                      base_out=str(root / "first-intent.json"),
                                      state_out=str(root / "first-state.json"))
            self.fake.fail_create_once = True
            with self.assertRaisesRegex(receipt.ReceiptError, "simulated create failure|500"):
                receipt.prepare(first)
            self.assertEqual(self.fake.refs, {})
            second = prepare_namespace(root, receipt=str(root / "second-receipt.json"),
                                       base_out=str(root / "second-intent.json"),
                                       state_out=str(root / "second-state.json"))
            self.assertEqual(receipt.prepare(second), 0)
            self.assertEqual(json.loads((root / "second-state.json").read_text())["action"], "sign")
            self.assertEqual(receipt.load_durable_receipt(REPO, identity())["sequence"], 1)

    def test_two_independent_prepares_have_one_atomic_writer(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_auth(root)
            dirs = []
            for name in ("a", "b"):
                directory = root / name
                directory.mkdir()
                dirs.append(directory)
            namespaces = [
                prepare_namespace(directory, auth_dir=str(root / "auth"),
                                  receipt=str(directory / "receipt.json"),
                                  base_out=str(directory / "intent.json"),
                                  state_out=str(directory / "state.json"))
                for directory in dirs
            ]
            self.fake.write_gate = OnceBarrier(2)
            results = self.thread_results([lambda n=n: receipt.prepare(n) for n in namespaces])
            codes = sorted(result[0] for result in results if result[1] is None)
            self.assertEqual(codes, [0, 3], f"expected exactly one sign + one blocked: {results}")
            states = [json.loads((d / "state.json").read_text())["action"] for d in dirs]
            self.assertEqual(sorted(states), ["blocked", "sign"])
            self.assertEqual(len(self.fake.refs), 1)
            self.assertEqual(receipt.load_durable_receipt(REPO, identity())["sequence"], 1)
            self.assertEqual(receipt.load_durable_receipt(REPO, identity())["receipt"]["platforms"]["ios"]["state"],
                             "uploading")

    def test_two_independent_different_identity_prepares_have_one_owner(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_auth(root)
            release_dir, candidate_dir = root / "release", root / "candidate"
            release_dir.mkdir()
            candidate_dir.mkdir()
            release_ns = prepare_namespace(release_dir, auth_dir=str(root / "auth"),
                                           receipt=str(release_dir / "receipt.json"),
                                           base_out=str(release_dir / "intent.json"),
                                           state_out=str(release_dir / "state.json"))
            candidate_ns = prepare_namespace(candidate_dir, source="candidate",
                                             auth_dir=str(root / "auth"),
                                             receipt=str(candidate_dir / "receipt.json"),
                                             base_out=str(candidate_dir / "intent.json"),
                                             state_out=str(candidate_dir / "state.json"))
            self.fake.write_gate = OnceBarrier(2)
            results = self.thread_results([lambda: receipt.prepare(release_ns),
                                           lambda: receipt.prepare(candidate_ns)])
            returns = [result[0] for result in results if result[1] is None]
            errors = [result[1] for result in results if result[1] is not None]
            self.assertEqual(returns, [0], f"exactly one identity may win the root: {results}")
            self.assertEqual(len(errors), 1)
            self.assertRegex(str(errors[0]), "different source, candidate or kernel identity")
            self.assertEqual(len(self.fake.refs), 1)
            # The surviving ledger belongs to exactly the winning identity.
            winners = []
            for ns in (release_ns, candidate_ns):
                try:
                    receipt.load_durable_receipt(REPO, receipt._identity_from_args(ns))
                except Exception:
                    continue
                winners.append(ns.source)
            self.assertEqual(len(winners), 1)

    def test_two_independent_finishes_same_outcome_append_once(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            dirs = []
            for name in ("a", "b"):
                directory = root / name
                directory.mkdir()
                (directory / "receipt.json").write_bytes((root / "receipt.json").read_bytes())
                (directory / "intent.json").write_bytes((root / "intent.json").read_bytes())
                dirs.append(directory)
            args = [finish_namespace(directory, receipt=str(directory / "receipt.json"),
                                     base_receipt=str(directory / "intent.json"),
                                     auth_dir=str(root / "auth"))
                    for directory in dirs]
            self.fake.write_gate = OnceBarrier(2)
            results = self.thread_results([lambda a=a: receipt.finish(a) for a in args])
            self.assertEqual([result[0] for result in results], [0, 0], results)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["sequence"], 2)
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(len(self.fake.refs), 1)

    def test_two_independent_finishes_with_conflicting_outcomes_do_not_overwrite(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_prepared(root)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            success_dir, failure_dir = root / "success", root / "failure"
            success_dir.mkdir()
            failure_dir.mkdir()
            (success_dir / "receipt.json").write_bytes((root / "receipt.json").read_bytes())
            (success_dir / "intent.json").write_bytes((root / "intent.json").read_bytes())
            failed = receipt.load_receipt(root / "intent.json")
            for platform in ("ios", "macos"):
                receipt.mark_builder_state(failed, platform, "upload-uncertain", upload_exit=1)
            (failure_dir / "receipt.json").write_text(json.dumps(failed))
            (failure_dir / "intent.json").write_bytes((root / "intent.json").read_bytes())
            success = finish_namespace(success_dir, receipt=str(success_dir / "receipt.json"),
                                       base_receipt=str(success_dir / "intent.json"),
                                       auth_dir=str(root / "auth"), outcome="success")
            failure = finish_namespace(failure_dir, receipt=str(failure_dir / "receipt.json"),
                                       base_receipt=str(failure_dir / "intent.json"),
                                       auth_dir=str(root / "auth"), outcome="failure")
            self.fake.write_gate = OnceBarrier(2)
            results = self.thread_results([lambda: receipt.finish(success),
                                           lambda: receipt.finish(failure)])
            oks = [result[0] for result in results if result[1] is None]
            errors = [result[1] for result in results if result[1] is not None]
            self.assertEqual(oks, [0], f"exactly one outcome may exist: {results}")
            self.assertEqual(len(errors), 1)
            self.assertRegex(str(errors[0]), "changed since prepare|stale|not the same upload outcome")
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["sequence"], 2)
            self.assertEqual(len(self.fake.refs), 1)

    def test_asc_import_persists_to_durable_and_remote_prepare_skips(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_uploaded(root)
            evidence = root / "evidence.json"
            stages = [
                (dict(checked_at="2026-12-24T03:00:00Z", processing_state="PROCESSING",
                      internal_build_state=None), "processing"),
                (dict(checked_at="2026-12-24T03:10:00Z", processing_state="VALID",
                      internal_build_state="PROCESSING"), "processed"),
                (dict(checked_at="2026-12-24T03:20:00Z", processing_state="VALID",
                      internal_build_state="IN_BETA_TESTING"), "internal-testing"),
            ]
            for changes, expected_state in stages:
                evidence.write_text(json.dumps(asc_readback(platform="IOS", **changes)))
                result = receipt.import_asc(import_namespace(root, evidence))
                self.assertEqual(result, 0)
                durable = receipt.load_durable_receipt(REPO, identity())
                self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], expected_state)
                self.assertEqual(durable["receipt"]["platforms"]["macos"]["state"], "uploaded")
                self.assertEqual(durable["receipt"]["authorization"]["pre"]["state"], "passed")
            before = dict(self.fake.refs)
            # A different environment (fresh local filesystem, same repo/identity) must see the
            # imported ASC state from the durable ledger and skip without any upload or append.
            with tempfile.TemporaryDirectory() as other_tmp:
                remote = Path(other_tmp)
                write_auth(remote)
                ns = prepare_namespace(remote)
                self.assertEqual(receipt.prepare(ns), 0)
                state = json.loads((remote / "state.json").read_text())
                self.assertEqual(state["action"], "skip")
                self.assertEqual(state["receipt_source"], "durable")
                document = receipt.load_receipt(ns.receipt)
                self.assertEqual(document["platforms"]["ios"]["state"], "internal-testing")
                self.assertEqual(document["platforms"]["macos"]["state"], "uploaded")
                self.assertEqual(receipt.decide(document, ["ios", "macos"])["action"], "skip")
            self.assertEqual(self.fake.refs, before)

    def test_asc_import_rejects_unbound_wrong_identity_unattempted_and_non_durable(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_uploaded(root)
            evidence = root / "evidence.json"
            evidence.write_text(json.dumps(asc_readback()))
            # Wrong build / candidate/source identity digest / repository / source / platform all
            # fail before any durable read or append.
            bad_cases = [
                dict(build_number="202612240231"),
                dict(identity_sha256="0" * 64),
                dict(repository="attacker/core"),
                dict(source="candidate"),
                dict(platform="WATCHOS"),
            ]
            for changes in bad_cases:
                evidence.write_text(json.dumps(asc_readback(**changes)))
                with self.subTest(changes=changes), self.assertRaises(receipt.ReceiptError):
                    receipt.import_asc(import_namespace(root, evidence))
            # Wrong candidate tuple/source supplied as identity can never load the release ledger.
            wrong = prepare_namespace(root, source="candidate")
            evidence.write_text(json.dumps(asc_readback()))
            with self.assertRaises(receipt.ReceiptError):
                receipt.import_asc(import_namespace(root, evidence, source="candidate"))
            # An older ASC readback after a newer one is refused.
            newer = asc_readback(checked_at="2026-12-24T03:30:00Z", processing_state="VALID",
                                 internal_build_state="IN_BETA_TESTING")
            evidence.write_text(json.dumps(newer))
            self.assertEqual(receipt.import_asc(import_namespace(root, evidence)), 0)
            evidence.write_text(json.dumps(asc_readback(checked_at="2026-12-24T03:20:00Z",
                                                        processing_state="PROCESSING",
                                                        internal_build_state=None)))
            with self.assertRaisesRegex(receipt.ReceiptError, "older"):
                receipt.import_asc(import_namespace(root, evidence))

        # A receipt with no durable upload at all cannot accept ASC state.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.fake.refs.clear()
            self.fake.commits.clear()
            self.fake.blobs.clear()
            self.fake.trees.clear()
            self.fake.counter = 0
            new_build = "202612240298"
            new_identity = receipt.make_identity(
                REPO, "release", VERSION, new_build, KERNEL, kernel_tag=TAG)
            evidence = root / "evidence.json"
            evidence.write_text(json.dumps(asc_readback(
                build_number=new_build,
                identity_sha256=receipt.identity_sha256(new_identity))))
            with self.assertRaisesRegex(receipt.ReceiptError, "no durable receipt"):
                receipt.import_asc(import_namespace(root, evidence, receipt="",
                                                    build_number=new_build))

        # A durable snapshot without a passed pre-upload authorization is refused.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.fake.refs.clear()
            self.fake.commits.clear()
            self.fake.blobs.clear()
            self.fake.trees.clear()
            self.fake.counter = 0
            doc = receipt.new_receipt(identity(), ["ios", "macos"])
            doc["platforms"]["ios"]["state"] = "uploaded"
            doc["platforms"]["macos"]["state"] = "uploaded"
            receipt._store_try_append(REPO, identity(), None, doc, "unauthenticated test seed")
            evidence = root / "evidence.json"
            evidence.write_text(json.dumps(asc_readback()))
            with self.assertRaisesRegex(receipt.ReceiptError, "pre-upload authorization"):
                receipt.import_asc(import_namespace(root, evidence, receipt=""))

    def test_two_concurrent_asc_imports_append_once_and_older_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.seed_uploaded(root)
            evidence = root / "evidence.json"
            evidence.write_text(json.dumps(asc_readback(
                checked_at="2026-12-24T03:20:00Z", processing_state="VALID",
                internal_build_state="IN_BETA_TESTING")))
            args = [import_namespace(root, evidence, receipt="") for _ in range(2)]
            self.fake.write_gate = OnceBarrier(2)
            results = self.thread_results([lambda a=a: receipt.import_asc(a) for a in args])
            self.assertEqual([result[0] for result in results], [0, 0], results)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["sequence"], 3)
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "internal-testing")
            self.assertEqual(len(self.fake.refs), 1)
            # An older concurrent/sequential readback cannot roll the durable state back.
            evidence.write_text(json.dumps(asc_readback(
                checked_at="2026-12-24T03:10:00Z", processing_state="PROCESSING",
                internal_build_state=None)))
            with self.assertRaisesRegex(receipt.ReceiptError, "older"):
                receipt.import_asc(import_namespace(root, evidence))


FAKE_GH = r'''#!/usr/bin/env python3
import hashlib, json, os, sys
state_path = os.environ["MOCK_GH_STATE"]
state = json.load(open(state_path, encoding="utf-8"))
args = sys.argv[1:]
if not args or args[0] != "api":
    sys.stderr.write("unexpected gh command: %r\n" % (args,)); sys.exit(1)
endpoint = next(a for a in args if a.startswith("repos/"))
method = "GET"
if "--method" in args:
    method = args[args.index("--method") + 1]
payload = json.load(sys.stdin) if "--input" in args else None
def save():
    with open(state_path, "w", encoding="utf-8") as out:
        json.dump(state, out)
def new_sha(prefix):
    state["counter"] = state.get("counter", 0) + 1
    return hashlib.sha1(("%s:%s" % (prefix, state["counter"])).encode()).hexdigest()
def is_ancestor(ancestor, descendant):
    current = descendant
    while current:
        if current == ancestor:
            return True
        commit = state["commits"].get(current)
        if not commit:
            return False
        parents = commit.get("parents") or []
        current = parents[0]["sha"] if parents else ""
    return False
if method == "GET" and "/git/commits/" in endpoint:
    sha = endpoint.rsplit("/", 1)[1]
    if sha not in state["commits"]:
        sys.stderr.write("Not Found (HTTP 404)\n"); sys.exit(1)
    json.dump(state["commits"][sha], sys.stdout)
elif method == "GET" and "/git/ref/" in endpoint:
    ref = "refs/" + endpoint.split("/git/ref/", 1)[1]
    if ref not in state["refs"]:
        sys.stderr.write("Not Found (HTTP 404)\n"); sys.exit(1)
    json.dump({"ref": ref, "object": {"sha": state["refs"][ref], "type": "commit"}}, sys.stdout)
elif method == "GET" and "/actions/artifacts?per_page=100" in endpoint:
    sys.stdout.write("")  # artifact history is empty/gone
elif method == "POST" and endpoint.endswith("/git/blobs"):
    sha = hashlib.sha1(payload["content"].encode("utf-8")).hexdigest()
    state["blobs"][sha] = payload
    save(); json.dump({"sha": sha}, sys.stdout)
elif method == "POST" and endpoint.endswith("/git/trees"):
    sha = new_sha("tree")
    state["trees"][sha] = payload
    save(); json.dump({"sha": sha}, sys.stdout)
elif method == "POST" and endpoint.endswith("/git/commits"):
    sha = new_sha("commit")
    state["commits"][sha] = {"sha": sha, "message": payload["message"],
                             "tree": {"sha": payload["tree"]},
                             "parents": [{"sha": p} for p in payload.get("parents", [])]}
    save(); json.dump({"sha": sha}, sys.stdout)
elif method == "POST" and endpoint.endswith("/git/refs"):
    ref = payload["ref"]
    if ref in state["refs"]:
        sys.stderr.write("Reference already exists (HTTP 422)\n"); sys.exit(1)
    state["refs"][ref] = payload["sha"]; save()
    json.dump({"ref": ref, "object": {"sha": payload["sha"], "type": "commit"}}, sys.stdout)
elif method == "PATCH" and "/git/refs/" in endpoint:
    if payload.get("force") is not False:
        sys.stderr.write("refusing forced receipt ref update\n"); sys.exit(1)
    ref = "refs/" + endpoint.split("/git/refs/", 1)[1]
    current = state["refs"].get(ref)
    if current is None:
        sys.stderr.write("Not Found (HTTP 404)\n"); sys.exit(1)
    if payload["sha"] != current and not is_ancestor(current, payload["sha"]):
        sys.stderr.write("Update is not a fast forward (HTTP 422)\n"); sys.exit(1)
    state["refs"][ref] = payload["sha"]; save()
    json.dump({"ref": ref, "object": {"sha": payload["sha"], "type": "commit"}}, sys.stdout)
else:
    sys.stderr.write("unexpected gh api: %r\n" % (args,)); sys.exit(1)
'''


@unittest.skipIf(os.name == "nt", "uses a POSIX fake gh executable")
class ReceiptCliIntegrationTests(unittest.TestCase):
    def run_cli(self, args, env):
        return subprocess.run([sys.executable, str(HERE / "apple-tf-receipt.py")] + args,
                              env=env, text=True, capture_output=True)

    def prepare_args(self, root, receipt, base, state, source="release"):
        args = ["prepare", "--repo", REPO, "--source", source, "--version", VERSION,
                "--build-number", BUILD, "--kernel-sha", KERNEL, "--platform",
                "both" if source == "release" else "ios",
                "--receipt", str(receipt), "--base-out", str(base), "--state-out", str(state),
                "--auth-dir", str(Path(root) / "auth"),
                "--workflow-run", "777", "--attempt", "1"]
        if source == "release":
            args += ["--kernel-tag", TAG]
        else:
            args += ["--apple-run-id", "424242", "--apple-run-attempt", "2",
                     "--apple-client-sha", APPLE, "--producer-ref", "testing"]
        return args

    def test_cli_prepare_finish_and_manual_skip_through_the_real_gh_api_shape(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            write_auth(root)
            bin_dir = root / "bin"
            bin_dir.mkdir()
            fake_gh = bin_dir / "gh"
            fake_gh.write_text(FAKE_GH, encoding="utf-8")
            fake_gh.chmod(0o755)
            store = root / "store.json"
            store.write_text(json.dumps({"commits": {}, "blobs": {}, "trees": {},
                                         "refs": {}, "counter": 0}))
            env = os.environ.copy()
            env["PATH"] = str(bin_dir) + os.pathsep + env.get("PATH", "")
            env["MOCK_GH_STATE"] = str(store)
            env.pop("APPLE_TF_STORE_TOKEN", None)

            receipt_path, base_path = root / "receipt.json", root / "intent.json"
            result = self.run_cli(self.prepare_args(
                root, receipt_path, base_path, root / "state.json"), env)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertEqual(json.loads((root / "state.json").read_text())["action"], "sign")
            state = json.loads(store.read_text())
            self.assertEqual(len(state["refs"]), 1)
            self.assertEqual(len(state["commits"]), 1)

            # Builder boundary CLI writes the local materialized receipt; the durable ref stays at
            # the intent commit until finish appends the outcome.
            for platform in ("ios", "macos"):
                for state_name in ("not-uploaded", "uploading", "uploaded"):
                    command = ["mark", "--receipt", str(receipt_path), "--platform", platform,
                               "--state", state_name]
                    if state_name == "uploaded":
                        command += ["--bundle-id", "com.example.app", "--exit-code", "0"]
                    marked = self.run_cli(command, env)
                    self.assertEqual(marked.returncode, 0, marked.stdout + marked.stderr)
            write_auth(root)
            finish = self.run_cli([
                "finish", "--repo", REPO, "--source", "release", "--version", VERSION,
                "--build-number", BUILD, "--kernel-sha", KERNEL, "--kernel-tag", TAG,
                "--platform", "both", "--receipt", str(receipt_path),
                "--base-receipt", str(base_path), "--sign-outcome", "success",
                "--auth-dir", str(root / "auth"), "--workflow-run", "777", "--attempt", "1"], env)
            self.assertEqual(finish.returncode, 0, finish.stdout + finish.stderr)
            self.assertIn("durable receipt outcome persisted: sequence 2", finish.stdout)
            state = json.loads(store.read_text())
            self.assertEqual(len(state["refs"]), 1)
            self.assertEqual(len(state["commits"]), 2)
            refs_before = dict(state["refs"])
            commits_before = dict(state["commits"])

            # A manual later run with artifact history gone (fake returns no artifacts) and a
            # different local receipt path must read the same durable ledger and skip signing.
            manual_receipt = root / "manual-receipt.json"
            manual = self.run_cli(self.prepare_args(
                root, manual_receipt, root / "manual-intent.json", root / "manual-state.json"),
                env)
            self.assertEqual(manual.returncode, 0, manual.stdout + manual.stderr)
            manual_state = json.loads((root / "manual-state.json").read_text())
            self.assertEqual(manual_state["action"], "skip")
            self.assertEqual(manual_state["receipt_source"], "durable")
            after = json.loads(store.read_text())
            self.assertEqual(after["refs"], refs_before)
            self.assertEqual(after["commits"], commits_before)

            # Tampering with the head commit envelope (an impossible/unbound state) fails closed.
            tampered = json.loads(store.read_text())
            head = tampered["refs"][next(iter(tampered["refs"]))]
            tampered["commits"][head]["message"] = tampered["commits"][head]["message"].replace(
                '"sequence":2', '"sequence":9', 1)
            store.write_text(json.dumps(tampered))
            failed = self.run_cli(self.prepare_args(
                root, root / "tampered.json", root / "tampered-intent.json",
                root / "tampered-state.json"), env)
            self.assertNotEqual(failed.returncode, 0)
            self.assertRegex(failed.stderr, "sequence|contiguous|gap")

            # A real ASC readback CLI import (durable-addressable identity + evidence) is append-only
            # and visible to a fresh prepare from another environment.
            evidence = root / "evidence.json"
            evidence.write_text(json.dumps(asc_readback(
                checked_at="2026-12-24T03:20:00Z", processing_state="VALID",
                internal_build_state="IN_BETA_TESTING")))
            # Restore the untampered store for the import/remote step.
            store.write_text(json.dumps({"commits": commits_before,
                                         "blobs": state.get("blobs", {}), "trees": state.get("trees", {}),
                                         "refs": refs_before, "counter": state.get("counter", 0)}))
            imported = self.run_cli([
                "import-asc", "--repo", REPO, "--source", "release", "--version", VERSION,
                "--build-number", BUILD, "--kernel-sha", KERNEL, "--kernel-tag", TAG,
                "--evidence", str(evidence), "--receipt", str(receipt_path)], env)
            self.assertEqual(imported.returncode, 0, imported.stdout + imported.stderr)
            self.assertIn("ASC readback imported to durable receipt", imported.stdout)
            remote = root / "remote"
            remote.mkdir()
            write_auth(remote)
            remote_result = self.run_cli(self.prepare_args(
                remote, remote / "receipt.json", remote / "intent.json",
                remote / "state.json"), env)
            self.assertEqual(remote_result.returncode, 0, remote_result.stdout + remote_result.stderr)
            remote_state = json.loads((remote / "state.json").read_text())
            self.assertEqual(remote_state["action"], "skip")
            self.assertEqual(remote_state["receipt_source"], "durable")
            remote_doc = json.loads((remote / "receipt.json").read_text())
            self.assertEqual(remote_doc["platforms"]["ios"]["state"], "internal-testing")


if __name__ == "__main__":
    unittest.main(verbosity=2)
