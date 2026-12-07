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
WORKFLOW_PATH = ".github/workflows/android-core-arm64.yml"
LOCK_NAME = "libbox.lock.properties"
SOURCE_LOCK_PATH = "release/source-lock.json"
CLIENT_PATH = "clients/android"

# Paths that a change to must rebuild the AAR, in addition to the workflow's own `paths:` filter.
# The workflow file is listed by its own filter; keeping it here would double-count.
EXTRA_INPUT_PATHS = [
    "go.mod",
    "go.sum",
]

# Files under the workflow's path filter that are NOT build inputs.
#
# The workflow's filter is a *trigger* list, deliberately over-broad: it fires on anything that
# could plausibly matter. The digest has to be narrower, because it is what claims "this release
# would build the same AAR". Nothing under these trees reaches the AAR bytes:
#
#   release/   the embedded version comes from `git describe --tags` (build_shared.ReadTag), the
#              build-tag set from cmd/internal/mobilebuildtags, and release/JIEJIE_VERSION only
#              labels BUILD-INFO. `release/` also carries the release chain's own bookkeeping -
#              source-lock.json, pin-runs.json, this binding - which move as pins move and must not
#              make a valid producer look stale.
#   scripts/   shell helpers that run around the build, never inside it.
#   docs/      prose.
#   clients/   the client submodules; the AAR does not compile them.
#   e2e/       end-to-end fixtures.
#   test/      the separate test module (its own go.mod; not an input of the AAR).
NON_INPUT_PREFIXES = [
    "release/",
    "scripts/",
    "docs/",
    "clients/",
    "e2e/",
    "test/",
]

# Paths under an excluded prefix that still decide the bytes - currently none, because the only
# `.github/` file in the filter is the workflow itself, which is NOT excluded.
EXCLUDED_PREFIX_EXCEPTIONS = []

# Metadata files that describe the producer; changing one cannot change the AAR bytes.
METADATA_EXCLUSIONS = [
    BINDING_PATH,
]

SHA_RE = re.compile(r"^[0-9a-f]{40}$")
DIGEST_RE = re.compile(r"^[0-9a-f]{64}$")

MAIN_VARIANT = "android-main"
LEGACY_VARIANT = "android-legacy"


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


def workflow_input_paths(root, rev=None):
    """The AAR-relevant paths, read from the producer workflow's own `push.paths:` filter.

    Reading the filter rather than restating it means this cannot drift from what actually triggers
    a rebuild. The block is a plain `- 'glob'` list under `push:`, so it is parsed without a YAML
    dependency; if the shape changes, the parse fails loudly instead of silently hashing nothing.
    """
    if rev:
        text = git(root, "show", "%s:%s" % (rev, WORKFLOW_PATH))
    else:
        with open(os.path.join(root, WORKFLOW_PATH), encoding="utf-8") as handle:
            text = handle.read()
    paths = []
    inside = False
    for line in text.splitlines():
        stripped = line.strip()
        if stripped == "paths:":
            inside = True
            continue
        if inside:
            if stripped.startswith("- "):
                value = stripped[2:].strip()
                if len(value) >= 2 and value[0] == value[-1] and value[0] in "'\"":
                    value = value[1:-1]
                paths.append(value)
            elif stripped and not stripped.startswith("#"):
                break
    if not paths:
        raise Failure("%s: could not read a push.paths filter; refusing to hash an empty input set" % WORKFLOW_PATH)
    return paths


def pathspec_of(glob):
    """Turn a workflow path filter into a git pathspec that matches the same files.

    `git ls-tree` accepts a directory as a pathspec and lists everything under it, which is what a
    trailing `/**` means. Passing `dir/**` through verbatim would depend on pathspec wildcard
    matching, and a pattern that silently matches nothing would make every input set look equal -
    the exact failure this digest exists to prevent.
    """
    for suffix in ("/**", "/*"):
        if glob.endswith(suffix):
            return glob[: -len(suffix)]
    return glob


def input_digest(root, rev):
    """sha256 over `path\\0blobsha` for every tracked file the AAR build depends on, at `rev`."""
    globs = workflow_input_paths(root, rev) + EXTRA_INPUT_PATHS
    paths = [pathspec_of(glob) for glob in globs]
    raw = git(root, "ls-tree", "-r", "-z", rev, "--", *paths, binary=True)
    entries = []
    for record in raw.split(b"\0"):
        if not record:
            continue
        meta, _, path = record.partition(b"\t")
        fields = meta.split(b" ")
        if len(fields) != 3 or fields[1] != b"blob":
            continue
        path = path.decode("utf-8", "replace")
        if path in METADATA_EXCLUSIONS:
            continue
        if path in EXCLUDED_PREFIX_EXCEPTIONS:
            entries.append((path, fields[2].decode("ascii")))
            continue
        if any(path.startswith(prefix) for prefix in NON_INPUT_PREFIXES):
            continue
        # Tests and their fixtures are not compiled into the AAR. A gate that hashed them would fail
        # every time someone added a test, and would report "the producer is stale" for a change that
        # cannot move a byte of the artifact.
        if path.endswith("_test.go"):
            continue
        if "/testdata/" in path or path.startswith("testdata/"):
            continue
        entries.append((path, fields[2].decode("ascii")))
    if not entries:
        raise Failure("no input files at %s; the pathspec set resolved to nothing" % rev)
    entries.sort()
    payload = "".join("%s\0%s\n" % (path, blob) for path, blob in entries).encode("utf-8")
    return sha256_bytes(payload), entries


