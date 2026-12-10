#!/usr/bin/env python3
"""Behavioural tests for scripts/ci/verify-sfa-apks.py.

The verifier is the one place that decides whether an SFA APK set is publishable, and it has two
callers with different capabilities (the signing job has aapt2/apksigner and the AARs; the release
gate has downloaded bytes and must trust the record's proof). These tests drive the real script as
a subprocess with fabricated APK/AAR zips and fabricated Android tools, so every PASS line has a
negative counterpart that must fail for the named reason.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
VERIFIER = os.path.join(HERE, "verify-sfa-apks.py")
VERSION = "0.1.60"
VERSION_CODE = 748
CERT = "ab" * 32
ARM64_COMMIT = "a" * 40
X8664_COMMIT = "b" * 40
ARM64_SO = ("%s %s arm64 libbox fixture bytes\n" % (VERSION, ARM64_COMMIT)).encode()
X8664_SO = ("%s %s x86_64 libbox fixture bytes\n" % (VERSION, X8664_COMMIT)).encode()

failures = []


def report(name, ok, detail=""):
    print(("PASS  " if ok else "FAIL  ") + name + ((" - " + detail) if detail and not ok else ""))
    if not ok:
        failures.append(name)


def make_zip(path, entries):
    with zipfile.ZipFile(path, "w") as archive:
        for name, data in entries.items():
            archive.writestr(name, data)


def badging(package, version=VERSION, version_code=VERSION_CODE, min_sdk=24, abi="arm64-v8a"):
    return (
        "package: name='%s' versionCode='%d' versionName='%s' compileSdkVersion='37'\n"
        "sdkVersion:'%d'\n"
        "native-code: '%s'\n" % (package, version_code, version, min_sdk, abi)
    )


def write_tool_map(path, package=None, cert=CERT, version=VERSION, version_code=VERSION_CODE,
                   signer_prefix="Signer #1"):
    package = package or "io.github.piggycatbitshadow.jiejiebox"
    document = {
        "aapt2": {
            "JiejieBox-%s-arm64-v8a.apk" % VERSION: badging(package, version, version_code, 24,
                                                           "arm64-v8a"),
            "JiejieBox-%s-x86_64.apk" % VERSION: badging(package, version, version_code, 24,
                                                         "x86_64"),
        },
        "apksigner": {
            "JiejieBox-%s-arm64-v8a.apk" % VERSION:
                "%s certificate SHA-256 digest: %s\n" % (signer_prefix, cert),
            "JiejieBox-%s-x86_64.apk" % VERSION:
                "%s certificate SHA-256 digest: %s\n" % (signer_prefix, cert),
        },
    }
    with open(path, "w", encoding="utf-8") as handle:
        json.dump(document, handle)


def build_fixture(root):
    aars = os.path.join(root, "aars")
    apks = os.path.join(root, "apks")
    os.makedirs(aars)
    os.makedirs(apks)
    make_zip(os.path.join(aars, "libbox.aar"),
             {"jni/arm64-v8a/libbox.so": ARM64_SO})
    make_zip(os.path.join(aars, "libbox-x86_64.aar"),
             {"jni/x86_64/libbox.so": X8664_SO})
    make_zip(os.path.join(apks, "JiejieBox-%s-arm64-v8a.apk" % VERSION),
             {"AndroidManifest.xml": b"binary manifest",
              "lib/arm64-v8a/libbox.so": ARM64_SO})
    make_zip(os.path.join(apks, "JiejieBox-%s-x86_64.apk" % VERSION),
             {"AndroidManifest.xml": b"binary manifest",
              "lib/x86_64/libbox.so": X8664_SO})

    binding = {
        "schema_version": 1,
        "producer": {
            "commit": "a" * 40, "run_id": 1001, "run_attempt": 1,
            "artifacts": [{"artifact": "android-core-arm64-" + "a" * 40},
                          {"artifact": "android-core-arm64-legacy-" + "a" * 40}],
        },
        "consumer": {"path": "clients/android", "commit": "c" * 40,
                     "lock": "libbox.lock.properties", "lock_sha256": "d" * 64},
        "additional_producers": [{
            "abi": "android/x86_64", "commit": "b" * 40, "run_id": 1002, "run_attempt": 1,
        }],
    }
    binding_path = os.path.join(root, "binding.json")
    with open(binding_path, "w", encoding="utf-8") as handle:
        json.dump(binding, handle)

    client = os.path.join(root, "clients", "android")
    os.makedirs(client)
    lock = os.path.join(client, "libbox.lock.properties")
    with open(lock, "w", encoding="utf-8") as handle:
        handle.write("coreCommit=%s\n" % ("a" * 40))
    # The binding's consumer lock digest must name this file for the release cross-check.
    import hashlib
    digest = hashlib.sha256(open(lock, "rb").read()).hexdigest()
    binding["consumer"]["lock_sha256"] = digest
    with open(binding_path, "w", encoding="utf-8") as handle:
        json.dump(binding, handle)
    return {
        "aars": aars, "apks": apks, "binding": binding_path, "client": client,
        "client_commit": "c" * 40,
    }


def make_tools(root):
    tools = os.path.join(root, "bin")
    os.makedirs(tools)
    script = (
        "#!/usr/bin/env python3\n"
        "import json, os, sys\n"
        "m = json.load(open(os.environ['FAKE_TOOL_MAP'], encoding='utf-8'))\n"
        "tool = os.path.basename(sys.argv[0])\n"
        "name = os.path.basename(sys.argv[-1])\n"
        "print(m[tool][name], end='')\n"
    )
    for name in ("aapt2", "apksigner"):
        path = os.path.join(tools, name)
        with open(path, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(script)
        os.chmod(path, 0o755)
    return tools


def run(args, env):
    return subprocess.run([sys.executable, VERIFIER] + args, capture_output=True, text=True,
                          env=env)


def main():
    root = tempfile.mkdtemp(prefix="sfa-apks-test-")
    try:
        fixture = build_fixture(root)
        tools = make_tools(root)
        tool_map = os.path.join(root, "tools.json")
        write_tool_map(tool_map)
        stage = os.path.join(root, "stage")
        env = dict(os.environ)
        env["PATH"] = tools + os.pathsep + env.get("PATH", "")
        env["FAKE_TOOL_MAP"] = tool_map
        # The fake tools live on PATH; a developer or CI image with a real SDK exported must not
        # redirect these cases at it. find_tool() prefers ANDROID_HOME by design (the SFA job pins
        # build-tools 36.0.0), so the fake-tool cases must clear it.
        env.pop("ANDROID_HOME", None)
        env.pop("ANDROID_SDK_ROOT", None)

        common = [
            "--apk-dir", fixture["apks"], "--aars-dir", fixture["aars"],
            "--out-dir", stage, "--version", VERSION,
            "--version-code", str(VERSION_CODE), "--cert-sha256", CERT,
            "--binding", fixture["binding"], "--client-commit", fixture["client_commit"],
            "--root", root,
        ]
        result = run(["build"] + common, env)
        report("build accepts a complete, correctly signed APK set", result.returncode == 0,
               result.stdout + result.stderr)
        pristine = os.path.join(root, "pristine")
        shutil.copytree(stage, pristine)
        expected_stage = {
            "JiejieBox-%s-arm64-v8a.apk" % VERSION,
            "JiejieBox-%s-x86_64.apk" % VERSION,
            "JiejieBox-version-metadata.json",
            "SFA-apk-record.json",
        }
        report("build stages exactly the public files plus the internal record",
               os.path.isdir(stage) and set(os.listdir(stage)) == expected_stage,
               str(sorted(os.listdir(stage)) if os.path.isdir(stage) else "missing"))
        metadata = json.load(open(os.path.join(stage, "JiejieBox-version-metadata.json"),
                                  encoding="utf-8"))
        report("build metadata carries the updater version_code and version_name",
               metadata == {"version_code": VERSION_CODE, "version_name": VERSION},
               json.dumps(metadata))

        # Build-tools 37 changed --print-certs to "V2 Signer: certificate ...". The verifier must
        # read both that label and the older "Signer #1 certificate ..." label.
        write_tool_map(tool_map, signer_prefix="V2 Signer")
        v2_common = list(common)
        v2_common[v2_common.index("--out-dir") + 1] = os.path.join(root, "v2-stage")
        result = run(["build"] + v2_common, env)
        report("build accepts the newer apksigner 'V2 Signer' label",
               result.returncode == 0, result.stdout + result.stderr)
        write_tool_map(tool_map)

        release_common = [
            "--dir", stage, "--version", VERSION, "--root", root,
            "--client-commit", fixture["client_commit"],
            "--client-tree", fixture["client"], "--binding", fixture["binding"],
        ]
        result = run(["release"] + release_common, env)
        report("release accepts the staged payload and the binding", result.returncode == 0,
               result.stdout + result.stderr)

        # --- every PASS above has a negative control -------------------------------------------
        broken = os.path.join(root, "broken")
        shutil.copytree(stage, broken)
        os.remove(os.path.join(broken, "JiejieBox-%s-x86_64.apk" % VERSION))
        result = run(["release", "--dir", broken, "--version", VERSION, "--root", root,
                      "--client-commit", fixture["client_commit"]], env)
        report("release refuses a missing ABI APK", result.returncode != 0 and
               "missing" in (result.stdout + result.stderr).lower(),
               result.stdout + result.stderr)

        shutil.rmtree(broken)
        shutil.copytree(stage, broken)
        with open(os.path.join(broken, "JiejieBox-version-metadata.json"), "w",
                  encoding="utf-8") as handle:
            json.dump({"version_code": VERSION_CODE, "version_name": "9.9.9"}, handle)
        result = run(["release", "--dir", broken, "--version", VERSION, "--root", root,
                      "--client-commit", fixture["client_commit"]], env)
        report("release refuses metadata for another version", result.returncode != 0 and
               "version_name" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        shutil.rmtree(broken)
        shutil.copytree(stage, broken)
        with open(os.path.join(broken, "JiejieBox-%s-arm64-v8a.apk" % VERSION), "ab") as handle:
            handle.write(b"tamper")
        result = run(["release", "--dir", broken, "--version", VERSION, "--root", root,
                      "--client-commit", fixture["client_commit"]], env)
        report("release refuses an APK whose digest is not the record's",
               result.returncode != 0 and "record says" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        invalid_build = list(common)
        invalid_build[invalid_build.index("--out-dir") + 1] = os.path.join(root, "invalid-build")
        write_tool_map(tool_map, package="io.nekohasekai.sfa")
        result = run(["build"] + invalid_build, env)
        report("build refuses a foreign package id",
               result.returncode != 0 and "package is" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        write_tool_map(tool_map, cert="cd" * 32)
        result = run(["build"] + invalid_build, env)
        report("build refuses a certificate that is not the approved one",
               result.returncode != 0 and "signing certificate" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        # Restore the tool map and the stage a failed build removed, then make the x86_64 AAR
        # carry different bytes. The APK was built from the old bytes, so the packaged .so can no
        # longer equal the frozen AAR's.
        write_tool_map(tool_map)
        shutil.rmtree(stage, ignore_errors=True)
        shutil.copytree(pristine, stage)
        make_zip(os.path.join(fixture["aars"], "libbox-x86_64.aar"),
                 {"jni/x86_64/libbox.so": b"a different x86_64 kernel\n"})
        stage2 = os.path.join(root, "stage2")
        result = run(["build", "--apk-dir", fixture["apks"], "--aars-dir", fixture["aars"],
                      "--out-dir", stage2, "--version", VERSION,
                      "--version-code", str(VERSION_CODE), "--cert-sha256", CERT,
                      "--binding", fixture["binding"],
                      "--client-commit", fixture["client_commit"], "--root", root], env)
        report("build refuses an APK whose libbox.so is not the frozen AAR's",
               result.returncode != 0 and "libbox.so" in (result.stdout + result.stderr),
               result.stdout + result.stderr)
        make_zip(os.path.join(fixture["aars"], "libbox-x86_64.aar"),
                 {"jni/x86_64/libbox.so": X8664_SO})

        # The version and producer identity are part of the frozen payload, not a display hint.
        # Keep APK and AAR bytes identical, but change the atom the verifier must read.
        bad_version_payload = ("0.1.59 %s arm64 libbox fixture bytes\n" % ARM64_COMMIT).encode()
        make_zip(os.path.join(fixture["aars"], "libbox.aar"),
                 {"jni/arm64-v8a/libbox.so": bad_version_payload})
        make_zip(os.path.join(fixture["apks"], "JiejieBox-%s-arm64-v8a.apk" % VERSION),
                 {"AndroidManifest.xml": b"binary manifest",
                  "lib/arm64-v8a/libbox.so": bad_version_payload})
        stage_bad_version = os.path.join(root, "stage-bad-version")
        result = run(["build", "--apk-dir", fixture["apks"], "--aars-dir", fixture["aars"],
                      "--out-dir", stage_bad_version, "--version", VERSION,
                      "--version-code", str(VERSION_CODE), "--cert-sha256", CERT,
                      "--binding", fixture["binding"], "--client-commit", fixture["client_commit"],
                      "--root", root], env)
        report("build refuses a payload that does not carry the release version",
               result.returncode != 0 and "release version" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        bad_commit_payload = ("%s %s arm64 libbox fixture bytes\n" % (VERSION, "c" * 40)).encode()
        make_zip(os.path.join(fixture["aars"], "libbox.aar"),
                 {"jni/arm64-v8a/libbox.so": bad_commit_payload})
        make_zip(os.path.join(fixture["apks"], "JiejieBox-%s-arm64-v8a.apk" % VERSION),
                 {"AndroidManifest.xml": b"binary manifest",
                  "lib/arm64-v8a/libbox.so": bad_commit_payload})
        stage_bad_commit = os.path.join(root, "stage-bad-commit")
        result = run(["build", "--apk-dir", fixture["apks"], "--aars-dir", fixture["aars"],
                      "--out-dir", stage_bad_commit, "--version", VERSION,
                      "--version-code", str(VERSION_CODE), "--cert-sha256", CERT,
                      "--binding", fixture["binding"], "--client-commit", fixture["client_commit"],
                      "--root", root], env)
        report("build refuses a payload that does not carry the producer commit",
               result.returncode != 0 and "producer commit" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        make_zip(os.path.join(fixture["aars"], "libbox.aar"),
                 {"jni/arm64-v8a/libbox.so": ARM64_SO})
        make_zip(os.path.join(fixture["apks"], "JiejieBox-%s-arm64-v8a.apk" % VERSION),
                 {"AndroidManifest.xml": b"binary manifest",
                  "lib/arm64-v8a/libbox.so": ARM64_SO})

        # A binding that names another producer must not be accepted by the release side.
        shutil.rmtree(stage, ignore_errors=True)
        shutil.copytree(pristine, stage)
        other_binding = json.load(open(fixture["binding"], encoding="utf-8"))
        other_binding["producer"]["run_id"] = 9999
        other_path = os.path.join(root, "other-binding.json")
        with open(other_path, "w", encoding="utf-8") as handle:
            json.dump(other_binding, handle)
        result = run(["release", "--dir", stage, "--version", VERSION, "--root", root,
                      "--client-commit", fixture["client_commit"], "--binding", other_path], env)
        report("release refuses a record from another producer",
               result.returncode != 0 and "binding says" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        # Without Android tools the release side still checks digests/record/metadata, but says so.
        no_tools = os.path.join(root, "no-tools")
        os.makedirs(no_tools)
        env["PATH"] = "/usr/bin:/bin"
        env.pop("FAKE_TOOL_MAP", None)
        env["ANDROID_HOME"] = no_tools
        env["ANDROID_SDK_ROOT"] = no_tools
        result = run(["release", "--dir", stage, "--version", VERSION, "--root", root,
                      "--client-commit", fixture["client_commit"]], env)
        report("release without Android tools still proves the digest chain (and notes it)",
               result.returncode == 0 and "not re-read" in (result.stdout + result.stderr),
               result.stdout + result.stderr)

        # The pinned SDK must outrank a PATH entry that exits 0 and prints nothing. This is the
        # 0.1.60 regression: the signing job's build-tools printed the expected certificate, but
        # the verifier used a silent PATH wrapper, so a signed APK was reported as unsigned.
        bad_tools = os.path.join(root, "bin-bad")
        os.makedirs(bad_tools)
        silent = "#!/usr/bin/env python3\nimport sys\nsys.exit(0)\n"
        for name in ("aapt2", "apksigner"):
            path = os.path.join(bad_tools, name)
            with open(path, "w", encoding="utf-8", newline="\n") as handle:
                handle.write(silent)
            os.chmod(path, 0o755)
        sdk = os.path.join(root, "sdk")
        sdk_bin = os.path.join(sdk, "build-tools", "36.0.0")
        os.makedirs(sdk_bin)
        for name in ("aapt2", "apksigner"):
            shutil.copy(os.path.join(tools, name), sdk_bin)
        pref_env = dict(env)
        pref_env["PATH"] = bad_tools + os.pathsep + tools + os.pathsep + os.environ.get("PATH", "")
        pref_env["FAKE_TOOL_MAP"] = tool_map
        pref_env["ANDROID_HOME"] = sdk
        pref_env["ANDROID_SDK_ROOT"] = sdk
        pref_common = list(common)
        pref_common[pref_common.index("--out-dir") + 1] = os.path.join(root, "prefer-sdk")
        result = run(["build"] + pref_common, pref_env)
        report("build prefers the pinned SDK over a silent PATH wrapper",
               result.returncode == 0, result.stdout + result.stderr)
    finally:
        shutil.rmtree(root, ignore_errors=True)

    if failures:
        print("%d FAILURE(S): %s" % (len(failures), ", ".join(failures)), file=sys.stderr)
        return 1
    print("all SFA APK verifier cases passed")
    return 0


if __name__ == "__main__":
    sys.exit(main())
