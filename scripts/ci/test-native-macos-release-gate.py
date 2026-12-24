#!/usr/bin/env python3
"""Guard Darwin release-unit execution, reporting, and safe reuse.

The formal kernel release uses to run the same Darwin-tags release unit suite twice: first in
native-macos.yml before approval, then in client-macos.yml during the product build. This test
fixes the shared execution contract and the narrow handoff that lets the second copy be skipped:

  native-macos.yml runs both required steps and optionally writes/uploads a report bound to its
  exact run/attempt; kernel-release passes the explicit reuse input; client-macos asks the
  existing latest-attempt evidence reader and the report validator before skipping ONLY the pure
  unit step. Report I/O failures leave native green but make reuse ineligible. Every product step
  remains present and mandatory, and standalone dispatches always run.

The negative controls mutate each of those guarantees and must be rejected. Additional pure
validator controls cover package/tag/toolchain/environment drift, stale attempts, missing or
malformed artifacts and a later native failure revoking an old green report.
"""

from __future__ import annotations

import copy
import datetime
import hashlib
import importlib.util
import json
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import zipfile
from unittest import mock

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
CLIENT = ROOT / ".github/workflows/client-macos.yml"
NATIVE = ROOT / ".github/workflows/native-macos.yml"
KERNEL = ROOT / ".github/workflows/kernel-release.yml"
APPROVAL = ROOT / "scripts/ci/release-approval.sh"
HELPER = ROOT / "scripts/ci/darwin-unit-reuse.py"

EXPECTED_PACKAGES = (
    "./option",
    "./transport/...",
    "./protocol/...",
    "./common/httpclient",
    "./common/tls",
    "./common/trafficclass",
    "./common/trafficsched",
    "./include",
    "./route",
    "./adapter/...",
    "./dns/...",
    "./service/...",
    "./experimental/clashmode",
)
REPO = "owner/repo"
SHA = "a" * 40
OTHER_SHA = "b" * 40
RUN_ID = 77001
ATTEMPT = 3
REPORT_NAME = "darwin-unit-report.json"


def _load_helper():
    spec = importlib.util.spec_from_file_location("darwin_unit_reuse", HELPER)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


helper = _load_helper()


def _steps(workflow, job):
    return list((((workflow.get("jobs") or {}).get(job) or {}).get("steps") or []))


def _named(steps, name):
    return [step for step in steps if step.get("name") == name]


def _one(steps, name):
    matches = _named(steps, name)
    return matches[0] if len(matches) == 1 else None


def _literal_workflow_env(path, job_name, step_name):
    """Read the actual workflow env declarations for one unit step.

    Only literal scalar values are returned. GitHub expressions (for example GH_TOKEN) are not
    runner inputs for the unit command and are deliberately omitted from this fixture. This reads
    the real YAML files; it is not a hand-crafted hypothetical environment.
    """
    workflow = yaml.safe_load(path.read_text(encoding="utf-8"))
    job = (workflow.get("jobs") or {}).get(job_name) or {}
    step = _one(job.get("steps") or [], step_name)
    if step is None:
        raise AssertionError("missing workflow step %r in %s" % (step_name, path))
    declared = {}
    for layer in (workflow.get("env") or {}, job.get("env") or {}, step.get("env") or {}):
        for key, value in layer.items():
            if isinstance(value, str) and "${{" not in value:
                declared[str(key)] = value
    return declared


def _helper_contract():
    env = os.environ.copy()
    env["GOPRIVATE"] = helper.REQUIRED_GOPRIVATE
    output = subprocess.run(
        [sys.executable, str(HELPER), "contract"], capture_output=True, text=True,
        env=env, check=True,
    ).stdout
    return json.loads(output)


