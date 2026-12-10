#!/usr/bin/env python3
"""Verify the two signed SFA release APKs and the updater metadata that ships beside them.

The SFA client (``clients/android``, pinned by the parent tree's gitlink) publishes ONE signed
release APK per ABIs the kernel ships - ``arm64-v8a`` and ``x86_64`` - under the names its
``GitHubUpdateChecker`` looks for::

    JiejieBox-<version>-arm64-v8a.apk
    JiejieBox-<version>-x86_64.apk
    JiejieBox-version-metadata.json

There are two callers and therefore two modes:

``build``
    Runs in the signing job, where the Android SDK is installed. It reads the APKs Gradle just
    produced, checks the package id, version name/code, minSdk, native-code list, APK signing
    certificate and, for each ABI, that the packaged ``lib/lib<abi>/libbox.so`` is byte-identical
    to the matching frozen producer AAR's ``jni/lib<abi>/libbox.so``. It then writes the public
    metadata and an internal record into a clean staging directory.

``release``
    Runs in the kernel release stage and in tagged recovery, where the APK bytes are downloaded
    from the run that built them. It proves the downloaded set is exactly the three public files
    plus the internal record, that every APK digest is the record's, that every packaged
    ``libbox.so`` digest is the record's, that the metadata names this release, and - when the
    binding/client tree is available - that the record names the frozen producers and the locked
    client. When ``aapt2``/``apksigner`` are available (or ``--require-tools`` is given) it also
    re-runs the device-visible package/version/certificate checks on the downloaded bytes.

Why a record and not just the APK digest
----------------------------------------
The record is the bridge between the two modes. The signing job is the only place the owner key
and the AARs exist, so it is the only place that can prove "these bytes are signed by that
certificate and carry that kernel". The release side can then verify the downloaded bytes against
that proof without holding the key, and a tagged recovery - which never rebuilds - gets the same
assurance from the artifact it downloads.

Exit status is 0 only when every check passes. ``FAIL:`` lines name the fact that disagreed.
"""

import argparse
import glob
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys

EXPECTED_PACKAGE = "io.github.piggycatbitshadow.jiejiebox"
ABIS = ("arm64-v8a", "x86_64")
METADATA_NAME = "JiejieBox-version-metadata.json"
RECORD_NAME = "SFA-apk-record.json"
RECORD_SCHEMA = 1
MIN_SDK = 24

PACKAGE_RE = re.compile(
    r"^package: name='([^']*)' versionCode='([^']*)' versionName='([^']*)'", re.MULTILINE
)
SDK_RE = re.compile(r"^(?:minSdkVersion|sdkVersion):'([0-9]+)'", re.MULTILINE)
NATIVE_RE = re.compile(r"^native-code:(.*)$", re.MULTILINE)
CERT_RE = re.compile(
    r"(?:Signer #1|V[0-9]+ Signer):?\s*certificate SHA-256 digest:\s*([0-9A-Fa-f:]+)"
)


def fail(message):
    print("FAIL: " + message, file=sys.stderr)
    raise SystemExit(1)


def note(message):
    print("NOTE: " + message)


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def normalize_cert(value):
    text = re.sub(r"[^0-9A-Fa-f]", "", value or "").lower()
    if not re.fullmatch(r"[0-9a-f]{64}", text):
        fail("certificate SHA-256 %r is not 64 hex characters" % value)
    return text


def apk_name(version, abi):
    return "JiejieBox-%s-%s.apk" % (version, abi)


def aar_name(abi):
    return "libbox.aar" if abi == "arm64-v8a" else "libbox-x86_64.aar"


