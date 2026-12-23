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
    * the build-input digest recorded for P equals the one recomputed on this tree.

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

    # after both `covers --require-native --require-embed` runs pass for the bound tree, record
    # their proof so a matching-tree run can reuse it instead of resolving the graph again
    android-libbox-binding.py record-coverage --root . --rev HEAD \
        --tags android-main=<comma,tags> --tags android-legacy=<comma,tags> \
        --deps android-main=deps-android-main.json --deps android-legacy=deps-android-legacy.json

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
PENDING_INPUT_LABELS = frozenset((SOURCE_INPUT_LABEL, FULL_INPUT_LABEL,
                                  PRODUCER_SOURCE_INPUT_LABEL, PRODUCER_FULL_INPUT_LABEL))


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
        for line in handle:
            stripped = line.strip()
            if stripped.startswith("ndkVersion"):
                _, _, value = stripped.partition("=")
                value = value.strip()
                if value:
                    return value
    return None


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


def input_digest(root, rev, client_tree=None):
    """sha256 over `path\\0blobsha` for every tracked file the AAR build depends on, at `rev`."""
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
    if client_tree:
        value = ndk_pin(client_tree)
        if value is None:
            raise Failure(
                "no ndkVersion in %s/gradle.properties; the AAR toolchain cannot be tied to the tree"
                % client_tree
            )
        # Synthesized entry: the NDK value, not the client commit.
        entries.append(("clients/android#ndkVersion", sha256_bytes(value.encode("utf-8"))))
    if not entries:
        raise Failure("no input files at %s; the input selection resolved to nothing" % rev)
    entries.sort()
    payload = "".join("%s\0%s\n" % (path, blob) for path, blob in entries).encode("utf-8")
    return sha256_bytes(payload), entries