def validate(client_text, native_text, approval_text, kernel_text, contract):
    errors = []
    try:
        client = yaml.safe_load(client_text)
        native = yaml.safe_load(native_text)
        kernel = yaml.safe_load(kernel_text)
    except yaml.YAMLError as exc:
        return [f"workflow is not valid YAML: {exc}"]

    native_steps = _steps(native, "naive-uot")
    client_steps = _steps(client, "macos-arm64")
    unit = _one(native_steps, "release macOS unit suite (Darwin tags)")
    uot = _one(native_steps, "the UoT write contract under the shipped Darwin profile")
    client_unit = _one(client_steps, "unit tests (macOS tags)")
    if unit is None:
        errors.append("native-macos.yml has no unique release macOS unit suite step")
    if uot is None:
        errors.append("native-macos.yml has no unique UoT write contract step")
    if client_unit is None:
        errors.append("client-macos.yml has no unique unit tests (macOS tags) step")
    if unit is None or uot is None or client_unit is None:
        return errors

    # One shared execution contract, not two lists that can drift while the report says otherwise.
    if contract.get("suite") != "darwin-release-unit":
        errors.append("shared Darwin unit contract has the wrong suite name")
    if tuple(contract.get("packages") or ()) != EXPECTED_PACKAGES:
        errors.append("shared Darwin unit contract package list differs from the release list")
    expected_scalars = {
        "goos": "darwin", "goarch": "arm64", "cgo_enabled": "1",
        "goprivate": helper.REQUIRED_GOPRIVATE, "count": 1, "timeout": "25m",
    }
    for key, value in expected_scalars.items():
        if contract.get(key) != value:
            errors.append(f"shared Darwin unit contract {key}={contract.get(key)!r}, expected {value!r}")
    if contract.get("tags") != (ROOT / "release/DEFAULT_BUILD_TAGS").read_text(encoding="utf-8").rstrip("\r\n"):
        errors.append("shared Darwin unit contract tags differ from release/DEFAULT_BUILD_TAGS")

    run_unit_command = "python3 scripts/ci/darwin-unit-reuse.py run-unit"
    for workflow_name, step in (("native", unit), ("client", client_unit)):
        run = step.get("run") or ""
        if run_unit_command not in run:
            errors.append(f"{workflow_name} unit step does not execute the shared Darwin unit contract")
        if re.search(r"\bgo\s+test\b", run):
            errors.append(f"{workflow_name} unit step has a second uncoupled go test invocation")
        if step.get("continue-on-error"):
            errors.append(f"{workflow_name} unit step must not continue on error")

    # Native: required steps are unconditional, report records their outcomes, and the artifact
    # name pins this attempt so an older successful report cannot be mistaken for a rerun.
    native_job = (native.get("jobs") or {}).get("naive-uot") or {}
    if "if" in native_job:
        errors.append("native-macos.yml release job must not be conditional")
    for required in (unit, uot):
        if "if" in required:
            errors.append(f"native-macos.yml required step {required.get('name')!r} must not be conditional")
        if required.get("continue-on-error"):
            errors.append(f"native-macos.yml required step {required.get('name')!r} must not continue on error")
    uot_run = uot.get("run") or ""
    for needle in (
        "export GOOS=darwin GOARCH=arm64 CGO_ENABLED=1",
        '-count=3 -timeout 25m -v',
        "TestUoTFirstDialStartsThePrimaryEngineOnceAndIdleReleaseTearsItDown",
        "TestARealTCPFlowAndARealUoTSessionBothCarryBytes",
        'if [ "$count" != "3" ]',
    ):
        if needle not in uot_run:
            errors.append(f"native UoT contract lost its independent count=3 guard: {needle!r}")
    if not unit.get("id") or unit.get("id") != "darwin-unit-suite":
        errors.append("native unit step must have id darwin-unit-suite for its recorded outcome")
    if uot.get("id") != "naive-uot-contract":
        errors.append("native UoT step must have id naive-uot-contract for its recorded outcome")
    report = _one(native_steps, "write the exact-attempt Darwin unit evidence report")
    upload = _one(native_steps, "upload the exact-attempt Darwin unit evidence report")
    if report is None or upload is None:
        errors.append("native-macos.yml must write and upload the exact-attempt Darwin report")
    if report is not None and upload is not None:
        if report.get("id") != "darwin-unit-evidence":
            errors.append("native optional report step must have id darwin-unit-evidence")
        if native_steps.index(report) <= max(native_steps.index(unit), native_steps.index(uot)):
            errors.append("native report must be written after both required test steps")
        if native_steps.index(upload) != native_steps.index(report) + 1:
            errors.append("native report upload must immediately follow its writing step")
        if "always()" in str(report.get("if") or "") or "failure()" in str(report.get("if") or ""):
            errors.append("native report must not be written after a failed gate")
        if "always()" in str(upload.get("if") or "") or "failure()" in str(upload.get("if") or ""):
            errors.append("native report must not be uploaded after a failed gate")
        if report.get("continue-on-error") is not True:
            errors.append("native report writing must be optional (continue-on-error: true) after the hard test gates")
        if upload.get("continue-on-error") is not True:
            errors.append("native report upload must be optional (continue-on-error: true) after the hard test gates")
        if "steps.darwin-unit-evidence.outcome == 'success'" not in str(upload.get("if") or ""):
            errors.append("native report upload must run only after the optional report step succeeded")
        report_run = report.get("run") or ""
        if "python3 scripts/ci/darwin-unit-reuse.py record" not in report_run:
            errors.append("native report step does not call the report writer")
        report_env = report.get("env") or {}
        if "steps.darwin-unit-suite.outcome" not in str(report_env.get("DARWIN_UNIT_OUTCOME", "")):
            errors.append("native report does not capture the unit step outcome")
        if "steps.naive-uot-contract.outcome" not in str(report_env.get("DARWIN_UOT_OUTCOME", "")):
            errors.append("native report does not capture the UoT step outcome")
        if not str(upload.get("uses") or "").startswith("actions/upload-artifact@"):
            errors.append("native report is not uploaded with actions/upload-artifact")
        upload_with = upload.get("with") or {}
        artifact_name = str(upload_with.get("name") or "")
        if (not artifact_name.startswith("native-darwin-unit-report-")
                or "github.run_id" not in artifact_name or "github.run_attempt" not in artifact_name):
            errors.append("native report artifact name does not pin run id and attempt")
        if str(upload_with.get("path") or "") != "build/darwin-unit-reuse/darwin-unit-report.json":
            errors.append("native report upload is not the validated single report path")
        if upload_with.get("if-no-files-found") != "error":
            errors.append("native report upload must record a missing report as an optional step failure")

    # Exactly the two report steps may be continue-on-error. Required tests, the runner selector
    # and every job itself stay hard gates, so report I/O can only remove reuse eligibility.
    optional_names = {
        "write the exact-attempt Darwin unit evidence report",
        "upload the exact-attempt Darwin unit evidence report",
    }
    for job_name, job in (native.get("jobs") or {}).items():
        if job.get("continue-on-error"):
            errors.append(f"native job {job_name!r} must not continue on error")
        for step in job.get("steps") or []:
            if step.get("continue-on-error") and step.get("name") not in optional_names:
                errors.append(f"native step {step.get('name')!r} must not be optional")

    # Client: only the pure unit step is conditional; nothing product-specific can be skipped.
    gate = _one(client_steps, "check the latest native Darwin unit report for this exact candidate")
    if gate is None:
        errors.append("client-macos.yml has no exact-SHA native report gate")
    else:
        gate_run = gate.get("run") or ""
        if "release-artifacts.sh evidence-state" not in gate_run:
            errors.append("client report gate does not use the existing latest-attempt evidence reader")
        if "--workflow native-macos.yml" not in gate_run or "--allow-not-ready" not in gate_run:
            errors.append("client report gate does not read latest native-macos.yml live evidence")
        if "python3 scripts/ci/darwin-unit-reuse.py decide" not in gate_run:
            errors.append("client report gate does not call the report/source/environment validator")
        if "skip=true" in gate_run:
            errors.append("client report gate must not write skip=true itself")
        if "GH_TOKEN" not in (gate.get("env") or {}):
            errors.append("client report gate has no GitHub token for read-only evidence access")
        gate_if = str(gate.get("if") or "")
        if "inputs.reuse_darwin_unit_report" not in gate_if:
            errors.append("client report gate must require the explicit workflow_call reuse input")
        if "github.event_name" in gate_if:
            errors.append("client report gate must not key off event_name: the called workflow sees the caller's event")
        if client_steps.index(gate) >= client_steps.index(client_unit):
            errors.append("client report gate must run before the unit step")
    unit_if = str(client_unit.get("if") or "")
    if "steps.darwin-unit-report.outputs.skip" not in unit_if or "!= 'true'" not in unit_if:
        errors.append("client unit step is not gated on the validated skip output")
    if not any(step.get("if") and "steps.darwin-unit-report.outputs.skip" in str(step.get("if"))
               for step in [client_unit]):
        errors.append("client unit step lost its validated skip condition")
    for step in client_steps:
        if step is client_unit:
            continue
        if "darwin-unit-report.outputs.skip" in str(step.get("if") or ""):
            errors.append(f"product-specific client step {step.get('name')!r} must never be skipped by Darwin reuse")
        if step.get("continue-on-error"):
            errors.append(f"client step {step.get('name')!r} must not continue on error")
    for required_name in (
        "A-line native TUN tests (Darwin only)",
        "A-line before-red contrast (mutations)",
        "build macOS core",
        "headless smoke test (native Web API, no GUI)",
        "full capability verification",
        "write BUILD-INFO and SHA256",
        "upload artifact",
    ):
        if _one(client_steps, required_name) is None:
            errors.append(f"client-macos.yml lost required product step {required_name!r}")

    on = client.get("on") or client.get(True) or {}
    call_inputs = (on.get("workflow_call") or {}).get("inputs") or {}
    dispatch_inputs = (on.get("workflow_dispatch") or {}).get("inputs") or {}
    reuse_input = call_inputs.get("reuse_darwin_unit_report") or {}
    if reuse_input.get("default") is not False or reuse_input.get("type") != "boolean":
        errors.append("workflow_call reuse_darwin_unit_report must default false boolean")
    if "reuse_darwin_unit_report" in dispatch_inputs:
        errors.append("workflow_dispatch must not expose the kernel-only reuse opt-in")
    if (client.get("permissions") or {}).get("actions") != "read":
        errors.append("client-macos.yml needs actions:read for the read-only native report check")

    kernel_macos = ((kernel.get("jobs") or {}).get("macos") or {})
    if str(kernel_macos.get("uses") or "") != "./.github/workflows/client-macos.yml":
        errors.append("kernel-release macos job no longer calls client-macos.yml")
    if (kernel_macos.get("with") or {}).get("reuse_darwin_unit_report") is not True:
        errors.append("kernel-release macos call must explicitly opt in to Darwin report reuse")

    required_match = re.search(r"^\s*required=\(([^)]*)\)", approval_text, re.MULTILINE)
    if not required_match or "native-macos.yml" not in required_match.group(1).split():
        errors.append("release-approval.sh no longer requires native-macos.yml in its default evidence list")
    return errors


def structural_controls():
    client = CLIENT.read_text(encoding="utf-8")
    native = NATIVE.read_text(encoding="utf-8")
    approval = APPROVAL.read_text(encoding="utf-8")
    kernel = KERNEL.read_text(encoding="utf-8")
    contract = _helper_contract()
    errors = validate(client, native, approval, kernel, contract)
    if errors:
        for error in errors:
            print(f"FAIL: {error}", file=sys.stderr)
        return 1
    print("PASS: native/client share one Darwin unit contract and client skips only its duplicate under exact evidence")

    bad_contract = copy.deepcopy(contract)
    bad_contract["packages"] = bad_contract["packages"][:-1]
    bad_tags = copy.deepcopy(contract)
    bad_tags["tags"] += ",drift"
    controls = [
        ("missing-native-unit-step", client, native.replace(
            "- name: release macOS unit suite (Darwin tags)", "- name: removed"), approval, kernel, contract),
        ("missing-native-uot-step", client, native.replace(
            "- name: the UoT write contract under the shipped Darwin profile", "- name: removed"),
         approval, kernel, contract),
        ("missing-shared-package", client, native, approval, kernel, bad_contract),
        ("shared-tag-drift", client, native, approval, kernel, bad_tags),
        ("suppressed-native-gate", client, native.replace(
            "        id: darwin-unit-suite\n", "        id: darwin-unit-suite\n        continue-on-error: true\n"),
         approval, kernel, contract),
        ("disabled-native-job", client, native.replace("  naive-uot:\n", "  naive-uot:\n    if: false\n"),
         approval, kernel, contract),
        ("disabled-native-step", client, native.replace(
            "      - name: release macOS unit suite (Darwin tags)\n",
            "      - name: release macOS unit suite (Darwin tags)\n        if: false\n"),
         approval, kernel, contract),
        ("missing-report-outcome", client, native.replace(
            "          DARWIN_UOT_OUTCOME: ${{ steps.naive-uot-contract.outcome }}\n", ""),
         approval, kernel, contract),
        ("report-not-attempt-pinned", client, native.replace(
            "name: native-darwin-unit-report-${{ github.run_id }}-${{ github.run_attempt }}",
            "name: native-darwin-unit-report"), approval, kernel, contract),
        ("report-write-not-optional", client, native.replace(
            "        continue-on-error: true\n        env:\n          DARWIN_UNIT_OUTCOME",
            "        env:\n          DARWIN_UNIT_OUTCOME"), approval, kernel, contract),
        ("report-upload-not-optional", client, native.replace(
            "        if: ${{ steps.darwin-unit-evidence.outcome == 'success' }}\n"
            "        continue-on-error: true\n        uses: actions/upload-artifact@v4",
            "        if: ${{ steps.darwin-unit-evidence.outcome == 'success' }}\n"
            "        uses: actions/upload-artifact@v4"), approval, kernel, contract),
        ("report-uploaded-on-failure", client, native.replace(
            "        if: ${{ steps.darwin-unit-evidence.outcome == 'success' }}\n",
            "        if: always()\n"),
         approval, kernel, contract),
        ("client-unit-not-gated", client.replace(
            "        if: ${{ steps.darwin-unit-report.outputs.skip != 'true' }}\n", ""),
         native, approval, kernel, contract),
        ("client-static-skip", client.replace(
            '            --out "$decision" --github-output "$GITHUB_OUTPUT" || rc=$?\n',
            '            --out "$decision" --github-output "$GITHUB_OUTPUT" || rc=$?\n          echo "skip=true" >> "$GITHUB_OUTPUT"\n'),
         native, approval, kernel, contract),
        ("client-reuse-default-true", client.replace(
            "        description: Allow exact-SHA native Darwin unit report reuse (kernel release only)\n"
            "        type: boolean\n        required: false\n        default: false\n",
            "        description: Allow exact-SHA native Darwin unit report reuse (kernel release only)\n"
            "        type: boolean\n        required: false\n        default: true\n"),
         native, approval, kernel, contract),
        ("dispatch-reuse-input", client.replace(
            "      deep_checks:\n", "      reuse_darwin_unit_report:\n        type: boolean\n        default: false\n      deep_checks:\n", 1),
         native, approval, kernel, contract),
        ("kernel-not-opting-in", client, native, approval, kernel.replace(
            "      reuse_darwin_unit_report: true\n", ""), contract),
        ("build-skipped-by-report", client.replace(
            "      - name: build macOS core\n", "      - name: build macOS core\n        if: ${{ steps.darwin-unit-report.outputs.skip != 'true' }}\n"),
         native, approval, kernel, contract),
        ("approval-gate-missing", client, native, approval.replace(
            "required=(verify.yml release-contract-verify.yml native-macos.yml)",
            "required=(verify.yml release-contract-verify.yml)"), kernel, contract),
    ]
    failed = 0
    for name, case_client, case_native, case_approval, case_kernel, case_contract in controls:
        if not validate(case_client, case_native, case_approval, case_kernel, case_contract):
            print(f"FAIL: negative control {name} was accepted", file=sys.stderr)
            failed += 1
        else:
            print(f"ok   negative control {name} rejected")
    return 1 if failed else 0


