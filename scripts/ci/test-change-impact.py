#!/usr/bin/env python3
"""Fixture matrix and drift checks for scripts/ci/change-impact.py.

This deliberately reads the real workflow YAML and the real Git tree.  It
contains no `on.push` copy of its own: its expected matrix is checked against
the simulator in change-impact.py, and the YAML path lists are checked against
the normative constants there.

Usage:
    python scripts/ci/test-change-impact.py
"""
import importlib.util
import contextlib
import io
import json
import os
import subprocess
import sys
import tempfile
from unittest import mock

import yaml


ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
WF = os.path.join(ROOT, ".github", "workflows")


def load_module(name, filename):
    path = os.path.join(ROOT, "scripts", "ci", filename)
    spec = importlib.util.spec_from_file_location(name, path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ci = load_module("change_impact", "change-impact.py")
binding = load_module("android_libbox_binding", "android-libbox-binding.py")
pin_runs = load_module("change_pin_runs", "check-pin-runs.py")
pin_runs_record = load_module("check_pin_runs_record", "check-pin-runs-record.py")
preflight_suite = load_module("e05_preflight_fixture", "test-android-binding-preflight.py")


def yaml_doc(name):
    with open(os.path.join(WF, name), encoding="utf-8") as handle:
        doc = yaml.safe_load(handle)
    return doc


def on(doc):
    return doc.get("on") if "on" in doc else doc.get(True)


def git(root, *args):
    result = subprocess.run(
        ["git", "-C", root, *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if result.returncode:
        raise AssertionError("git %s: %s" % (" ".join(args), result.stderr.strip()))
    return result.stdout


def write(root, path, text):
    target = os.path.join(root, *path.split("/"))
    os.makedirs(os.path.dirname(target), exist_ok=True)
    with open(target, "w", encoding="utf-8", newline="\n") as handle:
        handle.write(text)


def commit(root, message):
    git(root, "add", "-A")
    subprocess.run(
        [
            "git",
            "-C",
            root,
            "-c",
            "user.name=test",
            "-c",
            "user.email=test@example.com",
            "commit",
            "-q",
            "-m",
            message,
        ],
        check=True,
        capture_output=True,
    )
    return git(root, "rev-parse", "HEAD").strip()


# (label, changed paths, gitlinks, primary, required classes, expected push workflows)
FIXTURES = [
    (
        "root README prose",
        ["README.md"],
        set(),
        "docs_pure",
        set(),
        [],
    ),
    (
        "ordinary docs prose",
        ["docs/RELEASE-WINDOWS.md"],
        set(),
        "docs_pure",
        set(),
        [],
    ),
    (
        "machine-read docs/fork",
        ["docs/fork/upstream-sync-handoff.md"],
        set(),
        "docs_contract",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "KNOWLEDGE ledger-owned docs",
        ["KNOWLEDGE/modules/ci-release.md"],
        set(),
        "knowledge",
        set(),
        ["maintenance-ledger.yml"],
    ),
    (
        "historical pin-runs record",
        ["release/pin-runs.json"],
        set(),
        "evidence_metadata",
        set(),
        ["release-contract-verify.yml"],
    ),
    (
        "binding metadata",
        ["release/android-libbox-binding.json"],
        set(),
        "binding_metadata",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "release version metadata",
        ["release/JIEJIE_VERSION"],
        set(),
        "release_metadata",
        {"android_native"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "maintenance-ledger.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
            "windows-boxdd-tests.yml",
        ],
    ),
    (
        "dependency manifest",
        ["go.mod"],
        set(),
        "dependency_pin",
        {"android_native"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "linux-netns-verify.yml",
            "mobile-contract.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "release source lock",
        ["release/source-lock.json"],
        set(),
        "release_metadata",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "maintenance-ledger.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "dependency manifest record",
        ["release/dependencies.json"],
        set(),
        "release_metadata",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "ordinary Go source",
        ["common/dialer/dialer.go"],
        set(),
        "source",
        {"android_native"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "existing route _test.go content",
        ["route/connection_candidates_test.go"],
        set(),
        "test_only",
        set(),
        [
            "android-core-arm64.yml",
            "linux-netns-verify.yml",
            "mobile-contract.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "testdata native source",
        ["testdata/probe.c"],
        set(),
        "android_selector_native",
        {"android_selector_test_candidate"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "testdata non-test path candidate",
        ["testdata/embed.txt"],
        set(),
        "android_selector_test_candidate",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "test module non-test Go embed candidate",
        ["test/interop/client.go"],
        set(),
        "android_selector_embed_candidate",
        {"android_selector_test_candidate"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "e2e non-test Go embed candidate",
        ["e2e/harness.go"],
        set(),
        "android_selector_embed_candidate",
        {"android_selector_test_candidate"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "linux-netns-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "source gate workflow",
        [".github/workflows/verify.yml"],
        set(),
        "tooling",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "release tooling helper",
        ["scripts/ci/check-pin-runs.py"],
        set(),
        "tooling",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "Android FFI metadata input",
        ["experimental/libbox/ffi.json"],
        set(),
        "android_native",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "mobile-contract.yml",
            "release-contract-verify.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "Android build-loader source input",
        ["cmd/internal/build_libbox/main.go"],
        set(),
        "source",
        {"android_native"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "mobile-contract.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "Android client gitlink",
        ["clients/android"],
        {"clients/android"},
        "submodule_pin",
        set(),
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "unknown new format",
        ["new-unclassified-format.xyz"],
        set(),
        "unknown",
        {"android_native"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
    (
        "mixed docs plus code",
        ["README.md", "common/dialer/dialer.go"],
        set(),
        "source",
        {"docs_pure", "android_native"},
        [
            "android-core-arm64.yml",
            "android-libbox-binding.yml",
            "upstream-merge-guard.yml",
            "verify.yml",
        ],
    ),
]


def main():
    failures = []

    def check(label, condition, detail=""):
        if condition:
            print("PASS %s" % label)
        else:
            print("FAIL %s %s" % (label, detail))
            failures.append(label)

    rules = ci.load_push_rules(ROOT)
    print("MATRIX (push to testing; actual workflow YAML)")
    for label, paths, gitlinks, expected_primary, required, expected_wf in FIXTURES:
        per_path = ci.classify_paths(paths, binding, gitlinks=gitlinks)
        classes = {name for item in per_path.values() for name in item["classes"]}
        primary = ci.primary_class(classes)
        actual_wf = ci.simulate_push_workflows(ROOT, paths, rules=rules)
        print("MATRIX %-34s -> %s" % (label, json.dumps(actual_wf)))
        check(
            "%s class" % label,
            primary == expected_primary and required <= classes,
            "primary=%s classes=%s" % (primary, sorted(classes)),
        )
        check(
            "%s workflow set" % label,
            actual_wf == expected_wf,
            "expected=%s actual=%s" % (expected_wf, actual_wf),
        )

    check(
        "root README is pure prose, not a source input",
        ci.is_pure_doc("README.md") and not binding.is_build_input("README.md"),
    )
    check(
        "machine-read docs/fork is not pure prose",
        not ci.is_pure_doc("docs/fork/upstream-sync-handoff.md")
        and ci.is_pure_doc("docs/RELEASE-WINDOWS.md"),
    )
    check(
        "unknown classification is fail-closed",
        ci.primary_class({"unknown", "android_native"}) == "unknown",
    )
    check("clients/android is a real gitlink in this tree",
          ci.is_gitlink(ROOT, "HEAD", "clients/android"))

    # The patterns in the workflows and this module must be the same policy.
    verify = yaml_doc("verify.yml")
    arm = yaml_doc("android-core-arm64.yml")
    upstream = yaml_doc("upstream-merge-guard.yml")
    binding_wf = yaml_doc("android-libbox-binding.yml")
    contract = yaml_doc("release-contract-verify.yml")
    verify_on = on(verify)
    push_paths = (verify_on.get("push") or {}).get("paths")
    check(
        "verify push uses the normative PUSH_PATHS",
        push_paths == list(ci.PUSH_PATHS)
        and (verify_on.get("push") or {}).get("paths-ignore") is None,
        str(push_paths),
    )
    check(
        "verify PR uses the same positive path policy",
        (verify_on.get("pull_request") or {}).get("paths") == list(ci.PUSH_PATHS),
        str((verify_on.get("pull_request") or {}).get("paths")),
    )
    check(
        "Android ARM64 push uses the same positive path policy",
        (on(arm).get("push") or {}).get("paths") == list(ci.PUSH_PATHS),
        str((on(arm).get("push") or {}).get("paths")),
    )
    check(
        "upstream merge push uses the same positive path policy",
        (on(upstream).get("push") or {}).get("paths") == list(ci.PUSH_PATHS),
        str((on(upstream).get("push") or {}).get("paths")),
    )
    check(
        "upstream merge PR and merge_group guards remain real",
        "merge_group" in on(upstream)
        and "docs/fork/DISPOSITION-*.md" in
        ((on(upstream).get("pull_request") or {}).get("paths") or []),
    )
    check(
        "binding push uses the normative PUSH_PATHS plus test-only exclusions",
        (on(binding_wf).get("push") or {}).get("paths") == list(ci.BINDING_PUSH_PATHS),
        str((on(binding_wf).get("push") or {}).get("paths")),
    )
    binding_paths = (on(binding_wf).get("push") or {}).get("paths") or []
    check(
        "binding trigger no longer suppresses testdata/test/e2e selector inputs",
        not any(pattern in binding_paths for pattern in
                ("!testdata/**", "!**/testdata/**", "!test/**", "!e2e/**")),
        str(binding_paths),
    )
    contract_paths = ((on(contract).get("push") or {}).get("paths") or [])
    check(
        "release-contract remains the cheap record/contract gate",
        "release/pin-runs.json" in contract_paths
        and "scripts/ci/change-impact.py" in contract_paths
        and "scripts/ci/test-change-impact.py" in contract_paths
        and "scripts/ci/check-pin-runs-record.py" in contract_paths,
        str(contract_paths),
    )
    with open(os.path.join(ROOT, "release", "pin-runs.json"), encoding="utf-8") as handle:
        legacy_record = json.load(handle)
    check(
        "the shipped legacy pin-runs record passes the cheap schema check",
        pin_runs_record.validate_record(legacy_record) == [],
        str(pin_runs_record.validate_record(legacy_record)[:3]),
    )
    bad_record = dict(legacy_record, schema=99, parent_runs="not-a-list")
    check(
        "the cheap schema check rejects a malformed legacy record",
        bool(pin_runs_record.validate_record(bad_record)),
    )

    # Every currently tracked pure-prose Markdown file must create no workflow
    # on a testing push.  This is the drift check that catches a new docs tree
    # or a widened ignore rule going stale without enumerating every doc in YAML.
    tracked = git(ROOT, "ls-files").splitlines()
    pure_docs = [path for path in tracked if ci.is_pure_doc(path)]
    bad_docs = []
    for path in pure_docs:
        hits = ci.simulate_push_workflows(ROOT, [path], rules=rules)
        if hits:
            bad_docs.append((path, hits))
    check(
        "all %d tracked pure-prose docs create zero push workflows" % len(pure_docs),
        not bad_docs,
        str(bad_docs[:5]),
    )
    for path in (
        "docs/fork/upstream-sync-handoff.md",
        "docs/fork/v016-release-candidate-manifest.md",
        "docs/APPLE-DEVELOPMENT-SIGNING.md",
        "docs/schema.json",
        "verify-evidence/README.md",
    ):
        hits = ci.simulate_push_workflows(ROOT, [path], rules=rules)
        check("machine-read doc keeps Verify: %s" % path, "verify.yml" in hits, str(hits))
    check(
        "non-Markdown docs assets are not swept up by the prose exclusion",
        ci.is_pure_doc("docs/schema.json") is False
        and "verify.yml" in ci.simulate_push_workflows(ROOT, ["docs/schema.json"], rules=rules),
    )
    knowledge_hits = ci.simulate_push_workflows(
        ROOT, ["KNOWLEDGE/modules/ci-release.md"], rules=rules
    )
    check(
        "KNOWLEDGE keeps the ledger and does not trigger prose/source gates",
        knowledge_hits == ["maintenance-ledger.yml"],
        str(knowledge_hits),
    )
    test_hits = ci.simulate_push_workflows(
        ROOT, ["route/connection_candidates_test.go"], rules=rules
    )
    check(
        "test-only push never creates the full binding workflow",
        "android-libbox-binding.yml" not in test_hits,
        str(test_hits),
    )
    check(
        "test-only push keeps relevant verification",
        "verify.yml" in test_hits and "mobile-contract.yml" in test_hits,
        str(test_hits),
    )
    # The trigger must cover every path the real E05 selector reads, not just
    # fixture names.  Read the current repo's actual native paths and parsed
    # embed directives/targets (reusing E05's own parsers), then evaluate the
    # real binding workflow path filter for each one.
    tracked_paths = git(ROOT, "ls-files").splitlines()
    selector_native = [
        path for path in tracked_paths
        if path.lower().endswith(binding.NATIVE_SUFFIXES)
        and not path.startswith("clients/")
    ]
    embed_sources = []
    embed_targets = set()
    for path in tracked_paths:
        if path.endswith(".go") and not path.endswith("_test.go"):
            text = git(ROOT, "show", "HEAD:%s" % path)
            tokens = binding._embed_tokens(text)
            if not tokens:
                continue
            embed_sources.append(path)
            for token in tokens:
                embed_targets.update(binding._embed_matches(
                    tracked_paths, os.path.dirname(path), token
                ))
    untriggered = [
        path for path in sorted(set(selector_native) | set(embed_sources) | embed_targets)
        if "android-libbox-binding.yml"
        not in ci.simulate_push_workflows(ROOT, [path], rules=rules)
    ]
    check(
        "every current native and embed selector input triggers binding",
        not untriggered,
        str(untriggered[:6]),
    )
    test_inputs = [path for path in tracked_paths if path.endswith("_test.go")]
    overtriggered_tests = [
        path for path in test_inputs
        if "android-libbox-binding.yml"
        in ci.simulate_push_workflows(ROOT, [path], rules=rules)
    ]
    check(
        "ordinary tracked _test.go paths stay out of the binding trigger",
        not overtriggered_tests,
        str(overtriggered_tests[:6]),
    )

    # A real Git repository proves the diff parser, selectors and fail-closed
    # path, not just the pure path-tag helper.
    with tempfile.TemporaryDirectory() as work:
        git(work, "init", "-q")
        git(work, "config", "user.name", "test")
        git(work, "config", "user.email", "test@example.com")
        write(work, "go.mod", "module example\n\ngo 1.27\n")
        write(work, "go.sum", "")
        write(work, "release/JIEJIE_VERSION", "0.0.1\n")
        write(
            work,
            "release/source-lock.json",
            json.dumps(
                {
                    "schema": 1,
                    "release_version": "0.0.1",
                    "go_modules": [],
                    "cronet_native": {},
                    "clients": [],
                    "nested": [],
                }
            )
            + "\n",
        )
        write(work, "README.md", "one\n")
        write(work, "protocol/example.go", "package protocol\n")
        write(work, "route/existing_test.go", "package route\n")
        base = commit(work, "base")

        write(work, "route/existing_test.go", "package route\n\n// content edit\n")
        test_content = commit(work, "existing test content edit")
        plan = ci.analyze(
            work, base, test_content,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check(
            "real diff: existing _test.go content edit is test_only and keeps both identities",
            plan["primary"] == "test_only"
            and plan["android"]["source_digest"]["same"]
            and plan["android"]["selector_digest"]["same"]
            and "android-libbox-binding.yml" not in plan["workflows"]
            and "verify.yml" in plan["workflows"],
            json.dumps({"invalidated": plan["invalidated"], "workflows": plan["workflows"]}),
        )

        write(work, "README.md", "two\n")
        docs = commit(work, "docs only")
        plan = ci.analyze(
            work, test_content, docs,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check("real diff: README content change is docs_pure",
              plan["primary"] == "docs_pure" and plan["unknown"] == [],
              json.dumps(plan["classes"]))
        check("real diff: README content change creates zero push workflows",
              plan["workflows"] == [], str(plan["workflows"]))
        check("real diff: README content change invalidates no identity",
              plan["invalidated"] == [], str(plan["invalidated"]))
        check("real diff: README content change keeps the selector identity",
              plan["android"]["selector_digest"]["same"] is True)
        check("real diff: Android source digest is the existing selector's value",
              plan["android"]["source_digest"]["after"]
              == binding.input_digest(work, docs)[0])
        check("real diff: pin projection is the existing check-pin-runs value",
              plan["pin_projection"]["after"]
              == pin_runs.digest(pin_runs.projection(json.loads(
                  git(work, "show", "%s:release/source-lock.json" % docs)
              ))))

        # E05's precise key hashes only native paths, actual embed sources and
        # resolved embed targets.  A new unrelated prose path is none of those.
        write(work, "docs/NEW.md", "new prose\n")
        newdoc = commit(work, "add a docs path")
        plan = ci.analyze(
            work, docs, newdoc,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check(
            "real diff: added unrelated docs path keeps the selector identity and zero workflows",
            plan["primary"] == "docs_pure"
            and plan["android"]["selector_digest"]["same"] is True
            and "android_selector_input" not in plan["invalidated"]
            and plan["workflows"] == [],
            json.dumps({"invalidated": plan["invalidated"], "workflows": plan["workflows"]}),
        )

        # A native file under testdata is not an AAR build input, but covers
        # --require-native scans every tracked native suffix.  The E05 preflight
        # suite proves it makes a proof stale; E02 must still schedule binding.
        write(work, "testdata/probe.c", "int probe(void) { return 0; }\n")
        testdata_native = commit(work, "add testdata native input")
        plan = ci.analyze(
            work, newdoc, testdata_native,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check(
            "real diff: added testdata native input schedules binding",
            "android_selector_native" in plan["classes"]
            and plan["android"]["source_digest"]["same"] is True
            and plan["android"]["selector_digest"]["same"] is False
            and "android_selector_input" in plan["invalidated"]
            and "android-libbox-binding.yml" in plan["workflows"],
            json.dumps({"classes": plan["classes"], "workflows": plan["workflows"]}),
        )

        write(work, "new-unclassified-format.xyz", "not classified\n")
        unknown = commit(work, "unknown input")
        plan = ci.analyze(
            work, testdata_native, unknown,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check("real diff: unknown change is fail-closed and covered",
              plan["primary"] == "unknown"
              and plan["fail_closed"]
              and "verification_evidence" in plan["invalidated"]
              and "change_classification_unknown" in plan["invalidated"]
              and "verify.yml" in plan["workflows"]
              and "android-libbox-binding.yml" in plan["workflows"],
              json.dumps(plan["workflows"]))
        with mock.patch.object(ci, "analyze", return_value={"fail_closed": True}):
            with contextlib.redirect_stdout(io.StringIO()):
                cli_rc = ci.main(["--base", docs, "--head", unknown])
        check("CLI returns non-zero for a fail-closed unknown plan", cli_rc == 2, str(cli_rc))

        # Removing a prose file is still docs-only; removing the code file is
        # not.  Both cases are real `git diff` status D entries.
        os.remove(os.path.join(work, "README.md"))
        deleted_docs = commit(work, "delete docs")
        plan = ci.analyze(
            work, unknown, deleted_docs,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check("real diff: deleting README remains docs_pure", plan["primary"] == "docs_pure",
              str(plan["classes"]))
        os.remove(os.path.join(work, "protocol/example.go"))
        deleted_code = commit(work, "delete code")
        plan = ci.analyze(
            work, deleted_docs, deleted_code,
            workflows_root=ROOT, binding_module=binding, pin_module=pin_runs,
        )
        check("real diff: deleting Go code invalidates source and Android inputs",
              plan["primary"] == "source"
              and "android_build_inputs" in plan["invalidated"]
              and "verify.yml" in plan["workflows"],
              str(plan["invalidated"]))

    # Cross E02/E05: the classifier's digest comparison, the workflow that
    # would be created, and E05's evidence-verified proof state must agree.
    # Reuse E05's real miniature Git fixture (nested client, adopted proof,
    # run evidence) rather than mocking any of those three layers.
    with tempfile.TemporaryDirectory() as work:
        root, client, binding_path, producer, consumer = preflight_suite.make_repo(
            work, binding, ROOT
        )
        deps_main = preflight_suite.deps_dump(root, os.path.join(work, "deps-main.json"))
        deps_legacy = preflight_suite.deps_dump(
            root, os.path.join(work, "deps-legacy.json"), imports=["embed"]
        )
        proof, proof_failures = binding.emit_selector_proof(
            root,
            binding_path,
            "HEAD",
            {
                "android-main": preflight_suite.TAGS_MAIN,
                "android-legacy": preflight_suite.TAGS_LEGACY,
            },
            {"android-main": deps_main, "android-legacy": deps_legacy},
            preflight_suite.REPOSITORY,
            preflight_suite.RUN_ID,
            1,
        )
        check(
            "cross fixture: E05 proof emission succeeds",
            proof is not None and proof_failures == [],
            str(proof_failures),
        )
        evidence = preflight_suite.make_evidence(binding, proof)
        adopt_failures = binding.adopt_selector_proof(
            root, binding_path, proof, evidence
        )
        proof_commit = commit(root, "record selector proof")
        state = binding.preflight(
            root, binding_path, client, check_evidence=True, run_evidence=evidence
        )
        check(
            "cross fixture: adopted proof is valid before any E02 change",
            adopt_failures == []
            and state["status"] == "bound"
            and state["selector_proof"]["status"] == "valid",
            json.dumps(state.get("selector_proof")),
        )

        def reset_fixture():
            git(root, "reset", "--hard", "-q", proof_commit)

        def aligned_case(label, mutate, expected_selector_same):
            reset_fixture()
            mutate()
            head = commit(root, label)
            plan = ci.analyze(
                root,
                proof_commit,
                head,
                workflows_root=ROOT,
                binding_module=binding,
                pin_module=pin_runs,
            )
            state = binding.preflight(
                root, binding_path, client, check_evidence=True, run_evidence=evidence
            )
            proof_state = state["selector_proof"]["status"]
            check(
                "cross E02/E05: %s -> digest/workflow/proof agree" % label,
                plan["android"]["selector_digest"]["same"] is expected_selector_same
                and (proof_state == "valid") is expected_selector_same
                and ("android_selector_input" in plan["invalidated"])
                is (not expected_selector_same),
                json.dumps(
                    {
                        "selector_same": plan["android"]["selector_digest"]["same"],
                        "proof": proof_state,
                        "invalidated": plan["invalidated"],
                        "workflows": plan["workflows"],
                    }
                ),
            )
            return plan, state

        plan, state = aligned_case(
            "ordinary docs content edit",
            lambda: write(root, "docs/readme.md", "# fixture, changed only\n"),
            True,
        )
        check(
            "cross E02/E05: docs content needs no workflows and proof stays valid",
            plan["workflows"] == [] and state["selector_proof"]["status"] == "valid",
            json.dumps(plan["workflows"]),
        )

        plan, state = aligned_case(
            "add unrelated docs path",
            lambda: write(root, "docs/NEW.md", "# new unrelated page\n"),
            True,
        )
        check(
            "cross E02/E05: new unrelated docs path is zero Actions and proof stays valid",
            plan["workflows"] == [] and state["selector_proof"]["status"] == "valid",
            json.dumps(plan["workflows"]),
        )

        plan, state = aligned_case(
            "add ordinary _test.go",
            lambda: write(root, "protocol/route_test.go", "package protocol\n"),
            True,
        )
        check(
            "cross E02/E05: new ordinary _test.go keeps proof and never schedules binding",
            "android-libbox-binding.yml" not in plan["workflows"]
            and "verify.yml" in plan["workflows"]
            and state["selector_proof"]["status"] == "valid",
            json.dumps(plan["workflows"]),
        )

        # Delete an ordinary test too: reset, add it, then delete it.  The
        # comparison is add_commit..delete_commit, so the deleted path is real.
        reset_fixture()
        write(root, "protocol/route_test.go", "package protocol\n")
        added_test = commit(root, "add ordinary test for delete case")
        os.remove(os.path.join(root, "protocol", "route_test.go"))
        deleted_test = commit(root, "delete ordinary test")
        plan = ci.analyze(
            root,
            added_test,
            deleted_test,
            workflows_root=ROOT,
            binding_module=binding,
            pin_module=pin_runs,
        )
        state = binding.preflight(
            root, binding_path, client, check_evidence=True, run_evidence=evidence
        )
        check(
            "cross E02/E05: deleting an ordinary _test.go keeps proof and never schedules binding",
            plan["android"]["selector_digest"]["same"] is True
            and state["selector_proof"]["status"] == "valid"
            and "android-libbox-binding.yml" not in plan["workflows"],
            json.dumps(
                {
                    "proof": state["selector_proof"]["status"],
                    "workflows": plan["workflows"],
                }
            ),
        )

        plan, state = aligned_case(
            "add plain non-embed Go under docs",
            lambda: write(root, "docs/helper.go", "package docs\n\nvar Helper = 1\n"),
            True,
        )
        check(
            "cross E02/E05: plain non-embed Go keeps proof valid (path trigger is conservative)",
            state["selector_proof"]["status"] == "valid"
            and "android_selector_embed_candidate" in plan["classes"]
            and "android-libbox-binding.yml" in plan["workflows"],
            json.dumps({"classes": plan["classes"], "workflows": plan["workflows"]}),
        )

        plan, state = aligned_case(
            "add docs/embed.go with go:embed directive",
            lambda: write(
                root,
                "docs/embed.go",
                'package docs\n\nimport _ "embed"\n\n'
                '//go:embed readme.md\nvar embedded []byte\n',
            ),
            False,
        )
        check(
            "cross E02/E05: docs/embed.go is stale-selector and schedules binding",
            "android-libbox-binding.yml" in plan["workflows"]
            and state["selector_proof"]["status"] == "stale",
            json.dumps(plan["workflows"]),
        )

        plan, state = aligned_case(
            "add assets/new.md matched by existing embed directory",
            lambda: write(root, "assets/new.md", "new embed-matched markdown\n"),
            False,
        )
        check(
            "cross E02/E05: embed-target addition is stale-selector and schedules binding",
            "android-libbox-binding.yml" in plan["workflows"]
            and state["selector_proof"]["status"] == "stale",
            json.dumps(plan["workflows"]),
        )

        plan, state = aligned_case(
            "add testdata/probe.c native suffix",
            lambda: write(root, "testdata/probe.c", "int probe(void) { return 0; }\n"),
            False,
        )
        check(
            "cross E02/E05: testdata native addition is stale-selector and schedules binding",
            "android_selector_native" in plan["classes"]
            and "android-libbox-binding.yml" in plan["workflows"]
            and state["selector_proof"]["status"] == "stale",
            json.dumps(plan["workflows"]),
        )

    if failures:
        print("FAILED: %d check(s): %s" % (len(failures), "; ".join(failures)))
        return 1
    print("PASS: change-impact fixture and trigger drift checks")
    return 0


if __name__ == "__main__":
    sys.exit(main())
