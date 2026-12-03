#!/usr/bin/env python3
"""Prove the Android client's kernel lock matches the kernel run that produced its AARs.

`clients/android` packages two kernel AARs - `libbox.aar` (android-main, API 24+) and
`libbox-legacy.aar` (android-legacy, API 21) - and records which kernel revision it means to ship in
`clients/android/libbox.lock.properties`. The kernel CI produces the AARs and
`android-libbox-manifest.json` (`.github/workflows/android-core-arm64.yml`). Four separate places
therefore carry the same fact, and each of them can drift on its own:

  1. `libbox.lock.properties`   what the CLIENT claims it ships (coreCommit, per-AAR sha256).
  2. `android-libbox-manifest.json`   what the KERNEL RUN actually produced (commit, digests, tags).
  3. `libbox.provenance`        what the kernel BUILDER recorded next to the AARs.
  4. the AAR bytes               what is actually inside `app/libs/`.

The client already gates (1) against (3) and (4) at build time
(`app/build.gradle.kts`, `verifyLibboxProvenance`). This script covers the step that gate cannot:
proving that the revision and bytes the client *pins* are the ones this kernel run *published*.
That is the cross-artifact question a release reviewer asks, and it is the Q4 acceptance for
`otherLegacy` ("a clean Android checkout uses the AAR of the same core SHA").

Why the lock cannot be derived from the manifest at build time: the manifest exists only after the
kernel builds. The lock is committed with the client release so the artifact it ships is auditable
after the run's artifacts expire. Filling it is a release-chain step, which is why an EMPTY
coreCommit is a FAILURE here and only a warning in the Gradle gate.

Usage:
    check-android-client-libbox-lock.py --manifest android-libbox-manifest.json \
                                        --lock clients/android/libbox.lock.properties \
                                        [--aar libbox.aar] [--aar-legacy libbox-legacy.aar] \
                                        [--expected-core-sha <40 hex>]
    check-android-client-libbox-lock.py --selftest

Exit status is 0 only when every check passes. Checks whose optional inputs were not supplied are
reported as SKIP on stdout and do not affect the status, so the script is useful at whatever stage
of a build the artifacts exist - EXCEPT the lock itself, whose absence or emptiness is always a
failure.
"""
import argparse
import hashlib
import json
import os
import re
import subprocess
import sys
import tempfile

SHA_RE = re.compile(r"^[0-9a-f]{40}$")
DIGEST_RE = re.compile(r"^[0-9a-f]{64}$")

MAIN_VARIANT = "android-main"
LEGACY_VARIANT = "android-legacy"


def fail(message):
    print("::error::" + message, file=sys.stderr)
    sys.exit(1)


def check(label, ok, detail=""):
    print("%s  %s%s" % ("PASS" if ok else "FAIL", label, (" - " + detail) if detail else ""))
    return 0 if ok else 1


def skip(label, reason):
    print("SKIP  %s - %s" % (label, reason))
    return 0


