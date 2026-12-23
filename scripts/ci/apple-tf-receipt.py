#!/usr/bin/env python3
"""Per-platform TestFlight upload receipts, retry decisions and explicit state distinctions.

A receipt binds one exact source identity and build number to one state per platform:

    not-uploaded      no upload has been attempted for this identity/build
    uploading         an upload attempt is in progress, or the run disappeared while it was pending
    uploaded          `xcodebuild -exportArchive` exited 0: Apple's transport accepted the build.
                      App Store Connect processing is NOT verified by this fact.
    upload-uncertain  the upload step started but its result is unknown/interrupted/nonzero.
    processing        an App Store Connect API readback reported processingState=PROCESSING
    processed         an App Store Connect API readback reported processingState=VALID
    internal-testing  the readback reported VALID + internalBuildState=IN_BETA_TESTING
    failed            the readback reported FAILED or INVALID; use a NEW build number

Only `uploaded` is produced by this repository's upload exit. `processing`, `processed`,
`internal-testing` and `failed` can only be imported with `import-asc` from an explicit
`app-store-connect-build-readback` document. This repository has no authenticated App Store Connect
query helper; the workflow therefore records `asc.state = not-checked` and never claims that an
uploaded build was processed or reached testers.

Retry rules (fail closed):

  * same source identity + same build number + a platform already `uploaded` -> skip that platform
    (no re-sign, no archive, no re-upload); report that ASC processing is not checked.
  * `processing`/`processed`/`internal-testing` -> skip that platform; the state is reported as what
    the ASC readback proved.
  * `uploading`/`upload-uncertain` -> block: do not blindly upload again. Read the actual ASC state
    or choose a new build number.
  * `failed` -> block; a new build number is a new receipt identity.
  * all requested platforms already uploaded/done -> the hosted job does not allocate the signing Mac.

Receipts are GitHub Actions artifacts named
`testflight-receipt-<source>-<version>-<build>-<kernel12>-run<id>-attempt<n>-{pre,post}`.
`fetch` selects the newest non-expired artifact with that exact prefix and validates that it came
from an apple-testflight.yml run and carries the same full source identity. Missing/invalid/
mismatched receipts fail closed instead of being treated as evidence.
"""
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import zipfile

SCHEMA = 1
KIND = "apple-testflight-receipt"
WORKFLOW_PATH = ".github/workflows/apple-testflight.yml"
PLATFORMS = ("ios", "macos")
STATES = ("not-uploaded", "uploading", "uploaded", "upload-uncertain", "processing",
          "processed", "internal-testing", "failed")
UPLOADED_STATES = ("uploaded", "processing", "processed", "internal-testing")
BLOCKED_STATES = ("uploading", "upload-uncertain", "failed")
SHA_RE = re.compile(r"^[0-9a-f]{40}$")
VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
BUILD_RE = re.compile(r"^[1-9][0-9]{0,17}$")
SHA_TAG_RE = re.compile(r"^v[0-9]+\.[0-9]+\.[0-9]+$")
BRANCH_RE = re.compile(r"^[A-Za-z0-9_.-][A-Za-z0-9_./-]*$")
ASC_PROCESSING = ("PROCESSING", "VALID", "FAILED", "INVALID")
ASC_INTERNAL = ("IN_BETA_TESTING", "READY_FOR_BETA_TESTING", "EXPIRED", "IN_EXPORT_COMPLIANCE_REVIEW",
                "PROCESSING", "MISSING_EXPORT_COMPLIANCE", "PROCESSING_EXCEPTION",
                "PROCESSING_EXCEPTION_2", "READY_FOR_BETA_SUBMISSION")
ASC_PLATFORMS = {"IOS": "ios", "ios": "ios", "MAC_OS": "macos", "macos": "macos"}
NOT_CHECKED = ("not-checked", "App Store Connect build state was not read; no ASC API helper is "
               "wired to this workflow")


class ReceiptError(Exception):
    pass


def require(condition, message):
    if not condition:
        raise ReceiptError(message)


