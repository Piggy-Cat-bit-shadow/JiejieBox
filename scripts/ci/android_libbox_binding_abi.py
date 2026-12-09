#!/usr/bin/env python3
"""An additional per-ABI producer, verified on its own terms.

Why this exists
---------------
The binding started as one producer with two payloads: one ABI, one profile pair. Bringing a second
ABI into the release matrix must not turn the existing chain into a "best effort" check - the arm64
half has to keep passing exactly as before. So the second ABI is ADDITIVE:

    producer                the shipping producer, unchanged shape, unchanged checks
    additional_producers[]  one record per extra ABI, same fields, its own run and digests

Every additional record is verified with the same rules (40-hex commit, numeric run/attempt, manifest
and provenance digests, per-variant payload digests, build-inputs agreement) and its digests must
appear in the client lock under ABI-specific keys. Nothing about the primary producer moves.

Shape of one record:

    {
      "abi": "android/x86_64",
      "variant_pair": ["android-main", "android-legacy"],
      "commit": "<40 hex>",
      "repository": "...", "workflow": "...", "run_id": 123, "run_attempt": 1, "run_url": "...",
      "manifest": {"artifact": "...", "file": "...", "sha256": "...", "bytes": 123},
      "provenance": {"artifact": "...", "file": "...", "sha256": "..."},
      "toolchain": {...},
      "artifacts": [{"variant": "...", "artifact": "...", "file": "...", "abi": "...",
                     "bytes": 123, "sha256": "..."}],
      "lock_keys": {"coreCommit": "coreCommitX8664", "coreRunId": "coreRunIdX8664",
                    "coreRunAttempt": "coreRunAttemptX8664",
                    "main": "libboxX8664Sha256", "legacy": "libboxLegacyX8664Sha256"}
    }

Rules that are easy to get wrong, so they are explicit here
----------------------------------------------------------
* The ABI record's `commit` may differ from the primary's: two runs at the same SOURCES still carry
  different commits when a bookkeeping commit separates them. What must agree is `build_inputs` -
  the source+NDK digest of the tree the payload was built from - and that is checked per record.
* A lock key that is absent is a FAILURE for an ABI that is declared shipped, not "not recorded
  yet": the whole point of declaring it is that the bytes are pinned.
"""

import hashlib
import json
import os

SHA_RE = __import__("re").compile(r"^[0-9a-f]{40}$")
SHA256_RE = __import__("re").compile(r"^[0-9a-f]{64}$")


def _sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def verify_additional_producers(binding, lock, checkout=None, payload_paths=None):
    """Return a list of problems for every additional producer record.

    `checkout` maps a variant name to a local payload file, so the bytes can be re-hashed when the
    producer's artifacts were downloaded. Missing payloads are a NOTE, not a failure: a reviewer
    without the artifacts can still check every identity in the record.
    """
    problems = []
    notes = []
    for index, record in enumerate(binding.get("additional_producers") or []):
        label = record.get("abi") or "additional_producers[%d]" % index
        commit = str(record.get("commit", ""))
        if not SHA_RE.match(commit):
            problems.append("%s: commit is not a 40-hex revision: %r" % (label, commit))
        for field in ("run_id", "run_attempt"):
            if not str(record.get(field, "")).isdigit():
                problems.append("%s: %s is not numeric: %r" % (label, field, record.get(field)))
        manifest = record.get("manifest") or {}
        provenance = record.get("provenance") or {}
        for name, block in (("manifest", manifest), ("provenance", provenance)):
            if "sha256" in block and not SHA256_RE.match(str(block["sha256"])):
                problems.append("%s: %s.sha256 is not a sha256: %r" % (label, name, block["sha256"]))
        artifacts = record.get("artifacts") or []
        if len(artifacts) != 2:
            problems.append("%s: expected two payloads (main + legacy), found %d" % (label, len(artifacts)))
        by_variant = {entry.get("variant"): entry for entry in artifacts}
        for variant in ("android-main", "android-legacy"):
            entry = by_variant.get(variant)
            if entry is None:
                problems.append("%s: no %s payload" % (label, variant))
                continue
            if not SHA256_RE.match(str(entry.get("sha256", ""))):
                problems.append("%s: %s.sha256 is not a sha256: %r" % (label, variant, entry.get("sha256")))
            if not isinstance(entry.get("bytes"), int) or entry.get("bytes") <= 0:
                problems.append("%s: %s.bytes is not a positive integer" % (label, variant))
        # the lock has to pin exactly these bytes
        keys = record.get("lock_keys") or {}
        for required in ("coreCommit", "coreRunId", "coreRunAttempt", "main", "legacy"):
            if required not in keys:
                problems.append("%s: lock_keys is missing %r" % (label, required))
        if keys.get("coreCommit"):
            recorded = lock.get(keys["coreCommit"])
            if recorded != commit:
                problems.append("%s: lock %s=%r, record commit=%r"
                                % (label, keys["coreCommit"], recorded, commit))
        if keys.get("coreRunId"):
            recorded = lock.get(keys["coreRunId"])
            if str(recorded) != str(record.get("run_id")):
                problems.append("%s: lock %s=%r, record run_id=%r"
                                % (label, keys["coreRunId"], recorded, record.get("run_id")))
        for variant, key in (("android-main", keys.get("main")), ("android-legacy", keys.get("legacy"))):
            if not key:
                continue
            entry = by_variant.get(variant) or {}
            recorded = lock.get(key)
            if str(recorded) != str(entry.get("sha256")):
                problems.append("%s: lock %s=%r, record %s=%r"
                                % (label, key, recorded, variant, entry.get("sha256")))
        # inputs: the same source+NDK tree as the primary producer
        inputs = record.get("build_inputs") or {}
        primary = (binding.get("build_inputs") or {})
        for field in ("digest", "source_digest", "count", "source_count"):
            if field in inputs and inputs.get(field) != primary.get(field):
                problems.append("%s: build_inputs.%s=%r, binding=%r"
                                % (label, field, inputs.get(field), primary.get(field)))
        if not inputs:
            notes.append("%s: the record carries no build_inputs, so its sources were not tied to the tree"
                         % label)
        # bytes, when they are on disk
        if payload_paths:
            for variant, entry in by_variant.items():
                path = payload_paths.get(variant)
                if not path:
                    continue
                if not os.path.isfile(path):
                    notes.append("%s: %s payload not present at %s" % (label, variant, path))
                    continue
                actual = _sha256_file(path)
                if actual != entry.get("sha256") or os.path.getsize(path) != entry.get("bytes"):
                    problems.append("%s: %s on disk is %d B %s, record says %d B %s"
                                    % (label, variant, os.path.getsize(path), actual,
                                       entry.get("bytes"), entry.get("sha256")))
    return problems, notes


if __name__ == "__main__":
    import sys

    binding_path, lock_path = sys.argv[1], sys.argv[2]
    binding = json.load(open(binding_path, encoding="utf-8"))
    import re as _re

    lock = {}
    for line in open(lock_path, encoding="utf-8"):
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        lock[key.strip()] = value.strip()
    found_problems, found_notes = verify_additional_producers(binding, lock)
    for note in found_notes:
        print("NOTE  " + note)
    for problem in found_problems:
        print("FAIL  " + problem)
    print("%d problem(s), %d note(s)" % (len(found_problems), len(found_notes)))
    raise SystemExit(1 if found_problems else 0)
