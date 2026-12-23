#!/usr/bin/env python3
"""Prove the Android client's committed kernel lock belongs to one frozen producer run.

## Why this exists

`check-android-client-libbox-lock.py` answers "does the client lock agree with a manifest".
It cannot answer the question a release reviewer actually asks, because the run that produces the
AARs is a different commit from the release that embeds the client. The Android AAR is NOT
bit-reproducible across kernel commits: its linker flags embed `constant.Version`, whose value
carries the commit (`0.1.59-0e0c2168d`). So the same sources at two different kernel commits yield
two different AAR digests, and a lock committed in one kernel commit can never equal the AAR built
by the *next* one. That is the cycle the previous review reproduced as DEP-01.

This script breaks the cycle by making the PRODUCER an explicit, frozen fact instead of an
accident of whichever commit happens to run last:

    producer P  = kernel commit + run id + run attempt + manifest + exact main/legacy digests
    consumer C  = the clients/android commit whose libbox.lock.properties records P
    binding  B  = release/android-libbox-binding.json, which names P and C and neither is derived
                  from the other

B is committed in the kernel repository. C's gitlink is committed in the kernel repository. P is
immutable once its run exists. No member of the triple is computed from another, so the triple can
be committed in any order that respects "P exists before C, C exists before the gitlink that names
it".

Because P and the release candidate can be different commits, B also carries a digest over the
build-input set that decides the AAR bytes (the `android-core-arm64.yml` path filter, minus the
metadata file that is not a build input). Verification recomputes that digest on the release tree
and fails when it differs: a release may ship P's bytes only while its own AAR inputs are the
inputs P was built from.

## What it verifies

    * B is well formed, names a 40-hex producer commit and a numeric run id;
    * B's consumer commit equals the `clients/android` gitlink AND `release/source-lock.json`;
    * the client lock at C carries exactly B's producer commit and B's two digests;
    * the lock's own content hash is B's `lock_sha256` (so B cannot name a lock that does not exist);
    * when the producer's own records are supplied, the manifest names the same commit, run id and
      digests, and the AAR bytes on disk hash to them;
    * the build-input digest recorded for P equals the one recomputed from P's own tree with the
      NDK in P's own toolchain record (the current tree uses the current consumer's NDK);
    * a selector proof is reusable only for the same candidate/binding/verifier identity and after
      its GitHub run/attempt/job/covers-step and SELECTOR_PROOF_V2 log marker verify. A version
      bump or a client lock version ahead of the old producer is a pending-production state, not
      an invalid record; disagreeing producer/lock version records are invalid.

Usage:

    # static half - needs only the kernel tree (used by the push gate)
    android-libbox-binding.py verify --root . --client-tree <checkout of clients/android at C>

    # full half - needs the producer's downloaded records and payloads
    android-libbox-binding.py verify --root . --client-tree <...> \
        --manifest android-libbox-manifest.json --aar libbox.aar --aar-legacy libbox-legacy.aar

    # what the digest is over, at any revision
    android-libbox-binding.py inputs --root . --rev <rev>

    # cheap first-stage classification: no producer download, no go list dependency graph
    android-libbox-binding.py preflight --root . --client-tree <...> --json
    android-libbox-binding.py preflight --root . --client-tree <...> --require-bound

    # after both `covers --require-native --require-embed` runs pass on a bound tree, emit the
    # proof record from the workflow's own run (it prints SELECTOR_PROOF_V2=<digest> in the job log
    # and uploads the JSON as an artifact). A proof is only reusable after its GitHub run, attempt,
    # job, covers step and log marker verify; without that evidence the covers graph is recomputed.
    android-libbox-binding.py selector-proof --root . --rev HEAD \
        --tags android-main=<comma,tags> --tags android-legacy=<comma,tags> \
        --deps android-main=deps-android-main.json --deps android-legacy=deps-android-legacy.json \
        --run-id <GITHUB_RUN_ID> --run-attempt <GITHUB_RUN_ATTEMPT> \
        --repository <owner>/<repo> --out selector-proof.json

    # adopt an emitted proof into release/android-libbox-binding.json only after its run facts are
    # checked (--fetch-evidence uses `gh`; tests pass a fixture evidence file)
    android-libbox-binding.py record-coverage --root . --proof selector-proof.json --fetch-evidence

    # deterministic P -> C -> B export from real producer materials (preview by default;
    # --write commits the client lock C, then the root binding/gitlink B; never pushes)
    android-libbox-binding.py bind --root . --arm64-bundle <arm64 gh-run-download dir> \
        --x86-bundle <x86_64 gh-run-download dir>            # preview
    android-libbox-binding.py bind --root . --arm64-bundle <...> --x86-bundle <...> \
        --fetch-evidence --write   # --write REQUIRES trusted GitHub run+artifacts evidence
                                   # AND the actual artifact zip content for both ABIs (or saved
                                   # --arm64-receipt/--x86-receipt + --artifact-zip-dir DIR)

    # negative controls
    android-libbox-binding.py selftest
"""
import argparse
import hashlib
import io
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

BINDING_PATH = "release/android-libbox-binding.json"
# The workflow that composes each ABI's build. Both are inputs: the AAR a variant is checked against was
# produced by one of them, and a change to the x86_64 composition is as much a change to the x86_64
# artifact as a change to a Go file. R6 found the selector covered only the arm64 path - harmless in
# that batch because the file had not moved, and a silent hole the moment it did.
WORKFLOW_PATH = ".github/workflows/android-core-arm64.yml"
ADDITIONAL_WORKFLOW_PATH = ".github/workflows/android-core-x86_64.yml"
FFI_CONFIG_PATH = "experimental/libbox/ffi.json"
ANDROID_TOOLCHAIN_SCRIPT = "scripts/ci/android-toolchain.sh"
# The two producer workflows, the sing-ffi project configuration and the pinned toolchain
# installer are all inputs: a change to the Kotlin/NDK selection or to ffi.json changes the
# AAR bytes even when no Go file moved. Everything else under scripts/ and .github/ stays
# out of the digest (release bookkeeping cannot reach the artifact).
BUILD_WORKFLOWS = (WORKFLOW_PATH, ADDITIONAL_WORKFLOW_PATH, FFI_CONFIG_PATH, ANDROID_TOOLCHAIN_SCRIPT)
LOCK_NAME = "libbox.lock.properties"
SOURCE_LOCK_PATH = "release/source-lock.json"
CLIENT_PATH = "clients/android"
BINDING_WORKFLOW_PATH = ".github/workflows/android-libbox-binding.yml"
BINDING_JOB_NAME = "Android libbox binding"
COVERS_STEP_NAME = "Every resolved dependency file is inside the hashed input set"
SELECTOR_PROOF_SCHEMA = 2
SELECTOR_PROOF_MARKER = "SELECTOR_PROOF_V2="



# Metadata files that describe the producer; changing one cannot change the AAR bytes.
METADATA_EXCLUSIONS = [
    BINDING_PATH,
]

SHA_RE = re.compile(r"^[0-9a-f]{40}$")
DIGEST_RE = re.compile(r"^[0-9a-f]{64}$")

MAIN_VARIANT = "android-main"
LEGACY_VARIANT = "android-legacy"

# The labels of the only `verify` checks that are allowed to mean "the structure is valid, but
# this tree's AAR inputs have moved past the frozen producer". Every other FAIL is a real error:
# a wrong consumer, a wrong lock, a forged/mismatched record or a malformed binding.
SOURCE_INPUT_LABEL = "this tree's AAR source inputs are the producer's"
FULL_INPUT_LABEL = "this tree's full AAR build inputs (sources + NDK) are the producer's"
PRODUCER_SOURCE_INPUT_LABEL = "the producer commit hashes to the recorded source input digest"
PRODUCER_FULL_INPUT_LABEL = "the producer commit hashes to the recorded input digest"
VERSION_TREE_LABEL = "the binding version is release/JIEJIE_VERSION"
VERSION_LOCK_LABEL = "the client lock pins the bound version"
ADDITIONAL_ABI_LABEL = "every additional ABI producer is structurally valid and pinned by the client lock"
NATIVE_SUFFIXES = (".c", ".h", ".hh", ".hpp", ".inc", ".cc", ".cpp", ".cxx", ".s", ".sx", ".syso")
# A producer's own digest recomputation is a record self-consistency check: a failure there is a
# forged/stale record (invalid), not a legitimate pending state. Only the current tree's inputs and
# versions may drift ahead of the frozen producer.
PENDING_INPUT_LABELS = frozenset((SOURCE_INPUT_LABEL, FULL_INPUT_LABEL))


class Failure(Exception):
    pass


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def canonical_json(value):
    """One stable byte representation for a JSON value (the digest input for proof records)."""
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True).encode("utf-8")


def git(root, *args, binary=False):
    result = subprocess.run(["git", "-C", root] + list(args), capture_output=True)
    if result.returncode != 0:
        raise Failure(
            "git %s failed in %s: %s" % (" ".join(args), root, result.stderr.decode("utf-8", "replace").strip())
        )
    return result.stdout if binary else result.stdout.decode("utf-8", "replace")


def read_properties(path):
    values = {}
    with open(path, encoding="utf-8", errors="replace") as handle:
        for line in handle:
            line = line.strip()
            if not line or line.startswith("#") or line.startswith("!"):
                continue
            key, sep, value = line.partition("=")
            if sep:
                values[key.strip()] = value.strip()
    return values


def _ndk_pin_text(text):
    for line in text.splitlines():
        stripped = line.strip()
        if stripped.startswith("ndkVersion"):
            _, _, value = stripped.partition("=")
            value = value.strip()
            if value:
                return value
    return None


def ndk_pin(client_tree):
    """The NDK version the client asks for, read from its gradle.properties.

    The AAR is cross-compiled with this NDK, so it is a build input. It is NOT the client commit:
    the client moves for reasons that have nothing to do with the AAR (a lock value, a UI fix), and
    hashing the whole submodule would invalidate a valid producer on every client release. The
    workflow derives the NDK from this same line, so hashing the VALUE keeps the check aligned with
    what actually gets installed.
    """
    path = os.path.join(client_tree, "gradle.properties")
    if not os.path.isfile(path):
        return None
    with open(path, encoding="utf-8", errors="replace") as handle:
        return _ndk_pin_text(handle.read())


def consumer_ndk(client_tree, consumer_commit=None):
    """The current consumer's NDK: the committed gradle.properties value when the blob is available.

    Reading the commit blob instead of a possibly stale working-tree file keeps the current-tree
    digest tied to the bound consumer commit. A plain-directory fixture (no .git) falls back to the
    file on disk.
    """
    if consumer_commit and client_tree and os.path.exists(os.path.join(client_tree, ".git")):
        try:
            text = git(client_tree, "show", "%s:gradle.properties" % consumer_commit)
            value = _ndk_pin_text(text)
            if value:
                return value
        except Failure:
            pass
    return ndk_pin(client_tree)


def producer_ndk(record, label):
    """The NDK a historical producer says it was built with; never take the current client's value."""
    toolchain = record.get("toolchain") if isinstance(record, dict) else None
    if not isinstance(toolchain, dict):
        raise Failure("%s records no toolchain object; its historical NDK is unknown" % label)
    value = str(toolchain.get("ndk_version", "")).strip()
    if not value:
        raise Failure("%s records no toolchain.ndk_version; its historical NDK is unknown" % label)
    return value


def is_build_input(path):
    """Whether a tracked file can change the AAR bytes.

    Fail-closed by construction: everything in the root module is an input except the trees and
    file kinds that provably cannot reach the artifact. The previous version whitelisted `.go` plus
    a couple of files and was caught twice - first by the workflow trigger list missing `box.go`,
    then by `.go` alone missing the cgo sources `common/jni/jni_android.c` and
    `common/certificate/system_android.c` that `go list -deps` reports for both Android profiles.
    A whitelist has to be right every time; this only has to be wrong about an exclusion, and each
    exclusion below is a file kind nothing compiles.

    Excluded: tests and their fixtures, the separate `test/` module, client submodules (the NDK pin
    is hashed separately, by value), the release-chain bookkeeping under `release/`, shell helpers
    under `scripts/`, prose under `docs/` and `KNOWLEDGE/`, and markdown/licence text anywhere.
    Everything else is hashed, so a new kind of source file is covered the day it is added rather
    than the day someone remembers to extend a list.

    `KNOWLEDGE/` is on that list for the same reason as `docs/`, and it cost this session two
    rebinds before it was: a page edit changes bytes no compilation reads, yet it changed the
    digest and forced the binding to be rebuilt. Documentation must not be able to invalidate an
    artifact.
    """
    if path_is_metadata(path):
        return False
    if path in (BINDING_PATH, *BUILD_WORKFLOWS, "release/JIEJIE_VERSION", "go.mod", "go.sum"):
        return True
    if path.endswith("_test.go"):
        return False
    if "/testdata/" in path or path.startswith("testdata/"):
        return False
    if path.lower().endswith((".c", ".h", ".hh", ".hpp", ".inc", ".cc", ".cpp", ".cxx",
                              ".s", ".sx", ".syso")):
        # Native sources are compiled wherever they live; a header under `scripts/` that a cgo file
        # includes changes the artifact just as much as one under `protocol/`.
        return not path.startswith("clients/")
    for prefix in ("test/", "clients/", "release/", "scripts/", "docs/", "e2e/", "KNOWLEDGE/"):
        if path.startswith(prefix):
            return False
    # Other workflows cannot change the AAR: only the ones that compose a build do, and those are
    # re-included by the exact-path test above.
    if path.startswith(".github/") and path not in BUILD_WORKFLOWS:
        return False
    lowered = path.lower()
    if lowered.endswith(".md") or lowered.endswith(".txt"):
        return False
    if lowered.rsplit("/", 1)[-1] in ("license", "licence", "notice", "authors"):
        return False
    if lowered.endswith(".png") or lowered.endswith(".jpg") or lowered.endswith(".gif"):
        return False
    return True


def path_is_metadata(path):
    return path in METADATA_EXCLUSIONS


def input_digest(root, rev, client_tree=None, ndk_version=None):
    """sha256 over `path\\0blobsha` for every tracked file the AAR build depends on, at `rev`.

    `ndk_version` is the explicit NDK value for a historical producer (from its own toolchain
    record). `client_tree` reads the *current* consumer's gradle.properties; it must never be used
    to recompute a producer's historical full digest. Passing both is allowed and the explicit
    `ndk_version` wins.
    """
    raw = git(root, "ls-tree", "-r", "-z", rev, binary=True)
    entries = []
    for record in raw.split(b"\0"):
        if not record:
            continue
        meta, _, raw_path = record.partition(b"\t")
        fields = meta.split(b" ")
        if len(fields) != 3 or fields[1] != b"blob":
            continue
        path = raw_path.decode("utf-8", "replace")
        if not is_build_input(path):
            continue
        entries.append((path, fields[2].decode("ascii")))
    if ndk_version is not None or client_tree:
        if ndk_version is not None:
            value = str(ndk_version).strip()
        else:
            value = ndk_pin(client_tree)
        if not value:
            raise Failure(
                "no NDK version to tie the AAR toolchain to the tree (client_tree=%r, ndk_version=%r)"
                % (client_tree, ndk_version)
            )
        # Synthesized entry: the NDK value, not the client commit.
        entries.append(("clients/android#ndkVersion", sha256_bytes(value.encode("utf-8"))))
    if not entries:
        raise Failure("no input files at %s; the input selection resolved to nothing" % rev)
    entries.sort()
    payload = "".join("%s\0%s\n" % (path, blob) for path, blob in entries).encode("utf-8")
    return sha256_bytes(payload), entries


