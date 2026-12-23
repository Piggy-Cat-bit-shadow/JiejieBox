#!/usr/bin/env python3
"""Behavioural tests for E05's binding preflight, selector-proof reuse and rebind guard.

The fixture is a real miniature Git superproject with the Android client as a nested repository,
because every fact under test is read from Git objects (`input_digest`, the gitlink, the lock blob
at the consumer commit) and a mocked digest would hide the defect this file exists to pin:

  * a valid binding whose tree inputs moved is `stale/pending-production`, not expensive-verify;
  * structural/consumer/lock/attempt/main-legacy-swap errors stay hard `invalid`;
  * a selector proof is reused only for the same source digest, selector inputs and verifier;
  * `rebind` refuses to bless a tree that moved past its producer, but still repairs a genuinely
    derived lock digest when the consumer and producer links are intact;
  * the preflight CLI exits 0 for pending, 1 with `--require-bound`, and 1 for invalid.

Usage:
    python scripts/ci/test-android-binding-preflight.py
"""
import copy
import hashlib
import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile

SHA = lambda ch: ch * 40  # noqa: E731 - short fixture SHA helper
MAIN_DIGEST = hashlib.sha256(b"main-payload").hexdigest()
LEGACY_DIGEST = hashlib.sha256(b"legacy-payload").hexdigest()
X86_MAIN_DIGEST = hashlib.sha256(b"x86-main-payload").hexdigest()
X86_LEGACY_DIGEST = hashlib.sha256(b"x86-legacy-payload").hexdigest()
TAGS_MAIN = "with_quic,with_naive_outbound,with_low_memory"
TAGS_LEGACY = "with_quic,with_low_memory"


def load_binding_module(root):
    path = os.path.join(root, "scripts", "ci", "android-libbox-binding.py")
    spec = importlib.util.spec_from_file_location("android_libbox_binding_e05_test", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def git(root, *args, want=True):
    result = subprocess.run(("git", "-C", root) + args, capture_output=True, text=True,
                            encoding="utf-8", errors="replace")
    if want and result.returncode != 0:
        raise AssertionError("git %s: %s" % (" ".join(args), result.stderr.strip()))
    return result.stdout


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)


def init_repo(path):
    os.makedirs(path, exist_ok=True)
    git(path, "init", "-q", "-b", "main")
    git(path, "config", "user.email", "e05@example.invalid")
    git(path, "config", "user.name", "e05 fixture")


def commit_all(root, message, gitlink=None):
    git(root, "add", "-A")
    if gitlink:
        git(root, "update-index", "--add", "--cacheinfo",
            "160000,%s,clients/android" % gitlink)
    git(root, "commit", "-q", "-m", message)
    return git(root, "rev-parse", "HEAD").strip()


def lock_text(producer, version="0.1.68", run_id=777, attempt="1",
              main_digest=MAIN_DIGEST, legacy_digest=LEGACY_DIGEST,
              x86_run=888, x86_attempt="1",
              x86_main=X86_MAIN_DIGEST, x86_legacy=X86_LEGACY_DIGEST,
              x86_version=None, x86_commit=None):
    lines = [
        "coreCommit=%s" % producer,
        "coreVersion=%s" % version,
        "coreRunId=%s" % run_id,
        "coreRunAttempt=%s" % attempt,
        "libboxSha256=%s" % main_digest,
        "libboxLegacySha256=%s" % legacy_digest,
        "coreCommitX8664=%s" % (x86_commit or producer),
        "coreVersionX8664=%s" % (x86_version or version),
        "coreRunIdX8664=%s" % x86_run,
        "coreRunAttemptX8664=%s" % x86_attempt,
        "libboxX8664Sha256=%s" % x86_main,
        "libboxLegacyX8664Sha256=%s" % x86_legacy,
        "",
    ]
    return "\n".join(lines)


