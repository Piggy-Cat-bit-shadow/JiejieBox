#!/usr/bin/env python3
"""Deterministic P -> C -> B export for the Android libbox binding.

The Android release chain has three distinct commits and E06's job is to let one command
advance them from the ACTUAL producer materials instead of hand-editing four JSON/properties
files:

    P  the kernel commit the ARM64 and x86_64 producer runs built (may be different commits
       when a bookkeeping commit separates the two runs; what must agree is their build inputs)
    C  the clients/android commit whose libbox.lock.properties records P
    B  the kernel commit whose clients/android gitlink, release/source-lock.json and
       release/android-libbox-binding.json name C and P

P == B is never required: a rebuild at P is consumed by a later candidate B whose tree hashes
to the same AAR build inputs. What is required is that the producer's own tree inputs and the
candidate tree's inputs agree, that the downloaded payload bytes hash to the producer records,
and that every identity (commit, run, attempt, version, artifact, ABI, profile) is consistent.

What this command reads (all read-only until --write):

    --arm64-bundle DIR   a `gh run download <arm64 run> --dir DIR` directory:
                         android-core-arm64-records-<P>/android-libbox-manifest.json,
                         .../libbox.provenance, .../SHA256SUMS.txt,
                         android-core-arm64-<P>/libbox.aar,
                         android-core-arm64-legacy-<P>/libbox-legacy.aar
    --x86-bundle DIR     the matching x86_64 download:
                         android-core-x86_64-records-<Px>/BUILD-RECORD.txt,
                         .../libbox.provenance, .../SHA256SUMS.txt,
                         android-core-x86_64-<Px>/libbox.aar + libbox-legacy.aar
    --arm64-receipt FILE / --x86-receipt FILE (repeatable)
                         GitHub evidence for the producer run, either
                         `gh run view <id> --json ...` or the raw REST run object, plus
                         `gh api repos/<owner>/<repo>/actions/runs/<id>/artifacts` (artifact
                         ids, names, size, digest, expiry, workflow_run). Both the run and the
                         artifacts list must be supplied for each ABI before --write.
    --artifact-zip-dir DIR
                         the actual downloaded artifact zips, named <artifact-name>.zip
                         (from `gh api repos/.../actions/artifacts/<id>/zip`). With
                         --fetch-evidence the zips are downloaded into this directory (or a
                         temporary directory when omitted) and verified.
    --fetch-evidence     read both producer runs' GitHub run + artifacts API objects with
                         the authenticated `gh api` at bind time (read-only) and download
                         every artifact zip; the normal evidence path for --write.

Trusted production evidence is a HARD requirement for --write: for both ARM64 and x86_64 the
run receipt AND artifacts list must verify against the GitHub API fields - run id, attempt,
head SHA, workflow path, status=completed, conclusion=success, and every expected artifact
by name with a positive integer id, expired=false, a future expires_at, size_in_bytes,
digest (sha256:<hex>) and a workflow_run naming the same run/head SHA - AND the actual
artifact zip bytes must be supplied. Each zip's sha256 must equal the API digest and its
uncompressed members (safe: no traversal/absolute/backslash paths, links, other file types,
encryption, duplicates, extra or missing members; never extracted to disk) must be exactly
the local extracted bundle's files: every manifest/provenance/BUILD-RECORD/SHA256SUMS/AAR
byte must equal the zip member bytes. That is what ties the local materials to the specific
GitHub artifact identity, not merely to a digest shape or internal consistency.
Any inconsistency, failed/in-progress run, expired artifact, missing/wrong artifact,
missing/mismatched zip or missing ABI blocks the write before clients/android or the root
is touched (everything is checked before the client lock commit C). A missing receipt or
zip is NOT "ok": a preview without complete verified evidence is `unverified-preview`
(`preview_only=true`, `write_allowed=false`, exit 1) and --write without it is `rejected`.

The bundle layout is not cosmetic: the artifact name (which is how the binding workflow
downloads the bytes again) is the parent directory name and has to be
`android-core-arm64-<sha>` etc. Copying an AAR into a different directory makes that
identity unrecoverable and is rejected; re-download with `gh run download` instead.

What --write does, in this order:

    1. validates the producer materials, the trusted production evidence for BOTH ABIs and
       the current binding/consumer chain;
    2. writes clients/android/libbox.lock.properties (12 fields: six primary + six X8664),
       preserving the file's comments, and commits it in clients/android -> C;
    3. updates release/android-libbox-binding.json (producer, additional_producers[0],
       consumer.commit/lock_sha256, build_inputs + additional build_inputs), the root
       `clients/android` gitlink and release/source-lock.json, then commits them -> B;
    4. reads every written object back from Git and runs the strict static/full verification.

C is committed before B is created. Nothing is pushed: push the client commit C before the
root commit B or the root's gitlink will name a commit the client remote does not have.

Idempotent and resumable by construction: there is no side journal. Re-running recomputes
the desired bytes from the committed base binding plus the producer materials; a phase that
already landed (C exists with the target lock, B exists with the target binding/gitlink)
is detected from Git and reused. A half-written binding or source-lock in the worktree is
ignored (the committed HEAD copy is the base) and overwritten; if the client commit already
exists but the root commit does not, the next run reuses C and only creates B. The result
reports what each repository now contains (`client.commit`, `root.commit`, `writes`).

selector_proof is NEVER written here. It is a separate audited claim (schema 2): the binding
workflow runs both real `covers --require-native --require-embed` checks, emits
`selector-proof.json` with a `SELECTOR_PROOF_V2=<digest>` job-log marker, and
`record-coverage --proof ... --fetch-evidence` adopts it only after the GitHub run,
attempt, job, covers step and log marker verify. bind leaves a recorded proof byte-for-byte
untouched. If the source/selector/verifier identity or the candidate/binding identity moved,
the proof is reported stale/unverified and the next action is to use the proof the workflow
emits (the binding workflow falls back to the full graph in that case). It is no more
forgeable than any other reviewed field of the binding: the proof is keyed to the
tree/verifier/binding identity and to a GitHub run step's log, and a false proof written by
hand is a dishonest commit that a reviewer has to catch, not something this command can
bless. bind refuses to advance when a locally valid proof's profile tags contradict the
producer's own recorded build tags.
"""

import copy
import datetime
import hashlib
import io
import json
import os
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import zipfile

PRIMARY_ABI = "android/arm64"
ADDITIONAL_ABI = "android/x86_64"
ADDITIONAL_PLATFORM = "android/amd64"

SHA_RE = re.compile(r"^[0-9a-f]{40}$")
DIGEST_RE = re.compile(r"^[0-9a-f]{64}$")
VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")

# Lock keys in the order the client lock has always been written. The first six belong to
# the primary Android core; the X8664 six are the extra ABI's own independent identity.
PRIMARY_LOCK_KEYS = ("coreCommit", "coreVersion", "coreRunId", "coreRunAttempt",
                     "libboxSha256", "libboxLegacySha256")
X86_LOCK_KEYS = ("coreCommitX8664", "coreVersionX8664", "coreRunIdX8664",
                 "coreRunAttemptX8664", "libboxX8664Sha256", "libboxLegacyX8664Sha256")
LOCK_KEY_ORDER = PRIMARY_LOCK_KEYS + X86_LOCK_KEYS

# The canonical mapping of an additional producer's identity into the client lock. `bind`
# only supports the reviewed dual-ABI shape (arm64 primary + one x86_64 additional).
X86_LOCK_KEY_MAP = {
    "coreCommit": "coreCommitX8664",
    "coreRunId": "coreRunIdX8664",
    "coreRunAttempt": "coreRunAttemptX8664",
    "main": "libboxX8664Sha256",
    "legacy": "libboxLegacyX8664Sha256",
}

DEFAULT_SELECTION = (
    "The pinned release/JIEJIE_VERSION is included: the embedded version is a build input, "
    "not a display hint. Everything else follows the fail-closed selection."
)

FRESH_LOCK_HEADER = [
    "# The kernel this client packages - generated by scripts/ci/android-libbox-binding.py bind.",
    "# Source of truth: release/android-libbox-binding.json. android/arm64 is the primary",
    "# producer; android/x86_64 is additional_producers[0] and has its own run and digests.",
]

DEFAULT_CLIENT_MESSAGE = "chore(android): pin libbox {version} producer {commit}"
DEFAULT_ROOT_MESSAGE = "chore(release): bind Android libbox {version} producer {commit}"

MAX_ZIP_MEMBERS = 4096
MAX_ZIP_TOTAL_BYTES = 4 * 1024 * 1024 * 1024  # 4 GiB safety ceiling for one artifact


class BindError(Exception):
    """A refusal with structure the CLI can print as a report."""

    def __init__(self, problems, status="rejected", next_steps=None):
        if isinstance(problems, str):
            problems = [problems]
        super().__init__("; ".join(problems))
        self.problems = list(problems)
        self.status = status
        self.next = list(next_steps or [])


# ---------------------------------------------------------------------------
# small helpers
# ---------------------------------------------------------------------------


def _git_bytes(authority, root, *args):
    result = subprocess.run(["git", "-C", root] + list(args), capture_output=True)
    if result.returncode != 0:
        raise authority.Failure(
            "git %s failed in %s: %s"
            % (" ".join(args), root, result.stderr.decode("utf-8", "replace").strip())
        )
    return result.stdout


def _git_returncode(root, *args):
    return subprocess.run(["git", "-C", root] + list(args), capture_output=True)


def _is_hex40(value):
    return bool(SHA_RE.match(str(value or "").lower()))


def _is_digest(value):
    return bool(DIGEST_RE.match(str(value or "").lower()))


def _sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def _sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _load_json(path, label, problems):
    try:
        with open(path, encoding="utf-8") as handle:
            document = json.load(handle)
    except (OSError, ValueError) as exc:
        problems.append("cannot read %s at %s: %s" % (label, path, exc))
        return None
    if not isinstance(document, dict):
        problems.append("%s at %s is not a JSON object" % (label, path))
        return None
    return document


def _properties_from_bytes(data, label, problems):
    """Parse key=value records (libbox.lock.properties, provenance, BUILD-RECORD.txt)."""
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError as exc:
        problems.append("%s is not UTF-8: %s" % (label, exc))
        return None
    values = {}
    duplicates = set()
    for line in text.splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#") or stripped.startswith("!"):
            continue
        if "=" not in stripped:
            continue
        key, _, value = stripped.partition("=")
        key = key.strip()
        if key in values:
            duplicates.add(key)
        values[key] = value.strip()
    for key in sorted(duplicates):
        problems.append("%s defines %r more than once; the value is ambiguous" % (label, key))
    return values


def _read_properties(path, label, problems):
    try:
        with open(path, "rb") as handle:
            data = handle.read()
    except OSError as exc:
        problems.append("cannot read %s at %s: %s" % (label, path, exc))
        return None
    return _properties_from_bytes(data, label, problems)


def _comma_tags(value):
    return [part.strip() for part in str(value or "").split(",") if part.strip()]


def _read_sums(path, label, problems):
    """Parse a sha256sum-style list into {basename: digest}."""
    try:
        with open(path, encoding="utf-8") as handle:
            lines = handle.read().splitlines()
    except OSError as exc:
        problems.append("cannot read %s at %s: %s" % (label, path, exc))
        return None
    entries = {}
    for line in lines:
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue
        parts = stripped.split()
        if len(parts) < 2 or not DIGEST_RE.match(parts[0].lower()):
            problems.append("%s has a line that is not a sha256sum line: %r" % (label, stripped[:120]))
            continue
        name = os.path.basename(parts[-1].lstrip("*"))
        digest = parts[0].lower()
        if name in entries and entries[name] != digest:
            # The producer's sums list names several files by basename only (two different
            # libbox.so paths, for example). Different paths may legitimately share a basename;
            # only the names the binding actually consumes are required to be unambiguous, and
            # a conflicting entry is made unusable so their check reports it.
            entries[name] = None
            continue
        if name in entries and entries[name] is None:
            continue
        entries[name] = digest
    return entries


def _resolve_file(path, problems, label):
    if not path:
        problems.append("%s was not supplied" % label)
        return None
    absolute = os.path.abspath(path)
    if not os.path.isfile(absolute):
        problems.append("%s is missing at %s" % (label, absolute))
        return None
    return absolute


def _artifact_dir_name(expected, path, label, problems):
    actual = os.path.basename(os.path.dirname(os.path.abspath(path)))
    if actual != expected:
        problems.append(
            "%s lives in directory %r, not the producer artifact %r; keep the "
            "`gh run download` layout instead of copying the file elsewhere"
            % (label, actual, expected)
        )
    return actual


def _parse_timestamp(value):
    text = str(value or "").strip()
    if not text:
        return None
    if text.endswith("Z"):
        text = text[:-1] + "+00:00"
    try:
        parsed = datetime.datetime.fromisoformat(text)
    except ValueError:
        return None
    if parsed.tzinfo is None:
        parsed = parsed.replace(tzinfo=datetime.timezone.utc)
    return parsed


def _producer_tree_digests(command, root, commit, producer_ndk, client_tree):
    """Recompute a historical producer's source/full digests with ITS recorded NDK.

    The revised E05 authority takes an explicit `ndk_version` for historical commits (the current
    consumer's NDK must never be used for them). Older bases only have the `client_tree` form; in
    that case the caller's validation that the producer NDK equals the current client pin makes
    the two equivalent.
    """
    import inspect
    source_digest, _ = command.input_digest(root, commit)
    try:
        parameters = inspect.signature(command.input_digest).parameters
    except (TypeError, ValueError):
        parameters = {}
    if "ndk_version" in parameters:
        full_digest, _ = command.input_digest(root, commit, ndk_version=producer_ndk)
    else:
        full_digest, _ = command.input_digest(root, commit, client_tree)
    return source_digest, full_digest


# ---------------------------------------------------------------------------
# producer run receipts (optional but they are the only independent evidence of
# run attempt / head SHA / artifact expiry)
# ---------------------------------------------------------------------------