def selector_inputs_digest(root, rev):
    """Hash the facts `covers` reads besides the hashed input set: tree shape and embed sources.

    `covers --require-native` scans every tracked path for a native suffix and `--require-embed`
    resolves `//go:embed` patterns against the tracked path list and the bytes of every non-test
    `.go` file (including files under trees the build-input digest excludes). A proof keyed on
    `source_digest` alone would therefore go stale-in-the-wrong-direction when, for example, a
    testdata native file or a scripts/*.go embed directive changed. This digest makes those
    inputs part of the proof's identity without hashing the bytes of documentation or tests,
    whose content the coverage check never reads.
    """
    raw = git(root, "ls-tree", "-r", "-z", rev, binary=True)
    paths = []
    go_sources = []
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
        if kind == b"blob" and path.endswith(".go") and not path.endswith("_test.go"):
            go_sources.append((path, object_id.decode("ascii")))
    paths.sort()
    go_sources.sort()
    payload = ("paths\0" + "\n".join(paths) + "\ngo\0"
               + "\n".join("%s\0%s" % (path, blob) for path, blob in go_sources)).encode("utf-8")
    return sha256_bytes(payload)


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
        check("the binding version is release/JIEJIE_VERSION", binding_version == tree_version,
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
            check("the client lock pins the bound version",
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
                check("every additional ABI producer is structurally valid and pinned by the client lock",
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
        head_digest, head_entries = input_digest(root, "HEAD", client_tree)
        check(FULL_INPUT_LABEL,
              head_digest == inputs.get("digest"),
              "tree=%s binding=%s (%d input files)" % (head_digest, inputs.get("digest"), len(head_entries)))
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
                digest, entries = input_digest(root, rev, client_tree)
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


def selector_proof_state(root, binding, rev="HEAD", script_path=None):
    """Return (state, problems) for the recorded coverage proof.

    A proof is reusable only when it names the same source input digest and the same verifier
    source bytes. It is not a general cache: the selector, the coverage check and its native/embed
    requirements are part of the verifier's bytes, and the tree digest fixes every tracked input
    and every profile-tag composition input. Anything else (missing, malformed, stale) forces the
    full `covers` graph to run again; this function never reports "valid" for a proof that cannot
    be tied to the current tree and verifier.
    """
    proof = binding.get("selector_proof")
    if not isinstance(proof, dict):
        return "missing", ["the binding records no selector_proof"]
    problems = []
    if proof.get("schema_version") != 1:
        problems.append("selector_proof.schema_version is %r, expected 1" % proof.get("schema_version"))
    if not isinstance(proof.get("profiles"), dict):
        problems.append("selector_proof.profiles is not an object")
    if problems:
        return "invalid", problems
    try:
        source_digest, entries = input_digest(root, rev)
    except Failure as exc:
        return "invalid", [str(exc)]
    if str(proof.get("source_digest", "")) != source_digest:
        return "stale", ["selector_proof.source_digest=%s, tree=%s"
                         % (proof.get("source_digest"), source_digest)]
    if proof.get("source_count") != len(entries):
        return "stale", ["selector_proof.source_count=%r, tree=%d"
                         % (proof.get("source_count"), len(entries))]
    try:
        selector_digest = selector_inputs_digest(root, rev)
    except Failure as exc:
        return "invalid", [str(exc)]
    if str(proof.get("selector_inputs_digest", "")) != selector_digest:
        return "stale", ["selector_proof.selector_inputs_digest=%s, tree=%s"
                         % (proof.get("selector_inputs_digest"), selector_digest)]
    verifier = sha256_file(script_path or os.path.abspath(__file__))
    if str(proof.get("verifier_sha256", "")).lower() != verifier:
        return "stale", ["selector_proof.verifier_sha256=%s, current verifier=%s"
                         % (proof.get("verifier_sha256"), verifier)]
    for variant in (MAIN_VARIANT, LEGACY_VARIANT):
        entry = proof["profiles"].get(variant)
        if not isinstance(entry, dict):
            return "invalid", ["selector_proof.profiles.%s is missing" % variant]
        tags = entry.get("tags")
        if not isinstance(tags, str) or not tags.strip():
            return "invalid", ["selector_proof.profiles.%s.tags is empty" % variant]
        if str(entry.get("tags_sha256", "")).lower() != sha256_bytes(tags.encode("utf-8")):
            return "invalid", ["selector_proof.profiles.%s.tags_sha256 does not hash its tags" % variant]
    return "valid", []


def record_coverage(root, binding_path, rev, tags_by_profile, deps_by_profile):
    """Run the full covers check and record its proof for the binding's current source digest.

    This is the write half of selector_proof_state. It only records a proof when the binding's
    `build_inputs.source_digest` is the revision being checked, so a proof can never be moved to a
    tree whose producer/consumer records have not been updated. Both profiles must resolve, and
    `covers --require-native --require-embed` has to return no missing file.
    """
    try:
        binding = load_binding(binding_path)
    except (OSError, ValueError, Failure) as exc:
        return ["cannot read %s: %s" % (binding_path, exc)]
    problems = binding_shape(binding)
    if problems:
        return ["the binding is not well formed: %s" % "; ".join(problems)]
    try:
        source_digest, entries = input_digest(root, rev)
    except Failure as exc:
        return [str(exc)]
    recorded = (binding.get("build_inputs") or {}).get("source_digest")
    if recorded != source_digest:
        return [
            "pending-production: build_inputs.source_digest is %r but %s hashes to %s; update the "
            "producer records for this tree before recording a selector proof"
            % (recorded, rev, source_digest)
        ]
    profiles = {}
    failures = []
    for variant in (MAIN_VARIANT, LEGACY_VARIANT):
        tags = str(tags_by_profile.get(variant, "")).strip()
        deps = deps_by_profile.get(variant)
        if not tags:
            failures.append("%s: no resolved tags supplied" % variant)
            continue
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
        profiles[variant] = {
            "tags": tags,
            "tags_sha256": sha256_bytes(tags.encode("utf-8")),
        }
    if failures:
        return failures
    binding["selector_proof"] = {
        "schema_version": 1,
        "source_digest": source_digest,
        "source_count": len(entries),
        "selector_inputs_digest": selector_inputs_digest(root, rev),
        "verifier_sha256": sha256_file(os.path.abspath(__file__)),
        "profiles": profiles,
    }
    with open(binding_path, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(binding, handle, indent=2)
        handle.write("\n")
    return []


def preflight(root, binding_path, client_tree, expected_producer=None):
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

    try:
        current_source, source_entries = input_digest(root, "HEAD")
        current_full, full_entries = input_digest(root, "HEAD", client_tree)
    except Failure as exc:
        return invalid(str(exc))

    producer = binding.get("producer") or {}
    consumer = binding.get("consumer") or {}
    inputs = binding.get("build_inputs") or {}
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
                "ndk_version": ndk_pin(client_tree),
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

    pending_failed = set(failures) & PENDING_INPUT_LABELS
    tree_failed = set(failures) & {SOURCE_INPUT_LABEL, FULL_INPUT_LABEL}
    if not failures:
        result["status"] = "bound"
    elif tree_failed and pending_failed and set(failures) <= PENDING_INPUT_LABELS:
        result["status"] = "stale/pending-production"
        result["reason"] = ("source_inputs_changed"
                            if current_source != inputs.get("source_digest")
                            else "full_build_inputs_changed")
        result["details"] = fail_lines
        result["missing_targets"] = [target for target in targets if target["profiles"]]
        result["next"] = [
            "Freeze this tree as the source candidate: commit it and dispatch from a branch that "
            "contains the commit. Source verification (Verify) does not depend on this binding.",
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
        state, proof_problems = selector_proof_state(root, binding)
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
            if not path.lower().endswith((".c", ".h", ".hh", ".hpp", ".inc", ".cc", ".cpp", ".cxx",
                                  ".s", ".sx", ".syso")):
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
            for line in text.splitlines():
                stripped = line.strip()
                if not re.match(r"^//go:embed(?:[ \t]+|$)", stripped):
                    continue
                pattern = re.sub(r"^//go:embed[ \t]*", "", stripped).strip()
                if not pattern:
                    continue
                base = os.path.dirname(path)
                for token in pattern.split():
                    if token.startswith("-"):
                        continue
                    if len(token) >= 2 and token[0] == token[-1] and token[0] in "'\"":
                        token = token[1:-1]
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

    source_digest, source_entries = input_digest(root, rev)
    full_digest, full_entries = input_digest(root, rev, client_tree)

    # Never use rebind to bless a tree that moved past its producer. Before this guard the derived
    # digest could be rewritten to the new tree while the AARs stayed the old producer's - a stale
    # artifact would then have a freshly-matching (but false) input digest, and a clone that did
    # not contain the old producer commit could not catch it.
    producer_checks = [("producer", str(binding["producer"].get("commit", "")).lower())]
    for index, additional in enumerate(binding.get("additional_producers") or []):
        producer_checks.append(("additional_producers[%d]" % index,
                                str((additional or {}).get("commit", "")).lower()))
    for label, commit in producer_checks:
        try:
            git(root, "cat-file", "-e", commit + "^{commit}")
        except Failure:
            failures.append(
                "%s: producer commit %s is not in this clone; fetch the full history before "
                "re-deriving inputs" % (label, commit or "<empty>"))
            continue
        try:
            p_source, _ = input_digest(root, commit)
            p_full, _ = input_digest(root, commit, client_tree)
        except Failure as exc:
            failures.append("%s: cannot recompute the producer's inputs: %s" % (label, exc))
            continue
        if p_source != source_digest or p_full != full_digest:
            failures.append(
                "pending-production: %s producer %s was built from other AAR inputs (source %s, "
                "full %s) than this tree (source %s, full %s); rebind never rewrites inputs to "
                "bless stale AARs. Produce the declared ABIs from this tree, update the producer "
                "and consumer records, then re-run rebind."
                % (label, commit[:12], p_source[:12], p_full[:12],
                   source_digest[:12], full_digest[:12]))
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

    coverage_parser = sub.add_parser(
        "record-coverage",
        help="record the selector coverage proof after both profile covers checks pass",
    )
    coverage_parser.add_argument("--root", default=".")
    coverage_parser.add_argument("--binding", default=None,
                                 help="defaults to %s under --root" % BINDING_PATH)
    coverage_parser.add_argument("--rev", default="HEAD")
    coverage_parser.add_argument("--tags", action="append", default=[], metavar="PROFILE=TAGS",
                                 help="comma-joined resolved tags for android-main/android-legacy")
    coverage_parser.add_argument("--deps", action="append", default=[], metavar="PROFILE=PATH",
                                 help="the go list -deps -json dump for each profile")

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
    if args.command == "preflight":
        binding = args.binding or os.path.join(args.root, BINDING_PATH)
        result = preflight(args.root, binding, args.client_tree, args.expected_producer)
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
    if args.command == "record-coverage":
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
            failures = record_coverage(args.root, binding, args.rev, tags, deps)
        except Failure as exc:
            print("::error::%s" % exc, file=sys.stderr)
            return 1
        for failure in failures:
            print("::error::%s" % failure, file=sys.stderr)
        if failures:
            return 1
        print("recorded the selector coverage proof for the source digest at %s" % args.rev)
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