def binding_doc(root, module, producer, consumer, lock_sha, source_digest, source_count,
                full_digest, full_count):
    toolchain = {
        "go_version": "go1.27.4 linux/amd64",
        "sing_ffi_version": "github.com/sagernet/sing-ffi@v0.1.0-beta.5",
        "kotlin_version": "kotlinc-jvm 2.4.10",
        "ndk_version": "28.0.13004108",
        "jdk_version": "openjdk 17.0.21.1",
    }
    record = {
        "schema_version": 1,
        "producer": {
            "commit": producer,
            "repository": "Piggy-Cat-bit-shadow/JiejieBox",
            "workflow": module.WORKFLOW_PATH,
            "run_id": 777,
            "run_attempt": "1",
            "version": "0.1.68",
            "toolchain": toolchain,
            "manifest": {"artifact": "android-core-arm64-records-%s" % producer,
                         "file": "android-libbox-manifest.json", "sha256": "1" * 64, "bytes": 10},
            "provenance": {"artifact": "android-core-arm64-records-%s" % producer,
                           "file": "libbox.provenance", "sha256": "2" * 64, "bytes": 10},
            "artifacts": [
                {"abi": "android/arm64", "artifact": "android-core-arm64-%s" % producer,
                 "build_profile": "android-main", "file": "libbox.aar", "variant": "android-main",
                 "bytes": 11, "sha256": MAIN_DIGEST},
                {"abi": "android/arm64", "artifact": "android-core-arm64-legacy-%s" % producer,
                 "build_profile": "android-legacy", "file": "libbox-legacy.aar",
                 "variant": "android-legacy", "bytes": 13, "sha256": LEGACY_DIGEST},
            ],
        },
        "consumer": {"path": module.CLIENT_PATH,
                     "repository": "Piggy-Cat-bit-shadow/sing-box-for-android",
                     "branch": "main", "commit": consumer,
                     "lock": module.LOCK_NAME, "lock_sha256": lock_sha},
        "build_inputs": {"count": full_count, "digest": full_digest,
                         "source_count": source_count, "source_digest": source_digest},
        "additional_producers": [{
            "abi": "android/x86_64",
            "platform": "android/amd64",
            "commit": producer,
            "repository": "Piggy-Cat-bit-shadow/JiejieBox",
            "workflow": module.ADDITIONAL_WORKFLOW_PATH,
            "run_id": 888,
            "run_attempt": 1,
            "version": "0.1.68",
            "toolchain": toolchain,
            "record": {"artifact": "android-core-x86_64-records-%s" % producer,
                       "file": "BUILD-RECORD.txt", "sha256": "4" * 64, "bytes": 10},
            "provenance": {"artifact": "android-core-x86_64-records-%s" % producer,
                           "file": "libbox.provenance", "sha256": "5" * 64, "bytes": 10},
            "artifacts": [
                {"abi": "android/amd64", "artifact": "android-core-x86_64-%s" % producer,
                 "build_profile": "android-main", "file": "libbox.aar", "variant": "android-main",
                 "bytes": 17, "sha256": X86_MAIN_DIGEST},
                {"abi": "android/amd64", "artifact": "android-core-x86_64-legacy-%s" % producer,
                 "build_profile": "android-legacy", "file": "libbox-legacy.aar",
                 "variant": "android-legacy", "bytes": 19, "sha256": X86_LEGACY_DIGEST},
            ],
            "lock_keys": {"coreCommit": "coreCommitX8664", "coreRunId": "coreRunIdX8664",
                          "coreRunAttempt": "coreRunAttemptX8664",
                          "main": "libboxX8664Sha256", "legacy": "libboxLegacyX8664Sha256"},
            "build_inputs": {"count": full_count, "digest": full_digest,
                             "source_count": source_count, "source_digest": source_digest},
        }],
    }
    return record