def utcnow():
    return dt.datetime.now(dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def write_json(path, value):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_suffix(path.suffix + ".tmp")
    temporary.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    temporary.replace(path)


def read_json(path):
    return json.loads(Path(path).read_text(encoding="utf-8"))


def selected_platforms(spec):
    require(spec in ("both", "ios", "macos"), f"platform must be both, ios or macos (got {spec!r})")
    return list(PLATFORMS) if spec == "both" else [spec]


def validate_identity(identity):
    require(isinstance(identity, dict), "receipt identity is not an object")
    require(identity.get("source") in ("release", "candidate"), "receipt identity has an unknown source")
    require(VERSION_RE.fullmatch(str(identity.get("version") or "")) is not None,
            "receipt identity has an invalid version")
    require(BUILD_RE.fullmatch(str(identity.get("build_number") or "")) is not None,
            "receipt identity has an invalid build number")
    require(SHA_RE.fullmatch(str(identity.get("kernel_sha") or "")) is not None,
            "receipt identity has an invalid kernel SHA")
    require(re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+",
                         str(identity.get("repository") or "")) is not None,
            "receipt identity has an invalid repository")
    if identity["source"] == "release":
        require(identity.get("kernel_tag") == "v" + identity["version"],
                "a release receipt must bind the exact kernel_tag for its version")
    else:
        for key in ("apple_run_id", "apple_run_attempt"):
            require(type(identity.get(key)) is int and identity[key] > 0,
                    f"a candidate receipt needs a positive {key}")
        require(SHA_RE.fullmatch(str(identity.get("apple_client_sha") or "")) is not None,
                "a candidate receipt needs the frozen Apple client SHA")
        require(BRANCH_RE.fullmatch(str(identity.get("producer_ref") or "")) is not None,
                "a candidate receipt needs the producer ref")
    return identity


def make_identity(repository, source, version, build_number, kernel_sha, *, kernel_tag="",
                  apple_run_id=None, apple_run_attempt=None, apple_client_sha="", producer_ref=""):
    identity = {"repository": repository, "source": source, "version": version,
                "build_number": build_number, "kernel_sha": kernel_sha}
    if source == "release":
        identity["kernel_tag"] = kernel_tag
    elif source == "candidate":
        try:
            identity["apple_run_id"] = int(apple_run_id)
            identity["apple_run_attempt"] = int(apple_run_attempt)
        except (TypeError, ValueError) as error:
            raise ReceiptError("a candidate receipt needs the integer run id and attempt") from error
        identity["apple_client_sha"] = apple_client_sha
        identity["producer_ref"] = producer_ref
    else:
        raise ReceiptError(f"unknown receipt source {source!r}")
    return validate_identity(identity)


def new_receipt(identity, platforms, workflow_run=None, attempt=None):
    now = utcnow()
    receipt = {
        "schema": SCHEMA, "kind": KIND, "identity": identity,
        "created_at": now, "updated_at": now,
        "asc": {"state": "not-checked", "reason": NOT_CHECKED},
        "platforms": {}, "authorization": {}, "events": [],
    }
    for platform in platforms:
        receipt["platforms"][platform] = {"state": "not-uploaded", "updated_at": now}
        receipt["events"].append({"at": now, "platform": platform, "state": "not-uploaded",
                                  "note": "receipt initialized"})
    receipt["last_run"] = {"workflow_run": workflow_run, "workflow_run_attempt": attempt}
    return validate_receipt(receipt)


def validate_receipt(document, identity=None):
    require(isinstance(document, dict), "receipt is not a JSON object")
    require(document.get("schema") == SCHEMA and document.get("kind") == KIND,
            "not a schema-1 apple-testflight-receipt")
    validate_identity(document.get("identity"))
    if identity is not None:
        validate_identity(identity)
        for key in sorted(set(identity) | set(document["identity"])):
            require(document["identity"].get(key) == identity.get(key),
                    f"receipt identity differs at {key}: receipt has "
                    f"{document['identity'].get(key)!r}, this request has {identity.get(key)!r}; "
                    "refusing to mix source paths or builds")
    platforms = document.get("platforms")
    require(isinstance(platforms, dict) and platforms, "receipt has no platform states")
    for platform, entry in platforms.items():
        require(platform in PLATFORMS, f"receipt names an unknown platform {platform!r}")
        require(isinstance(entry, dict) and entry.get("state") in STATES,
                f"receipt has an invalid state for {platform}: {entry!r}")
    require(isinstance(document.get("asc"), dict), "receipt has no ASC gap statement")
    require(isinstance(document.get("events"), list), "receipt has no event ledger")
    return document


def load_receipt(path, identity=None):
    try:
        document = read_json(path)
    except (OSError, json.JSONDecodeError) as error:
        raise ReceiptError(f"cannot read receipt {path}: {error}") from error
    return validate_receipt(document, identity)


def save_receipt(path, document):
    document["updated_at"] = utcnow()
    validate_receipt(document)
    write_json(path, document)
    return document