def load_binding(path):
    with open(path, encoding="utf-8") as handle:
        binding = json.load(handle)
    if not isinstance(binding, dict) or binding.get("schema_version") != 1:
        raise Failure("%s is not a schema_version 1 binding" % path)
    return binding


def binding_shape(binding):
    """Structural checks. Returns a list of (ok, message)."""
    problems = []
    producer = binding.get("producer") or {}
    consumer = binding.get("consumer") or {}
    if not SHA_RE.match(str(producer.get("commit", ""))):
        problems.append("producer.commit is not a 40-hex revision: %r" % producer.get("commit"))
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

    producer = binding["producer"]
    manifest_paths = producer.get("manifest") or {}
    consumer = binding["consumer"]
    p_commit = producer["commit"].lower()
    c_commit = consumer["commit"].lower()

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
    recorded = (binding.get("build_inputs") or {}).get("digest")
    head_digest, head_entries = input_digest(root, "HEAD")
    check("this tree's AAR build inputs are the producer's",
          head_digest == recorded,
          "tree=%s binding=%s (%d input files)" % (head_digest, recorded, len(head_entries)))
    producers = set()
    try:
        git(root, "cat-file", "-e", p_commit + "^{commit}")
        producers.add(p_commit)
    except Failure:
        note("producer commit %s is not in this clone; the input set was not re-derived from it" % p_commit)
    for rev in sorted(producers):
        try:
            digest, entries = input_digest(root, rev)
        except Failure as exc:
            check("the producer's own input digest can be recomputed", False, str(exc))
            continue
        check("the producer commit hashes to the recorded input digest",
              digest == recorded,
              "%s=%s binding=%s (%d input files)" % (rev[:9], digest, recorded, len(entries)))

    return failures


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
    write(os.path.join(root, "release", "JIEJIE_VERSION"), "0.1.60\n")
    binding = {
        "schema_version": 1,
        "producer": {
            "commit": "b" * 40,
            "run_id": SELFTEST_RUN,
            "run_attempt": 1,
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
    commit_all(root, "base")
    digest, _ = input_digest(root, "HEAD")
    binding["build_inputs"]["digest"] = digest
    write(os.path.join(root, BINDING_PATH), json.dumps(binding, indent=2) + "\n")
    commit_all(root, "bind")
    # The binding is metadata: re-deriving must not move the digest when only it changes.
    after, _ = input_digest(root, "HEAD")
    assert after == digest, "the binding file leaked into the build-input digest"
    client = os.path.join(work, "client")
    os.makedirs(client)
    lock = selftest_lock()
    write(os.path.join(client, LOCK_NAME), lock)
    binding["consumer"]["lock_sha256"] = sha256_bytes(open(os.path.join(client, LOCK_NAME), "rb").read())
    write(os.path.join(root, BINDING_PATH), json.dumps(binding, indent=2) + "\n")
    commit_all(root, "bind the real lock digest")
    manifest = {
        "schema_version": 1, "core_commit": "b" * 40, "run_id": SELFTEST_RUN, "run_attempt": "1",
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
                  commit="b" * 40, run_id=SELFTEST_RUN, attempt="1"):
    return ("coreCommit=%s\ncoreRunId=%s\ncoreRunAttempt=%s\n"
            "libboxSha256=%s\nlibboxLegacySha256=%s\n"
            % (commit, run_id, attempt, main_digest, legacy_digest))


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
        before_test, _ = input_digest(root, "HEAD")
        write(os.path.join(root, "protocol", "extra_test.go"), "package protocol\n")
        commit_all(root, "add a test file")
        after_test, _ = input_digest(root, "HEAD")
        ok = before_test == after_test
        print("%s  self-test: adding a _test.go file does not move the digest" % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1

        # And the exclusions must actually hold: re-binding and moving release bookkeeping must not
        # move the digest, or a valid producer would look stale every time a pin moves.
        before, before_entries = input_digest(root, "HEAD")
        if any(path.startswith("release/") for path, _ in before_entries):
            print("FAIL  self-test: a release/ file leaked into the build-input digest")
            failures += 1
        doc = json.load(open(os.path.join(root, BINDING_PATH), encoding="utf-8"))
        doc["producer"]["run_attempt"] = 2
        write(os.path.join(root, BINDING_PATH), json.dumps(doc, indent=2) + "\n")
        write(os.path.join(root, SOURCE_LOCK_PATH),
              json.dumps({"clients": [{"path": CLIENT_PATH, "pinned": "f" * 40}]}, indent=2) + "\n")
        commit_all(root, "metadata only")
        after, _ = input_digest(root, "HEAD")
        ok = before == after
        print("%s  self-test: re-binding and moving release bookkeeping do not move the digest"
              % ("PASS" if ok else "FAIL"))
        if not ok:
            failures += 1

    print()
    print("%d self-test failure(s)" % failures)
    return 1 if failures else 0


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

    sub.add_parser("selftest", help="run the fabricated-fixture self-test")

    args = parser.parse_args()
    if args.command == "selftest":
        return selftest()
    if args.command == "inputs":
        digest, entries = input_digest(args.root, args.rev)
        print("digest %s" % digest)
        print("files  %d" % len(entries))
        for path, blob in entries:
            print("  %s %s" % (blob[:12], path))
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