def make_repo(work, module):
    root = os.path.join(work, "repo")
    init_repo(root)
    write(os.path.join(root, "go.mod"), "module example.invalid/e05\n\ngo 1.26.11\n")
    write(os.path.join(root, "go.sum"), "")
    write(os.path.join(root, "release", "JIEJIE_VERSION"), "0.1.68\n")
    write(os.path.join(root, module.WORKFLOW_PATH), "name: arm64\non: push\njobs: {}\n")
    write(os.path.join(root, module.ADDITIONAL_WORKFLOW_PATH), "name: x86_64\non: push\njobs: {}\n")
    write(os.path.join(root, module.FFI_CONFIG_PATH), '{"version": 2, "name": "Libbox"}\n')
    write(os.path.join(root, module.ANDROID_TOOLCHAIN_SCRIPT), "#!/usr/bin/env bash\n")
    write(os.path.join(root, "protocol", "a.go"), "package protocol\n")
    write(os.path.join(root, "box.go"), "package singbox\n")
    write(os.path.join(root, "assets", "sample.sys"), "fixture firmware\n")
    write(os.path.join(root, "embed.go"),
          'package singbox\n\nimport _ "embed"\n\n//go:embed assets/sample.sys\nvar blob []byte\n')
    write(os.path.join(root, "docs", "readme.md"), "# fixture\n")
    producer = commit_all(root, "producer source")

    client = os.path.join(root, "clients", "android")
    init_repo(client)
    write(os.path.join(client, "gradle.properties"), "ndkVersion = 28.0.13004108\n")
    write(os.path.join(client, "libbox.lock.properties"), lock_text(producer))
    git(client, "add", "-A")
    git(client, "commit", "-q", "-m", "client consumes the producer")
    consumer = git(client, "rev-parse", "HEAD").strip()

    write(os.path.join(root, "release", "source-lock.json"),
          json.dumps({"release_version": "0.1.68",
                      "clients": [{"path": module.CLIENT_PATH, "pinned": consumer}]},
                     indent=2) + "\n")
    commit_all(root, "pin the consumer", gitlink=consumer)

    source_digest, source_entries = module.input_digest(root, "HEAD")
    full_digest, full_entries = module.input_digest(root, "HEAD", client)
    lock_sha = hashlib.sha256(
        open(os.path.join(client, "libbox.lock.properties"), "rb").read()).hexdigest()
    document = binding_doc(root, module, producer, consumer, lock_sha,
                           source_digest, len(source_entries), full_digest, len(full_entries))
    binding_path = os.path.join(root, module.BINDING_PATH)
    write(binding_path, json.dumps(document, indent=2) + "\n")
    bound = commit_all(root, "bind the producer and consumer")
    # The binding is metadata, so the digest must not change when it is committed.
    assert module.input_digest(root, bound)[0] == source_digest
    assert module.input_digest(root, bound, client)[0] == full_digest
    return root, client, binding_path, producer, consumer


def deps_dump(root, filename):
    document = [
        {"Dir": os.path.join(root, "protocol"), "GoFiles": ["a.go"]},
        {"Dir": root, "GoFiles": ["box.go", "embed.go"], "EmbedFiles": ["assets/sample.sys"]},
    ]
    path = os.path.join(os.path.dirname(filename), filename)
    write(path, json.dumps(document))
    return path


