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
      "record": {"artifact": "...", "file": "BUILD-RECORD.txt", "sha256": "...", "bytes": 123},
      // or "manifest": {...} - the Android release profiles write a manifest, the inventory
      // workflow writes a BUILD-RECORD; a record may carry either, and whichever it carries is
      // checked.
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


def _version_problems(record, label, binding_version, lock):
    """The version-only problems for one additional producer record.

    Kept in one function so the E05 preflight can tell a legitimate pending version change (record
    and lock both name the current tree's new version) apart from an inconsistent record. The
    strict ABI verifier still reports these as failures until the producer is re-bound.
    """
    problems = []
    record_version = str(record.get("version", ""))
    if record_version != binding_version:
        problems.append("%s: record version %r != binding version %r"
                        % (label, record_version, binding_version))
    if binding_version and lock.get("coreVersionX8664", "") != binding_version:
        problems.append("%s: lock coreVersionX8664=%r, binding version=%r"
                        % (label, lock.get("coreVersionX8664", ""), binding_version))
    return problems


def version_drift_problems(binding, lock):
    """Return every additional-ABI problem that is purely a version mismatch.

    A caller comparing this list with the full `verify_additional_producers` problems can tell
    whether an ABI failure is only the legal pending version drift or contains another error.
    """
    problems = []
    binding_version = str((binding.get("producer") or {}).get("version", ""))
    for index, record in enumerate(binding.get("additional_producers") or []):
        label = record.get("abi") or "additional_producers[%d]" % index
        problems.extend(_version_problems(record, label, binding_version, lock))
    return problems


