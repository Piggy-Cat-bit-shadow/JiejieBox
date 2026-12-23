#!/usr/bin/env python3
"""One small, read-only impact plan for a JiejieBox Git change range.

This is not a workflow runner.  It classifies the files changed between two
commits, reuses the existing Android selector and release-pin projection for
the facts that already have an authority, and reports:

* path classes and any unclassified path;
* identity comparisons for Android inputs, the Android selector, and the
  release pin projection;
* facts invalidated by the change and facts that remain candidates for reuse;
* the push workflows the repository's own ``on.push`` filters would create.

The last item is important: it is simulated from the checked-in YAML, not from
a second workflow list.  The caller still owns the decision to run a workflow
or to accept a reuse candidate; this script never starts a run.

The workflow path lists are normative copies of PUSH_PATHS /
BINDING_PUSH_PATHS below.  ``test-change-impact.py`` checks the copies against
GitHub-style ordered include/exclude matching and fails if they drift.

``unknown`` is deliberately fail-closed: the process exits 2 and the work list
is the full push set rather than an empty or docs-only set.
"""
from __future__ import annotations

import argparse
import importlib.util
import json
import os
import re
import subprocess
import sys

import yaml


SCHEMA = 1

# Normative push-filter policy.  Ordered patterns: `**` keeps unknown paths
# covered; the negative patterns remove only prose documentation, the machine
# ledger (its owner still triggers on KNOWLEDGE/**) and the historical
# evidence-record writeback.  Positive patterns after a negative restore the
# docs that scripts actually consume.
PUSH_PATHS = (
    "**",
    "!*.md",
    "!docs/*.md",
    "!docs/**/*.md",
    "!KNOWLEDGE/**",
    "!release/pin-runs.json",
    "docs/fork/**",
    "docs/APPLE-DEVELOPMENT-SIGNING.md",
)

# Ordinary Go tests are not read by covers: it scans native-suffix paths and
# non-test `.go` bytes, not `_test.go` content.  Do not generalize this to
# test/, e2e/ or testdata/: those trees can still hold native files or embed
# targets.  A mixed source/test change also still runs because paths filtering
# only suppresses a push when every changed file matches a negative pattern.
BINDING_TEST_EXCLUSIONS = (
    "!**/*_test.go",
    "!*_test.go",
)
BINDING_PUSH_PATHS = PUSH_PATHS[:-2] + BINDING_TEST_EXCLUSIONS + PUSH_PATHS[-2:]

# Only these live documentation inputs are machine-read.  All other Markdown
# at the repository root or under docs/ is prose.  A new Markdown file becomes
# docs_pure automatically; a new non-Markdown asset remains `unknown` until a
# human classifies it, so it cannot silently lose verification.
CONTRACT_DOC_EXACT = frozenset({"docs/APPLE-DEVELOPMENT-SIGNING.md"})
CONTRACT_DOC_PREFIXES = ("docs/fork/", "KNOWLEDGE/", "verify-evidence/")

SOURCE_SUFFIXES = (
    ".go",
    ".c",
    ".h",
    ".hh",
    ".hpp",
    ".inc",
    ".cc",
    ".cpp",
    ".cxx",
    ".s",
    ".sx",
    ".syso",
)
NATIVE_SELECTOR_SUFFIXES = tuple(suffix for suffix in SOURCE_SUFFIXES if suffix != ".go")

VERIFICATION_CLASSES = frozenset(
    {
        "source",
        "test_only",
        "tooling",
        "dependency_pin",
        "android_native",
        "release_metadata",
        "binding_metadata",
        "submodule_pin",
        "docs_contract",
        "android_selector_native",
        "android_selector_embed_candidate",
        "android_selector_test_candidate",
        "unknown",
    }
)


class ImpactError(Exception):
    """A Git/YAML input could not be read; callers must fail closed."""