def _embed_tokens(text):
    """The `//go:embed` tokens in one Go source, parsed exactly as covers(require_embed) does."""
    tokens = []
    for line in text.splitlines():
        stripped = line.strip()
        if not re.match(r"^//go:embed(?:[ \t]+|$)", stripped):
            continue
        pattern = re.sub(r"^//go:embed[ \t]*", "", stripped).strip()
        if not pattern:
            continue
        for token in pattern.split():
            if token.startswith("-"):
                continue
            if len(token) >= 2 and token[0] == token[-1] and token[0] in "'\"":
                token = token[1:-1]
            tokens.append(token)
    return tokens


def selector_inputs_digest(root, rev):
    """Hash ONLY the tracked facts `covers --require-native --require-embed` reads.

    The digest covers:
      * native-suffix paths outside `clients/` (the require-native scan tests exactly this set;
        adding/removing e.g. testdata/probe.c changes the verdict even when it is not a hashed
        build input);
      * the path + blob of every tracked non-test `.go` file that actually carries a parsed
        `//go:embed` directive (a new directive in a scripts/docs/testdata .go file changes the
        verdict, a normal docs/test Go file without one does not);
      * the tracked paths those current directives resolve to (adding/removing a file matched by
        an existing embed pattern changes the target set; an unrelated docs path does not).

    Unrelated tracked paths and their content are deliberately NOT in this digest: adding or
    deleting docs/probe.md, editing docs, adding an ordinary `_test.go` or a plain Go file under
    docs/scripts cannot change the covers result. Those are E02's trigger concern, not proof
    identity. source_digest still separately covers every hashed build input blob.
    """
    raw = git(root, "ls-tree", "-r", "-z", rev, binary=True)
    paths = []
    blobs = {}
    for record in raw.split(b"\0"):
        if not record:
            continue
        meta, sep, raw_path = record.partition(b"\t")
        if not sep:
            continue
        fields = meta.split(b" ")
        if len(fields) != 3:
            continue
        kind, object_id = fields[1], fields[2]
        path = raw_path.decode("utf-8", "replace")
        paths.append(path)
        if kind == b"blob":
            blobs[path] = object_id.decode("ascii")
    paths.sort()
    native_paths = sorted(path for path in paths
                          if path.lower().endswith(NATIVE_SUFFIXES)
                          and not path.startswith("clients/"))
    tracked = paths

    # Find candidate embed-source files without reading every .go blob: git grep returns only
    # files containing the string. The exact directive grammar is then parsed by _embed_tokens.
    grep = subprocess.run(
        ["git", "-C", root, "grep", "-l", "-z", "-F", "-e", "go:embed", rev, "--", "*.go"],
        capture_output=True)
    if grep.returncode == 1:
        candidates = []
    elif grep.returncode == 0:
        candidates = grep.stdout.split(b"\0")
    else:
        raise Failure("git grep for go:embed at %s failed: %s"
                      % (rev, grep.stderr.decode("utf-8", "replace").strip()))
    prefix = rev + ":"
    embed_sources = []
    embed_targets = set()
    seen = set()
    for raw_path in candidates:
        if not raw_path:
            continue
        path = raw_path.decode("utf-8", "replace")
        if path.startswith(prefix):
            path = path[len(prefix):]
        if path in seen or path not in blobs:
            continue
        seen.add(path)
        if not path.endswith(".go") or path.endswith("_test.go"):
            continue
        text = git(root, "show", "%s:%s" % (rev, path))
        tokens = _embed_tokens(text)
        if not tokens:
            continue
        embed_sources.append((path, blobs[path]))
        for token in tokens:
            matches = _embed_matches(tracked, os.path.dirname(path), token)
            if not matches:
                raise Failure(
                    "%s has a //go:embed pattern that resolved no tracked file (%r). Go would "
                    "fail the build; a pass here would mean the scanner, not the tree, is wrong."
                    % (path, token))
            embed_targets.update(matches)
    embed_sources.sort()
    payload = canonical_json({
        "native_paths": native_paths,
        "embed_sources": embed_sources,
        "embed_targets": sorted(embed_targets),
    })
    return sha256_bytes(payload)


def release_version_at(root, rev=None):
    """The release/JIEJIE_VERSION text, either from the worktree (current) or a commit's tree."""
    if rev is None:
        with open(os.path.join(root, "release", "JIEJIE_VERSION"), encoding="utf-8") as handle:
            return handle.read().strip()
    return git(root, "show", "%s:release/JIEJIE_VERSION" % rev).strip()


def binding_identity(binding):
    """The subset of a binding a selector proof is applicable to (everything but the proof itself).

    A covers result is a fact about one tree under one producer/consumer identity. If a later
    binding names another producer run/attempt, another x86 record, another consumer lock or other
    build_inputs, the old result is not reused even when the source digest happens to be unchanged.
    """
    producer = binding.get("producer") or {}
    inputs = binding.get("build_inputs") or {}
    consumer = binding.get("consumer") or {}
    additional = []
    for record in binding.get("additional_producers") or []:
        if not isinstance(record, dict):
            continue
        artifact_record = record.get("record") or record.get("manifest") or {}
        additional.append({
            "abi": record.get("abi"),
            "commit": record.get("commit"),
            "run_id": record.get("run_id"),
            "run_attempt": str(record.get("run_attempt")),
            "version": record.get("version"),
            "record_sha256": artifact_record.get("sha256"),
        })
    additional.sort(key=lambda entry: str(entry.get("abi")))
    return {
        "producer": {
            "commit": producer.get("commit"),
            "run_id": producer.get("run_id"),
            "run_attempt": str(producer.get("run_attempt")),
            "version": producer.get("version"),
        },
        "additional_producers": additional,
        "consumer": {"commit": consumer.get("commit"), "lock_sha256": consumer.get("lock_sha256")},
        "build_inputs": {key: inputs.get(key)
                         for key in ("source_digest", "source_count", "digest", "count")},
    }


def version_drift_state(root, binding, client_tree):
    """Classify version facts as a legitimate pending change vs a contradictory record.

    A new release version and a client lock that already names it are both legitimate reasons the
    old producer no longer applies (the embedded version is an AAR byte input). They are legal
    pending only while the **historical** producer records agree with each other and the two lock
    version keys agree with each other and each is either the old producer version or the current
    tree version. A lock version that is neither, disagreeing primary/x86 version keys, or a
    producer/additional record with another version are record contradictions -> invalid.
    """
    problems = []
    producer = binding.get("producer") or {}
    producer_version = str(producer.get("version", ""))
    try:
        tree_version = release_version_at(root)
    except (OSError, Failure):
        tree_version = ""
    normalized = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+$")
    if not normalized.fullmatch(tree_version):
        problems.append("release/JIEJIE_VERSION %r is not a normalized X.Y.Z version" % tree_version)
    if not normalized.fullmatch(producer_version):
        problems.append("binding producer.version %r is not a normalized X.Y.Z version" % producer_version)
    additional = binding.get("additional_producers") or []
    if not isinstance(additional, list):
        additional = []
    for index, record in enumerate(additional):
        record_version = str(record.get("version", "")) if isinstance(record, dict) else ""
        if record_version != producer_version:
            problems.append("additional_producers[%d].version %r disagrees with the binding producer "
                            "version %r" % (index, record_version, producer_version))

    lock = {}
    lock_path = os.path.join(client_tree, LOCK_NAME) if client_tree else None
    if lock_path and os.path.isfile(lock_path):
        lock = read_properties(lock_path)
    primary_lock = lock.get("coreVersion", "")
    x86_lock = lock.get("coreVersionX8664", "")
    if not primary_lock:
        problems.append("the client lock records no coreVersion")
    if additional:
        if not x86_lock:
            problems.append("the client lock records no coreVersionX8664")
        elif primary_lock and x86_lock != primary_lock:
            problems.append("the client lock version keys disagree: coreVersion=%r coreVersionX8664=%r"
                            % (primary_lock, x86_lock))
    release_bumped = tree_version != producer_version
    lock_versions = [("coreVersion", primary_lock)]
    if additional:
        lock_versions.append(("coreVersionX8664", x86_lock))
    for key, value in lock_versions:
        if not value:
            continue
        if not normalized.fullmatch(str(value)):
            problems.append("the client lock %s=%r is not a normalized X.Y.Z version" % (key, value))
        elif release_bumped and value not in {producer_version, tree_version}:
            problems.append("the client lock %s=%r is neither the producer version %r nor the tree "
                            "version %r" % (key, value, producer_version, tree_version))
    drifted = (tree_version != producer_version
               or any(value != producer_version for _, value in lock_versions if value))
    return {
        "tree_version": tree_version,
        "producer_version": producer_version,
        "lock_version": primary_lock,
        "lock_version_x86_64": x86_lock if additional else None,
        "drift": bool(drifted),
        "allowed": bool(drifted and not problems),
        "problems": problems,
    }


def load_binding(path):
    with open(path, encoding="utf-8") as handle:
        binding = json.load(handle)
    if not isinstance(binding, dict) or binding.get("schema_version") != 1:
        raise Failure("%s is not a schema_version 1 binding" % path)
    return binding


REMOVED_TOOLCHAIN_FIELDS = ("gomobile_version", "gomobile_source", "gomobile")
REQUIRED_TOOLCHAIN_FIELDS = ("sing_ffi_version", "kotlin_version", "ndk_version", "jdk_version")


def toolchain_problems(record, label):
    """The producer must name the sing-ffi toolchain, never the retired gomobile one."""
    problems = []
    toolchain = record.get("toolchain") or {}
    if not isinstance(toolchain, dict):
        return ["%s: toolchain is not an object" % label]
    for field in REMOVED_TOOLCHAIN_FIELDS:
        if field in toolchain or field in record:
            problems.append("%s: records the removed gomobile field %r; re-produce with sing-ffi" % (label, field))
    for field in REQUIRED_TOOLCHAIN_FIELDS:
        if not str(toolchain.get(field, "")).strip():
            problems.append("%s: toolchain.%s is missing; the sing-ffi producer must record it" % (label, field))
    return problems


def binding_shape(binding):
    """Structural checks. Returns a list of (ok, message)."""
    problems = []
    producer = binding.get("producer") or {}
    consumer = binding.get("consumer") or {}
    if not SHA_RE.match(str(producer.get("commit", ""))):
        problems.append("producer.commit is not a 40-hex revision: %r" % producer.get("commit"))
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", str(producer.get("version", ""))):
        problems.append("producer.version is not a normalized X.Y.Z version: %r" % producer.get("version"))
    if not str(producer.get("run_id", "")).isdigit():
        problems.append("producer.run_id is not numeric: %r" % producer.get("run_id"))
    if not str(producer.get("run_attempt", "")).isdigit():
        problems.append("producer.run_attempt is not numeric: %r" % producer.get("run_attempt"))
    artifacts = producer.get("artifacts")
    if not isinstance(artifacts, list) or len(artifacts) != 2:
        problems.append("producer.artifacts must list exactly the two AARs")
    else:
        variants = sorted(str(entry.get("variant", "")) for entry in artifacts if isinstance(entry, dict))
        if variants != sorted([MAIN_VARIANT, LEGACY_VARIANT]):
            problems.append("producer.artifacts variants are %r, expected the main and legacy pair" % variants)
        for entry in artifacts:
            if not isinstance(entry, dict):
                problems.append("producer.artifacts carries a non-object entry")
                continue
            if not DIGEST_RE.match(str(entry.get("sha256", ""))):
                problems.append("%s sha256 is not a sha256: %r" % (entry.get("variant"), entry.get("sha256")))
            if not isinstance(entry.get("bytes"), int) or entry.get("bytes", 0) <= 0:
                problems.append("%s bytes is not a positive integer: %r" % (entry.get("variant"), entry.get("bytes")))
    if not SHA_RE.match(str(consumer.get("commit", ""))):
        problems.append("consumer.commit is not a 40-hex revision: %r" % consumer.get("commit"))
    if consumer.get("path") != CLIENT_PATH:
        problems.append("consumer.path is %r, expected %r" % (consumer.get("path"), CLIENT_PATH))
    if not DIGEST_RE.match(str(consumer.get("lock_sha256", ""))):
        problems.append("consumer.lock_sha256 is not a sha256: %r" % consumer.get("lock_sha256"))
    inputs = binding.get("build_inputs") or {}
    if not DIGEST_RE.match(str(inputs.get("digest", ""))):
        problems.append("build_inputs.digest is not a sha256: %r" % inputs.get("digest"))
    return problems


def variant_digest_map(binding):
    return {entry["variant"]: entry for entry in binding["producer"]["artifacts"]}


