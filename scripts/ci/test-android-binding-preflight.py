#!/usr/bin/env python3
"""Behavioural tests for E05's preflight, run-anchored selector proof and producer NDK/version facts.

The fixture is a real miniature Git superproject with the Android client as a nested repository,
and the verifier script + binding workflow copied byte-for-byte from this candidate. Facts under
test are read from Git objects (input digests, the gitlink, the lock blob at the consumer commit,
the candidate commit's verifier/binding), so a mocked digest would hide the defects this file
exists to pin:

  * a valid binding whose tree inputs or version moved is `stale/pending-production`; a forged
    record, wrong consumer/lock/attempt or contradictory version is `invalid`;
  * a producer's historical full digest is recomputed with its own recorded NDK, never with the
    current client's NDK;
  * a selector proof is reusable only for the same candidate tree, binding identity and verifier
    bytes AND after its GitHub run/attempt/job/covers-step/log marker is verified; missing or
    edited proof fields force the full covers graph to run again;
  * `rebind` refuses to bless a tree that moved past its producer, but still repairs a genuinely
    derived lock digest when producer and consumer links are intact.

Usage:
    python scripts/ci/test-android-binding-preflight.py
"""
import copy
import hashlib
import importlib.util
import io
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
REPOSITORY = "example.invalid/e05-fixture"
RUN_ID = 424242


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


def write_bytes(path, data):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as handle:
        handle.write(data)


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
            "toolchain": dict(toolchain),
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


def make_repo(work, module, root_repo):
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
          'package singbox\n\nimport _ "embed"\n\n//go:embed assets\nvar blob []byte\n')
    write(os.path.join(root, "docs", "readme.md"), "# fixture\n")
    # The proof hashes the verifier STDLIB? no: it hashes the real script and workflow bytes and
    # requires the same files at the candidate commit. Copy them exactly so those identities hold
    # in this fixture.
    for relative in ("scripts/ci/android-libbox-binding.py",
                     ".github/workflows/android-libbox-binding.yml"):
        source = os.path.join(root_repo, relative)
        target = os.path.join(root, relative)
        os.makedirs(os.path.dirname(target), exist_ok=True)
        shutil.copyfile(source, target)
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
    ndk = module.consumer_ndk(client, consumer)
    full_digest, full_entries = module.input_digest(root, "HEAD", ndk_version=ndk)
    lock_sha = hashlib.sha256(
        open(os.path.join(client, "libbox.lock.properties"), "rb").read()).hexdigest()
    document = binding_doc(root, module, producer, consumer, lock_sha,
                           source_digest, len(source_entries), full_digest, len(full_entries))
    binding_path = os.path.join(root, module.BINDING_PATH)
    write(binding_path, json.dumps(document, indent=2) + "\n")
    bound = commit_all(root, "bind the producer and consumer")
    assert module.input_digest(root, bound)[0] == source_digest
    assert module.input_digest(root, bound, ndk_version=ndk)[0] == full_digest
    return root, client, binding_path, producer, consumer


def deps_dump(root, filename, extra_files=None, imports=None):
    document = [
        {"ImportPath": "example.invalid/e05", "Dir": root,
         "GoFiles": ["box.go", "embed.go"] + list(extra_files or []),
         "EmbedFiles": ["assets/sample.sys"],
         "Imports": ["embed", "example.invalid/e05/protocol"] if imports is None else imports},
        {"ImportPath": "example.invalid/e05/protocol", "Dir": os.path.join(root, "protocol"),
         "GoFiles": ["a.go"], "Imports": []},
    ]
    path = os.path.join(os.path.dirname(filename), filename)
    write(path, json.dumps(document))
    return path