def load_python_module(root: str, filename: str, module_name: str):
    path = os.path.join(root, "scripts", "ci", filename)
    spec = importlib.util.spec_from_file_location(module_name, path)
    if spec is None or spec.loader is None:
        raise ImpactError("cannot load the existing authority %s" % path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def git_output(root: str, *args: str) -> bytes:
    result = subprocess.run(
        ["git", "-C", root, *args], stdout=subprocess.PIPE, stderr=subprocess.PIPE
    )
    if result.returncode != 0:
        raise ImpactError(
            "git %s failed: %s"
            % (" ".join(args), result.stderr.decode("utf-8", "replace").strip())
        )
    return result.stdout


def git_text(root: str, *args: str) -> str:
    return git_output(root, *args).decode("utf-8", "replace").strip()


def changed_paths(root: str, base: str, head: str):
    """Return changed entries from a real Git diff.

    Renames/copies contribute both the old and the new path: removing the
    old path is an input change even when the destination is documentation.
    """
    raw = git_output(root, "diff", "--name-status", "-z", "--find-renames", base, head)
    tokens = raw.decode("utf-8", "surrogateescape").split("\0")
    entries = []
    i = 0
    while i < len(tokens) and tokens[i]:
        status = tokens[i]
        i += 1
        if i >= len(tokens):
            raise ImpactError("truncated git diff --name-status -z output")
        if status[:1] in ("R", "C"):
            if i + 1 >= len(tokens):
                raise ImpactError("truncated rename/copy entry in git diff")
            old, new = tokens[i], tokens[i + 1]
            i += 2
            entries.append({"status": status, "path": new, "old_path": old})
        else:
            entries.append({"status": status, "path": tokens[i]})
            i += 1
    return entries


def changed_file_set(entries):
    paths = set()
    for entry in entries:
        paths.add(entry["path"])
        if entry.get("old_path"):
            paths.add(entry["old_path"])
    return sorted(paths)


def is_gitlink(root: str, rev: str, path: str) -> bool:
    """Whether path is a gitlink (mode 160000) in rev, using the real tree."""
    raw = git_output(root, "ls-tree", rev, "--", path).decode("utf-8", "replace")
    for line in raw.splitlines():
        first = line.split("\t", 1)[0].split()
        if len(first) >= 2 and first[0] == "160000":
            return True
    return False


def is_contract_doc(path: str) -> bool:
    return path in CONTRACT_DOC_EXACT or path.startswith(CONTRACT_DOC_PREFIXES)


def is_pure_doc(path: str) -> bool:
    """Prose Markdown only: root *.md and unowned docs/**/*.md."""
    if not path.lower().endswith(".md"):
        return False
    if "/" not in path:
        return True
    return path.startswith("docs/") and not is_contract_doc(path)


def is_test_only(path: str) -> bool:
    return (
        path.endswith("_test.go")
        or path.startswith("test/")
        or path.startswith("e2e/")
        or path == "testdata"
        or path.startswith("testdata/")
        or "/testdata/" in path
    )


def selector_sensitivity(path: str):
    """Path-level signals read by covers --require-native / --require-embed.

    `android_selector_native` is an unconditional component of the key.
    `_embed_candidate` / `_test_candidate` are deliberately conservative
    trigger reasons: only a Go file that actually carries a parsed directive,
    or a path actually resolved by one, changes the real selector digest.
    Those are decided by the existing E05 selector_inputs_digest comparison,
    never by this path-only classification.
    """
    tags = set()
    if path.startswith("clients/"):
        # covers --require-native skips client submodules.  A gitlink is not a
        # tracked native file here and is classified submodule_pin instead.
        return tags
    if path.lower().endswith(NATIVE_SELECTOR_SUFFIXES):
        tags.add("android_selector_native")
    if path.endswith(".go") and not path.endswith("_test.go"):
        tags.add("android_selector_embed_candidate")
    if is_test_only(path) and not path.endswith("_test.go"):
        # Any non-test file in a test-owned tree may be an embed target (or a
        # source that adds/changes an embed directive), so it is not safe to
        # suppress the whole tree from the binding trigger.
        tags.add("android_selector_test_candidate")
    return tags


def classify_path(path: str, binding_module, *, gitlink: bool = False):
    """Return the semantic tags for one path.

    Android input membership comes from the existing authoritative
    ``is_build_input``; this function does not restate its path whitelist.
    """
    classes = set()
    if gitlink:
        classes.add("submodule_pin")
    elif is_pure_doc(path):
        classes.add("docs_pure")
    elif is_contract_doc(path):
        if path.startswith("KNOWLEDGE/"):
            classes.add("knowledge")
        else:
            classes.add("docs_contract")
    elif path == "release/pin-runs.json":
        classes.add("evidence_metadata")
    elif path == "release/android-libbox-binding.json":
        classes.add("binding_metadata")
    elif path.startswith("release/"):
        classes.add("release_metadata")
    elif os.path.basename(path) in ("go.mod", "go.sum", "go.work", "go.work.sum"):
        classes.add("dependency_pin")
    elif path.startswith(".github/") or path.startswith("scripts/ci/"):
        classes.add("tooling")
    elif is_test_only(path):
        classes.add("test_only")
    elif path.endswith(SOURCE_SUFFIXES) or os.path.basename(path) in (
        "Makefile",
        "Dockerfile",
    ):
        classes.add("source")
    elif path in getattr(binding_module, "BUILD_WORKFLOWS", ()):
        # ffi.json is not Go source, but it is a declared Android build input.
        # Reuse the selector's own declaration instead of copying its path.
        classes.add("android_native")
    else:
        classes.add("unknown")

    # The real selector is the authority for "does this path affect the AAR".
    if binding_module.is_build_input(path):
        classes.add("android_native")
    classes.update(selector_sensitivity(path))
    return classes


def primary_class(classes):
    """A readable headline, not a replacement for the full classes set."""
    labels = set(classes)
    if not labels:
        return "none"
    if "unknown" in labels:
        return "unknown"
    non_native = labels - {"android_native"}
    for candidate in (
        "source",
        "dependency_pin",
        "release_metadata",
        "binding_metadata",
        "evidence_metadata",
        "submodule_pin",
        "docs_contract",
        "knowledge",
        "docs_pure",
        "tooling",
        "android_selector_native",
        "android_selector_embed_candidate",
        "android_selector_test_candidate",
        "test_only",
    ):
        if candidate in non_native:
            return candidate
    if non_native:
        return sorted(non_native)[0]
    return "android_native"


def classify_paths(paths, binding_module, *, gitlinks=None):
    gitlinks = set(gitlinks or ())
    out = {}
    for path in sorted(paths):
        classes = classify_path(path, binding_module, gitlink=path in gitlinks)
        out[path] = {
            "classes": sorted(classes),
            "primary": primary_class(classes),
            "gitlink": path in gitlinks,
        }
    return out


def _glob_regex(pattern: str):
    """Translate the glob syntax used by these workflow filters.

    ``*`` and ``?`` do not cross '/', ``**`` does, and a leading ``**/`` may
    match zero directories (so **/*_test.go also matches a root-level file).
    The checked-in patterns use no brace or character-class extensions.
    """
    out = []
    i = 0
    while i < len(pattern):
        ch = pattern[i]
        if ch == "*":
            if i + 1 < len(pattern) and pattern[i + 1] == "*":
                i += 2
                if i < len(pattern) and pattern[i] == "/":
                    out.append("(?:.*/)?")
                    i += 1
                else:
                    out.append(".*")
            else:
                out.append("[^/]*")
                i += 1
        elif ch == "?":
            out.append("[^/]")
            i += 1
        else:
            out.append(re.escape(ch))
            i += 1
    return re.compile("^" + "".join(out) + "$")


def matches_ordered(path: str, patterns) -> bool:
    """GitHub-style ordered patterns: a later positive re-includes a path."""
    matched = False
    for raw in patterns or ():
        negative = str(raw).startswith("!")
        pattern = str(raw)[1:] if negative else str(raw)
        if _glob_regex(pattern).match(path):
            matched = not negative
    return matched


def matches_any(path: str, patterns) -> bool:
    return any(_glob_regex(str(p)).match(path) for p in (patterns or ()))


def load_push_rules(workflows_root: str):
    """Load only `on.push` from the checked-in workflows.

    Returns [(filename, push_config_or_None)].  A YAML parse failure raises:
    an unreadable trigger must not be treated as "no workflows".
    """
    wf_dir = os.path.join(workflows_root, ".github", "workflows")
    try:
        names = sorted(
            name for name in os.listdir(wf_dir) if name.endswith((".yml", ".yaml"))
        )
    except OSError as exc:
        raise ImpactError("cannot list workflows in %s: %s" % (wf_dir, exc))
    rules = []
    for name in names:
        path = os.path.join(wf_dir, name)
        try:
            with open(path, encoding="utf-8") as handle:
                doc = yaml.safe_load(handle)
        except Exception as exc:
            raise ImpactError("cannot parse %s: %s" % (path, exc))
        if not isinstance(doc, dict):
            raise ImpactError("%s does not contain a workflow mapping" % path)
        on = doc.get("on") if "on" in doc else doc.get(True)
        if not isinstance(on, dict):
            raise ImpactError("%s has no usable on mapping" % path)
        rules.append((name, on.get("push")))
    return rules


def rules_trigger_push(push_config, paths, branch="testing") -> bool:
    if not isinstance(push_config, dict):
        return False
    branches = push_config.get("branches")
    if branches:
        if isinstance(branches, str):
            branches = [branches]
        if not any(matches_ordered(branch, [pattern]) for pattern in branches):
            return False
    branch_ignore = push_config.get("branches-ignore")
    if branch_ignore and matches_any(branch, branch_ignore):
        return False

    paths_filter = push_config.get("paths")
    paths_ignore = push_config.get("paths-ignore")
    if paths_filter is not None and paths_ignore is not None:
        raise ImpactError("workflow has both `paths` and `paths-ignore`: GitHub creates no run")
    if paths_filter is not None:
        return any(matches_ordered(path, paths_filter) for path in paths)
    if paths_ignore is not None:
        # A push is skipped only when every changed file is ignored.
        return any(not matches_any(path, paths_ignore) for path in paths)
    return True


def simulate_push_workflows(workflows_root: str, paths, branch="testing", *, rules=None):
    """Return the sorted workflow filenames created by a push, from real YAML."""
    rules = rules if rules is not None else load_push_rules(workflows_root)
    hits = []
    for name, push in rules:
        if rules_trigger_push(push, paths, branch):
            hits.append(name)
    return sorted(hits)


def _android_digests(root, binding_module, base, head):
    before_source, _ = binding_module.input_digest(root, base)
    after_source, _ = binding_module.input_digest(root, head)
    before_selector = binding_module.selector_inputs_digest(root, base)
    after_selector = binding_module.selector_inputs_digest(root, head)
    return {
        "source_digest": {
            "before": before_source,
            "after": after_source,
            "same": before_source == after_source,
        },
        "selector_digest": {
            "before": before_selector,
            "after": after_selector,
            "same": before_selector == after_selector,
        },
    }


def _pin_projection(root, pin_module, base, head):
    def one(rev):
        raw = git_output(root, "show", "%s:release/source-lock.json" % rev)
        lock = json.loads(raw.decode("utf-8"))
        return pin_module.digest(pin_module.projection(lock))

    before, after = one(base), one(head)
    return {"before": before, "after": after, "same": before == after}


def analyze(
    root: str,
    base: str,
    head: str = "HEAD",
    *,
    branch: str = "testing",
    workflows_root=None,
    binding_module=None,
    pin_module=None,
):
    """Build the read-only impact plan for the real diff base..head."""
    base_sha = git_text(root, "rev-parse", "--verify", "%s^{commit}" % base)
    head_sha = git_text(root, "rev-parse", "--verify", "%s^{commit}" % head)
    entries = changed_paths(root, base_sha, head_sha)
    paths = changed_file_set(entries)
    binding_module = binding_module or load_python_module(
        root, "android-libbox-binding.py", "android_libbox_binding"
    )
    pin_module = pin_module or load_python_module(
        root, "check-pin-runs.py", "check_pin_runs"
    )
    gitlinks = {
        path
        for path in paths
        if is_gitlink(root, head_sha, path) or is_gitlink(root, base_sha, path)
    }
    per_path = classify_paths(paths, binding_module, gitlinks=gitlinks)
    classes = sorted({name for item in per_path.values() for name in item["classes"]})
    unknown = sorted(
        path for path, item in per_path.items() if "unknown" in item["classes"]
    )
    android = _android_digests(root, binding_module, base_sha, head_sha)
    pins = _pin_projection(root, pin_module, base_sha, head_sha)
    rules = load_push_rules(workflows_root or root)
    workflows = simulate_push_workflows(rules=rules, workflows_root=workflows_root or root,
                                        paths=paths, branch=branch)

    invalidated = set()
    if set(classes) & VERIFICATION_CLASSES:
        invalidated.add("verification_evidence")
    if "tooling" in classes:
        invalidated.add("release_tooling_evidence")
    if not android["source_digest"]["same"]:
        invalidated.add("android_build_inputs")
    if not android["selector_digest"]["same"]:
        invalidated.add("android_selector_input")
    if not pins["same"]:
        invalidated.add("pin_projection")
    if "release_metadata" in classes or "submodule_pin" in classes or "dependency_pin" in classes:
        invalidated.add("release_inputs")
    if "submodule_pin" in classes:
        # A gitlink SHA is deliberately not part of input_digest; do not let
        # the equal blob digest masquerade as proof about the child checkout.
        invalidated.add("android_client_pin")
    if unknown:
        invalidated.add("change_classification_unknown")

    candidates = []
    if "verification_evidence" not in invalidated:
        candidates.append(
            {
                "fact": "source_verification",
                "from": base_sha,
                "why": "no verification-impacting input changed",
            }
        )
    if android["source_digest"]["same"] and "submodule_pin" not in classes and not unknown:
        candidates.append(
            {
                "fact": "android_build_inputs",
                "from": base_sha,
                "key": android["source_digest"]["after"],
            }
        )
    if android["selector_digest"]["same"] and "submodule_pin" not in classes and not unknown:
        candidates.append(
            {
                "fact": "android_selector_inputs",
                "from": base_sha,
                "key": android["selector_digest"]["after"],
            }
        )
    if pins["same"] and "submodule_pin" not in classes and not unknown:
        candidates.append({"fact": "pin_projection", "from": base_sha, "key": pins["after"]})

    return {
        "schema": SCHEMA,
        "base": base_sha,
        "head": head_sha,
        "branch": branch,
        "changed": entries,
        "paths": per_path,
        "classes": classes,
        "primary": primary_class(set(classes)),
        "unknown": unknown,
        "fail_closed": bool(unknown),
        "invalidated": sorted(invalidated),
        "reusable_candidates": candidates,
        "android": android,
        "pin_projection": pins,
        "workflows": workflows,
    }


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", default=".", help="repository to inspect")
    parser.add_argument("--base", required=True, help="base commit/ref")
    parser.add_argument("--head", default="HEAD", help="head commit/ref (default HEAD)")
    parser.add_argument("--branch", default="testing", help="push branch to simulate")
    parser.add_argument("--compact", action="store_true", help="one-line JSON")
    args = parser.parse_args(argv)
    try:
        result = analyze(args.root, args.base, args.head, branch=args.branch)
    except (ImpactError, OSError, ValueError, KeyError) as exc:
        print("change-impact: FAIL CLOSED: %s" % exc, file=sys.stderr)
        return 2
    if args.compact:
        print(json.dumps(result, sort_keys=True, separators=(",", ":"), ensure_ascii=True))
    else:
        print(json.dumps(result, sort_keys=True, indent=2, ensure_ascii=True))
    return 2 if result["fail_closed"] else 0


if __name__ == "__main__":
    sys.exit(main())