def inspect_receipts(receipts, label, run_id, run_attempt, commit, workflow_path,
                     artifact_names, now=None, repository=None):
    """Validate GitHub run/artifacts receipts and report whether the evidence is complete.

    Both raw GitHub REST shapes and `gh run view --json` shapes are understood; a receipt
    entry may be a path to a JSON file (or an already-parsed JSON object), and a document
    may be a wrapper {"run": {...}, "artifacts": [...]}. Returns (problems, evidence).
    `evidence["complete"]` is true only when a run object AND an artifacts list were
    supplied for this ABI, every expected artifact is present exactly once with a valid
    GitHub identity, and nothing about the receipts is inconsistent.
    """
    problems = []
    evidence = {"has_run": False, "has_artifacts": False, "run": None, "artifacts": {},
                "missing_artifacts": list(artifact_names), "complete": False}
    if not receipts:
        return problems, evidence
    run_fields = {}
    artifacts = []
    saw_artifacts_list = False
    for entry in receipts:
        if isinstance(entry, dict):
            document = entry
        else:
            document = _load_json(entry, "the %s producer receipt" % label, problems)
        if document is None:
            continue
        if isinstance(document.get("run"), dict):
            run_fields.update(document["run"])
        if isinstance(document.get("artifacts"), list):
            artifacts.extend(document["artifacts"])
            saw_artifacts_list = True
        # A raw Actions run object / `gh run view --json` object lives at the top level.
        run_keys = ("databaseId", "headSha", "attempt", "workflowPath", "run_attempt",
                    "head_sha", "workflow_id", "artifacts_url", "id")
        recognized = isinstance(document.get("run"), dict) or isinstance(document.get("artifacts"), list)
        if any(key in document for key in run_keys):
            run_fields.update(document)
            recognized = True
        if not recognized:
            problems.append("%s: a receipt is neither a GitHub run object nor an artifacts list"
                            % label)
    if not run_fields and not saw_artifacts_list:
        problems.append("%s: the receipt names neither a GitHub run nor an artifacts list" % label)
        return problems, evidence
    moment = now or datetime.datetime.now(datetime.timezone.utc)

    if run_fields:
        evidence["has_run"] = True
        has_database_id = "databaseId" in run_fields
        receipt_run_id = run_fields.get("databaseId", run_fields.get("id"))
        if receipt_run_id is None:
            problems.append("%s: the run receipt has no id/databaseId" % label)
        elif str(receipt_run_id) != str(run_id):
            problems.append("%s: the producer record names run %s but the run receipt names run %s"
                            % (label, run_id, receipt_run_id))
        receipt_attempt = run_fields.get("attempt", run_fields.get("run_attempt"))
        if receipt_attempt is None:
            problems.append("%s: the run receipt has no run attempt" % label)
        elif str(receipt_attempt) != str(run_attempt):
            problems.append("%s: the producer record says run_attempt %s but the run receipt says attempt %s"
                            % (label, run_attempt, receipt_attempt))
        receipt_sha = run_fields.get("headSha", run_fields.get("head_sha"))
        if receipt_sha is None:
            problems.append("%s: the run receipt has no head SHA" % label)
        elif str(receipt_sha).lower() != str(commit).lower():
            problems.append("%s: the producer record names commit %s but the run receipt says head SHA %s"
                            % (label, commit, receipt_sha))
        receipt_workflow = run_fields.get("workflowPath", run_fields.get("path"))
        if receipt_workflow is None:
            problems.append("%s: the run receipt names no workflow" % label)
        else:
            cleaned = str(receipt_workflow).split("@", 1)[0]
            if not cleaned.endswith(workflow_path):
                problems.append("%s: the run receipt names workflow %r, not %s"
                                % (label, receipt_workflow, workflow_path))
        status = run_fields.get("status")
        if status is None:
            problems.append("%s: the run receipt has no status" % label)
        elif str(status).lower() != "completed":
            problems.append("%s: the producer run receipt says status %r, not completed" % (label, status))
        conclusion = run_fields.get("conclusion")
        if conclusion is None:
            problems.append("%s: the run receipt has no conclusion" % label)
        elif str(conclusion).lower() != "success":
            problems.append("%s: the producer run receipt says conclusion %r, not success"
                            % (label, conclusion))
        for repo_key in ("repository", "head_repository"):
            repo_info = run_fields.get(repo_key)
            if isinstance(repo_info, dict) and repository and repo_info.get("full_name") \
                    and str(repo_info.get("full_name")).lower() != str(repository).lower():
                problems.append("%s: the run receipt %s is %r, not %r"
                                % (label, repo_key, repo_info.get("full_name"), repository))
        evidence["run"] = {
            "run_id": str(receipt_run_id), "run_attempt": str(receipt_attempt),
            "head_sha": str(receipt_sha).lower() if receipt_sha is not None else None,
            "workflow": str(receipt_workflow) if receipt_workflow is not None else None,
            "status": status, "conclusion": conclusion,
            "shape": "gh-run-view" if has_database_id else "github-rest-run",
        }

    if saw_artifacts_list:
        evidence["has_artifacts"] = True
        by_name = {}
        for artifact in artifacts:
            if not isinstance(artifact, dict) or not artifact.get("name"):
                problems.append("%s: the artifacts receipt carries an entry without a name" % label)
                continue
            by_name.setdefault(str(artifact["name"]), []).append(artifact)
        seen_ids = set()
        for name in artifact_names:
            matches = by_name.get(name) or []
            if not matches:
                problems.append("%s: the run's artifacts do not include %s (missing or expired)"
                                % (label, name))
                continue
            if len(matches) > 1:
                problems.append("%s: the run lists artifact %s %d times; artifact identity is ambiguous"
                                % (label, name, len(matches)))
                continue
            artifact = matches[0]
            artifact_problems = []
            artifact_id = artifact.get("id")
            id_ok = isinstance(artifact_id, int) and not isinstance(artifact_id, bool) and artifact_id > 0
            if not id_ok:
                artifact_problems.append("%s: artifact %s has no positive integer id: %r"
                                         % (label, name, artifact_id))
            if artifact.get("expired") is not False:
                artifact_problems.append("%s: artifact %s says expired=%r; an expired artifact cannot be bound"
                                         % (label, name, artifact.get("expired")))
            expires_raw = artifact.get("expires_at")
            expires_at = _parse_timestamp(expires_raw)
            if expires_at is None:
                artifact_problems.append("%s: artifact %s has no parseable expires_at: %r"
                                         % (label, name, expires_raw))
            elif moment > expires_at:
                artifact_problems.append("%s: artifact %s expired at %s" % (label, name, expires_raw))
            size = artifact.get("size_in_bytes")
            if not isinstance(size, int) or isinstance(size, bool) or size <= 0:
                artifact_problems.append("%s: artifact %s has no positive integer size_in_bytes: %r"
                                         % (label, name, size))
            digest = artifact.get("digest")
            if digest is None:
                artifact_problems.append("%s: artifact %s has no digest; its zip content cannot be bound"
                                         % (label, name))
            elif not re.fullmatch(r"sha256:[0-9a-f]{64}", str(digest).lower()):
                artifact_problems.append("%s: artifact %s has a malformed digest: %r"
                                         % (label, name, digest))
            workflow_run = artifact.get("workflow_run")
            if not isinstance(workflow_run, dict):
                artifact_problems.append("%s: artifact %s carries no workflow_run identity" % (label, name))
            else:
                if str(workflow_run.get("id")) != str(run_id):
                    artifact_problems.append("%s: artifact %s belongs to run %s, not %s"
                                             % (label, name, workflow_run.get("id"), run_id))
                if str(workflow_run.get("head_sha", "")).lower() != str(commit).lower():
                    artifact_problems.append("%s: artifact %s was built at %s, not %s"
                                             % (label, name, workflow_run.get("head_sha"), commit))
            if id_ok:
                if artifact_id in seen_ids:
                    artifact_problems.append("%s: artifact id %s is reused by more than one artifact"
                                             % (label, artifact_id))
                seen_ids.add(artifact_id)
                url = str(artifact.get("url") or "")
                archive = str(artifact.get("archive_download_url") or "")
                if url and ("/actions/artifacts/%s" % artifact_id) not in url:
                    artifact_problems.append("%s: artifact %s url does not name its id %s"
                                             % (label, name, artifact_id))
                if archive and ("/actions/artifacts/%s/zip" % artifact_id) not in archive:
                    artifact_problems.append("%s: artifact %s archive_download_url does not name its id %s"
                                             % (label, name, artifact_id))
            problems.extend(artifact_problems)
            if not artifact_problems:
                evidence["artifacts"][name] = {
                    "id": artifact_id, "name": name, "expired": False,
                    "expires_at": expires_raw, "size_in_bytes": size,
                    "digest": digest, "workflow_run_id": workflow_run.get("id"),
                    "head_sha": str(workflow_run.get("head_sha", "")).lower(),
                }
        evidence["missing_artifacts"] = [name for name in artifact_names
                                         if name not in evidence["artifacts"]]

    evidence["complete"] = bool(
        evidence["has_run"] and evidence["has_artifacts"]
        and not evidence["missing_artifacts"] and not problems
    )
    return problems, evidence


def _artifact_dir_files(directory):
    """List the regular files of a local `gh run download` artifact directory.

    Returns ({relative posix path: absolute path}, problems). Symlinks, non-regular files
    and duplicate relative paths make the local bundle unacceptable.
    """
    problems = []
    files = {}
    if not os.path.isdir(directory):
        return None, ["the artifact bundle directory is missing: %s" % directory]
    for dirpath, dirnames, filenames in os.walk(directory, followlinks=False):
        for dirname in list(dirnames):
            full_dir = os.path.join(dirpath, dirname)
            if os.path.islink(full_dir):
                problems.append("the artifact bundle %s contains a symlinked directory: %s"
                                % (directory, os.path.relpath(full_dir, directory)))
                dirnames.remove(dirname)
        for filename in filenames:
            full = os.path.join(dirpath, filename)
            rel = os.path.relpath(full, directory).replace(os.sep, "/")
            if os.path.islink(full):
                problems.append("the artifact bundle %s contains a symlink: %s" % (directory, rel))
                continue
            if not os.path.isfile(full):
                problems.append("the artifact bundle %s contains a non-regular file: %s"
                                % (directory, rel))
                continue
            if rel in files:
                problems.append("the artifact bundle %s has a duplicate path %s" % (directory, rel))
                continue
            files[rel] = full
    return files, problems


def _safe_zip_member(name):
    """Normalise a zip member path; None means unsafe (zip-slip, absolute, drive, backslash...)."""
    if not isinstance(name, str) or not name or "\x00" in name:
        return None
    if "\\" in name or name.startswith("/") or (len(name) >= 2 and name[1] == ":"):
        return None
    stripped = name[:-1] if name.endswith("/") else name
    parts = stripped.split("/")
    if not stripped or any(part in ("", ".", "..") for part in parts):
        return None
    return stripped


def _inspect_zip_against_files(zip_path, local_files, artifact_name):
    """Validate one artifact zip's member names/types and compare every member byte to the
    local extracted bundle.

    Never extracts to the filesystem. Rejects unsafe paths, encrypted entries, symlinks and
    other non-regular members, duplicate names, extra/missing members and any byte/size
    difference against the local artifact directory.
    """
    problems = []
    summary = None
    try:
        archive = zipfile.ZipFile(zip_path)
    except (zipfile.BadZipFile, OSError, ValueError) as exc:
        return ["artifact %s: the artifact zip cannot be read: %s" % (artifact_name, exc)], None
    with archive:
        members = archive.infolist()
        if len(members) > MAX_ZIP_MEMBERS:
            problems.append("artifact %s: the artifact zip carries %d members (ceiling %d)"
                            % (artifact_name, len(members), MAX_ZIP_MEMBERS))
        files = {}
        dirs = set()
        total = 0
        for info in members:
            raw = info.filename
            safe = _safe_zip_member(raw)
            if safe is None:
                problems.append("artifact %s: the zip carries an unsafe member path %r"
                                % (artifact_name, raw))
                continue
            if info.flag_bits & 0x1:
                problems.append("artifact %s: zip member %r is encrypted" % (artifact_name, raw))
                continue
            mode = info.external_attr >> 16
            filetype = stat.S_IFMT(mode) if mode else 0
            if filetype == stat.S_IFLNK:
                problems.append("artifact %s: zip member %r is a symbolic link" % (artifact_name, raw))
                continue
            if info.is_dir():
                if filetype not in (0, stat.S_IFDIR):
                    problems.append("artifact %s: directory member %r has an unexpected file type (%o)"
                                    % (artifact_name, raw, filetype))
                    continue
                if safe in dirs or safe in files:
                    problems.append("artifact %s: duplicate zip member name %r" % (artifact_name, raw))
                    continue
                dirs.add(safe)
                continue
            if filetype not in (0, stat.S_IFREG):
                problems.append("artifact %s: zip member %r is not a regular file (mode %o)"
                                % (artifact_name, raw, filetype))
                continue
            if safe in files or safe in dirs:
                problems.append("artifact %s: duplicate zip member name %r" % (artifact_name, safe))
                continue
            total += info.file_size
            files[safe] = info
        if total > MAX_ZIP_TOTAL_BYTES:
            problems.append("artifact %s: the artifact zip's uncompressed size %d exceeds the ceiling %d"
                            % (artifact_name, total, MAX_ZIP_TOTAL_BYTES))
        for directory_member in sorted(dirs):
            prefix = directory_member + "/"
            if not any(name.startswith(prefix) for name in local_files):
                problems.append("artifact %s: the zip has an extra directory member %r"
                                % (artifact_name, directory_member + "/"))
        for name in sorted(set(local_files) - set(files))[:20]:
            problems.append("artifact %s: the zip is missing local member %r" % (artifact_name, name))
        for name in sorted(set(files) - set(local_files))[:20]:
            problems.append("artifact %s: the zip carries an extra member %r" % (artifact_name, name))
        for name in sorted(set(local_files) & set(files)):
            info = files[name]
            local_path = local_files[name]
            try:
                local_size = os.path.getsize(local_path)
                if local_size != info.file_size:
                    problems.append("artifact %s: member %r is %d bytes in the zip but %d in the local bundle"
                                    % (artifact_name, name, info.file_size, local_size))
                    continue
                zip_digest = hashlib.sha256()
                with archive.open(info) as handle:
                    for chunk in iter(lambda: handle.read(1 << 20), b""):
                        zip_digest.update(chunk)
                local_digest = hashlib.sha256()
                with open(local_path, "rb") as handle:
                    for chunk in iter(lambda: handle.read(1 << 20), b""):
                        local_digest.update(chunk)
                if zip_digest.hexdigest() != local_digest.hexdigest():
                    problems.append("artifact %s: member %r bytes differ from the local bundle file"
                                    % (artifact_name, name))
            except Exception as exc:  # CRC/BadZipFile/OSError: never accept unreadable content
                problems.append("artifact %s: cannot read member %r: %s: %s"
                                % (artifact_name, name, type(exc).__name__, exc))
        if not problems:
            summary = {"members": len(files), "total_bytes": total}
    return problems, summary