def make_evidence(module, proof):
    digest = module.selector_proof_digest(proof)
    return {
        "run": {
            "id": proof["evidence"]["run_id"],
            "run_attempt": proof["evidence"]["run_attempt"],
            "head_sha": proof["candidate"]["commit"],
            "path": proof["evidence"]["workflow_path"],
            "status": "completed",
            "conclusion": "success",
            "repository": {"full_name": proof["evidence"]["repository"]},
        },
        "jobs": [{
            "id": 99,
            "name": proof["evidence"]["job_name"],
            "status": "completed",
            "conclusion": "success",
            "steps": [{
                "name": proof["evidence"]["step_name"],
                "status": "completed",
                "conclusion": "success",
            }],
        }],
        "log": "Android libbox binding\t%s\t2026-12-24T00:00:00Z %s%s\n"
               % (proof["evidence"]["step_name"], module.SELECTOR_PROOF_MARKER, digest),
    }


def verify_failures(module, root, binding_path, client):
    buffer = io.StringIO()
    saved = sys.stdout
    sys.stdout = buffer
    try:
        return module.verify(root, binding_path, client, None, None, None, None)
    finally:
        sys.stdout = saved


def manifest_from(binding, ndk_version):
    producer = binding["producer"]
    toolchain = producer["toolchain"]
    return {
        "schema_version": 1,
        "target": "android/arm64",
        "core_commit": producer["commit"],
        "core_version": producer["version"],
        "run_id": producer["run_id"],
        "run_attempt": producer["run_attempt"],
        "workflow": producer["workflow"],
        "go_version": toolchain["go_version"],
        "sing_ffi_version": toolchain["sing_ffi_version"],
        "kotlin_version": toolchain["kotlin_version"],
        "ndk_version": ndk_version,
        "jdk_version": toolchain["jdk_version"],
        "artifacts": [
            {"variant": entry["variant"], "sha256": entry["sha256"], "bytes": entry["bytes"],
             "build_profile": entry["build_profile"]}
            for entry in producer["artifacts"]
        ],
    }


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
        root, client, binding_path, producer, consumer = make_repo(work, module, root_repo)
        bound_sha = git(root, "rev-parse", "HEAD").strip()
        base_binding = open(binding_path, "rb").read()

        def restore_bound():
            git(root, "reset", "--hard", "-q", bound_sha)
            with open(binding_path, "wb") as handle:
                handle.write(base_binding)
            git(client, "checkout", "-q", consumer)

        state = module.preflight(root, binding_path, client)
        check("a matching tree is bound", state["status"] == "bound", state.get("problems"))
        check("a matching tree reports both ABI targets",
              [t["abi"] for t in state["targets"]] == ["android/arm64", "android/x86_64"],
              state["targets"])
        check("a binding without a selector proof says so",
              state["selector_proof"]["status"] == "missing", state["selector_proof"])
        check("versions are coherent on a bound tree",
              state["versions"]["drift"] is False and state["versions"]["problems"] == [],
              state.get("versions"))

        # --- selector proof v2: real covers success, run evidence and negative controls ----------
        deps_main = deps_dump(root, os.path.join(work, "deps-main.json"))
        deps_legacy = deps_dump(root, os.path.join(work, "deps-legacy.json"), imports=["embed"])
        bad_deps = deps_dump(root, os.path.join(work, "deps-bad.json"),
                             extra_files=["docs/readme.md"])
        bad_proof, bad_failures = module.emit_selector_proof(
            root, binding_path, "HEAD",
            {"android-main": TAGS_MAIN, "android-legacy": TAGS_LEGACY},
            {"android-main": bad_deps, "android-legacy": deps_legacy},
            REPOSITORY, RUN_ID, 1)
        check("selector-proof emits nothing when a real covers check finds an unhashed file",
              bad_proof is None and bool(bad_failures), bad_failures)
        check("a failed covers emission leaves the binding byte-identical",
              open(binding_path, "rb").read() == base_binding)

        proof, proof_failures = module.emit_selector_proof(
            root, binding_path, "HEAD",
            {"android-main": TAGS_MAIN, "android-legacy": TAGS_LEGACY},
            {"android-main": deps_main, "android-legacy": deps_legacy},
            REPOSITORY, RUN_ID, 1)
        check("both real covers checks emit a candidate/run anchored proof",
              proof is not None and proof_failures == [], proof_failures)
        check("emitting the proof does not write the binding",
              open(binding_path, "rb").read() == base_binding)
        check("the emitted proof names the candidate, binding identity, profiles and run",
              proof["candidate"]["commit"] == bound_sha
              and proof["binding"]["producer"]["commit"] == producer
              and set(proof["profiles"]) == {"android-main", "android-legacy"}
              and proof["evidence"]["run_id"] == RUN_ID
              and proof["profiles"]["android-main"]["graph_digest"] !=
              proof["profiles"]["android-legacy"]["graph_digest"],
              json.dumps(proof.get("evidence"), sort_keys=True))
        evidence = make_evidence(module, proof)
        with_proof = copy.deepcopy(module.load_binding(binding_path))
        with_proof["selector_proof"] = proof
        check("a locally consistent proof without run evidence is not reusable",
              module.selector_proof_state(root, with_proof)[0] == "unverified")
        check("the proof is valid with its matching GitHub run evidence",
              module.selector_proof_state(root, with_proof, run_evidence=evidence)[0] == "valid",
              module.selector_proof_state(root, with_proof, run_evidence=evidence))

        def tampered(mutator):
            candidate = copy.deepcopy(proof)
            mutator(candidate)
            return module.selector_proof_state(
                root, dict(with_proof, selector_proof=candidate), run_evidence=evidence)

        def swap_graph_digest(candidate):
            candidate["profiles"]["android-main"]["graph_digest"] = \
                candidate["profiles"]["android-legacy"]["graph_digest"]

        state_name, _ = tampered(swap_graph_digest)
        check("editing the deps graph identity invalidates the proof against the run log",
              state_name == "invalid", state_name)

        def swap_profile_tags(candidate):
            main = candidate["profiles"]["android-main"]
            legacy = candidate["profiles"]["android-legacy"]
            main["tags"], legacy["tags"] = legacy["tags"], main["tags"]
            main["tags_sha256"] = hashlib.sha256(main["tags"].encode()).hexdigest()
            legacy["tags_sha256"] = hashlib.sha256(legacy["tags"].encode()).hexdigest()

        state_name, _ = tampered(swap_profile_tags)
        check("swapping the main/legacy profile tags is invalid", state_name == "invalid", state_name)

        def wrong_candidate(candidate):
            candidate["candidate"]["commit"] = producer

        state_name, _ = tampered(wrong_candidate)
        check("a proof naming another candidate commit is not reusable",
              state_name in ("stale", "invalid"), state_name)

        def wrong_attempt(candidate):
            candidate["evidence"]["run_attempt"] = 2

        state_name, _ = tampered(wrong_attempt)
        check("a proof naming another run attempt is invalid", state_name == "invalid", state_name)

        def wrong_verifier(candidate):
            candidate["verifier"]["script_sha256"] = "0" * 64

        state_name, _ = tampered(wrong_verifier)
        check("a proof for another verifier script is stale", state_name == "stale", state_name)

        def wrong_workflow(candidate):
            candidate["verifier"]["workflow_sha256"] = "0" * 64

        state_name, _ = tampered(wrong_workflow)
        check("a proof for another binding workflow is stale", state_name == "stale", state_name)

        def wrong_producer_run(candidate):
            candidate["binding"]["producer"]["run_attempt"] = "9"

        state_name, _ = tampered(wrong_producer_run)
        check("a proof for another producer run identity is stale", state_name == "stale", state_name)

        state_name, _ = module.selector_proof_state(
            root, with_proof, run_evidence=dict(copy.deepcopy(evidence),
                                                log="no marker here\n"))
        check("a run log without the SELECTOR_PROOF_V2 marker is invalid",
              state_name == "invalid", state_name)

        failed_evidence = copy.deepcopy(evidence)
        failed_evidence["run"]["conclusion"] = "failure"
        state_name, _ = module.selector_proof_state(root, with_proof, run_evidence=failed_evidence)
        check("a failed run conclusion is invalid", state_name == "invalid", state_name)

        skipped = copy.deepcopy(evidence)
        skipped["jobs"][0]["steps"][0]["conclusion"] = "skipped"
        state_name, _ = module.selector_proof_state(root, with_proof, run_evidence=skipped)
        check("a skipped covers step is not evidence", state_name == "invalid", state_name)

        wrong_head = copy.deepcopy(evidence)
        wrong_head["run"]["head_sha"] = "e" * 40
        state_name, _ = module.selector_proof_state(root, with_proof, run_evidence=wrong_head)
        check("run evidence for another head SHA is invalid", state_name == "invalid", state_name)

        wrong_repo = copy.deepcopy(evidence)
        wrong_repo["run"]["repository"]["full_name"] = "someone/else"
        state_name, _ = module.selector_proof_state(root, with_proof, run_evidence=wrong_repo)
        check("run evidence for another repository is invalid", state_name == "invalid", state_name)

        # Hand-editing a graph digest cannot be made valid by self-asserted JSON.
        tampered_proof = copy.deepcopy(proof)
        tampered_proof["profiles"]["android-main"]["graph_digest"] = "9" * 64
        before_adopt = open(binding_path, "rb").read()
        adopt_failures = module.adopt_selector_proof(root, binding_path, tampered_proof, evidence)
        check("adopt refuses a proof that disagrees with its run log",
              bool(adopt_failures), adopt_failures)
        check("a refused proof is not written into the binding",
              open(binding_path, "rb").read() == before_adopt)

        adopt_failures = module.adopt_selector_proof(root, binding_path, proof, evidence)
        check("a proof with matching local identity and run evidence is adopted",
              adopt_failures == [], adopt_failures)
        state = module.preflight(root, binding_path, client, check_evidence=True, run_evidence=evidence)
        check("preflight reuses the evidence-verified proof",
              state["status"] == "bound" and state["selector_proof"]["status"] == "valid",
              (state["status"], state["selector_proof"]))
        proof_commit = commit_all(root, "record the selector proof")
        state = module.preflight(root, binding_path, client, check_evidence=True, run_evidence=evidence)
        check("the proof stays valid after the metadata commit that records it",
              state["selector_proof"]["status"] == "valid", state["selector_proof"])

        def reset_proof():
            git(root, "reset", "--hard", "-q", proof_commit)

        write(os.path.join(root, "protocol", "a.go"), "package protocol\n\nvar Other = true\n")
        other_candidate = commit_all(root, "a candidate with different source inputs")
        other_candidate_proof = copy.deepcopy(proof)
        other_candidate_proof["candidate"]["commit"] = other_candidate
        state = module.selector_proof_state(
            root, dict(with_proof, selector_proof=other_candidate_proof), run_evidence=evidence)
        check("a proof naming a candidate with different source inputs is stale",
              state[0] == "stale", state)
        reset_proof()

        write(os.path.join(root, "docs", "readme.md"), "# fixture, docs only\n")
        commit_all(root, "docs content only")
        state = module.preflight(root, binding_path, client, check_evidence=True, run_evidence=evidence)
        check("a docs-content commit keeps the evidence-verified proof reusable",
              state["status"] == "bound" and state["selector_proof"]["status"] == "valid",
              state["selector_proof"])

        # E02/E05 boundary: unrelated added/deleted docs and ordinary _test.go/plain Go paths are
        # not selector inputs, so the proof must stay reusable through them.
        reset_proof()
        write(os.path.join(root, "docs", "probe.md"), "# a new docs page\n")
        commit_all(root, "add an unrelated docs page")
        state = module.preflight(root, binding_path, client, check_evidence=True, run_evidence=evidence)
        check("adding an unrelated docs path keeps the proof reusable",
              state["status"] == "bound" and state["selector_proof"]["status"] == "valid",
              state["selector_proof"])

        reset_proof()
        write(os.path.join(root, "docs", "helper.go"), "package docs\n\nvar Helper = 1\n")
        write(os.path.join(root, "protocol", "extra_test.go"), "package protocol\n")
        commit_all(root, "add an ordinary test file and a plain non-embed Go file")
        state = module.preflight(root, binding_path, client, check_evidence=True, run_evidence=evidence)
        check("an ordinary _test.go and a plain non-embed docs Go file keep the proof reusable",
              state["status"] == "bound" and state["selector_proof"]["status"] == "valid",
              state["selector_proof"])

        # A non-test Go file carrying an embed directive IS read by covers, even under docs/ and
        # even though the source digest (build inputs) does not move.
        reset_proof()
        source_before = module.input_digest(root, "HEAD")[0]
        write(os.path.join(root, "docs", "embed.go"),
              'package docs\n\nimport _ "embed"\n\n//go:embed readme.md\nvar embedded []byte\n')
        commit_all(root, "add an embed directive under docs")
        state = module.selector_proof_state(root, module.load_binding(binding_path),
                                            run_evidence=evidence)
        check("adding a non-test Go file with a go:embed directive invalidates the proof",
              state[0] == "stale", state)
        check("the docs embed directive does not move the build-input source digest",
              module.input_digest(root, "HEAD")[0] == source_before)

        # A new tracked file that an EXISTING directory/wildcard embed pattern matches changes the
        # resolved target set. assets/new.md is excluded from source_digest (.md), but covers would
        # now also require it and fail; the proof must go stale before that.
        reset_proof()
        source_before = module.input_digest(root, "HEAD")[0]
        write(os.path.join(root, "assets", "new.md"), "new embed-matched markdown\n")
        commit_all(root, "add a path matched by the existing embed directory")
        state = module.selector_proof_state(root, module.load_binding(binding_path),
                                            run_evidence=evidence)
        check("adding a new path matched by an existing embed pattern invalidates the proof",
              state[0] == "stale", state)
        check("the new embed-matched .md path does not move the build-input source digest",
              module.input_digest(root, "HEAD")[0] == source_before)

        # require-native scans tracked native-suffix paths even when is_build_input excludes them
        # (testdata/); adding one makes covers fail, so the proof must go stale though source_digest
        # does not move.
        reset_proof()
        source_before = module.input_digest(root, "HEAD")[0]
        write(os.path.join(root, "testdata", "probe.c"), "int probe(void) { return 0; }\n")
        commit_all(root, "a testdata native path")
        state = module.selector_proof_state(root, module.load_binding(binding_path), run_evidence=evidence)
        check("adding a testdata native path invalidates the proof (require-native reads it)",
              state[0] == "stale", state)
        check("the testdata native path does not move the build-input source digest",
              module.input_digest(root, "HEAD")[0] == source_before)

        restore_bound()
        # --- hard errors are invalid, not pending -------------------------------------------------
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = "0" * 64
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a wrong consumer lock digest is invalid, not pending",
              state["status"] == "invalid" and state["problems"], state["status"])
        restore_bound()

        lock_path = os.path.join(client, "libbox.lock.properties")
        clean_lock = open(lock_path, "rb").read()
        write(lock_path, lock_text(producer, main_digest=LEGACY_DIGEST,
                                   legacy_digest=MAIN_DIGEST))
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("swapping main and legacy digests in the client lock is invalid",
              state["status"] == "invalid"
              and any("libboxSha256" in problem for problem in state["problems"]),
              state.get("problems"))
        restore_bound()
        write_bytes(lock_path, clean_lock)

        write(lock_path, lock_text(producer, x86_attempt="2"))
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a wrong x86 producer attempt in the lock is invalid",
              state["status"] == "invalid" and any("run_attempt" in p for p in state["problems"]),
              state.get("problems"))
        restore_bound()
        write_bytes(lock_path, clean_lock)

        # --- legal source drift is pending; rebind refuses to bless it ----------------------------
        write(os.path.join(root, "protocol", "a.go"), "package protocol\n\nvar Changed = true\n")
        pending_sha = commit_all(root, "source change after the producer")
        state = module.preflight(root, binding_path, client)
        check("a source change after the producer is stale/pending-production",
              state["status"] == "stale/pending-production", state.get("problems"))
        check("pending-production names both missing ABI target workflows",
              [t["abi"] for t in state.get("missing_targets") or []] == ["android/arm64", "android/x86_64"]
              and state["missing_targets"][0]["profiles"] == ["android-main", "android-legacy"],
              state.get("missing_targets"))
        check("pending-production carries next production steps", bool(state.get("next")),
              state.get("next"))
        check("pending-production is not an invalid record", state["problems"] == [],
              state["problems"])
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
        before = open(binding_path, "rb").read()
        changes, guard_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind refuses a tree that moved past its producer", bool(guard_failures)
              and any("pending-production" in failure for failure in guard_failures), guard_failures)
        check("a refused rebind --write leaves the binding byte-identical",
              open(binding_path, "rb").read() == before)
        _ = pending_sha

        restore_bound()
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = "0" * 64
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        changes, rebind_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind repairs a derived lock digest when producer and consumer links agree",
              not rebind_failures and any(c[0] == "consumer.lock_sha256" for c in changes),
              (rebind_failures, changes))
        expected_lock_sha = hashlib.sha256(clean_lock).hexdigest()
        check("the repaired lock digest is the derived one",
              module.load_binding(binding_path)["consumer"]["lock_sha256"] == expected_lock_sha)

        doc = module.load_binding(binding_path)
        doc["consumer"]["commit"] = SHA("7")
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        before = open(binding_path, "rb").read()
        changes, consumer_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind refuses a consumer the gitlink does not name",
              bool(consumer_failures) and any("gitlink" in failure for failure in consumer_failures),
              consumer_failures)
        check("the consumer-mismatch refusal does not write",
              open(binding_path, "rb").read() == before)

        # --- release version / client lock version move ahead of the old producer ----------------
        restore_bound()
        write(os.path.join(root, "release", "JIEJIE_VERSION"), "0.1.69\n")
        version_sha = commit_all(root, "bump the release version")
        state = module.preflight(root, binding_path, client)
        check("a release version bump is legal stale/pending-production, not invalid",
              state["status"] == "stale/pending-production" and state["problems"] == []
              and state["reason"] == "version_changed"
              and state["versions"]["allowed"] is True,
              (state["status"], state.get("problems"), state.get("versions")))
        check("a version bump lists both ABI targets to rebuild",
              [t["abi"] for t in state.get("missing_targets") or []] == ["android/arm64", "android/x86_64"])
        strict_failures = verify_failures(module, root, binding_path, client)
        check("the strict verify still fails a version bump (no consumption bypass)",
              module.VERSION_TREE_LABEL in strict_failures, strict_failures)
        _changes, version_rebind_failures = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind also reports the version-bump tree as pending-production",
              any("pending-production" in f for f in version_rebind_failures), version_rebind_failures)

        # A client lock that already names the new version (while the old producer fields remain)
        # is the other legitimate version-drift shape.
        write(lock_path, lock_text(producer, version="0.1.69"))
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a client lock version ahead of the old producer is legal pending-production",
              state["status"] == "stale/pending-production" and state["problems"] == []
              and state["versions"]["allowed"] is True
              and state["versions"]["lock_version"] == "0.1.69",
              (state["status"], state.get("problems"), state.get("versions")))
        before_emit = open(binding_path, "rb").read()
        drift_proof, drift_failures = module.emit_selector_proof(
            root, binding_path, "HEAD",
            {"android-main": TAGS_MAIN, "android-legacy": TAGS_LEGACY},
            {"android-main": deps_main, "android-legacy": deps_legacy},
            REPOSITORY, RUN_ID, 1)
        check("proof emission refuses a pending version-drift tree",
              drift_proof is None and any("pending-production" in f for f in drift_failures),
              drift_failures)
        check("a refused proof emission leaves the binding unchanged",
              open(binding_path, "rb").read() == before_emit)

        # A version that is neither the producer's nor the current tree's is a record contradiction.
        write(lock_path, lock_text(producer, version="0.1.70"))
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a lock version belonging to neither producer nor tree is invalid",
              state["status"] == "invalid" and state["versions"]["problems"],
              (state["status"], state.get("problems"), state.get("versions")))
        restore_bound()
        write_bytes(lock_path, clean_lock)

        # Client lock version ahead while the release tree version has not moved yet: a legitimate
        # client version move, still pending (the AAR version is embedded and must be rebuilt).
        write(lock_path, lock_text(producer, version="0.1.69"))
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a client lock version ahead while the tree version is unchanged is pending-production",
              state["status"] == "stale/pending-production" and state["problems"] == []
              and state["reason"] == "version_changed"
              and state["versions"]["allowed"] is True
              and state["versions"]["tree_version"] == "0.1.68"
              and state["versions"]["lock_version"] == "0.1.69",
              (state["status"], state.get("problems"), state.get("versions")))
        client_drift_proof, client_drift_failures = module.emit_selector_proof(
            root, binding_path, "HEAD",
            {"android-main": TAGS_MAIN, "android-legacy": TAGS_LEGACY},
            {"android-main": deps_main, "android-legacy": deps_legacy},
            REPOSITORY, RUN_ID, 1)
        check("proof emission refuses a client-version drift even though the source digest is old",
              client_drift_proof is None and any("pending-production" in f
                                                for f in client_drift_failures),
              client_drift_failures)
        # Contradiction: the primary and x86 lock versions disagree.
        write(lock_path, lock_text(producer, version="0.1.69", x86_version="0.1.70"))
        doc = module.load_binding(binding_path)
        doc["consumer"]["lock_sha256"] = hashlib.sha256(open(lock_path, "rb").read()).hexdigest()
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("disagreeing primary and x86 lock versions stay invalid",
              state["status"] == "invalid" and state["versions"]["problems"],
              (state["status"], state.get("problems"), state.get("versions")))
        restore_bound()
        write_bytes(lock_path, clean_lock)

        # --- NDK: producer history uses its own record; current tree uses the consumer's NDK -----
        restore_bound()
        write(os.path.join(client, "gradle.properties"), "ndkVersion = 29.0.14004108\n")
        git(client, "add", "-A")
        git(client, "commit", "-q", "-m", "consumer NDK moves")
        consumer2 = git(client, "rev-parse", "HEAD").strip()
        write(os.path.join(root, "release", "source-lock.json"),
              json.dumps({"release_version": "0.1.68",
                          "clients": [{"path": module.CLIENT_PATH, "pinned": consumer2}]}, indent=2) + "\n")
        doc = module.load_binding(binding_path)
        doc["consumer"]["commit"] = consumer2
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        ndk_sha = commit_all(root, "consumer NDK moved", gitlink=consumer2)
        state = module.preflight(root, binding_path, client)
        check("a changed consumer NDK is legal pending-production, not invalid",
              state["status"] == "stale/pending-production" and state["problems"] == []
              and state["versions"]["drift"] is False
              and state["reason"] == "full_build_inputs_changed",
              (state["status"], state.get("problems"), state.get("versions")))
        check("the current-tree digest uses the consumer NDK and the producer digest does not",
              state["inputs"]["current"]["ndk_version"] == "29.0.14004108"
              and state["inputs"]["current"]["digest"] != state["inputs"]["bound"]["digest"],
              state["inputs"])
        ndk_failures = verify_failures(module, root, binding_path, client)
        check("strict verify fails only the current-tree full digest on an NDK change",
              module.FULL_INPUT_LABEL in ndk_failures
              and module.PRODUCER_FULL_INPUT_LABEL not in ndk_failures, ndk_failures)
        _changes, ndk_rebind = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind classifies the NDK move as pending-production, not an invalid history",
              any("pending-production" in f for f in ndk_rebind)
              and any("NDK 28.0.13004108" in f for f in ndk_rebind), ndk_rebind)
        _ = ndk_sha
        restore_bound()

        good_manifest = manifest_from(module.load_binding(binding_path), "28.0.13004108")
        good_manifest_path = os.path.join(work, "manifest-good.json")
        write(good_manifest_path, json.dumps(good_manifest, indent=2) + "\n")
        buffer = io.StringIO()
        saved = sys.stdout
        sys.stdout = buffer
        try:
            good_manifest_failures = module.verify(root, binding_path, client, good_manifest_path,
                                                   None, None, None)
        finally:
            sys.stdout = saved
        check("a manifest with the binding's NDK is not rejected for NDK",
              "the producer manifest records the binding's NDK version" not in good_manifest_failures,
              good_manifest_failures)
        bad_manifest = manifest_from(module.load_binding(binding_path), "99.0.0")
        bad_manifest_path = os.path.join(work, "manifest-bad-ndk.json")
        write(bad_manifest_path, json.dumps(bad_manifest, indent=2) + "\n")
        buffer = io.StringIO()
        saved = sys.stdout
        sys.stdout = buffer
        try:
            bad_manifest_failures = module.verify(root, binding_path, client, bad_manifest_path,
                                                  None, None, None)
        finally:
            sys.stdout = saved
        check("a manifest whose NDK differs from the binding's toolchain is rejected",
              "the producer manifest records the binding's NDK version" in bad_manifest_failures,
              bad_manifest_failures)

        doc = module.load_binding(binding_path)
        doc["producer"]["toolchain"]["ndk_version"] = "99.0.0"
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a tampered historical producer NDK is invalid, not pending",
              state["status"] == "invalid"
              and any("producer commit hashes to the recorded input digest" in p
                      for p in state["problems"]),
              (state["status"], state.get("problems")))
        before = open(binding_path, "rb").read()
        _changes, tamper_rebind = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind rejects the tampered producer NDK with an invalid-record reason",
              any("invalid record" in f for f in tamper_rebind), tamper_rebind)
        check("a tampered-NDK rebind does not write",
              open(binding_path, "rb").read() == before)

        restore_bound()
        doc = module.load_binding(binding_path)
        del doc["producer"]["toolchain"]["ndk_version"]
        write(binding_path, json.dumps(doc, indent=2) + "\n")
        state = module.preflight(root, binding_path, client)
        check("a missing historical producer NDK is invalid, not pending",
              state["status"] == "invalid", (state["status"], state.get("problems")))
        _changes, missing_rebind = module.rebind(root, binding_path, "HEAD", write=True)
        check("rebind rejects a missing producer NDK",
              any("ndk_version" in f for f in missing_rebind), missing_rebind)

        restore_bound()
        cli_proof_path = os.path.join(work, "cli-selector-proof.json")
        cli = subprocess.run(
            (sys.executable, os.path.join(root_repo, "scripts", "ci", "android-libbox-binding.py"),
             "selector-proof", "--root", root, "--rev", "HEAD",
             "--tags", "android-main=" + TAGS_MAIN, "--tags", "android-legacy=" + TAGS_LEGACY,
             "--deps", "android-main=" + deps_main, "--deps", "android-legacy=" + deps_legacy,
             "--out", cli_proof_path, "--repository", REPOSITORY,
             "--run-id", str(RUN_ID), "--run-attempt", "1"),
            capture_output=True, text=True, encoding="utf-8", errors="replace")
        check("the selector-proof CLI exits 0 and prints the proof digest marker",
              cli.returncode == 0
              and (module.SELECTOR_PROOF_MARKER + module.selector_proof_digest(
                  json.load(open(cli_proof_path, encoding="utf-8")))) in cli.stdout,
              (cli.returncode, cli.stdout[-300:], cli.stderr[-300:]))
        cli_evidence = make_evidence(module, json.load(open(cli_proof_path, encoding="utf-8")))
        cli_evidence_path = os.path.join(work, "cli-run-evidence.json")
        write(cli_evidence_path, json.dumps(cli_evidence))
        cli_record = subprocess.run(
            (sys.executable, os.path.join(root_repo, "scripts", "ci", "android-libbox-binding.py"),
             "record-coverage", "--root", root, "--proof", cli_proof_path,
             "--run-evidence", cli_evidence_path),
            capture_output=True, text=True, encoding="utf-8", errors="replace")
        check("the record-coverage CLI adopts the proof only with its run evidence",
              cli_record.returncode == 0, (cli_record.returncode, cli_record.stderr[-300:]))
        state = module.preflight(root, binding_path, client, check_evidence=True,
                                 run_evidence=cli_evidence)
        check("a CLI-emitted and CLI-adopted proof is valid in preflight",
              state["selector_proof"]["status"] == "valid", state["selector_proof"])

    print()
    if failures:
        print("REFUSED: %d case(s) failed" % len(failures))
        return 1
    print("PASS: preflight statuses, run-anchored selector proof, producer NDK/version and rebind guard")
    return 0


if __name__ == "__main__":
    sys.exit(main())
