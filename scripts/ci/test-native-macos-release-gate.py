#!/usr/bin/env python3
"""Guard the pre-approval macOS release unit suite.

The formal Kernel release runs client-macos.yml's full Darwin-tags unit package list. That list
used to be absent from release-approval evidence, so protocol/hysteria2 and other timing-sensitive
tests could fail for the first time after approval. native-macos.yml is already required evidence
for release approval; it must run the same release unit suite before approval, alongside the
existing Naive UoT contract.

Each negative control mutates one of those guarantees and must be rejected.
"""

from __future__ import annotations

import pathlib
import re
import sys

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
CLIENT = ROOT / ".github/workflows/client-macos.yml"
NATIVE = ROOT / ".github/workflows/native-macos.yml"
APPROVAL = ROOT / "scripts/ci/release-approval.sh"


def step_block(text: str, heading: str) -> str:
    marker = f"- name: {heading}"
    start = text.find(marker)
    if start < 0:
        return ""
    rest = text[start + len(marker):]
    end = rest.find("\n      - name:")
    return marker + (rest if end < 0 else rest[:end])


def package_tokens(block: str) -> list[str]:
    tokens: list[str] = []
    for line in block.splitlines():
        stripped = line.strip()
        if not stripped.startswith("./"):
            continue
        if stripped.endswith("\\"):
            stripped = stripped[:-1]
        tokens.extend(part for part in stripped.split() if part.startswith("./"))
    return tokens


def validate(client_text: str, native_text: str, approval_text: str) -> list[str]:
    errors: list[str] = []
    client_step = step_block(client_text, "unit tests (macOS tags)")
    native_step = step_block(native_text, "release macOS unit suite (Darwin tags)")
    if not client_step:
        errors.append("client-macos.yml has no `unit tests (macOS tags)` step")
    if not native_step:
        errors.append("native-macos.yml has no `release macOS unit suite (Darwin tags)` step")
        return errors
    client_packages = package_tokens(client_step)
    native_packages = package_tokens(native_step)
    if not client_packages:
        errors.append("client-macos.yml unit step has no package list")
    if native_packages != client_packages:
        errors.append(
            "native-macos.yml release unit package list differs from client-macos.yml: "
            f"native={native_packages!r} client={client_packages!r}"
        )
    for required in ("./transport/...", "./protocol/...", "./option", "./experimental/clashmode"):
        if required not in native_packages:
            errors.append(f"native-macos.yml release unit suite is missing {required}")
    for required in (
        "GOOS=darwin",
        "GOARCH=arm64",
        "CGO_ENABLED=1",
        'go test -tags "$(cat release/DEFAULT_BUILD_TAGS)" -count=1 -timeout 25m',
    ):
        if required not in native_step:
            errors.append(f"native-macos.yml release unit step is missing {required!r}")
    if "- name: the UoT write contract under the shipped Darwin profile" not in native_text:
        errors.append("native-macos.yml lost the Naive UoT contract step")
    if "continue-on-error" in native_text:
        errors.append("native-macos.yml must not suppress a failing macOS gate")
    if re.search(r"(?:^|\s)-(?:run|skip)(?:\s|=)", native_step, re.MULTILINE):
        errors.append("native-macos.yml release unit step must not filter tests with -run or -skip")
    try:
        workflow = yaml.safe_load(native_text)
    except yaml.YAMLError as exc:
        errors.append(f"native-macos.yml is not valid YAML: {exc}")
    else:
        env = workflow.get("env") or {}
        if env.get("GOPRIVATE") != "github.com/Piggy-Cat-bit-shadow/*":
            errors.append("native-macos.yml must carry client-macos.yml's GOPRIVATE for fork modules")
        job = (workflow.get("jobs") or {}).get("naive-uot")
        if not isinstance(job, dict):
            errors.append("native-macos.yml lost the naive-uot job")
        else:
            if "if" in job:
                errors.append("native-macos.yml release job must not be conditional")
            for step in job.get("steps") or []:
                if "if" in step:
                    errors.append(f"native-macos.yml required step {step.get('name')!r} must not be conditional")
                if step.get("continue-on-error"):
                    errors.append(f"native-macos.yml required step {step.get('name')!r} must not continue on error")
    required_match = re.search(r"^\s*required=\(([^)]*)\)", approval_text, re.MULTILINE)
    if not required_match or "native-macos.yml" not in required_match.group(1).split():
        errors.append("release-approval.sh no longer requires native-macos.yml in its default evidence list")
    return errors


def main() -> int:
    client = CLIENT.read_text(encoding="utf-8")
    native = NATIVE.read_text(encoding="utf-8")
    approval = APPROVAL.read_text(encoding="utf-8")

    errors = validate(client, native, approval)
    if errors:
        for error in errors:
            print(f"FAIL: {error}", file=sys.stderr)
        return 1
    print("PASS: native-macos.yml runs the same release macOS unit suite that client-macos.yml runs, before approval")

    controls = [
        (
            "missing-release-unit-step",
            client,
            native.replace("- name: release macOS unit suite (Darwin tags)", "- name: removed"),
            approval,
        ),
        (
            "missing-package",
            client,
            native.replace(" ./protocol/...", ""),
            approval,
        ),
        (
            "client-list-drift",
            client.replace("./experimental/clashmode", "./experimental/clashmode ./extra"),
            native,
            approval,
        ),
        (
            "suppressed-gate",
            client,
            native.replace("      - name: release macOS unit suite (Darwin tags)", "      - name: release macOS unit suite (Darwin tags)\n        continue-on-error: true"),
            approval,
        ),
        (
            "disabled-job",
            client,
            native.replace("  naive-uot:\n", "  naive-uot:\n    if: false\n"),
            approval,
        ),
        (
            "disabled-required-step",
            client,
            native.replace("      - name: release macOS unit suite (Darwin tags)\n", "      - name: release macOS unit suite (Darwin tags)\n        if: false\n"),
            approval,
        ),
        (
            "zero-match-filter",
            client,
            native.replace('go test -tags "$(cat release/DEFAULT_BUILD_TAGS)" -count=1 -timeout 25m \\',
                           'go test -tags "$(cat release/DEFAULT_BUILD_TAGS)" -count=1 -timeout 25m -run \'^$\' \\'),
            approval,
        ),
        (
            "missing-goprivate",
            client,
            native.replace("  GOPRIVATE: github.com/Piggy-Cat-bit-shadow/*\n", ""),
            approval,
        ),
        (
            "approval-gate-missing",
            client,
            native,
            approval.replace("required=(verify.yml release-contract-verify.yml native-macos.yml)",
                             "required=(verify.yml release-contract-verify.yml)"),
        ),
    ]
    failed = 0
    for name, case_client, case_native, case_approval in controls:
        if not validate(case_client, case_native, case_approval):
            print(f"FAIL: negative control {name} was accepted", file=sys.stderr)
            failed += 1
        else:
            print(f"ok   negative control {name} rejected")
    if failed:
        return 1
    print("PASS: every macOS pre-approval negative control was rejected")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