def _fixture():
    contract = {
        "suite": "darwin-release-unit",
        "goos": "darwin",
        "goarch": "arm64",
        "cgo_enabled": "1",
        "goprivate": helper.REQUIRED_GOPRIVATE,
        "tags": (ROOT / "release/DEFAULT_BUILD_TAGS").read_text(encoding="utf-8").rstrip("\r\n"),
        "packages": list(EXPECTED_PACKAGES),
        "count": 1,
        "timeout": "25m",
    }
    environment = {
        "runner": {
            "name": "mac-runner-1", "environment": "github-hosted", "os": "macOS",
            "arch": "ARM64", "image_os": "macOS", "image_version": "15-arm64",
        },
        "host": {
            "system": "Darwin", "machine": "arm64", "release": "24.6.0",
            "macos_product_version": "15.6", "macos_build_version": "24G3244",
        },
        "go": {
            "GOVERSION": "go1.27.4", "GOHOSTOS": "darwin", "GOHOSTARCH": "arm64",
            "GOROOT": "/opt/hostedtoolcache/go/1.27.4/arm64",
            "GOPRIVATE": helper.REQUIRED_GOPRIVATE, "GOMAXPROCS": "4", "CC": "clang",
            "GOARM64": "v8.0", "GOAMD64": "v1", "GO386": "sse2", "GOARM": "7",
            "GOWASM": "", "GOEXPERIMENT": "", "GOFLAGS": "", "CGO_CFLAGS": "",
        },
        "go_version": "go version go1.27.4 darwin/arm64",
        "compiler": {
            "cc": "clang", "cc_version": "Apple clang version 17.0.0", "sdk_version": "15.5",
            "sdk_path": "/Applications/Xcode.app/Developer/SDKs/MacOSX.sdk",
            "clang_path": "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/clang",
            "xcode_select_path": "/Applications/Xcode.app/Contents/Developer",
        },
        "test_process_env": {
            "GOOS": "darwin", "GOARCH": "arm64", "CGO_ENABLED": "1",
            "GOPRIVATE": helper.REQUIRED_GOPRIVATE, "GOARM64": "v8.0",
            "GOAMD64": "v1", "CC": "clang",
        },
    }
    report = helper.build_report(
        contract, environment, [], REPO, SHA, RUN_ID, ATTEMPT,
        helper.JOB_KEY, "workflow_dispatch", "refs/heads/testing", ("success", "success"),
    )
    job = {
        "id": 991,
        "name": helper.JOB_NAME,
        "status": "completed",
        "conclusion": "success",
        "steps": [
            {"name": helper.UNIT_STEP, "status": "completed", "conclusion": "success"},
            {"name": helper.UOT_STEP, "status": "completed", "conclusion": "success"},
            {"name": helper.REPORT_WRITE_STEP, "status": "completed", "conclusion": "success"},
            {"name": helper.REPORT_UPLOAD_STEP, "status": "completed", "conclusion": "success"},
        ],
    }
    row = {
        "workflow": "native-macos.yml",
        "workflow_path": ".github/workflows/native-macos.yml",
        "head_sha": SHA,
        "run_id": RUN_ID,
        "run_attempt": ATTEMPT,
        "status": "completed",
        "conclusion": "success",
        "decision": "passed",
        "problem": "",
        "jobs": [job],
    }
    evidence = {"repo": REPO, "head_sha": SHA, "state": "passed", "workflows": [row]}
    return contract, environment, report, evidence