def verify_artifact_zips(artifacts, local_dirs, zip_paths):
    """Bind the local bundles to their GitHub artifact identities through the actual zip bytes.

    For every expected artifact the zip must hash to the API `sha256:<hex>` digest and have
    the API `size_in_bytes`; its members must be the same regular files, byte-for-byte, as
    the local extracted artifact directory (no unsafe/extra/missing/duplicate/link members).
    Returns (problems, verified_zips, missing). A missing zip makes evidence incomplete
    (`missing` non-empty) without being a hard contradiction; mismatched content is hard.
    """
    problems = []
    verified = {}
    missing = []
    zip_paths = zip_paths or {}
    for name, local_dir in local_dirs.items():
        artifact = artifacts.get(name)
        if not isinstance(artifact, dict):
            missing.append(name)
            continue
        digest = str(artifact.get("digest") or "")
        match = re.fullmatch(r"sha256:([0-9a-f]{64})", digest)
        if not match:
            problems.append("artifact %s has no sha256:<hex> digest to bind its zip to" % name)
            continue
        path = zip_paths.get(name)
        if not path:
            missing.append(name)
            continue
        path = os.path.abspath(path)
        if os.path.islink(path):
            problems.append("artifact %s: the artifact zip path %s is a symlink" % (name, path))
            continue
        if not os.path.isfile(path):
            problems.append("artifact %s: the artifact zip is missing at %s" % (name, path))
            continue
        actual_digest = _sha256_file(path)
        actual_size = os.path.getsize(path)
        if actual_digest != match.group(1):
            problems.append("artifact %s: the downloaded zip sha256 %s does not equal the GitHub API digest %s"
                            % (name, actual_digest, digest))
            continue
        expected_size = artifact.get("size_in_bytes")
        if isinstance(expected_size, int) and actual_size != expected_size:
            problems.append("artifact %s: the downloaded zip is %d bytes but the GitHub API size_in_bytes is %d"
                            % (name, actual_size, expected_size))
            continue
        local_files, local_problems = _artifact_dir_files(local_dir)
        problems.extend(local_problems)
        if local_files is None:
            continue
        member_problems, summary = _inspect_zip_against_files(path, local_files, name)
        if member_problems:
            problems.extend(member_problems)
            continue
        verified[name] = {
            "zip": path, "zip_sha256": actual_digest, "zip_bytes": actual_size,
            "members": summary["members"], "total_bytes": summary["total_bytes"],
        }
    return problems, verified, missing


# ---------------------------------------------------------------------------
# producer materials
# ---------------------------------------------------------------------------


def _check_arm64(authority, spec, release_version, problems):
    manifest_path = _resolve_file(spec.get("manifest"), problems, "the ARM64 producer manifest")
    provenance_path = _resolve_file(spec.get("provenance"), problems, "the ARM64 provenance")
    main_aar = _resolve_file(spec.get("aar_main"), problems, "the ARM64 main payload")
    legacy_aar = _resolve_file(spec.get("aar_legacy"), problems, "the ARM64 legacy payload")
    if problems:
        return None
    manifest = _load_json(manifest_path, "the ARM64 producer manifest", problems)
    if manifest is None:
        return None
    if manifest.get("schema_version") != 1:
        problems.append("the ARM64 manifest schema_version is %r, expected 1" % manifest.get("schema_version"))
    if manifest.get("target") != PRIMARY_ABI:
        problems.append("the ARM64 manifest target is %r, expected %r" % (manifest.get("target"), PRIMARY_ABI))
    commit = str(manifest.get("core_commit", "")).lower()
    if not _is_hex40(commit):
        problems.append("the ARM64 manifest core_commit is not a 40-hex revision: %r" % manifest.get("core_commit"))
    version = str(manifest.get("core_version", ""))
    if not VERSION_RE.match(version):
        problems.append("the ARM64 manifest core_version is not X.Y.Z: %r" % version)
    if version and version != release_version:
        problems.append("PENDING_VERSION:%s" % version)
    run_id = str(manifest.get("run_id", ""))
    run_attempt = str(manifest.get("run_attempt", ""))
    if not run_id.isdigit() or not run_attempt.isdigit():
        problems.append("the ARM64 manifest run_id/run_attempt are not numeric: %r/%r"
                        % (manifest.get("run_id"), manifest.get("run_attempt")))
    workflow_ref = str(manifest.get("workflow", ""))
    repository = ""
    workflow_part = workflow_ref.split("@", 1)[0]
    marker = "/.github/workflows/"
    if marker not in workflow_part:
        problems.append("the ARM64 manifest workflow %r does not name a repository and workflow path"
                        % workflow_ref)
    else:
        repository, tail = workflow_part.split(marker, 1)
        if ".github/workflows/" + tail != authority.WORKFLOW_PATH:
            problems.append("the ARM64 manifest workflow path %r is not %s"
                            % (".github/workflows/" + tail, authority.WORKFLOW_PATH))
        if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repository):
            problems.append("the ARM64 manifest workflow does not carry an owner/repo: %r" % repository)

    problems.extend(authority.toolchain_problems(dict(manifest, toolchain=manifest),
                                                 "the ARM64 producer manifest"))
    if not str(manifest.get("go_version", "")).strip():
        problems.append("the ARM64 producer manifest records no go_version")

    entries = manifest.get("artifacts")
    by_variant = {}
    if not isinstance(entries, list) or len(entries) != 2:
        problems.append("the ARM64 manifest must list exactly the main and legacy AARs")
        entries = entries if isinstance(entries, list) else []
    for entry in entries:
        if not isinstance(entry, dict):
            problems.append("the ARM64 manifest carries a non-object artifact entry")
            continue
        variant = str(entry.get("variant", ""))
        if variant in by_variant:
            problems.append("the ARM64 manifest repeats variant %r" % variant)
        by_variant[variant] = entry
    wanted = ((authority.MAIN_VARIANT, "libbox.aar", main_aar),
              (authority.LEGACY_VARIANT, "libbox-legacy.aar", legacy_aar))
    stem = os.path.splitext(os.path.basename(authority.WORKFLOW_PATH))[0]
    main_artifact = os.path.basename(os.path.dirname(main_aar))
    legacy_artifact = os.path.basename(os.path.dirname(legacy_aar))
    artifacts = []
    actual_digests = {}
    artifact_names = {}
    for variant, expected_file, path in wanted:
        entry = by_variant.get(variant)
        if entry is None:
            problems.append("the ARM64 manifest carries no %s entry" % variant)
            continue
        if entry.get("abi") != PRIMARY_ABI:
            problems.append("the ARM64 manifest's %s abi is %r, expected %r"
                            % (variant, entry.get("abi"), PRIMARY_ABI))
        if entry.get("build_profile") != variant:
            problems.append("the ARM64 manifest's %s build_profile is %r, expected %r"
                            % (variant, entry.get("build_profile"), variant))
        if entry.get("artifact") != expected_file:
            problems.append("the ARM64 manifest's %s artifact is %r, expected %r"
                            % (variant, entry.get("artifact"), expected_file))
        tags = entry.get("build_tags")
        if not isinstance(tags, list) or not tags or not all(isinstance(tag, str) and tag for tag in tags):
            problems.append("the ARM64 manifest's %s build_tags is not a non-empty string list" % variant)
            tags = []
        if variant == authority.MAIN_VARIANT and "with_naive_outbound" not in tags:
            problems.append("the ARM64 main manifest entry does not link with_naive_outbound")
        if variant == authority.LEGACY_VARIANT and "with_naive_outbound" in tags:
            problems.append("the ARM64 legacy manifest entry links with_naive_outbound")
        if not isinstance(entry.get("bytes"), int) or entry.get("bytes", 0) <= 0:
            problems.append("the ARM64 manifest's %s bytes is not a positive integer" % variant)
            continue
        if not _is_digest(entry.get("sha256")):
            problems.append("the ARM64 manifest's %s sha256 is not a sha256" % variant)
            continue
        if os.path.basename(path) != expected_file:
            problems.append("the %s payload is %r, not the %s file the manifest names"
                            % (variant, os.path.basename(path), expected_file))
        actual_sha = _sha256_file(path)
        actual_bytes = os.path.getsize(path)
        if actual_sha != str(entry.get("sha256", "")).lower():
            problems.append("the ARM64 %s payload bytes are %s, the manifest says %s"
                            % (variant, actual_sha, entry.get("sha256")))
        if actual_bytes != entry.get("bytes"):
            problems.append("the ARM64 %s payload is %d bytes, the manifest says %s"
                            % (variant, actual_bytes, entry.get("bytes")))
        actual_digests[variant] = (actual_sha, actual_bytes, tags)
        artifacts.append({
            "abi": entry.get("abi"),
            # The binding names the downloaded artifact, not the file inside it.
            "artifact": main_artifact if variant == authority.MAIN_VARIANT else legacy_artifact,
            "build_profile": entry.get("build_profile"),
            "file": expected_file,
            "variant": variant,
            "bytes": actual_bytes,
            "sha256": actual_sha,
        })

    # Artifact directory names are the artifact identities the binding workflow later
    # downloads with --pattern; they must end in the producer commit and match the workflow.
    records_dir = os.path.dirname(manifest_path)
    records_artifact = os.path.basename(records_dir)
    expected_records = "%s-records-%s" % (stem, commit)
    if records_artifact != expected_records:
        problems.append("the ARM64 records live in %r, not the producer artifact %r"
                        % (records_artifact, expected_records))
    if os.path.dirname(provenance_path) != records_dir:
        problems.append("the ARM64 provenance is not in the same records artifact as the manifest")
    expected_main = "%s-%s" % (stem, commit)
    expected_legacy = "%s-legacy-%s" % (stem, commit)
    if main_artifact != expected_main:
        problems.append("the ARM64 main payload lives in %r, not the producer artifact %r"
                        % (main_artifact, expected_main))
    if legacy_artifact != expected_legacy:
        problems.append("the ARM64 legacy payload lives in %r, not the producer artifact %r"
                        % (legacy_artifact, expected_legacy))

    # SHA256SUMS.txt ships in the same records artifact and repeats both payload digests.
    sums_path = spec.get("sums") or os.path.join(records_dir, "SHA256SUMS.txt")
    if not os.path.isfile(sums_path):
        problems.append("the ARM64 producer records artifact has no SHA256SUMS.txt at %s" % sums_path)
    else:
        sums = _read_sums(sums_path, "the ARM64 SHA256SUMS.txt", problems)
        if sums is not None:
            for variant, expected_file, _ in wanted:
                if variant not in actual_digests:
                    continue
                if sums.get(expected_file) != actual_digests[variant][0]:
                    problems.append("the ARM64 SHA256SUMS.txt does not pin the %s bytes (%s vs %s)"
                                    % (variant, sums.get(expected_file), actual_digests[variant][0]))

    provenance_raw = open(provenance_path, "rb").read()
    provenance = _properties_from_bytes(provenance_raw, "the ARM64 provenance", problems) or {}
    if str(provenance.get("commit", "")).lower() != commit:
        problems.append("the ARM64 provenance commit %r is not the manifest commit %s"
                        % (provenance.get("commit"), commit))
    if str(provenance.get("version", "")) != version:
        problems.append("the ARM64 provenance version %r is not the manifest version %r"
                        % (provenance.get("version"), version))
    for variant in (authority.MAIN_VARIANT, authority.LEGACY_VARIANT):
        manifest_tags = (actual_digests.get(variant) or (None, None, []))[2]
        provenance_tags = _comma_tags(provenance.get("tags." + variant))
        if not provenance_tags:
            problems.append("the ARM64 provenance records no tags.%s" % variant)
        elif sorted(provenance_tags) != sorted(manifest_tags):
            problems.append("the ARM64 provenance tags.%s disagree with the manifest build_tags"
                            % variant)
    for provenance_key, manifest_key in (("toolchain.sing_ffi", "sing_ffi_version"),
                                         ("toolchain.ndk", "ndk_version")):
        if str(provenance.get(provenance_key, "")).strip() != str(manifest.get(manifest_key, "")).strip():
            problems.append("the ARM64 provenance %s=%r disagrees with manifest %s=%r"
                            % (provenance_key, provenance.get(provenance_key), manifest_key,
                               manifest.get(manifest_key)))

    receipt_problems, receipt_evidence = inspect_receipts(
        spec.get("receipts"), "the ARM64 producer", run_id, run_attempt, commit,
        authority.WORKFLOW_PATH, [expected_records, expected_main, expected_legacy],
        spec.get("now"), repository=repository)
    problems.extend(receipt_problems)
    local_artifact_dirs = {
        expected_records: records_dir,
        expected_main: os.path.dirname(main_aar),
        expected_legacy: os.path.dirname(legacy_aar),
    }
    zip_problems, zip_evidence, missing_zips = verify_artifact_zips(
        receipt_evidence.get("artifacts") or {}, local_artifact_dirs,
        spec.get("artifact_zips") or {})
    problems.extend(zip_problems)
    receipt_evidence["zips"] = zip_evidence
    receipt_evidence["missing_zips"] = missing_zips
    receipt_evidence["zips_complete"] = bool(
        not missing_zips and not zip_problems and len(zip_evidence) == len(local_artifact_dirs))
    receipt_evidence["complete"] = bool(
        receipt_evidence.get("complete") and receipt_evidence["zips_complete"] and not zip_problems)

    if problems:
        return None
    toolchain = {
        "go_version": manifest.get("go_version"),
        "sing_ffi_version": manifest.get("sing_ffi_version"),
        "kotlin_version": manifest.get("kotlin_version"),
        "ndk_version": manifest.get("ndk_version"),
        "jdk_version": manifest.get("jdk_version"),
    }
    return {
        "abi": PRIMARY_ABI,
        "commit": commit,
        "repository": repository,
        "workflow": authority.WORKFLOW_PATH,
        "run_id": int(run_id),
        "run_attempt": run_attempt,
        "version": version,
        "toolchain": toolchain,
        "build_tags": {variant: actual_digests[variant][2] for variant in actual_digests},
        "artifacts": artifacts,
        "manifest_block": {
            "artifact": records_artifact,
            "file": os.path.basename(manifest_path),
            "bytes": os.path.getsize(manifest_path),
            "sha256": _sha256_file(manifest_path),
        },
        "provenance_block": {
            "artifact": records_artifact,
            "file": os.path.basename(provenance_path),
            "bytes": len(provenance_raw),
            "sha256": _sha256_bytes(provenance_raw),
        },
        "ndk_version": str(manifest.get("ndk_version", "")),
        "receipt_evidence": receipt_evidence,
    }