def find_tool(name):
    # The SDK the job installed and pinned is the authority, not whatever PATH names first.
    # A runner image can put a wrapper or an older build-tools directory ahead of the one
    # `setup-android` installed; if that wrapper exits 0 while printing no signer, a correctly
    # signed APK reads as unsigned (0.1.60's first SFA run did exactly that: the explicit
    # build-tools 36.0.0 path printed the expected certificate, while the verifier's PATH lookup
    # produced no digest). Both callers - the signing job and the release gate - set ANDROID_HOME.
    roots = [os.environ.get("ANDROID_HOME"), os.environ.get("ANDROID_SDK_ROOT")]
    for root in [root for root in roots if root]:
        candidates = sorted(glob.glob(os.path.join(root, "build-tools", "*", name)))
        if candidates:
            return candidates[-1]
        candidate = os.path.join(root, "platform-tools", name)
        if os.path.isfile(candidate):
            return candidate
    return shutil.which(name)


def run_tool(tool, args, what):
    result = subprocess.run(
        [tool] + args, capture_output=True, text=True, errors="replace"
    )
    if result.returncode != 0:
        fail("%s failed for %s (exit %d): %s %s"
             % (what, os.path.basename(args[-1]), result.returncode,
                result.stdout.strip(), result.stderr.strip()))
    return result.stdout + "\n" + result.stderr


def parse_badging(text, apk):
    package = PACKAGE_RE.search(text)
    if not package:
        fail("aapt2 printed no package line for %s" % apk)
    sdk = SDK_RE.search(text)
    if not sdk:
        fail("aapt2 printed no sdkVersion for %s" % apk)
    native = NATIVE_RE.search(text)
    natives = re.findall(r"'([^']+)'", native.group(1)) if native else []
    return {
        "package": package.group(1),
        "version_code": int(package.group(2)),
        "version_name": package.group(3),
        "min_sdk": int(sdk.group(1)),
        "native_code": natives,
        "debuggable": "application-debuggable" in text.splitlines(),
    }


def parse_cert(text, apk, tool):
    match = CERT_RE.search(text)
    if not match:
        fail("apksigner printed no Signer #1 SHA-256 digest for %s (tool=%s, output=%r)"
             % (apk, tool, text[-800:]))
    return normalize_cert(match.group(1))


def zip_entry_bytes(path, entry, label):
    import zipfile

    try:
        with zipfile.ZipFile(path) as archive:
            return archive.read(entry)
    except KeyError:
        fail("%s has no %s" % (label, entry))
    except Exception as exc:  # noqa: BLE001 - the message is the product
        fail("%s is not a readable zip (%s): %s" % (label, path, exc))


def verify_apk_with_tools(apk, abi, expected_version, expected_version_code, expected_cert):
    aapt2 = find_tool("aapt2")
    apksigner = find_tool("apksigner")
    if not aapt2 or not apksigner:
        return None
    badging = parse_badging(run_tool(aapt2, ["dump", "badging", apk], "aapt2"), apk)
    signature = parse_cert(
        run_tool(apksigner, ["verify", "--print-certs", apk], "apksigner"), apk, apksigner
    )
    if badging["package"] != EXPECTED_PACKAGE:
        fail("%s package is %r, expected %r"
             % (os.path.basename(apk), badging["package"], EXPECTED_PACKAGE))
    if badging["debuggable"]:
        fail("%s is marked debuggable" % os.path.basename(apk))
    if badging["version_name"] != expected_version:
        fail("%s versionName is %r, expected %r"
             % (os.path.basename(apk), badging["version_name"], expected_version))
    if badging["version_code"] != expected_version_code:
        fail("%s versionCode is %d, expected %d"
             % (os.path.basename(apk), badging["version_code"], expected_version_code))
    if badging["min_sdk"] != MIN_SDK:
        fail("%s minSdk is %d, expected the API %d product floor"
             % (os.path.basename(apk), badging["min_sdk"], MIN_SDK))
    if abi not in badging["native_code"]:
        fail("%s does not declare native-code %r (got %r)"
             % (os.path.basename(apk), abi, badging["native_code"]))
    if signature != expected_cert:
        fail("%s signing certificate is %s, expected %s"
             % (os.path.basename(apk), signature, expected_cert))
    return badging