def verify(root, binding_path, client_tree, manifest_path, aar_path, legacy_aar_path, expected_producer):
    """Checks every link. Returns (failures, report_lines)."""
    failures = []

    def check(label, ok, detail=""):
        print("%s  %s%s" % ("PASS" if ok else "FAIL", label, (" - " + detail) if detail else ""))
        if not ok:
            failures.append(label)
        return ok

    def note(label, detail=""):
        print("NOTE  %s%s" % (label, (" - " + detail) if detail else ""))

    if not os.path.isfile(binding_path):
        raise Failure("no binding at %s; the release chain records no producer" % binding_path)
    binding = load_binding(binding_path)

    problems = binding_shape(binding)
    check("the binding is well formed", not problems, "; ".join(problems))
    if problems:
        return failures

    toolchain_record = binding["producer"].get("toolchain") or {}
    toolchain_failures = toolchain_problems(
        dict(toolchain_record, toolchain=toolchain_record), "producer")
    check("the producer binding records the sing-ffi toolchain", not toolchain_failures,
          "; ".join(toolchain_failures))

    producer = binding["producer"]
    manifest_paths = producer.get("manifest") or {}
    consumer = binding["consumer"]
    p_commit = producer["commit"].lower()
    c_commit = consumer["commit"].lower()

    # The explicit embedded version is a frozen build input, not a display hint. It must be the
    # release tree's version and the same one the producer's records carry.
    binding_version = str(producer.get("version", ""))
    try:
        with open(os.path.join(root, "release", "JIEJIE_VERSION"), encoding="utf-8") as handle:
            tree_version = handle.read().strip()
        check("release/JIEJIE_VERSION is a normalized version", bool(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", tree_version)), tree_version)
        check(VERSION_TREE_LABEL, binding_version == tree_version,
              "binding=%r tree=%r" % (binding_version, tree_version))
    except OSError as exc:
        check("release/JIEJIE_VERSION is readable", False, str(exc))

    if expected_producer:
        check("the binding names the producer the release expects", p_commit == expected_producer.lower(),
              "binding=%s expected=%s" % (p_commit, expected_producer))

    # --- P is a real, unambiguous run identity ---------------------------------------------------
    workflow = str(producer.get("workflow") or (producer.get("manifest") or {}).get("workflow") or "")
    check("the producer records the workflow that built it",
          workflow.endswith(WORKFLOW_PATH),
          workflow)

    # --- C is what the kernel actually consumes --------------------------------------------------
    gitlink = git(root, "rev-parse", "HEAD:" + CLIENT_PATH).strip()
    check("the clients/android gitlink is the bound consumer", gitlink == c_commit,
          "gitlink=%s binding=%s" % (gitlink, c_commit))
    # The current tree's NDK is the bound consumer's committed gradle.properties value (falling
    # back to the file for a plain-directory fixture). A historical producer's NDK is read from
    # its own toolchain record below, never from this value.
    current_ndk = consumer_ndk(client_tree, c_commit) if client_tree else None
    # A stale local client checkout can otherwise make the lock and NDK checks read bytes that are
    # not the gitlink's. CI always checks the submodule out at the gitlink, so this is a no-op
    # there; a local run with an old checkout now fails instead of silently checking another C.
    if client_tree and os.path.exists(os.path.join(client_tree, ".git")):
        try:
            checked_out = git(client_tree, "rev-parse", "HEAD").strip()
            check("the client checkout is at the bound consumer commit", checked_out == c_commit,
                  "checkout=%s binding=%s" % (checked_out, c_commit))
        except Failure as exc:
            check("the client checkout is at the bound consumer commit", False, str(exc))
    try:
        with open(os.path.join(root, SOURCE_LOCK_PATH), encoding="utf-8") as handle:
            source_lock = json.load(handle)
        pinned = {entry.get("path"): entry.get("pinned") for entry in source_lock.get("clients", [])}
        check("release/source-lock.json pins the same consumer", pinned.get(CLIENT_PATH) == c_commit,
              "lock=%s binding=%s" % (pinned.get(CLIENT_PATH), c_commit))
    except (OSError, ValueError) as exc:
        check("release/source-lock.json is readable", False, str(exc))

    # --- the client lock at C records P, and is the file B names ---------------------------------
    if not client_tree:
        note("the client lock was not checked: no --client-tree was supplied")
    else:
        lock_path = os.path.join(client_tree, LOCK_NAME)
        if not os.path.isfile(lock_path):
            check("the client lock exists at the bound checkout", False, lock_path)
        else:
            lock_bytes = open(lock_path, "rb").read()
            check("the client lock is the file the binding names",
                  sha256_bytes(lock_bytes) == consumer["lock_sha256"],
                  "disk=%s binding=%s" % (sha256_bytes(lock_bytes), consumer["lock_sha256"]))
            lock = read_properties(lock_path)
            check(VERSION_LOCK_LABEL,
                  lock.get("coreVersion", "") == binding_version,
                  "lock=%s binding=%s" % (lock.get("coreVersion", ""), binding_version))
            check("the client lock pins the bound producer",
                  lock.get("coreCommit", "").lower() == p_commit,
                  "lock=%s producer=%s" % (lock.get("coreCommit", ""), p_commit))
            check("the client lock names the producer run",
                  lock.get("coreRunId", "") == str(producer["run_id"]),
                  "lock=%s producer=%s" % (lock.get("coreRunId", ""), producer["run_id"]))
            check("the client lock names the producer attempt",
                  lock.get("coreRunAttempt", "") == str(producer["run_attempt"]),
                  "lock=%s producer=%s" % (lock.get("coreRunAttempt", ""), producer["run_attempt"]))
            by_variant = variant_digest_map(binding)
            for variant, key in ((MAIN_VARIANT, "libboxSha256"), (LEGACY_VARIANT, "libboxLegacySha256")):
                check("the client lock's %s is the producer's %s digest" % (key, variant),
                      lock.get(key, "").lower() == by_variant[variant]["sha256"].lower(),
                      "lock=%s producer=%s" % (lock.get(key, ""), by_variant[variant]["sha256"]))
            # The additional-ABI checker has its own contract that this primary verifier never
            # called. Its no-file mode is all structure and client-lock identity (no payload bytes),
            # so running it here closes the "verify passed but the second ABI's lock keys are not
            # pinned" hole without duplicating the workflow's file-backed ABI step.
            if binding.get("additional_producers"):
                try:
                    abi_problems, _ = _abi_helper().verify_additional_producers(binding, lock)
                except Exception as exc:  # a helper import error must fail the gate, not skip it
                    abi_problems = ["the additional-ABI checker could not run: %s" % exc]
                check(ADDITIONAL_ABI_LABEL,
                      not abi_problems, "; ".join(abi_problems))

    # --- the producer's own records, when the producer artifacts were downloaded -----------------
    if manifest_path:
        with open(manifest_path, encoding="utf-8") as handle:
            manifest = json.load(handle)
        check("the producer manifest names the bound commit",
              str(manifest.get("core_commit", "")).lower() == p_commit,
              "manifest=%s binding=%s" % (manifest.get("core_commit"), p_commit))
        check("the producer manifest names the bound run",
              str(manifest.get("run_id", "")) == str(producer["run_id"]),
              "manifest=%s binding=%s" % (manifest.get("run_id"), producer["run_id"]))
        check("the producer manifest names the bound attempt",
              str(manifest.get("run_attempt", "")) == str(producer["run_attempt"]),
              "manifest=%s binding=%s" % (manifest.get("run_attempt"), producer["run_attempt"]))
        check("the producer manifest names the bound version",
              str(manifest.get("core_version", "")) == binding_version,
              "manifest=%s binding=%s" % (manifest.get("core_version"), binding_version))
        manifest_toolchain_failures = toolchain_problems(
            dict(manifest, toolchain=manifest), "producer manifest")
        check("the producer manifest records the sing-ffi toolchain",
              not manifest_toolchain_failures, "; ".join(manifest_toolchain_failures))
        binding_toolchain = producer.get("toolchain") or {}
        check("the producer manifest records the binding's NDK version",
              str(manifest.get("ndk_version", "")).strip()
              == str(binding_toolchain.get("ndk_version", "")).strip(),
              "manifest=%r binding=%r"
              % (manifest.get("ndk_version"), binding_toolchain.get("ndk_version")))
        if manifest_paths.get("sha256"):
            check("the producer manifest is the file the binding names",
                  sha256_file(manifest_path) == manifest_paths["sha256"],
                  "disk=%s binding=%s" % (sha256_file(manifest_path), manifest_paths.get("sha256")))
        if manifest_paths.get("bytes") is not None:
            check("the producer manifest's byte count is the binding's",
                  os.path.getsize(manifest_path) == manifest_paths["bytes"],
                  "disk=%d binding=%d" % (os.path.getsize(manifest_path), manifest_paths["bytes"]))
        manifest_by_variant = {entry.get("variant"): entry for entry in manifest.get("artifacts") or []}
        by_variant = variant_digest_map(binding)
        for variant in (MAIN_VARIANT, LEGACY_VARIANT):
            entry = manifest_by_variant.get(variant)
            if entry is None:
                check("the producer manifest carries %s" % variant, False, "variants=%r" % sorted(manifest_by_variant))
                continue
            check("the producer manifest's %s digest is the binding's" % variant,
                  str(entry.get("sha256", "")).lower() == by_variant[variant]["sha256"].lower(),
                  "manifest=%s binding=%s" % (entry.get("sha256"), by_variant[variant]["sha256"]))
            check("the producer manifest's %s byte count is the binding's" % variant,
                  entry.get("bytes") == by_variant[variant]["bytes"],
                  "manifest=%s binding=%s" % (entry.get("bytes"), by_variant[variant]["bytes"]))
            check("the producer manifest's %s profile is the binding's" % variant,
                  entry.get("build_profile") == by_variant[variant].get("build_profile"),
                  "manifest=%s binding=%s" % (entry.get("build_profile"), by_variant[variant].get("build_profile")))
    else:
        note("the producer manifest was not checked: no --manifest was supplied")

    for variant, path in ((MAIN_VARIANT, aar_path), (LEGACY_VARIANT, legacy_aar_path)):
        if not path:
            continue
        if not os.path.isfile(path):
            check("the %s payload is present at %s" % (variant, path), False)
            continue
        by_variant = variant_digest_map(binding)
        actual = sha256_file(path)
        check("the %s bytes are the producer's" % variant,
              actual == by_variant[variant]["sha256"].lower(),
              "disk=%s producer=%s" % (actual, by_variant[variant]["sha256"]))
        check("the %s byte count is the producer's" % variant,
              os.path.getsize(path) == by_variant[variant]["bytes"],
              "disk=%d producer=%d" % (os.path.getsize(path), by_variant[variant]["bytes"]))

    # --- the inputs this tree would build from are the inputs P was built from --------------------
    inputs = binding.get("build_inputs") or {}
    # The source half needs no client checkout, so staging can check it too. The NDK half needs the
    # client tree; where it is absent the check is reported as NOT RUN rather than assumed.
    if inputs.get("source_digest"):
        head_source, head_entries = input_digest(root, "HEAD")
        check(SOURCE_INPUT_LABEL,
              head_source == inputs["source_digest"],
              "tree=%s binding=%s (%d source files)" % (head_source, inputs["source_digest"], len(head_entries)))
    if client_tree is None:
        note("the NDK half of the input digest was not checked: no --client-tree was supplied")
    else:
        if current_ndk is None:
            check("the current consumer records an NDK pin", False,
                  "no ndkVersion in %s/gradle.properties or the bound consumer blob" % client_tree)
        else:
            head_digest, head_entries = input_digest(root, "HEAD", ndk_version=current_ndk)
            check(FULL_INPUT_LABEL,
                  head_digest == inputs.get("digest"),
                  "tree=%s binding=%s (%d input files, NDK %s)"
                  % (head_digest, inputs.get("digest"), len(head_entries), current_ndk))
        recorded = inputs.get("digest")
    producers = set()
    try:
        git(root, "cat-file", "-e", p_commit + "^{commit}")
        producers.add(p_commit)
    except Failure:
        note("producer commit %s is not in this clone; the input set was not re-derived from it" % p_commit)
    for rev in sorted(producers):
        try:
            if client_tree is None:
                digest, entries = input_digest(root, rev)
                expected = inputs.get("source_digest")
                label = PRODUCER_SOURCE_INPUT_LABEL
            else:
                # A historical producer must be hashed with the NDK it recorded, not with the
                # current consumer's value. Using the current value would let an NDK change look
                # equal (or make an honest producer look forged).
                digest, entries = input_digest(root, rev, ndk_version=producer_ndk(producer, "producer"))
                expected = inputs.get("digest")
                label = PRODUCER_FULL_INPUT_LABEL
        except Failure as exc:
            check("the producer's own input digest can be recomputed", False, str(exc))
            continue
        if not expected:
            note("the binding records no digest for that half; %s was not compared" % rev[:9])
            continue
        check(label, digest == expected,
              "%s=%s binding=%s (%d input files)" % (rev[:9], digest, expected, len(entries)))

    # The additional producers' own full digests use THEIR toolchain.ndk_version too. Their
    # build_inputs block must hash from their producer commit; comparing only against the binding's
    # current tree would let a wrong historical NDK hide behind the binding value.
    if client_tree is not None:
        for index, record in enumerate(binding.get("additional_producers") or []):
            if not isinstance(record, dict):
                check("additional_producers[%d] is an object" % index, False, repr(record))
                continue
            label = record.get("abi") or "additional_producers[%d]" % index
            commit = str(record.get("commit", "")).lower()
            try:
                git(root, "cat-file", "-e", commit + "^{commit}")
            except Failure:
                note("additional producer commit %s is not in this clone; its input set was not "
                     "re-derived" % (commit or "<empty>"))
                continue
            try:
                digest, entries = input_digest(root, commit,
                                               ndk_version=producer_ndk(record, str(label)))
            except Failure as exc:
                check("additional producer %s hashes to its recorded input digest" % label,
                      False, str(exc))
                continue
            expected = (record.get("build_inputs") or {}).get("digest")
            if not expected:
                note("the additional ABI record %s records no full input digest; it was not compared"
                     % label)
                continue
            check("additional producer %s hashes to its recorded input digest" % label,
                  digest == expected,
                  "%s=%s binding=%s (%d input files)" % (commit[:9], digest, expected, len(entries)))

    return failures


def _abi_helper():
    """Load the additional-ABI verifier that sits beside this script."""
    import importlib.util
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "android_libbox_binding_abi.py")
    name = "android_libbox_binding_abi_e05"
    module = sys.modules.get(name)
    if module is not None and getattr(module, "__file__", None) == path:
        return module
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


def _dependency_documents(dependency_list_path):
    """Parse the consecutive JSON values emitted by `go list -deps -json`."""
    with open(dependency_list_path, encoding="utf-8", errors="replace") as handle:
        text = handle.read()
    documents = []
    decoder = json.JSONDecoder()
    index = 0
    while index < len(text):
        while index < len(text) and text[index] in " \t\r\n":
            index += 1
        if index >= len(text):
            break
        value, index = decoder.raw_decode(text, index)
        documents.append(value)
    packages = []
    for data in documents:
        for package in data if isinstance(data, list) else [data]:
            if isinstance(package, dict):
                packages.append(package)
    return packages


def _bind_helper():
    """Load the deterministic P -> C -> B export command that sits beside this script."""
    import importlib.util
    path = os.path.join(os.path.dirname(os.path.abspath(__file__)), "android_libbox_binding_bind.py")
    name = "android_libbox_binding_bind_e06"
    module = sys.modules.get(name)
    if module is not None and getattr(module, "__file__", None) == path:
        return module
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


def dependency_graph_summary(root, rev, dependency_list_path):
    """A deterministic identity for one profile's real `go list -deps -json` dump.

    The digest covers every package/import edge, the per-package Go/cgo/C/assembly/embed file
    list, the module path/version (and replace), and the repository-relative directory. Absolute
    checkout paths are normalised away so the same graph on two runners hashes the same. A
    second digest names the in-tree files that were actually resolved, by path and Git blob.
    """
    packages = _dependency_documents(dependency_list_path)
    if not packages:
        raise Failure("%s carries no go list packages" % dependency_list_path)
    root_absolute = os.path.abspath(root)
    normalised = []
    wanted = set()
    keys = ("GoFiles", "CgoFiles", "CFiles", "CXXFiles", "HFiles", "SFiles", "SysoFiles",
            "EmbedFiles")
    for package in packages:
        directory = package.get("Dir") or ""
        files = {}
        for key in keys:
            names = sorted(str(name) for name in (package.get(key) or []))
            files[key] = names
            for name in names:
                wanted.add(os.path.normpath(os.path.join(directory, name)))
        relative_directory = ""
        if directory:
            try:
                relative = os.path.relpath(os.path.abspath(directory), root_absolute).replace(os.sep, "/")
            except ValueError:
                relative = ".."
            if relative not in (".", "..") and not relative.startswith("../") and not os.path.isabs(relative):
                relative_directory = relative
        module = package.get("Module") or {}
        replace = module.get("Replace") or {}
        normalised.append({
            "import_path": str(package.get("ImportPath") or ""),
            "dir": relative_directory,
            "files": files,
            "imports": sorted(str(value) for value in (package.get("Imports") or [])),
            "module": {
                "path": str(module.get("Path") or ""),
                "version": str(module.get("Version") or ""),
                "replace_path": str(replace.get("Path") or ""),
                "replace_version": str(replace.get("Version") or ""),
            } if module else {},
            "standard": bool(package.get("Standard")),
        })
    normalised.sort(key=lambda entry: entry["import_path"])
    tracked = {}
    for record in git(root, "ls-tree", "-r", "-z", rev, binary=True).split(b"\0"):
        if not record:
            continue
        meta, sep, raw_path = record.partition(b"\t")
        if not sep:
            continue
        fields = meta.split(b" ")
        if len(fields) == 3 and fields[1] == b"blob":
            tracked[raw_path.decode("utf-8", "replace")] = fields[2].decode("ascii")
    prefix = root_absolute + os.sep
    in_tree = []
    for absolute in sorted(wanted):
        normal = os.path.abspath(os.path.normpath(absolute))
        if (normal + os.sep).startswith(prefix):
            in_tree.append(os.path.relpath(normal, root_absolute).replace(os.sep, "/"))
    in_tree = sorted(set(in_tree))
    in_tree_identity = [{"path": path, "blob": tracked.get(path, "")} for path in in_tree]
    if not in_tree:
        raise Failure("no in-tree file was resolved by %s; the graph identity would be meaningless"
                      % dependency_list_path)
    return {
        "graph_digest": sha256_bytes(canonical_json(normalised)),
        "graph_packages": len(normalised),
        "dependency_files": len(wanted),
        "in_tree_files": len(in_tree),
        "in_tree_digest": sha256_bytes(canonical_json(in_tree_identity)),
    }


def selector_proof_digest(proof):
    return sha256_bytes(canonical_json(proof))


def _git_blob_sha256(root, commit, path):
    return sha256_bytes(git(root, "cat-file", "blob", "%s:%s" % (commit, path), binary=True))


def _binding_at_commit(root, commit):
    return json.loads(git(root, "show", "%s:%s" % (commit, BINDING_PATH)))


def _selector_proof_local_state(root, binding, proof, rev="HEAD", script_path=None,
                                 workflow_path=None):
    """Check a proof against the current tree, the proof's candidate commit and the binding.

    Returns ("valid", []) only for a self-consistent, fully applicable record. The caller still
    has to verify the GitHub run evidence before reusing it. The candidate commit is the commit
    whose covers step produced the proof; later commits may carry the proof as long as source,
    selector inputs, verifier/workflow bytes and the producer/consumer binding identity are the
    same.
    """
    if not isinstance(proof, dict) or proof.get("schema_version") != SELECTOR_PROOF_SCHEMA:
        return "invalid", ["the binding's selector_proof is not a schema_version %d proof"
                           % SELECTOR_PROOF_SCHEMA]
    for key in ("candidate", "binding", "verifier", "profiles", "evidence"):
        if not isinstance(proof.get(key), dict):
            return "invalid", ["selector_proof.%s is not an object" % key]
    candidate = proof["candidate"]
    candidate_commit = str(candidate.get("commit", "")).lower()
    if not SHA_RE.fullmatch(candidate_commit):
        return "invalid", ["selector_proof.candidate.commit is not a 40-hex revision: %r"
                           % candidate.get("commit")]
    try:
        git(root, "cat-file", "-e", candidate_commit + "^{commit}")
    except Failure:
        return "stale", ["selector_proof candidate commit %s is not in this clone; its tree cannot "
                         "be rederived" % candidate_commit]
    try:
        current_source, current_entries = input_digest(root, rev)
        candidate_source, candidate_entries = input_digest(root, candidate_commit)
        current_selector = selector_inputs_digest(root, rev)
        candidate_selector = selector_inputs_digest(root, candidate_commit)
        current_version = release_version_at(root, rev)
        candidate_version = release_version_at(root, candidate_commit)
    except (Failure, OSError) as exc:
        return "invalid", [str(exc)]
    if (str(candidate.get("source_digest", "")) != current_source
            or candidate_source != current_source):
        return "stale", ["selector_proof source=%s tree=%s candidate-commit=%s"
                         % (candidate.get("source_digest"), current_source, candidate_source)]
    if (candidate.get("source_count") != len(current_entries)
            or candidate.get("source_count") != len(candidate_entries)):
        return "stale", ["selector_proof.source_count=%r tree=%d"
                         % (candidate.get("source_count"), len(current_entries))]
    if (str(candidate.get("selector_inputs_digest", "")) != current_selector
            or candidate_selector != current_selector):
        return "stale", ["selector_proof.selector_inputs_digest=%s tree=%s"
                         % (candidate.get("selector_inputs_digest"), current_selector)]
    if (str(candidate.get("release_version", "")) != current_version
            or candidate_version != current_version):
        return "stale", ["selector_proof.release_version=%r tree=%r candidate-commit=%r"
                         % (candidate.get("release_version"), current_version, candidate_version)]
    verifier = proof["verifier"]
    if verifier.get("workflow_path") != BINDING_WORKFLOW_PATH:
        return "invalid", ["selector_proof.verifier.workflow_path is %r"
                           % verifier.get("workflow_path")]
    script = script_path or os.path.abspath(__file__)
    workflow = workflow_path or os.path.join(root, BINDING_WORKFLOW_PATH)
    try:
        current_script = sha256_file(script)
        current_workflow = sha256_file(workflow)
        candidate_script = _git_blob_sha256(root, candidate_commit, "scripts/ci/android-libbox-binding.py")
        candidate_workflow = _git_blob_sha256(root, candidate_commit, BINDING_WORKFLOW_PATH)
    except (Failure, OSError) as exc:
        return "invalid", ["cannot hash the verifier: %s" % exc]
    if (str(verifier.get("script_sha256", "")).lower() != current_script
            or candidate_script != current_script):
        return "stale", ["selector_proof.verifier.script_sha256=%s current=%s candidate-commit=%s"
                         % (verifier.get("script_sha256"), current_script, candidate_script)]
    if (str(verifier.get("workflow_sha256", "")).lower() != current_workflow
            or candidate_workflow != current_workflow):
        return "stale", ["selector_proof.verifier.workflow_sha256=%s current=%s candidate-commit=%s"
                         % (verifier.get("workflow_sha256"), current_workflow, candidate_workflow)]
    try:
        current_identity = binding_identity(binding)
        candidate_identity = binding_identity(_binding_at_commit(root, candidate_commit))
    except (Failure, OSError, ValueError) as exc:
        return "invalid", ["cannot read the binding at the proof candidate commit: %s" % exc]
    if proof["binding"] != current_identity:
        return "stale", ["selector_proof.binding does not describe this binding; a new producer/"
                         "consumer run/attempt or lock needs a new proof"]
    if proof["binding"] != candidate_identity:
        return "stale", ["selector_proof.binding does not describe the binding at its candidate "
                         "commit"]
    profiles = proof["profiles"]
    if set(profiles) != {MAIN_VARIANT, LEGACY_VARIANT}:
        return "invalid", ["selector_proof.profiles must carry exactly android-main and "
                           "android-legacy, got %r" % sorted(profiles)]
    for variant in (MAIN_VARIANT, LEGACY_VARIANT):
        entry = profiles.get(variant)
        if not isinstance(entry, dict):
            return "invalid", ["selector_proof.profiles.%s is not an object" % variant]
        tags = entry.get("tags")
        if not isinstance(tags, str) or not tags.strip():
            return "invalid", ["selector_proof.profiles.%s.tags is empty" % variant]
        if str(entry.get("tags_sha256", "")).lower() != sha256_bytes(tags.encode("utf-8")):
            return "invalid", ["selector_proof.profiles.%s.tags_sha256 does not hash its tags" % variant]
        tag_set = set(tags.split(","))
        if variant == MAIN_VARIANT and "with_naive_outbound" not in tag_set:
            return "invalid", ["selector_proof android-main tags omit with_naive_outbound"]
        if variant == LEGACY_VARIANT and "with_naive_outbound" in tag_set:
            return "invalid", ["selector_proof android-legacy tags carry with_naive_outbound"]
        for key in ("graph_digest", "in_tree_digest"):
            if not DIGEST_RE.match(str(entry.get(key, ""))):
                return "invalid", ["selector_proof.profiles.%s.%s is not a sha256" % (variant, key)]
        for key in ("graph_packages", "in_tree_files", "dependency_files"):
            if not isinstance(entry.get(key), int) or entry.get(key) <= 0:
                return "invalid", ["selector_proof.profiles.%s.%s is not a positive integer"
                                   % (variant, key)]
    return "valid", []


def verify_selector_run_evidence(proof, evidence):
    """Check the proof against a GitHub run's own facts and the covers step log marker."""
    problems = []
    if not isinstance(evidence, dict):
        return ["the GitHub run evidence is not an object"]
    run = evidence.get("run")
    jobs = evidence.get("jobs")
    log_text = evidence.get("log")
    if not isinstance(run, dict):
        return ["the GitHub run evidence carries no run document"]
    if not isinstance(jobs, list):
        jobs = []
    if not isinstance(log_text, str):
        log_text = ""
    expected = proof.get("evidence") or {}
    candidate = (proof.get("candidate") or {}).get("commit")

    def equal(left, right):
        return str(left).lower() == str(right).lower() if isinstance(left, str) or isinstance(right, str) \
            else left == right

    if not equal(run.get("id", ""), expected.get("run_id", "")):
        problems.append("the proof names run %r but the evidence is run %r"
                        % (expected.get("run_id"), run.get("id")))
    if str(run.get("run_attempt", "")) != str(expected.get("run_attempt", "")):
        problems.append("the proof names run attempt %r but the evidence is attempt %r"
                        % (expected.get("run_attempt"), run.get("run_attempt")))
    if str(run.get("head_sha", "")).lower() != str(candidate or "").lower():
        problems.append("the evidence run built %r, not the proof's candidate %r"
                        % (run.get("head_sha"), candidate))
    if run.get("path") != expected.get("workflow_path"):
        problems.append("the evidence run's workflow path is %r, expected %r"
                        % (run.get("path"), expected.get("workflow_path")))
    repository = run.get("repository")
    if isinstance(repository, dict):
        repository = repository.get("full_name")
    if str(repository or "").lower() != str(expected.get("repository", "")).lower():
        problems.append("the evidence run is in repository %r, expected %r"
                        % (repository, expected.get("repository")))
    if run.get("status") != "completed" or run.get("conclusion") != "success":
        problems.append("the evidence run is %r/%r; only a completed success counts"
                        % (run.get("status"), run.get("conclusion")))
    matching_jobs = [job for job in jobs
                     if isinstance(job, dict) and job.get("name") == expected.get("job_name")]
    if not matching_jobs:
        problems.append("the evidence has no job named %r" % expected.get("job_name"))
    for job in matching_jobs:
        if job.get("status") != "completed" or job.get("conclusion") != "success":
            problems.append("the evidence job %r is %r/%r, not a completed success"
                            % (job.get("name"), job.get("status"), job.get("conclusion")))
        steps = [step for step in (job.get("steps") or [])
                 if isinstance(step, dict) and step.get("name") == expected.get("step_name")]
        if not steps:
            problems.append("the evidence job carries no %r step" % expected.get("step_name"))
        for step in steps:
            if step.get("status") != "completed" or step.get("conclusion") != "success":
                problems.append("the evidence covers step is %r/%r; a skipped or failed step is "
                                "not evidence" % (step.get("status"), step.get("conclusion")))
    digest = selector_proof_digest(proof)
    markers = re.findall(re.escape(SELECTOR_PROOF_MARKER) + r"([0-9a-f]{64})", log_text)
    if digest not in markers:
        problems.append("the job log carries no %s<sha256 of this proof> marker (found %d marker(s)); "
                        "an edited or hand-written proof is not reusable" % (SELECTOR_PROOF_MARKER,
                                                                              len(markers)))
    return problems


def selector_proof_state(root, binding, rev="HEAD", script_path=None, run_evidence=None):
    """Return (state, problems) for the recorded selector proof.

    "valid" requires the local candidate/tree/binding/verifier identity AND a verified GitHub run
    witness (the successful covers step and its SELECTOR_PROOF_V2 digest line in the job log).
    Without `run_evidence` a locally consistent proof is only "unverified" and the caller must
    recompute the full covers graph.
    """
    proof = binding.get("selector_proof")
    if not isinstance(proof, dict):
        return "missing", ["the binding records no selector_proof"]
    state, problems = _selector_proof_local_state(root, binding, proof, rev=rev,
                                                  script_path=script_path)
    if state != "valid":
        return state, problems
    if run_evidence is None:
        expected = proof.get("evidence") or {}
        return "unverified", ["selector_proof names GitHub run %s attempt %s but no run evidence was "
                              "checked; recompute covers" % (expected.get("run_id"),
                                                             expected.get("run_attempt"))]
    evidence_problems = verify_selector_run_evidence(proof, run_evidence)
    if evidence_problems:
        return "invalid", evidence_problems
    return "valid", []


def fetch_selector_run_evidence(repository, run_id, run_attempt, job_name):
    """Read one GitHub run attempt, its jobs/steps and the job log through the authenticated `gh`."""
    if not repository:
        raise Failure("no repository for the selector proof's run evidence")
    if not str(run_id).isdigit() or not str(run_attempt).isdigit():
        raise Failure("selector proof run id/attempt must be numeric: %r/%r" % (run_id, run_attempt))

    def gh(*args):
        result = subprocess.run(("gh",) + args, capture_output=True, text=True,
                                encoding="utf-8", errors="replace")
        if result.returncode != 0:
            raise Failure("gh %s failed: %s" % (" ".join(args), result.stderr.strip()[:400]))
        return result.stdout

    base = "repos/%s/actions/runs/%s/attempts/%s" % (repository, run_id, run_attempt)
    run = json.loads(gh("api", base))
    jobs = json.loads(gh("api", base + "/jobs?per_page=100")).get("jobs") or []
    job = next((candidate for candidate in jobs
                if isinstance(candidate, dict) and candidate.get("name") == job_name), None)
    log_text = ""
    if job is not None and job.get("id"):
        log_text = gh("run", "view", str(run_id), "--repo", repository,
                      "--job", str(job.get("id")), "--log")
    return {"run": run, "jobs": jobs, "log": log_text}


def emit_selector_proof(root, binding_path, rev, tags_by_profile, deps_by_profile,
                        repository, run_id, run_attempt, client_tree=None,
                        job_name=BINDING_JOB_NAME, step_name=COVERS_STEP_NAME,
                        script_path=None, workflow_path=None):
    """Run both real covers checks and emit a proof record for THIS GitHub run.

    The returned document is the exact object whose canonical sha256 the workflow prints as
    `SELECTOR_PROOF_V2=<digest>`. It does not write the binding: the workflow uploads it as an
    artifact, and recording it later is `adopt_selector_proof` after the run facts are checked.
    Both profiles must pass `covers --require-native --require-embed` in this invocation, and the
    binding's current source/full digests must be those of this tree.
    """
    failures = []
    try:
        binding = load_binding(binding_path)
    except (OSError, ValueError, Failure) as exc:
        return None, ["cannot read %s: %s" % (binding_path, exc)]
    problems = binding_shape(binding)
    if problems:
        return None, ["the binding is not well formed: %s" % "; ".join(problems)]
    client_tree = client_tree or os.path.join(root, CLIENT_PATH)
    version_state = version_drift_state(root, binding, client_tree)
    if version_state["drift"] or version_state["problems"]:
        return None, ["pending-production: a selector proof is emitted only on a version-consistent "
                      "bound tree; tree=%r producer=%r lock=%r problems=%s"
                      % (version_state.get("tree_version"), version_state.get("producer_version"),
                         version_state.get("lock_version"), version_state.get("problems"))]
    try:
        candidate = git(root, "rev-parse", rev).strip()
        source_digest, entries = input_digest(root, rev)
        consumer = binding.get("consumer") or {}
        ndk = consumer_ndk(client_tree, consumer.get("commit"))
        if not ndk:
            return None, ["the current consumer records no NDK pin; cannot compute the full digest"]
        full_digest, full_entries = input_digest(root, rev, ndk_version=ndk)
    except Failure as exc:
        return None, [str(exc)]
    inputs = binding.get("build_inputs") or {}
    if inputs.get("source_digest") != source_digest:
        return None, ["pending-production: build_inputs.source_digest=%r but %s hashes to %s"
                      % (inputs.get("source_digest"), rev, source_digest)]
    if inputs.get("digest") != full_digest:
        return None, ["pending-production: build_inputs.digest=%r but %s (NDK %s) hashes to %s"
                      % (inputs.get("digest"), rev, ndk, full_digest)]
    if (inputs.get("source_count") != len(entries) or inputs.get("count") != len(full_entries)):
        return None, ["pending-production: build_inputs counts are not this tree's"]
    if not str(run_id or "").isdigit() or not str(run_attempt or "").isdigit():
        return None, ["selector proof needs a numeric GitHub run id and attempt"]
    if not repository:
        return None, ["selector proof needs the GitHub repository"]
    profiles = {}
    for variant in (MAIN_VARIANT, LEGACY_VARIANT):
        tags = str(tags_by_profile.get(variant, "")).strip()
        deps = deps_by_profile.get(variant)
        if not tags:
            failures.append("%s: no resolved tags supplied" % variant)
            continue
        if " " in tags or "\t" in tags or "\n" in tags:
            failures.append("%s: tags must be the comma-joined go tool output without whitespace" % variant)
            continue
        tag_set = set(tags.split(","))
        if variant == MAIN_VARIANT and "with_naive_outbound" not in tag_set:
            failures.append("%s: resolved tags omit with_naive_outbound" % variant)
        if variant == LEGACY_VARIANT and "with_naive_outbound" in tag_set:
            failures.append("%s: resolved legacy tags carry with_naive_outbound" % variant)
        if not deps or not os.path.isfile(deps):
            failures.append("%s: the go list -deps -json dump is missing: %r" % (variant, deps))
            continue
        try:
            missing = covers(root, rev, deps, require_native=True, require_embed=True)
        except Failure as exc:
            failures.append("%s: %s" % (variant, exc))
            continue
        if missing:
            failures.append("%s: %d dependency file(s) are outside the hashed input set: %s"
                            % (variant, len(missing), ", ".join(missing[:5])))
            continue
        try:
            summary = dependency_graph_summary(root, rev, deps)
        except Failure as exc:
            failures.append("%s: %s" % (variant, exc))
            continue
        profiles[variant] = {
            "tags": tags,
            "tags_sha256": sha256_bytes(tags.encode("utf-8")),
            **summary,
        }
    if failures:
        return None, failures
    script = script_path or os.path.abspath(__file__)
    workflow = workflow_path or os.path.join(root, BINDING_WORKFLOW_PATH)
    try:
        script_sha = sha256_file(script)
        workflow_sha = sha256_file(workflow)
        tree_version = release_version_at(root, rev)
    except (OSError, Failure) as exc:
        return None, [str(exc)]
    return {
        "schema_version": SELECTOR_PROOF_SCHEMA,
        "candidate": {
            "commit": candidate,
            "source_digest": source_digest,
            "source_count": len(entries),
            "selector_inputs_digest": selector_inputs_digest(root, rev),
            "release_version": tree_version,
        },
        "binding": binding_identity(binding),
        "verifier": {
            "workflow_path": BINDING_WORKFLOW_PATH,
            "workflow_sha256": workflow_sha,
            "script_sha256": script_sha,
        },
        "profiles": profiles,
        "evidence": {
            "kind": "github-actions-run-step",
            "repository": repository,
            "workflow_path": BINDING_WORKFLOW_PATH,
            "run_id": int(run_id),
            "run_attempt": int(run_attempt),
            "job_name": job_name,
            "step_name": step_name,
            "head_sha": candidate,
        },
    }, []


def adopt_selector_proof(root, binding_path, proof, run_evidence):
    """Record a proof in the binding only after local identity and GitHub run evidence agree."""
    try:
        binding = load_binding(binding_path)
    except (OSError, ValueError, Failure) as exc:
        return ["cannot read %s: %s" % (binding_path, exc)]
    problems = binding_shape(binding)
    if problems:
        return ["the binding is not well formed: %s" % "; ".join(problems)]
    state, local_problems = _selector_proof_local_state(root, binding, proof)
    if state != "valid":
        return local_problems or ["the selector proof is %s" % state]
    evidence_problems = verify_selector_run_evidence(proof, run_evidence)
    if evidence_problems:
        return evidence_problems
    binding["selector_proof"] = proof
    with open(binding_path, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(binding, handle, indent=2)
        handle.write("\n")
    return []


def preflight(root, binding_path, client_tree, expected_producer=None,
              check_evidence=False, run_evidence=None):
    """Classify a binding without downloading producer artifacts or resolving the Go graph.

    Returns one JSON-serialisable object with status:
      * "bound" - the static chain is valid and this tree's inputs are the producer's;
      * "stale/pending-production" - structure, consumer, lock and records are valid, but this
        tree's AAR inputs have moved past the frozen producer: rebuild both ABIs, update P/C/B;
      * "invalid" - a real error: malformed/forged record, wrong consumer or lock, wrong attempt...
    """
    result = {"schema_version": 1, "status": "invalid", "head": None, "problems": []}

    def invalid(message):
        result["status"] = "invalid"
        result["problems"].append(message)
        return result

    try:
        result["head"] = git(root, "rev-parse", "HEAD").strip()
    except Failure as exc:
        return invalid(str(exc))
    if not os.path.isfile(binding_path):
        return invalid("no binding at %s; the release chain records no producer" % binding_path)
    if not client_tree:
        return invalid("preflight requires --client-tree: the NDK half of the build inputs is unknown "
                       "without it")
    try:
        binding = load_binding(binding_path)
    except (OSError, ValueError, Failure) as exc:
        return invalid("%s is not a readable schema_version 1 binding: %s" % (binding_path, exc))
    if not isinstance(binding.get("producer"), dict) or not isinstance(binding.get("consumer"), dict):
        return invalid("the binding's producer/consumer is not an object")

    captured = io.StringIO()
    saved = sys.stdout
    sys.stdout = captured
    try:
        failures = verify(root, binding_path, client_tree, None, None, None, expected_producer)
    except Exception as exc:  # preflight must report a JSON status, never crash without one
        sys.stdout = saved
        return invalid("%s: %s" % (type(exc).__name__, exc))
    finally:
        sys.stdout = saved
    fail_lines = [line[6:].strip() for line in captured.getvalue().splitlines()
                  if line.startswith("FAIL  ")]

    producer = binding.get("producer") or {}
    consumer = binding.get("consumer") or {}
    inputs = binding.get("build_inputs") or {}
    try:
        current_source, source_entries = input_digest(root, "HEAD")
        current_ndk = consumer_ndk(client_tree, consumer.get("commit"))
        if current_ndk is None:
            return invalid("the current consumer records no NDK pin; the full input digest cannot "
                           "be computed")
        current_full, full_entries = input_digest(root, "HEAD", ndk_version=current_ndk)
        version_state = version_drift_state(root, binding, client_tree)
    except Failure as exc:
        return invalid(str(exc))
    result["versions"] = version_state
    result.update({
        "producer": {
            "commit": producer.get("commit"),
            "run_id": producer.get("run_id"),
            "run_attempt": producer.get("run_attempt"),
            "version": producer.get("version"),
            "workflow": producer.get("workflow"),
        },
        "consumer": {
            "commit": consumer.get("commit"),
            "lock": consumer.get("lock", LOCK_NAME),
            "lock_sha256": consumer.get("lock_sha256"),
        },
        "inputs": {
            "current": {
                "source_digest": current_source,
                "source_count": len(source_entries),
                "digest": current_full,
                "count": len(full_entries),
                "ndk_version": current_ndk,
            },
            "bound": {
                "source_digest": inputs.get("source_digest"),
                "source_count": inputs.get("source_count"),
                "digest": inputs.get("digest"),
                "count": inputs.get("count"),
            },
        },
    })
    targets = [{
        "abi": "android/arm64",
        "workflow": producer.get("workflow", WORKFLOW_PATH),
        "profiles": [entry.get("variant") for entry in producer.get("artifacts") or []
                     if isinstance(entry, dict)],
    }]
    for additional in binding.get("additional_producers") or []:
        if not isinstance(additional, dict):
            continue
        targets.append({
            "abi": additional.get("abi"),
            "workflow": additional.get("workflow", ADDITIONAL_WORKFLOW_PATH),
            "profiles": [entry.get("variant") for entry in additional.get("artifacts") or []
                         if isinstance(entry, dict)],
        })
    result["targets"] = targets

    # A version check failure is a legal pending state only when the version facts are not
    # contradictory (version_drift_state) and any additional-ABI failure is version-only.
    # A producer digest recomputation failure is never pending: it means the historical record
    # does not hash to its own recorded inputs (tampered/missing NDK, wrong digest, ...).
    abi_only_version = True
    if ADDITIONAL_ABI_LABEL in failures:
        lock_path = os.path.join(client_tree, LOCK_NAME)
        lock = read_properties(lock_path) if os.path.isfile(lock_path) else {}
        try:
            abi_problems, _ = _abi_helper().verify_additional_producers(binding, lock)
            abi_version_problems = _abi_helper().version_drift_problems(binding, lock)
            abi_only_version = (bool(abi_problems)
                                and set(abi_problems) == set(abi_version_problems))
        except Exception:
            abi_only_version = False
    pending_labels = PENDING_INPUT_LABELS | {VERSION_TREE_LABEL, VERSION_LOCK_LABEL,
                                             ADDITIONAL_ABI_LABEL}
    tree_failed = set(failures) & PENDING_INPUT_LABELS
    if not failures:
        result["status"] = "bound"
    elif (set(failures) <= pending_labels and abi_only_version
          and not version_state["problems"] and (tree_failed or version_state["drift"])):
        result["status"] = "stale/pending-production"
        if version_state["drift"]:
            result["reason"] = "version_changed"
        elif current_source != inputs.get("source_digest"):
            result["reason"] = "source_inputs_changed"
        elif current_full != inputs.get("digest"):
            result["reason"] = "full_build_inputs_changed"
        else:
            result["reason"] = "inputs_changed"
        result["details"] = fail_lines
        result["missing_targets"] = [target for target in targets if target["profiles"]]
        if version_state["drift"]:
            next_first = (
                "The release version or the client lock version moved ahead of the old producer "
                "(tree %r, producer %r, lock %r): the version is embedded in the AAR bytes, so both "
                "ABIs need a new producer.%s"
                % (version_state.get("tree_version"), version_state.get("producer_version"),
                   version_state.get("lock_version"),
                   " The tree version has not moved yet: bump release/JIEJIE_VERSION to the client "
                   "lock's version first." if version_state.get("tree_version")
                   == version_state.get("producer_version") else ""))
        else:
            next_first = ("Freeze this tree as the source candidate: commit it and dispatch from a "
                          "branch that contains the commit. Source verification (Verify) does not "
                          "depend on this binding.")
        result["next"] = [
            next_first,
            "Dispatch %s and %s at that commit with producer_run_id empty to rebuild both ABI "
            "main+legacy AARs (android/arm64 and android/x86_64)."
            % (os.path.basename(WORKFLOW_PATH), os.path.basename(ADDITIONAL_WORKFLOW_PATH)),
            "Record the new producers' manifests/records (commit, run_id, run_attempt, artifact "
            "names, byte digests and toolchain) in release/android-libbox-binding.json, write the "
            "primary and X8664 lock fields in clients/android/libbox.lock.properties, and move the "
            "root clients/android gitlink plus release/source-lock.json to that client commit.",
            "Record the selector coverage proof for the new tree, then re-run preflight and the "
            "full verify; a production exit (kernel-release freeze, SFA, release stage) still "
            "requires the fully bound chain.",
        ]
    else:
        result["problems"] = fail_lines or [str(label) for label in failures] or ["the binding is not valid"]

    try:
        state, proof_problems = selector_proof_state(root, binding, run_evidence=run_evidence)
        if state == "unverified" and check_evidence:
            expected = (binding.get("selector_proof") or {}).get("evidence") or {}
            environment_repository = os.environ.get("GITHUB_REPOSITORY", "")
            claimed_repository = str(expected.get("repository") or "")
            if environment_repository and claimed_repository.lower() != environment_repository.lower():
                state = "invalid"
                proof_problems = ["selector_proof.evidence.repository=%r is not this workflow's "
                                  "repository %r" % (claimed_repository, environment_repository)]
            else:
                try:
                    evidence = fetch_selector_run_evidence(
                        claimed_repository or environment_repository,
                        expected.get("run_id", ""), expected.get("run_attempt", ""),
                        expected.get("job_name", BINDING_JOB_NAME))
                except Exception as exc:  # no network/expired logs: fail closed to a full covers run
                    proof_problems = list(proof_problems) + [
                        "could not fetch the GitHub run evidence: %s" % exc]
                else:
                    state, proof_problems = selector_proof_state(root, binding, run_evidence=evidence)
    except Failure as exc:
        state, proof_problems = "invalid", [str(exc)]
    result["selector_proof"] = {"status": state, "problems": proof_problems}
    return result


# ---------------------------------------------------------------------------
# self-test
# ---------------------------------------------------------------------------
#
# Every branch of this script that is allowed to print PASS has a fabricated counterpart that must
# FAIL. A checker with only passing fixtures has no demonstrated value.

SELFTEST_COMMIT = "a" * 40
SELFTEST_RUN = "12345"


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)


SELFTEST_CONSUMER = "d" * 40
SELFTEST_MAIN_PAYLOAD = b"0123456789"
SELFTEST_LEGACY_PAYLOAD = b"01234567890123456789"
SELFTEST_MAIN_DIGEST = hashlib.sha256(SELFTEST_MAIN_PAYLOAD).hexdigest()
SELFTEST_LEGACY_DIGEST = hashlib.sha256(SELFTEST_LEGACY_PAYLOAD).hexdigest()


def commit_all(root, message):
    """Commit the working tree, keeping the gitlink entry `git add -A` would drop.

    The self-test does not need a real submodule, only a resolved `<commit>:clients/android` tree
    entry, and that entry has no working-tree file for `git add -A` to see.
    """
    git(root, "add", "-A")
    git(root, "update-index", "--add", "--cacheinfo",
        "160000,%s,%s" % (SELFTEST_CONSUMER, CLIENT_PATH))
    git(root, "commit", "-q", "-m", message)


def selftest_repo(work):
    """A miniature repository with the shape the checks read."""
    root = os.path.join(work, "repo")
    os.makedirs(root)
    git(root, "init", "-q", "-b", "main")
    git(root, "config", "user.email", "selftest@example.invalid")
    git(root, "config", "user.name", "selftest")
    write(os.path.join(root, WORKFLOW_PATH),
          "on:\n  push:\n    paths:\n      - 'protocol/**'\n      - 'release/**'\n"
          "      - '.github/workflows/android-core-arm64.yml'\n    branches: [testing]\n")
    write(os.path.join(root, "go.mod"), "module example.invalid/x\n")
    write(os.path.join(root, "go.sum"), "")
    write(os.path.join(root, "protocol", "a.go"), "package protocol\n")
    write(os.path.join(root, "box.go"), "package singbox\n")
    write(os.path.join(root, "release", "JIEJIE_VERSION"), "0.1.60\n")
    write(os.path.join(root, FFI_CONFIG_PATH),
          json.dumps({"version": 2, "name": "Libbox", "package": "."}, indent=2) + "\n")
    write(os.path.join(root, ANDROID_TOOLCHAIN_SCRIPT), "#!/usr/bin/env bash\n")
    binding = {
        "schema_version": 1,
        "producer": {
            "commit": "b" * 40,
            "version": "0.1.60",
            "run_id": SELFTEST_RUN,
            "run_attempt": 1,
            "toolchain": {
                "go_version": "go1.27.4 linux/amd64",
                "sing_ffi_version": "github.com/sagernet/sing-ffi@v0.1.0-beta.5",
                "kotlin_version": "kotlinc-jvm 2.4.10",
                "ndk_version": "28.0.13004108",
                "jdk_version": "openjdk 17.0.21.1",
            },
            "manifest": {"workflow": "Piggy-Cat/x/" + WORKFLOW_PATH, "sha256": "c" * 64},
            "artifacts": [
                {"variant": MAIN_VARIANT, "artifact": "libbox.aar", "build_profile": MAIN_VARIANT,
                 "sha256": SELFTEST_MAIN_DIGEST, "bytes": len(SELFTEST_MAIN_PAYLOAD)},
                {"variant": LEGACY_VARIANT, "artifact": "libbox-legacy.aar", "build_profile": LEGACY_VARIANT,
                 "sha256": SELFTEST_LEGACY_DIGEST, "bytes": len(SELFTEST_LEGACY_PAYLOAD)},
            ],
        },
        "consumer": {"path": CLIENT_PATH, "commit": SELFTEST_CONSUMER, "lock_sha256": "3" * 64},
        "build_inputs": {"digest": "0" * 64},
    }
    write(os.path.join(root, BINDING_PATH), json.dumps(binding, indent=2) + "\n")
    write(os.path.join(root, SOURCE_LOCK_PATH),
          json.dumps({"clients": [{"path": CLIENT_PATH, "pinned": SELFTEST_CONSUMER}]}, indent=2) + "\n")
    # The client checkout exists before the digest is taken: the NDK pin is part of the input set,
    # so a fixture that measured the digest without it would encode a different contract.
    client = os.path.join(work, "client")
    os.makedirs(client)
    write(os.path.join(client, "gradle.properties"), "ndkVersion = 28.0.13004108\n")
    commit_all(root, "base")
    digest, _ = input_digest(root, "HEAD", client)
    binding["build_inputs"]["digest"] = digest
    write(os.path.join(root, BINDING_PATH), json.dumps(binding, indent=2) + "\n")
    commit_all(root, "bind")
    # The binding is metadata: re-deriving must not move the digest when only it changes.
    after, _ = input_digest(root, "HEAD", client)
    assert after == digest, "the binding file leaked into the build-input digest"
    lock = selftest_lock()
    write(os.path.join(client, LOCK_NAME), lock)
    binding["consumer"]["lock_sha256"] = sha256_bytes(open(os.path.join(client, LOCK_NAME), "rb").read())
    write(os.path.join(root, BINDING_PATH), json.dumps(binding, indent=2) + "\n")
    commit_all(root, "bind the real lock digest")
    manifest = {
        "schema_version": 1, "core_commit": "b" * 40, "core_version": "0.1.60",
        "run_id": SELFTEST_RUN, "run_attempt": "1",
        "go_version": "go1.27.4 linux/amd64",
        "sing_ffi_version": "github.com/sagernet/sing-ffi@v0.1.0-beta.5",
        "kotlin_version": "kotlinc-jvm 2.4.10",
        "ndk_version": "28.0.13004108",
        "jdk_version": "openjdk 17.0.21.1",
        "artifacts": [
            {"variant": MAIN_VARIANT, "sha256": SELFTEST_MAIN_DIGEST,
             "bytes": len(SELFTEST_MAIN_PAYLOAD), "build_profile": MAIN_VARIANT},
            {"variant": LEGACY_VARIANT, "sha256": SELFTEST_LEGACY_DIGEST,
             "bytes": len(SELFTEST_LEGACY_PAYLOAD), "build_profile": LEGACY_VARIANT},
        ],
    }
    write(os.path.join(work, "manifest.json"), json.dumps(manifest, indent=2) + "\n")
    with open(os.path.join(work, "libbox.aar"), "wb") as handle:
        handle.write(SELFTEST_MAIN_PAYLOAD)
    with open(os.path.join(work, "libbox-legacy.aar"), "wb") as handle:
        handle.write(SELFTEST_LEGACY_PAYLOAD)
    # The selftest manifest digest is optional; fill it so the manifest-identity check is exercised.
    binding["producer"]["manifest"]["sha256"] = sha256_file(os.path.join(work, "manifest.json"))
    write(os.path.join(root, BINDING_PATH), json.dumps(binding, indent=2) + "\n")
    commit_all(root, "record the manifest digest")
    return root, client, binding


def selftest_lock(main_digest=SELFTEST_MAIN_DIGEST, legacy_digest=SELFTEST_LEGACY_DIGEST,
                  commit="b" * 40, run_id=SELFTEST_RUN, attempt="1", version="0.1.60"):
    return ("coreCommit=%s\ncoreVersion=%s\ncoreRunId=%s\ncoreRunAttempt=%s\n"
            "libboxSha256=%s\nlibboxLegacySha256=%s\n"
            % (commit, version, run_id, attempt, main_digest, legacy_digest))


def run_verify_quiet(root, client, **kwargs):
    """Run verify with its per-check output captured, so the self-test prints only its verdict."""
    buffer = io.StringIO()
    saved = sys.stdout
    sys.stdout = buffer
    try:
        return verify(root, os.path.join(root, BINDING_PATH), client, **kwargs), buffer.getvalue()
    finally:
        sys.stdout = saved


def selftest():
    failures = 0
    with tempfile.TemporaryDirectory() as work:
        root, client, binding = selftest_repo(work)
        manifest = os.path.join(work, "manifest.json")
        aar = os.path.join(work, "libbox.aar")
        legacy = os.path.join(work, "libbox-legacy.aar")

        def case(name, want_failures, mutate=None, restore=None):
            nonlocal failures
            if mutate:
                mutate()
            try:
                failed, output = run_verify_quiet(root, client, manifest_path=manifest, aar_path=aar,
                                                  legacy_aar_path=legacy, expected_producer=None)
            finally:
                if restore:
                    restore()
            ok = bool(failed) == want_failures
            print("%s  self-test: %s (%d failure(s), wanted %s)"
                  % ("PASS" if ok else "FAIL", name, len(failed), ">0" if want_failures else "0"))
            if not ok:
                failures += 1
                for line in output.splitlines():
                    if line.startswith("FAIL"):
                        print("      " + line)

        case("a matching binding, lock, manifest and payload pass", False)

        # Each mutation is a distinct way the chain can drift.
        def m_consumer_commit():
            doc = json.load(open(os.path.join(root, BINDING_PATH), encoding="utf-8"))
            doc["consumer"]["commit"] = "e" * 40
            write(os.path.join(root, BINDING_PATH), json.dumps(doc, indent=2) + "\n")

        case("a consumer commit the gitlink does not name fails", True, m_consumer_commit,
             lambda: git(root, "checkout", "-q", "--", BINDING_PATH))

        def m_lock_digest():
            write(os.path.join(client, LOCK_NAME), selftest_lock(main_digest="9" * 64))

        def r_lock_digest():
            write(os.path.join(client, LOCK_NAME), selftest_lock())

        case("a lock recording another byte digest fails", True, m_lock_digest, r_lock_digest)

        def m_lock_version():
            write(os.path.join(client, LOCK_NAME), selftest_lock(version="0.1.61"))

        case("a lock recording another core version fails", True, m_lock_version, r_lock_digest)

        def m_binding_version():
            doc = json.load(open(os.path.join(root, BINDING_PATH), encoding="utf-8"))
            doc["producer"]["version"] = "0.1.61"
            write(os.path.join(root, BINDING_PATH), json.dumps(doc, indent=2) + "\n")

        case("a binding version other than release/JIEJIE_VERSION fails", True, m_binding_version,
             lambda: git(root, "checkout", "-q", "--", BINDING_PATH))

        manifest_original = open(manifest, "rb").read()

        def m_manifest_version():
            doc = json.loads(manifest_original)
            doc["core_version"] = "0.1.61"
            write(manifest, json.dumps(doc, indent=2) + "\n")

        def r_manifest():
            with open(manifest, "wb") as handle:
                handle.write(manifest_original)

        case("a manifest recording another core version fails", True, m_manifest_version, r_manifest)

        def m_manifest_gomobile():
            doc = json.loads(manifest_original)
            doc["gomobile_version"] = "v0.1.12"
            doc["kotlin_version"] = ""
            write(manifest, json.dumps(doc, indent=2) + "\n")

        case("a manifest carrying the removed gomobile toolchain field fails", True,
             m_manifest_gomobile, r_manifest)

        def m_manifest_commit():
            doc = json.loads(manifest_original)
            doc["core_commit"] = "c" * 40
            write(manifest, json.dumps(doc, indent=2) + "\n")

        case("the same payload with another producer SHA fails", True, m_manifest_commit, r_manifest)

        def m_inputs():
            write(os.path.join(root, "protocol", "a.go"), "package protocol\n// changed\n")
            commit_all(root, "touch a build input")

        case("build inputs that moved past the producer fail", True, m_inputs, None)

        def m_bytes():
            with open(aar, "wb") as handle:
                handle.write(b"not the producer's bytes")

        def r_bytes():
            with open(aar, "wb") as handle:
                handle.write(SELFTEST_MAIN_PAYLOAD)

        case("AAR bytes that are not the producer's fail", True, m_bytes, r_bytes)

        def m_run():
            doc = json.load(open(os.path.join(root, BINDING_PATH), encoding="utf-8"))
            doc["producer"]["run_id"] = "99999"
            write(os.path.join(root, BINDING_PATH), json.dumps(doc, indent=2) + "\n")

        case("a binding naming another run than the manifest fails", True, m_run,
             lambda: git(root, "checkout", "-q", "--", BINDING_PATH))

        def m_empty():
            doc = json.load(open(os.path.join(root, BINDING_PATH), encoding="utf-8"))
            doc["producer"]["artifacts"] = []
            doc["build_inputs"]["digest"] = ""
            write(os.path.join(root, BINDING_PATH), json.dumps(doc, indent=2) + "\n")

        case("a structurally empty binding fails", True, m_empty,
             lambda: git(root, "checkout", "-q", "--", BINDING_PATH))

        # A test file is not an AAR input: adding one must not make a valid producer look stale.
        before_test, _ = input_digest(root, "HEAD", client)
        write(os.path.join(root, "protocol", "extra_test.go"), "package protocol\n")
        commit_all(root, "add a test file")
        after_test, _ = input_digest(root, "HEAD", client)
        ok = before_test == after_test
        print("%s  self-test: adding a _test.go file does not move the digest" % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1

        # The control the previous review used to break the first version of this check: a one-line
        # change to the root package. `box.go` sits outside the workflow's `paths:` trigger list and
        # is imported by experimental/libbox, so a digest that ignores it can authorise a stale AAR.
        before_root, _ = input_digest(root, "HEAD", client)
        write(os.path.join(root, "box.go"), "package singbox\n\n// behavioural change\n")
        commit_all(root, "touch the root package")
        after_root, _ = input_digest(root, "HEAD", client)
        ok = before_root != after_root
        print("%s  self-test: a root-package change moves the digest" % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1

        # And the NDK pin is an input by value: a different NDK must move the digest, while a
        # client commit that keeps the same NDK must not.
        before_ndk, _ = input_digest(root, "HEAD", client)
        write(os.path.join(client, "gradle.properties"), "ndkVersion = 27.0.12077973\n")
        after_ndk, _ = input_digest(root, "HEAD", client)
        write(os.path.join(client, "gradle.properties"), "ndkVersion = 28.0.13004108\n")
        ok = before_ndk != after_ndk and input_digest(root, "HEAD", client)[0] == before_ndk
        print("%s  self-test: the NDK pin moves the digest and nothing else does" % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1

        # And the exclusions must actually hold: re-binding and moving release bookkeeping must not
        # move the digest, or a valid producer would look stale every time a pin moves. The one
        # release/ file that IS an input is the pinned version itself.
        before, before_entries = input_digest(root, "HEAD", client)
        if any(path.startswith("release/") and path != "release/JIEJIE_VERSION"
               for path, _ in before_entries):
            print("FAIL  self-test: a release/ file other than JIEJIE_VERSION leaked into the build-input digest")
            failures += 1

        before_version, _ = input_digest(root, "HEAD", client)
        write(os.path.join(root, "release", "JIEJIE_VERSION"), "0.1.61\n")
        commit_all(root, "touch the pinned version")
        after_version, _ = input_digest(root, "HEAD", client)
        write(os.path.join(root, "release", "JIEJIE_VERSION"), "0.1.60\n")
        commit_all(root, "restore the pinned version")
        ok = before_version != after_version and input_digest(root, "HEAD", client)[0] == before_version
        print("%s  self-test: the pinned version moves the digest and nothing else does"
              % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1
        doc = json.load(open(os.path.join(root, BINDING_PATH), encoding="utf-8"))
        doc["producer"]["run_attempt"] = 2
        write(os.path.join(root, BINDING_PATH), json.dumps(doc, indent=2) + "\n")
        write(os.path.join(root, SOURCE_LOCK_PATH),
              json.dumps({"clients": [{"path": CLIENT_PATH, "pinned": "f" * 40}]}, indent=2) + "\n")
        commit_all(root, "metadata only")
        after, _ = input_digest(root, "HEAD", client)
        ok = before == after
        print("%s  self-test: re-binding and moving release bookkeeping do not move the digest"
              % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1

    print()
    print("%d self-test failure(s)" % failures)
    return 1 if failures else 0




def _go_pattern(pattern):
    """Translate a Go path.Match pattern into an equivalent regex.

    Go's syntax is NOT fnmatch's: `[^a]` negates and `[!a]` matches `!` or `a`, `*` never crosses a
    separator and `?` is one non-separator character. Borrowing fnmatch silently inverted that, and
    an independent review used `[!t]estdata/probe.bin` to make the scanner resolve the hashed
    `bestdata/` while Go resolved the excluded `testdata/`.
    """
    import re as _re
    out = []
    index = 0
    while index < len(pattern):
        ch = pattern[index]
        if ch == "*":
            out.append("[^/]*")
        elif ch == "?":
            out.append("[^/]")
        elif ch == "[":
            end = pattern.find("]", index + 1)
            if end < 0:
                out.append(_re.escape(ch))
            else:
                body = pattern[index + 1:end]
                negate = body.startswith("^")
                if negate:
                    body = body[1:]
                body = body.replace("\\", "\\\\").replace("^", "\\^")
                out.append("[" + ("^" if negate else "") + body + "]")
                index = end
        else:
            out.append(_re.escape(ch))
        index += 1
    return _re.compile("^" + "".join(out) + "$")


def _embed_matches(tracked, base, token):
    """Files a `//go:embed` pattern names, relative to the repository root.

    The pattern language is Go's: a literal path, a `dir/*` set, or `dir/**` recursion. Only paths
    that exist in the tree are returned, which is what makes the caller's assertion meaningful - a
    pattern that matches nothing is a build error in Go, not a pass here.
    """
    prefix = (base + "/") if base else ""
    out = []
    # `//go:embed all:dir` embeds dot and underscore files too; `//go:embed dir` embeds a whole
    # directory. Both are ordinary Go and both were missed by the first scanner, which treated every
    # non-wildcard token as a single file name.
    recursive_all = token.startswith("all:")
    if recursive_all:
        token = token[len("all:"):]
    if any(ch in token for ch in "*?["):
        if token.endswith("/**"):
            root_dir = (prefix + token[:-3]).rstrip("/") + "/"
            for path in tracked:
                if path.startswith(root_dir):
                    out.append(path)
            return out
        matcher = _go_pattern(prefix + token)
        for path in tracked:
            if matcher.match(path):
                out.append(path)
        # Go's `//go:embed a*` also embeds any DIRECTORY the pattern names, recursively: with
        # `anchor.bin` and `assets/` present, `a*` yields both. Matching files only left the
        # directory's contents unhashed while the build embedded them.
        directories = set()
        for path in tracked:
            parts = path.split("/")
            for depth in range(1, len(parts)):
                directories.add("/".join(parts[:depth]))
        for directory in sorted(directories):
            if matcher.match(directory):
                for path in tracked:
                    if path.startswith(directory + "/"):
                        leaf = path[len(directory) + 1:]
                        if not recursive_all and any(part.startswith((".", "_")) for part in leaf.split("/") if part):
                            continue
                        out.append(path)
        return out
    literal = prefix + token
    directory = literal.rstrip("/") + "/"
    under = [path for path in tracked if path.startswith(directory)]
    if under:
        for path in under:
            leaf = path[len(directory):]
            if not recursive_all and path.endswith("/"):
                continue
            if not recursive_all and any(part.startswith((".", "_")) for part in leaf.split("/") if part):
                continue
            out.append(path)
        return out
    if literal in tracked:
        out.append(literal)
    return out


def covers(root, rev, dependency_list_path, require_native=False, require_embed=False):
    """Is every file `go list -deps` resolved for the AAR inside the hashed input set?

    The hash set is fail-closed, but "fail-closed" is a claim about a list of exclusions, and the
    only way to keep it honest is to compare it against the toolchain's own answer. The producer's
    two profiles are resolved on the runner (`go list -deps -json` with the exact recorded tags)
    and every Go, C, C++, assembly, header or syso file in that output must be in the set. A miss
    fails here rather than becoming a silently unpinned input.
    """
    with open(dependency_list_path, encoding="utf-8", errors="replace") as handle:
        text = handle.read()
    # `go list -deps -json` emits consecutive JSON values, not an array and not `---` separated
    # documents; both shapes are accepted so a future caller cannot silently produce an empty set.
    documents = []
    decoder = json.JSONDecoder()
    index = 0
    while index < len(text):
        while index < len(text) and text[index] in " \t\r\n":
            index += 1
        if index >= len(text):
            break
        value, index = decoder.raw_decode(text, index)
        documents.append(value)
    wanted = set()
    for data in documents:
        for package in data if isinstance(data, list) else [data]:
            directory = package.get("Dir") or ""
            for key in ("GoFiles", "CgoFiles", "CFiles", "CXXFiles", "HFiles", "SFiles", "SysoFiles",
                        "EmbedFiles"):
                for name in package.get(key) or []:
                    wanted.add(os.path.normpath(os.path.join(directory, name)))
    if not wanted:
        raise Failure("%s carries no file list; the coverage check would pass vacuously" % dependency_list_path)
    if require_native:
        # A host graph cannot see the Android-only cgo files, and cross-listing them needs the NDK,
        # which this job does not install. The extension rule closes the same hole without a
        # toolchain: every tracked native source in the module must be in the hashed set, so a cgo
        # file cannot hide behind an exclusion the host graph never visits.
        raw = git(root, "ls-tree", "-r", rev)
        native = []
        for line in raw.splitlines():
            parts = line.split("\t", 1)
            if len(parts) != 2:
                continue
            path = parts[1]
            if not path.lower().endswith(NATIVE_SUFFIXES):
                continue
            # Only the trees the AAR build can compile. `scripts/` holds CI probes with their own
            # C sources (an Apple ABI probe, for instance) that no Go package imports; demanding
            # they be hashed would be noise that forces a re-bind whenever a probe changes.
            # Only the client submodules are out of reach. A cgo source anywhere else can include a
            # header from anywhere else - an independent review reached a header under `scripts/`
            # and changed the preprocessor result without moving the digest.
            if path.startswith("clients/"):
                continue
            native.append(path)
        _, native_entries = input_digest(root, rev)
        native_hashed = {path for path, _ in native_entries}
        for path in native:
            if path not in native_hashed:
                wanted.add(os.path.join(root, path))
    embed_targets = 0
    if require_embed:
        # `//go:embed` targets are compiled into the artifact and are invisible to a host
        # dependency graph when the file sits in an Android-only build. They are inside the
        # fail-closed set by construction; this proves it instead of asserting it, and it fails if
        # an embed target is ever moved under an excluded tree (testdata/ is excluded, and an
        # embed of testdata would be exactly the kind of miss the recheck found twice).
        tracked = [line.split("\t", 1)[1] for line in git(root, "ls-tree", "-r", rev).splitlines()
                   if len(line.split("\t", 1)) == 2]
        for path in tracked:
            if not path.endswith(".go") or path.endswith("_test.go"):
                continue
            text = git(root, "show", "%s:%s" % (rev, path))
            for token in _embed_tokens(text):
                base = os.path.dirname(path)
                matches = _embed_matches(tracked, base, token)
                if not matches:
                    raise Failure(
                        "%s has a //go:embed pattern that resolved no tracked file (%r). Go would "
                        "fail the build; a pass here would mean the scanner, not the tree, is "
                        "wrong." % (path, token)
                    )
                for candidate in matches:
                    embed_targets += 1
                    wanted.add(os.path.join(os.path.abspath(root), candidate))

    _, entries = input_digest(root, rev)
    hashed = {path for path, _ in entries}
    # Dependencies resolved from the module cache live outside this repository; they are pinned by
    # `go.sum`, which IS hashed, so only in-tree files can be missing from the set.
    #
    # `root` must be absolutised first: with `--root .` the prefix became `./`, which no absolute
    # dependency path starts with, so EVERY file was skipped and the check passed vacuously. An
    # independent review caught that. `matched` is reported so a vacuous pass cannot look like a
    # real one.
    prefix = os.path.abspath(root) + os.sep
    missing = []
    matched = 0
    for absolute in sorted(wanted):
        normalised = os.path.abspath(os.path.normpath(absolute))
        if not (normalised + os.sep).startswith(prefix):
            continue
        matched += 1
        relative = os.path.relpath(normalised, os.path.abspath(root)).replace(os.sep, "/")
        if relative not in hashed:
            missing.append(relative)
    if matched == 0:
        raise Failure(
            "no dependency file resolved inside %s; every listed file is outside the checkout, so "
            "this check would pass without comparing anything" % os.path.abspath(root)
        )
    print("covers: %d in-tree dependency files were compared against the hashed set"
          % matched)
    if require_embed:
        if embed_targets == 0:
            raise Failure("no //go:embed target resolved; the embed half of this check would pass "
                          "vacuously")
        print("covers: %d //go:embed target(s) resolved and required" % embed_targets)
    print("covers: %d dependency files, %d hashed, %d missing" % (len(wanted), len(hashed), len(missing)))
    for path in missing:
        print("MISSING  %s" % path)
    return missing


def rev_root(root, rev):
    """The repository-relative form of `root`, so dependency paths under the checkout are recognised."""
    return os.path.basename(os.path.normpath(root))


def bound_payload(root, binding_path, payload_path, variant, recorded_commit):
    """Is this payload authorised to ship under the release SHA even though it was built at P?

    Called from `scripts/ci/release-artifacts.sh`, where the release contract used to insist that
    every payload's BUILD-INFO `git_commit` equal the release SHA. The Android AAR cannot satisfy
    that and also match the client lock: LinkerFlags embeds constant.Version, which carries the
    commit, so a rebuild at the release commit produces different bytes. The release therefore ships
    the frozen producer's bytes, and this is the gate that decides whether that is allowed.

    It is deliberately narrow. It accepts exactly one shape:
      * the payload's recorded commit is the binding's producer;
      * the payload's bytes and length are the binding's;
      * the client the release embeds is the binding's consumer;
      * this tree's AAR source inputs still hash to what the producer was built from.
    The NDK half of the input digest is not recomputed here because staging checks out no
    submodule; it is covered by the client gitlink check above (the NDK is a property of that
    commit) and by the binding workflow, which does have the submodule.
    """
    failures = []

    def check(label, ok, detail=""):
        print("%s  %s%s" % ("PASS" if ok else "FAIL", label, (" - " + detail) if detail else ""))
        if not ok:
            failures.append(label)
        return ok

    if not os.path.isfile(binding_path):
        raise Failure("no binding at %s; a payload built at another commit cannot be authorised" % binding_path)
    binding = load_binding(binding_path)
    problems = binding_shape(binding)
    check("the binding is well formed", not problems, "; ".join(problems))
    if problems:
        return failures

    producer = binding["producer"]
    consumer = binding["consumer"]
    inputs = binding.get("build_inputs") or {}
    p_commit = producer["commit"].lower()

    check("the binding's producer is the commit the payload records",
          recorded_commit.lower() == p_commit,
          "payload=%s producer=%s" % (recorded_commit, p_commit))
    gitlink = git(root, "rev-parse", "HEAD:" + CLIENT_PATH).strip()
    check("the clients/android gitlink is the bound consumer", gitlink == consumer["commit"],
          "gitlink=%s binding=%s" % (gitlink, consumer["commit"]))
    head_source, entries = input_digest(root, "HEAD")
    check("this tree's AAR source inputs are the producer's",
          head_source == inputs.get("source_digest"),
          "tree=%s binding=%s (%d source files)" % (head_source, inputs.get("source_digest"), len(entries)))

    entry = variant_digest_map(binding).get(variant)
    if entry is None:
        check("the binding carries the %s artifact" % variant, False, variant)
        return failures
    if not os.path.isfile(payload_path):
        check("the %s payload exists" % variant, False, payload_path)
        return failures
    actual = sha256_file(payload_path)
    check("the payload is the producer's %s bytes" % variant,
          actual == entry["sha256"].lower(),
          "disk=%s producer=%s" % (actual, entry["sha256"]))
    check("the payload length is the producer's %s length" % variant,
          os.path.getsize(payload_path) == entry["bytes"],
          "disk=%d producer=%d" % (os.path.getsize(payload_path), entry["bytes"]))
    return failures



def rebind(root, binding_path, rev, write=False):
    """Recompute the derived fields of a binding from the frozen objects it names.

    Three fields are derived rather than authored, and all three used to be typed by whichever script
    happened to be running at the time:

      - `consumer.lock_sha256` is the frozen consumer's lock file bytes;
      - `build_inputs.source_digest` / `source_count` are the tracked build inputs at `--rev`;
      - `build_inputs.digest` / `count` add the pinned version and the NDK pin to that.

    Writing them from their inputs is the point: a digest typed from the other end is right until the
    tree moves, and then it is a number nobody re-derived. The same derivation must be used for the
    additional producer, because both AARs are built from the same inputs.

    Returns (changes, failures). With write=False nothing is modified and a non-empty change list means
    the binding is stale.
    """
    with open(binding_path, encoding="utf-8") as handle:
        text = handle.read()
    binding = json.loads(text)
    failures = []
    changes = []

    shape = binding_shape(binding)
    if shape:
        failures.append("the binding is not well formed: " + "; ".join(shape))
        return changes, failures

    client_tree = os.path.join(root, CLIENT_PATH)
    if not os.path.isdir(client_tree):
        failures.append("%s is not a checkout; the frozen consumer's bytes are not reachable" % client_tree)
        return changes, failures

    consumer = binding["consumer"]
    try:
        gitlink = git(root, "rev-parse", "HEAD:" + CLIENT_PATH).strip()
        if gitlink != str(consumer.get("commit", "")).lower():
            failures.append(
                "the clients/android gitlink %s is not the binding's consumer %s; rebind only "
                "re-derives fields for the consumer the binding already names"
                % (gitlink, consumer.get("commit")))
        with open(os.path.join(root, SOURCE_LOCK_PATH), encoding="utf-8") as handle:
            source_lock = json.load(handle)
        pinned = {entry.get("path"): entry.get("pinned")
                  for entry in source_lock.get("clients", [])}
        if pinned.get(CLIENT_PATH) != consumer.get("commit"):
            failures.append(
                "release/source-lock.json pins %r, not the binding's consumer %r; move the lock "
                "with the gitlink before rebinding"
                % (pinned.get(CLIENT_PATH), consumer.get("commit")))
    except (OSError, ValueError) as exc:
        failures.append("cannot check the consumer links: %s" % exc)
    if failures:
        return changes, failures

    # The bytes come from the object database, not from a checkout: a round-trip through a filesystem
    # or an editor can add a byte order mark or rewrite line endings, and both change the digest.
    try:
        lock_raw = git(client_tree, "cat-file", "blob",
                       "%s:%s" % (consumer.get("commit", ""), consumer.get("lock", LOCK_NAME)),
                       binary=True)
    except Failure as exc:
        failures.append("the consumer's lock blob is not readable at the bound commit: %s" % exc)
        return changes, failures
    lock_digest = sha256_bytes(lock_raw)
    if str(consumer.get("lock_sha256", "")).lower() != lock_digest:
        changes.append(("consumer.lock_sha256", consumer.get("lock_sha256"), lock_digest))

    current_ndk = consumer_ndk(client_tree, consumer.get("commit"))
    if not current_ndk:
        failures.append("the current consumer records no NDK pin; its full input digest cannot "
                        "be derived")
        return changes, failures
    source_digest, source_entries = input_digest(root, rev)
    full_digest, full_entries = input_digest(root, rev, ndk_version=current_ndk)

    # Never use rebind to bless a tree that moved past its producer. Before this guard the derived
    # digest could be rewritten to the new tree while the AARs stayed the old producer's - a stale
    # artifact would then have a freshly-matching (but false) input digest, and a clone that did
    # not contain the old producer commit could not catch it.
    producer_checks = [("producer", binding["producer"], binding.get("build_inputs") or {})]
    for index, additional in enumerate(binding.get("additional_producers") or []):
        producer_checks.append(("additional_producers[%d]" % index, additional or {},
                                (additional or {}).get("build_inputs") or {}))
    version_state = version_drift_state(root, binding, client_tree)
    for label, record, recorded_inputs in producer_checks:
        commit = str(record.get("commit", "")).lower()
        try:
            git(root, "cat-file", "-e", commit + "^{commit}")
        except Failure:
            failures.append(
                "%s: producer commit %s is not in this clone; fetch the full history before "
                "re-deriving inputs" % (label, commit or "<empty>"))
            continue
        try:
            # Hash the producer's OWN tree with the NDK its own toolchain record names. Reading
            # the current client's gradle.properties here would let an NDK move look equal and
            # would make an honest old producer look forged.
            producer_itself_ndk = producer_ndk(record, label)
            p_source, _ = input_digest(root, commit)
            p_full, _ = input_digest(root, commit, ndk_version=producer_itself_ndk)
        except Failure as exc:
            failures.append("%s: cannot recompute the producer's inputs: %s" % (label, exc))
            continue
        recorded_source = recorded_inputs.get("source_digest")
        recorded_full = recorded_inputs.get("digest")
        if ((recorded_source and p_source != recorded_source)
                or (recorded_full and p_full != recorded_full)):
            failures.append(
                "invalid record: %s producer %s hashes to its own source=%s full=%s (toolchain NDK "
                "%s) but the binding records source=%s full=%s; a tampered/missing historical NDK "
                "or digest is not a pending state"
                % (label, commit[:12], p_source[:12], p_full[:12], producer_itself_ndk,
                   str(recorded_source)[:12], str(recorded_full)[:12]))
            continue
        if p_source != source_digest or p_full != full_digest:
            drift = "version changed" if version_state["drift"] else "inputs changed"
            failures.append(
                "pending-production (%s): %s producer %s was built from other AAR inputs (source %s, "
                "full %s, NDK %s) than this tree (source %s, full %s, NDK %s); rebind never rewrites "
                "inputs to bless stale AARs. Produce the declared ABIs from this tree, update the "
                "producer and consumer records, then re-run rebind."
                % (drift, label, commit[:12], p_source[:12], p_full[:12], producer_itself_ndk,
                   source_digest[:12], full_digest[:12], current_ndk))
    if failures:
        return changes, failures

    for label, recorded, derived, count, count_derived in (
        ("producer.build_inputs.source_digest", (binding.get("build_inputs") or {}).get("source_digest"),
         source_digest, (binding.get("build_inputs") or {}).get("source_count"), len(source_entries)),
        ("producer.build_inputs.digest", (binding.get("build_inputs") or {}).get("digest"),
         full_digest, (binding.get("build_inputs") or {}).get("count"), len(full_entries)),
    ):
        if recorded != derived:
            changes.append((label, recorded, derived))
        if count != count_derived:
            changes.append((label.replace("digest", "count"), count, count_derived))
    for index, additional in enumerate(binding.get("additional_producers") or []):
        recorded = (additional.get("build_inputs") or {}).get("digest")
        if recorded != full_digest:
            changes.append(("additional_producers[%d].build_inputs.digest" % index, recorded, full_digest))

    if not changes:
        return changes, failures
    if not write:
        return changes, failures

    # Targeted replacement: rewriting the document would reflow a hand-written file and bury the
    # one-line change a reviewer has to check.
    replacements = [
        (r'("lock_sha256"\s*:\s*")[0-9a-f]{64}(")', lock_digest),
        (r'("source_digest"\s*:\s*")[0-9a-f]{64}(")', source_digest),
        (r'("source_count"\s*:\s*)\d+', str(len(source_entries))),
        (r'("digest"\s*:\s*")[0-9a-f]{64}(")', full_digest),
        (r'("count"\s*:\s*)\d+', str(len(full_entries))),
    ]
    for pattern, value in replacements:
        text = re.sub(pattern, lambda match, v=value: match.group(1) + v + (match.group(2) if match.lastindex and match.lastindex > 1 else ""), text, count=0)
    with open(binding_path, "w", encoding="utf-8", newline="") as handle:
        handle.write(text)
    return changes, failures


def main():
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command")

    verify_parser = sub.add_parser("verify", help="check the whole binding chain")
    verify_parser.add_argument("--root", default=".")
    verify_parser.add_argument("--binding", default=None,
                               help="defaults to %s under --root" % BINDING_PATH)
    verify_parser.add_argument("--client-tree", default=None,
                               help="a checkout of clients/android at the bound consumer commit")
    verify_parser.add_argument("--manifest", default=None)
    verify_parser.add_argument("--aar", default=None)
    verify_parser.add_argument("--aar-legacy", default=None)
    verify_parser.add_argument("--expected-producer", default=None)

    inputs_parser = sub.add_parser("inputs", help="print the build-input digest at a revision")
    inputs_parser.add_argument("--root", default=".")
    inputs_parser.add_argument("--rev", default="HEAD")
    inputs_parser.add_argument("--client-tree", default=None,
                               help="a checkout of clients/android, so the NDK pin is hashed too")

    sub.add_parser("selftest", help="run the fabricated-fixture self-test")

    rebind_parser = sub.add_parser(
        "rebind",
        help="recompute the derived fields (consumer lock digest, build-input digests) from their inputs",
    )
    rebind_parser.add_argument("--root", default=".")
    rebind_parser.add_argument("--binding", default=None,
                               help="defaults to %s under --root" % BINDING_PATH)
    rebind_parser.add_argument("--rev", default="HEAD")
    rebind_parser.add_argument("--write", action="store_true",
                               help="write the derived values; without it a stale binding is reported")

    preflight_parser = sub.add_parser(
        "preflight",
        help="classify bound / stale-pending-production / invalid without downloading AARs or go list",
    )
    preflight_parser.add_argument("--root", default=".")
    preflight_parser.add_argument("--binding", default=None,
                                  help="defaults to %s under --root" % BINDING_PATH)
    preflight_parser.add_argument("--client-tree", default=None,
                                  help="clients/android at the bound consumer commit")
    preflight_parser.add_argument("--expected-producer", default=None)
    preflight_parser.add_argument("--json", action="store_true",
                                  help="print only the structured status document")
    preflight_parser.add_argument("--require-bound", action="store_true",
                                  help="treat stale/pending-production as a non-zero exit too")
    preflight_parser.add_argument("--check-evidence", action="store_true",
                                  help="verify a recorded selector_proof against its GitHub run "
                                       "(run/attempt/jobs/step/log marker); otherwise a proof is "
                                       "only locally consistent and the covers graph is recomputed")

    selector_parser = sub.add_parser(
        "selector-proof",
        help="run both real covers checks and emit the GitHub-run-anchored selector proof",
    )
    selector_parser.add_argument("--root", default=".")
    selector_parser.add_argument("--binding", default=None,
                                 help="defaults to %s under --root" % BINDING_PATH)
    selector_parser.add_argument("--rev", default="HEAD")
    selector_parser.add_argument("--client-tree", default=None,
                                 help="clients/android at the bound consumer commit")
    selector_parser.add_argument("--tags", action="append", default=[], metavar="PROFILE=TAGS",
                                 help="comma-joined resolved tags for android-main/android-legacy")
    selector_parser.add_argument("--deps", action="append", default=[], metavar="PROFILE=PATH",
                                 help="the go list -deps -json dump for each profile")
    selector_parser.add_argument("--out", required=True,
                                 help="write the exact proof document that the marker digest covers")
    selector_parser.add_argument("--repository", default=None)
    selector_parser.add_argument("--run-id", default=None)
    selector_parser.add_argument("--run-attempt", default=None)
    selector_parser.add_argument("--job-name", default=BINDING_JOB_NAME)
    selector_parser.add_argument("--step-name", default=COVERS_STEP_NAME)

    coverage_parser = sub.add_parser(
        "record-coverage",
        help="adopt a workflow-emitted selector proof after verifying its run evidence",
    )
    coverage_parser.add_argument("--root", default=".")
    coverage_parser.add_argument("--binding", default=None,
                                 help="defaults to %s under --root" % BINDING_PATH)
    coverage_parser.add_argument("--proof", required=True,
                                 help="selector-proof.json emitted by the workflow covers step")
    coverage_parser.add_argument("--run-evidence", default=None,
                                 help="JSON file with run/jobs/log facts (for offline tests)")
    coverage_parser.add_argument("--fetch-evidence", action="store_true",
                                 help="read the run attempt, jobs and job log through `gh`")
    coverage_parser.add_argument("--repository", default=None,
                                 help="owner/repo (defaults to the proof's repository)")

    bind_parser = sub.add_parser(
        "bind",
        help="deterministically export P -> C -> B from real producer materials (preview unless --write)",
    )
    _bind_helper().add_arguments(bind_parser)

    payload_parser = sub.add_parser(
        "bound-payload",
        help="authorise a payload built at the frozen producer to ship under another release SHA",
    )
    payload_parser.add_argument("--root", default=".")
    payload_parser.add_argument("--binding", default=None,
                                help="defaults to %s under --root" % BINDING_PATH)
    payload_parser.add_argument("--payload", required=True)
    payload_parser.add_argument("--variant", required=True, choices=[MAIN_VARIANT, LEGACY_VARIANT])
    payload_parser.add_argument("--recorded-commit", required=True,
                                help="the git_commit line from the payload's own BUILD-INFO")

    covers_parser = sub.add_parser(
        "covers",
        help="assert every file `go list -deps` resolved is inside the hashed input set",
    )
    covers_parser.add_argument("--root", default=".")
    covers_parser.add_argument("--rev", default="HEAD")
    covers_parser.add_argument("--require-embed", action="store_true",
                               help="also require every //go:embed target to be hashed")
    covers_parser.add_argument("--require-native", action="store_true",
                               help="also require every tracked native source to be hashed")
    covers_parser.add_argument("--deps", required=True,
                               help="a go list -deps -json dump for one AAR profile")

    args = parser.parse_args()
    if args.command == "bind":
        return _bind_helper().run(args, sys.modules[__name__])
    if args.command == "preflight":
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        result = preflight(args.root, binding, args.client_tree, args.expected_producer,
                           check_evidence=args.check_evidence)
        if args.json:
            print(json.dumps(result, indent=2, sort_keys=True))
        else:
            print("STATUS  %s" % result["status"])
            print("head    %s" % result.get("head"))
            producer = result.get("producer") or {}
            if producer:
                print("bound   producer %s run %s attempt %s version %s"
                      % (producer.get("commit"), producer.get("run_id"), producer.get("run_attempt"),
                         producer.get("version")))
            inputs = result.get("inputs") or {}
            if inputs:
                current = inputs.get("current") or {}
                bound = inputs.get("bound") or {}
                print("inputs  tree source=%s full=%s"
                      % (current.get("source_digest"), current.get("digest")))
                print("        bound source=%s full=%s"
                      % (bound.get("source_digest"), bound.get("digest")))
            for target in result.get("missing_targets") or []:
                print("MISSING %s profiles=%s workflow=%s"
                      % (target.get("abi"), ",".join(target.get("profiles") or []),
                         target.get("workflow")))
            for problem in result.get("problems") or []:
                print("FAIL  %s" % problem)
            for step in result.get("next") or []:
                print("NEXT  %s" % step)
            proof = result.get("selector_proof") or {}
            print("selector_proof=%s" % proof.get("status"))
        if result["status"] == "invalid":
            return 1
        if result["status"] == "stale/pending-production" and args.require_bound:
            return 1
        return 0
    if args.command == "selector-proof":
        def keyed(items, flag):
            values = {}
            for item in items:
                key, sep, value = item.partition("=")
                if not sep or not key or not value:
                    print("::error::%s expects PROFILE=VALUE, got %r" % (flag, item), file=sys.stderr)
                    return None
                values[key] = value
            return values

        tags = keyed(args.tags, "--tags")
        deps = keyed(args.deps, "--deps")
        if tags is None or deps is None:
            return 2
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        try:
            proof, failures = emit_selector_proof(
                args.root, binding, args.rev, tags, deps,
                repository=args.repository or os.environ.get("GITHUB_REPOSITORY", ""),
                run_id=args.run_id or os.environ.get("GITHUB_RUN_ID", ""),
                run_attempt=args.run_attempt or os.environ.get("GITHUB_RUN_ATTEMPT", ""),
                client_tree=args.client_tree,
                job_name=args.job_name, step_name=args.step_name)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        for failure in failures:
            print("::error::%s" % failure, file=sys.stderr)
        if failures:
            return 1
        with open(args.out, "w", encoding="utf-8", newline="\n") as handle:
            json.dump(proof, handle, indent=2)
            handle.write("\n")
        print("%s%s" % (SELECTOR_PROOF_MARKER, selector_proof_digest(proof)))
        print("wrote %s; adopt it only after the run facts verify" % args.out)
        return 0
    if args.command == "record-coverage":
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        try:
            with open(args.proof, encoding="utf-8") as handle:
                proof = json.load(handle)
        except (OSError, ValueError) as exc:
            print("::error::cannot read %s: %s" % (args.proof, exc), file=sys.stderr)
            return 1
        evidence = None
        if args.run_evidence:
            try:
                with open(args.run_evidence, encoding="utf-8") as handle:
                    evidence = json.load(handle)
            except (OSError, ValueError) as exc:
                print("::error::cannot read %s: %s" % (args.run_evidence, exc), file=sys.stderr)
                return 1
        elif args.fetch_evidence:
            expected = proof.get("evidence") or {}
            repository = args.repository or expected.get("repository") \
                or os.environ.get("GITHUB_REPOSITORY", "")
            try:
                evidence = fetch_selector_run_evidence(
                    repository, expected.get("run_id", ""), expected.get("run_attempt", ""),
                    expected.get("job_name", BINDING_JOB_NAME))
            except Failure as exc:
                print("::error::%s" % exc, file=sys.stderr)
                return 1
        else:
            print("::error::record-coverage requires --run-evidence FILE or --fetch-evidence",
                  file=sys.stderr)
            return 2
        try:
            failures = adopt_selector_proof(args.root, binding, proof, evidence)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        for failure in failures:
            print("::error::%s" % failure, file=sys.stderr)
        if failures:
            return 1
        print("recorded the selector proof whose GitHub run evidence and local identities agree")
        return 0
    if args.command == "rebind":
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        try:
            changes, failures = rebind(args.root, binding, args.rev, args.write)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        for failure in failures:
            print("::error::%s" % failure, file=sys.stderr)
        for label, recorded, derived in changes:
            print("%-52s %s -> %s" % (label, recorded, derived))
        if failures:
            return 1
        if not changes:
            print("OK: every derived field is the value its inputs produce")
            return 0
        print("%d field(s) %s" % (len(changes), "written" if args.write else "are stale; re-run with --write"))
        return 0 if args.write else 1
    if args.command == "covers":
        try:
            missing = covers(args.root, args.rev, args.deps, require_native=args.require_native,
                             require_embed=args.require_embed)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        if missing:
            print("%d dependency file(s) are outside the hashed input set." % len(missing))
            return 1
        print("every resolved dependency file is inside the hashed input set.")
        return 0
    if args.command == "bound-payload":
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        try:
            failures = bound_payload(args.root, binding, args.payload, args.variant, args.recorded_commit)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        if failures:
            print("%d check(s) FAILED: this payload is not authorised to ship under the release commit."
                  % len(failures))
            return 1
        print("authorised: the payload is the frozen producer's bytes and this tree is built from them.")
        return 0
    if args.command == "selftest":
        return selftest()
    if args.command == "inputs":
        digest, entries = input_digest(args.root, args.rev, args.client_tree)
        print("digest %s" % digest)
        print("files  %d" % len(entries))
        for path, blob in entries:
            # A path the console cannot encode aborted the whole listing with OSError; a diagnostic
            # command must not die while printing its own output.
            try:
                print("  %s %s" % (blob[:12], path))
            except OSError:
                print("  %s %s" % (blob[:12], path.encode("ascii", "backslashreplace").decode("ascii")))
        return 0
    if args.command == "verify":
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        try:
            failures = verify(args.root, binding, args.client_tree, args.manifest,
                              args.aar, args.aar_legacy, args.expected_producer)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        print()
        if failures:
            print("%d check(s) FAILED: the Android client does not ship the producer this binding names."
                  % len(failures))
            return 1
        print("all checks passed: the client lock, the binding, the producer records and the payload agree.")
        return 0

    parser.print_help()
    return 2


if __name__ == "__main__":
    raise SystemExit(main())