def _check_x86(authority, spec, release_version, problems):
    record_path = _resolve_file(spec.get("record"), problems, "the x86_64 producer record")
    provenance_path = _resolve_file(spec.get("provenance"), problems, "the x86_64 provenance")
    main_aar = _resolve_file(spec.get("aar_main"), problems, "the x86_64 main payload")
    legacy_aar = _resolve_file(spec.get("aar_legacy"), problems, "the x86_64 legacy payload")
    if problems:
        return None
    record = _read_properties(record_path, "the x86_64 BUILD-RECORD.txt", problems)
    if record is None:
        return None
    provenance_raw = open(provenance_path, "rb").read()
    provenance = _properties_from_bytes(provenance_raw, "the x86_64 provenance", problems) or {}
    for removed in ("gomobile_version", "gomobile_source", "gomobile"):
        if removed in record or removed in provenance:
            problems.append("the x86_64 producer records the removed gomobile field %r" % removed)
    commit = str(record.get("commit", "")).lower()
    if not _is_hex40(commit):
        problems.append("the x86_64 BUILD-RECORD.txt commit is not a 40-hex revision: %r"
                        % record.get("commit"))
    version = str(record.get("version", ""))
    if not VERSION_RE.match(version):
        problems.append("the x86_64 BUILD-RECORD.txt version is not X.Y.Z: %r" % version)
    if version and version != release_version:
        problems.append("PENDING_VERSION:%s" % version)
    run_id = str(record.get("run_id", ""))
    run_attempt = str(record.get("run_attempt", ""))
    if not run_id.isdigit() or not run_attempt.isdigit():
        problems.append("the x86_64 BUILD-RECORD.txt run_id/run_attempt are not numeric: %r/%r"
                        % (record.get("run_id"), record.get("run_attempt")))
    if record.get("platform") != ADDITIONAL_PLATFORM:
        problems.append("the x86_64 BUILD-RECORD.txt platform is %r, expected %r"
                        % (record.get("platform"), ADDITIONAL_PLATFORM))

    toolchain = {
        "go_version": record.get("go"),
        "sing_ffi_version": record.get("sing_ffi"),
        "kotlin_version": record.get("kotlin"),
        "ndk_version": record.get("ndk_version"),
        "jdk_version": record.get("jdk"),
    }
    problems.extend(authority.toolchain_problems(dict(record, toolchain=toolchain),
                                                 "the x86_64 producer record"))
    if not str(toolchain.get("go_version") or "").strip():
        problems.append("the x86_64 producer record carries no go version")

    if str(provenance.get("commit", "")).lower() != commit:
        problems.append("the x86_64 provenance commit %r is not BUILD-RECORD.txt commit %s"
                        % (provenance.get("commit"), commit))
    if str(provenance.get("version", "")) != version:
        problems.append("the x86_64 provenance version %r is not BUILD-RECORD.txt version %r"
                        % (provenance.get("version"), version))
    tags_by_variant = {}
    for variant in (authority.MAIN_VARIANT, authority.LEGACY_VARIANT):
        tags = _comma_tags(provenance.get("tags." + variant))
        tags_by_variant[variant] = tags
        if not tags:
            problems.append("the x86_64 provenance records no tags.%s" % variant)
    if "with_naive_outbound" not in tags_by_variant.get(authority.MAIN_VARIANT, []):
        problems.append("the x86_64 main provenance tags do not link with_naive_outbound")
    if "with_naive_outbound" in tags_by_variant.get(authority.LEGACY_VARIANT, []):
        problems.append("the x86_64 legacy provenance tags link with_naive_outbound")
    for provenance_key, record_key in (("toolchain.sing_ffi", "sing_ffi"),
                                       ("toolchain.ndk", "ndk_version")):
        if str(provenance.get(provenance_key, "")).strip() != str(record.get(record_key, "")).strip():
            problems.append("the x86_64 provenance %s=%r disagrees with BUILD-RECORD.txt %s=%r"
                            % (provenance_key, provenance.get(provenance_key), record_key,
                               record.get(record_key)))

    stem = os.path.splitext(os.path.basename(authority.ADDITIONAL_WORKFLOW_PATH))[0]
    records_dir = os.path.dirname(record_path)
    records_artifact = os.path.basename(records_dir)
    expected_records = "%s-records-%s" % (stem, commit)
    if records_artifact != expected_records:
        problems.append("the x86_64 records live in %r, not the producer artifact %r"
                        % (records_artifact, expected_records))
    if os.path.dirname(provenance_path) != records_dir:
        problems.append("the x86_64 provenance is not in the same records artifact as BUILD-RECORD.txt")
    payload_artifact = os.path.basename(os.path.dirname(main_aar))
    expected_payload = "%s-%s" % (stem, commit)
    if payload_artifact != expected_payload:
        problems.append("the x86_64 payload lives in %r, not the producer artifact %r"
                        % (payload_artifact, expected_payload))
    if os.path.dirname(legacy_aar) != os.path.dirname(main_aar):
        problems.append("the x86_64 main and legacy AARs are not in the same payload artifact")

    sums_path = spec.get("sums") or os.path.join(records_dir, "SHA256SUMS.txt")
    sums = None
    if not os.path.isfile(sums_path):
        problems.append("the x86_64 producer records artifact has no SHA256SUMS.txt at %s"
                        % sums_path)
    else:
        sums = _read_sums(sums_path, "the x86_64 SHA256SUMS.txt", problems)

    artifact_names = {"android-main": os.path.basename(main_aar),
                      "android-legacy": os.path.basename(legacy_aar)}
    artifacts = []
    actual = {}
    for variant, expected_file, path in (
        (authority.MAIN_VARIANT, "libbox.aar", main_aar),
        (authority.LEGACY_VARIANT, "libbox-legacy.aar", legacy_aar),
    ):
        if os.path.basename(path) != expected_file or artifact_names[variant] != expected_file:
            problems.append("the x86_64 %s payload is %r, not %s"
                            % (variant, os.path.basename(path), expected_file))
        digest = _sha256_file(path)
        size = os.path.getsize(path)
        actual[variant] = (digest, size)
        if sums is not None and sums.get(expected_file) != digest:
            problems.append("the x86_64 SHA256SUMS.txt does not pin the %s bytes (%s vs %s)"
                            % (variant, sums.get(expected_file), digest))
        artifacts.append({
            "abi": ADDITIONAL_PLATFORM,
            "artifact": payload_artifact,
            "build_profile": variant,
            "file": expected_file,
            "variant": variant,
            "bytes": size,
            "sha256": digest,
        })

    receipt_problems, receipt_evidence = inspect_receipts(
        spec.get("receipts"), "the x86_64 producer", run_id, run_attempt, commit,
        authority.ADDITIONAL_WORKFLOW_PATH, [expected_records, expected_payload],
        spec.get("now"), repository=str(spec.get("repository") or "") or None)
    problems.extend(receipt_problems)
    local_artifact_dirs = {
        expected_records: records_dir,
        expected_payload: os.path.dirname(main_aar),
    }
    zip_problems, zip_evidence, missing_zips = verify_artifact_zips(
        receipt_evidence.get("artifacts") or {}, local_artifact_dirs,
        spec.get("artifact_zips") or {})
    problems.extend(zip_problems)
    receipt_evidence["zips"] = zip_evidence
    receipt_evidence["missing_zips"] = missing_zips
    receipt_evidence["zips_complete"] = bool(
        not missing_zips and not zip_problems and len(zip_evidence) == len(local_artifact_dirs))
    receipt_evidence["complete"] = bool(
        receipt_evidence.get("complete") and receipt_evidence["zips_complete"] and not zip_problems)

    if problems:
        return None
    return {
        "abi": ADDITIONAL_ABI,
        "platform": ADDITIONAL_PLATFORM,
        "commit": commit,
        "repository": str(spec.get("repository") or ""),
        "workflow": authority.ADDITIONAL_WORKFLOW_PATH,
        "run_id": int(run_id),
        "run_attempt": run_attempt,
        "version": version,
        "toolchain": toolchain,
        "build_tags": tags_by_variant,
        "artifacts": artifacts,
        "record_block": {
            "artifact": records_artifact,
            "file": os.path.basename(record_path),
            "bytes": os.path.getsize(record_path),
            "sha256": _sha256_file(record_path),
        },
        "provenance_block": {
            "artifact": records_artifact,
            "file": os.path.basename(provenance_path),
            "bytes": len(provenance_raw),
            "sha256": _sha256_bytes(provenance_raw),
        },
        "ndk_version": str(record.get("ndk_version", "")),
        "receipt_evidence": receipt_evidence,
    }


def validate_materials(authority, arm64, x86, release_version, client_ndk, now=None):
    """Validate both producer material sets; return (materials, problems, pending).

    `problems` are hard errors (malformed/mismatched evidence); `pending` are legitimate
    "this producer cannot authorise this tree/version/NDK" lifecycle facts.
    """
    problems = []
    pending = []
    arm_problems = []
    arm = _check_arm64(authority, dict(arm64, now=now), release_version, arm_problems)
    for problem in arm_problems:
        if problem.startswith("PENDING_VERSION:"):
            pending.append("the ARM64 producer was built for version %s but release/JIEJIE_VERSION is %s"
                           % (problem.split(":", 1)[1], release_version))
        else:
            problems.append(problem)
    x86_problems = []
    x86_spec = dict(x86)
    if arm is not None:
        x86_spec["repository"] = arm["repository"]
    x86_materials = _check_x86(authority, dict(x86_spec, now=now), release_version, x86_problems)
    for problem in x86_problems:
        if problem.startswith("PENDING_VERSION:"):
            pending.append("the x86_64 producer was built for version %s but release/JIEJIE_VERSION is %s"
                           % (problem.split(":", 1)[1], release_version))
        else:
            problems.append(problem)
    if problems:
        return None, problems, pending
    if pending:
        return None, [], pending
    if arm is None or x86_materials is None:
        return None, problems or ["the producer materials did not validate"], pending

    # The two ABIs come from the same tree/profile selector; their recorded build tags and
    # NDK must agree even when the two producer commits differ (same-input rebuilds).
    for variant in (authority.MAIN_VARIANT, authority.LEGACY_VARIANT):
        arm_tags = arm["build_tags"].get(variant) or []
        x86_tags = x86_materials["build_tags"].get(variant) or []
        if sorted(arm_tags) != sorted(x86_tags):
            problems.append("the ARM64 manifest build_tags and the x86_64 provenance tags disagree for %s"
                            % variant)
    if arm["ndk_version"] != x86_materials["ndk_version"]:
        problems.append("the ARM64 producer used NDK %r but the x86_64 producer used %r"
                        % (arm["ndk_version"], x86_materials["ndk_version"]))
    if client_ndk is not None:
        if arm["ndk_version"] != client_ndk:
            pending.append("the producer was built with NDK %s but clients/android/gradle.properties pins %s; "
                           "the NDK is part of the AAR build inputs, so both ABIs need a new producer"
                           % (arm["ndk_version"], client_ndk))
        if x86_materials["ndk_version"] != client_ndk:
            pending.append("the x86_64 producer used NDK %s but clients/android/gradle.properties pins %s"
                           % (x86_materials["ndk_version"], client_ndk))
    if pending:
        return None, problems, pending
    if problems:
        return None, problems, pending
    return {"arm64": arm, "x86_64": x86_materials}, [], pending


def evidence_summary(materials):
    """Summarise the GitHub production evidence for both ABIs.

    `verified` is true only when BOTH producers carry complete run+artifacts receipts AND
    every expected artifact zip is present, hashes to the API digest, and its members match
    the local extracted bundle byte-for-byte. Receipts or zips with a contradiction never
    reach here: validate_materials turns those into hard problems / rejection.
    """
    abi = {}
    missing = []
    any_present = False
    for key in ("arm64", "x86_64"):
        record = (materials or {}).get(key) or {}
        evidence = record.get("receipt_evidence") or {}
        has_run = bool(evidence.get("has_run"))
        has_artifacts = bool(evidence.get("has_artifacts"))
        has_zips = bool(evidence.get("zips_complete"))
        zips = evidence.get("zips") or {}
        complete = bool(evidence.get("complete"))
        any_present = any_present or has_run or has_artifacts or bool(zips)
        abi[key] = {
            "verified": complete,
            "has_run": has_run,
            "has_artifacts": has_artifacts,
            "has_zips": has_zips,
            "zips": zips,
            "missing_zips": list(evidence.get("missing_zips") or []),
            "run": evidence.get("run"),
            "artifacts": evidence.get("artifacts") or {},
            "missing_artifacts": list(evidence.get("missing_artifacts") or []),
        }
        if not has_run:
            missing.append("trusted production evidence for the %s producer is missing: no GitHub run "
                           "receipt was supplied" % key)
        if not has_artifacts:
            missing.append("trusted production evidence for the %s producer is missing: no GitHub "
                           "artifacts receipt with artifact ids was supplied" % key)
        elif not has_zips:
            missing.append("trusted production evidence for the %s producer is missing: the actual "
                           "artifact zips were not supplied or did not verify against the GitHub API "
                           "digest and the local bundle (missing: %s)"
                           % (key, ", ".join(evidence.get("missing_zips") or []) or "one or more"))
    if all(entry["verified"] for entry in abi.values()):
        status = "verified"
    elif any_present:
        status = "incomplete"
    else:
        status = "missing"
    return {
        "status": status,
        "verified": status == "verified",
        "required_for_write": True,
        "problems": missing,
        "abi": abi,
    }


def _evidence_write_problems(evidence):
    """Human-readable reasons --write is blocked when trusted evidence is incomplete."""
    if evidence.get("verified"):
        return []
    problems = list(evidence.get("problems") or [])
    problems.append(
        "--write requires trusted production evidence for BOTH ABIs (ARM64 and x86_64): pass each "
        "run's GitHub run receipt and its actions/runs/<id>/artifacts list with --arm64-receipt/"
        "--x86-receipt, and the artifact zips with --artifact-zip-dir, or use --fetch-evidence "
        "to read the API and download the zips through the authenticated `gh api`"
    )
    return problems


# ---------------------------------------------------------------------------
# lock rendering
# ---------------------------------------------------------------------------