def sha256_of(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def read_properties(path):
    """Read a `key=value` file without java.util.Properties (comments, blanks, first '=' wins)."""
    values = {}
    with open(path, encoding="utf-8", errors="replace") as handle:
        for line in handle:
            line = line.strip()
            if not line or line.startswith("#") or line.startswith("!"):
                continue
            key, sep, value = line.partition("=")
            if not sep:
                continue
            values[key.strip()] = value.strip()
    return values


def load_manifest(path):
    try:
        with open(path, encoding="utf-8") as handle:
            manifest = json.load(handle)
    except (OSError, ValueError) as exc:
        fail("cannot read the kernel manifest %s: %s" % (path, exc))
    if not isinstance(manifest, dict):
        fail("the kernel manifest %s is not a JSON object" % path)
    return manifest


def manifest_artifacts(manifest):
    artifacts = manifest.get("artifacts")
    if not isinstance(artifacts, list):
        fail("android-libbox-manifest.json has no artifacts array; it is not the manifest this check reads")
    by_variant = {}
    for entry in artifacts:
        if not isinstance(entry, dict) or "variant" not in entry:
            fail("android-libbox-manifest.json has an artifact entry without a variant: %r" % (entry,))
        by_variant[entry["variant"]] = entry
    return by_variant


def run(manifest_path, lock_path, aar_path, legacy_aar_path, expected_sha):
    failures = 0
    manifest = load_manifest(manifest_path)
    by_variant = manifest_artifacts(manifest)

    # --- the manifest's own identity -------------------------------------------------------------
    commit = str(manifest.get("core_commit", ""))
    failures += check("manifest names a 40-hex core commit", bool(SHA_RE.match(commit)), commit)
    if expected_sha:
        failures += check(
            "manifest core commit is the expected candidate",
            commit == expected_sha.lower(),
            "manifest=%s expected=%s" % (commit, expected_sha),
        )
    for variant, entry in ((MAIN_VARIANT, by_variant.get(MAIN_VARIANT)), (LEGACY_VARIANT, by_variant.get(LEGACY_VARIANT))):
        if entry is None:
            failures += check("manifest carries the %s artifact" % variant, False, "variants=%r" % sorted(by_variant))
            continue
        digest = str(entry.get("sha256", ""))
        failures += check("%s digest is a sha256" % variant, bool(DIGEST_RE.match(digest)), digest)
        tags = entry.get("build_tags") or []
        if variant == MAIN_VARIANT:
            failures += check(
                "%s links the naive outbound" % variant,
                "with_naive_outbound" in tags,
                ",".join(tags),
            )
        else:
            failures += check(
                "%s does NOT link the naive outbound" % variant,
                "with_naive_outbound" not in tags,
                ",".join(tags),
            )
        failures += check("%s records abi android/arm64" % variant, entry.get("abi") == "android/arm64", str(entry.get("abi")))

    # --- the client's lock against the manifest --------------------------------------------------
    if not os.path.isfile(lock_path):
        fail("no kernel lock at %s; the client records no revision, so nothing can be verified" % lock_path)
    lock = read_properties(lock_path)
    lock_commit = lock.get("coreCommit", "")
    if not lock_commit:
        failures += check(
            "the client lock pins a core commit",
            False,
            "clients/android/libbox.lock.properties has an empty coreCommit; fill it from this run",
        )
    else:
        failures += check("the client lock names a 40-hex revision", bool(SHA_RE.match(lock_commit)), lock_commit)
        failures += check(
            "the client lock revision is the manifest's core commit",
            lock_commit.lower() == commit,
            "lock=%s manifest=%s" % (lock_commit, commit),
        )

    for variant, key, entry in (
        (MAIN_VARIANT, "libboxSha256", by_variant.get(MAIN_VARIANT)),
        (LEGACY_VARIANT, "libboxLegacySha256", by_variant.get(LEGACY_VARIANT)),
    ):
        recorded = lock.get(key, "")
        if not recorded:
            # Not fatal: the revision is the identity a release has to match, and a digest can be
            # added afterwards. It is reported so a release reviewer sees that the byte-level binding
            # is weaker than it could be.
            print("NOTE  the client lock records no %s; %s is bound by revision only" % (key, variant))
            continue
        failures += check("the client lock's %s is a sha256" % key, bool(DIGEST_RE.match(recorded)), recorded)
        if entry is not None:
            failures += check(
                "the client lock's %s is the manifest's %s digest" % (key, variant),
                recorded.lower() == str(entry.get("sha256", "")).lower(),
                "lock=%s manifest=%s" % (recorded, entry.get("sha256")),
            )

    # --- the AAR bytes, when this stage has them -------------------------------------------------
    for variant, key, path in (
        (MAIN_VARIANT, "libboxSha256", aar_path),
        (LEGACY_VARIANT, "libboxLegacySha256", legacy_aar_path),
    ):
        if not path:
            continue
        if not os.path.isfile(path):
            failures += check("%s is present at %s" % (variant, path), False)
            continue
        actual = sha256_of(path)
        entry = by_variant.get(variant) or {}
        failures += check(
            "the AAR bytes on disk are the manifest's %s" % variant,
            actual == str(entry.get("sha256", "")).lower(),
            "disk=%s manifest=%s" % (actual, entry.get("sha256")),
        )
        recorded = lock.get(key, "")
        if recorded:
            failures += check(
                "the AAR bytes on disk are the ones the client lock records (%s)" % key,
                actual == recorded.lower(),
                "disk=%s lock=%s" % (actual, recorded),
            )

    print()
    if failures:
        print("%d check(s) FAILED: the client does not ship the core this kernel run produced." % failures)
        return 1
    print("all checks passed: the Android client's lock names the core this run published.")
    return 0


# ---------------------------------------------------------------------------
# self-test
# ---------------------------------------------------------------------------
#
# The real inputs do not exist on a workstation without a kernel build, so the logic is exercised
# against fabricated manifests and locks. Both directions are asserted: a matching pair passes, and
# each of the four ways the chain can drift FAILS. A checker that has only ever been seen to pass is
# a checker nobody knows the value of.
SELFTEST_COMMIT = "b" * 40


def write_manifest(path, commit=SELFTEST_COMMIT, main_digest=None, legacy_digest=None,
                   main_tags=("with_naive_outbound", "with_low_memory"), legacy_tags=("with_low_memory",)):
    main_digest = main_digest or "1" * 64
    legacy_digest = legacy_digest or "2" * 64
    document = {
        "schema_version": 1,
        "target": "android/arm64",
        "core_commit": commit,
        "artifacts": [
            {"variant": MAIN_VARIANT, "artifact": "libbox.aar", "build_profile": "android-main",
             "build_tags": list(main_tags), "abi": "android/arm64", "bytes": 1, "sha256": main_digest},
            {"variant": LEGACY_VARIANT, "artifact": "libbox-legacy.aar", "build_profile": "android-legacy",
             "build_tags": list(legacy_tags), "abi": "android/arm64", "bytes": 1, "sha256": legacy_digest},
        ],
    }
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(document, handle, indent=2)
        handle.write("\n")


def write_lock(path, commit=SELFTEST_COMMIT, main_digest="1" * 64, legacy_digest="2" * 64):
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write("# fabricated lock for the self-test\n")
        handle.write("coreCommit=%s\n" % commit)
        handle.write("libboxSha256=%s\n" % main_digest)
        handle.write("libboxLegacySha256=%s\n" % legacy_digest)


def run_case(script, work, name, mutate, want):
    """mutate() edits the manifest/lock/aar files; want is 0 (pass) or 1 (fail)."""
    manifest = os.path.join(work, "manifest.json")
    lock = os.path.join(work, "lock.properties")
    main_aar = os.path.join(work, "libbox.aar")
    legacy_aar = os.path.join(work, "libbox-legacy.aar")
    for path, payload in ((main_aar, b"main"), (legacy_aar, b"legacy")):
        with open(path, "wb") as handle:
            handle.write(payload)
    main_digest = hashlib.sha256(b"main").hexdigest()
    legacy_digest = hashlib.sha256(b"legacy").hexdigest()
    write_manifest(manifest, main_digest=main_digest, legacy_digest=legacy_digest)
    write_lock(lock, main_digest=main_digest, legacy_digest=legacy_digest)
    mutate(manifest, lock, main_aar, legacy_aar)
    result = subprocess.run(
        [sys.executable, script, "--manifest", manifest, "--lock", lock,
         "--aar", main_aar, "--aar-legacy", legacy_aar],
        capture_output=True, text=True,
    )
    ok = result.returncode == want
    print("%s  self-test: %s (exit %d, wanted %d)" % ("PASS" if ok else "FAIL", name, result.returncode, want))
    if not ok:
        print(result.stdout)
        print(result.stderr)
    return 0 if ok else 1


def selftest(script):
    failures = 0
    with tempfile.TemporaryDirectory() as work:
        def noop(*_):
            return None

        def lock_wrong_commit(manifest, lock, *_):
            write_lock(lock, commit="c" * 40)

        def lock_wrong_digest(manifest, lock, *_):
            write_lock(lock, main_digest="3" * 64)

        def lock_empty_commit(manifest, lock, *_):
            write_lock(lock, commit="")

        def manifest_legacy_has_naive(manifest, lock, *_):
            main = hashlib.sha256(b"main").hexdigest()
            legacy = hashlib.sha256(b"legacy").hexdigest()
            write_manifest(manifest, main_digest=main, legacy_digest=legacy,
                           legacy_tags=("with_naive_outbound", "with_low_memory"))

        def aar_bytes_changed(manifest, lock, main_aar, *_):
            with open(main_aar, "wb") as handle:
                handle.write(b"different bytes")

        failures += run_case(script, work, "a matching chain passes", noop, 0)
        failures += run_case(script, work, "a lock pinning another revision fails", lock_wrong_commit, 1)
        failures += run_case(script, work, "a lock pinning another main digest fails", lock_wrong_digest, 1)
        failures += run_case(script, work, "an empty lock revision fails", lock_empty_commit, 1)
        failures += run_case(script, work, "a legacy manifest carrying the naive outbound fails",
                             manifest_legacy_has_naive, 1)
        failures += run_case(script, work, "AAR bytes that are not the manifest's fail", aar_bytes_changed, 1)
    print()
    print("%d self-test failure(s)" % failures)
    return 1 if failures else 0


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--manifest", help="android-libbox-manifest.json from the kernel run")
    parser.add_argument("--lock", help="clients/android/libbox.lock.properties")
    parser.add_argument("--aar", help="libbox.aar as it will be packaged")
    parser.add_argument("--aar-legacy", help="libbox-legacy.aar as it will be packaged")
    parser.add_argument("--expected-core-sha", help="the candidate commit the release is for (40 hex)")
    parser.add_argument("--selftest", action="store_true", help="run the fabricated-fixture self-test")
    args = parser.parse_args()

    if args.selftest:
        return selftest(os.path.abspath(__file__))
    if not args.manifest or not args.lock:
        parser.error("--manifest and --lock are required (or use --selftest)")
    if args.expected_core_sha and not SHA_RE.match(args.expected_core_sha.lower()):
        parser.error("--expected-core-sha must be a 40-hex revision")
    return run(args.manifest, args.lock, args.aar, args.aar_legacy,
               args.expected_core_sha.lower() if args.expected_core_sha else None)


if __name__ == "__main__":
    raise SystemExit(main())
