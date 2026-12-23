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


class FakeGitHubStore:
    """Stateful fake of the GitHub git refs/tags API used by the durable receipt store."""

    def __init__(self):
        self.tag_objects = {}
        self.refs = {}

    def _matching(self, api_ref):
        prefix = "refs/" + api_ref.rstrip("/")
        rows = []
        for ref, sha in sorted(self.refs.items()):
            if ref.startswith(prefix):
                rows.append({"ref": ref, "object": {"sha": sha, "type": "tag"}})
        return rows

    def gh(self, args, binary=False, env=None):
        self.assert_api(args, binary)
        endpoint = next(arg for arg in args if arg.startswith("repos/"))
        if "/git/matching-refs/" in endpoint:
            api_ref = endpoint.split("/git/matching-refs/", 1)[1]
            rows = self._matching(api_ref)
            if "--jq" in args:
                return "".join("\t".join([r["ref"], r["object"]["sha"], r["object"]["type"]]) + "\n"
                               for r in rows)
            return json.dumps(rows)
        if "/git/tags/" in endpoint:
            sha = endpoint.rsplit("/", 1)[1]
            if sha not in self.tag_objects:
                raise receipt.ReceiptError("gh api failed: Not Found")
            return json.dumps(self.tag_objects[sha])
        if "/git/ref/" in endpoint:
            ref = "refs/" + endpoint.split("/git/ref/", 1)[1]
            sha = self.refs.get(ref)
            if not sha:
                raise receipt.ReceiptError("gh api failed: Not Found")
            return json.dumps({"ref": ref, "object": {"sha": sha, "type": "tag"}})
        if "/actions/artifacts?per_page=100" in endpoint:
            return ""  # artifact history is gone/empty; durable reads must carry recovery
        raise AssertionError(f"FakeGitHubStore: unexpected read {args}")

    def gh_json(self, args, payload, env=None):
        self.assert_api(args, False)
        endpoint = next(arg for arg in args if arg.startswith("repos/"))
        if endpoint.endswith("/git/tags"):
            message = payload["message"]
            sha = hashlib.sha1(message.encode("utf-8")).hexdigest()
            self.tag_objects[sha] = {"sha": sha, "tag": payload["tag"], "message": message,
                                     "object": {"type": payload["type"], "sha": payload["object"]}}
            return {"sha": sha}
        if endpoint.endswith("/git/refs"):
            ref = payload["ref"]
            if ref in self.refs:
                raise receipt.ReceiptError("gh api failed: Reference already exists")
            self.refs[ref] = payload["sha"]
            return {"ref": ref, "object": {"sha": payload["sha"], "type": "tag"}}
        raise AssertionError(f"FakeGitHubStore: unexpected write {args}")

    def assert_api(self, args, binary):
        assert args[0] == "api" and not binary
        assert not any(arg.startswith("--method=PATCH") for arg in args)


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
                  workflow_run="777", attempt="1")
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

    def test_hosted_upload_then_manual_retry_survives_artifact_purge_without_reupload(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            args = prepare_namespace(root)
            self.assertEqual(receipt.prepare(args), 0)
            state = json.loads((root / "state.json").read_text())
            self.assertEqual(state["action"], "sign")
            self.assertEqual(state["receipt_source"], "new")
            self.assertEqual(state["durable_sequence"], 1)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            self.assertEqual(receipt.finish(finish_namespace(root)), 0)
            durable = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(durable["sequence"], 2)
            self.assertEqual(durable["reason"], "upload result: success")
            self.assertEqual(durable["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(durable["receipt"]["platforms"]["macos"]["state"], "uploaded")
            refs_before = dict(self.fake.refs)

            # Artifacts are gone (fake returns an empty list). A later manual prepare for the same
            # release identity/build must use the durable chain and skip without re-signing.
            manual = prepare_namespace(root, receipt=str(root / "manual-receipt.json"),
                                       base_out=str(root / "manual-intent.json"),
                                       state_out=str(root / "manual-state.json"),
                                       workflow_run="", attempt="")
            self.assertEqual(receipt.prepare(manual), 0)
            state = json.loads((root / "manual-state.json").read_text())
            self.assertEqual(state["action"], "skip")
            self.assertEqual(state["receipt_source"], "durable")
            self.assertEqual(self.fake.refs, refs_before, "a no-op retry must not append a receipt")
            self.assertEqual(receipt.decide(receipt.load_receipt(manual.receipt), ["ios", "macos"])["action"],
                             "skip")

    def test_partial_platform_state_retries_only_missing_platform_and_requires_prepared_intent(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(receipt.prepare(prepare_namespace(root)), 0)
            # Simulate a run where iOS was accepted and macOS failed before uploading.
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
            # The prepared upload may run the macOS builder, but a raw action read must still block
            # an unresolved uploading state; only the publish orchestrator's prepared flag lifts it.
            self.assertEqual(receipt.action_for(retry_doc, "macos", prepared=False), "block-uploading")
            self.assertEqual(receipt.action_for(retry_doc, "macos", prepared=True), "upload")
            self.assertEqual(receipt.action_for(retry_doc, "ios", prepared=True), "skip-uploaded")
            self.assertGreater(receipt.load_durable_receipt(REPO, identity())["sequence"], seq)

            # Mark only macOS uploaded on the retry receipt.
            doc = receipt.load_receipt(retry.receipt)
            receipt.mark_builder_state(doc, "macos", "not-uploaded")
            receipt.mark_builder_state(doc, "macos", "uploading")
            receipt.mark_builder_state(doc, "macos", "uploaded", upload_exit=0)
            receipt.save_receipt(retry.receipt, doc)
            write_auth(root)
            retry_finish = finish_namespace(
                root, receipt=retry.receipt, base_receipt=retry.base_out)
            self.assertEqual(receipt.finish(retry_finish), 0)
            final = receipt.load_durable_receipt(REPO, identity())
            self.assertEqual(final["receipt"]["platforms"]["ios"]["state"], "uploaded")
            self.assertEqual(final["receipt"]["platforms"]["macos"]["state"], "uploaded")
            self.assertEqual(receipt.decide(final["receipt"], ["ios", "macos"])["action"], "skip")

    def test_missing_prepared_intent_or_tampered_chain_fails_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(receipt.prepare(prepare_namespace(root)), 0)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            intent = root / "intent.json"
            # A missing durable store after prepare (lost tags) is not a new build.
            self.fake.refs.clear()
            with self.assertRaisesRegex(receipt.ReceiptError, "durable receipt is missing"):
                receipt.finish(finish_namespace(root))
            self.assertEqual(intent.exists(), True)

            # Rebuild a fresh durable chain, then tamper with message bytes without moving the ref.
            fresh = root / "fresh"
            fresh.mkdir()
            self.assertEqual(receipt.prepare(prepare_namespace(fresh)), 0)
            ref = next(iter(self.fake.refs))
            sha = self.fake.refs[ref]
            self.fake.tag_objects[sha]["message"] = self.fake.tag_objects[sha]["message"].replace(
                '"reason":"pre-upload intent"', '"reason":"pre-upload intent "', 1)
            with self.assertRaisesRegex(receipt.ReceiptError, "digest|tampered|hashes"):
                receipt.load_durable_receipt(REPO, identity())

    def test_durable_chain_gap_duplicate_and_wrong_target_fail_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(receipt.prepare(prepare_namespace(root)), 0)
            mark_local_uploaded(root, ["ios", "macos"])
            write_auth(root)
            self.assertEqual(receipt.finish(finish_namespace(root)), 0)
            refs = dict(self.fake.refs)
            seq1 = next(ref for ref in refs if "/000001-" in ref)
            seq2 = next(ref for ref in refs if "/000002-" in ref)

            # Deleting the first link leaves sequence 2 pointing at a missing previous tag.
            del self.fake.refs[seq1]
            with self.assertRaisesRegex(receipt.ReceiptError, "gap|contiguous|chain"):
                receipt.load_durable_receipt(REPO, identity())
            self.fake.refs = dict(refs)

            # A second ref claiming the same sequence (different message digest) is ambiguous.
            duplicate = seq2.rsplit("-", 1)[0] + "-" + "0" * 16
            self.fake.refs[duplicate] = self.fake.refs[seq2]
            with self.assertRaisesRegex(receipt.ReceiptError, "gap or duplicate|duplicate"):
                receipt.load_durable_receipt(REPO, identity())
            self.fake.refs = dict(refs)

            # A validly named tag whose inner object points at another commit is not this receipt.
            seq2_sha = self.fake.refs[seq2]
            original_object = dict(self.fake.tag_objects[seq2_sha]["object"])
            self.fake.tag_objects[seq2_sha]["object"]["sha"] = "c" * 40
            with self.assertRaisesRegex(receipt.ReceiptError, "kernel commit|different|points"):
                receipt.load_durable_receipt(REPO, identity())
            self.fake.tag_objects[seq2_sha]["object"] = original_object

            # A lightweight ref instead of an annotated tag is refused by the API type.
            self.fake._matching_original = self.fake._matching
            self.fake._matching = lambda api_ref: [
                dict(row, object=dict(row["object"], type="commit"))
                for row in self.fake._matching_original(api_ref)]
            with self.assertRaisesRegex(receipt.ReceiptError, "annotated tag"):
                receipt.load_durable_receipt(REPO, identity())
            self.fake._matching = self.fake._matching_original

    def test_cross_candidate_source_and_kernel_identities_conflict_while_new_build_recovers(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(receipt.prepare(prepare_namespace(root, source="candidate")), 0)
            # Same version/build/kernel: a different candidate tuple must not be treated as a fresh
            # receipt (the durable key digest differs, but the build identity conflicts).
            other = receipt.make_identity(REPO, "candidate", VERSION, BUILD, KERNEL,
                                          apple_run_id=999, apple_run_attempt=1,
                                          apple_client_sha=APPLE, producer_ref="testing")
            with self.assertRaisesRegex(receipt.ReceiptError, "different source or candidate/kernel"):
                receipt.load_durable_receipt(REPO, other)
            release_view = receipt.make_identity(REPO, "release", VERSION, BUILD, KERNEL,
                                                 kernel_tag=TAG)
            with self.assertRaisesRegex(receipt.ReceiptError, "different source or candidate/kernel"):
                receipt.load_durable_receipt(REPO, release_view)
            different_kernel = receipt.make_identity(
                REPO, "candidate", VERSION, BUILD, "d" * 40, apple_run_id=424242,
                apple_run_attempt=2, apple_client_sha=APPLE, producer_ref="testing")
            with self.assertRaisesRegex(receipt.ReceiptError, "different source or candidate/kernel"):
                receipt.load_durable_receipt(REPO, different_kernel)
            # An explicit new build number is a different Apple build identity and is allowed even
            # while the old build's unresolved uploading receipt remains.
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
            self.assertEqual(receipt.prepare(prepare_namespace(root)), 0)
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
            self.assertEqual(self.fake.refs, refs, "blocked retry must not append or overwrite state")

    def test_finish_refuses_a_concurrent_durable_change_and_legacy_artifacts_seed_the_store(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.assertEqual(receipt.prepare(prepare_namespace(root)), 0)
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

        # Legacy artifact-only state (no durable refs yet) with both platforms uploaded: prepare
        # must not sign, and must seed a durable snapshot so later artifact expiry is harmless.
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self.fake.refs.clear()
            self.fake.tag_objects.clear()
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
            refs_before = dict(self.fake.refs)
            # Now artifacts are purged; a second prepare reads only the durable chain.
            with patch.object(receipt, "load_prior_receipt",
                              side_effect=AssertionError("artifact fallback must not be read")):
                args = prepare_namespace(root, receipt=str(root / "again.json"),
                                         base_out=str(root / "again-intent.json"),
                                         state_out=str(root / "again-state.json"))
                self.assertEqual(receipt.prepare(args), 0)
            self.assertEqual(json.loads((root / "again-state.json").read_text())["action"], "skip")
            self.assertEqual(self.fake.refs, refs_before)


FAKE_GH = r'''#!/usr/bin/env python3
import hashlib, json, os, sys
state_path = os.environ["MOCK_GH_STATE"]
state = json.load(open(state_path, encoding="utf-8"))
args = sys.argv[1:]
if not args or args[0] != "api":
    sys.stderr.write("unexpected gh command: %r\n" % (args,)); sys.exit(1)
endpoint = next(a for a in args if a.startswith("repos/"))
method_post = "--method" in args and args[args.index("--method") + 1] == "POST"
payload = json.load(sys.stdin) if "--input" in args else None
def save():
    with open(state_path, "w", encoding="utf-8") as out:
        json.dump(state, out)
if "/git/matching-refs/" in endpoint:
    ref = endpoint.split("/git/matching-refs/", 1)[1]
    rows = [{"ref": r, "object": {"sha": s, "type": "tag"}}
            for r, s in sorted(state["refs"].items()) if r.startswith("refs/" + ref)]
    if "--jq" in args:
        sys.stdout.write("".join("\t".join([r["ref"], r["object"]["sha"], r["object"]["type"]]) + "\n" for r in rows))
    else:
        json.dump(rows, sys.stdout)
elif "/git/tags/" in endpoint and not method_post:
    sha = endpoint.rsplit("/", 1)[1]
    if sha not in state["tags"]:
        sys.stderr.write("Not Found\n"); sys.exit(1)
    json.dump(state["tags"][sha], sys.stdout)
elif "/git/tags" in endpoint and method_post:
    message = payload["message"]
    sha = hashlib.sha1(message.encode("utf-8")).hexdigest()
    state["tags"][sha] = {"sha": sha, "tag": payload["tag"], "message": message,
                          "object": {"type": payload["type"], "sha": payload["object"]}}
    save(); json.dump({"sha": sha}, sys.stdout)
elif endpoint.endswith("/git/refs") and method_post:
    ref = payload["ref"]
    if ref in state["refs"]:
        sys.stderr.write("Reference already exists\n"); sys.exit(1)
    state["refs"][ref] = payload["sha"]; save()
    json.dump({"ref": ref, "object": {"sha": payload["sha"], "type": "tag"}}, sys.stdout)
elif "/git/ref/" in endpoint:
    ref = "refs/" + endpoint.split("/git/ref/", 1)[1]
    if ref not in state["refs"]:
        sys.stderr.write("Not Found\n"); sys.exit(1)
    json.dump({"ref": ref, "object": {"sha": state["refs"][ref], "type": "tag"}}, sys.stdout)
elif "/actions/artifacts?per_page=100" in endpoint:
    sys.stdout.write("")  # artifact history is empty/gone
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
            bin_dir = root / "bin"
            bin_dir.mkdir()
            fake_gh = bin_dir / "gh"
            fake_gh.write_text(FAKE_GH, encoding="utf-8")
            fake_gh.chmod(0o755)
            store = root / "store.json"
            store.write_text(json.dumps({"tags": {}, "refs": {}}))
            env = os.environ.copy()
            env["PATH"] = str(bin_dir) + os.pathsep + env.get("PATH", "")
            env["MOCK_GH_STATE"] = str(store)
            env.pop("APPLE_TF_STORE_TOKEN", None)

            receipt_path, base_path = root / "receipt.json", root / "intent.json"
            result = self.run_cli(self.prepare_args(
                root, receipt_path, base_path, root / "state.json"), env)
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertEqual(json.loads((root / "state.json").read_text())["action"], "sign")
            self.assertEqual(len(json.loads(store.read_text())["refs"]), 1)

            # Builder boundary CLI writes only the local materialized receipt.
            for platform in ("ios", "macos"):
                for state in ("not-uploaded", "uploading", "uploaded"):
                    command = ["mark", "--receipt", str(receipt_path), "--platform", platform,
                               "--state", state]
                    if state == "uploaded":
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
            self.assertEqual(len(state["refs"]), 2)
            refs_before = dict(state["refs"])

            # A manual later run with artifact history gone (fake returns no artifacts) and a
            # different local receipt path must read the same durable chain and skip signing.
            manual_receipt = root / "manual-receipt.json"
            manual = self.run_cli(self.prepare_args(
                root, manual_receipt, root / "manual-intent.json", root / "manual-state.json"),
                env)
            self.assertEqual(manual.returncode, 0, manual.stdout + manual.stderr)
            manual_state = json.loads((root / "manual-state.json").read_text())
            self.assertEqual(manual_state["action"], "skip")
            self.assertEqual(manual_state["receipt_source"], "durable")
            self.assertEqual(json.loads(store.read_text())["refs"], refs_before)

            # Tampering with the stored tag object message makes the next read fail closed.
            tampered = json.loads(store.read_text())
            sha = next(iter(tampered["tags"]))
            tampered["tags"][sha]["message"] = tampered["tags"][sha]["message"].replace(
                '"sequence":1', '"sequence": 1', 1)
            store.write_text(json.dumps(tampered))
            failed = self.run_cli(self.prepare_args(
                root, root / "tampered.json", root / "tampered-intent.json",
                root / "tampered-state.json"), env)
            self.assertNotEqual(failed.returncode, 0)
            self.assertRegex(failed.stderr, "digest|tampered|hash")


if __name__ == "__main__":
    unittest.main(verbosity=2)