def render_lock(existing_text, values):
    """Return lock text with the 12 managed keys set to `values`.

    Comments and every other key are preserved byte-for-byte (modulo line endings), so the
    lock diff is exactly the fields that moved. Missing managed keys are appended in the
    canonical order; a file that does not exist yet gets a small generated header.
    """
    if set(values) != set(LOCK_KEY_ORDER):
        raise ValueError("render_lock needs exactly the 12 managed keys, got %r" % sorted(values))
    lines = existing_text.splitlines() if existing_text is not None else []
    output = []
    counts = {}
    for line in lines:
        stripped = line.strip()
        if stripped and not stripped.startswith(("#", "!")) and "=" in line:
            key = line.split("=", 1)[0].strip()
            if key in values:
                counts[key] = counts.get(key, 0) + 1
                output.append(line.split("=", 1)[0] + "=" + str(values[key]))
                continue
        output.append(line)
    duplicates = sorted(key for key, count in counts.items() if count > 1)
    if duplicates:
        raise ValueError("the lock defines managed keys more than once: %s" % ", ".join(duplicates))
    if existing_text is None:
        output = list(FRESH_LOCK_HEADER)
    missing = [key for key in LOCK_KEY_ORDER if key not in counts]
    if missing and output and output[-1].strip():
        output.append("")
    for key in missing:
        output.append("%s=%s" % (key, values[key]))
    return "\n".join(output).rstrip("\n") + "\n"


# ---------------------------------------------------------------------------
# binding document generation
# ---------------------------------------------------------------------------


def lock_values_from_binding(binding):
    """The 12 lock values the binding's primary and x86_64 producers pin."""
    producer = binding.get("producer") or {}
    variants = {entry.get("variant"): entry for entry in producer.get("artifacts") or []
                if isinstance(entry, dict)}
    values = {
        "coreCommit": str(producer.get("commit", "")).lower(),
        "coreVersion": str(producer.get("version", "")),
        "coreRunId": str(producer.get("run_id", "")),
        "coreRunAttempt": str(producer.get("run_attempt", "")),
        "libboxSha256": str((variants.get("android-main") or {}).get("sha256", "")).lower(),
        "libboxLegacySha256": str((variants.get("android-legacy") or {}).get("sha256", "")).lower(),
    }
    additional = None
    for entry in binding.get("additional_producers") or []:
        if isinstance(entry, dict) and entry.get("abi") == ADDITIONAL_ABI:
            additional = entry
            break
    if additional is not None:
        variants = {entry.get("variant"): entry for entry in additional.get("artifacts") or []
                    if isinstance(entry, dict)}
        values.update({
            "coreCommitX8664": str(additional.get("commit", "")).lower(),
            "coreVersionX8664": str(additional.get("version", "")),
            "coreRunIdX8664": str(additional.get("run_id", "")),
            "coreRunAttemptX8664": str(additional.get("run_attempt", "")),
            "libboxX8664Sha256": str((variants.get("android-main") or {}).get("sha256", "")).lower(),
            "libboxLegacyX8664Sha256": str((variants.get("android-legacy") or {}).get("sha256", "")).lower(),
        })
    return values


def _build_inputs_block(base_inputs, source_digest, source_count, full_digest, full_count):
    block = dict(base_inputs or {})
    block["count"] = full_count
    block["digest"] = full_digest
    block.setdefault("selection", DEFAULT_SELECTION)
    block["source_count"] = source_count
    block["source_digest"] = source_digest
    return block


def build_binding(base_binding, materials, inputs, consumer_commit, lock_sha256):
    """Return the new binding document (without touching selector_proof or comments)."""
    authority_values = materials
    arm = authority_values["arm64"]
    x86 = authority_values["x86_64"]
    document = copy.deepcopy(base_binding)

    document["producer"] = {
        "commit": arm["commit"],
        "repository": arm["repository"],
        "workflow": arm["workflow"],
        "run_id": arm["run_id"],
        "run_attempt": arm["run_attempt"],
        "run_url": "https://github.com/%s/actions/runs/%d" % (arm["repository"], arm["run_id"]),
        "version": arm["version"],
        "manifest": dict(arm["manifest_block"]),
        "provenance": dict(arm["provenance_block"]),
        "toolchain": dict(arm["toolchain"]),
        "artifacts": [dict(entry) for entry in arm["artifacts"]],
    }
    consumer = dict(document.get("consumer") or {})
    consumer["commit"] = consumer_commit
    consumer["lock_sha256"] = lock_sha256
    document["consumer"] = consumer

    build_inputs = _build_inputs_block(document.get("build_inputs"),
                                       inputs["source_digest"], inputs["source_count"],
                                       inputs["digest"], inputs["count"])
    document["build_inputs"] = build_inputs

    additional = {
        "abi": ADDITIONAL_ABI,
        "platform": x86["platform"],
        "commit": x86["commit"],
        "repository": x86["repository"],
        "workflow": x86["workflow"],
        "run_id": x86["run_id"],
        "run_attempt": int(x86["run_attempt"]),
        "run_url": "https://github.com/%s/actions/runs/%d" % (x86["repository"], x86["run_id"]),
        "record": dict(x86["record_block"]),
        "provenance": dict(x86["provenance_block"]),
        "toolchain": dict(x86["toolchain"]),
        "artifacts": [dict(entry) for entry in x86["artifacts"]],
        "build_inputs": copy.deepcopy(build_inputs),
        "lock_keys": dict(X86_LOCK_KEY_MAP),
        "version": x86["version"],
    }
    existing_additional = document.get("additional_producers") or []
    preserved = [entry for entry in existing_additional
                 if isinstance(entry, dict) and entry.get("abi") != ADDITIONAL_ABI]
    if preserved:
        raise BindError([
            "the binding declares unsupported additional producers %r; bind only manages the "
            "dual-ABI shape (arm64 primary + one x86_64 additional)"
            % [entry.get("abi") for entry in preserved]
        ])
    document["additional_producers"] = [additional]
    return document


def _dump_json(document):
    return json.dumps(document, indent=2) + "\n"


def _diff_documents(old, new, prefix=""):
    """A short list of dotted field paths whose values differ."""
    changes = []
    if isinstance(old, dict) and isinstance(new, dict):
        for key in sorted(set(old) | set(new)):
            path = "%s.%s" % (prefix, key) if prefix else str(key)
            if key not in old or key not in new:
                changes.append(path)
            elif old[key] != new[key]:
                changes.extend(_diff_documents(old[key], new[key], path))
    elif old != new:
        changes.append(prefix or "<root>")
    return changes


# ---------------------------------------------------------------------------
# base chain (the binding currently committed at HEAD, before this bind)
# ---------------------------------------------------------------------------


def _base_chain_problems(authority, root, client_tree, binding):
    problems = []
    consumer = binding.get("consumer") or {}
    try:
        gitlink = authority.git(root, "rev-parse", "HEAD:" + authority.CLIENT_PATH).strip()
        if gitlink != str(consumer.get("commit", "")).lower():
            problems.append("the clients/android gitlink %s is not the binding's consumer %s; "
                            "repair the current binding first" % (gitlink, consumer.get("commit")))
        source_lock = json.loads(authority.git(root, "show", "HEAD:" + authority.SOURCE_LOCK_PATH))
        pinned = {entry.get("path"): entry.get("pinned") for entry in source_lock.get("clients", [])}
        if pinned.get(authority.CLIENT_PATH) != consumer.get("commit"):
            problems.append("release/source-lock.json pins %r, not the binding's consumer %r"
                            % (pinned.get(authority.CLIENT_PATH), consumer.get("commit")))
    except (authority.Failure, OSError, ValueError) as exc:
        problems.append("cannot check the base consumer links: %s" % exc)
        return problems
    try:
        client_head = authority.git(client_tree, "rev-parse", "HEAD").strip()
    except authority.Failure as exc:
        problems.append("the Android client checkout is not readable: %s" % exc)
        return problems
    consumer_commit = str(consumer.get("commit", "")).lower()
    if client_head != consumer_commit:
        # A previous run may have committed the new client lock C and stopped before the root
        # commit B; C is a descendant of the bound consumer. Anything else is the wrong checkout.
        result = _git_returncode(client_tree, "merge-base", "--is-ancestor", consumer_commit, client_head)
        if result.returncode != 0:
            problems.append("the Android client checkout HEAD %s is not the bound consumer %s and "
                            "does not descend from it; check out the bound consumer first"
                            % (client_head, consumer_commit))
            return problems
    try:
        lock_raw = authority.git(client_tree, "cat-file", "blob",
                                 "%s:%s" % (consumer.get("commit"), consumer.get("lock", authority.LOCK_NAME)),
                                 binary=True)
    except authority.Failure as exc:
        problems.append("the consumer's lock blob is not readable at the bound commit: %s" % exc)
        return problems
    if authority.sha256_bytes(lock_raw) != consumer.get("lock_sha256"):
        problems.append("the consumer's lock blob is not the lock the binding names")
    lock = _properties_from_bytes(lock_raw, "the bound consumer lock", problems) or {}
    expected = lock_values_from_binding(binding)
    if len(expected) == 12:
        for key, value in expected.items():
            actual = str(lock.get(key, ""))
            if key in ("coreCommit", "libboxSha256", "libboxLegacySha256"):
                same = actual.lower() == value.lower()
            else:
                same = actual == value
            if not same:
                problems.append("the bound consumer lock %s=%r does not match the binding (%r)"
                                % (key, actual, value))
    else:
        for key in PRIMARY_LOCK_KEYS:
            value = expected.get(key, "")
            actual = str(lock.get(key, ""))
            if actual.lower() != value.lower():
                problems.append("the bound consumer lock %s=%r does not match the binding (%r)"
                                % (key, actual, value))
    # Additional producer shape is checked by the same helper verify() uses (no-file mode).
    if binding.get("additional_producers"):
        try:
            abi_problems, _ = authority._abi_helper().verify_additional_producers(binding, lock)
        except Exception as exc:  # a helper failure must not silently pass
            abi_problems = ["the additional-ABI checker could not run: %s" % exc]
        if abi_problems:
            problems.extend(abi_problems)
    return problems


def _proof_tag_problems(authority, proof, arm, x86):
    """When a recorded selector proof is presented as valid it must describe the same tag
    selection the two producers actually built with. A proof that contradicts the producer's
    own manifest/provenance is not reusable evidence."""
    problems = []
    if not isinstance(proof, dict):
        return problems
    profiles = proof.get("profiles")
    if not isinstance(profiles, dict):
        return problems
    for variant in (authority.MAIN_VARIANT, authority.LEGACY_VARIANT):
        entry = profiles.get(variant)
        if not isinstance(entry, dict) or not isinstance(entry.get("tags"), str):
            continue
        proof_tags = _comma_tags(entry.get("tags"))
        arm_tags = (arm.get("build_tags") or {}).get(variant) or []
        x86_tags = (x86.get("build_tags") or {}).get(variant) or []
        if sorted(proof_tags) != sorted(arm_tags) or sorted(proof_tags) != sorted(x86_tags):
            problems.append(
                "the selector_proof's %s tags disagree with the producer's recorded build_tags; "
                "the proof does not describe this producer's tag selection and must be re-recorded "
                "with `record-coverage` after the real covers runs" % variant
            )
    return problems


def _local_proof_state(command, root, document, proof_state):
    """The local part of the proof state (`unverified` means local identity matches but the
    GitHub run evidence was not checked here). Kept compatible with the E05 schema-2 API."""
    if proof_state == "valid":
        return "valid"
    local = getattr(command, "_selector_proof_local_state", None)
    if local is None or not isinstance(document.get("selector_proof"), dict):
        return proof_state
    try:
        state, _problems = local(root, document, document.get("selector_proof"))
        return state
    except Exception:
        return proof_state


def _proof_next_step(proof_state):
    if proof_state == "valid":
        return None
    if proof_state == "unverified":
        return (
            "selector_proof is locally consistent but its GitHub run evidence was not checked here: "
            "`preflight --check-evidence` / the binding workflow verifies the run attempt, covers "
            "step and SELECTOR_PROOF_V2 log marker before reusing it; otherwise covers is recomputed."
        )
    return (
        "selector_proof is %s: the binding workflow recomputes both profile covers and emits "
        "`selector-proof.json` (android-selector-proof-<sha>); adopt it with "
        "`android-libbox-binding.py record-coverage --proof <file> --fetch-evidence` once the run "
        "facts verify. bind never writes or forges the proof." % proof_state
    )


# ---------------------------------------------------------------------------
# material discovery from a download directory
# ---------------------------------------------------------------------------


def discover_bundle(abi, bundle):
    """Find the producer files in a `gh run download` directory. Returns spec or raises."""
    files = []
    for dirpath, _dirnames, filenames in os.walk(bundle):
        for filename in filenames:
            files.append(os.path.join(dirpath, filename))
    if not files:
        raise BindError(["the %s bundle %s is empty" % (abi, bundle)])

    def named(filename):
        return sorted(path for path in files if os.path.basename(path) == filename)

    def exactly_one(filename, prefer_records=False):
        found = named(filename)
        if prefer_records and len(found) > 1:
            # x86_64's payload artifact also carries BUILD-RECORD.txt; the authoritative
            # record is the copy that travels in the *-records-<sha> artifact.
            in_records = [path for path in found
                          if "-records-" in os.path.basename(os.path.dirname(path))]
            if len(in_records) == 1:
                found = in_records
        if len(found) != 1:
            raise BindError(
                ["the %s bundle %s has %d %s files, expected exactly one (download exactly one "
                 "run's artifacts): %r" % (abi, bundle, len(found), filename, found[:8])]
            )
        return found[0]

    spec = {}
    if abi == PRIMARY_ABI:
        spec["manifest"] = exactly_one("android-libbox-manifest.json", prefer_records=True)
        spec["record"] = None
    else:
        spec["record"] = exactly_one("BUILD-RECORD.txt", prefer_records=True)
        spec["manifest"] = None
    spec["provenance"] = exactly_one("libbox.provenance", prefer_records=True)
    spec["aar_main"] = exactly_one("libbox.aar")
    spec["aar_legacy"] = exactly_one("libbox-legacy.aar")
    records_dir = os.path.dirname(spec["manifest"] or spec["record"])
    spec["sums"] = os.path.join(records_dir, "SHA256SUMS.txt")
    return spec