def behavioral_controls():
    contract, environment, report, evidence = _fixture()
    cases = 0
    failures = 0

    calls = []

    def fake_go_run(command, **kwargs):
        calls.append((command, kwargs))
        return mock.Mock(returncode=0 if len(calls) == 1 else 7)

    with mock.patch.dict(os.environ, {
            "GOPRIVATE": helper.REQUIRED_GOPRIVATE, "GOARM64": "v8.4",
            "GOAMD64": "v3", "CGO_CFLAGS": "-O0",
            "CPATH": "/opt/native/include", "MACOSX_DEPLOYMENT_TARGET": "15.0",
            "TMPDIR": "/var/folders/reviewer-random/T",
            "REVIEW_UNCONTROLLED_CLANG_INPUT": "must-not-reach-go-test"}), \
            mock.patch.object(helper.subprocess, "run", side_effect=fake_go_run):
        first_rc = helper.run_unit()
        second_rc = helper.run_unit()
    cases += 1
    expected_command = [
        "go", "test", "-tags", contract["tags"], "-count", "1", "-timeout", "25m",
        *EXPECTED_PACKAGES,
    ]
    if (first_rc == 0 and second_rc == 7 and calls
            and calls[0][0] == expected_command
            and calls[0][1].get("env", {}).get("GOOS") == "darwin"
            and calls[0][1].get("env", {}).get("GOARCH") == "arm64"
            and calls[0][1].get("env", {}).get("CGO_ENABLED") == "1"
            and calls[0][1].get("env", {}).get("GOARM64") == "v8.4"
            and calls[0][1].get("env", {}).get("GOAMD64") == "v3"
            and calls[0][1].get("env", {}).get("CGO_CFLAGS") == "-O0"
            and calls[0][1].get("env", {}).get("CPATH") == "/opt/native/include"
            and calls[0][1].get("env", {}).get("MACOSX_DEPLOYMENT_TARGET") == "15.0"
            and calls[0][1].get("env", {}).get("TMPDIR") == "/tmp"
            and "REVIEW_UNCONTROLLED_CLANG_INPUT" not in calls[0][1].get("env", {})):
        print("ok   shared run-unit invokes the exact Darwin package/tag/target contract")
    else:
        failures += 1
        print(f"FAIL: shared run-unit command differs from the contract: {calls[:1]!r}",
              file=sys.stderr)

    def expect(name, should_pass, report_value, evidence_value, contract_value=None,
               environment_value=None):
        nonlocal cases, failures
        cases += 1
        try:
            helper.validate_reuse(
                report_value, evidence_value, contract_value or contract,
                environment_value or environment, REPO, SHA,
            )
            accepted = True
        except helper.ReuseRejected:
            accepted = False
        if accepted == should_pass:
            print(f"ok   reuse control {name}: {'accepted' if should_pass else 'rejected'}")
        else:
            failures += 1
            print(f"FAIL: reuse control {name} was {'rejected' if should_pass else 'accepted'}",
                  file=sys.stderr)

    expect("exact-SHA green report and equivalent environment", True, report, evidence)
    other_env = copy.deepcopy(environment)
    other_env["runner"]["name"] = "mac-runner-ephemeral-2"
    expect("equivalent environment with another ephemeral runner name", True,
           report, evidence, environment_value=other_env)
    for name, mutate in (
        ("package list", lambda r: r["contract"]["packages"].append("./extra")),
        ("build tags", lambda r: r["contract"].__setitem__("tags", r["contract"]["tags"] + ",drift")),
        ("GOPRIVATE", lambda r: r["contract"].__setitem__("goprivate", "example.invalid/*")),
        ("GOOS", lambda r: r["contract"].__setitem__("goos", "linux")),
        ("GOARCH", lambda r: r["contract"].__setitem__("goarch", "amd64")),
        ("CGO_ENABLED", lambda r: r["contract"].__setitem__("cgo_enabled", "0")),
        ("test count", lambda r: r["contract"].__setitem__("count", 2)),
        ("test timeout", lambda r: r["contract"].__setitem__("timeout", "10m")),
        ("source SHA", lambda r: r.__setitem__("head_sha", OTHER_SHA)),
        ("run attempt", lambda r: r.__setitem__("run_attempt", ATTEMPT - 1)),
        ("unit step failure", lambda r: r["steps"][0].__setitem__("outcome", "failure")),
        ("UoT step skipped", lambda r: r["steps"][1].__setitem__("outcome", "skipped")),
        ("incomplete environment", lambda r: r.__setitem__("environment_complete", False)),
        ("different public GOARM64 summary",
         lambda r: r["environment_summary"]["go"].__setitem__("GOARM64", "v8.4")),
    ):
        changed = copy.deepcopy(report)
        mutate(changed)
        expect(name + " drift", False, changed, evidence)

    # Environment drift is tested against the client's local measurement; uploaded reports now
    # carry only the safe summary plus a fingerprint. The digest still catches raw-only fields.
    for name, mutate in (
        ("runner image", lambda e: e["runner"].__setitem__("image_version", "14-arm64")),
        ("macOS build", lambda e: e["host"].__setitem__("macos_build_version", "other")),
        ("Go toolchain", lambda e: e["go"].__setitem__("GOVERSION", "go1.26.1")),
        ("GOARM64", lambda e: e["go"].__setitem__("GOARM64", "v8.4")),
        ("GOAMD64", lambda e: e["go"].__setitem__("GOAMD64", "v3")),
        ("CGO_CFLAGS", lambda e: e["go"].__setitem__("CGO_CFLAGS", "-O0")),
        ("raw GOARM64 process env",
         lambda e: e["test_process_env"].__setitem__("GOARM64", "v8.4")),
        ("compiler", lambda e: e["compiler"].__setitem__("cc_version", "Apple clang version 16")),
        ("SDK", lambda e: e["compiler"].__setitem__("sdk_version", "14.5")),
    ):
        changed_env = copy.deepcopy(environment)
        mutate(changed_env)
        expect(name + " drift", False, report, evidence, environment_value=changed_env)

    changed_env = copy.deepcopy(environment)
    changed_env["go"]["GOVERSION"] = "go1.26.1"
    expect("client toolchain differs from report", False, report, evidence, environment_value=changed_env)
    changed_env = copy.deepcopy(environment)
    changed_env["runner"]["image_version"] = "14-arm64"
    expect("client runner image differs from report", False, report, evidence, environment_value=changed_env)

    # `go env` invents a fresh go-buildNN directory inside the source half of this one
    # -ffile-prefix-map token on every call. Two real Mac runs had identical compiler flags and
    # all other 46 go env keys; only these digits differed. Mask that ephemeral identity, but keep
    # the actual flags and the mapping destination part of the comparison.
    base_gccflags = (
        "-fPIC -arch arm64 -pthread -fno-caret-diagnostics -Qunused-arguments "
        "-fmessage-length=0 "
        "-ffile-prefix-map=/var/folders/e09/5vzg8sbd773_zrnp__3dbh_40000gn/T/"
        "go-build4159766198=/tmp/go-build -gno-record-gcc-switches -fno-common"
    )
    other_gccflags = base_gccflags.replace("go-build4159766198", "go-build988876208")
    gccflags_environment = copy.deepcopy(environment)
    gccflags_environment["go"]["GOGCCFLAGS"] = base_gccflags
    gccflags_report = helper.build_report(
        contract, gccflags_environment, [], REPO, SHA, RUN_ID, ATTEMPT,
        helper.JOB_KEY, "workflow_dispatch", "refs/heads/testing", ("success", "success"),
    )
    other_gccflags_environment = copy.deepcopy(environment)
    other_gccflags_environment["go"]["GOGCCFLAGS"] = other_gccflags
    expect("only the random go-build prefix-map source differs", True,
           gccflags_report, evidence, environment_value=other_gccflags_environment)
    cases += 1
    if (gccflags_environment["go"]["GOGCCFLAGS"]
            != other_gccflags_environment["go"]["GOGCCFLAGS"]
            and helper.environment_fingerprint(gccflags_environment)
            == helper.environment_fingerprint(other_gccflags_environment)):
        print("ok   GOGCCFLAGS random go-build source maps to the same environment fingerprint")
    else:
        failures += 1
        print("FAIL: random GOGCCFLAGS go-build source changed the fingerprint or was erased",
              file=sys.stderr)
    for name, changed_gccflags in (
        ("real GOGCCFLAGS compiler flag",
         base_gccflags.replace("-fno-common", "-fcommon")),
        ("GOGCCFLAGS prefix-map destination",
         base_gccflags.replace("=/tmp/go-build ", "=/tmp/go-build-review ", 1)),
    ):
        changed_gccflags_environment = copy.deepcopy(gccflags_environment)
        changed_gccflags_environment["go"]["GOGCCFLAGS"] = changed_gccflags
        expect(name + " drift", False, gccflags_report, evidence,
               environment_value=changed_gccflags_environment)

    for name, mutate in (
        ("later native failure", lambda e: (
            e["workflows"][0].__setitem__("decision", "failed"),
            e["workflows"][0].__setitem__("conclusion", "failure"),
            e.__setitem__("state", "failed"))),
        ("latest native attempt pending", lambda e: (
            e["workflows"][0].__setitem__("decision", "pending"),
            e["workflows"][0].__setitem__("status", "in_progress"),
            e["workflows"][0].__setitem__("conclusion", "-"),
            e.__setitem__("state", "pending"))),
        ("latest native job missing", lambda e: e["workflows"][0].__setitem__("jobs", [])),
        ("later UoT step failure", lambda e: e["workflows"][0]["jobs"][0]["steps"][1].__setitem__(
            "conclusion", "failure")),
    ):
        changed = copy.deepcopy(evidence)
        mutate(changed)
        expect(name + " revokes old report", False, report, changed)
    for name, mutate in (
        ("report step missing from native evidence",
         lambda e: e["workflows"][0]["jobs"][0]["steps"].pop(2)),
        ("report write failure",
         lambda e: e["workflows"][0]["jobs"][0]["steps"][2].__setitem__("conclusion", "failure")),
        ("report upload skipped",
         lambda e: e["workflows"][0]["jobs"][0]["steps"][3].__setitem__("conclusion", "skipped")),
    ):
        changed = copy.deepcopy(evidence)
        mutate(changed)
        expect(name + " makes report ineligible", False, report, changed)

    # Artifact/zip layer: exact attempt, live digest/size and one bounded JSON member.
    expires = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=2)).strftime(
        "%Y-%m-%dT%H:%M:%SZ")
    report_bytes = json.dumps(report).encode("utf-8")
    artifact = {
        "id": 5501,
        "name": f"native-darwin-unit-report-{RUN_ID}-{ATTEMPT}",
        "expired": False,
        "size_in_bytes": len(report_bytes),
        "digest": "sha256:" + hashlib.sha256(report_bytes).hexdigest(),
        "expires_at": expires,
        "workflow_run": {"id": RUN_ID, "head_sha": SHA},
    }

    def artifact_should_pass(name, should_pass, artifacts, run_id=RUN_ID, attempt=ATTEMPT,
                             head_sha=SHA):
        nonlocal cases, failures
        cases += 1
        try:
            helper.select_artifact(artifacts, run_id, attempt, head_sha)
            accepted = True
        except helper.ReuseRejected:
            accepted = False
        if accepted == should_pass:
            print(f"ok   artifact control {name}: {'accepted' if should_pass else 'rejected'}")
        else:
            failures += 1
            print(f"FAIL: artifact control {name} was {'rejected' if should_pass else 'accepted'}",
                  file=sys.stderr)

    artifact_should_pass("exact attempt and live sha256 artifact", True, [artifact])
    artifact_should_pass("only older attempt report exists", False, [artifact], attempt=ATTEMPT + 1)
    for name, mutate in (
        ("expired flag", lambda a: a.__setitem__("expired", True)),
        ("missing digest", lambda a: a.pop("digest")),
        ("malformed digest", lambda a: a.__setitem__("digest", "md5:abc")),
        ("zero size", lambda a: a.__setitem__("size_in_bytes", 0)),
        ("wrong head SHA", lambda a: a["workflow_run"].__setitem__("head_sha", OTHER_SHA)),
        ("malformed expiry", lambda a: a.__setitem__("expires_at", "soon")),
    ):
        changed = copy.deepcopy(artifact)
        mutate(changed)
        artifact_should_pass(name, False, [changed])
    artifact_should_pass("duplicate report name", False, [artifact, copy.deepcopy(artifact)])
    cases += 1
    parsed_listing = helper._parse_artifacts(
        json.dumps([{"total_count": 1, "artifacts": [artifact]}]), RUN_ID)
    if parsed_listing == [artifact]:
        print("ok   paginated artifact listing shape is parsed")
    else:
        failures += 1
        print("FAIL: paginated artifact listing did not parse", file=sys.stderr)
    for name, raw in (
        ("truncated listing", json.dumps([{"total_count": 2, "artifacts": [artifact]}])),
        ("foreign artifact run", json.dumps([{"total_count": 1, "artifacts": [
            dict(artifact, workflow_run={"id": RUN_ID + 1, "head_sha": SHA})]}])),
        ("non-JSON listing", "not json"),
    ):
        cases += 1
        try:
            helper._parse_artifacts(raw, RUN_ID)
            accepted = True
        except helper.ReuseRejected:
            accepted = False
        if accepted:
            failures += 1
            print(f"FAIL: artifact control {name} was accepted", file=sys.stderr)
        else:
            print(f"ok   artifact control {name}: rejected")

    with tempfile.TemporaryDirectory() as td:
        good = pathlib.Path(td) / "good.zip"
        with zipfile.ZipFile(good, "w", zipfile.ZIP_DEFLATED) as archive:
            archive.writestr(REPORT_NAME, report_bytes)
        zax = dict(artifact, size_in_bytes=good.stat().st_size,
                   digest="sha256:" + hashlib.sha256(good.read_bytes()).hexdigest())
        parsed, _ = helper.extract_report(good, zax)
        cases += 1
        if parsed == report:
            print("ok   artifact zip exact digest/size yields the report")
        else:
            failures += 1
            print("FAIL: artifact zip did not yield the original report", file=sys.stderr)

        extra = pathlib.Path(td) / "extra.zip"
        with zipfile.ZipFile(extra, "w") as archive:
            archive.writestr(REPORT_NAME, report_bytes)
            archive.writestr("other.json", "{}")
        zextra = dict(artifact, size_in_bytes=extra.stat().st_size,
                      digest="sha256:" + hashlib.sha256(extra.read_bytes()).hexdigest())
        for name, path, meta in (
            ("zip digest mismatch", good, dict(zax, digest="sha256:" + "0" * 64)),
            ("zip size mismatch", good, dict(zax, size_in_bytes=zax["size_in_bytes"] + 1)),
            ("extra zip member", extra, zextra),
        ):
            cases += 1
            try:
                helper.extract_report(path, meta)
                accepted = True
            except helper.ReuseRejected:
                accepted = False
            if accepted:
                failures += 1
                print(f"FAIL: artifact control {name} was accepted", file=sys.stderr)
            else:
                print(f"ok   artifact control {name}: rejected")

        # decide() must always leave a structured skip=false when evidence is unavailable and the
        # workflow can fall back to the real suite. Never make a missing report an implicit skip.
        decision_path = pathlib.Path(td) / "decision.json"
        output_path = pathlib.Path(td) / "github-output"
        try:
            with mock.patch.object(helper, "repository_head", return_value=SHA), \
                    mock.patch.object(helper, "expected_contract",
                                      return_value=copy.deepcopy(contract)), \
                    mock.patch.object(helper, "collect_environment",
                                      return_value=(copy.deepcopy(environment), [])):
                helper.decide(REPO, SHA, str(pathlib.Path(td) / "missing.json"),
                              td, str(decision_path), str(output_path))
            decision = json.loads(decision_path.read_text(encoding="utf-8"))
            cases += 1
            if decision.get("skip") is False and "skip=false\n" in output_path.read_text(encoding="utf-8") \
                    and "cannot read native evidence-state" in decision.get("reason", ""):
                print("ok   missing evidence writes structured skip=false")
            else:
                failures += 1
                print("FAIL: missing evidence did not write a false skip decision", file=sys.stderr)
        except Exception as exc:
            failures += 1
            print(f"FAIL: missing evidence raised instead of writing skip=false: {exc}", file=sys.stderr)

        # Full decide() orchestration: an exact validated report writes skip=true, while a fetch
        # failure leaves the structured false output. Subprocess/network collection is replaced
        # with the already-built fixtures; validate_reuse itself runs for real.
        evidence_file = pathlib.Path(td) / "evidence.json"
        evidence_file.write_text(json.dumps(evidence), encoding="utf-8")
        remote = {
            "report": report,
            "artifact": artifact,
            "report_sha256": artifact["digest"],
            "zip_sha256": artifact["digest"],
        }
        with mock.patch.object(helper, "repository_head", return_value=SHA), \
                mock.patch.object(helper, "expected_contract", return_value=copy.deepcopy(contract)), \
                mock.patch.object(helper, "collect_environment",
                                  return_value=(copy.deepcopy(environment), [])), \
                mock.patch.object(helper, "fetch_remote_report", return_value=remote):
            positive_out = pathlib.Path(td) / "positive-decision.json"
            positive_github = pathlib.Path(td) / "positive-output"
            helper.decide(REPO, SHA, str(evidence_file), td, str(positive_out), str(positive_github))
            positive = json.loads(positive_out.read_text(encoding="utf-8"))
            cases += 1
            if positive.get("skip") is True and "skip=true\n" in positive_github.read_text(encoding="utf-8"):
                print("ok   validated exact-attempt report writes skip=true through decide")
            else:
                failures += 1
                print(f"FAIL: decide did not allow a validated report: {positive}", file=sys.stderr)
            cases += 1
            if positive.get("native_evidence", {}).get("run_id") == RUN_ID \
                    and positive.get("native_evidence", {}).get("run_attempt") == ATTEMPT \
                    and positive.get("report_artifact", {}).get("id") == artifact["id"]:
                print("ok   skip decision records the reused evidence run/attempt and artifact id")
            else:
                failures += 1
                print("FAIL: skip decision lacks the reused run/attempt/artifact identity", file=sys.stderr)
        with mock.patch.object(helper, "repository_head", return_value=SHA), \
                mock.patch.object(helper, "expected_contract", return_value=copy.deepcopy(contract)), \
                mock.patch.object(helper, "collect_environment",
                                  return_value=(copy.deepcopy(environment), [])), \
                mock.patch.object(helper, "fetch_remote_report",
                                  side_effect=helper.ReuseRejected("report artifact unavailable")):
            negative_out = pathlib.Path(td) / "negative-decision.json"
            negative_github = pathlib.Path(td) / "negative-output"
            helper.decide(REPO, SHA, str(evidence_file), td, str(negative_out), str(negative_github))
            negative = json.loads(negative_out.read_text(encoding="utf-8"))
            cases += 1
            if negative.get("skip") is False and "skip=false\n" in negative_github.read_text(encoding="utf-8") \
                    and "unavailable" in negative.get("reason", ""):
                print("ok   unavailable report reason writes skip=false through decide")
            else:
                failures += 1
                print(f"FAIL: unavailable report did not produce false decision: {negative}",
                      file=sys.stderr)

        # Required combination: both real tests passed, but the optional artifact upload failed
        # (therefore no exact-attempt report exists). Native evidence stays green; the client
        # gate must still write skip=false and run the actual unit suite.
        with mock.patch.object(helper, "repository_head", return_value=SHA), \
                mock.patch.object(helper, "expected_contract", return_value=copy.deepcopy(contract)), \
                mock.patch.object(helper, "collect_environment",
                                  return_value=(copy.deepcopy(environment), [])), \
                mock.patch.object(helper, "fetch_remote_report",
                                  side_effect=helper.ReuseRejected(
                                      "no report artifact after optional upload failure")):
            upload_failed_out = pathlib.Path(td) / "upload-failed-decision.json"
            upload_failed_github = pathlib.Path(td) / "upload-failed-output"
            helper.decide(REPO, SHA, str(evidence_file), td,
                          str(upload_failed_out), str(upload_failed_github))
        upload_failed_decision = json.loads(upload_failed_out.read_text(encoding="utf-8"))
        cases += 1
        if upload_failed_decision.get("skip") is False \
                and "skip=false\n" in upload_failed_github.read_text(encoding="utf-8") \
                and "upload failure" in upload_failed_decision.get("reason", "") \
                and all(step.get("conclusion") == "success"
                        for step in evidence["workflows"][0]["jobs"][0]["steps"][:2]):
            print("ok   two required tests green + optional upload failure => client skip=false")
        else:
            failures += 1
            print(f"FAIL: upload failure did not force client fallback: {upload_failed_decision}",
                  file=sys.stderr)

        record_env = {
            "GITHUB_RUN_ID": str(RUN_ID), "GITHUB_RUN_ATTEMPT": str(ATTEMPT),
            "GITHUB_REPOSITORY": REPO, "GITHUB_SHA": SHA, "GITHUB_JOB": helper.JOB_KEY,
            "GITHUB_EVENT_NAME": "workflow_dispatch", "GITHUB_REF": "refs/heads/testing",
            "DARWIN_UNIT_OUTCOME": "success", "DARWIN_UOT_OUTCOME": "success",
        }
        with mock.patch.dict(os.environ, record_env), \
                mock.patch.object(helper, "repository_head", return_value=SHA), \
                mock.patch.object(helper, "expected_contract", return_value=copy.deepcopy(contract)):
            recorded = pathlib.Path(td) / "recorded-report.json"
            with mock.patch.object(helper, "collect_environment",
                                   return_value=(copy.deepcopy(environment), [])):
                helper.record_report(str(recorded))
            by_record = json.loads(recorded.read_text(encoding="utf-8"))
            cases += 1
            if by_record.get("kind") == helper.KIND and by_record.get("result") == "passed" \
                    and by_record.get("run_id") == RUN_ID and by_record.get("run_attempt") == ATTEMPT \
                    and by_record.get("steps") == report.get("steps") \
                    and by_record.get("contract") == contract:
                print("ok   native record writes the exact-run report with steps and contract")
            else:
                failures += 1
                print("FAIL: native record did not produce the expected report", file=sys.stderr)
            incomplete = pathlib.Path(td) / "incomplete-report.json"
            with mock.patch.object(helper, "collect_environment",
                                   return_value=(copy.deepcopy(environment), ["go unavailable"])):
                helper.record_report(str(incomplete))
            incomplete_report = json.loads(incomplete.read_text(encoding="utf-8"))
            cases += 1
            if incomplete_report.get("environment_complete") is False \
                    and incomplete_report.get("environment_problems") == ["go unavailable"] \
                    and incomplete_report.get("result") == "passed":
                print("ok   incomplete environment telemetry still records an unusable report")
            else:
                failures += 1
                print("FAIL: incomplete native telemetry was not marked unusable", file=sys.stderr)
            try:
                helper.validate_reuse(incomplete_report, evidence, contract, environment, REPO, SHA)
                accepted = True
            except helper.ReuseRejected:
                accepted = False
            cases += 1
            if not accepted:
                print("ok   incomplete environment telemetry report is refused for reuse")
            else:
                failures += 1
                print("FAIL: incomplete environment telemetry report was accepted", file=sys.stderr)

        # End-to-end collector regression: obtain both environments through collect_environment()
        # itself (only OS probes/go are substituted), then decide(). A single architecture tuning
        # value -- including reviewer's GOARM64 v8.0 -> v8.4 counterexample -- must change the
        # fingerprint and write skip=false.
        synthetic_go_proxy_token = "SYNTHETIC_E09_GO_PROXY_TOKEN_ONLY_FOR_TEST_4f1a"
        synthetic_proxy_user = "SYNTHETIC_E09_PROXY_USER"
        synthetic_proxy_password = "SYNTHETIC_E09_PROXY_PASSWORD"
        synthetic_goproxy = (
            "https://%s:%s@proxy.example.invalid/synthetic-path"
            % (synthetic_proxy_user, synthetic_proxy_password)
        )
        collector_os = {
            "RUNNER_NAME": "mac-runner-1", "RUNNER_ENVIRONMENT": "github-hosted",
            "RUNNER_OS": "macOS", "RUNNER_ARCH": "ARM64", "ImageOS": "macOS",
            "ImageVersion": "15-arm64", "GOPRIVATE": helper.REQUIRED_GOPRIVATE,
            "GOARM64": "v8.0", "GOAMD64": "v1", "CGO_CFLAGS": "",
            # Synthetic credentials prove the uploaded report never serializes raw controlled env
            # or arbitrary GO* values. No real credential is read or printed by this test.
            "GO_PROXY_TOKEN": synthetic_go_proxy_token,
            "GOPROXY": synthetic_goproxy,
            "GITHUB_TOKEN": "SYNTHETIC_E09_GITHUB_TOKEN_MUST_BE_DROPPED",
            "ACTIONS_RUNTIME_TOKEN": "SYNTHETIC_E09_ACTIONS_TOKEN_MUST_BE_DROPPED",
            # These are inherited by the real test process only because the controlled pass-through
            # explicitly includes them. A changed value must change the fingerprint and skip=false.
            "TMPDIR": "/var/folders/reviewer-random/T",
            "CPATH": "/opt/native/include:/usr/local/include",
            "MACOSX_DEPLOYMENT_TARGET": "14.0",
            "C_INCLUDE_PATH": "/opt/native/c-include",
            "CPLUS_INCLUDE_PATH": "/opt/native/cxx-include",
            "OBJC_INCLUDE_PATH": "/opt/native/objc-include",
            "LIBRARY_PATH": "/opt/native/lib",
            "COMPILER_PATH": "/opt/native/compiler-bin",
            "GCC_EXEC_PREFIX": "/opt/native/gcc/",
            "SDKROOT": "/Applications/Xcode.app/Developer/SDKs/MacOSX.sdk",
            "DEVELOPER_DIR": "/Applications/Xcode.app/Contents/Developer",
            "TOOLCHAINS": "com.apple.dt.toolchain.XcodeDefault",
            "CFLAGS": "-O2", "CXXFLAGS": "-O2", "CPPFLAGS": "-DNDEBUG",
            "LDFLAGS": "-Wl,-dead_strip",
            "PKG_CONFIG_PATH": "/opt/native/lib/pkgconfig",
            "DYLD_FALLBACK_LIBRARY_PATH": "/opt/native/lib",
            "ASAN_OPTIONS": "detect_leaks=0",
            # A deliberately uncontrolled name. The closed child environment must drop it.
            "REVIEW_UNCONTROLLED_CLANG_INPUT": "must-not-reach-go-test",
        }
        collector_go_base = {
            "GOVERSION": "go1.27.4", "GOOS": "darwin", "GOARCH": "arm64", "CGO_ENABLED": "1",
            "GOHOSTOS": "darwin", "GOHOSTARCH": "arm64",
            "GOROOT": "/opt/hostedtoolcache/go/1.27.4/arm64",
            "GOPRIVATE": helper.REQUIRED_GOPRIVATE, "GOMAXPROCS": "4", "CC": "clang",
            "GOPROXY": synthetic_goproxy,
            "GOARM64": "v8.0", "GOAMD64": "v1", "GO386": "sse2", "GOARM": "7",
            "GOPPC64": "power8", "GORISCV64": "rva20u64", "GOWASM": "",
            "GOEXPERIMENT": "", "GOFLAGS": "", "CGO_CFLAGS": "", "CGO_CPPFLAGS": "",
            "CGO_CXXFLAGS": "", "CGO_FFLAGS": "", "CGO_LDFLAGS": "", "GOTOOLCHAIN": "auto",
            "GOFIPS140": "off", "GOGCCFLAGS": base_gccflags,
        }
        collector_state = {"go_env": copy.deepcopy(collector_go_base)}
        captured_collector_envs = []

        def fake_collector_capture(args, timeout=30, env=None):
            captured_collector_envs.append((list(args), dict(env or {})))
            if args == ["go", "env", "-json"]:
                return json.dumps(collector_state["go_env"])
            if args == ["go", "version"]:
                return "go version go1.27.4 darwin/arm64"
            if args == ["sw_vers", "-productVersion"]:
                return "15.6"
            if args == ["sw_vers", "-buildVersion"]:
                return "24G3244"
            if args == ["xcrun", "--show-sdk-version"]:
                return "15.5"
            if args == ["xcrun", "--show-sdk-path"]:
                return "/Applications/Xcode.app/Developer/SDKs/MacOSX.sdk"
            if args == ["xcrun", "--find", "clang"]:
                return "/Applications/Xcode.app/Contents/Developer/Toolchains/XcodeDefault.xctoolchain/usr/bin/clang"
            if args == ["xcode-select", "-p"]:
                return "/Applications/Xcode.app/Contents/Developer"
            if args == ["clang", "--version"]:
                return "Apple clang version 17.0.0 (clang-1700)\nTarget: arm64-apple-darwin"
            raise AssertionError("unexpected collector command %r" % (args,))

        with mock.patch.dict(os.environ, collector_os, clear=False), \
                mock.patch.object(helper.platform, "system", return_value="Darwin"), \
                mock.patch.object(helper.platform, "machine", return_value="arm64"), \
                mock.patch.object(helper.platform, "release", return_value="24.6.0"), \
                mock.patch.object(helper, "_capture", side_effect=fake_collector_capture):
            collected_base, collector_problems = helper.collect_environment(contract)
            env_capture = [env for args, env in captured_collector_envs
                           if args == ["go", "env", "-json"]]
            cases += 1
            if (not collector_problems and collected_base["go"]["GOARM64"] == "v8.0"
                    and collected_base["test_process_env"]["GOARM64"] == "v8.0"
                    and collected_base["test_process_env"]["CPATH"]
                    == collector_os["CPATH"]
                    and collected_base["test_process_env"]["MACOSX_DEPLOYMENT_TARGET"] == "14.0"
                    and collected_base["test_process_env"]["TMPDIR"] == "/tmp"
                    and "REVIEW_UNCONTROLLED_CLANG_INPUT"
                    not in collected_base["test_process_env"]
                    and collected_base["go"].get("GOPROXY") == synthetic_goproxy
                    and "GO_PROXY_TOKEN" not in collected_base["test_process_env"]
                    and collected_base["test_process_env"].get("GOPROXY") == synthetic_goproxy
                    and "GITHUB_TOKEN" not in collected_base["test_process_env"]
                    and "ACTIONS_RUNTIME_TOKEN" not in collected_base["test_process_env"]
                    and "RUNNER_NAME" not in collected_base["test_process_env"]
                    and "GITHUB_ACTIONS" not in collected_base["test_process_env"]
                    and env_capture and env_capture[-1].get("GOOS") == "darwin"
                    and env_capture[-1].get("GOARCH") == "arm64"
                    and env_capture[-1].get("CGO_ENABLED") == "1"):
                print("ok   collector uses a closed test-process env, fixed TMPDIR and full effective go env")
            else:
                failures += 1
                print(f"FAIL: collector did not capture the effective test environment: "
                      f"{collector_problems!r}", file=sys.stderr)

            # GO_PROXY_TOKEN is not a Go-recognized input and must not be swept in by a GO*
            # wildcard. Rotating it cannot leak into the test process/fingerprint.
            with mock.patch.dict(os.environ, {
                    "GO_PROXY_TOKEN": "SYNTHETIC_E09_GO_PROXY_TOKEN_ROTATED"}):
                ignored_token_env, ignored_token_problems = helper.collect_environment(contract)
            cases += 1
            if (not ignored_token_problems
                    and "GO_PROXY_TOKEN" not in ignored_token_env["test_process_env"]
                    and helper.environment_fingerprint(collected_base)
                    == helper.environment_fingerprint(ignored_token_env)):
                print("ok   GO_PROXY_TOKEN is stripped as non-Go orchestration metadata")
            else:
                failures += 1
                print("FAIL: GO_PROXY_TOKEN entered the controlled test environment",
                      file=sys.stderr)

            collected_report = helper.build_report(
                contract, collected_base, [], REPO, SHA, RUN_ID, ATTEMPT,
                helper.JOB_KEY, "workflow_dispatch", "refs/heads/testing", ("success", "success"),
            )
            collected_remote = {
                "report": collected_report, "artifact": artifact,
                "report_sha256": "sha256:" + hashlib.sha256(
                    json.dumps(collected_report).encode("utf-8")).hexdigest(),
                "zip_sha256": artifact["digest"],
            }

            # Final report serialization: synthetic credentials are in the local full environment
            # (and therefore the fingerprint), but none of their plaintext or the raw environment
            # keys may occur in the bytes written to the artifact.
            serialized_report = pathlib.Path(td) / "collected-report-serialized.json"
            helper._write_json(serialized_report, collected_report)
            report_bytes = serialized_report.read_bytes()
            synthetic_secrets = (
                synthetic_go_proxy_token, synthetic_proxy_user, synthetic_proxy_password,
                synthetic_goproxy,
                "SYNTHETIC_E09_GITHUB_TOKEN_MUST_BE_DROPPED",
                "SYNTHETIC_E09_ACTIONS_TOKEN_MUST_BE_DROPPED",
            )
            cases += 1
            if (all(secret.encode("utf-8") not in report_bytes for secret in synthetic_secrets)
                    and b"GO_PROXY_TOKEN" not in report_bytes
                    and b"GOPROXY" not in report_bytes
                    and b"GOGCCFLAGS" not in report_bytes
                    and b"go-build4159766198" not in report_bytes
                    and "environment" not in collected_report
                    and "test_process_env" not in collected_report
                    and "GOGCCFLAGS" not in collected_report
                    and collected_report.get("environment_sha256")
                    == helper.environment_fingerprint(collected_base)
                    and "environment_summary" in collected_report):
                print("ok   final uploaded report bytes contain no synthetic credential or raw environment")
            else:
                failures += 1
                print("FAIL: final uploaded report leaked a synthetic credential/raw environment",
                      file=sys.stderr)

            def collector_decision(label):
                out = pathlib.Path(td) / ("collector-%s-decision.json" % label)
                github_out = pathlib.Path(td) / ("collector-%s-output" % label)
                with mock.patch.object(helper, "repository_head", return_value=SHA), \
                        mock.patch.object(helper, "expected_contract",
                                          return_value=copy.deepcopy(contract)), \
                        mock.patch.object(helper, "fetch_remote_report",
                                          return_value=collected_remote):
                    helper.decide(REPO, SHA, str(evidence_file), td, str(out), str(github_out))
                return (json.loads(out.read_text(encoding="utf-8")),
                        github_out.read_text(encoding="utf-8"))

            positive, positive_output = collector_decision("baseline")
            cases += 1
            if positive.get("skip") is True and "skip=true\n" in positive_output:
                print("ok   collector baseline fingerprint permits an exact validated report")
            else:
                failures += 1
                print(f"FAIL: collector baseline did not permit exact report: {positive}",
                      file=sys.stderr)

            collector_state["go_env"] = copy.deepcopy(collector_go_base)
            collector_state["go_env"]["GOGCCFLAGS"] = other_gccflags
            go_build_other, go_build_problems = helper.collect_environment(contract)
            go_build_decision, go_build_output = collector_decision(
                "go-gccflags-random-go-build-source")
            cases += 1
            if (not go_build_problems
                    and collected_base["go"]["GOGCCFLAGS"]
                    != go_build_other["go"]["GOGCCFLAGS"]
                    and helper.environment_fingerprint(collected_base)
                    == helper.environment_fingerprint(go_build_other)
                    and go_build_decision.get("skip") is True
                    and "skip=true\n" in go_build_output):
                print("ok   collector GOGCCFLAGS random go-build source -> equal fingerprint -> "
                      "decide skip=true")
            else:
                failures += 1
                print(f"FAIL: collector did not normalize the random GOGCCFLAGS source: "
                      f"{go_build_decision}", file=sys.stderr)

            variants = (
                ("GOARM64", "v8.4"), ("GOAMD64", "v3"), ("GO386", "softfloat"),
                ("GOARM", "5"), ("GOPPC64", "power9"), ("GORISCV64", "rva22u64"),
                ("GOWASM", "satconv"), ("GOEXPERIMENT", "arenas"),
                ("CGO_CFLAGS", "-O0"), ("GOFLAGS", "-trimpath"),
                ("GOGCCFLAGS", base_gccflags.replace("-fno-common", "-fcommon")),
            )
            for field, changed_value in variants:
                collector_state["go_env"] = copy.deepcopy(collector_go_base)
                collector_state["go_env"][field] = changed_value
                collected_other, other_problems = helper.collect_environment(contract)
                cases += 1
                fingerprint_changed = (
                    not other_problems
                    and helper.environment_fingerprint(collected_base)
                    != helper.environment_fingerprint(collected_other)
                )
                decision, output = collector_decision("go-env-" + field.lower())
                cases += 1
                if fingerprint_changed and decision.get("skip") is False \
                        and "skip=false\n" in output:
                    print(f"ok   collector {field} {collector_go_base[field]!r}->{changed_value!r}: "
                          "different fingerprint => skip=false")
                else:
                    failures += 1
                    print(f"FAIL: collector {field} drift was not rejected end-to-end: "
                          f"{decision}", file=sys.stderr)

            # Every one of these is an actual compile/link/driver input read by Clang, the Go
            # toolchain, pkg-config or the dynamic loader. Only the controlled child environment
            # reaches go test; changing one inherited value must change the fingerprint and make
            # decide() write skip=false. This includes reviewer's CPATH / deployment-target pair.
            inherited_variants = (
                ("CPATH", "/opt/reviewer/include"),
                ("MACOSX_DEPLOYMENT_TARGET", "15.0"),
                ("GOPROXY", "https://SYNTHETIC_E09_ROTATED_USER:SYNTHETIC_E09_ROTATED_PASSWORD"
                            "@proxy.example.invalid/rotated-path"),
                ("C_INCLUDE_PATH", "/opt/reviewer/c-include"),
                ("CPLUS_INCLUDE_PATH", "/opt/reviewer/cxx-include"),
                ("OBJC_INCLUDE_PATH", "/opt/reviewer/objc-include"),
                ("LIBRARY_PATH", "/opt/reviewer/lib"),
                ("COMPILER_PATH", "/opt/reviewer/compiler-bin"),
                ("GCC_EXEC_PREFIX", "/opt/reviewer/gcc/"),
                ("SDKROOT", "/Applications/Xcode-review.app/Developer/SDKs/MacOSX.sdk"),
                ("DEVELOPER_DIR", "/Applications/Xcode-review.app/Contents/Developer"),
                ("XCODE_XCCONFIG_FILE", "/opt/reviewer/reviewer.xcconfig"),
                ("TOOLCHAINS", "com.apple.dt.toolchain.Review"),
                ("CFLAGS", "-O0"), ("CXXFLAGS", "-O0"), ("CPPFLAGS", "-DREVIEW"),
                ("LDFLAGS", "-Wl,-no_dead_strip"),
                ("CCC_OVERRIDE_OPTIONS", "--target=arm64-apple-macos14.0"),
                ("PKG_CONFIG_PATH", "/opt/reviewer/lib/pkgconfig"),
                ("DYLD_LIBRARY_PATH", "/opt/reviewer/lib"),
                ("DYLD_FALLBACK_LIBRARY_PATH", "/opt/reviewer/lib"),
                ("DYLD_INSERT_LIBRARIES", "/opt/reviewer/injected.dylib"),
                ("LD_LIBRARY_PATH", "/opt/reviewer/lib"),
                ("LD_PRELOAD", "/opt/reviewer/preload.dylib"),
                ("ASAN_OPTIONS", "detect_leaks=1"),
            )
            collector_state["go_env"] = copy.deepcopy(collector_go_base)

            for field, changed_value in inherited_variants:
                with mock.patch.dict(os.environ, {field: changed_value}):
                    inherited_other, inherited_problems = helper.collect_environment(contract)
                    decision, output = collector_decision("inherited-" + field.lower())
                cases += 1
                inherited_changed = (
                    not inherited_problems
                    and inherited_other["test_process_env"].get(field) == changed_value
                    and helper.environment_fingerprint(collected_base)
                    != helper.environment_fingerprint(inherited_other)
                )
                cases += 1
                if inherited_changed and decision.get("skip") is False \
                        and "skip=false\n" in output:
                    print(f"ok   collector inherited {field} drift => different fingerprint, skip=false")
                else:
                    failures += 1
                    print(f"FAIL: collector inherited {field} drift was not rejected end-to-end: "
                          f"{decision}", file=sys.stderr)

            # A credential-bearing GOPROXY can come from the effective go env even if its raw env
            # value is the same. Only the fingerprint changes/serializes; it must still revoke reuse.
            collector_state["go_env"] = copy.deepcopy(collector_go_base)
            collector_state["go_env"]["GOPROXY"] = (
                "https://SYNTHETIC_E09_GOPROXY_GO_ENV_USER:"
                "SYNTHETIC_E09_GOPROXY_GO_ENV_PASSWORD@proxy.example.invalid/go-env-path"
            )
            goenv_credential_other, goenv_credential_problems = helper.collect_environment(contract)
            goenv_credential_decision, goenv_credential_output = collector_decision(
                "go-env-goproxy-credential")
            cases += 1
            if (not goenv_credential_problems
                    and helper.environment_fingerprint(collected_base)
                    != helper.environment_fingerprint(goenv_credential_other)
                    and goenv_credential_decision.get("skip") is False
                    and "skip=false\n" in goenv_credential_output):
                print("ok   credential-bearing effective go env GOPROXY drift => skip=false")
            else:
                failures += 1
                print("FAIL: credential-bearing go env GOPROXY drift was not rejected",
                      file=sys.stderr)

            collector_state["go_env"] = copy.deepcopy(collector_go_base)
            with mock.patch.dict(os.environ, {"GOARM64": "v8.4"}):
                raw_env_other, raw_problems = helper.collect_environment(contract)
                decision, output = collector_decision("raw-goarm64")
            cases += 1
            raw_changed = (
                not raw_problems
                and raw_env_other["go"]["GOARM64"] == "v8.0"
                and raw_env_other["test_process_env"]["GOARM64"] == "v8.4"
                and helper.environment_fingerprint(collected_base)
                != helper.environment_fingerprint(raw_env_other)
            )
            if raw_changed:
                # The same decision path above also proves the raw env change reaches skip=false.
                try:
                    helper.validate_reuse(collected_report, evidence, contract,
                                          raw_env_other, REPO, SHA)
                    raw_refused = False
                except helper.ReuseRejected:
                    raw_refused = True
            else:
                raw_refused = False
            cases += 1
            if raw_changed and raw_refused and decision.get("skip") is False \
                    and "skip=false\n" in output:
                print("ok   raw test-process GOARM64 drift changes fingerprint and refuses reuse")
            else:
                failures += 1
                print("FAIL: raw GOARM64 process-env drift was not refused", file=sys.stderr)

            # Positive control based on the two real workflow env declarations, not an ideal
            # hand-built pair: client declares GOOS_TARGET/GOARCH_TARGET/CGO_ENABLED_TARGET while
            # native does not. The shared constructor must drop those orchestration values, yield
            # an equal closed env/fingerprint for otherwise identical conditions, and the real
            # collector -> build_report -> decide path must write skip=true.
            native_declared_env = _literal_workflow_env(
                NATIVE, "naive-uot", helper.UNIT_STEP)
            client_declared_env = _literal_workflow_env(
                CLIENT, "macos-arm64", "unit tests (macOS tags)")
            orchestration_only = {"GOOS_TARGET", "GOARCH_TARGET", "CGO_ENABLED_TARGET"}
            cases += 1
            if (orchestration_only <= set(client_declared_env)
                    and not (orchestration_only & set(native_declared_env))
                    and client_declared_env.get("GOPRIVATE") == helper.REQUIRED_GOPRIVATE
                    and native_declared_env.get("GOPRIVATE") == helper.REQUIRED_GOPRIVATE):
                print("ok   actual workflow env declarations contain client-only orchestration targets")
            else:
                failures += 1
                print("FAIL: could not read the expected orchestration targets from the workflows",
                      file=sys.stderr)

            common_runner_env = {
                "PATH": "/opt/reviewer/bin:/usr/bin:/bin", "HOME": "/Users/reviewer",
                "USER": "reviewer", "LOGNAME": "reviewer", "SHELL": "/bin/bash",
                "LANG": "en_US.UTF-8",
            }
            common_workflow_base = dict(collector_os)
            common_workflow_base.update(common_runner_env)
            collector_state["go_env"] = copy.deepcopy(collector_go_base)
            with mock.patch.dict(os.environ, {
                    **common_workflow_base, **native_declared_env}, clear=True):
                workflow_native_env, workflow_native_problems = helper.collect_environment(contract)
            with mock.patch.dict(os.environ, {
                    **common_workflow_base, **client_declared_env}, clear=True):
                workflow_client_env, workflow_client_problems = helper.collect_environment(contract)
                workflow_contract = helper.expected_contract(ROOT)
                workflow_report = helper.build_report(
                    contract, workflow_native_env, [], REPO, SHA, RUN_ID, ATTEMPT,
                    helper.JOB_KEY, "workflow_dispatch", "refs/heads/testing",
                    ("success", "success"),
                )
                workflow_report_path = pathlib.Path(td) / "actual-workflow-report.json"
                helper._write_json(workflow_report_path, workflow_report)
                workflow_report_bytes = workflow_report_path.read_bytes()
                workflow_out = pathlib.Path(td) / "actual-workflow-decision.json"
                workflow_github = pathlib.Path(td) / "actual-workflow-output"
                workflow_remote = {
                    "report": workflow_report, "artifact": artifact,
                    "report_sha256": "sha256:" + hashlib.sha256(
                        json.dumps(workflow_report).encode("utf-8")).hexdigest(),
                    "zip_sha256": artifact["digest"],
                }
                with mock.patch.object(helper, "repository_head", return_value=SHA), \
                        mock.patch.object(helper, "fetch_remote_report",
                                          return_value=workflow_remote):
                    helper.decide(REPO, SHA, str(evidence_file), td,
                                  str(workflow_out), str(workflow_github))
                workflow_decision = json.loads(workflow_out.read_text(encoding="utf-8"))
                workflow_output = workflow_github.read_text(encoding="utf-8")
            cases += 1
            workflow_targets_dropped = (
                not workflow_native_problems and not workflow_client_problems
                and orchestration_only.isdisjoint(workflow_native_env["test_process_env"])
                and orchestration_only.isdisjoint(workflow_client_env["test_process_env"])
                and all(key not in workflow_client_env["test_process_env"]
                        for key in ("BINARY", "TAGS_FILE"))
                and workflow_native_env["test_process_env"]
                == workflow_client_env["test_process_env"]
                and workflow_contract == contract
            )
            cases += 1
            if workflow_targets_dropped \
                    and helper.environment_fingerprint(workflow_native_env) \
                    == helper.environment_fingerprint(workflow_client_env) \
                    and workflow_decision.get("skip") is True \
                    and "skip=true\n" in workflow_output \
                    and all(key.encode() not in workflow_report_bytes
                            for key in orchestration_only | {"BINARY", "TAGS_FILE"}):
                print("ok   real native/client workflow env declarations -> equal fingerprint -> decide skip=true")
            else:
                failures += 1
                print("FAIL: actual workflow env declarations did not produce a reusable positive path",
                      file=sys.stderr)

    print(f"behavioral reuse controls: {cases} cases, {failures} failed")
    return 1 if failures else 0


def main():
    structure = structural_controls()
    behavior = behavioral_controls()
    if structure or behavior:
        return 1
    print("PASS: Darwin release-unit contract, report handoff and negative controls all hold")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
