#!/usr/bin/env python3
"""Behavioural tests for E06's deterministic Android P -> C -> B export.

The fixture is a real miniature Git superproject with clients/android as a nested repository,
mirroring the real chain: an initial valid binding B0 for an old producer, then a NEW producer
material set (manifest + provenance + BUILD-RECORD + SHA256SUMS + payload bytes in `gh run
download`-shaped artifact directories) whose producer commit P is an EARLIER commit than the
candidate tree. That is the property which makes this E06 and not a hand edit: P != B is
normal, and the accepted authority is the AAR build-input digest, not commit equality.

Positive evidence:
  * preview writes nothing; --write commits the client lock C, then the root B, and the strict
    verify/preflight/extra-ABI/checker chain passes on the committed objects;
  * the generated lock has all 12 fields and preserves the lock's comments;
  * P != B / P != candidate HEAD with identical inputs binds (cross-SHA same inputs);
  * a second --write is a no-op (idempotent); docs-only/test-only commits still bind the same
    producer; a new producer for a changed version binds once.

Negative controls (each asserted independently):
  * Go / native / NDK / build-tag / per-ABI config / version changes -> pending-production,
    not accepted and not "invalid"; --write makes no commits;
  * corrupt bytes, missing payload, main/legacy swapped, wrong artifact directory, wrong run
    attempt / head SHA / workflow, expired/missing artifact in a run receipt, malformed
    manifest, wrong client lock or consumer chain -> rejected;
  * artifact zip content binding: every expected artifact zip must hash to the GitHub API
    digest and have the API size, and its members (no traversal/links/duplicates/extra or
    missing entries) must equal the local extracted bundle byte-for-byte; tampered zips,
    foreign-run zips, wrong digests, truncated zips, path traversal/symlink/extra/missing/
    duplicate members are rejected before any C/B write;
  * half-written binding/source-lock is recovered from the committed base; a new producer
    after that still binds; an interrupted run after C (root reset to B^) resumes without a
    second client commit, and repeating recovery is a no-op.

Usage:
    python scripts/ci/test-android-binding-bind.py

Set JJB_ANDROID_REAL_ARM64 / JJB_ANDROID_REAL_X86 / JJB_ANDROID_REAL_CLIENT_LOCK (and
optionally JJB_ANDROID_REAL_ARTIFACT_ZIPS pointing at the real downloaded artifact zips) to
also validate the real RB-final producer materials (read-only) against the real pinned lock.
"""
import copy
import hashlib
import importlib.util
import json
import os
import shutil
import stat
import subprocess
import sys
import tempfile
import zipfile

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(HERE))

DEFAULT_TAGS_MAIN = ["with_quic", "with_naive_outbound", "with_low_memory"]
DEFAULT_TAGS_LEGACY = ["with_quic", "with_low_memory"]
NDK = "28.0.13004108"
VERSION = "0.1.68"
REPO_SLUG = "fixture/owner"


def load_module(root, name, filename):
    path = os.path.join(root, "scripts", "ci", filename)
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def git(root, *args, check=True):
    result = subprocess.run(("git", "-C", root) + args, capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    if check and result.returncode != 0:
        raise AssertionError("git %s in %s: %s" % (" ".join(args), root, result.stderr.strip()))
    return result.stdout


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)