def load_binding(path):
    if not path or not os.path.isfile(path):
        return None
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def binding_kernel(binding):
    if not binding:
        return {}
    primary = binding.get("producer") or {}
    kernel = {
        "arm64-v8a": {
            "commit": primary.get("commit", ""),
            "run_id": primary.get("run_id"),
            "run_attempt": primary.get("run_attempt"),
        }
    }
    for record in binding.get("additional_producers") or []:
        if record.get("abi") == "android/x86_64":
            kernel["x86_64"] = {
                "commit": record.get("commit", ""),
                "run_id": record.get("run_id"),
                "run_attempt": record.get("run_attempt"),
            }
    return kernel


def client_commit(root, supplied=""):
    if supplied:
        return supplied
    try:
        return subprocess.check_output(
            ["git", "-C", root, "rev-parse", "HEAD:clients/android"],
            text=True, stderr=subprocess.DEVNULL,
        ).strip()
    except (OSError, subprocess.CalledProcessError):
        return ""


def lock_digest(client_tree):
    path = os.path.join(client_tree, "libbox.lock.properties")
    if not os.path.isfile(path):
        return ""
    return sha256_file(path)


def build_record(apks, version, version_code, cert, client, binding, kernel, lock_sha):
    return {
        "schema_version": RECORD_SCHEMA,
        "release_version": version,
        "version_code": version_code,
        "client_commit": client,
        "client_lock_sha256": lock_sha,
        "signing_cert_sha256": cert,
        "kernel": kernel,
        "apks": apks,
        "binding_producer": (binding or {}).get("producer", {}).get("run_id"),
    }


def write_json(path, document):
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        json.dump(document, handle, indent=2, sort_keys=True)
        handle.write("\n")


def verify_build(args):
    version = args.version
    if args.kernel_version and args.kernel_version != version:
        fail("client versionName %r is not the kernel release %r"
             % (version, args.kernel_version))
    expected_cert = normalize_cert(args.cert_sha256)
    binding = load_binding(args.binding)
    kernel = binding_kernel(binding)
    client = client_commit(args.root, args.client_commit)
    if binding and (not client or (binding.get("consumer") or {}).get("commit") != client):
        fail("binding consumer is %s, the parent-tree gitlink is %s"
             % ((binding.get("consumer") or {}).get("commit"), client))
    lock_sha = lock_digest(os.path.join(args.root, "clients", "android"))
    if binding and (not lock_sha or (binding.get("consumer") or {}).get("lock_sha256") != lock_sha):
        fail("binding consumer.lock_sha256 is %s, clients/android/libbox.lock.properties is %s"
             % ((binding.get("consumer") or {}).get("lock_sha256"), lock_sha))

    os.makedirs(args.out_dir, exist_ok=True)
    if os.listdir(args.out_dir):
        fail("output directory must be empty: %s" % args.out_dir)

    apks = {}
    for abi in ABIS:
        apk = os.path.join(args.apk_dir, apk_name(version, abi))
        aar = os.path.join(args.aars_dir, aar_name(abi))
        if not os.path.isfile(apk):
            fail("Gradle produced no %s" % apk)
        if not os.path.isfile(aar):
            fail("the frozen %s AAR is not staged at %s" % (abi, aar))

        badging = verify_apk_with_tools(apk, abi, version, args.version_code, expected_cert)
        if badging is None:
            fail("aapt2/apksigner are required in the signing job; neither could be found")

        packaged = zip_entry_bytes(apk, "lib/%s/libbox.so" % abi, os.path.basename(apk))
        expected = zip_entry_bytes(aar, "jni/%s/libbox.so" % abi, os.path.basename(aar))
        if packaged != expected:
            fail("%s lib/%s/libbox.so is not the frozen AAR's jni/%s/libbox.so"
                 % (os.path.basename(apk), abi, abi))
        if version.encode() not in packaged:
            fail("%s libbox.so does not carry the release version atom %s"
                 % (os.path.basename(apk), version))
        producer_commit = ""
        if binding:
            producer_commit = str((binding.get("producer") or {}).get("commit", ""))
            if abi != "arm64-v8a":
                for extra in binding.get("additional_producers") or []:
                    if str(extra.get("abi", "")).endswith(abi):
                        producer_commit = str(extra.get("commit", ""))
                        break
        if producer_commit and producer_commit.encode() not in packaged:
            fail("%s libbox.so does not carry the producer commit %s"
                 % (os.path.basename(apk), producer_commit))
        packaged_sha = hashlib.sha256(packaged).hexdigest()
        aar_sha = hashlib.sha256(expected).hexdigest()

        apks[abi] = {
            "name": apk_name(version, abi),
            "sha256": sha256_file(apk),
            "package": badging["package"],
            "version_code": badging["version_code"],
            "version_name": badging["version_name"],
            "min_sdk": badging["min_sdk"],
            "native_code": badging["native_code"],
            "libbox_entry": "lib/%s/libbox.so" % abi,
            "libbox_sha256": packaged_sha,
            "aar": os.path.basename(aar),
            "aar_libbox_sha256": aar_sha,
        }
        shutil.copyfile(apk, os.path.join(args.out_dir, apk_name(version, abi)))
        print("PASS: %s package=%s version=%s (%d) minSdk=%d cert=%s libbox=%s"
              % (apk_name(version, abi), badging["package"], badging["version_name"],
                 badging["version_code"], badging["min_sdk"], expected_cert, packaged_sha))

    metadata = {"version_code": args.version_code, "version_name": version}
    write_json(os.path.join(args.out_dir, METADATA_NAME), metadata)
    record = build_record(apks, version, args.version_code, expected_cert, client,
                          binding, kernel, lock_sha)
    write_json(os.path.join(args.out_dir, RECORD_NAME), record)
    print("PASS: build metadata + internal record written to %s" % args.out_dir)
    return 0