def verify_additional_producers(binding, lock, record_paths=None, provenance_paths=None,
                              payload_paths=None):
    """Return (problems, notes) for every additional producer record.

    `record_paths` / `provenance_paths` / `payload_paths` map a label to a local file. When a file is
    given its digest (and byte count, where the record declares one) is compared; when it is not, the
    identity is still checked and a NOTE says the bytes were not.
    """
    problems = []
    notes = []
    record_paths = record_paths or {}
    provenance_paths = provenance_paths or {}
    payload_paths = payload_paths or {}

    for index, record in enumerate(binding.get("additional_producers") or []):
        label = record.get("abi") or "additional_producers[%d]" % index
        commit = str(record.get("commit", ""))
        if not SHA_RE.match(commit):
            problems.append("%s: commit is not a 40-hex revision: %r" % (label, commit))
        binding_version = str((binding.get("producer") or {}).get("version", ""))
        problems.extend(_version_problems(record, label, binding_version, lock))
        for field in ("run_id", "run_attempt"):
            if not str(record.get(field, "")).isdigit():
                problems.append("%s: %s is not numeric: %r" % (label, field, record.get(field)))

        # The producer must name the sing-ffi toolchain. gomobile was retired when libbox moved to
        # sing-ffi beta.5 value types; a record that still carries the old fields belongs to a
        # producer built by a different generator and cannot authorise new-release bytes.
        toolchain = record.get("toolchain") or {}
        if not isinstance(toolchain, dict):
            problems.append("%s: toolchain is not an object" % label)
            toolchain = {}
        for removed in ("gomobile_version", "gomobile_source", "gomobile"):
            if removed in toolchain or removed in record:
                problems.append("%s: records the removed gomobile field %r" % (label, removed))
        for required_tool in ("sing_ffi_version", "kotlin_version", "ndk_version", "jdk_version"):
            if not str(toolchain.get(required_tool, "")).strip():
                problems.append("%s: toolchain.%s is missing" % (label, required_tool))

        # The producer's build record: `record` for the inventory workflow, `manifest` for the
        # Android release profiles. Exactly one of them has to be present and complete.
        blocks = [(name, record[name]) for name in ("record", "manifest") if record.get(name)]
        if len(blocks) != 1:
            problems.append("%s: expected exactly one of `record` / `manifest`, found %d"
                            % (label, len(blocks)))
        else:
            name, block = blocks[0]
            if not SHA256_RE.match(str(block.get("sha256", ""))):
                problems.append("%s: %s.sha256 is not a sha256: %r" % (label, name, block.get("sha256")))
            if not isinstance(block.get("bytes"), int) or block.get("bytes", 0) <= 0:
                problems.append("%s: %s.bytes is not a positive integer" % (label, name))
            path = record_paths.get(label)
            if path:
                if not os.path.isfile(path):
                    problems.append("%s: the %s was supplied but is missing at %s" % (label, name, path))
                else:
                    actual = _sha256_file(path)
                    if actual != block.get("sha256") or os.path.getsize(path) != block.get("bytes"):
                        problems.append(
                            "%s: %s on disk is %d B %s, the record says %d B %s"
                            % (label, name, os.path.getsize(path), actual,
                               block.get("bytes"), block.get("sha256")))
            else:
                notes.append("%s: no %s supplied, so its digest was not re-checked" % (label, name))

        provenance = record.get("provenance") or {}
        if not SHA256_RE.match(str(provenance.get("sha256", ""))):
            problems.append("%s: provenance.sha256 is not a sha256: %r"
                            % (label, provenance.get("sha256")))
        path = provenance_paths.get(label)
        if path:
            if not os.path.isfile(path):
                problems.append("%s: the provenance was supplied but is missing at %s" % (label, path))
            elif _sha256_file(path) != provenance.get("sha256"):
                problems.append("%s: provenance on disk is %s, the record says %s"
                                % (label, _sha256_file(path), provenance.get("sha256")))
        else:
            notes.append("%s: no provenance supplied, so its digest was not re-checked" % label)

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
            if not isinstance(entry.get("bytes"), int) or entry.get("bytes", 0) <= 0:
                problems.append("%s: %s.bytes is not a positive integer" % (label, variant))

        # the lock has to pin exactly these bytes, and the attempt has to be the record's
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
        if keys.get("coreRunAttempt"):
            recorded = lock.get(keys["coreRunAttempt"])
            if str(recorded) != str(record.get("run_attempt")):
                problems.append("%s: lock %s=%r, record run_attempt=%r"
                                % (label, keys["coreRunAttempt"], recorded, record.get("run_attempt")))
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

        # payload bytes, when they are on disk. A payload that was not supplied is a NOTE: the bytes
        # are pinned by the client's own provenance gate, which fails outright when a lock pins an ABI
        # whose AAR is missing, so this layer reports what it could not check instead of staying silent.
        for variant, entry in by_variant.items():
            path = payload_paths.get(label + "/" + variant) or payload_paths.get(variant)
            if not path:
                notes.append("%s: no %s payload supplied, so its bytes were not re-checked"
                             % (label, variant))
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
    import argparse

    parser = argparse.ArgumentParser(description="Verify the additional per-ABI producers")
    parser.add_argument("--binding", required=True, help="release/android-libbox-binding.json")
    parser.add_argument("--lock", required=True, help="clients/android/libbox.lock.properties")
    parser.add_argument("--record", action="append", default=[],
                        help="abi=path of the producer's build record / manifest")
    parser.add_argument("--provenance", action="append", default=[],
                        help="abi=path of the producer's libbox.provenance")
    parser.add_argument("--payload", action="append", default=[],
                        help="abi/variant=path of a downloaded AAR")
    arguments = parser.parse_args()

    binding = json.load(open(arguments.binding, encoding="utf-8"))
    lock = {}
    for line in open(arguments.lock, encoding="utf-8"):
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        lock[key.strip()] = value.strip()

    def pairs(items):
        result = {}
        for item in items:
            key, _, value = item.partition("=")
            result[key] = value
        return result

    found_problems, found_notes = verify_additional_producers(
        binding, lock,
        record_paths=pairs(arguments.record),
        provenance_paths=pairs(arguments.provenance),
        payload_paths=pairs(arguments.payload),
    )
    for note in found_notes:
        print("NOTE  " + note)
    for problem in found_problems:
        print("FAIL  " + problem)
    print("%d problem(s), %d note(s)" % (len(found_problems), len(found_notes)))
    raise SystemExit(1 if found_problems else 0)