def write_bytes(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as handle:
        handle.write(data)


def init_repo(path):
    os.makedirs(path, exist_ok=True)
    git(path, "init", "-q", "-b", "main")
    git(path, "config", "user.email", "e06@example.invalid")
    git(path, "config", "user.name", "e06 fixture")


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def zip_directory(directory, destination):
    """Pack a local extracted artifact directory as a flat zip (the GitHub artifact content)."""
    os.makedirs(os.path.dirname(destination), exist_ok=True)
    with zipfile.ZipFile(destination, "w", zipfile.ZIP_DEFLATED) as archive:
        for dirpath, _dirnames, filenames in os.walk(directory):
            for filename in sorted(filenames):
                full = os.path.join(dirpath, filename)
                relative = os.path.relpath(full, directory).replace(os.sep, "/")
                archive.write(full, relative)


def zip_entries(path):
    """Read a zip as [(name, bytes, unix mode)] so a test can rebuild it with edits."""
    with zipfile.ZipFile(path) as archive:
        return [(info.filename, archive.read(info), (info.external_attr >> 16) or 0o100644)
                for info in archive.infolist()]


def write_zip_entries(destination, entries):
    os.makedirs(os.path.dirname(destination), exist_ok=True)
    with zipfile.ZipFile(destination, "w", zipfile.ZIP_DEFLATED) as archive:
        for name, data, mode in entries:
            info = zipfile.ZipInfo(name)
            # ZipInfo.__init__ normalises backslashes; keep the literal member name so the
            # unsafe-path cases actually reach the validator as raw zip names.
            info.filename = name
            info.external_attr = mode << 16
            archive.writestr(info, data)


def lock_text(producer, version=VERSION, run_id=100, attempt="1",
              main_digest=None, legacy_digest=None, x86_run=200, x86_attempt="1",
              x86_main=None, x86_legacy=None, x86_version=None, x86_commit=None,
              header="# E06 fixture lock - comments must survive a bind\n"):
    main_digest = main_digest or sha256(b"old-main")
    legacy_digest = legacy_digest or sha256(b"old-legacy")
    x86_main = x86_main or sha256(b"old-x86-main")
    x86_legacy = x86_legacy or sha256(b"old-x86-legacy")
    lines = [
        header.rstrip("\n"),
        "coreCommit=%s" % producer,
        "coreVersion=%s" % version,
        "coreRunId=%s" % run_id,
        "coreRunAttempt=%s" % attempt,
        "libboxSha256=%s" % main_digest,
        "libboxLegacySha256=%s" % legacy_digest,
        "",
        "# x86_64 has its own run and its own bytes",
        "coreCommitX8664=%s" % (x86_commit or producer),
        "coreVersionX8664=%s" % (x86_version or version),
        "coreRunIdX8664=%s" % x86_run,
        "coreRunAttemptX8664=%s" % x86_attempt,
        "libboxX8664Sha256=%s" % x86_main,
        "libboxLegacyX8664Sha256=%s" % x86_legacy,
        "",
    ]
    return "\n".join(lines)


def commit_root(root, message, paths, gitlink=None):
    if paths:
        git(root, "add", "--", *paths)
    if gitlink:
        git(root, "update-index", "--add", "--cacheinfo", "160000,%s,clients/android" % gitlink)
    git(root, "commit", "-q", "-m", message)
    return git(root, "rev-parse", "HEAD").strip()


def base_binding_doc(authority, producer, consumer, lock_sha, source_digest, source_count,
                     full_digest, full_count, version=VERSION):
    toolchain = {
        "go_version": "go version go1.27.4 linux/amd64",
        "sing_ffi_version": "github.com/sagernet/sing-ffi@v0.1.0-beta.5",
        "kotlin_version": "info: kotlinc-jvm 2.4.10 (JRE 17.0.21.1+2)",
        "ndk_version": NDK,
        "jdk_version": 'openjdk version "17.0.21.1" 2026-11-17',
    }
    lock = lock_text(producer)
    lock_values = {}
    for line in lock.splitlines():
        if line and not line.startswith("#") and "=" in line:
            key, _, value = line.partition("=")
            lock_values[key] = value
    old_main = lock_values["libboxSha256"]
    old_legacy = lock_values["libboxLegacySha256"]
    old_x86_main = lock_values["libboxX8664Sha256"]
    old_x86_legacy = lock_values["libboxLegacyX8664Sha256"]
    inputs = {"count": full_count, "digest": full_digest, "source_count": source_count,
              "source_digest": source_digest,
              "selection": "fixture selection"}
    return {
        "schema_version": 1,
        "_comment": ["fixture base binding: old producer, intact consumer chain"],
        "producer": {
            "commit": producer, "repository": REPO_SLUG,
            "workflow": authority.WORKFLOW_PATH, "run_id": 100, "run_attempt": "1",
            "run_url": "https://github.com/%s/actions/runs/100" % REPO_SLUG,
            "version": version,
            "manifest": {"artifact": "android-core-arm64-records-old", "file": "android-libbox-manifest.json",
                         "bytes": 10, "sha256": "1" * 64},
            "provenance": {"artifact": "android-core-arm64-records-old", "file": "libbox.provenance",
                           "bytes": 10, "sha256": "2" * 64},
            "toolchain": toolchain,
            "artifacts": [
                {"abi": "android/arm64", "artifact": "android-core-arm64-old",
                 "build_profile": "android-main", "file": "libbox.aar", "variant": "android-main",
                 "bytes": 1, "sha256": old_main},
                {"abi": "android/arm64", "artifact": "android-core-arm64-legacy-old",
                 "build_profile": "android-legacy", "file": "libbox-legacy.aar",
                 "variant": "android-legacy", "bytes": 1, "sha256": old_legacy},
            ],
        },
        "consumer": {"path": authority.CLIENT_PATH, "repository": "fixture/client",
                     "branch": "main", "commit": consumer, "lock": authority.LOCK_NAME,
                     "lock_sha256": lock_sha},
        "build_inputs": dict(inputs),
        "additional_producers": [{
            "abi": "android/x86_64", "platform": "android/amd64", "commit": producer,
            "repository": REPO_SLUG, "workflow": authority.ADDITIONAL_WORKFLOW_PATH,
            "run_id": 200, "run_attempt": 1,
            "run_url": "https://github.com/%s/actions/runs/200" % REPO_SLUG,
            "version": version, "toolchain": toolchain,
            "record": {"artifact": "android-core-x86_64-records-old", "file": "BUILD-RECORD.txt",
                       "bytes": 10, "sha256": "4" * 64},
            "provenance": {"artifact": "android-core-x86_64-records-old", "file": "libbox.provenance",
                           "bytes": 10, "sha256": "5" * 64},
            "artifacts": [
                {"abi": "android/amd64", "artifact": "android-core-x86_64-old",
                 "build_profile": "android-main", "file": "libbox.aar", "variant": "android-main",
                 "bytes": 1, "sha256": old_x86_main},
                {"abi": "android/amd64", "artifact": "android-core-x86_64-old",
                 "build_profile": "android-legacy", "file": "libbox-legacy.aar",
                 "variant": "android-legacy", "bytes": 1, "sha256": old_x86_legacy},
            ],
            "build_inputs": dict(inputs),
            "lock_keys": {"coreCommit": "coreCommitX8664", "coreRunId": "coreRunIdX8664",
                          "coreRunAttempt": "coreRunAttemptX8664", "main": "libboxX8664Sha256",
                          "legacy": "libboxLegacyX8664Sha256"},
        }],
    }


class Fixture:
    def __init__(self, work, authority, bindmod):
        self.work = work
        self.authority = authority
        self.bindmod = bindmod
        self.root = os.path.join(work, "repo")
        self.client = os.path.join(self.root, "clients", "android")
        init_repo(self.root)
        write(os.path.join(self.root, "go.mod"), "module example.invalid/e06\n\ngo 1.26.11\n")
        write(os.path.join(self.root, "go.sum"), "")
        write(os.path.join(self.root, "release", "JIEJIE_VERSION"), VERSION + "\n")
        write(os.path.join(self.root, authority.WORKFLOW_PATH), "name: arm64\non: push\njobs: {}\n")
        write(os.path.join(self.root, authority.ADDITIONAL_WORKFLOW_PATH),
              "name: x86_64\non: push\njobs: {}\n")
        write(os.path.join(self.root, authority.FFI_CONFIG_PATH), '{"version": 2, "name": "Libbox"}\n')
        write(os.path.join(self.root, authority.ANDROID_TOOLCHAIN_SCRIPT), "#!/usr/bin/env bash\n")
        write(os.path.join(self.root, "protocol", "a.go"), "package protocol\n")
        write(os.path.join(self.root, "cmd", "internal", "build_libbox", "main.go"),
              "package main\n\nconst defaultTags = \"with_quic,with_low_memory\"\n")
        write(os.path.join(self.root, "box.go"), "package singbox\n")
        write(os.path.join(self.root, "docs", "readme.md"), "# fixture\n")
        self.producer = commit_root(self.root, "producer source P", [
            "go.mod", "go.sum", "release/JIEJIE_VERSION", authority.WORKFLOW_PATH,
            authority.ADDITIONAL_WORKFLOW_PATH, authority.FFI_CONFIG_PATH,
            authority.ANDROID_TOOLCHAIN_SCRIPT, "protocol/a.go",
            "cmd/internal/build_libbox/main.go", "box.go", "docs/readme.md"])

        init_repo(self.client)
        write(os.path.join(self.client, "gradle.properties"), "ndkVersion = %s\n" % NDK)
        self.base_lock = lock_text(self.producer)
        write(os.path.join(self.client, authority.LOCK_NAME), self.base_lock)
        git(self.client, "add", "--", "gradle.properties", authority.LOCK_NAME)
        git(self.client, "commit", "-q", "-m", "client base consumer")
        self.consumer = git(self.client, "rev-parse", "HEAD").strip()

        write(os.path.join(self.root, "release", "source-lock.json"),
              json.dumps({"release_version": VERSION,
                          "clients": [{"path": authority.CLIENT_PATH, "pinned": self.consumer}]},
                         indent=2) + "\n")
        source_digest, source_entries = authority.input_digest(self.root, "HEAD")
        full_digest, full_entries = authority.input_digest(self.root, "HEAD", self.client)
        self.inputs = (source_digest, len(source_entries), full_digest, len(full_entries))
        self.base_binding = base_binding_doc(
            authority, self.producer, self.consumer,
            sha256(self.base_lock.encode("utf-8")), *self.inputs)
        write(os.path.join(self.root, authority.BINDING_PATH),
              json.dumps(self.base_binding, indent=2) + "\n")
        self.binding_path = os.path.join(self.root, authority.BINDING_PATH)
        self.base = commit_root(self.root, "base binding B0", [
            "release/source-lock.json", authority.BINDING_PATH], gitlink=self.consumer)
        assert authority.input_digest(self.root, "HEAD")[0] == source_digest, "binding must be metadata"
        assert authority.input_digest(self.root, self.base)[0] == source_digest

    def reset(self):
        git(self.root, "reset", "--hard", "-q", self.base)
        git(self.client, "reset", "--hard", "-q", self.consumer)


def make_bundle(work, name, commit, *, version=VERSION, ndk=NDK, run_id=777, attempt="1",
                x86_run=888, x86_attempt="1", main=b"arm64-main-bytes",
                legacy=b"arm64-legacy-bytes", x86_main=b"x86-main-bytes",
                x86_legacy=b"x86-legacy-bytes", tags_main=None, tags_legacy=None,
                receipts=True, repo=REPO_SLUG):
    """Write a realistic pair of `gh run download` bundles; return (arm64, x86) specs."""
    tags_main = tags_main or DEFAULT_TAGS_MAIN
    tags_legacy = tags_legacy or DEFAULT_TAGS_LEGACY
    base = os.path.join(work, "materials-" + name)
    arm = os.path.join(base, "arm64")
    x86 = os.path.join(base, "x86")

    arm_records = os.path.join(arm, "android-core-arm64-records-%s" % commit)
    arm_main_dir = os.path.join(arm, "android-core-arm64-%s" % commit)
    arm_legacy_dir = os.path.join(arm, "android-core-arm64-legacy-%s" % commit)
    x86_records = os.path.join(x86, "android-core-x86_64-records-%s" % commit)
    x86_payload = os.path.join(x86, "android-core-x86_64-%s" % commit)

    write_bytes(os.path.join(arm_main_dir, "libbox.aar"), main)
    write_bytes(os.path.join(arm_legacy_dir, "libbox-legacy.aar"), legacy)
    write_bytes(os.path.join(x86_payload, "libbox.aar"), x86_main)
    write_bytes(os.path.join(x86_payload, "libbox-legacy.aar"), x86_legacy)

    manifest = {
        "schema_version": 1,
        "target": "android/arm64",
        "core_commit": commit,
        "core_version": version,
        "workflow": "%s/.github/workflows/android-core-arm64.yml@refs/heads/testing" % repo,
        "run_id": str(run_id),
        "run_attempt": str(attempt),
        "go_version": "go version go1.27.4 linux/amd64",
        "sing_ffi_version": "github.com/sagernet/sing-ffi@v0.1.0-beta.5",
        "kotlin_version": "info: kotlinc-jvm 2.4.10 (JRE 17.0.21.1+2)",
        "ndk_version": ndk,
        "jdk_version": 'openjdk version "17.0.21.1" 2026-11-17',
        "artifacts": [
            {"variant": "android-main", "artifact": "libbox.aar", "build_profile": "android-main",
             "build_tags": list(tags_main), "abi": "android/arm64", "bytes": len(main),
             "sha256": sha256(main)},
            {"variant": "android-legacy", "artifact": "libbox-legacy.aar",
             "build_profile": "android-legacy", "build_tags": list(tags_legacy),
             "abi": "android/arm64", "bytes": len(legacy), "sha256": sha256(legacy)},
        ],
    }
    manifest_text = json.dumps(manifest, indent=2) + "\n"
    write(os.path.join(arm_records, "android-libbox-manifest.json"), manifest_text)

    def provenance(commit_value):
        lines = [
            "commit=%s" % commit_value,
            "version=%s" % version,
            "tags.android-main=%s" % ",".join(tags_main),
            "tags.android-legacy=%s" % ",".join(tags_legacy),
            "toolchain.sing_ffi=github.com/sagernet/sing-ffi@v0.1.0-beta.5",
            "toolchain.go=go1.27.4",
            "toolchain.kotlin=kotlinc-jvm 2.4.10 (JRE 17.0.21.1+2)",
            "toolchain.ndk=%s" % ndk,
            "toolchain.jdk=openjdk 17.0.21.1 2026-11-17",
            "",
        ]
        return "\n".join(lines)

    arm_provenance = provenance(commit)
    write(os.path.join(arm_records, "libbox.provenance"), arm_provenance)
    write(os.path.join(arm_records, "SHA256SUMS.txt"), "\n".join([
        "%s  libbox.provenance" % sha256(arm_provenance.encode("utf-8")),
        "%s  android-libbox-manifest.json" % sha256(manifest_text.encode("utf-8")),
        "%s  /tmp/aar/libbox.aar" % sha256(main),
        "%s  /tmp/aar-legacy/libbox-legacy.aar" % sha256(legacy),
        "",
    ]))

    record_text = "\n".join([
        "commit=%s" % commit,
        "version=%s" % version,
        "run_id=%s" % x86_run,
        "run_attempt=%s" % x86_attempt,
        "platform=android/amd64",
        "go=go version go1.27.4 linux/amd64",
        "sing_ffi=github.com/sagernet/sing-ffi@v0.1.0-beta.5",
        "kotlin=info: kotlinc-jvm 2.4.10 (JRE 17.0.21.1+2)",
        "ndk_version=%s" % ndk,
        "jdk=openjdk version \"17.0.21.1\" 2026-11-17",
        "ndk=/usr/local/lib/android/sdk/ndk/%s" % ndk,
        "",
    ])
    write(os.path.join(x86_records, "BUILD-RECORD.txt"), record_text)
    x86_provenance = provenance(commit)
    write(os.path.join(x86_records, "libbox.provenance"), x86_provenance)
    x86_sums = "\n".join([
        "%s  _libbox_build/libbox.aar" % sha256(x86_main),
        "%s  _libbox_build/libbox-legacy.aar" % sha256(x86_legacy),
        "%s  libbox.provenance" % sha256(x86_provenance.encode("utf-8")),
        "%s  BUILD-RECORD.txt" % sha256(record_text.encode("utf-8")),
        "",
    ])
    write(os.path.join(x86_records, "SHA256SUMS.txt"), x86_sums)
    write(os.path.join(x86_payload, "SHA256SUMS.txt"), x86_sums)

    artifact_dirs = {
        "android-core-arm64-records-%s" % commit: arm_records,
        "android-core-arm64-%s" % commit: arm_main_dir,
        "android-core-arm64-legacy-%s" % commit: arm_legacy_dir,
        "android-core-x86_64-records-%s" % commit: x86_records,
        "android-core-x86_64-%s" % commit: x86_payload,
    }
    zip_dir = os.path.join(base, "artifact-zips")
    artifact_zips = {}
    artifact_digests = {}
    artifact_sizes = {}
    for artifact_name, artifact_dir in artifact_dirs.items():
        zip_path = os.path.join(zip_dir, artifact_name + ".zip")
        zip_directory(artifact_dir, zip_path)
        artifact_zips[artifact_name] = zip_path
        artifact_digests[artifact_name] = "sha256:" + sha256_file(zip_path)
        artifact_sizes[artifact_name] = os.path.getsize(zip_path)

    arm_spec = {"manifest": os.path.join(arm_records, "android-libbox-manifest.json"),
                "provenance": os.path.join(arm_records, "libbox.provenance"),
                "aar_main": os.path.join(arm_main_dir, "libbox.aar"),
                "aar_legacy": os.path.join(arm_legacy_dir, "libbox-legacy.aar"),
                "sums": os.path.join(arm_records, "SHA256SUMS.txt"), "receipts": [],
                "artifact_zips": dict(artifact_zips)}
    x86_spec = {"record": os.path.join(x86_records, "BUILD-RECORD.txt"),
                "provenance": os.path.join(x86_records, "libbox.provenance"),
                "aar_main": os.path.join(x86_payload, "libbox.aar"),
                "aar_legacy": os.path.join(x86_payload, "libbox-legacy.aar"),
                "sums": os.path.join(x86_records, "SHA256SUMS.txt"), "receipts": [],
                "artifact_zips": dict(artifact_zips), "repository": None}
    if receipts:
        arm_spec["receipts"] = write_receipts(
            os.path.join(work, "receipts-" + name), "arm64", run_id, attempt, commit,
            "android-core-arm64.yml",
            ["android-core-arm64-records-%s" % commit, "android-core-arm64-%s" % commit,
             "android-core-arm64-legacy-%s" % commit], repo,
            artifact_digests=artifact_digests, artifact_sizes=artifact_sizes)
        x86_spec["receipts"] = write_receipts(
            os.path.join(work, "receipts-" + name), "x86", x86_run, x86_attempt, commit,
            "android-core-x86_64.yml",
            ["android-core-x86_64-records-%s" % commit, "android-core-x86_64-%s" % commit], repo,
            artifact_digests=artifact_digests, artifact_sizes=artifact_sizes)
    return arm_spec, x86_spec


def write_receipts(directory, label, run_id, attempt, commit, workflow, artifact_names,
                   repo=REPO_SLUG, expired=False, expires_at="2099-01-01T00:00:00Z", sha=None,
                   omit=(), status="completed", conclusion="success", gh_view=False,
                   artifact_digests=None, artifact_sizes=None):
    """Write GitHub API-shaped run + artifacts receipts.

    The default is the raw REST `actions/runs/<id>` + `actions/runs/<id>/artifacts` shape
    (id, run_attempt, head_sha, path, status, conclusion, repository.full_name; artifacts
    with id, name, size_in_bytes, digest, url, archive_download_url, expired,
    expires_at and workflow_run). `gh_view=True` uses the exact field names of
    `gh run view <id> --json databaseId,attempt,headSha,workflowPath,status,conclusion`.
    """
    os.makedirs(directory, exist_ok=True)
    run_path = os.path.join(directory, label + "-run.json")
    artifacts_path = os.path.join(directory, label + "-artifacts.json")
    head = sha or commit
    workflow_ref = ".github/workflows/" + workflow
    html_url = "https://github.com/%s/actions/runs/%s" % (repo, run_id)
    if gh_view:
        run_document = {
            "databaseId": int(run_id), "attempt": int(attempt), "headSha": head,
            "workflowPath": workflow_ref, "status": status, "conclusion": conclusion,
            "url": html_url, "name": "Android Core fixture",
        }
    else:
        run_document = {
            "id": int(run_id), "run_attempt": int(attempt), "head_sha": head,
            "path": workflow_ref, "status": status, "conclusion": conclusion,
            "event": "workflow_dispatch", "head_branch": "testing",
            "repository": {"full_name": repo}, "head_repository": {"full_name": repo},
            "html_url": html_url,
            "url": "https://api.github.com/repos/%s/actions/runs/%s" % (repo, run_id),
            "workflow_id": 1000, "name": "Android Core fixture",
        }
    write(run_path, json.dumps(run_document, indent=2) + "\n")
    artifacts = []
    for index, name in enumerate(artifact_names):
        if name in omit:
            continue
        artifact_id = 9000000000 + (int(run_id) % 1000000) * 10 + index
        artifacts.append({
            "id": artifact_id, "name": name,
            "size_in_bytes": (artifact_sizes or {}).get(name, 100000 + index),
            "url": "https://api.github.com/repos/%s/actions/artifacts/%s" % (repo, artifact_id),
            "archive_download_url": "https://api.github.com/repos/%s/actions/artifacts/%s/zip"
                                    % (repo, artifact_id),
            "expired": expired, "created_at": "2026-12-23T17:44:16Z",
            "updated_at": "2026-12-23T17:44:16Z", "expires_at": expires_at,
            "digest": (artifact_digests or {}).get(name, "sha256:" + sha256(name.encode("utf-8"))),
            "workflow_run": {"id": int(run_id), "head_sha": head, "head_branch": "testing"},
        })
    write(artifacts_path, json.dumps({
        "total_count": len(artifacts), "artifacts": artifacts,
    }, indent=2) + "\n")
    return [run_path, artifacts_path]


def copy_bundle(work, specs, name):
    """Copy both material bundles and re-discover them, so mutations stay isolated."""
    target = os.path.join(work, "copy-" + name)
    shutil.copytree(os.path.dirname(os.path.dirname(specs[0]["manifest"])), target + "-arm")
    shutil.copytree(os.path.dirname(os.path.dirname(specs[1]["record"])), target + "-x86")
    bindmod = specs[2]
    arm = bindmod.discover_bundle(bindmod.PRIMARY_ABI, target + "-arm")
    x86 = bindmod.discover_bundle(bindmod.ADDITIONAL_ABI, target + "-x86")
    arm["receipts"] = list(specs[0].get("receipts") or [])
    x86["receipts"] = list(specs[1].get("receipts") or [])
    return arm, x86


def main():
    authority = load_module(REPO, "android_libbox_binding_e06_test", "android-libbox-binding.py")
    bindmod = load_module(REPO, "android_libbox_binding_bind_e06_test", "android_libbox_binding_bind.py")
    failures = []

    def check(name, condition, detail=""):
        if condition:
            print("PASS  %s" % name)
        else:
            print("FAIL  %s  %s" % (name, detail))
            failures.append(name)

    def run_bind(fx, arm, x86, write=False, now=None):
        return bindmod.bind(authority, root=fx.root, client_tree=fx.client,
                            arm64=arm, x86=x86, write=write, now=now)

    def heads(fx):
        return (git(fx.root, "rev-parse", "HEAD").strip(),
                git(fx.client, "rev-parse", "HEAD").strip())

    def clean_tree(fx):
        return (git(fx.root, "status", "--porcelain", "--untracked-files=no").strip() == ""
                and git(fx.client, "status", "--porcelain", "--untracked-files=no").strip() == "")

    with tempfile.TemporaryDirectory() as work:
        fx = Fixture(work, authority, bindmod)
        state = authority.preflight(fx.root, fx.binding_path, fx.client)
        check("fixture base binding passes preflight", state["status"] == "bound", state.get("problems"))
        check("fixture base fixture is valid",
              bindmod._base_chain_problems(authority, fx.root, fx.client, fx.base_binding) == [])

        raw_arm, raw_x86 = make_bundle(work, "positive", fx.producer, run_id=777, x86_run=888)
        # re-discover through the public bundle discovery path, keeping the receipts
        arm = bindmod.discover_bundle(bindmod.PRIMARY_ABI,
                                      os.path.dirname(os.path.dirname(raw_arm["manifest"])))
        x86 = bindmod.discover_bundle(bindmod.ADDITIONAL_ABI,
                                      os.path.dirname(os.path.dirname(raw_x86["record"])))
        arm["receipts"] = list(raw_arm["receipts"])
        x86["receipts"] = list(raw_x86["receipts"])
        arm["artifact_zips"] = dict(raw_arm["artifact_zips"])
        x86["artifact_zips"] = dict(raw_x86["artifact_zips"])

        # ---------------------------------------------------------------------------------
        # trusted production evidence is a HARD contract for --write
        # ---------------------------------------------------------------------------------
        def without(spec):
            copy_spec = dict(spec)
            copy_spec["receipts"] = []
            return copy_spec

        no_arm = without(arm)
        no_x86 = without(x86)
        fetch_repo, fetch_arm_run, fetch_x86_run = bindmod.fetch_evidence_for_specs(arm, x86)
        check("--fetch-evidence resolves the repository and both run ids from the producer records",
              fetch_repo == REPO_SLUG and fetch_arm_run == "777" and fetch_x86_run == "888",
              (fetch_repo, fetch_arm_run, fetch_x86_run))
        before_evidence = heads(fx)
        plain = run_bind(fx, no_arm, no_x86)
        check("preview without GitHub receipts is unverified-preview, never verified",
              plain["status"] == "unverified-preview" and plain.get("preview_only") is True
              and plain.get("write_allowed") is False
              and plain["evidence"]["status"] == "missing"
              and bool(plain["evidence"]["problems"]),
              (plain["status"], plain.get("evidence")))
        check("unverified preview writes nothing", heads(fx) == before_evidence and clean_tree(fx))
        blocked = run_bind(fx, no_arm, no_x86, write=True)
        check("--write without trusted receipts is rejected and writes nothing",
              blocked["status"] == "rejected"
              and any("trusted production evidence" in problem or "--write requires" in problem
                      for problem in blocked["problems"])
              and heads(fx) == before_evidence and clean_tree(fx),
              (blocked["status"], blocked.get("problems")))

        partial_arm = run_bind(fx, no_arm, x86)
        check("preview missing only ARM64 receipts is unverified-preview",
              partial_arm["status"] == "unverified-preview"
              and partial_arm["evidence"]["abi"]["arm64"]["verified"] is False
              and partial_arm["evidence"]["abi"]["x86_64"]["verified"] is True,
              (partial_arm["status"], partial_arm.get("evidence")))
        blocked_arm = run_bind(fx, no_arm, x86, write=True)
        check("--write missing ARM64 receipts is rejected with no partial write",
              blocked_arm["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx) and any("arm64" in p for p in blocked_arm["problems"]),
              (blocked_arm["status"], blocked_arm.get("problems")))
        partial_x86 = run_bind(fx, arm, no_x86)
        check("preview missing only x86_64 receipts is unverified-preview",
              partial_x86["status"] == "unverified-preview"
              and partial_x86["evidence"]["abi"]["x86_64"]["verified"] is False,
              (partial_x86["status"], partial_x86.get("evidence")))
        blocked_x86 = run_bind(fx, arm, no_x86, write=True)
        check("--write missing x86_64 receipts is rejected with no partial write",
              blocked_x86["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx) and any("x86_64" in p for p in blocked_x86["problems"]),
              (blocked_x86["status"], blocked_x86.get("problems")))

        arm_run_only = dict(arm)
        arm_run_only["receipts"] = [arm["receipts"][0]]
        x86_run_only = dict(x86)
        x86_run_only["receipts"] = [x86["receipts"][0]]
        run_only = run_bind(fx, arm_run_only, x86_run_only)
        check("run receipts without artifact ids/lists are incomplete evidence",
              run_only["status"] == "unverified-preview"
              and run_only["evidence"]["status"] == "incomplete"
              and all(not entry["verified"] for entry in run_only["evidence"]["abi"].values()))
        blocked_run_only = run_bind(fx, arm_run_only, x86_run_only, write=True)
        check("--write with run receipts but no artifacts receipts is rejected, nothing written",
              blocked_run_only["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx) and any("artifacts receipt" in p for p in blocked_run_only["problems"]),
              (blocked_run_only["status"], blocked_run_only.get("problems")[:3]))
        arm_artifacts_only = dict(arm)
        arm_artifacts_only["receipts"] = [arm["receipts"][1]]
        x86_artifacts_only = dict(x86)
        x86_artifacts_only["receipts"] = [x86["receipts"][1]]
        blocked_art_only = run_bind(fx, arm_artifacts_only, x86_artifacts_only, write=True)
        check("--write with artifacts receipts but no run receipts is rejected, nothing written",
              blocked_art_only["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx) and any("run receipt" in p for p in blocked_art_only["problems"]),
              (blocked_art_only["status"], blocked_art_only.get("problems")[:3]))

        # Artifact zips (actual content) are part of the hard evidence contract too.
        no_arm_zips = dict(arm)
        no_arm_zips["artifact_zips"] = {}
        no_x86_zips = dict(x86)
        no_x86_zips["artifact_zips"] = {}
        zip_missing_arm = run_bind(fx, no_arm_zips, x86)
        check("preview with receipts but no ARM64 artifact zips is unverified-preview",
              zip_missing_arm["status"] == "unverified-preview"
              and zip_missing_arm["evidence"]["status"] == "incomplete"
              and zip_missing_arm["evidence"]["abi"]["arm64"]["has_zips"] is False
              and zip_missing_arm["evidence"]["abi"]["x86_64"]["has_zips"] is True
              and zip_missing_arm["evidence"]["abi"]["arm64"]["has_run"] is True
              and zip_missing_arm["evidence"]["abi"]["arm64"]["has_artifacts"] is True,
              (zip_missing_arm["status"], zip_missing_arm.get("evidence")))
        blocked_no_zips = run_bind(fx, no_arm_zips, no_x86_zips, write=True)
        check("--write with receipts but missing artifact zips is rejected, nothing written",
              blocked_no_zips["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx)
              and any("artifact zip" in p for p in blocked_no_zips["problems"]),
              (blocked_no_zips["status"], blocked_no_zips.get("problems")[:4]))
        blocked_no_arm_zips = run_bind(fx, no_arm_zips, x86, write=True)
        check("--write missing only ARM64 artifact zips is rejected with no partial write",
              blocked_no_arm_zips["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx)
              and any("arm64" in p and "artifact zip" in p for p in blocked_no_arm_zips["problems"]),
              (blocked_no_arm_zips["status"], blocked_no_arm_zips.get("problems")[:4]))
        blocked_no_x86_zips = run_bind(fx, arm, no_x86_zips, write=True)
        check("--write missing only x86_64 artifact zips is rejected with no partial write",
              blocked_no_x86_zips["status"] == "rejected" and heads(fx) == before_evidence
              and clean_tree(fx)
              and any("x86_64" in p and "artifact zip" in p for p in blocked_no_x86_zips["problems"]),
              (blocked_no_x86_zips["status"], blocked_no_x86_zips.get("problems")[:4]))

        # ---------------------------------------------------------------------------------
        # positive flow
        # ---------------------------------------------------------------------------------
        before = heads(fx)
        binding_before = open(fx.binding_path, "rb").read()
        preview = run_bind(fx, arm, x86)
        check("preview of a valid new producer would bind", preview["status"] == "would-bind",
              preview.get("problems"))
        check("verified preview marks the trusted evidence complete (both ABIs, artifact ids)",
              preview["evidence"]["verified"] is True and preview.get("write_allowed") is True
              and preview.get("preview_only") is False
              and all(entry["verified"] for entry in preview["evidence"]["abi"].values())
              and all(isinstance(artifact.get("id"), int) and artifact["id"] > 0
                      for entry in preview["evidence"]["abi"].values()
                      for artifact in entry["artifacts"].values()),
              preview.get("evidence"))
        check("verified preview records artifact-zip content binding for every expected artifact",
              all(entry["has_zips"] is True and len(entry["zips"]) == (3 if key == "arm64" else 2)
                  for key, entry in preview["evidence"]["abi"].items())
              and all(zip_entry.get("zip_sha256") and zip_entry.get("members", 0) > 0
                      for entry in preview["evidence"]["abi"].values()
                      for zip_entry in entry["zips"].values()),
              {key: sorted(entry["zips"]) for key, entry in preview["evidence"]["abi"].items()})
        check("preview writes no repo refs and no files",
              heads(fx) == before and open(fx.binding_path, "rb").read() == binding_before)
        check("preview reports a client commit would be needed",
              preview["client"]["would_commit"] is True and preview["root"]["would_commit"] is True)
        check("preview lists lock fields to update",
              "coreRunId" in preview["lock"]["changed_keys"]
              and "libboxSha256" in preview["lock"]["changed_keys"]
              and "coreRunIdX8664" in preview["lock"]["changed_keys"],
              preview["lock"]["changed_keys"])
        check("preview leaves selector_proof missing and asks for record-coverage",
              preview["selector_proof"]["status"] == "missing"
              and any("record-coverage" in step for step in preview.get("next") or []),
              preview["selector_proof"])

        written = run_bind(fx, arm, x86, write=True)
        check("bind --write succeeds end to end", written["status"] == "bound", written.get("problems"))
        root_after, client_after = heads(fx)
        check("bind committed a new client lock commit C", written["client"]["wrote"] is True
              and client_after != fx.consumer and written["client"]["commit"] == client_after)
        check("bind committed a new root binding commit B", written["root"]["wrote"] is True
              and root_after != fx.base and written["root"]["commit"] == root_after)
        check("P != B and P != candidate: cross-SHA same inputs is accepted",
              written["producer"]["arm64"]["commit"] == fx.producer
              and root_after != fx.producer and fx.base != fx.producer)
        check("strict verify on the committed objects passes",
              written["verify"]["failures"] == []
              and written["verify"].get("lock_vs_manifest") == "pass"
              and written["verify"].get("additional_abi_problems") == [],
              written["verify"])
        check("post-commit preflight is bound", written.get("preflight", {}).get("status") == "bound",
              written.get("preflight"))
        check("readback pins C in the root gitlink and source-lock",
              written["root"]["gitlink"] == client_after
              and written["root"]["source_lock_pinned"] == client_after)

        new_lock = git(fx.client, "show", "%s:%s" % (client_after, authority.LOCK_NAME))
        lock_values = {}
        for line in new_lock.splitlines():
            if line and not line.startswith("#") and "=" in line:
                key, _, value = line.partition("=")
                lock_values[key] = value
        check("generated lock has all 12 fields from the producers",
              lock_values.get("coreCommit") == fx.producer
              and lock_values.get("coreRunId") == "777"
              and lock_values.get("coreRunAttempt") == "1"
              and lock_values.get("libboxSha256") == sha256(b"arm64-main-bytes")
              and lock_values.get("libboxLegacySha256") == sha256(b"arm64-legacy-bytes")
              and lock_values.get("coreCommitX8664") == fx.producer
              and lock_values.get("coreRunIdX8664") == "888"
              and lock_values.get("libboxX8664Sha256") == sha256(b"x86-main-bytes")
              and lock_values.get("libboxLegacyX8664Sha256") == sha256(b"x86-legacy-bytes")
              and lock_values.get("coreVersion") == VERSION,
              lock_values)
        check("lock update preserves comments and ordering",
              new_lock.startswith("# E06 fixture lock")
              and "# x86_64 has its own run and its own bytes" in new_lock)

        new_binding = json.loads(git(fx.root, "show", "%s:%s" % (root_after, authority.BINDING_PATH)))
        check("binding names the new producer, additional producer and consumer",
              new_binding["producer"]["commit"] == fx.producer
              and new_binding["producer"]["run_id"] == 777
              and new_binding["producer"]["run_attempt"] == "1"
              and new_binding["producer"]["manifest"]["artifact"]
              == "android-core-arm64-records-%s" % fx.producer
              and new_binding["producer"]["artifacts"][0]["sha256"] == sha256(b"arm64-main-bytes")
              and new_binding["additional_producers"][0]["commit"] == fx.producer
              and new_binding["additional_producers"][0]["run_id"] == 888
              and new_binding["additional_producers"][0]["run_attempt"] == 1
              and new_binding["additional_producers"][0]["record"]["artifact"]
              == "android-core-x86_64-records-%s" % fx.producer
              and new_binding["additional_producers"][0]["artifacts"][0]["sha256"] == sha256(b"x86-main-bytes")
              and new_binding["consumer"]["commit"] == client_after
              and new_binding["consumer"]["lock_sha256"] == sha256(new_lock.encode("utf-8"))
              and new_binding["build_inputs"]["source_digest"] == fx.inputs[0]
              and new_binding["build_inputs"]["digest"] == fx.inputs[2]
              and new_binding["build_inputs"]["source_count"] == fx.inputs[1]
              and new_binding["build_inputs"]["count"] == fx.inputs[3],
              "binding fields")
        check("selector_proof is not fabricated by bind", "selector_proof" not in new_binding)

        # Idempotence.
        again = run_bind(fx, arm, x86, write=True)
        check("a second bind --write is a no-op (idempotent)",
              again["status"] == "bound" and heads(fx) == (root_after, client_after)
              and again["client"]["wrote"] is False and again["root"]["wrote"] is False
              and again["writes"] == {"client": "already", "root": "already"},
              (again["status"], again.get("writes")))
        preview_again = run_bind(fx, arm, x86)
        check("preview after bind is up-to-date", preview_again["status"] == "up-to-date",
              preview_again.get("problems"))

        # ---------------------------------------------------------------------------------
        # half-written binding recovery (same producer: restores from HEAD, no new commit)
        # ---------------------------------------------------------------------------------
        with open(fx.binding_path, "rb") as handle:
            good_binding = handle.read()
        with open(fx.binding_path, "wb") as handle:
            handle.write(good_binding[:len(good_binding) // 2])
        write(os.path.join(fx.root, "release", "source-lock.json"), "{\"half\": ")
        recovered = run_bind(fx, arm, x86, write=True)
        check("a half-written binding/source-lock recovers from the committed HEAD copy",
              recovered["status"] == "bound" and heads(fx) == (root_after, client_after)
              and recovered["root"]["wrote"] is False,
              recovered.get("problems"))
        check("recovery restores the worktree bytes to the committed binding",
              open(fx.binding_path, "rb").read() == good_binding
              and json.load(open(os.path.join(fx.root, "release", "source-lock.json")))["clients"][0]["pinned"]
              == client_after)
        check("root worktree is clean after recovery",
              git(fx.root, "status", "--porcelain", "--untracked-files=no").strip() == "")
        twice = run_bind(fx, arm, x86, write=True)
        check("repeated recovery is a no-op", twice["status"] == "bound"
              and heads(fx) == (root_after, client_after))

        # ---------------------------------------------------------------------------------
        # half-written binding + a NEW producer (v2, same commit/inputs, new run/attempt/bytes)
        # ---------------------------------------------------------------------------------
        arm2, x86_2 = make_bundle(work, "v2", fx.producer, run_id=9777, attempt="2",
                                  x86_run=9888, x86_attempt="2",
                                  main=b"arm64-main-v2", legacy=b"arm64-legacy-v2",
                                  x86_main=b"x86-main-v2", x86_legacy=b"x86-legacy-v2")
        with open(fx.binding_path, "wb") as handle:
            handle.write(b"{\"schema_version\": 1, \"producer\": {")
        v2 = run_bind(fx, arm2, x86_2, write=True)
        root_v2, client_v2 = heads(fx)
        check("a new producer after a half-written binding binds and recovers",
              v2["status"] == "bound" and v2["producer"]["arm64"]["run_id"] == 9777
              and root_v2 != root_after and client_v2 != client_after,
              v2.get("problems"))
        check("the recovered v2 binding verifies",
              v2["verify"]["failures"] == [] and v2["preflight"]["status"] == "bound"
              and json.loads(git(fx.root, "show", "%s:%s" % (root_v2, authority.BINDING_PATH)))
              ["producer"]["artifacts"][0]["sha256"] == sha256(b"arm64-main-v2"))
        check("lock at v2 names attempt 2 and the v2 digests",
              git(fx.client, "show", "%s:%s" % (client_v2, authority.LOCK_NAME))
              .find("coreRunId=9777\n") >= 0
              and git(fx.client, "show", "%s:%s" % (client_v2, authority.LOCK_NAME))
              .find("libboxSha256=%s" % sha256(b"arm64-main-v2")) >= 0)

        # ---------------------------------------------------------------------------------
        # partial failure: C exists, root commit did not land -> resume without new C
        # ---------------------------------------------------------------------------------
        git(fx.root, "reset", "--hard", "-q", root_v2 + "^")
        partial = run_bind(fx, arm2, x86_2)
        check("after a lost root commit, preview reports C already present and root pending",
              partial["status"] == "would-bind"
              and partial["client"]["would_commit"] is False
              and partial["client"]["commit"] == client_v2
              and partial["root"]["would_commit"] is True,
              (partial["status"], partial.get("client"), partial.get("root")))
        resumed = run_bind(fx, arm2, x86_2, write=True)
        root_resumed, client_resumed = heads(fx)
        # A same-second retry on a fast runner can recreate byte-for-byte the identical B commit
        # object (same parent, tree, message and timestamp). Commit identity is content-addressed:
        # that is a valid resume result, not a new commit. Assert the state and the parent/tree,
        # never a forced SHA difference.
        resumed_parent = git(fx.root, "rev-parse", root_resumed + "^").strip()
        previous_parent = git(fx.root, "rev-parse", root_v2 + "^").strip()
        resumed_tree = git(fx.root, "rev-parse", root_resumed + "^{tree}").strip()
        previous_tree = git(fx.root, "rev-parse", root_v2 + "^{tree}").strip()
        if root_resumed == root_v2:
            print("NOTE  same-second resume recreated the identical B commit %s (valid "
                  "content-addressed retry)" % root_resumed)
        check("resume after C completes B without a second client commit",
              resumed["status"] == "bound" and client_resumed == client_v2
              and resumed["client"]["wrote"] is False and resumed["root"]["wrote"] is True
              and resumed["client"]["commit"] == client_v2
              and resumed["root"]["commit"] == root_resumed
              and resumed_parent == previous_parent and resumed_tree == previous_tree
              and resumed["verify"]["failures"] == []
              and resumed["preflight"]["status"] == "bound",
              (resumed.get("problems"), root_resumed, root_v2))
        check("resumed binding revalidates strictly",
              resumed["verify"]["failures"] == [] and resumed["preflight"]["status"] == "bound")
        # ---------------------------------------------------------------------------------
        # classification: docs/test-only do not invalidate; real inputs do
        # ---------------------------------------------------------------------------------
        fx.reset()
        write(os.path.join(fx.root, "docs", "readme.md"), "# fixture, docs only\n")
        docs_commit = commit_root(fx.root, "docs only", ["docs/readme.md"])
        assert docs_commit != fx.base
        docs_preview = run_bind(fx, arm, x86)
        check("a docs-only commit keeps the producer valid (no pending-production)",
              docs_preview["status"] == "would-bind", docs_preview.get("problems"))
        fx.reset()
        write(os.path.join(fx.root, "protocol", "a_test.go"), "package protocol\n")
        write(os.path.join(fx.root, "testdata", "probe.c"), "int probe(void) { return 0; }\n")
        commit_root(fx.root, "test-only change", ["protocol/a_test.go", "testdata/probe.c"])
        test_preview = run_bind(fx, arm, x86)
        check("test-only files do not invalidate the producer",
              test_preview["status"] == "would-bind", test_preview.get("problems"))
        fx.reset()

        def pending_case(label, mutate, expect_in=None, check_write=False):
            mutate()
            before = heads(fx)
            preview = run_bind(fx, arm, x86)
            ok = preview["status"] == "pending-production" and preview["problems"] == [] \
                and bool(preview.get("next")) and bool(preview.get("missing_targets"))
            if expect_in:
                ok = ok and any(expect_in in step for step in preview.get("problems", []) +
                                preview.get("next", []))
            if check_write:
                written_pending = run_bind(fx, arm, x86, write=True)
                ok = ok and written_pending["status"] == "pending-production" and heads(fx) == before
            check(label, ok, (preview["status"], preview.get("problems")))
            fx.reset()

        def change_go():
            write(os.path.join(fx.root, "protocol", "a.go"), "package protocol\n\nvar Changed = 1\n")
            commit_root(fx.root, "go source change", ["protocol/a.go"])

        def change_native():
            write(os.path.join(fx.root, "common", "jni", "native_probe.c"), "int np(void) { return 1; }\n")
            commit_root(fx.root, "native source change", ["common/jni/native_probe.c"])

        def change_version():
            write(os.path.join(fx.root, "release", "JIEJIE_VERSION"), "0.1.69\n")
            commit_root(fx.root, "version change", ["release/JIEJIE_VERSION"])

        def change_x86_workflow():
            write(os.path.join(fx.root, authority.ADDITIONAL_WORKFLOW_PATH),
                  "name: x86_64\non: push\nenv:\n  ABI: x86_64\njobs: {}\n")
            commit_root(fx.root, "x86 per-ABI config change", [authority.ADDITIONAL_WORKFLOW_PATH])

        def change_build_tags():
            write(os.path.join(fx.root, "cmd", "internal", "build_libbox", "main.go"),
                  "package main\n\nconst defaultTags = \"with_quic,with_naive_outbound,with_low_memory\"\n")
            commit_root(fx.root, "build tag selection change", ["cmd/internal/build_libbox/main.go"])

        def change_ndk():
            write(os.path.join(fx.client, "gradle.properties"), "ndkVersion = 29.0.13004108\n")
            git(fx.client, "add", "--", "gradle.properties")
            git(fx.client, "commit", "-q", "-m", "NDK change")

        pending_case("a Go source change is pending-production (not accepted, no write)", change_go,
                     check_write=True)
        pending_case("a native source change is pending-production", change_native)
        pending_case("a release version change is pending-production (not invalid)", change_version,
                     "0.1.69")
        pending_case("a per-ABI x86 workflow change is pending-production", change_x86_workflow)
        pending_case("a build-tag selection change is pending-production", change_build_tags)
        pending_case("an NDK pin change is pending-production", change_ndk, "NDK")

        # A correct new producer for the changed version binds once.
        change_version()
        new_head = git(fx.root, "rev-parse", "HEAD").strip()
        arm3, x86_3 = make_bundle(work, "v3", new_head, version="0.1.69", run_id=1777,
                                  x86_run=1888, main=b"v3-arm64-main", legacy=b"v3-arm64-legacy",
                                  x86_main=b"v3-x86-main", x86_legacy=b"v3-x86-legacy")
        v3 = run_bind(fx, arm3, x86_3, write=True)
        check("a correct new producer for the version change binds once",
              v3["status"] == "bound" and v3["producer"]["arm64"]["version"] == "0.1.69"
              and json.loads(git(fx.root, "show", "%s:%s" % (v3["root"]["commit"], authority.BINDING_PATH)))
              ["producer"]["version"] == "0.1.69",
              v3.get("problems"))
        fx.reset()

        # ---------------------------------------------------------------------------------
        # material tampering negatives
        # ---------------------------------------------------------------------------------
        def material_rejected(label, arm_arg, x86_arg, expect_in=None):
            # Structural/material negatives are checked at the validator (no repository needed);
            # the representative cases below go through the full bind --write refusal.
            materials, problems, pending = bindmod.validate_materials(
                authority, arm_arg, x86_arg, VERSION, NDK)
            ok = materials is None and bool(problems)
            if expect_in:
                ok = ok and any(expect_in in problem for problem in problems)
            check(label, ok, problems[:3])

        def rejected(label, arm_arg, x86_arg, expect_in=None):
            before = heads(fx)
            result = run_bind(fx, arm_arg, x86_arg, write=True)
            ok = (result["status"] == "rejected" and bool(result["problems"])
                  and heads(fx) == before and clean_tree(fx))
            if expect_in:
                ok = ok and any(expect_in in problem for problem in result["problems"])
            check(label, ok, (result["status"], result["problems"][:3]))
            fx.reset()

        tampered = copy_bundle(work, (arm, x86, bindmod), "corrupt")
        with open(tampered[0]["aar_main"], "ab") as handle:
            handle.write(b"\x00")
        rejected("corrupt payload bytes are rejected", tampered[0], tampered[1], "payload bytes")

        tampered = copy_bundle(work, (arm, x86, bindmod), "missing")
        os.remove(tampered[0]["aar_legacy"])
        material_rejected("a missing payload is rejected", tampered[0], tampered[1], "missing")

        swapped_main, swapped_legacy = arm["aar_legacy"], arm["aar_main"]
        swapped = dict(arm)
        swapped["aar_main"], swapped["aar_legacy"] = swapped_main, swapped_legacy
        rejected("swapping main and legacy ARM64 payloads is rejected", swapped, x86)

        swapped = dict(x86)
        swapped["aar_main"], swapped["aar_legacy"] = x86["aar_legacy"], x86["aar_main"]
        material_rejected("swapping main and legacy x86_64 payloads is rejected", arm, swapped)

        tampered = copy_bundle(work, (arm, x86, bindmod), "wrongdir")
        wrong_dir = os.path.join(os.path.dirname(os.path.dirname(tampered[0]["aar_main"])),
                                 "copied-elsewhere")
        os.rename(os.path.dirname(tampered[0]["aar_main"]), wrong_dir)
        tampered[0]["aar_main"] = os.path.join(wrong_dir, "libbox.aar")
        material_rejected("a payload copied out of its artifact directory is rejected",
                          tampered[0], tampered[1], "artifact")

        bad_receipts = dict(arm)
        bad_receipts["receipts"] = write_receipts(os.path.join(work, "receipts-bad-attempt"), "arm64",
                                                 777, "2", fx.producer, "android-core-arm64.yml",
                                                 ["android-core-arm64-records-%s" % fx.producer,
                                                  "android-core-arm64-%s" % fx.producer,
                                                  "android-core-arm64-legacy-%s" % fx.producer])
        rejected("a wrong run attempt in the run receipt is rejected", bad_receipts, x86, "run_attempt")

        bad_receipts = dict(arm)
        bad_receipts["receipts"] = write_receipts(os.path.join(work, "receipts-bad-sha"), "arm64",
                                                  777, "1", "f" * 40, "android-core-arm64.yml",
                                                  ["android-core-arm64-records-%s" % fx.producer,
                                                   "android-core-arm64-%s" % fx.producer,
                                                   "android-core-arm64-legacy-%s" % fx.producer],
                                                  sha="f" * 40)
        material_rejected("a run receipt with a different head commit is rejected", bad_receipts, x86,
                          "head SHA")

        expired_receipts = write_receipts(os.path.join(work, "receipts-expired"), "arm64",
                                         777, "1", fx.producer, "android-core-arm64.yml",
                                         ["android-core-arm64-records-%s" % fx.producer,
                                          "android-core-arm64-%s" % fx.producer,
                                          "android-core-arm64-legacy-%s" % fx.producer],
                                         expired=True)
        bad_receipts = dict(arm)
        bad_receipts["receipts"] = expired_receipts
        rejected("a receipt marking the artifact expired is rejected", bad_receipts, x86, "expired")

        old_receipts = write_receipts(os.path.join(work, "receipts-past"), "arm64",
                                     777, "1", fx.producer, "android-core-arm64.yml",
                                     ["android-core-arm64-records-%s" % fx.producer,
                                      "android-core-arm64-%s" % fx.producer,
                                      "android-core-arm64-legacy-%s" % fx.producer],
                                     expires_at="2020-01-01T00:00:00Z")
        bad_receipts = dict(arm)
        bad_receipts["receipts"] = old_receipts
        material_rejected("a receipt whose expires_at is in the past is rejected", bad_receipts, x86,
                          "expired")

        missing_receipts = write_receipts(os.path.join(work, "receipts-missing"), "arm64",
                                         777, "1", fx.producer, "android-core-arm64.yml",
                                         ["android-core-arm64-records-%s" % fx.producer,
                                          "android-core-arm64-%s" % fx.producer,
                                          "android-core-arm64-legacy-%s" % fx.producer],
                                         omit=("android-core-arm64-legacy-%s" % fx.producer,))
        bad_receipts = dict(arm)
        bad_receipts["receipts"] = missing_receipts
        material_rejected("a run receipt missing a referenced artifact is rejected", bad_receipts, x86,
                          "do not include")

        # ---------------------------------------------------------------------------------
        # GitHub receipt tampering (run/attempt/SHA/workflow/status/conclusion, artifact ids,
        # expiry, content identity). Shape fixtures carry the same fields as the real API.
        # ---------------------------------------------------------------------------------
        def mutate_receipts(name, which, mutate):
            abi_name, index = which
            arm_copy = dict(arm)
            x86_copy = dict(x86)
            target = arm_copy if abi_name == "arm64" else x86_copy
            new_paths = []
            for position, path in enumerate(target.get("receipts") or []):
                document = json.load(open(path, encoding="utf-8"))
                if position == index:
                    mutate(document)
                out = os.path.join(work, "receipt-mutations", name,
                                   "%s-%d.json" % (abi_name, position))
                write(out, json.dumps(document, indent=2) + "\n")
                new_paths.append(out)
            target["receipts"] = new_paths
            return arm_copy, x86_copy

        def mutate_artifact(index, mutate):
            return lambda document: mutate(document["artifacts"][index])

        arm_names = ["android-core-arm64-records-%s" % fx.producer,
                     "android-core-arm64-%s" % fx.producer,
                     "android-core-arm64-legacy-%s" % fx.producer]
        arm_records_name, arm_main_name, arm_legacy_name = arm_names
        x86_records_name = "android-core-x86_64-records-%s" % fx.producer
        x86_payload_name = "android-core-x86_64-%s" % fx.producer
        x86_names = [x86_records_name, x86_payload_name]

        bad_arm, _ = mutate_receipts("wrong-run-id", ("arm64", 0),
                                     lambda doc: doc.__setitem__("id", 999999))
        material_rejected("a run receipt naming another run is rejected", bad_arm, x86, "names run")

        _, bad_x86 = mutate_receipts("wrong-x86-workflow", ("x86", 0),
                                     lambda doc: doc.__setitem__("path", ".github/workflows/verify.yml"))
        material_rejected("an x86 run receipt naming another workflow is rejected",
                          arm, bad_x86, "names workflow")

        bad_arm, _ = mutate_receipts("wrong-attempt", ("arm64", 0),
                                     lambda doc: doc.__setitem__("run_attempt", 3))
        rejected("a run receipt with a wrong attempt is rejected before any write",
                 bad_arm, x86, "attempt")

        bad_arm, _ = mutate_receipts("wrong-head", ("arm64", 0),
                                     lambda doc: doc.__setitem__("head_sha", "f" * 40))
        material_rejected("a run receipt with a different head SHA is rejected",
                          bad_arm, x86, "head SHA")

        bad_arm, _ = mutate_receipts("wrong-workflow", ("arm64", 0),
                                     lambda doc: doc.__setitem__("path", ".github/workflows/verify.yml"))
        material_rejected("a run receipt naming another workflow is rejected",
                          bad_arm, x86, "names workflow")

        bad_arm, _ = mutate_receipts("failed-run", ("arm64", 0),
                                     lambda doc: doc.__setitem__("conclusion", "failure"))
        material_rejected("a run receipt with conclusion=failure is rejected",
                          bad_arm, x86, "conclusion")

        def in_progress(doc):
            doc["status"] = "in_progress"
            doc["conclusion"] = None

        bad_arm, _ = mutate_receipts("in-progress-run", ("arm64", 0), in_progress)
        material_rejected("an in-progress run receipt is rejected", bad_arm, x86, "status")

        bad_arm, _ = mutate_receipts("cancelled-run", ("arm64", 0),
                                     lambda doc: doc.__setitem__("conclusion", "cancelled"))
        material_rejected("a cancelled run receipt is rejected", bad_arm, x86, "conclusion")

        _, bad_x86 = mutate_receipts("wrong-repository", ("x86", 0),
                                     lambda doc: doc["repository"].__setitem__("full_name", "evil/other"))
        material_rejected("a run receipt for another repository is rejected",
                          arm, bad_x86, "repository")

        bad_arm, bad_x86 = mutate_receipts("wrong-artifact-run", ("arm64", 1),
                                           mutate_artifact(0, lambda a: a["workflow_run"].__setitem__("id", 12345)))
        material_rejected("an artifact receipt belonging to another run is rejected",
                          bad_arm, bad_x86, "belongs to run")

        bad_arm, bad_x86 = mutate_receipts("wrong-artifact-sha", ("arm64", 1),
                                           mutate_artifact(1, lambda a: a["workflow_run"].__setitem__("head_sha", "e" * 40)))
        material_rejected("an artifact receipt built at another head SHA is rejected",
                          bad_arm, bad_x86, "was built at")

        bad_arm, _ = mutate_receipts("artifact-id-missing", ("arm64", 1),
                                     mutate_artifact(0, lambda a: a.pop("id")))
        material_rejected("an artifact without an id is rejected", bad_arm, x86, "positive integer id")

        bad_arm, _ = mutate_receipts("artifact-id-zero", ("arm64", 1),
                                     mutate_artifact(1, lambda a: a.__setitem__("id", 0)))
        material_rejected("an artifact with id 0 is rejected", bad_arm, x86, "positive integer id")

        bad_arm, _ = mutate_receipts("artifact-url-id", ("arm64", 1),
                                     mutate_artifact(0, lambda a: a.__setitem__("url", "https://api.github.com/repos/fixture/owner/actions/artifacts/1")))
        material_rejected("an artifact whose url names another id is rejected",
                          bad_arm, x86, "url does not name its id")

        bad_arm, _ = mutate_receipts("artifact-digest", ("arm64", 1),
                                     mutate_artifact(0, lambda a: a.__setitem__("digest", "sha256:xyz")))
        material_rejected("an artifact with a malformed content digest is rejected",
                          bad_arm, x86, "malformed digest")

        bad_arm, _ = mutate_receipts("artifact-size", ("arm64", 1),
                                     mutate_artifact(0, lambda a: a.__setitem__("size_in_bytes", 0)))
        material_rejected("an artifact with a zero size is rejected",
                          bad_arm, x86, "size_in_bytes")

        def duplicate_artifact(doc):
            doc["artifacts"].append(json.loads(json.dumps(doc["artifacts"][0])))

        bad_arm, _ = mutate_receipts("artifact-duplicate", ("arm64", 1), duplicate_artifact)
        material_rejected("a duplicate artifact name is rejected as ambiguous",
                          bad_arm, x86, "ambiguous")

        forged_dir = os.path.join(work, "receipts-forged")
        write(os.path.join(forged_dir, "forged-run.json"), json.dumps({"id": 777}) + "\n")
        bad_arm = dict(arm)
        bad_arm["receipts"] = [os.path.join(forged_dir, "forged-run.json"), arm["receipts"][1]]
        material_rejected("a forged minimal run receipt missing API fields is rejected",
                          bad_arm, x86, "no head SHA")

        bad_arm, bad_x86 = mutate_receipts("artifact-missing", ("x86", 1),
                                           lambda doc: doc["artifacts"].pop())
        material_rejected("a missing x86 artifact entry is rejected", bad_arm, bad_x86,
                          "do not include")

        # gh run view --json field names are accepted for the run half of the evidence.
        zip_digests = {name: "sha256:" + sha256_file(path)
                       for name, path in arm["artifact_zips"].items()}
        zip_sizes = {name: os.path.getsize(path) for name, path in arm["artifact_zips"].items()}
        gh_arm_receipts = write_receipts(os.path.join(work, "receipts-ghview"), "arm64",
                                         777, "1", fx.producer, "android-core-arm64.yml",
                                         arm_names, gh_view=True,
                                         artifact_digests=zip_digests, artifact_sizes=zip_sizes)
        gh_x86_receipts = write_receipts(os.path.join(work, "receipts-ghview"), "x86",
                                         888, "1", fx.producer, "android-core-x86_64.yml",
                                         x86_names, gh_view=True,
                                         artifact_digests=zip_digests, artifact_sizes=zip_sizes)
        gh_arm = dict(arm)
        gh_arm["receipts"] = gh_arm_receipts
        gh_x86 = dict(x86)
        gh_x86["receipts"] = gh_x86_receipts
        gh_view_preview = run_bind(fx, gh_arm, gh_x86)
        check("gh run view --json shape receipts verify as trusted evidence",
              gh_view_preview["status"] == "would-bind"
              and gh_view_preview["evidence"]["verified"] is True
              and gh_view_preview["evidence"]["abi"]["arm64"]["run"]["shape"] == "gh-run-view",
              (gh_view_preview["status"], gh_view_preview.get("problems")))

        # ---------------------------------------------------------------------------------
        # artifact zip content binding negatives (actual bytes vs GitHub API identity)
        # ---------------------------------------------------------------------------------
        def specs_with_zip(name, abi_label, artifact_name, zip_path, sync_receipt=True):
            arm_copy = dict(arm)
            x86_copy = dict(x86)
            arm_copy["receipts"] = list(arm["receipts"])
            x86_copy["receipts"] = list(x86["receipts"])
            arm_copy["artifact_zips"] = dict(arm["artifact_zips"])
            x86_copy["artifact_zips"] = dict(x86["artifact_zips"])
            target = arm_copy if abi_label == "arm64" else x86_copy
            target["artifact_zips"][artifact_name] = zip_path
            if sync_receipt:
                source = target["receipts"][1]
                document = json.load(open(source, encoding="utf-8"))
                for artifact in document["artifacts"]:
                    if artifact["name"] == artifact_name:
                        artifact["digest"] = "sha256:" + sha256_file(zip_path)
                        artifact["size_in_bytes"] = os.path.getsize(zip_path)
                rewritten = os.path.join(work, "zip-cases", name, abi_label + "-artifacts.json")
                write(rewritten, json.dumps(document, indent=2) + "\n")
                target["receipts"][1] = rewritten
            return arm_copy, x86_copy

        def zip_case_dir(name):
            return os.path.join(work, "zip-cases", name)

        # wrong digest in the receipt while the zip stays the real one
        bad_arm, _ = mutate_receipts("zip-receipt-digest", ("arm64", 1),
                                     mutate_artifact(0, lambda a: a.__setitem__("digest", "sha256:" + "0" * 64)))
        rejected("a receipt digest that does not match the downloaded artifact zip is rejected",
                 bad_arm, x86, "does not equal the GitHub API digest")

        # a valid zip from a different run, without touching the receipt
        foreign_arm, _ = make_bundle(work, "foreign-run", fx.producer, run_id=777,
                                     main=b"arm64-main-BYTES", legacy=b"arm64-legacy-BYTES",
                                     x86_main=b"x86-main-BYTES", x86_legacy=b"x86-legacy-BYTES")
        bad_arm, bad_x86 = specs_with_zip("foreign-zip-no-sync", "arm64", arm_main_name,
                                          foreign_arm["artifact_zips"][arm_main_name],
                                          sync_receipt=False)
        rejected("a valid artifact zip from another run is rejected when the API digest is unchanged",
                 bad_arm, bad_x86, "does not equal the GitHub API digest")

        # a foreign-run zip WITH the receipt digest/size updated still differs from the local bundle
        bad_arm, bad_x86 = specs_with_zip("foreign-zip-synced", "arm64", arm_main_name,
                                          foreign_arm["artifact_zips"][arm_main_name],
                                          sync_receipt=True)
        rejected("a foreign-run zip whose digest matches the receipt still fails the local byte comparison",
                 bad_arm, bad_x86, "bytes differ from the local bundle file")

        # swap main and legacy zips (same run), with the receipt digest updated
        bad_arm, bad_x86 = specs_with_zip("zip-swapped", "arm64", arm_main_name,
                                          arm["artifact_zips"][arm_legacy_name], sync_receipt=True)
        rejected("a main artifact zip replaced by the legacy zip is rejected", bad_arm, bad_x86)

        # flip a byte in the zip body, without updating the receipt digest
        case_dir = zip_case_dir("zip-flipped-byte")
        os.makedirs(case_dir, exist_ok=True)
        flipped = os.path.join(case_dir, arm_main_name + ".zip")
        data = bytearray(open(arm["artifact_zips"][arm_main_name], "rb").read())
        data[len(data) // 2] ^= 0x01
        with open(flipped, "wb") as handle:
            handle.write(data)
        bad_arm, bad_x86 = specs_with_zip("zip-flipped-byte", "arm64", arm_main_name,
                                          flipped, sync_receipt=False)
        rejected("a tampered artifact zip fails the API sha256 digest check", bad_arm, bad_x86,
                 "does not equal the GitHub API digest")

        # flip a byte AND make the receipt digest/size match the corrupted zip
        bad_arm, bad_x86 = specs_with_zip("zip-flipped-synced", "arm64", arm_main_name,
                                          flipped, sync_receipt=True)
        rejected("a tampered artifact zip with a matching receipt digest is still rejected",
                 bad_arm, bad_x86)

        # rebuild the main zip with a changed AAR and sync the receipt digest/size
        entries = zip_entries(arm["artifact_zips"][arm_main_name])
        tampered_entries = [(name, (b"tampered-main-content" if name == "libbox.aar" else payload), mode)
                            for name, payload, mode in entries]
        tampered_main = os.path.join(zip_case_dir("zip-aar-tampered"), arm_main_name + ".zip")
        write_zip_entries(tampered_main, tampered_entries)
        bad_arm, bad_x86 = specs_with_zip("zip-aar-tampered", "arm64", arm_main_name,
                                          tampered_main, sync_receipt=True)
        rejected("a zip whose AAR member differs from the local bundle is rejected",
                 bad_arm, bad_x86, "local bundle")

        # truncated zip with the receipt digest/size synced to the truncated bytes
        truncated = os.path.join(zip_case_dir("zip-truncated"), arm_main_name + ".zip")
        os.makedirs(os.path.dirname(truncated), exist_ok=True)
        raw = open(arm["artifact_zips"][arm_main_name], "rb").read()
        with open(truncated, "wb") as handle:
            handle.write(raw[:len(raw) // 2])
        bad_arm, bad_x86 = specs_with_zip("zip-truncated", "arm64", arm_main_name,
                                          truncated, sync_receipt=True)
        rejected("a truncated artifact zip (even with a synced receipt digest) is rejected",
                 bad_arm, bad_x86, "cannot be read")

        # missing member in the records zip (local bundle still has SHA256SUMS.txt)
        records_entries = [entry for entry in zip_entries(arm["artifact_zips"][arm_records_name])
                           if entry[0] != "SHA256SUMS.txt"]
        missing_member = os.path.join(zip_case_dir("zip-missing-member"), arm_records_name + ".zip")
        write_zip_entries(missing_member, records_entries)
        bad_arm, bad_x86 = specs_with_zip("zip-missing-member", "arm64", arm_records_name,
                                          missing_member, sync_receipt=True)
        rejected("an artifact zip missing a local bundle member is rejected",
                 bad_arm, bad_x86, "missing local member")

        # extra member in the records zip
        extra_entries = zip_entries(arm["artifact_zips"][arm_records_name]) + [
            ("unexpected-extra.txt", b"extra\n", 0o100644)]
        extra_member = os.path.join(zip_case_dir("zip-extra-member"), arm_records_name + ".zip")
        write_zip_entries(extra_member, extra_entries)
        bad_arm, bad_x86 = specs_with_zip("zip-extra-member", "arm64", arm_records_name,
                                          extra_member, sync_receipt=True)
        rejected("an artifact zip carrying an extra member is rejected",
                 bad_arm, bad_x86, "extra member")

        # symlink member (unix S_IFLNK) in the zip
        symlink_entries = zip_entries(arm["artifact_zips"][arm_records_name]) + [
            ("link-out", b"/etc/passwd", 0o120777)]
        symlink_zip = os.path.join(zip_case_dir("zip-symlink"), arm_records_name + ".zip")
        write_zip_entries(symlink_zip, symlink_entries)
        bad_arm, bad_x86 = specs_with_zip("zip-symlink", "arm64", arm_records_name,
                                          symlink_zip, sync_receipt=True)
        rejected("an artifact zip carrying a symbolic link member is rejected",
                 bad_arm, bad_x86, "symbolic link")

        # path traversal / absolute / backslash member names
        for case, member in (("zip-traversal", "../escape.txt"),
                             ("zip-absolute", "/tmp/escape.txt"),
                             ("zip-backslash", "sub\\escape.txt")):
            bad_entries = zip_entries(arm["artifact_zips"][arm_records_name]) + [
                (member, b"escape\n", 0o100644)]
            bad_zip = os.path.join(zip_case_dir(case), arm_records_name + ".zip")
            write_zip_entries(bad_zip, bad_entries)
            bad_arm, bad_x86 = specs_with_zip(case, "arm64", arm_records_name,
                                              bad_zip, sync_receipt=True)
            # Python's zipfile re-sanitises backslashes to '/' when reading; either way the
            # member cannot match the local bundle and the zip is rejected.
            expected = None if case == "zip-backslash" else "unsafe member path"
            rejected("an artifact zip with an unsafe member path (%s) is rejected" % case,
                     bad_arm, bad_x86, expected)

        # duplicate member name
        duplicate_entries = zip_entries(arm["artifact_zips"][arm_records_name]) + [
            zip_entries(arm["artifact_zips"][arm_records_name])[0]]
        duplicate_zip = os.path.join(zip_case_dir("zip-duplicate-member"), arm_records_name + ".zip")
        write_zip_entries(duplicate_zip, duplicate_entries)
        bad_arm, bad_x86 = specs_with_zip("zip-duplicate-member", "arm64", arm_records_name,
                                          duplicate_zip, sync_receipt=True)
        rejected("an artifact zip with a duplicate member name is rejected",
                 bad_arm, bad_x86, "duplicate zip member name")

        # extra directory entry
        extra_dir_entries = zip_entries(arm["artifact_zips"][arm_records_name]) + [
            ("stray-dir/", b"", 0o040755)]
        extra_dir_zip = os.path.join(zip_case_dir("zip-extra-dir"), arm_records_name + ".zip")
        write_zip_entries(extra_dir_zip, extra_dir_entries)
        bad_arm, bad_x86 = specs_with_zip("zip-extra-dir", "arm64", arm_records_name,
                                          extra_dir_zip, sync_receipt=True)
        rejected("an artifact zip carrying an extra directory entry is rejected",
                 bad_arm, bad_x86, "extra directory member")

        tampered = copy_bundle(work, (arm, x86, bindmod), "badtags")
        with open(tampered[0]["manifest"]) as handle:
            doc = json.load(handle)
        doc["artifacts"][0]["build_tags"] = ["with_quic", "with_low_memory"]
        with open(tampered[0]["manifest"], "w", encoding="utf-8", newline="\n") as handle:
            json.dump(doc, handle, indent=2)
            handle.write("\n")
        material_rejected("a manifest whose main tags lost with_naive_outbound is rejected",
                          tampered[0], tampered[1], "with_naive_outbound")

        tampered = copy_bundle(work, (arm, x86, bindmod), "badprov")
        with open(tampered[0]["provenance"], "rb") as handle:
            text = handle.read().decode("utf-8").replace("tags.android-main=with_quic,with_naive_outbound",
                                                         "tags.android-main=with_quic")
        with open(tampered[0]["provenance"], "w", encoding="utf-8", newline="\n") as handle:
            handle.write(text)
        material_rejected("provenance tags that disagree with the manifest are rejected",
                          tampered[0], tampered[1], "tags.android-main")

        tampered = copy_bundle(work, (arm, x86, bindmod), "badjson")
        with open(tampered[0]["manifest"], "w", encoding="utf-8") as handle:
            handle.write("{\"not json\"")
        material_rejected("a corrupt manifest is rejected", tampered[0], tampered[1], "cannot read")

        tampered = copy_bundle(work, (arm, x86, bindmod), "badndk")
        with open(tampered[0]["manifest"]) as handle:
            doc = json.load(handle)
        doc["ndk_version"] = "27.0.999"
        with open(tampered[0]["manifest"], "w", encoding="utf-8", newline="\n") as handle:
            json.dump(doc, handle, indent=2)
            handle.write("\n")
        bad = run_bind(fx, tampered[0], tampered[1])
        check("a producer manifest NDK that disagrees with its provenance is rejected",
              bad["status"] == "rejected" and any("ndk" in p.lower() for p in bad.get("problems") or []),
              (bad["status"], bad.get("problems")))

        # ---------------------------------------------------------------------------------
        # wrong client lock / consumer chain (base must stay intact for bind to advance)
        # ---------------------------------------------------------------------------------
        doc = copy.deepcopy(fx.base_binding)
        doc["consumer"]["lock_sha256"] = "0" * 64
        write(fx.binding_path, json.dumps(doc, indent=2) + "\n")
        commit_root(fx.root, "wrong consumer lock digest", [authority.BINDING_PATH])
        bad = run_bind(fx, arm, x86)
        check("a binding naming the wrong client lock is refused",
              bad["status"] == "rejected" and any("lock" in p for p in bad["problems"]),
              bad["problems"][:3])
        fx.reset()

        doc = copy.deepcopy(fx.base_binding)
        doc["consumer"]["commit"] = "7" * 40
        write(fx.binding_path, json.dumps(doc, indent=2) + "\n")
        commit_root(fx.root, "wrong consumer commit", [authority.BINDING_PATH])
        bad = run_bind(fx, arm, x86)
        check("a binding whose consumer is not the gitlink is refused",
              bad["status"] == "rejected" and any("gitlink" in p for p in bad["problems"]),
              bad["problems"][:3])
        fx.reset()

        # the consumer lock at the bound commit cannot disagree with the binding's producer digests
        doc = copy.deepcopy(fx.base_binding)
        doc["producer"]["artifacts"][0]["sha256"] = "0" * 64
        write(fx.binding_path, json.dumps(doc, indent=2) + "\n")
        commit_root(fx.root, "binding digests disagree with the consumer lock", [authority.BINDING_PATH])
        bad = run_bind(fx, arm, x86)
        check("a consumer lock that does not match the binding's producer digests is refused",
              bad["status"] == "rejected" and any("lock" in p for p in bad["problems"]),
              bad["problems"][:3])
        fx.reset()

        # a new client commit carrying a stale lock is not a broken base: bind regenerates the lock
        # from the validated producers, on top of that client commit.
        write(os.path.join(fx.client, authority.LOCK_NAME), lock_text(fx.producer, main_digest="0" * 64))
        git(fx.client, "add", "--", authority.LOCK_NAME)
        git(fx.client, "commit", "-q", "-m", "client commit with an old lock")
        stale_preview = run_bind(fx, arm, x86)
        check("a new client commit with a stale lock is repaired, not refused",
              stale_preview["status"] == "would-bind"
              and "libboxSha256" in stale_preview["lock"]["changed_keys"],
              (stale_preview["status"], stale_preview.get("problems")))
        fx.reset()

        # ---------------------------------------------------------------------------------
        # CLI: preview exit codes + JSON, --write, repeated run
        # ---------------------------------------------------------------------------------
        script = os.path.join(REPO, "scripts", "ci", "android-libbox-binding.py")
        arm_bundle = os.path.dirname(os.path.dirname(arm["manifest"]))
        x86_bundle = os.path.dirname(os.path.dirname(x86["record"]))
        positive_zip_dir = os.path.dirname(arm["artifact_zips"][arm_main_name])
        base_command = [sys.executable, script, "bind", "--root", fx.root, "--client-tree", fx.client,
                        "--arm64-bundle", arm_bundle, "--x86-bundle", x86_bundle,
                        "--artifact-zip-dir", positive_zip_dir, "--json"]
        cli_unverified = subprocess.run(base_command, capture_output=True, text=True,
                                         encoding="utf-8", errors="replace")
        try:
            unverified_doc = json.loads(cli_unverified.stdout)
        except ValueError:
            unverified_doc = {}
        check("bind CLI preview without receipts is unverified-preview, writes nothing",
              cli_unverified.returncode == 1
              and unverified_doc.get("status") == "unverified-preview"
              and unverified_doc.get("preview_only") is True
              and unverified_doc.get("write_allowed") is False,
              (cli_unverified.returncode, cli_unverified.stdout[:300]))
        receipt_flags = []
        for path in arm["receipts"]:
            receipt_flags += ["--arm64-receipt", path]
        for path in x86["receipts"]:
            receipt_flags += ["--x86-receipt", path]
        command = base_command + receipt_flags
        cli_preview = subprocess.run(command, capture_output=True, text=True, encoding="utf-8",
                                     errors="replace")
        try:
            preview_doc = json.loads(cli_preview.stdout)
        except ValueError:
            preview_doc = {}
        check("bind CLI preview prints JSON and exits 1 when changes are pending",
              cli_preview.returncode == 1 and preview_doc.get("status") == "would-bind",
              (cli_preview.returncode, cli_preview.stdout[:200], cli_preview.stderr[:200]))
        cli_write = subprocess.run(command + ["--write"], capture_output=True, text=True,
                                   encoding="utf-8", errors="replace")
        try:
            write_doc = json.loads(cli_write.stdout)
        except ValueError:
            write_doc = {}
        check("bind CLI --write exits 0 and prints the bound status",
              cli_write.returncode == 0 and write_doc.get("status") == "bound",
              (cli_write.returncode, cli_write.stdout[:300], cli_write.stderr[:300]))
        cli_missing = subprocess.run([sys.executable, script, "bind", "--root", fx.root, "--json"],
                                     capture_output=True, text=True, encoding="utf-8",
                                     errors="replace")
        check("bind CLI without producer materials is a structured rejection",
              cli_missing.returncode == 1 and json.loads(cli_missing.stdout).get("status") == "rejected",
              cli_missing.stdout[:200])

    # ---------------------------------------------------------------------------------
    # optional: the real RB-final producer materials, read-only
    # ---------------------------------------------------------------------------------
    real_arm = os.environ.get("JJB_ANDROID_REAL_ARM64")
    real_x86 = os.environ.get("JJB_ANDROID_REAL_X86")
    real_lock = os.environ.get("JJB_ANDROID_REAL_CLIENT_LOCK")
    real_zips = os.environ.get("JJB_ANDROID_REAL_ARTIFACT_ZIPS")
    if real_arm and real_x86 and real_lock:
        arm_spec = bindmod.discover_bundle(bindmod.PRIMARY_ABI, real_arm)
        x86_spec = bindmod.discover_bundle(bindmod.ADDITIONAL_ABI, real_x86)
        receipt_dir = os.path.join(REPO, "scripts", "ci", "testdata",
                                   "android-binding-bind-receipts")
        arm_spec["receipts"] = [os.path.join(receipt_dir, "arm64-run-api.json"),
                                os.path.join(receipt_dir, "arm64-artifacts-api.json")]
        x86_spec["receipts"] = [os.path.join(receipt_dir, "x86-run-api.json"),
                                os.path.join(receipt_dir, "x86-artifacts-api.json")]
        if real_zips:
            zips = bindmod.artifact_zips_in_directory(real_zips)
            arm_spec["artifact_zips"] = dict(zips)
            x86_spec["artifact_zips"] = dict(zips)
        materials, problems, pending = bindmod.validate_materials(
            authority, arm_spec, x86_spec, "0.1.68", NDK)
        check("real RB-final producer materials + real GitHub API receipts (+ real zips) validate",
              not problems and not pending and materials, (problems, pending))
        if materials:
            evidence = bindmod.evidence_summary(materials)
            if real_zips:
                check("the real API receipts and real artifact zips verify as complete trusted evidence",
                      evidence["verified"] is True
                      and all(entry["has_zips"] is True for entry in evidence["abi"].values())
                      and all(isinstance(artifact.get("id"), int) and artifact["id"] > 0
                              for entry in evidence["abi"].values()
                              for artifact in entry["artifacts"].values()),
                      evidence.get("problems"))
            else:
                check("real receipts without artifact zips are incomplete (not verified) evidence",
                      evidence["verified"] is False and evidence["status"] == "incomplete"
                      and all(entry["has_zips"] is False for entry in evidence["abi"].values()),
                      evidence.get("problems"))
            values = bindmod.lock_values_from_binding(
                bindmod.build_binding({"consumer": {"path": authority.CLIENT_PATH}}, materials,
                                      {"source_digest": "0" * 64, "source_count": 0,
                                       "digest": "0" * 64, "count": 0}, "0" * 40, "0" * 64))
            real = {}
            for line in open(real_lock, encoding="utf-8"):
                if line.strip() and not line.startswith("#") and "=" in line:
                    key, _, value = line.strip().partition("=")
                    real[key.strip()] = value.strip()
            check("the generated lock fields equal the real RB-final client lock",
                  all(real.get(key) == value for key, value in values.items()),
                  {key: (real.get(key), value) for key, value in values.items() if real.get(key) != value})

    print()
    if failures:
        print("REFUSED: %d case(s) failed" % len(failures))
        return 1
    print("PASS: bind validates real producer materials, exports P -> C -> B deterministically, "
          "resumes and refuses every negative control")
    return 0
if __name__ == "__main__":
    sys.exit(main())