def ensure_receipt(path, identity, platforms, workflow_run=None, attempt=None):
    path = Path(path)
    if path.exists():
        document = load_receipt(path, identity)
    else:
        document = new_receipt(identity, [], workflow_run, attempt)
    now = utcnow()
    for platform in platforms:
        if platform not in document["platforms"]:
            document["platforms"][platform] = {"state": "not-uploaded", "updated_at": now}
            document["events"].append({"at": now, "platform": platform, "state": "not-uploaded",
                                      "note": "platform added by ensure"})
    return save_receipt(path, document)


def _event(document, platform, state, note=""):
    document["events"].append({"at": utcnow(), "platform": platform, "state": state, "note": note})
    # Keep a bounded ledger; the current state is authoritative and the latest provenance is kept.
    if len(document["events"]) > 200:
        del document["events"][:-200]


def record_intent(document, platforms, workflow_run=None, attempt=None):
    for platform in platforms:
        entry = document["platforms"].get(platform)
        require(entry is not None, f"receipt has no state for {platform}")
        state = entry["state"]
        if state == "not-uploaded":
            entry["state"] = "uploading"
            entry["updated_at"] = utcnow()
            _event(document, platform, "uploading", "upload intent recorded before signing")
        elif state in ("uploading", "upload-uncertain", "failed"):
            raise ReceiptError(f"{platform} already has an unresolved upload state {state!r}; "
                               "read App Store Connect or choose a new build number")
        # uploaded/processing/processed/internal-testing are already done and stay untouched.
    document["last_run"] = {"workflow_run": workflow_run, "workflow_run_attempt": attempt}
    return document


def new_platform_entry(state):
    return {"state": state, "updated_at": utcnow()}


def mark_builder_state(document, platform, state, *, source_state=None, **fields):
    """Apply a builder/browser-initiated transition, refusing to hide a completed upload."""
    require(platform in PLATFORMS, f"unknown platform {platform!r}")
    entry = document["platforms"].get(platform)
    require(entry is not None, f"receipt has no state for {platform}")
    current = entry["state"]
    if state == "not-uploaded":
        require(current in ("uploading", "not-uploaded"),
                f"refusing to downgrade {platform} from {current!r} to not-uploaded")
    elif state == "uploading":
        require(current in ("not-uploaded", "uploading"),
                f"refusing to start an upload for {platform} from {current!r}; "
                "an uploaded/uncertain/failed/processed platform must not be re-signed or re-uploaded")
    elif state in ("uploaded", "upload-uncertain"):
        require(current == "uploading",
                f"refusing to record {state} for {platform} from {current!r}; "
                "only an in-progress upload can complete")
    else:
        raise ReceiptError(f"a builder may not set {platform} to {state!r}")
    entry["state"] = state
    entry["updated_at"] = utcnow()
    entry.pop("uploaded_at", None) if state != "uploaded" else None
    for key, value in fields.items():
        if value is not None:
            entry[key] = value
    if state == "uploaded":
        entry.setdefault("uploaded_at", utcnow())
        entry["attempts"] = int(entry.get("attempts") or 0) + 1
    _event(document, platform, state, "; ".join(f"{k}={v}" for k, v in fields.items()
                                                 if v is not None))
    return entry


def _parse_time(value, label):
    require(isinstance(value, str) and value, f"{label} is missing")
    try:
        return dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
    except ValueError as error:
        raise ReceiptError(f"{label} is not an RFC 3339 timestamp: {value!r}") from error


