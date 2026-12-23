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

Authoritative recovery state is one commit ledger branch per Apple build identity:
`refs/heads/jjb-tf-receipt/v1/<version>-<build_number>`. Every snapshot is a Git commit whose parent
is the previous snapshot; the commit message is a JSON envelope with the full receipt and identity
and the tree carries `receipt.json`. The ref is created only by atomic create-if-absent and advanced
only by `PATCH /git/refs/...` with `force:false` (fast-forward). Concurrent writers therefore build
on the same parent and exactly one fast-forward succeeds; the other re-reads and re-decides, never
overwriting. The root envelope binds the full identity (source/kernel/candidate tuple); a different
identity for the same version/build cannot coexist. No code force-updates, moves or deletes a ref.
The ledger is read before any signing by both the hosted workflow and the manual
`publish-apple-beta.sh`; `prepare` persists the pre-upload intent and `finish` appends the outcome.
ASC readbacks (`import-asc`) append through the same CAS; later `prepare`/`fetch` in any environment
read `processed`/`internal-testing` and skip that platform. Only a new build number is a new identity.

GitHub Actions artifacts named
`testflight-receipt-<source>-<version>-<build>-<kernel12>-run<id>-attempt<n>-{pre,post}` are the
auditable pre/post proof copies. If no durable chain exists yet, `prepare` may seed it from a legacy
artifact receipt so artifact expiry no longer loses the state; after that, a missing/expired
artifact cannot erase or override the durable chain. If neither durable history nor artifacts can
be read, or a chain/artifact is malformed, mismatched, expired or ambiguous, the caller fails
closed. Recovery is an explicit new build number (new identity) or real ASC build-state evidence via
`import-asc`, never a blind re-sign/re-upload.
"""
from __future__ import annotations

import argparse
import copy
import datetime as dt
import hashlib
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import uuid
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
NOT_CHECKED = "App Store Connect build state was not read; no ASC API helper is wired to this workflow"
STORE_SCHEMA = 1
STORE_KIND = "apple-testflight-receipt-store"
STORE_NAMESPACE = "jjb-tf-receipt/v1"
STORE_MAX_SEQUENCE = 200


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
    require(evidence.get("repository") == identity["repository"],
            f"ASC readback repository {evidence.get('repository')!r} differs from "
            f"{identity['repository']!r}")
    require(evidence.get("source") == identity["source"],
            f"ASC readback source {evidence.get('source')!r} differs from {identity['source']!r}")
    require(evidence.get("identity_sha256") == identity_sha256(identity),
            "ASC readback is not bound to this exact receipt identity (wrong kernel, candidate "
            "tuple/source or forged/unbound import)")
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
            "beta_group_ids": evidence.get("beta_group_ids") or [],
            "repository": evidence["repository"], "source": evidence["source"],
            "identity_sha256": evidence["identity_sha256"]}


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


def action_for(document, platform, prepared=False):
    state = document["platforms"].get(platform, {}).get("state", "not-uploaded")
    require(state in ACTION, f"receipt has an invalid state for {platform}: {state!r}")
    # `uploading` normally blocks a new retry. The publish orchestrator sets prepared=True only
    # after its durable prepare call recorded this process's intent; the builder then clears the
    # intent with its own not-uploaded → uploading → uploaded/uncertain sequence.
    if prepared and state == "uploading":
        return "upload"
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


def _gh(args, binary=False, env=None):
    result = subprocess.run(["gh", *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                            text=not binary, env=env)
    if result.returncode != 0:
        detail = result.stderr
        if isinstance(detail, bytes):
            detail = detail.decode("utf-8", "replace")
        detail = (detail or "").strip()
        raise ReceiptError(f"gh {' '.join(args)} failed: {detail}")
    return result.stdout


def _gh_json(args, payload, env=None):
    result = subprocess.run(["gh", *args, "--input", "-"], input=json.dumps(payload),
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
                            encoding="utf-8", env=env)
    if result.returncode != 0:
        raise ReceiptError(f"gh {' '.join(args)} failed: {(result.stderr or result.stdout).strip()}")
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError as error:
        raise ReceiptError(f"gh {' '.join(args)} returned non-JSON: {error}") from error


def _store_environment():
    """Hosted write steps pass the workflow token explicitly for receipt refs only.

    The signing step keeps its broader GH_TOKEN for source/approval/artifact reads. When
    APPLE_TF_STORE_TOKEN is present, durable tag reads/writes use that token (github.token with
    contents:write on the signing job), not the runner PAT. Manual runs have no override and use
    the operator's normal gh authentication (which must be able to create tags).
    """
    token = os.environ.get("APPLE_TF_STORE_TOKEN", "")
    if not token:
        return None
    env = os.environ.copy()
    env["GH_TOKEN"] = token
    return env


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


# ---------------------------------------------------------------------------
# Durable, atomically updated receipt ledger (one branch per version/build)
# ---------------------------------------------------------------------------
#
# A receipt ledger is one branch ref per Apple build identity (version + build_number):
#   refs/heads/jjb-tf-receipt/v1/<version>-<build_number>
# Its history is the receipt sequence. Every snapshot is one Git commit whose parent is the previous
# snapshot commit and whose message is the JSON envelope below. The ONLY way to advance it is
# PATCH /git/refs/... with {sha, force:false}: GitHub accepts it only as a fast-forward. The initial
# ref is POST /git/refs (atomic create-if-absent). Two writers that read the same head can both build
# commits, but exactly one update can win; the other gets a non-fast-forward conflict, re-reads the
# chain and restarts its decision. There is no read-then-independent-create-ref gap (the old
# duplicate-sequence tag design is removed), and this code never force-updates, moves or deletes any
# other ref or tag.
#
# The root commit envelope binds the FULL identity (source, kernel, candidate tuple) to this
# version/build branch. A different candidate/source/kernel racing for the same version/build either
# creates the first commit (everyone else fails identity validation) or loses the create; it can
# never coexist as another chain. The same receipt blob is also in the commit tree as receipt.json.
# Reading walks the complete parent chain (bounded by STORE_MAX_SEQUENCE), validates sequence 1..N
# without gaps/duplicates, parent and previous-message-hash links, identity digest and schema.
#
# GitHub API used (all read/write of the receipt only):
#   GET  /repos/{owner}/{repo}/git/ref/heads/jjb-tf-receipt/v1/<version>-<build>
#   GET  /repos/{owner}/{repo}/git/commits/{sha}
#   POST /repos/{owner}/{repo}/git/blobs   {content, encoding:"utf-8"}
#   POST /repos/{owner}/{repo}/git/trees   {tree:[{path:"receipt.json", ...}]}
#   POST /repos/{owner}/{repo}/git/commits {message, tree, parents?}
#   POST /repos/{owner}/{repo}/git/refs    {ref:"refs/heads/...", sha}         (root only, atomic)
#   PATCH /repos/{owner}/{repo}/git/refs/heads/jjb-tf-receipt/v1/<version>-<build>
#                                          {sha, force:false}                   (fast-forward CAS)
#
# Two concurrent roots: both compute a parentless commit; one POST create succeeds, the other gets an
# already-exists error, re-reads and then either reports the other identity as a conflict or retries
# on top of the winner. Two concurrent appends: both commit with the same parent; one PATCH is a
# fast-forward, the other gets a non-fast-forward error and re-reads/re-decides. A lost HTTP response
# is safe to retry: after any PATCH error we re-read the ref; if it already equals our commit the
# write succeeded, otherwise it was someone else's state (never overwritten).
STORE_SCHEMA = 1
STORE_KIND = "apple-testflight-receipt-commit"
STORE_NAMESPACE = "jjb-tf-receipt/v1"
STORE_MAX_SEQUENCE = 200
MAX_STORE_ATTEMPTS = 8


class StoreConflict(ReceiptError):
    """The receipt ref advanced while this writer was preparing an atomic update."""


def identity_sha256(identity):
    validate_identity(identity)
    canonical = json.dumps(identity, sort_keys=True, separators=(",", ":"),
                           ensure_ascii=True).encode("utf-8")
    return hashlib.sha256(canonical).hexdigest()


def store_branch(identity):
    validate_identity(identity)
    # Version/build is the Apple build identity shared by every source/candidate/kernel attempt.
    # The winning root commit records which full identity owns it; a race cannot create a second.
    return f"{STORE_NAMESPACE}/{identity['version']}-{identity['build_number']}"


def store_ref(identity):
    return "refs/heads/" + store_branch(identity)


def _store_message_digest(message):
    # Git commit messages may legitimately come back with a trailing newline; neither the read-back
    # hash nor the previous-message link may depend on that transport detail.
    return hashlib.sha256(message.rstrip("\n").encode("utf-8")).hexdigest()


def _store_ref_head(repo, identity):
    """Current commit at the build ledger ref, or None when the ledger does not exist yet."""
    branch = store_branch(identity)
    try:
        output = _gh(["api", f"repos/{repo}/git/ref/heads/{branch}"], env=_store_environment())
    except ReceiptError as error:
        text = str(error)
        if "404" in text or "not found" in text.lower() or "does not exist" in text.lower():
            return None
        raise
    try:
        data = json.loads(output)
    except json.JSONDecodeError as error:
        raise ReceiptError(f"durable receipt ref response is not JSON: {error}") from error
    require(data.get("ref") == "refs/heads/" + branch,
            f"durable receipt ref response names {data.get('ref')!r}, not refs/heads/{branch}")
    obj = data.get("object") or {}
    require(obj.get("type") == "commit",
            f"durable receipt ref {branch} points at a {obj.get('type')}, not a commit")
    sha = obj.get("sha") or ""
    require(re.fullmatch(r"[0-9a-f]{40}", sha) is not None,
            f"durable receipt ref {branch} has an invalid commit id")
    return sha


def _store_read_commit(repo, sha):
    try:
        data = json.loads(_gh(["api", f"repos/{repo}/git/commits/{sha}"],
                              env=_store_environment()))
    except json.JSONDecodeError as error:
        raise ReceiptError(f"durable receipt commit {sha} is not JSON: {error}") from error
    require(isinstance(data, dict), f"durable receipt commit {sha} is not an object")
    return data


def load_durable_chain(repo, identity):
    """Return the verified oldest→newest ledger snapshots for this exact identity, or [] if absent.

    Any malformed/tampered chain, identity mismatch, gap, duplicate sequence, merge/extra parent,
    wrong previous link, broken hash link, unreadable API or overlong history raises ReceiptError.
    Callers must not fall back to a stale local file or missing artifact when this raises.
    """
    validate_identity(identity)
    head = _store_ref_head(repo, identity)
    if head is None:
        return []
    entries = []
    seen = set()
    sha = head
    while sha:
        require(len(entries) < STORE_MAX_SEQUENCE + 1,
                f"durable receipt chain exceeds {STORE_MAX_SEQUENCE} snapshots; start a new build "
                "number instead of appending forever")
        require(sha not in seen, "durable receipt chain contains a parent cycle")
        seen.add(sha)
        commit = _store_read_commit(repo, sha)
        message = commit.get("message")
        require(isinstance(message, str), f"durable receipt commit {sha} has no message")
        message_hash = _store_message_digest(message)
        try:
            envelope = json.loads(message)
        except json.JSONDecodeError as error:
            raise ReceiptError(f"durable receipt commit {sha} message is not JSON: {error}") from error
        require(isinstance(envelope, dict) and envelope.get("schema") == STORE_SCHEMA
                and envelope.get("kind") == STORE_KIND,
                "durable receipt commit is not a schema-1 apple-testflight-receipt-commit")
        parents = commit.get("parents") or []
        require(isinstance(parents, list) and len(parents) <= 1,
                f"durable receipt commit {sha} has more than one parent; it is not a linear ledger")
        parent = ((parents[0] or {}).get("sha") or "") if parents else ""
        require(envelope.get("previous_commit") == parent,
                f"durable receipt commit {sha} envelope previous_commit does not match its Git parent")
        require(envelope.get("identity_sha256") == identity_sha256(identity)
                and envelope.get("identity") == identity,
                "durable receipts exist for this version/build under a different source, candidate "
                "or kernel identity; refusing to mix identities")
        document = envelope.get("receipt")
        validate_receipt(document, identity)
        entries.append({"sequence": envelope.get("sequence"), "commit": sha,
                        "message_sha256": message_hash, "previous_commit": parent,
                        "previous_message_sha256": envelope.get("previous_message_sha256"),
                        "recorded_at": envelope.get("recorded_at"),
                        "reason": envelope.get("reason"), "receipt": document})
        sha = parent
    entries.reverse()
    require(1 <= len(entries) <= STORE_MAX_SEQUENCE,
            f"durable receipt chain length {len(entries)} is outside 1..{STORE_MAX_SEQUENCE}")
    for index, entry in enumerate(entries):
        require(entry["sequence"] == index + 1,
                "durable receipt chain sequences are not unique/contiguous from 1; refusing to "
                f"guess the latest state (found {[e['sequence'] for e in entries]})")
        previous = entries[index - 1] if index else None
        require(entry["previous_commit"] == (previous["commit"] if previous else ""),
                "durable receipt commit parent link is not the previous sequence")
        require(entry["previous_message_sha256"]
                == (previous["message_sha256"] if previous else ""),
                "durable receipt message-hash link is not the previous sequence")
    return entries


def load_durable_receipt(repo, identity):
    """Return the verified latest snapshot ({sequence, commit, message_sha256, receipt, ...})."""
    chain = load_durable_chain(repo, identity)
    if not chain:
        return None
    latest = dict(chain[-1])
    latest["ref"] = store_ref(identity)
    return latest


def _store_publish_commit(repo, identity, new_commit, expected):
    """Advance the ledger ref atomically. Returns False on a lost race, never overwrites."""
    branch = store_branch(identity)
    env = _store_environment()
    if expected is None:
        try:
            _gh_json(["api", "--method", "POST", f"repos/{repo}/git/refs"],
                     {"ref": "refs/heads/" + branch, "sha": new_commit}, env=env)
            return True
        except ReceiptError:
            head = _store_ref_head(repo, identity)
            if head is None:
                raise
            return False
    try:
        _gh_json(["api", "--method", "PATCH", f"repos/{repo}/git/refs/heads/{branch}"],
                 {"sha": new_commit, "force": False}, env=env)
        return True
    except ReceiptError:
        head = _store_ref_head(repo, identity)
        if head == new_commit:
            # A transport retry/lost response: the CAS we attempted is already applied.
            return True
        if head is not None:
            return False
        raise


def _store_try_append(repo, identity, expected, new_document, reason):
    """Build one commit on the expected head and CAS it; returns latest snapshot or None on race."""
    validate_receipt(new_document, identity)
    sequence = (expected["sequence"] + 1) if expected else 1
    require(sequence <= STORE_MAX_SEQUENCE,
            f"durable receipt sequence {sequence} exceeds the bounded limit "
            f"{STORE_MAX_SEQUENCE}; start a new build number instead of appending forever")
    require(bool(reason) and len(reason) <= 120, "durable receipt reason is missing or too long")
    previous_commit = expected["commit"] if expected else ""
    previous_hash = expected["message_sha256"] if expected else ""
    envelope = {
        "schema": STORE_SCHEMA, "kind": STORE_KIND, "sequence": sequence,
        "identity": identity, "identity_sha256": identity_sha256(identity),
        "previous_commit": previous_commit, "previous_message_sha256": previous_hash,
        "recorded_at": utcnow(), "reason": reason, "receipt": new_document,
    }
    message = json.dumps(envelope, sort_keys=True, separators=(",", ":"), ensure_ascii=True)
    message_hash = _store_message_digest(message)
    receipt_text = json.dumps(new_document, sort_keys=True, separators=(",", ":"),
                              ensure_ascii=True)
    env = _store_environment()
    blob = _gh_json(["api", "--method", "POST", f"repos/{repo}/git/blobs"],
                    {"content": receipt_text, "encoding": "utf-8"}, env=env)
    blob_sha = blob.get("sha") if isinstance(blob, dict) else None
    require(isinstance(blob_sha, str) and re.fullmatch(r"[0-9a-f]{40}", blob_sha),
            "GitHub did not return a receipt blob id")
    tree = _gh_json(["api", "--method", "POST", f"repos/{repo}/git/trees"], {
        "tree": [{"path": "receipt.json", "mode": "100644", "type": "blob", "sha": blob_sha}],
    }, env=env)
    tree_sha = tree.get("sha") if isinstance(tree, dict) else None
    require(isinstance(tree_sha, str) and re.fullmatch(r"[0-9a-f]{40}", tree_sha),
            "GitHub did not return a receipt tree id")
    commit_payload = {"message": message, "tree": tree_sha}
    if previous_commit:
        commit_payload["parents"] = [previous_commit]
    created = _gh_json(["api", "--method", "POST", f"repos/{repo}/git/commits"],
                       commit_payload, env=env)
    new_commit = created.get("sha") if isinstance(created, dict) else None
    require(isinstance(new_commit, str) and re.fullmatch(r"[0-9a-f]{40}", new_commit),
            "GitHub did not return a receipt commit id")
    if not _store_publish_commit(repo, identity, new_commit, expected):
        return None
    chain = load_durable_chain(repo, identity)
    found = [entry for entry in chain
             if entry["commit"] == new_commit and entry["sequence"] == sequence
             and entry["message_sha256"] == message_hash
             and entry["receipt"] == new_document]
    require(len(found) == 1,
            "durable receipt commit did not read back as the exact appended snapshot; refusing to "
            "treat the operation as recorded")
    found[0]["ref"] = store_ref(identity)
    return found[0]


def store_append(repo, document, *, expected_sequence, reason):
    """Append one snapshot with a single atomic CAS attempt.

    expected_sequence is the sequence the caller based its state on. A concurrent writer or lost
    race raises StoreConflict; retryable callers (prepare/finish/import-asc) use their own bounded
    re-read/re-decide loops around _store_try_append so they never overwrite the winner's state.
    """
    validate_receipt(document)
    identity = document["identity"]
    chain = load_durable_chain(repo, identity)
    current = chain[-1] if chain else None
    current_sequence = current["sequence"] if current else 0
    require(expected_sequence is not None and current_sequence == expected_sequence,
            f"durable receipt changed since prepare: based on sequence {expected_sequence}, "
            f"store has {current_sequence}; refusing to append a stale snapshot")
    latest = _store_try_append(repo, identity, current, document, reason)
    if latest is None:
        raise StoreConflict("durable receipt update lost an atomic fast-forward race; re-read and retry")
    return {"sequence": latest["sequence"], "commit": latest["commit"],
            "message_sha256": latest["message_sha256"], "ref": latest["ref"]}


def summary_text(document, decision=None):
    identity = document["identity"]
    lines = ["### TestFlight receipt", "",
             f"- source: `{identity['source']}`; version `{identity['version']}`; build "
             f"`{identity['build_number']}`; kernel `{identity['kernel_sha']}`",
             f"- receipt identity sha256 (ASC readback binding): `{identity_sha256(identity)}`"]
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


def _identity_from_args(args):
    return make_identity(args.repository, args.source, args.version, args.build_number,
                         args.kernel_sha, kernel_tag=args.kernel_tag,
                         apple_run_id=args.apple_run_id, apple_run_attempt=args.apple_run_attempt,
                         apple_client_sha=args.apple_client_sha, producer_ref=args.producer_ref)


def _add_missing_platforms(document, platforms):
    for platform in platforms:
        if platform not in document["platforms"]:
            document["platforms"][platform] = new_platform_entry("not-uploaded")
            _event(document, platform, "not-uploaded", "platform added while loading the receipt")


def fetch(args):
    identity = _identity_from_args(args)
    platforms = selected_platforms(args.platform)
    if args.source == "candidate":
        require(platforms == ["ios"], "the candidate TestFlight source is iOS-only")
    durable = load_durable_receipt(args.repository, identity)
    if durable is not None:
        document = durable["receipt"]
        receipt_source = "durable"
    else:
        prior = load_prior_receipt(args.repository, identity)
        if prior is None:
            document = new_receipt(identity, platforms)
            receipt_source = "new"
        else:
            document = prior
            receipt_source = "artifacts"
    _add_missing_platforms(document, platforms)
    save_receipt(args.out, document)
    decision = decide(document, platforms, args.mode)
    if (receipt_source == "artifacts" and args.mode == "upload"
            and decision["action"] == "skip"):
        # Legacy artifact-only state needs one migration run: the signing job's prepare will seed
        # the durable chain and then skip without signing. After that, artifacts can expire.
        decision["needs_signing"] = True
        decision["legacy_seed_required"] = True
    write_json(args.state_out, {"schema": 1, "kind": "testflight-receipt-decision",
                                "checked_at": utcnow(), "receipt_source": receipt_source,
                                "durable_sequence": durable["sequence"] if durable else 0,
                                "receipt": document, "decision": decision})
    print(summary_text(document, decision))
    _write_github_output(None, decision, args.github_output)
    if args.mode == "upload" and decision["action"] == "blocked":
        print("FAIL: an earlier upload for this exact build has an unresolved state "
              f"({', '.join(decision['blocked'])}); refusing to sign or upload again. Read App Store "
              "Connect and either import its evidence or pass a new build number.", file=sys.stderr)
        return 3
    return 0


def prepare(args):
    """Atomic durable decision + persisted pre-upload intent.

    Each attempt re-reads the single build ledger, derives a decision, and (for sign) builds the
    intent snapshot on top of that exact head. _store_try_append advances the ref only by
    fast-forward CAS; when another executor won the race this loop starts again from the new head.
    A concurrent prepare therefore yields at most one `sign` intent: the loser re-reads the winner's
    `uploading` state and returns 3 (blocked), never a second parallel upload. If a writer failed
    before its CAS became visible there is no claim/lock left behind, so the next executor proceeds.
    """
    identity = _identity_from_args(args)
    platforms = selected_platforms(args.platform)
    if args.source == "candidate":
        require(platforms == ["ios"], "the candidate TestFlight source is iOS-only")
    pre = _auth_summary(Path(args.auth_dir) / "pre")
    require(pre.get("state") == "passed",
            "pre-upload authorization proof is missing or did not pass; refusing to write a durable intent")
    require(pre.get("candidate_sha") == identity["kernel_sha"]
            and pre.get("version") == identity["version"],
            "pre-upload authorization proof does not match this exact receipt identity")
    source_sha = identity["kernel_sha"]
    pre = dict(pre, state="passed", candidate_sha=source_sha, version=identity["version"])
    for _attempt in range(MAX_STORE_ATTEMPTS):
        chain = load_durable_chain(args.repository, identity)
        durable = chain[-1] if chain else None
        if durable is not None:
            document = copy.deepcopy(durable["receipt"])
            receipt_source = "durable"
        else:
            legacy = load_prior_receipt(args.repository, identity)
            if legacy is not None:
                document = copy.deepcopy(legacy)
                receipt_source = "artifacts"
            else:
                document = new_receipt(identity, platforms)
                receipt_source = "new"
        validate_receipt(document, identity)
        _add_missing_platforms(document, platforms)
        document.setdefault("authorization", {})["pre"] = dict(pre)
        decision = decide(document, platforms, "upload")
        base_sequence = durable["sequence"] if durable else 0
        state = {"schema": 1, "kind": "testflight-receipt-prepare", "checked_at": utcnow(),
                 "receipt_source": receipt_source, "base_sequence": base_sequence,
                 "decision": decision}
        print(summary_text(document, decision))
        if decision["action"] == "blocked":
            save_receipt(args.receipt, document)
            state["action"] = "blocked"
            write_json(args.state_out, state)
            print("FAIL: durable receipt has an unresolved upload for this exact build; refusing to "
                  "sign or upload again. Use a real App Store Connect readback or a new build number.",
                  file=sys.stderr)
            return 3
        if decision["action"] == "skip":
            save_receipt(args.receipt, document)
            if args.base_out:
                write_json(args.base_out, document)
            if receipt_source == "artifacts":
                # Seed from a legacy artifact receipt, but only via the same atomic ref CAS. If a
                # concurrent writer (another seed, or a real intent) wins, re-read and decide again.
                seeded = _store_try_append(args.repository, identity, None, document,
                                           "import legacy artifact receipt")
                if seeded is None:
                    continue
                state.update({"durable_sequence": seeded["sequence"],
                              "durable_commit": seeded["commit"],
                              "durable_message_sha256": seeded["message_sha256"],
                              "durable_ref": store_ref(identity)})
                print(f"durable receipt seeded from artifacts: sequence {seeded['sequence']}")
            state["action"] = "skip"
            write_json(args.state_out, state)
            return 0
        record_intent(document, platforms, args.workflow_run or "", args.attempt or "")
        document["intent_token"] = uuid.uuid4().hex
        # Freeze every local field (notably updated_at) BEFORE the snapshot is committed. Saving
        # after the append would bump updated_at again and make the intent file differ from the
        # durable receipt across a clock-second boundary, which finish correctly rejects.
        save_receipt(args.receipt, document)
        if args.base_out:
            write_json(args.base_out, document)
        appended = _store_try_append(args.repository, identity, durable, document,
                                     "pre-upload intent")
        if appended is None:
            # Another executor moved the ledger while this attempt was building. Re-read and
            # re-decide: an intent written by someone else is `uploading` and will now block us.
            continue
        state.update({"action": "sign", "durable_sequence": appended["sequence"],
                      "durable_commit": appended["commit"],
                      "durable_message_sha256": appended["message_sha256"],
                      "durable_ref": store_ref(identity)})
        write_json(args.state_out, state)
        print(f"durable receipt intent persisted: sequence {appended['sequence']} "
              f"({store_ref(identity)})")
        return 0
    raise ReceiptError("could not atomically append the durable receipt intent after "
                       f"{MAX_STORE_ATTEMPTS} attempts; re-read/re-evaluate before retrying")


def ensure(args):
    identity = _identity_from_args(args)
    document = ensure_receipt(args.receipt, identity, selected_platforms(args.platforms),
                              args.workflow_run, args.attempt)
    print(f"receipt: {args.receipt} ({identity['source']} v{identity['version']} "
          f"build {identity['build_number']}, kernel {identity['kernel_sha']})")
    return 0


def intent(args):
    document = load_receipt(args.receipt)
    platforms = selected_platforms(args.platform)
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
    print(action_for(document, args.platform, prepared=args.prepared))
    return 0


def _import_identity(args):
    """Import accepts either --receipt (identity read from it) or the complete identity arguments."""
    identity_cli = any([getattr(args, "source", None), getattr(args, "version", None),
                        getattr(args, "build_number", None), getattr(args, "kernel_sha", None),
                        getattr(args, "repository", None)])
    if getattr(args, "receipt", "") and not identity_cli:
        local = load_receipt(args.receipt)
        return local["identity"], local
    require(identity_cli, "import-asc needs either --receipt or the complete identity arguments "
                          "(--repo --source --version --build-number --kernel-sha ...)")
    identity = _identity_from_args(args)
    local = load_receipt(args.receipt, identity) if getattr(args, "receipt", "") else None
    return identity, local


def import_asc(args):
    """Import a verified App Store Connect readback into the SAME durable ledger.

    The readback must be bound to the exact durable identity (repository/source/version/build and
    identity_sha256) and the durable head must carry a passed, identity-matched pre-upload
    authorization and a platform that was actually attempted/uploaded. The new snapshot is appended
    with the same fast-forward CAS / retry loop as prepare/finish; concurrent idempotent imports
    coalesce, an older or mismatched readback is refused, and the next prepare/fetch in any other
    environment reads processed/internal-testing from the durable ledger.
    """
    identity, _local = _import_identity(args)
    repo = identity["repository"]
    raw = Path(args.evidence).read_bytes()
    try:
        evidence = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as error:
        raise ReceiptError(f"ASC readback is not JSON: {error}") from error
    validated = validate_asc_readback(evidence, identity)
    digest = hashlib.sha256(raw).hexdigest()
    platform = validated["platform"]
    for _attempt in range(MAX_STORE_ATTEMPTS):
        durable = load_durable_receipt(repo, identity)
        require(durable is not None,
                "no durable receipt exists for this identity; ASC state cannot be imported before "
                "a durable upload record exists")
        latest = durable["receipt"]
        pre = (latest.get("authorization") or {}).get("pre") or {}
        require(pre.get("state") == "passed"
                and pre.get("candidate_sha") == identity["kernel_sha"]
                and pre.get("version") == identity["version"],
                "durable receipt has no passed, identity-matched pre-upload authorization; "
                "refusing an ASC state import")
        entry = (latest.get("platforms") or {}).get(platform)
        require(entry is not None, f"durable receipt has no state for {platform}")
        require(entry.get("state") != "not-uploaded",
                "durable receipt says this platform was never uploaded/authorized; refusing an "
                "ASC state import")
        existing = entry.get("asc") or {}
        if (existing.get("evidence_sha256") == digest
                and existing.get("checked_at") == validated["checked_at"]
                and entry.get("state") == validated["state"]):
            if getattr(args, "receipt", ""):
                write_json(args.receipt, latest)
            print(summary_text(latest))
            print(f"ASC readback already recorded in durable receipt at sequence {durable['sequence']}")
            return 0
        candidate = copy.deepcopy(latest)
        applied = import_asc_readback(candidate, evidence, raw)
        appended = _store_try_append(repo, identity, durable, candidate,
                                     f"ASC readback: {platform} {applied['state']}")
        if appended is None:
            # Another import/finish moved the ledger; re-read/re-validate against the new head.
            continue
        if getattr(args, "receipt", ""):
            validate_receipt(candidate)
            write_json(args.receipt, candidate)
        print(summary_text(candidate))
        print(f"ASC readback imported to durable receipt: sequence {appended['sequence']} "
              f"({store_ref(identity)})")
        return 0
    raise ReceiptError("could not atomically append the ASC readback after "
                       f"{MAX_STORE_ATTEMPTS} attempts; re-read/re-evaluate before retrying")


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


def _apply_finalization(document, platforms, workflow_run, attempt, sign_outcome, auth_dir):
    pre = _auth_summary(Path(auth_dir) / "pre")
    post = _auth_summary(Path(auth_dir) / "post")
    document["authorization"] = {"pre": pre, "post": post}
    problems = []
    if pre.get("state") != "passed":
        problems.append("pre-upload authorization did not pass")
    if sign_outcome == "success":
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
                       f"upload step ended with outcome {sign_outcome} before recording a result")
    document["last_run"] = {"workflow_run": workflow_run,
                            "workflow_run_attempt": attempt,
                            "sign_outcome": sign_outcome,
                            "finalized_at": utcnow()}
    document["sign_outcome"] = sign_outcome
    return problems


def _write_proof(out, document, auth_dir, workflow_run, attempt, sign_outcome):
    out = Path(out)
    out.mkdir(parents=True, exist_ok=True)
    write_json(out / "receipt.json", document)
    # Retain the evidence that justified the authorization, not just a boolean.
    for stage in ("pre", "post"):
        source = Path(auth_dir) / stage
        for filename in ("authorization.json", "evidence-state.json", "candidate-evidence.json"):
            candidate = source / filename
            if candidate.is_file():
                destination = out / f"{stage}-{filename}"
                destination.write_bytes(candidate.read_bytes())
    if workflow_run:
        write_json(out / "run.json", {"workflow_run": workflow_run,
                                      "workflow_run_attempt": attempt,
                                      "sign_outcome": sign_outcome})


def finalize(args):
    document = load_receipt(args.receipt)
    platforms = selected_platforms(args.platforms)
    identity = document["identity"]
    if identity["version"] != args.version or identity["build_number"] != args.build_number:
        raise ReceiptError("receipt identity does not match the finalizing version/build")
    problems = _apply_finalization(document, platforms, args.workflow_run, args.attempt,
                                   args.sign_outcome, args.auth_dir)
    save_receipt(args.receipt, document)
    _write_proof(args.out, document, args.auth_dir, args.workflow_run, args.attempt,
                 args.sign_outcome)
    print(summary_text(document))
    if problems:
        for problem in problems:
            print(f"FAIL: {problem}", file=sys.stderr)
        return 4
    return 0


def _same_recorded_outcome(latest, proposed, platforms):
    """Whether a concurrent finish already recorded exactly this upload outcome."""
    if latest.get("intent_token") != proposed.get("intent_token"):
        return False
    if latest.get("sign_outcome") != proposed.get("sign_outcome"):
        return False
    for platform in platforms:
        if (((latest.get("platforms") or {}).get(platform) or {}).get("state")
                != ((proposed.get("platforms") or {}).get(platform) or {}).get("state")):
            return False
    for stage in ("pre", "post"):
        a = (latest.get("authorization") or {}).get(stage) or {}
        b = (proposed.get("authorization") or {}).get(stage) or {}
        if (a.get("state"), a.get("candidate_sha"), a.get("version")) != (
                b.get("state"), b.get("candidate_sha"), b.get("version")):
            return False
    return True


def finish(args):
    """Record the upload outcome with an atomic fast-forward append.

    The durable head must still be the exact prepared intent snapshot. A retry loop re-reads after
    a CAS conflict: if a concurrent executor already appended the same outcome (same intent token,
    sign outcome, platform states and authorization states) this is an idempotent success with no
    duplicate commit; any other advance (ASC import, different outcome, new intent) is a hard
    conflict and is never overwritten. A failed upload still records its truthful per-platform
    result. If the final append cannot be verified, the durable intent stays unresolved and a
    retry fails closed.
    """
    identity = _identity_from_args(args)
    platforms = selected_platforms(args.platform)
    if args.source == "candidate":
        require(platforms == ["ios"], "the candidate TestFlight source is iOS-only")
    local = load_receipt(args.receipt, identity)
    base = load_receipt(args.base_receipt, identity)
    for _attempt in range(MAX_STORE_ATTEMPTS):
        durable = load_durable_receipt(args.repository, identity)
        require(durable is not None,
                "durable receipt is missing after the prepared upload intent; refusing to record an "
                "upload outcome without durable recovery state")
        proposed = copy.deepcopy(local)
        problems = _apply_finalization(proposed, platforms, args.workflow_run or "",
                                       args.attempt or "", args.sign_outcome, args.auth_dir)
        pre = (proposed.get("authorization") or {}).get("pre") or {}
        if (pre.get("state") != "passed"
                or pre.get("candidate_sha") != identity["kernel_sha"]
                or pre.get("version") != identity["version"]):
            raise ReceiptError("refusing to persist a final receipt without a passed, identity-"
                               "matched pre-upload authorization; the durable intent remains unresolved")
        if durable["receipt"] != base:
            if _same_recorded_outcome(durable["receipt"], proposed, platforms):
                validate_receipt(durable["receipt"], identity)
                write_json(args.receipt, durable["receipt"])
                if args.out:
                    _write_proof(args.out, durable["receipt"], args.auth_dir,
                                 args.workflow_run or "", args.attempt or "", args.sign_outcome)
                print(summary_text(durable["receipt"]))
                print(f"durable receipt already records this outcome at sequence {durable['sequence']}")
                if problems:
                    for problem in problems:
                        print(f"FAIL: {problem}", file=sys.stderr)
                    return 4
                return 0
            raise ReceiptError(
                f"durable receipt changed since prepare (latest sequence {durable['sequence']} is not "
                "the prepared intent snapshot and not the same upload outcome); refusing to append "
                "a stale outcome")
        appended = _store_try_append(args.repository, identity, durable, proposed,
                                     f"upload result: {args.sign_outcome}")
        if appended is None:
            # Fast-forward CAS lost: re-read. The winner may be this same outcome (idempotent) or a
            # different state (hard conflict above).
            continue
        # Materialize the exact durable snapshot; do not call save_receipt() here because its
        # updated_at bump would make a local/durable comparison drift again.
        validate_receipt(proposed, identity)
        write_json(args.receipt, proposed)
        if args.out:
            _write_proof(args.out, proposed, args.auth_dir, args.workflow_run or "",
                         args.attempt or "", args.sign_outcome)
        print(summary_text(proposed))
        print(f"durable receipt outcome persisted: sequence {appended['sequence']} "
              f"({store_ref(identity)})")
        if problems:
            for problem in problems:
                print(f"FAIL: {problem}", file=sys.stderr)
            return 4
        return 0
    raise ReceiptError("could not atomically append the upload outcome after "
                       f"{MAX_STORE_ATTEMPTS} attempts; re-read/re-evaluate before retrying")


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

    p = sub.add_parser("prepare")
    add_identity_arguments(p, "--repo")
    p.add_argument("--receipt", required=True)
    p.add_argument("--base-out", default="")
    p.add_argument("--state-out", required=True)
    p.add_argument("--platform", choices=("both", "ios", "macos"), required=True)
    p.add_argument("--workflow-run", default="")
    p.add_argument("--attempt", default="")
    p.add_argument("--auth-dir", required=True)
    p.set_defaults(func=prepare)

    p = sub.add_parser("finish")
    add_identity_arguments(p, "--repo")
    p.add_argument("--receipt", required=True)
    p.add_argument("--base-receipt", required=True)
    p.add_argument("--platform", choices=("both", "ios", "macos"), required=True)
    p.add_argument("--sign-outcome", choices=("success", "failure"), required=True)
    p.add_argument("--auth-dir", required=True)
    p.add_argument("--workflow-run", default="")
    p.add_argument("--attempt", default="")
    p.add_argument("--out", default="")
    p.set_defaults(func=finish)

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
    p.add_argument("--prepared", action="store_true")
    p.set_defaults(func=action)

    p = sub.add_parser("import-asc")
    p.add_argument("--evidence", required=True)
    p.add_argument("--receipt", default="")
    p.add_argument("--repo", dest="repository", default="")
    p.add_argument("--source", choices=("release", "candidate"), default=None)
    p.add_argument("--version", default="")
    p.add_argument("--build-number", default="")
    p.add_argument("--kernel-sha", default="")
    p.add_argument("--kernel-tag", default="")
    p.add_argument("--apple-run-id", default=None)
    p.add_argument("--apple-run-attempt", default=None)
    p.add_argument("--apple-client-sha", default="")
    p.add_argument("--producer-ref", default="")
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