def main():
    root_repo = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
    module = load_binding_module(root_repo)
    failures = []

    def check(name, condition, detail=""):
        if condition:
            print("PASS  %s" % name)
        else:
            print("FAIL  %s %s" % (name, detail))
            failures.append(name)

    with tempfile.TemporaryDirectory() as work:
        root, client, binding_path, producer, consumer = make_repo(work, module)
        bound_sha = git(root, "rev-parse", "HEAD").strip()
        base_binding = open(binding_path, "rb").read()

        def restore():
            git(root, "reset", "--hard", "-q", bound_sha)
            with open(binding_path, "wb") as handle:
                handle.write(base_binding)

        state = module.preflight(root, binding_path, client)
        check("a matching tree is bound", state["status"] == "bound", state.get("problems"))
        check("a matching tree reports both ABI targets",
              [t["abi"] for t in state["targets"]] == ["android/arm64", "android/x86_64"],
              state["targets"])
        check("a binding without a selector proof says so",
              state["selector_proof"]["status"] == "missing", state["selector_proof"])

        deps_main = deps_dump(root, os.path.join(work, "deps-main.json"))
        deps_legacy = deps_dump(root, os.path.join(work, "deps-legacy.json"))
        proof_failures = module.record_coverage(
            root, binding_path, "HEAD",
            {"android-main": TAGS_MAIN, "android-legacy": TAGS_LEGACY},
            {"android-main": deps_main, "android-legacy": deps_legacy})
        check("record-coverage records a proof after both covers checks pass",
              proof_failures == [], proof_failures)
        proof_state = module.selector_proof_state(root, module.load_binding(binding_path))
        check("the recorded proof is valid for the same tree and verifier",
              proof_state[0] == "valid", proof_state)
        with_proof = open(binding_path, "rb").read()
        state = module.preflight(root, binding_path, client)
        check("preflight marks the selector proof valid", state["selector_proof"]["status"] == "valid",
              state["selector_proof"])

        def put_binding(document):
            write(binding_path, json.dumps(document, indent=2) + "\n")

        def current_binding():
            return module.load_binding(binding_path)

        # A proof for another tree is stale, not reusable.
        doc = copy.deepcopy(current_binding())
        doc["selector_proof"]["source_digest"] = SHA("0")
        put_binding(doc)
        state = module.selector_proof_state(root, current_binding())
        check("a proof for another source digest is stale", state[0] == "stale", state)
        with open(binding_path, "wb") as handle:
            handle.write(with_proof)

        # Documentation content is not read by covers: a docs-only commit must keep the proof
        # valid, so docs pushes do not pay for the dependency graph.
        write(os.path.join(root, "docs", "readme.md"), "# fixture, changed\n")
        docs_sha = commit_all(root, "docs only")
        state = module.preflight(root, binding_path, client)
        check("a docs-only commit stays bound with a reusable proof",
              state["status"] == "bound" and state["selector_proof"]["status"] == "valid",
              (state["status"], state["selector_proof"]))

        # A tracked path that covers reads (the --require-native scan) is part of the proof even
        # though testdata is not a build input of the AAR.
        write(os.path.join(root, "testdata", "probe.c"), "int probe(void) { return 0; }\n")
        testdata_sha = commit_all(root, "testdata native file")
        check("a testdata-only file does not move the build-input digest",
              module.input_digest(root, testdata_sha)[0] == module.input_digest(root, bound_sha)[0])
        state = module.selector_proof_state(root, current_binding())
        check("a testdata native path invalidates a selector proof", state[0] == "stale", state)

        restore()
        with open(binding_path, "wb") as handle:
            handle.write(with_proof)

        # Structural / consumer errors must be hard failures, never pending-production.
        doc = copy.deepcopy(current_binding())
        doc["consumer"]["lock_sha256"] = "0" * 64
        put_binding(doc)
        state = module.preflight(root, binding_path, client)
        check("a wrong consumer lock digest is invalid, not pending",
              state["status"] == "invalid" and state["problems"], state["status"])
        with open(binding_path, "wb") as handle:
            handle.write(with_proof)

        lock_path = os.path.join(client, "libbox.lock.properties")
        clean_lock = open(lock_path, "rb").read()
        write(lock_path, lock_text(producer, main_digest=LEGACY_DIGEST,
                                   legacy_digest=MAIN_DIGEST))
        doc = copy.deepcopy(current_binding())
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        put_binding(doc)
        state = module.preflight(root, binding_path, client)
        check("swapping main and legacy digests in the client lock is invalid",
              state["status"] == "invalid"
              and any("libboxSha256" in problem for problem in state["problems"]),
              state.get("problems"))
        with open(lock_path, "wb") as handle:
            handle.write(clean_lock)
        with open(binding_path, "wb") as handle:
            handle.write(with_proof)

        write(lock_path, lock_text(producer, x86_attempt="2"))
        doc = copy.deepcopy(current_binding())
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        put_binding(doc)
        state = module.preflight(root, binding_path, client)
        check("a wrong x86 producer attempt in the lock is invalid",
              state["status"] == "invalid" and any("run_attempt" in p for p in state["problems"]),
              state.get("problems"))
        with open(lock_path, "wb") as handle:
            handle.write(clean_lock)
        with open(binding_path, "wb") as handle:
            handle.write(with_proof)

        # The legitimate lifecycle state: source inputs moved.
        write(os.path.join(root, "protocol", "a.go"), "package protocol\n\nvar Changed = true\n")
        pending_sha = commit_all(root, "source change after the producer")
        state = module.preflight(root, binding_path, client)
        check("a source change after the producer is stale/pending-production",
              state["status"] == "stale/pending-production", state.get("problems"))
        check("pending-production names both missing ABI target workflows",
              [t["abi"] for t in state.get("missing_targets") or []] == ["android/arm64", "android/x86_64"]
              and state["missing_targets"][0]["profiles"] == ["android-main", "android-legacy"],
              state.get("missing_targets"))
        check("pending-production carries next production steps", bool(state.get("next")), state.get("next"))
        check("pending-production is not an invalid record", state["problems"] == [], state["problems"])
        strict = subprocess.run(
            (sys.executable, os.path.join(root_repo, "scripts", "ci", "android-libbox-binding.py"),
             "preflight", "--root", root, "--client-tree", client, "--json", "--require-bound"),
            capture_output=True, text=True, encoding="utf-8", errors="replace")
        check("preflight --require-bound exits 1 for pending-production", strict.returncode == 1,
              strict.returncode)
        check("the strict preflight CLI still prints the structured status",
              json.loads(strict.stdout)["status"] == "stale/pending-production", strict.stdout[:300])
        relaxed = subprocess.run(
            (sys.executable, os.path.join(root_repo, "scripts", "ci", "android-libbox-binding.py"),
             "preflight", "--root", root, "--client-tree", client, "--json"),
            capture_output=True, text=True, encoding="utf-8", errors="replace")
        check("preflight without --require-bound exits 0 for pending-production", relaxed.returncode == 0,
              relaxed.returncode)

        # rebind must never rewrite derived inputs to bless the moved tree.
        before = open(binding_path, "rb").read()
        changes, guard_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind refuses a tree that moved past its producer", bool(guard_failures)
              and any("pending-production" in failure for failure in guard_failures), guard_failures)
        check("a refused rebind --write leaves the binding byte-identical",
              open(binding_path, "rb").read() == before)

        # A derived-field repair is still allowed when the producer still proves this tree.
        restore()
        doc = copy.deepcopy(current_binding())
        doc["consumer"]["lock_sha256"] = "0" * 64
        put_binding(doc)
        changes, rebind_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind repairs a derived lock digest when producer and consumer links agree",
              not rebind_failures and any(c[0] == "consumer.lock_sha256" for c in changes),
              (rebind_failures, changes))
        check("the repaired lock digest is the derived one",
              module.load_binding(binding_path)["consumer"]["lock_sha256"]
              == current_original_lock_sha(root, module, consumer, client),)

        # It also refuses a consumer mismatch instead of retargeting the binding.
        with open(binding_path, "wb") as handle:
            handle.write(with_proof)
        doc = copy.deepcopy(current_binding())
        doc["consumer"]["commit"] = SHA("7")
        put_binding(doc)
        before = open(binding_path, "rb").read()
        changes, consumer_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind refuses a consumer the gitlink does not name",
              bool(consumer_failures) and any("gitlink" in failure for failure in consumer_failures),
              consumer_failures)
        check("the consumer-mismatch refusal does not write",
              open(binding_path, "rb").read() == before)

        # record-coverage cannot attach a proof to inputs that are not the binding's.
        doc = copy.deepcopy(current_binding())
        doc["build_inputs"]["source_digest"] = SHA("0")
        put_binding(doc)
        before = open(binding_path, "rb").read()
        record_failures = module.record_coverage(
            root, binding_path, "HEAD",
            {"android-main": TAGS_MAIN, "android-legacy": TAGS_LEGACY},
            {"android-main": deps_main, "android-legacy": deps_legacy})
        check("record-coverage refuses a source digest that is not the binding's",
              bool(record_failures) and any("pending-production" in f for f in record_failures),
              record_failures)
        check("a refused record-coverage does not write", open(binding_path, "rb").read() == before)

        # A malformed binding yields invalid JSON status and a non-zero preflight exit, not a crash.
        bad_root = os.path.join(work, "bad-repo")
        shutil.copytree(root, bad_root, ignore=shutil.ignore_patterns(".git"))
        bad_root = os.path.join(work, "bad-repo")
        init_repo(bad_root)
        commit_all(bad_root, "copy without history")
        bad_binding = os.path.join(bad_root, module.BINDING_PATH)
        put = json.load(open(bad_binding, encoding="utf-8"))
        put["producer"]["artifacts"] = []
        write(bad_binding, json.dumps(put))
        bad = subprocess.run(
            (sys.executable, os.path.join(root_repo, "scripts", "ci", "android-libbox-binding.py"),
             "preflight", "--root", bad_root, "--client-tree", os.path.join(bad_root, "clients", "android"),
             "--json"),
            capture_output=True, text=True, encoding="utf-8", errors="replace")
        check("a malformed binding makes preflight exit 1 with invalid JSON",
              bad.returncode == 1 and json.loads(bad.stdout)["status"] == "invalid",
              (bad.returncode, bad.stderr[:200]))

        _ = pending_sha, docs_sha

    print()
    if failures:
        print("REFUSED: %d case(s) failed" % len(failures))
        return 1
    print("PASS: preflight statuses, selector-proof reuse and the rebind guard behave as specified")
    return 0


def current_original_lock_sha(root, module, consumer, client):
    """The lock digest the fixture committed at the consumer (read from Git, not the worktree)."""
    raw = subprocess.run(("git", "-C", client, "show", "%s:%s" % (consumer, module.LOCK_NAME)),
                         capture_output=True).stdout
    return hashlib.sha256(raw).hexdigest()


if __name__ == "__main__":
    sys.exit(main())