def specs_from_args(args):
    """Turn parsed CLI args into (arm64_spec, x86_spec) or raise BindError."""
    problems = []
    arm = {
        "manifest": args.arm64_manifest,
        "provenance": args.arm64_provenance,
        "aar_main": args.arm64_aar,
        "aar_legacy": args.arm64_aar_legacy,
        "sums": args.arm64_sums,
        "receipts": list(args.arm64_receipt or []),
    }
    x86 = {
        "record": args.x86_record,
        "provenance": args.x86_provenance,
        "aar_main": args.x86_aar,
        "aar_legacy": args.x86_aar_legacy,
        "sums": args.x86_sums,
        "receipts": list(args.x86_receipt or []),
        "repository": None,
    }
    explicit_arm = any(arm[key] for key in ("manifest", "provenance", "aar_main", "aar_legacy", "sums"))
    explicit_x86 = any(x86[key] for key in ("record", "provenance", "aar_main", "aar_legacy", "sums"))
    if args.arm64_bundle and explicit_arm:
        problems.append("use either --arm64-bundle or the explicit --arm64-* paths, not both")
    if args.x86_bundle and explicit_x86:
        problems.append("use either --x86-bundle or the explicit --x86-* paths, not both")
    try:
        if args.arm64_bundle:
            arm = discover_bundle(PRIMARY_ABI, args.arm64_bundle)
            arm["receipts"] = list(args.arm64_receipt or [])
        elif not explicit_arm:
            problems.append("the ARM64 producer materials are required (--arm64-bundle DIR or all of "
                            "--arm64-manifest/--arm64-provenance/--arm64-aar/--arm64-aar-legacy)")
        if args.x86_bundle:
            x86 = discover_bundle(ADDITIONAL_ABI, args.x86_bundle)
            x86["receipts"] = list(args.x86_receipt or [])
        elif not explicit_x86:
            problems.append("the x86_64 producer materials are required (--x86-bundle DIR or all of "
                            "--x86-record/--x86-provenance/--x86-aar/--x86-aar-legacy)")
    except BindError as exc:
        problems.extend(exc.problems)
    if problems:
        raise BindError(problems)
    return arm, x86


# ---------------------------------------------------------------------------
# the command
# ---------------------------------------------------------------------------


def _result_base(write):
    return {
        "schema_version": 1,
        "command": "bind",
        "mode": "write" if write else "preview",
        "status": "rejected",
        "problems": [],
        "next": [],
        "root": {"head": None, "commit": None, "wrote": False},
        "client": {"head": None, "commit": None, "wrote": False},
        "selector_proof": {"status": "unknown"},
    }


def _reject(result, problems, next_steps=None):
    result["status"] = "rejected"
    result["problems"] = list(problems)
    result["next"] = list(next_steps or [])
    return result


def _pending_result(result, pending, arm_materials, x86_materials, head):
    result["status"] = "pending-production"
    result["problems"] = []
    result["next"] = list(pending) + [
        "Commit/freeze the candidate tree, then dispatch %s and %s at that commit with "
        "producer_run_id empty (both ABI main+legacy profiles need a new producer)."
        % (os.path.basename("android-core-arm64.yml"), os.path.basename("android-core-x86_64.yml")),
        "Download both runs' artifacts with `gh run download <run id> --dir <bundle>` and re-run "
        "`android-libbox-binding.py bind --root . --arm64-bundle <dir> --x86-bundle <dir>`.",
    ]
    if arm_materials:
        result["producer"] = {
            "commit": arm_materials.get("commit"), "run_id": arm_materials.get("run_id"),
            "run_attempt": arm_materials.get("run_attempt"), "version": arm_materials.get("version"),
        }
    result["missing_targets"] = [
        {"abi": PRIMARY_ABI, "workflow": ".github/workflows/android-core-arm64.yml",
         "profiles": ["android-main", "android-legacy"]},
        {"abi": ADDITIONAL_ABI, "workflow": ".github/workflows/android-core-x86_64.yml",
         "profiles": ["android-main", "android-legacy"]},
    ]
    return result