def validate_asc_readback(evidence, identity):
    """Validate an explicit App Store Connect API readback document against this receipt."""
    require(isinstance(evidence, dict), "ASC readback is not a JSON object")
    require(evidence.get("schema") == 1 and evidence.get("kind") == "app-store-connect-build-readback",
            "the ASC readback is not schema-1 app-store-connect-build-readback")
    _parse_time(evidence.get("checked_at"), "ASC readback checked_at")
    for key in ("app_id", "build_id", "bundle_id"):
        require(isinstance(evidence.get(key), str) and evidence[key].strip(),
                f"ASC readback has no {key}")
    platform = ASC_PLATFORMS.get(evidence.get("platform"))
    require(platform is not None, f"ASC readback has an unknown platform {evidence.get('platform')!r}")
    require(evidence.get("marketing_version") == identity["version"],
            f"ASC readback version {evidence.get('marketing_version')!r} differs from "
            f"{identity['version']!r}")
    require(evidence.get("build_number") == identity["build_number"],
            f"ASC readback build {evidence.get('build_number')!r} differs from "
            f"{identity['build_number']!r}")
    processing = evidence.get("processing_state")
    require(processing in ASC_PROCESSING,
            f"ASC readback processing_state {processing!r} is not one of {ASC_PROCESSING}")
    internal = evidence.get("internal_build_state")
    require(internal is None or internal in ASC_INTERNAL,
            f"ASC readback internal_build_state {internal!r} is not a known state")
    if processing == "PROCESSING":
        state = "processing"
    elif processing in ("FAILED", "INVALID"):
        state = "failed"
    elif internal == "IN_BETA_TESTING":
        state = "internal-testing"
    else:
        state = "processed"
    return {"platform": platform, "state": state, "checked_at": evidence["checked_at"],
            "app_id": evidence["app_id"], "build_id": evidence["build_id"],
            "bundle_id": evidence["bundle_id"], "processing_state": processing,
            "internal_build_state": internal,
            "beta_group_ids": evidence.get("beta_group_ids") or []}


def import_asc_readback(document, evidence, raw_bytes):
    validated = validate_asc_readback(evidence, document["identity"])
    platform = validated["platform"]
    entry = document["platforms"].get(platform)
    require(entry is not None, f"receipt has no state for {platform}")
    previous = entry.get("asc") or {}
    old_checked = previous.get("checked_at")
    if old_checked:
        require(_parse_time(validated["checked_at"], "ASC readback checked_at")
                >= _parse_time(old_checked, "existing ASC readback checked_at"),
                "refusing an ASC readback older than the last one recorded for this platform")
    validated["evidence_sha256"] = hashlib.sha256(raw_bytes).hexdigest()
    entry["state"] = validated["state"]
    entry["updated_at"] = utcnow()
    entry["asc"] = validated
    document["asc"] = {"state": "checked", "source": "app-store-connect-build-readback",
                       "last_checked_at": max(
                           validated["checked_at"],
                           (document.get("asc") or {}).get("last_checked_at") or validated["checked_at"]),
                       "note": "states below were imported from an explicit App Store Connect API readback"}
    _event(document, platform, validated["state"],
           f"ASC readback build {validated['build_id']} processing={validated['processing_state']} "
           f"internal={validated['internal_build_state']}")
    return validated


ACTION = {
    "not-uploaded": "upload",
    "uploading": "block-uploading",
    "uploaded": "skip-uploaded",
    "upload-uncertain": "block-upload-uncertain",
    "processing": "skip-processing",
    "processed": "skip-processed",
    "internal-testing": "skip-internal-testing",
    "failed": "block-failed",
}


def decide(document, platforms, mode="upload"):
    actions = {}
    blocked = []
    for platform in platforms:
        entry = document["platforms"].get(platform) or {"state": "not-uploaded"}
        state = entry.get("state", "not-uploaded")
        require(state in ACTION, f"receipt has an invalid state for {platform}: {state!r}")
        action = ACTION[state]
        actions[platform] = {"state": state, "action": action}
        if action.startswith("block-"):
            blocked.append(platform)
    any_upload = any(v["action"] == "upload" for v in actions.values())
    if mode == "preflight":
        needs_signing = True
        outcome = "sign"
    elif blocked:
        needs_signing = False
        outcome = "blocked"
    else:
        needs_signing = any_upload
        outcome = "sign" if any_upload else "skip"
    return {"mode": mode, "platforms": actions, "blocked": blocked,
            "needs_signing": needs_signing, "action": outcome}


def action_for(document, platform):
    state = document["platforms"].get(platform, {}).get("state", "not-uploaded")
    require(state in ACTION, f"receipt has an invalid state for {platform}: {state!r}")
    return ACTION[state]


def artifact_prefix(identity):
    validate_identity(identity)
    return (f"testflight-receipt-{identity['source']}-{identity['version']}-"
            f"{identity['build_number']}-{identity['kernel_sha'][:12]}-")


def artifact_name(identity, run_id, attempt, suffix):
    require(suffix in ("pre", "post"), "receipt artifact suffix must be pre or post")
    require(re.fullmatch(r"[1-9][0-9]*", str(run_id)) is not None
            and re.fullmatch(r"[1-9][0-9]*", str(attempt)) is not None,
            "workflow run id and attempt must be positive integers")
    return f"{artifact_prefix(identity)}run{run_id}-attempt{attempt}-{suffix}"