def load_json(path, label):
    try:
        with open(path, encoding="utf-8") as handle:
            return json.load(handle)
    except (OSError, ValueError) as exc:
        fail("%s is unreadable (%s): %s" % (label, path, exc))


def verify_release(args):
    directory = args.dir
    if not os.path.isdir(directory):
        fail("the SFA payload directory %s does not exist" % directory)
    expected_names = {apk_name(args.version, abi) for abi in ABIS} | {METADATA_NAME, RECORD_NAME}
    actual_names = {name for name in os.listdir(directory)
                    if os.path.isfile(os.path.join(directory, name))}
    missing = sorted(expected_names - actual_names)
    extra = sorted(actual_names - expected_names)
    if missing:
        fail("the SFA payload is missing %s" % ", ".join(missing))
    if extra:
        fail("the SFA payload carries non-contract file(s): %s" % ", ".join(extra))

    metadata = load_json(os.path.join(directory, METADATA_NAME), "the updater metadata")
    if metadata.get("version_name") != args.version:
        fail("metadata version_name is %r, expected %r"
             % (metadata.get("version_name"), args.version))
    version_code = metadata.get("version_code")
    if not isinstance(version_code, int) or version_code <= 0:
        fail("metadata version_code is not a positive integer: %r" % (version_code,))

    record = load_json(os.path.join(directory, RECORD_NAME), "the internal APK record")
    if record.get("schema_version") != RECORD_SCHEMA:
        fail("record schema_version is %r, expected %d"
             % (record.get("schema_version"), RECORD_SCHEMA))
    if record.get("release_version") != args.version:
        fail("record release_version is %r, expected %r"
             % (record.get("release_version"), args.version))
    if record.get("version_code") != version_code:
        fail("record version_code %r is not the metadata's %r"
             % (record.get("version_code"), version_code))
    recorded_cert = normalize_cert(record.get("signing_cert_sha256", ""))

    aapt2 = args.aapt2 or find_tool("aapt2")
    apksigner = args.apksigner or find_tool("apksigner")
    if args.require_tools and (not aapt2 or not apksigner):
        fail("--require-tools was given but aapt2/apksigner are not available")

    binding = load_binding(args.binding) if args.binding else None
    if binding:
        kernel = binding_kernel(binding)
        recorded_kernel = record.get("kernel") or {}
        for abi in ("arm64-v8a", "x86_64"):
            expected = kernel.get(abi)
            if not expected:
                fail("the binding records no %s producer" % abi)
            got = recorded_kernel.get(abi) or {}
            for field in ("commit", "run_id", "run_attempt"):
                if str(got.get(field, "")) != str(expected.get(field, "")):
                    fail("record kernel.%s.%s is %r, binding says %r"
                         % (abi, field, got.get(field), expected.get(field)))
        consumer = binding.get("consumer") or {}
        if consumer.get("commit") and record.get("client_commit") != consumer["commit"]:
            fail("record client_commit is %r, binding consumer is %r"
                 % (record.get("client_commit"), consumer.get("commit")))
        if consumer.get("lock_sha256") and record.get("client_lock_sha256") != consumer["lock_sha256"]:
            fail("record client_lock_sha256 is %r, binding consumer is %r"
                 % (record.get("client_lock_sha256"), consumer.get("lock_sha256")))

    client = client_commit(args.root, args.client_commit)
    if client and record.get("client_commit") != client:
        fail("record client_commit is %r, the parent-tree gitlink is %r"
             % (record.get("client_commit"), client))
    if args.client_tree:
        lock_sha = lock_digest(args.client_tree)
        if not lock_sha:
            fail("no libbox.lock.properties under %s" % args.client_tree)
        if record.get("client_lock_sha256") != lock_sha:
            fail("record client_lock_sha256 is %r, the locked client's lock is %s"
                 % (record.get("client_lock_sha256"), lock_sha))

    recorded_apks = record.get("apks") or {}
    for abi in ABIS:
        name = apk_name(args.version, abi)
        entry = recorded_apks.get(abi)
        if not isinstance(entry, dict):
            fail("record has no %s APK entry" % abi)
        if entry.get("name") != name:
            fail("record %s name is %r, expected %r" % (abi, entry.get("name"), name))
        path = os.path.join(directory, name)
        actual_sha = sha256_file(path)
        if entry.get("sha256") != actual_sha:
            fail("%s is %s, record says %s" % (name, actual_sha, entry.get("sha256")))
        packaged = zip_entry_bytes(path, "lib/%s/libbox.so" % abi, name)
        actual_libbox = hashlib.sha256(packaged).hexdigest()
        if entry.get("libbox_sha256") != actual_libbox:
            fail("%s lib/%s/libbox.so is %s, record says %s"
                 % (name, abi, actual_libbox, entry.get("libbox_sha256")))
        if aapt2 and apksigner:
            verify_apk_with_tools(path, abi, args.version, version_code, recorded_cert)
            print("PASS: %s re-verified with aapt2/apksigner" % name)
        else:
            note("%s package/version/certificate were not re-read; aapt2/apksigner are unavailable"
                 % name)
        print("PASS: %s sha256=%s libbox=%s" % (name, actual_sha, actual_libbox))

    print("PASS: SFA payload is exactly %s" % ", ".join(sorted(expected_names)))
    return 0


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    build = sub.add_parser("build", help="verify Gradle output and write metadata + record")
    build.add_argument("--apk-dir", required=True)
    build.add_argument("--aars-dir", required=True)
    build.add_argument("--out-dir", required=True)
    build.add_argument("--version", required=True)
    build.add_argument("--version-code", required=True, type=int)
    build.add_argument("--cert-sha256", required=True)
    build.add_argument("--root", default=".")
    build.add_argument("--client-commit", default="")
    build.add_argument("--binding", default="release/android-libbox-binding.json")
    build.add_argument("--kernel-version", default="")
    build.set_defaults(func=verify_build)

    release = sub.add_parser("release", help="verify a downloaded SFA payload")
    release.add_argument("--dir", required=True)
    release.add_argument("--version", required=True)
    release.add_argument("--root", default=".")
    release.add_argument("--client-commit", default="")
    release.add_argument("--client-tree", default="")
    release.add_argument("--binding", default="")
    release.add_argument("--aapt2", default="")
    release.add_argument("--apksigner", default="")
    release.add_argument("--require-tools", action="store_true")
    release.set_defaults(func=verify_release)

    arguments = parser.parse_args()
    return arguments.func(arguments)


if __name__ == "__main__":
    sys.exit(main())