def bind(command, root=".", client_tree=None, arm64=None, x86=None, write=False,
         message=None, client_message=None, now=None):
    """Inspect (and with write=True, advance) the P -> C -> B binding.

    `command` is the loaded android-libbox-binding authority module. Returns a JSON-shaped
    result; refusals are reported in the result, not raised.
    """
    root = os.path.abspath(root or ".")
    client_tree = os.path.abspath(client_tree or os.path.join(root, command.CLIENT_PATH))
    result = _result_base(write)
    arm64 = arm64 or {}
    x86 = x86 or {}

    try:
        head = command.git(root, "rev-parse", "HEAD").strip()
    except command.Failure as exc:
        return _reject(result, [str(exc)])
    result["root"]["head"] = head
    result["client_tree"] = client_tree

    # ---- the committed base binding (never the possibly half-written worktree copy) ----------
    try:
        binding_raw = command.git(root, "cat-file", "blob", "HEAD:" + command.BINDING_PATH, binary=True)
    except command.Failure as exc:
        return _reject(result, ["the binding is not committed at HEAD: %s" % exc])
    try:
        base_binding = json.loads(binding_raw.decode("utf-8"))
    except (UnicodeDecodeError, ValueError) as exc:
        return _reject(result, ["the binding at HEAD is not valid JSON: %s" % exc])
    shape = command.binding_shape(base_binding)
    if shape:
        return _reject(result, ["the binding at HEAD is not well formed: " + "; ".join(shape)])
    if not isinstance(base_binding.get("producer"), dict) or not isinstance(base_binding.get("consumer"), dict):
        return _reject(result, ["the binding at HEAD has no producer/consumer objects"])

    # ---- worktree dirtiness: only the files bind owns may differ from HEAD ------------------
    problems = []
    allowed = {command.BINDING_PATH, command.SOURCE_LOCK_PATH, command.CLIENT_PATH}
    try:
        status_out = command.git(root, "status", "--porcelain", "--untracked-files=no")
    except command.Failure as exc:
        return _reject(result, [str(exc)])
    dirty = []
    for line in status_out.splitlines():
        if not line.strip():
            continue
        path = line[3:].strip()
        if " -> " in path:
            path = path.split(" -> ", 1)[1].strip()
        if path not in allowed:
            dirty.append(path)
    if dirty:
        return _reject(result, [
            "the root worktree has changes outside the binding files (%s); commit or stash them "
            "first so the binding commit describes a frozen candidate" % ", ".join(dirty[:10])
        ])
    try:
        client_status = command.git(client_tree, "status", "--porcelain", "--untracked-files=no")
    except command.Failure as exc:
        return _reject(result, ["the Android client checkout %s is not a git checkout: %s"
                                % (client_tree, exc)])
    client_dirty = []
    for line in client_status.splitlines():
        if not line.strip():
            continue
        path = line[3:].strip()
        if path != command.LOCK_NAME:
            client_dirty.append(path)
    if client_dirty:
        return _reject(result, [
            "the clients/android worktree has changes outside %s (%s); commit or stash them first"
            % (command.LOCK_NAME, ", ".join(client_dirty[:10]))
        ])

    # ---- the existing chain must be intact; bind advances it, it does not repair it ----------
    base_problems = _base_chain_problems(command, root, client_tree, base_binding)
    if base_problems:
        return _reject(result, base_problems, [
            "repair the currently bound consumer chain first: `git -C clients/android checkout "
            "<binding consumer>` and run `android-libbox-binding.py preflight --client-tree "
            "clients/android`; bind will not build on an inconsistent base."
        ])
    # bind only manages the reviewed dual-ABI shape; refuse to silently drop any other record.
    unsupported = []
    for entry in base_binding.get("additional_producers") or []:
        if not isinstance(entry, dict) or entry.get("abi") != ADDITIONAL_ABI:
            unsupported.append((entry or {}).get("abi") if isinstance(entry, dict) else repr(entry))
            continue
        if entry.get("lock_keys") not in (None, X86_LOCK_KEY_MAP):
            return _reject(result, [
                "the existing x86_64 producer records non-canonical lock_keys %r; bind writes the "
                "canonical X8664 keys and will not guess another mapping" % entry.get("lock_keys")
            ])
    if unsupported:
        return _reject(result, [
            "the binding declares additional producers bind does not manage (%r); bind only "
            "supports the reviewed arm64 primary + one x86_64 additional shape" % unsupported
        ])

    try:
        client_head = command.git(client_tree, "rev-parse", "HEAD").strip()
    except command.Failure as exc:
        return _reject(result, [str(exc)])
    result["client"]["head"] = client_head
    result["client"]["previous"] = base_binding["consumer"]["commit"]

    # ---- release version and NDK pin ----------------------------------------------------------
    try:
        with open(os.path.join(root, "release", "JIEJIE_VERSION"), encoding="utf-8") as handle:
            release_version = handle.read().strip()
    except OSError as exc:
        return _reject(result, ["release/JIEJIE_VERSION is not readable: %s" % exc])
    if not VERSION_RE.match(release_version):
        return _reject(result, ["release/JIEJIE_VERSION %r is not an X.Y.Z version" % release_version])
    result["version"] = release_version
    client_ndk = command.ndk_pin(client_tree)
    if not client_ndk:
        return _reject(result, ["no ndkVersion in %s/gradle.properties; the AAR toolchain cannot be "
                                "tied to the client tree" % client_tree])

    # ---- producer materials -------------------------------------------------------------------
    materials, problems, pending = validate_materials(command, arm64, x86, release_version,
                                                       client_ndk, now)
    if problems:
        return _reject(result, problems, [
            "the producer materials are not a consistent real producer record; re-download both "
            "runs with `gh run download` and re-run bind."
        ])
    if pending:
        return _pending_result(result, pending, None, None, head)
    arm = materials["arm64"]
    x86m = materials["x86_64"]
    result["producer"] = {
        "arm64": {"commit": arm["commit"], "run_id": arm["run_id"],
                  "run_attempt": arm["run_attempt"], "version": arm["version"]},
        "x86_64": {"commit": x86m["commit"], "run_id": x86m["run_id"],
                   "run_attempt": x86m["run_attempt"], "version": x86m["version"]},
    }
    evidence = evidence_summary(materials)
    result["evidence"] = evidence

    # ---- the producer tree and the candidate tree must have identical AAR build inputs ------
    try:
        current_source, source_entries = command.input_digest(root, "HEAD")
        current_full, full_entries = command.input_digest(root, "HEAD", client_tree)
    except command.Failure as exc:
        return _reject(result, [str(exc)])
    result["build_inputs"] = {
        "source_digest": current_source, "source_count": len(source_entries),
        "digest": current_full, "count": len(full_entries), "ndk_version": client_ndk,
    }
    pending_inputs = []
    for label, commit, producer_ndk in (("arm64", arm["commit"], arm["ndk_version"]),
                                        ("x86_64", x86m["commit"], x86m["ndk_version"])):
        missing = _git_returncode(root, "cat-file", "-e", commit + "^{commit}").returncode != 0
        if missing:
            return _reject(result, [
                "the %s producer commit %s is not in this clone; fetch the full history "
                "(actions/checkout fetch-depth: 0 / `git fetch --unshallow`) and retry"
                % (label, commit)
            ])
        try:
            producer_source, producer_full = _producer_tree_digests(
                command, root, commit, producer_ndk, client_tree)
        except command.Failure as exc:
            return _reject(result, ["cannot recompute the %s producer's build inputs: %s" % (label, exc)])
        if producer_source != current_source or producer_full != current_full:
            pending_inputs.append(
                "the %s producer commit %s was built from other AAR inputs (source %s, full %s) "
                "than this candidate tree (source %s, full %s); it cannot authorise these bytes"
                % (label, commit[:12], producer_source[:12], producer_full[:12],
                   current_source[:12], current_full[:12])
            )
    if pending_inputs:
        return _pending_result(result, pending_inputs, arm, x86m, head)

    # ---- trusted production evidence is a hard contract for --write ----------------------------
    if write and not evidence["verified"]:
        result["write_allowed"] = False
        result["preview_only"] = False
        return _reject(result, _evidence_write_problems(evidence), [
            "Supply BOTH ABIs' GitHub run and artifacts receipts (for example the output of "
            "`gh run view <id> --repo <owner>/<repo> --json databaseId,attempt,headSha,"
            "workflowPath,status,conclusion` and `gh api repos/<owner>/<repo>/actions/runs/<id>/artifacts`) "
            "with --arm64-receipt/--x86-receipt, or pass --fetch-evidence so bind reads them from "
            "the GitHub API itself. Re-run with --write only after the evidence is verified.",
        ])
    result["write_allowed"] = bool(evidence["verified"])
    result["preview_only"] = False

    # ---- the client lock ----------------------------------------------------------------------
    try:
        lock_raw = command.git(client_tree, "cat-file", "blob", "HEAD:" + command.LOCK_NAME, binary=True)
        existing_lock = lock_raw.decode("utf-8")
    except (command.Failure, UnicodeDecodeError):
        try:
            lock_raw = command.git(client_tree, "cat-file", "blob",
                                   "%s:%s" % (base_binding["consumer"]["commit"], command.LOCK_NAME),
                                   binary=True)
            existing_lock = lock_raw.decode("utf-8")
        except (command.Failure, UnicodeDecodeError):
            existing_lock = None
    new_values = lock_values_from_binding(build_binding(
        base_binding, materials,
        {"source_digest": current_source, "source_count": len(source_entries),
         "digest": current_full, "count": len(full_entries)},
        client_head, ""))
    try:
        lock_text = render_lock(existing_lock, new_values)
    except ValueError as exc:
        return _reject(result, ["cannot update %s: %s" % (command.LOCK_NAME, exc)])
    lock_bytes = lock_text.encode("utf-8")
    lock_digest = command.sha256_bytes(lock_bytes)
    previous_values = {}
    if existing_lock:
        tmp = _properties_from_bytes(existing_lock.encode("utf-8"), "the client lock", []) or {}
        previous_values = tmp
    changed_keys = [key for key in LOCK_KEY_ORDER if previous_values.get(key, "") != new_values[key]]
    result["lock"] = {"changed_keys": changed_keys, "sha256": lock_digest}

    # If this client HEAD already carries the lock (an earlier run completed C, or a resume
    # after the client commit), reuse C; otherwise preview says a new client commit is needed.
    lock_at_head = None
    try:
        lock_at_head = command.git(client_tree, "cat-file", "blob", "HEAD:" + command.LOCK_NAME, binary=True)
    except command.Failure:
        lock_at_head = None
    client_needs_commit = lock_at_head != lock_bytes

    # ---- binding document for the current client HEAD (preview) ------------------------------
    document_at_head = build_binding(
        base_binding, materials,
        {"source_digest": current_source, "source_count": len(source_entries),
         "digest": current_full, "count": len(full_entries)},
        client_head, lock_digest)
    binding_text_at_head = _dump_json(document_at_head)

    # selector proof never gets written; evaluate what the post-bind tree will have
    proof_state, proof_problems = command.selector_proof_state(root, document_at_head)
    result["selector_proof"] = {"status": proof_state, "problems": proof_problems}
    local_proof_state = _local_proof_state(command, root, document_at_head, proof_state)
    if local_proof_state != proof_state:
        result["selector_proof"]["local_status"] = local_proof_state
    proof_tag_problems = []
    if local_proof_state == "valid":
        proof_tag_problems = _proof_tag_problems(command, document_at_head.get("selector_proof"), arm, x86m)

    root_needs_commit = True
    try:
        current_binding_blob = command.git(root, "cat-file", "blob", "HEAD:" + command.BINDING_PATH, binary=True)
        current_source_lock = json.loads(command.git(root, "show", "HEAD:" + command.SOURCE_LOCK_PATH))
        pinned = {entry.get("path"): entry.get("pinned")
                  for entry in current_source_lock.get("clients", [])}
        current_gitlink = command.git(root, "rev-parse", "HEAD:" + command.CLIENT_PATH).strip()
        root_needs_commit = not (
            current_binding_blob == binding_text_at_head.encode("utf-8")
            and current_gitlink == client_head
            and pinned.get(command.CLIENT_PATH) == client_head
            and not client_needs_commit
        )
    except (command.Failure, ValueError, OSError):
        root_needs_commit = True

    if proof_tag_problems and local_proof_state == "valid":
        # Do not advance a binding whose "valid" proof contradicts the producer it would name.
        return _reject(result, proof_tag_problems, [
            "re-emit the selector coverage proof from the binding workflow's real covers and adopt "
            "it with `record-coverage --proof <file> --fetch-evidence` (or remove selector_proof) "
            "and retry bind."
        ])

    # ---- preview -----------------------------------------------------------------------------
    if not write:
        result["client"]["would_commit"] = client_needs_commit
        result["root"]["would_commit"] = root_needs_commit
        if client_needs_commit:
            result["client"]["commit"] = None
            result["client"]["proposed"] = "new commit on top of %s" % client_head
        else:
            result["client"]["commit"] = client_head
        if root_needs_commit:
            result["root"]["commit"] = None
        else:
            result["root"]["commit"] = head
        result["changes"] = {
            "lock_keys": changed_keys,
            "binding_fields": _diff_documents(base_binding, document_at_head),
        }
        if evidence["verified"]:
            result["status"] = ("would-bind" if (client_needs_commit or root_needs_commit)
                                else "up-to-date")
            result["write_allowed"] = True
            result["preview_only"] = False
        else:
            result["status"] = "unverified-preview"
            result["write_allowed"] = False
            result["preview_only"] = True
        next_steps = []
        if not evidence["verified"]:
            next_steps.append(
                "Offline preview only: trusted production evidence for both ABIs is missing or "
                "incomplete, so --write is blocked and this is NOT a verified production chain. "
                "Re-run with --fetch-evidence or supply both ABIs' GitHub run + artifacts receipts "
                "(--arm64-receipt/--x86-receipt) and preview again."
            )
        elif result["status"] == "would-bind":
            next_steps.append("Re-run with --write to commit the client lock C and then the root "
                              "binding/gitlink B; preview itself changes nothing.")
        proof_step = _proof_next_step(proof_state)
        if proof_step:
            next_steps.append(proof_step)
        result["next"] = next_steps
        return result

    # ---- phase 1: client lock commit C --------------------------------------------------------
    if client_needs_commit:
        try:
            _atomic_write(os.path.join(client_tree, command.LOCK_NAME), lock_bytes)
            command.git(client_tree, "add", "--", command.LOCK_NAME)
            client_msg = client_message or DEFAULT_CLIENT_MESSAGE.format(
                version=arm["version"], commit=arm["commit"][:12])
            command.git(client_tree, "commit", "-q", "-m", client_msg, "--", command.LOCK_NAME)
            result["client"]["wrote"] = True
        except command.Failure as exc:
            result["status"] = "rejected"
            result["problems"] = [
                "the client lock was prepared but committing C failed: %s; the clients/android "
                "worktree now holds the generated lock. Fix the error and re-run bind --write "
                "to resume from this point." % exc
            ]
            return result
        client_head = command.git(client_tree, "rev-parse", "HEAD").strip()
        result["client"]["head"] = client_head
    result["client"]["commit"] = client_head
    # Read back the committed lock from Git, not from the filesystem.
    try:
        committed_lock = command.git(client_tree, "cat-file", "blob",
                                     "%s:%s" % (client_head, command.LOCK_NAME), binary=True)
    except command.Failure as exc:
        return _reject(result, ["the committed client lock cannot be read back: %s" % exc])
    if command.sha256_bytes(committed_lock) != lock_digest:
        return _reject(result, [
            "the committed client lock %s:%s is %s, not the generated %s"
            % (client_head, command.LOCK_NAME, command.sha256_bytes(committed_lock), lock_digest)
        ])
    result["client"]["lock_sha256"] = lock_digest

    # ---- phase 2: root binding + source-lock + gitlink commit B --------------------------------
    document = build_binding(
        base_binding, materials,
        {"source_digest": current_source, "source_count": len(source_entries),
         "digest": current_full, "count": len(full_entries)},
        client_head, lock_digest)
    binding_text = _dump_json(document)
    try:
        source_lock = json.loads(command.git(root, "show", "HEAD:" + command.SOURCE_LOCK_PATH))
    except (command.Failure, ValueError) as exc:
        return _reject(result, ["release/source-lock.json is not readable JSON at HEAD: %s" % exc])
    changed_lock_entries = 0
    found_client_entry = False
    for entry in source_lock.get("clients", []):
        if isinstance(entry, dict) and entry.get("path") == command.CLIENT_PATH:
            found_client_entry = True
            if entry.get("pinned") != client_head:
                entry["pinned"] = client_head
                changed_lock_entries += 1
    if not found_client_entry:
        return _reject(result, ["release/source-lock.json has no clients/android entry to pin"])
    source_lock_text = json.dumps(source_lock, indent=2, ensure_ascii=False) + "\n"

    try:
        _atomic_write(os.path.join(root, command.BINDING_PATH), binding_text.encode("utf-8"))
        _atomic_write(os.path.join(root, command.SOURCE_LOCK_PATH), source_lock_text.encode("utf-8"))
        command.git(root, "add", "--", command.BINDING_PATH, command.SOURCE_LOCK_PATH)
        command.git(root, "update-index", "--add", "--cacheinfo",
                    "160000,%s,%s" % (client_head, command.CLIENT_PATH))
        staged = _git_returncode(root, "diff", "--cached", "--quiet",
                                 "--", command.BINDING_PATH, command.SOURCE_LOCK_PATH, command.CLIENT_PATH)
        if staged.returncode != 0:
            commit_message = message or DEFAULT_ROOT_MESSAGE.format(
                version=arm["version"], commit=arm["commit"][:12])
            command.git(root, "commit", "-q", "-m", commit_message)
            result["root"]["wrote"] = True
        new_root_head = command.git(root, "rev-parse", "HEAD").strip()
    except command.Failure as exc:
        result["status"] = "partial"
        result["problems"] = [
            "the client lock commit C=%s exists, but committing the root binding B failed: %s. "
            "Re-run bind --write with the same materials: it reuses C and only creates B."
            % (client_head, exc)
        ]
        return result
    result["root"]["commit"] = new_root_head
    result["root"]["head"] = new_root_head

    # ---- readback from Git and strict verification --------------------------------------------
    problems = []
    try:
        readback_lock = command.git(client_tree, "cat-file", "blob",
                                    "%s:%s" % (client_head, command.LOCK_NAME), binary=True)
        readback_binding = command.git(root, "cat-file", "blob",
                                       "%s:%s" % (new_root_head, command.BINDING_PATH), binary=True)
        readback_source_lock = json.loads(command.git(root, "show", new_root_head + ":" + command.SOURCE_LOCK_PATH))
        readback_pinned = {entry.get("path"): entry.get("pinned")
                           for entry in readback_source_lock.get("clients", [])}
        readback_gitlink = command.git(root, "rev-parse",
                                       "%s:%s" % (new_root_head, command.CLIENT_PATH)).strip()
        if command.sha256_bytes(readback_lock) != lock_digest:
            problems.append("the committed client lock does not read back as the generated lock")
        if readback_binding != binding_text.encode("utf-8"):
            problems.append("the committed binding does not read back as the generated binding")
        if readback_gitlink != client_head:
            problems.append("the committed gitlink %s is not C=%s" % (readback_gitlink, client_head))
        if readback_pinned.get(command.CLIENT_PATH) != client_head:
            problems.append("release/source-lock.json at B pins %r, not C=%s"
                            % (readback_pinned.get(command.CLIENT_PATH), client_head))
    except (command.Failure, ValueError) as exc:
        problems.append("readback of the committed objects failed: %s" % exc)

    result["root"]["gitlink"] = client_head
    result["root"]["binding_sha256"] = command.sha256_bytes(binding_text.encode("utf-8"))
    result["root"]["source_lock_pinned"] = client_head

    # Static chain (preflight; it runs verify's structure/lock/input checks on HEAD == B).
    try:
        import io
        captured = io.StringIO()
        saved = sys.stdout
        sys.stdout = captured
        try:
            state = command.preflight(root, os.path.join(root, command.BINDING_PATH), client_tree)
        finally:
            sys.stdout = saved
        result["preflight"] = {"status": state.get("status"), "problems": state.get("problems") or []}
        if state.get("status") != "bound":
            problems.append("preflight after the commit is %s: %s"
                            % (state.get("status"), "; ".join(state.get("problems") or [])))
        result["selector_proof"] = state.get("selector_proof") or result["selector_proof"]
    except Exception as exc:  # a verification crash must not read as success
        problems.append("preflight could not run after the commit: %s: %s" % (type(exc).__name__, exc))

    # Full producer-byte verification against the downloaded materials.
    try:
        import io
        captured = io.StringIO()
        saved = sys.stdout
        sys.stdout = captured
        try:
            failures = command.verify(
                root, os.path.join(root, command.BINDING_PATH), client_tree,
                arm64.get("manifest"), arm64.get("aar_main"), arm64.get("aar_legacy"), arm["commit"])
        finally:
            sys.stdout = saved
        result["verify"] = {"failures": list(failures)}
        if failures:
            problems.append("strict verify reported %d failure(s): %s"
                            % (len(failures), "; ".join(failures[:5])))
    except Exception as exc:
        problems.append("strict verify could not run after the commit: %s: %s" % (type(exc).__name__, exc))

    # Additional ABI with its record/provenance/payload bytes.
    try:
        x86_block = next(entry for entry in document.get("additional_producers") or []
                         if entry.get("abi") == ADDITIONAL_ABI)
        abi_problems, _notes = command._abi_helper().verify_additional_producers(
            document, _properties_from_bytes(lock_bytes, "the generated lock", []) or {},
            record_paths={ADDITIONAL_ABI: x86.get("record")},
            provenance_paths={ADDITIONAL_ABI: x86.get("provenance")},
            payload_paths={ADDITIONAL_ABI + "/" + command.MAIN_VARIANT: x86.get("aar_main"),
                           ADDITIONAL_ABI + "/" + command.LEGACY_VARIANT: x86.get("aar_legacy")})
        result["verify"]["additional_abi_problems"] = list(abi_problems)
        if abi_problems:
            problems.append("the x86_64 producer verification reported problems: %s"
                            % "; ".join(abi_problems[:5]))
    except Exception as exc:
        problems.append("the x86_64 producer verification could not run: %s: %s"
                        % (type(exc).__name__, exc))

    # The lock-vs-manifest checker keeps its own tag/ABI/digest contract.
    try:
        checker = _load_checker()
        import io
        captured = io.StringIO()
        saved = sys.stdout
        sys.stdout = captured
        try:
            checker_result = checker.run(arm64.get("manifest"), os.path.join(client_tree, command.LOCK_NAME),
                                         arm64.get("aar_main"), arm64.get("aar_legacy"), arm["commit"])
        finally:
            sys.stdout = saved
        result["verify"]["lock_vs_manifest"] = "pass" if checker_result == 0 else "fail"
        if checker_result != 0:
            problems.append("the lock-vs-manifest checker reported failure after the commit")
    except Exception as exc:
        problems.append("the lock-vs-manifest checker could not run: %s: %s" % (type(exc).__name__, exc))

    result["writes"] = {"client": "committed" if result["client"]["wrote"] else "already",
                        "root": "committed" if result["root"]["wrote"] else "already"}
    if problems:
        result["status"] = "written-unverified"
        result["problems"] = problems
        result["next"] = [
            "C=%s and B=%s were created but the post-commit verification failed; do not push "
            "them. Inspect the reported failure, fix the materials, or reset both repos to "
            "their pre-bind commits." % (client_head, new_root_head)
        ]
        return result
    result["status"] = "bound"
    result["problems"] = []
    next_steps = []
    proof_step = _proof_next_step(proof_state)
    if proof_step:
        next_steps.append(proof_step)
    if result["client"]["wrote"]:
        next_steps.append("Push the Android client commit C=%s to the client repository before "
                          "pushing the root commit B (its gitlink names C)." % client_head)
    if result["root"]["wrote"]:
        next_steps.append("Review and push the root binding commit B=%s; bind itself never pushes."
                          % new_root_head)
    if not next_steps:
        next_steps.append("Nothing moved: run `android-libbox-binding.py preflight --require-bound "
                          "--client-tree clients/android` for the release gate.")
    result["next"] = next_steps
    return result


def _atomic_write(path, data):
    """Write bytes through a sibling temp file and os.replace so a crash cannot truncate."""
    directory = os.path.dirname(os.path.abspath(path))
    temp = os.path.join(directory, ".%s.bind-tmp" % os.path.basename(path))
    with open(temp, "wb") as handle:
        handle.write(data)
    os.replace(temp, path)


def _load_checker():
    import importlib.util
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                        "check-android-client-libbox-lock.py")
    name = "check_android_client_libbox_lock_e06"
    module = sys.modules.get(name)
    if module is not None and getattr(module, "__file__", None) == path:
        return module
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