def _gh(args, binary=False):
    result = subprocess.run(["gh", *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            text=not binary)
    if result.returncode != 0:
        detail = result.stderr
        if isinstance(detail, bytes):
            detail = detail.decode("utf-8", "replace")
        detail = (detail or "").strip()
        raise ReceiptError(f"gh {' '.join(args)} failed: {detail}")
    return result.stdout


def list_receipt_artifacts(repo, prefix):
    output = _gh(["api", "--paginate", f"repos/{repo}/actions/artifacts?per_page=100", "--jq",
                  '.artifacts[] | [.id,.name,.created_at,.expired,(.workflow_run.id // 0)] | @tsv'])
    artifacts = []
    for line in output.splitlines():
        fields = line.split("\t")
        if len(fields) != 5:
            raise ReceiptError(f"malformed artifact row: {line!r}")
        artifact_id, name, created_at, expired, run_id = fields
        if not name.startswith(prefix) or not name.endswith(("-pre", "-post")):
            continue
        artifacts.append({"id": int(artifact_id), "name": name, "created_at": created_at,
                          "expired": expired.lower() == "true", "workflow_run_id": int(run_id)})
    return artifacts


def validate_artifact_workflow(repo, run_id):
    require(run_id > 0, "receipt artifact has no workflow run")
    try:
        output = _gh(["api", f"repos/{repo}/actions/runs/{run_id}", "--jq",
                      '[.path, .repository.full_name] | @tsv'])
    except ReceiptError as error:
        raise ReceiptError(f"cannot verify receipt artifact workflow run {run_id}: {error}") from error
    fields = output.strip().split("\t")
    require(len(fields) == 2, f"could not verify receipt artifact workflow run {run_id}")
    path, full_name = fields
    require(path == WORKFLOW_PATH,
            f"receipt artifact's workflow run {run_id} is {path!r}, not {WORKFLOW_PATH!r}")
    require(full_name.lower() == repo.lower(),
            f"receipt artifact's workflow run {run_id} belongs to {full_name!r}, not {repo!r}")


def download_receipt(repo, artifact):
    data = _gh(["api", f"repos/{repo}/actions/artifacts/{artifact['id']}/zip"], binary=True)
    try:
        with zipfile.ZipFile(io.BytesIO(data)) as bundle:
            members = [entry for entry in bundle.infolist()
                       if not entry.is_dir() and Path(entry.filename).name == "receipt.json"]
            require(len(members) == 1,
                    f"receipt artifact {artifact['id']} must contain exactly one receipt.json")
            require(Path(members[0].filename).name == members[0].filename
                    and "\\" not in members[0].filename,
                    "receipt artifact contains an unsafe receipt path")
            raw = bundle.read(members[0])
    except zipfile.BadZipFile as error:
        raise ReceiptError(f"receipt artifact {artifact['id']} is not a zip: {error}") from error
    try:
        return json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise ReceiptError(f"receipt artifact {artifact['id']} receipt.json is not JSON: {error}") from error


def load_prior_receipt(repo, identity):
    prefix = artifact_prefix(identity)
    artifacts = list_receipt_artifacts(repo, prefix)
    if not artifacts:
        return None
    active = [a for a in artifacts if not a["expired"]]
    if not active:
        raise ReceiptError("matching TestFlight receipt artifacts exist but are expired; cannot prove "
                           "whether this build was uploaded. Use a new build number or restore the "
                           "receipt before uploading again.")
    newest = max(active, key=lambda a: (a["created_at"], a["id"]))
    validate_artifact_workflow(repo, newest["workflow_run_id"])
    document = download_receipt(repo, newest)
    validate_receipt(document, identity)
    return document


def summary_text(document, decision=None):
    identity = document["identity"]
    lines = ["### TestFlight receipt", "",
             f"- source: `{identity['source']}`; version `{identity['version']}`; build "
             f"`{identity['build_number']}`; kernel `{identity['kernel_sha']}`"]
    if identity["source"] == "release":
        lines.append(f"- release tag: `{identity['kernel_tag']}`")
    else:
        lines.append(f"- Apple producer run: `{identity['apple_run_id']}` attempt "
                     f"`{identity['apple_run_attempt']}`; Apple client `{identity['apple_client_sha']}`; "
                     f"ref `{identity['producer_ref']}`")
    for platform in PLATFORMS:
        entry = document["platforms"].get(platform)
        if not entry:
            continue
        state = entry["state"]
        if state == "uploaded":
            detail = "Apple transport accepted (xcodebuild export exit 0); App Store Connect " \
                     "processing NOT checked"
        elif state == "upload-uncertain":
            detail = "upload result unknown — do not re-upload blindly; read App Store Connect"
        elif state == "uploading":
            detail = "upload in progress or interrupted — do not re-upload blindly"
        elif state == "not-uploaded":
            detail = "not uploaded for this exact source and build"
        elif state == "failed":
            detail = "App Store Connect reports FAILED/INVALID — choose a new build number"
        else:
            detail = f"App Store Connect: {state}"
        lines.append(f"- **{platform}**: `{state}` — {detail}")
        if entry.get("bundle_id") or entry.get("upload_exit") is not None:
            lines.append(f"  - bundle `{entry.get('bundle_id', '?')}`, upload exit "
                         f"`{entry.get('upload_exit', '?')}`")
    asc = document.get("asc") or {}
    if asc.get("state") == "checked":
        lines.append(f"- App Store Connect readback: checked at `{asc.get('last_checked_at')}` "
                     "(API evidence imported)")
    else:
        lines.append("- App Store Connect: `not-checked` — this workflow does not query ASC; "
                     "`uploaded` is not processing/processed/internal-testing")
    if decision:
        lines.append("")
        lines.append(f"Decision: **{decision['action']}** (needs signing Mac: "
                     f"`{str(decision['needs_signing']).lower()}`)")
        for platform, item in decision["platforms"].items():
            lines.append(f"- {platform}: state `{item['state']}` -> `{item['action']}`")
        if decision["blocked"]:
            lines.append("- blocked: " + ", ".join(decision["blocked"]) +
                         " — use an explicit App Store Connect readback or a new build number")
    return "\n".join(lines)


def _write_github_output(path, decision, github_output):
    if not github_output:
        return
    with open(github_output, "a", encoding="utf-8") as handle:
        handle.write(f"needs_signing={'true' if decision['needs_signing'] else 'false'}\n")
        handle.write(f"upload_action={decision['action']}\n")


def fetch(args):
    identity = make_identity(args.repository, args.source, args.version, args.build_number,
                             args.kernel_sha, kernel_tag=args.kernel_tag,
                             apple_run_id=args.apple_run_id, apple_run_attempt=args.apple_run_attempt,
                             apple_client_sha=args.apple_client_sha, producer_ref=args.producer_ref)
    platforms = selected_platforms(args.platform)
    if args.source == "candidate":
        require(platforms == ["ios"], "the candidate TestFlight source is iOS-only")
    prior = load_prior_receipt(args.repository, identity)
    if prior is None:
        document = new_receipt(identity, platforms)
    else:
        document = prior
    for platform in platforms:
        if platform not in document["platforms"]:
            document["platforms"][platform] = new_platform_entry("not-uploaded")
            # Ensure a new platform entry has an event for the audit trail.
            _event(document, platform, "not-uploaded", "platform added while loading the receipt")
    save_receipt(args.out, document)
    decision = decide(document, platforms, args.mode)
    write_json(args.state_out, {"schema": 1, "kind": "testflight-receipt-decision",
                                "checked_at": utcnow(), "receipt": document,
                                "decision": decision})
    print(summary_text(document, decision))
    _write_github_output(None, decision, args.github_output)
    if args.mode == "upload" and decision["action"] == "blocked":
        print("FAIL: an earlier upload for this exact build has an unresolved state "
              f"({', '.join(decision['blocked'])}); refusing to sign or upload again. Read App Store "
              "Connect and either import its evidence or pass a new build number.", file=sys.stderr)
        return 3
    return 0


def ensure(args):
    identity = make_identity(args.repository, args.source, args.version, args.build_number,
                             args.kernel_sha, kernel_tag=args.kernel_tag,
                             apple_run_id=args.apple_run_id, apple_run_attempt=args.apple_run_attempt,
                             apple_client_sha=args.apple_client_sha, producer_ref=args.producer_ref)
    document = ensure_receipt(args.receipt, identity, selected_platforms(args.platforms),
                              args.workflow_run, args.attempt)
    print(f"receipt: {args.receipt} ({identity['source']} v{identity['version']} "
          f"build {identity['build_number']}, kernel {identity['kernel_sha']})")
    return 0


def intent(args):
    document = load_receipt(args.receipt)
    platforms = selected_platforms(args.platforms)
    record_intent(document, platforms, args.workflow_run, args.attempt)
    save_receipt(args.receipt, document)
    print(summary_text(document, decide(document, platforms)))
    return 0


def mark(args):
    document = load_receipt(args.receipt)
    fields = {"bundle_id": args.bundle_id, "upload_exit": args.exit_code,
              "workflow_run": args.workflow_run, "workflow_run_attempt": args.attempt,
              "uploaded_at": args.uploaded_at}
    mark_builder_state(document, args.platform, args.state, **fields)
    save_receipt(args.receipt, document)
    print(f"receipt: {args.platform} -> {args.state}")
    return 0


def name(args):
    document = load_receipt(args.receipt)
    print(artifact_name(document["identity"], args.run_id, args.attempt, args.suffix))
    return 0


def action(args):
    document = load_receipt(args.receipt)
    identity = document["identity"]
    if args.version is not None:
        require(identity["version"] == args.version,
                f"receipt version {identity['version']!r} differs from the requested {args.version!r}")
    if args.build_number is not None:
        require(identity["build_number"] == args.build_number,
                f"receipt build {identity['build_number']!r} differs from the requested "
                f"{args.build_number!r}")
    print(action_for(document, args.platform))
    return 0


def import_asc(args):
    document = load_receipt(args.receipt)
    raw = Path(args.evidence).read_bytes()
    try:
        evidence = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise ReceiptError(f"ASC readback is not JSON: {error}") from error
    validated = import_asc_readback(document, evidence, raw)
    save_receipt(args.receipt, document)
    print(summary_text(document))
    print(f"imported App Store Connect readback: {validated['platform']} -> {validated['state']}")
    return 0


def _auth_summary(directory):
    path = Path(directory) / "authorization.json"
    if not path.is_file():
        return {"state": "missing"}
    try:
        auth = read_json(path)
    except (OSError, json.JSONDecodeError) as error:
        return {"state": "invalid", "error": str(error)}
    return {"state": auth.get("state", "invalid"), "kind": auth.get("kind"),
            "checked_at": auth.get("checked_at"), "error": auth.get("error", ""),
            "candidate_sha": auth.get("candidate_sha"), "version": auth.get("version"),
            "platforms": auth.get("platforms")}


def finalize(args):
    document = load_receipt(args.receipt)
    platforms = selected_platforms(args.platforms)
    identity = document["identity"]
    if identity["version"] != args.version or identity["build_number"] != args.build_number:
        raise ReceiptError("receipt identity does not match the finalizing version/build")
    out = Path(args.out)
    out.mkdir(parents=True, exist_ok=True)
    pre = _auth_summary(Path(args.auth_dir) / "pre")
    post = _auth_summary(Path(args.auth_dir) / "post")
    document["authorization"] = {"pre": pre, "post": post}
    problems = []
    if pre.get("state") != "passed":
        problems.append("pre-upload authorization did not pass")
    if args.sign_outcome == "success":
        for platform in platforms:
            state = document["platforms"].get(platform, {}).get("state")
            if state not in UPLOADED_STATES:
                problems.append(f"{platform} is {state!r}, not an uploaded/done state after a "
                                "successful upload step")
        if post.get("state") != "passed":
            problems.append("post-upload authorization/evidence recheck did not pass")
    else:
        for platform in platforms:
            entry = document["platforms"].get(platform)
            if entry and entry.get("state") == "uploading":
                entry["state"] = "upload-uncertain"
                entry["updated_at"] = utcnow()
                _event(document, platform, "upload-uncertain",
                       f"upload step ended with outcome {args.sign_outcome} before recording a result")
    document["last_run"] = {"workflow_run": args.workflow_run,
                            "workflow_run_attempt": args.attempt,
                            "sign_outcome": args.sign_outcome,
                            "finalized_at": utcnow()}
    document["sign_outcome"] = args.sign_outcome
    save_receipt(args.receipt, document)
    write_json(out / "receipt.json", document)
    # Retain the evidence that justified the authorization, not just a boolean.
    for stage in ("pre", "post"):
        source = Path(args.auth_dir) / stage
        for filename in ("authorization.json", "evidence-state.json", "candidate-evidence.json"):
            candidate = source / filename
            if candidate.is_file():
                destination = out / f"{stage}-{filename}"
                destination.write_bytes(candidate.read_bytes())
    if args.workflow_run:
        write_json(out / "run.json", {"workflow_run": args.workflow_run,
                                      "workflow_run_attempt": args.attempt,
                                      "sign_outcome": args.sign_outcome})
    print(summary_text(document))
    if problems:
        for problem in problems:
            print(f"FAIL: {problem}", file=sys.stderr)
        return 4
    return 0


def summary(args):
    document = load_receipt(args.receipt)
    decision = None
    if args.state:
        try:
            decision = read_json(args.state).get("decision")
        except (OSError, json.JSONDecodeError) as error:
            raise ReceiptError(f"cannot read receipt decision {args.state}: {error}") from error
    target = Path(args.out) if args.out else sys.stdout
    text = summary_text(document, decision) + "\n"
    if args.out:
        target.write_text(text, encoding="utf-8")
    else:
        target.write(text)
    return 0


def add_identity_arguments(parser, repository_option="--repository"):
    parser.add_argument(repository_option, dest="repository", required=True)
    parser.add_argument("--source", choices=("release", "candidate"), required=True)
    parser.add_argument("--version", required=True)
    parser.add_argument("--build-number", required=True)
    parser.add_argument("--kernel-sha", required=True)
    parser.add_argument("--kernel-tag", default="")
    parser.add_argument("--apple-run-id")
    parser.add_argument("--apple-run-attempt")
    parser.add_argument("--apple-client-sha", default="")
    parser.add_argument("--producer-ref", default="")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    p = sub.add_parser("ensure")
    add_identity_arguments(p)
    p.add_argument("--receipt", required=True)
    p.add_argument("--platforms", choices=("both", "ios", "macos"), required=True)
    p.add_argument("--workflow-run")
    p.add_argument("--attempt")
    p.set_defaults(func=ensure)

    p = sub.add_parser("fetch")
    add_identity_arguments(p, "--repo")
    p.add_argument("--out", required=True)
    p.add_argument("--state-out", required=True)
    p.add_argument("--mode", choices=("upload", "preflight"), default="upload")
    p.add_argument("--platform", choices=("both", "ios", "macos"), required=True)
    p.add_argument("--github-output", default="")
    p.set_defaults(func=fetch)

    p = sub.add_parser("intent")
    p.add_argument("--receipt", required=True)
    p.add_argument("--platforms", choices=("both", "ios", "macos"), required=True)
    p.add_argument("--workflow-run", default="")
    p.add_argument("--attempt", default="")
    p.set_defaults(func=intent)

    p = sub.add_parser("mark")
    p.add_argument("--receipt", required=True)
    p.add_argument("--platform", choices=PLATFORMS, required=True)
    p.add_argument("--state", choices=("not-uploaded", "uploading", "uploaded", "upload-uncertain"),
                   required=True)
    p.add_argument("--bundle-id", default="")
    p.add_argument("--exit-code", type=int)
    p.add_argument("--workflow-run", default="")
    p.add_argument("--attempt", default="")
    p.add_argument("--uploaded-at", default="")
    p.set_defaults(func=mark)

    p = sub.add_parser("name")
    p.add_argument("--receipt", required=True)
    p.add_argument("--run-id", required=True)
    p.add_argument("--attempt", required=True)
    p.add_argument("--suffix", choices=("pre", "post"), required=True)
    p.set_defaults(func=name)

    p = sub.add_parser("action")
    p.add_argument("--receipt", required=True)
    p.add_argument("--platform", choices=PLATFORMS, required=True)
    p.add_argument("--version")
    p.add_argument("--build-number")
    p.set_defaults(func=action)

    p = sub.add_parser("import-asc")
    p.add_argument("--receipt", required=True)
    p.add_argument("--evidence", required=True)
    p.set_defaults(func=import_asc)

    p = sub.add_parser("finalize")
    p.add_argument("--receipt", required=True)
    p.add_argument("--version", required=True)
    p.add_argument("--build-number", required=True)
    p.add_argument("--platforms", choices=("both", "ios", "macos"), required=True)
    p.add_argument("--workflow-run", required=True)
    p.add_argument("--attempt", required=True)
    p.add_argument("--sign-outcome", choices=("success", "failure", "cancelled", "skipped"),
                   required=True)
    p.add_argument("--auth-dir", required=True)
    p.add_argument("--out", required=True)
    p.set_defaults(func=finalize)

    p = sub.add_parser("summary")
    p.add_argument("--receipt", required=True)
    p.add_argument("--state", default="")
    p.add_argument("--out", default="")
    p.set_defaults(func=summary)

    args = parser.parse_args(argv)
    try:
        return args.func(args)
    except ReceiptError as error:
        print(f"apple-tf-receipt: {error}", file=sys.stderr)
        return 1
    except (OSError, subprocess.SubprocessError) as error:
        print(f"apple-tf-receipt: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