def _gh_api_json(endpoint):
    """GET one GitHub API endpoint with the authenticated `gh` CLI (strictly read-only)."""
    try:
        result = subprocess.run(["gh", "api", endpoint], capture_output=True, text=True,
                                encoding="utf-8", errors="replace", timeout=120)
    except FileNotFoundError:
        raise BindError([
            "gh is not installed; --fetch-evidence needs the authenticated GitHub CLI "
            "(`gh api` read-only), or supply saved --arm64-receipt/--x86-receipt files"
        ])
    except subprocess.TimeoutExpired:
        raise BindError(["gh api %s timed out; --fetch-evidence could not complete" % endpoint])
    if result.returncode != 0:
        raise BindError(["gh api %s failed: %s" % (endpoint, (result.stderr or "").strip()[:400])])
    try:
        return json.loads(result.stdout)
    except ValueError as exc:
        raise BindError(["gh api %s did not return JSON: %s" % (endpoint, exc)])


def fetch_run_evidence(repository, run_id):
    """Read one producer run's GitHub API run object and complete artifacts list.

    These are the SAME authoritative fields an operator would save from `gh run view` and
    `gh api repos/.../actions/runs/<id>/artifacts`: run id, attempt, head SHA, workflow
    path, status, conclusion, and for every artifact its id/name/expiry/size/digest.
    """
    if not repository or not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", str(repository)):
        raise BindError(["no owner/repo available for --fetch-evidence: %r" % repository])
    if not str(run_id).isdigit():
        raise BindError(["--fetch-evidence needs a numeric run id: %r" % run_id])
    base = "repos/%s/actions/runs/%s" % (repository, run_id)
    run = _gh_api_json(base)
    artifacts = []
    page = 1
    while page <= 20:
        document = _gh_api_json(base + "/artifacts?per_page=100&page=%d" % page)
        items = document.get("artifacts") if isinstance(document, dict) else None
        if not isinstance(items, list):
            raise BindError(["gh api %s/artifacts returned no artifacts list" % base])
        artifacts.extend(items)
        total = document.get("total_count", len(artifacts))
        if len(items) < 100 or len(artifacts) >= int(total):
            break
        page += 1
    return [run, {"total_count": len(artifacts), "artifacts": artifacts}]


def fetch_evidence_for_specs(arm64, x86):
    """Read the repository and both run ids from the producer materials for --fetch-evidence."""
    problems = []
    manifest = _load_json(arm64.get("manifest"),
                          "the ARM64 producer manifest for --fetch-evidence", problems) or {}
    record = _read_properties(x86.get("record"),
                              "the x86_64 BUILD-RECORD.txt for --fetch-evidence", problems) or {}
    if problems:
        raise BindError(problems)
    workflow_ref = str(manifest.get("workflow", "")).split("@", 1)[0]
    marker = "/.github/workflows/"
    if marker not in workflow_ref:
        raise BindError(["the ARM64 manifest workflow does not name an owner/repo: %r"
                        % manifest.get("workflow")])
    repository = workflow_ref.split(marker, 1)[0]
    arm_run = str(manifest.get("run_id", ""))
    x86_run = str(record.get("run_id", ""))
    if not arm_run.isdigit() or not x86_run.isdigit():
        raise BindError(["--fetch-evidence needs numeric run ids from both producer records: %r/%r"
                         % (arm_run, x86_run)])
    return repository, arm_run, x86_run


def artifacts_from_documents(documents):
    """Every artifact object found in fetched GitHub artifacts-list documents."""
    found = []
    for document in documents or []:
        if isinstance(document, dict) and isinstance(document.get("artifacts"), list):
            found.extend(document["artifacts"])
    return found


def _gh_download(endpoint, destination):
    """Stream one read-only GitHub API download (artifact zip) to a sibling temp file."""
    part = destination + ".part"
    os.makedirs(os.path.dirname(os.path.abspath(destination)), exist_ok=True)
    try:
        with open(part, "wb") as handle:
            result = subprocess.run(["gh", "api", endpoint], stdout=handle,
                                    stderr=subprocess.PIPE, timeout=600)
    except FileNotFoundError:
        raise BindError(["gh is not installed; --fetch-evidence needs the authenticated GitHub CLI"])
    except subprocess.TimeoutExpired:
        raise BindError(["gh api %s timed out while downloading the artifact zip" % endpoint])
    if result.returncode != 0:
        if os.path.exists(part):
            os.remove(part)
        raise BindError([
            "gh api %s failed: %s"
            % (endpoint, (result.stderr or b"").decode("utf-8", "replace").strip()[:400])
        ])
    os.replace(part, destination)


def fetch_artifact_zips(repository, artifacts, directory):
    """Download each non-expired artifact's zip into directory/<artifact-name>.zip.

    An existing cached zip is reused only when its sha256 equals the GitHub API digest.
    Skipped (expired / invalid-id) entries are left to receipt validation, which rejects them.
    """
    os.makedirs(directory, exist_ok=True)
    result = {}
    for artifact in artifacts or []:
        if not isinstance(artifact, dict):
            continue
        name = str(artifact.get("name") or "")
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", name):
            raise BindError(["the GitHub artifacts list carries an unusable artifact name: %r" % name])
        if artifact.get("expired") is not False:
            continue
        artifact_id = artifact.get("id")
        if not isinstance(artifact_id, int) or isinstance(artifact_id, bool) or artifact_id <= 0:
            continue
        target = os.path.join(directory, name + ".zip")
        expected = str(artifact.get("digest") or "")
        if os.path.isfile(target) and expected.startswith("sha256:") \
                and "sha256:" + _sha256_file(target) == expected:
            result[name] = target
            continue
        _gh_download("repos/%s/actions/artifacts/%s/zip" % (repository, artifact_id), target)
        result[name] = target
    return result


def artifact_zips_in_directory(directory):
    """Map <artifact-name> -> <directory>/<artifact-name>.zip for offline `--artifact-zip-dir`."""
    if not os.path.isdir(directory):
        raise BindError(["--artifact-zip-dir %s is not a directory" % directory])
    result = {}
    for filename in sorted(os.listdir(directory)):
        full = os.path.join(directory, filename)
        if filename.endswith(".zip") and os.path.isfile(full):
            result[filename[:-4]] = full
    if not result:
        raise BindError(["--artifact-zip-dir %s contains no <artifact-name>.zip files" % directory])
    return result


# ---------------------------------------------------------------------------
# CLI
# ---------------------------------------------------------------------------


def add_arguments(parser):
    parser.add_argument("--root", default=".")
    parser.add_argument("--client-tree", default=None,
                        help="the clients/android checkout (defaults to <root>/clients/android)")
    parser.add_argument("--arm64-bundle", default=None,
                        help="a gh-run-download directory for the ARM64 producer run")
    parser.add_argument("--x86-bundle", default=None,
                        help="a gh-run-download directory for the x86_64 producer run")
    parser.add_argument("--arm64-manifest", default=None)
    parser.add_argument("--arm64-provenance", default=None)
    parser.add_argument("--arm64-aar", default=None, help="the ARM64 main libbox.aar")
    parser.add_argument("--arm64-aar-legacy", default=None, help="the ARM64 legacy libbox-legacy.aar")
    parser.add_argument("--arm64-sums", default=None, help="defaults to the records dir SHA256SUMS.txt")
    parser.add_argument("--x86-record", default=None, help="the x86_64 BUILD-RECORD.txt")
    parser.add_argument("--x86-provenance", default=None)
    parser.add_argument("--x86-aar", default=None, help="the x86_64 main libbox.aar")
    parser.add_argument("--x86-aar-legacy", default=None, help="the x86_64 legacy libbox-legacy.aar")
    parser.add_argument("--x86-sums", default=None, help="defaults to the records dir SHA256SUMS.txt")
    parser.add_argument("--arm64-receipt", action="append", default=[], metavar="FILE",
                        help="GitHub run and/or artifacts JSON for the ARM64 run (both are required "
                             "for --write; repeatable)")
    parser.add_argument("--x86-receipt", action="append", default=[], metavar="FILE",
                        help="GitHub run and/or artifacts JSON for the x86_64 run (both are required "
                             "for --write; repeatable)")
    parser.add_argument("--fetch-evidence", action="store_true",
                        help="read both producer runs' GitHub run + artifacts receipts via the "
                             "authenticated `gh api` at bind time (read-only) and download every "
                             "artifact zip to verify its content; the normal evidence path for --write")
    parser.add_argument("--artifact-zip-dir", default=None, metavar="DIR",
                        help="directory of <artifact-name>.zip files (the artifact zips whose "
                             "sha256 must equal the GitHub API digest and whose members must match "
                             "the local extracted bundles); with --fetch-evidence it is also the "
                             "download cache. Required for --write when not fetching evidence")
    parser.add_argument("--write", action="store_true",
                        help="write and commit C then B; without it nothing is changed")
    parser.add_argument("--json", action="store_true", help="print only the structured result")
    parser.add_argument("--message", default=None, help="root commit message")
    parser.add_argument("--client-message", default=None, help="client commit message")
    return parser


def _print_result(result):
    mode = result.get("mode", "preview")
    print("STATUS  %s (%s)" % (result.get("status"), mode))
    root = result.get("root") or {}
    client = result.get("client") or {}
    print("root    head=%s commit=%s wrote=%s" % (root.get("head"), root.get("commit"), root.get("wrote")))
    print("client  head=%s commit=%s wrote=%s" % (client.get("head"), client.get("commit"), client.get("wrote")))
    producer = result.get("producer") or {}
    for label in ("arm64", "x86_64"):
        entry = producer.get(label) or {}
        if entry:
            print("producer %-6s commit=%s run=%s attempt=%s version=%s"
                  % (label, entry.get("commit"), entry.get("run_id"), entry.get("run_attempt"),
                     entry.get("version")))
    inputs = result.get("build_inputs") or {}
    if inputs:
        print("inputs  source=%s (%s) full=%s (%s) ndk=%s"
              % (inputs.get("source_digest"), inputs.get("source_count"), inputs.get("digest"),
                 inputs.get("count"), inputs.get("ndk_version")))
    lock = result.get("lock") or {}
    if lock:
        print("lock    changed_keys=%s sha256=%s"
              % (",".join(lock.get("changed_keys") or []) or "(none)", lock.get("sha256")))
    proof = result.get("selector_proof") or {}
    print("selector_proof=%s" % proof.get("status"))
    evidence = result.get("evidence") or {}
    if evidence:
        print("evidence status=%s verified=%s write_allowed=%s preview_only=%s"
              % (evidence.get("status"), evidence.get("verified"),
                 result.get("write_allowed"), result.get("preview_only")))
    for problem in result.get("problems") or []:
        print("FAIL  %s" % problem)
    for step in result.get("next") or []:
        print("NEXT  %s" % step)


def run(args, authority=None):
    """CLI entry point used by android-libbox-binding.py's `bind` subcommand."""
    if authority is None:
        authority = load_authority()
    write = bool(getattr(args, "write", False))
    result = _result_base(write)
    try:
        arm64, x86 = specs_from_args(args)
    except BindError as exc:
        _reject(result, exc.problems, [
            "supply both ABIs' real producer materials: --arm64-bundle DIR and --x86-bundle DIR "
            "(or the explicit --arm64-*/--x86-* paths)."
        ])
        _emit(result, args)
        return 1
    temp_zip_dir = None
    try:
        if getattr(args, "fetch_evidence", False):
            try:
                repository, arm_run, x86_run = fetch_evidence_for_specs(arm64, x86)
                fetched_arm = fetch_run_evidence(repository, arm_run)
                fetched_x86 = fetch_run_evidence(repository, x86_run)
                arm64["receipts"] = list(arm64.get("receipts") or []) + fetched_arm
                x86["receipts"] = list(x86.get("receipts") or []) + fetched_x86
                zip_dir = getattr(args, "artifact_zip_dir", None)
                if not zip_dir:
                    temp_zip_dir = tempfile.mkdtemp(prefix="android-binding-artifact-zips-")
                    zip_dir = temp_zip_dir
                arm64["artifact_zips"] = fetch_artifact_zips(
                    repository, artifacts_from_documents(fetched_arm), zip_dir)
                x86["artifact_zips"] = fetch_artifact_zips(
                    repository, artifacts_from_documents(fetched_x86), zip_dir)
            except BindError as exc:
                _reject(result, exc.problems + [
                    "--fetch-evidence could not read both producer runs (run, artifacts and "
                    "artifact zip content) from the GitHub API; --write is blocked and nothing "
                    "was changed."
                ], [
                    "Check `gh auth status` and the run ids in the producer records, or save the "
                    "API outputs and zips and pass them with --arm64-receipt/--x86-receipt and "
                    "--artifact-zip-dir.",
                ])
                _emit(result, args)
                return 1
        elif getattr(args, "artifact_zip_dir", None):
            try:
                zips = artifact_zips_in_directory(args.artifact_zip_dir)
            except BindError as exc:
                _reject(result, exc.problems, [
                    "Pass --artifact-zip-dir DIR containing <artifact-name>.zip for every artifact "
                    "(from `gh api repos/<owner>/<repo>/actions/artifacts/<id>/zip`), or use "
                    "--fetch-evidence."
                ])
                _emit(result, args)
                return 1
            arm64["artifact_zips"] = dict(zips)
            x86["artifact_zips"] = dict(zips)
        try:
            result = bind(authority, root=getattr(args, "root", "."),
                          client_tree=getattr(args, "client_tree", None),
                          arm64=arm64, x86=x86, write=write,
                          message=getattr(args, "message", None),
                          client_message=getattr(args, "client_message", None))
        except BindError as exc:
            _reject(result, exc.problems, exc.next)
        except authority.Failure as exc:
            _reject(result, [str(exc)])
    finally:
        if temp_zip_dir:
            shutil.rmtree(temp_zip_dir, ignore_errors=True)
    _emit(result, args)
    if result["status"] in ("bound", "up-to-date"):
        return 0
    return 1


def _emit(result, args):
    if getattr(args, "json", False):
        print(json.dumps(result, indent=2, sort_keys=True, default=str))
    else:
        _print_result(result)


def load_authority(path=None):
    import importlib.util
    path = path or os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                "android-libbox-binding.py")
    name = "android_libbox_binding_authority_e06"
    module = sys.modules.get(name)
    if module is not None and getattr(module, "__file__", None) == path:
        return module
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


def main(argv=None):
    import argparse
    parser = argparse.ArgumentParser(description="Deterministic Android libbox P -> C -> B export")
    add_arguments(parser)
    return run(parser.parse_args(argv), load_authority())


if __name__ == "__main__":
    raise SystemExit(main())
